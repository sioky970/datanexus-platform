package main

import (
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
)

// ════════════════════════════════════════════════════════════════════════════
// 数据指纹：把「店铺数据是否发生变化」量化成可比较的短串
//
// 背景（2026-12-01）：内容流水线此前每次触发都无条件重跑全部 15 个页面，
// 而自动触发只受 30 分钟冷却约束，一天多次入库就意味着多轮全量（单轮约
// 18.6 万 token）。行业数据早就有「当日 succeeded 即复用」的保护，页面与
// 执行方案没有，这才是成本的主要放大器。
//
// 做法：按 shop_operational_daily.data_category 把数据切成若干「域」，每个
// 域算一个指纹（行数 / 日期范围 / metrics 内容校验和），页面声明自己依赖哪
// 些域。只要依赖的域都没变，该页面就不必重新生成，直接沿用上次落库内容。
//
// 指纹用 COUNT + MIN/MAX(fact_date) + SUM(CRC32(metrics_json)) 组合，而不是
// MD5(GROUP_CONCAT(...))：后者会撞上 group_concat_max_len（默认 1024 字节）
// 的静默截断，数据量大时指纹会「看起来没变」。
// ════════════════════════════════════════════════════════════════════════════

const (
	cpDomainAll         = "*"
	cpDomainTransaction = "transaction"
	cpDomainTraffic     = "traffic_core"
	cpDomainProduct     = "product"
	cpDomainChannel     = "channel"
	cpDomainKeyword     = "keyword"
	cpDomainCustomer    = "customer"
	cpDomainIndustry    = "industry"
	cpDomainService     = "service"
	cpDomainOther       = "other"
)

// contentPipelineReusedMessage 因数据未变化而沿用上次内容的页面提示。
const contentPipelineReusedMessage = "数据未变化，沿用上次生成内容"

// contentPageDataDomains 页面 → 依赖的数据域。
// 未列出的页面按「依赖全部数据」处理（保守，宁可多跑一次也不给旧内容）。
// 汇总类页面（经营总览 / 周期总结 / 未来推演）本质上要看全量数据，因此显式声明全部依赖。
var contentPageDataDomains = map[string][]string{
	// 需要洞察：行业热搜词 + 关键词实采
	"industry-keyword-analysis": {cpDomainKeyword, cpDomainIndustry},
	// 流量总览
	"traffic-quality": {cpDomainTraffic},
	// 搜索：关键词榜单 + 流量结构
	"search-traffic-analysis": {cpDomainKeyword, cpDomainTraffic},
	"search-quality-analysis": {cpDomainKeyword, cpDomainTraffic},
	"keyword-value-analysis":  {cpDomainKeyword},
	"keyword-strategy-analysis": {
		cpDomainKeyword, cpDomainProduct,
	},
	// 渠道
	"channel-analysis":   {cpDomainChannel},
	"channel-comparison": {cpDomainChannel},
	// 转化链路
	"conversion-analysis": {cpDomainTraffic, cpDomainTransaction},
	"user-behavior":       {cpDomainTraffic, cpDomainCustomer},
	// 成交结构
	"sales-analysis": {cpDomainTransaction},
	"order-analysis": {cpDomainTransaction},
	// 汇总（依赖全量）
	"reports-overview": {cpDomainAll},
	"reports-summary":  {cpDomainAll},
	"foresight":        {cpDomainAll},
}

// contentFingerprintSet 一次采集快照的指纹集合。
type contentFingerprintSet struct {
	// Global 全部域的聚合指纹，供「依赖全量」的页面使用。
	Global string `json:"global"`
	// Domains 域 → 指纹。
	Domains map[string]string `json:"domains"`
}

// contentFingerprintHash 把任意签名串压成 16 位十六进制。
func contentFingerprintHash(sig string) string {
	sum := md5.Sum([]byte(sig))
	return hex.EncodeToString(sum[:])[:16]
}

// domainSignature 组合单个域的统计量成签名串。
func domainSignature(domain string, rows int64, minDate, maxDate string, crc int64) string {
	return fmt.Sprintf("%s|%d|%s|%s|%d", domain, rows, minDate, maxDate, crc)
}

// queryDomainStats 取一张表的 (行数, 最早日期, 最晚日期, 内容校验和)。
func queryDomainStats(db *sql.DB, query string, args ...interface{}) (int64, string, string, int64) {
	var rows, crc int64
	var minDate, maxDate sql.NullString
	if err := db.QueryRow(query, args...).Scan(&rows, &minDate, &maxDate, &crc); err != nil {
		if err != sql.ErrNoRows {
			log.Printf("[content-pipeline] fingerprint query failed: %v", err)
		}
		return 0, "", "", 0
	}
	return rows, minDate.String, maxDate.String, crc
}

// normalizeContentDomain 把 data_category 归一到已知域。
//
// 采集侧的分类值是约定集合（transaction / traffic_core / product / channel /
// keyword / customer / industry / service / other），但历史数据与后续新增分类
// 都可能带进新值。若原样当域键，新分类会成为「没有任何页面依赖」的孤立域，
// 页面看到的是「依赖域没变」而错误跳过；归入 other 后，至少汇总页会因 global
// 变化而重跑，语义上也不会误判。
func normalizeContentDomain(category string) string {
	switch category {
	case cpDomainTransaction, cpDomainTraffic, cpDomainProduct, cpDomainChannel,
		cpDomainKeyword, cpDomainCustomer, cpDomainIndustry, cpDomainService, cpDomainOther:
		return category
	}
	return cpDomainOther
}

// computeContentFingerprints 计算店铺当前的数据指纹。
// 任何一步失败都返回错误，由调用方退化成「全量重跑」——宁可多花钱也不能给用户旧内容。
func (a *app) computeContentFingerprints(shopID string) (*contentFingerprintSet, error) {
	if a == nil || a.db == nil {
		return nil, fmt.Errorf("数据库未就绪")
	}
	shopID = strings.TrimSpace(shopID)
	if shopID == "" {
		return nil, fmt.Errorf("店铺不能为空")
	}

	domains := map[string]string{}

	// ① 运营宽表：按 data_category 分域。多个分类归一到同一域时（例如未知分类
	// 全部落到 other）必须累加签名而不是互相覆盖，否则后一个会盖掉前一个的变化。
	rows, err := a.db.Query(`SELECT data_category, COUNT(*), IFNULL(MIN(fact_date), ''), IFNULL(MAX(fact_date), ''), IFNULL(SUM(CRC32(metrics_json)), 0)
		FROM shop_operational_daily WHERE shop_id = ? GROUP BY data_category`, shopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categorySigs := map[string][]string{}
	for rows.Next() {
		var category string
		var n, crc int64
		var minDate, maxDate sql.NullString
		if err := rows.Scan(&category, &n, &minDate, &maxDate, &crc); err != nil {
			return nil, err
		}
		category = strings.TrimSpace(category)
		if category == "" {
			category = cpDomainOther
		}
		domain := normalizeContentDomain(category)
		categorySigs[domain] = append(categorySigs[domain],
			domainSignature(category, n, minDate.String, maxDate.String, crc))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for domain, sigs := range categorySigs {
		sort.Strings(sigs)
		domains[domain] = contentFingerprintHash(domain + "#" + strings.Join(sigs, ";"))
	}

	// ② 关键词排名表：与宽表里的 keyword 分类合并成一个域
	kwRows, kwMin, kwMax, kwCRC := queryDomainStats(a.db,
		`SELECT COUNT(*), IFNULL(MIN(fact_date), ''), IFNULL(MAX(fact_date), ''), IFNULL(SUM(CRC32(metrics_json)), 0)
		 FROM search_keyword_ranking WHERE shop_id = ?`, shopID)
	if kwRows > 0 {
		merged := domains[cpDomainKeyword] + "#" + domainSignature("search_keyword_ranking", kwRows, kwMin, kwMax, kwCRC)
		domains[cpDomainKeyword] = contentFingerprintHash(merged)
	}

	// ③ SKU 快照：并入 product 域（价格 / 标题变动会影响选品与关键词页）
	skuRows, _, _, skuCRC := queryDomainStats(a.db,
		`SELECT COUNT(*), '', '', IFNULL(SUM(CRC32(CONCAT_WS('|', sku_id, product_name, jd_price, brand, category_l4))), 0)
		 FROM product_sku_snapshot WHERE shop_id = ?`, shopID)
	if skuRows > 0 {
		merged := domains[cpDomainProduct] + "#" + domainSignature("product_sku_snapshot", skuRows, "", "", skuCRC)
		domains[cpDomainProduct] = contentFingerprintHash(merged)
	}

	// ④ 全局指纹：所有域按 key 排序拼接
	keys := make([]string, 0, len(domains))
	for k := range domains {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(domains[k])
		b.WriteByte(';')
	}

	return &contentFingerprintSet{
		Global:  contentFingerprintHash(b.String()),
		Domains: domains,
	}, nil
}

// encodeContentFingerprints 序列化指纹集合，供存库。
func encodeContentFingerprints(set *contentFingerprintSet) string {
	if set == nil {
		return ""
	}
	raw, err := json.Marshal(set)
	if err != nil {
		return ""
	}
	return string(raw)
}

// loadLastContentFingerprint 取该店铺最近一次成功作业留下的指纹。
// 没有历史指纹（首次生成 / 老作业 / 上次失败）时返回 nil，调用方按全量重跑处理。
func (a *app) loadLastContentFingerprint(shopID string) *contentFingerprintSet {
	var raw sql.NullString
	err := a.db.QueryRow(`SELECT fingerprint_json FROM content_pipeline_jobs
		WHERE shop_id = ? AND fingerprint_json IS NOT NULL AND fingerprint_json <> ''
		  AND status IN (?, ?)
		ORDER BY created_at DESC LIMIT 1`,
		shopID, contentJobSucceeded, contentJobPartial).Scan(&raw)
	if err != nil || !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return nil
	}
	var set contentFingerprintSet
	if err := json.Unmarshal([]byte(raw.String), &set); err != nil {
		return nil
	}
	if set.Global == "" {
		return nil
	}
	return &set
}

// loadContentPipelineCachedCodes 一次取出该店铺所有「有正文」的章节编码。
//
// 指纹只能证明「数据没变」，不能证明「上次的正文还在」：analysis_report_cache 有
// 保留期清理，指纹命中的页面若正文已被清掉，跳过就等于给用户一个空白页。
// 因此复用前必须回查缓存，缺任何一章就退回重新生成。
func (a *app) loadContentPipelineCachedCodes(shopID string) map[string]bool {
	codes := map[string]bool{}
	if a == nil || a.db == nil {
		return codes
	}
	rows, err := a.db.Query(`SELECT DISTINCT entry_code FROM analysis_report_cache
		WHERE shop_id = ? AND CHAR_LENGTH(IFNULL(report_markdown, '')) > 0`, shopID)
	if err != nil {
		log.Printf("[content-pipeline] cache lookup failed shop=%s: %v（按无缓存处理）", shopID, err)
		return codes
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return codes
		}
		codes[strings.TrimSpace(code)] = true
	}
	return codes
}

// contentPageCacheReady 该页全部章节在缓存中均有正文时才允许复用。
func contentPageCacheReady(cachedCodes map[string]bool, page contentPageTask) bool {
	if len(page.Chapters) == 0 {
		return false
	}
	for _, chapter := range page.Chapters {
		if !cachedCodes[strings.TrimSpace(chapter.Code)] {
			return false
		}
	}
	return true
}

// contentPipelineDataUnchanged 本轮作业与上一次成功作业相比，数据指纹整体是否没有变化。
//
// 用途：执行方案的重算判据。方案读的是「本轮新报告」，如果本轮之所以有页面重跑
// 只是缓存正文被清理（数据其实没动），重算方案只会得到同样的结论——实测一次
// 四周期约 11 万 token，不值得。数据真变了才重算。
func (a *app) contentPipelineDataUnchanged(jobID, shopID string) bool {
	readFP := func(id string) string {
		var raw sql.NullString
		if err := a.db.QueryRow(`SELECT fingerprint_json FROM content_pipeline_jobs WHERE id = ?`, id).Scan(&raw); err != nil {
			return ""
		}
		if !raw.Valid {
			return ""
		}
		return strings.TrimSpace(raw.String)
	}
	cur := decodeContentFingerprintSet(readFP(jobID))
	if cur == nil {
		return false
	}
	var prevID string
	if err := a.db.QueryRow(`SELECT id FROM content_pipeline_jobs
		WHERE shop_id = ? AND id <> ? AND fingerprint_json IS NOT NULL AND fingerprint_json <> ''
		  AND status IN (?, ?)
		ORDER BY created_at DESC LIMIT 1`,
		shopID, jobID, contentJobSucceeded, contentJobPartial).Scan(&prevID); err != nil {
		return false
	}
	prev := decodeContentFingerprintSet(readFP(prevID))
	if prev == nil {
		return false
	}
	return prev.Global != "" && prev.Global == cur.Global
}

// decodeContentFingerprintSet 反序列化指纹 JSON，失败返回 nil。
func decodeContentFingerprintSet(raw string) *contentFingerprintSet {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var set contentFingerprintSet
	if err := json.Unmarshal([]byte(raw), &set); err != nil {
		return nil
	}
	if set.Global == "" {
		return nil
	}
	return &set
}

// contentPageDataChanged 判断页面依赖的数据域相对上次是否发生了变化。
// 任一依赖域变化（或缺失历史指纹）都返回 true，即「需要重新生成」。
func contentPageDataChanged(pageKey string, prev, cur *contentFingerprintSet) bool {
	if prev == nil || cur == nil {
		return true
	}
	if prev.Global == "" || cur.Global == "" {
		return true
	}
	domains, ok := contentPageDataDomains[pageKey]
	if !ok || len(domains) == 0 {
		domains = []string{cpDomainAll}
	}
	for _, d := range domains {
		if d == cpDomainAll {
			if prev.Global != cur.Global {
				return true
			}
			continue
		}
		if prev.Domains[d] != cur.Domains[d] {
			return true
		}
	}
	return false
}
