package main

// flow_facts_sync.go
//
// 把「流程组采集」汇总入库的 flow_daily 归类数据（merchant_daily_data.raw_json / summary_json）
// 映射写入运营事实表（shop_operational_daily / product_sku_snapshot / channel_operational_daily），
// 使 Dashboard 各板块（趋势图、数据总览、商品趋势、SKU 快照、渠道占比）无需用户上传即可展示采集数据。
//
// 触发时机：/api/analysis/ocr-summary 入库 source_type=flow_daily 成功后同步调用。
// 幂等：shop_operational_daily 唯一键 (merchant_id, shop_id, fact_date, data_category)；
//       product_sku_snapshot 唯一键 (merchant_id, shop_id, sku_id, snapshot_date)（REPLACE INTO）。

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// flowFactItem 归类指标项（与 AI 归类输出结构一致）
type flowFactItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Unit  string `json:"unit"`
	Date  string `json:"date"`
}

// flowFactGroup 归类分组
type flowFactGroup struct {
	Group string         `json:"group"`
	Items []flowFactItem `json:"items"`
}

// collectFlowGroups 从 raw pages 与 summary 中收集全部归类分组。
func collectFlowGroups(rawJSON, summaryJSON []byte) []flowFactGroup {
	var groups []flowFactGroup
	var raw struct {
		Pages []struct {
			Structured *struct {
				DataGroups []flowFactGroup `json:"dataGroups"`
			} `json:"structured"`
		} `json:"pages"`
	}
	if json.Unmarshal(rawJSON, &raw) == nil {
		for _, p := range raw.Pages {
			if p.Structured != nil {
				groups = append(groups, p.Structured.DataGroups...)
			}
		}
	}
	var sum struct {
		Structured *struct {
			DataGroups []flowFactGroup `json:"dataGroups"`
		} `json:"structured"`
	}
	if json.Unmarshal(summaryJSON, &sum) == nil && sum.Structured != nil {
		groups = append(groups, sum.Structured.DataGroups...)
	}
	return groups
}

// findFlowGroup 按组名包含关键词返回第一个命中分组。
func findFlowGroup(groups []flowFactGroup, keyword string) *flowFactGroup {
	for i := range groups {
		if strings.Contains(groups[i].Group, keyword) {
			return &groups[i]
		}
	}
	return nil
}

var flowNumCleanRe = regexp.MustCompile(`[,%\s，]`)

// cleanFlowNum 清洗数值：去千分位逗号、百分号、空格；"-"/空返回 ""。
func cleanFlowNum(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "-" {
		return ""
	}
	return flowNumCleanRe.ReplaceAllString(v, "")
}

// flowFoundItemExcluded 判断条目是否不属于本店指标，禁止被核心指标摘取：
//   - 「环比」是同一指标的另一口径，避免 "成交金额" 误命中 "成交金额环比"；
//   - 「同行 / 同级 / 上级 / 均值」是同行对比口径（如「同行上级均值成交金额」），
//     数值属于同行而非本店，一旦被当成本店成交金额会让报告出现严重失真。
func flowFoundItemExcluded(name string) bool {
	for _, kw := range []string{"环比", "同行", "同级", "上级", "均值"} {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

// flowFindItem 在 items 中按指标名取条目：先精确匹配、再包含匹配；均排除环比与同行对比条目。
func flowFindItem(items []flowFactItem, keys ...string) *flowFactItem {
	for i := range items {
		if flowFoundItemExcluded(items[i].Name) {
			continue
		}
		nm := strings.TrimSpace(items[i].Name)
		for _, k := range keys {
			if k != "" && nm == k {
				return &items[i]
			}
		}
	}
	for i := range items {
		if flowFoundItemExcluded(items[i].Name) {
			continue
		}
		nm := strings.TrimSpace(items[i].Name)
		for _, k := range keys {
			if k != "" && strings.Contains(nm, k) {
				return &items[i]
			}
		}
	}
	return nil
}

// flowCoreGroupOrder 店铺核心指标的分组取值优先级（越靠前越权威）。
//
// 采集归类由 AI 逐日生成，同一指标在不同日期会落进不同分组：交易类指标（成交金额 /
// 成交单量 / 成交转化率 / 商品访客数）多落在「经营概览 / 核心经营指标 / 交易概况」，
// 曝光类指标（曝光人数 / 曝光次数 / UV价值）只在「流量概况」。若只从单一分组摘取，
// 成交金额等指标在多数采集日都会取空，报告按日期展开时该日只能填「—」，表现为
// 「有采集数据但报告没有该日数据」。
var flowCoreGroupOrder = []string{
	"经营概览",
	"核心经营指标",
	"交易概况",
	"交易核心指标",
	"交易与客单",
	"流量概况",
	"流量概况核心指标",
	"商品概况",
	"商品概况核心指标",
}

// flowCoreItemsFromGroups 按 flowCoreGroupOrder 汇总核心指标候选条目，
// 剔除渠道明细（含「｜」）与同行对比 / 环比条目后返回；分组按名称包含匹配且只取一次。
func flowCoreItemsFromGroups(groups []flowFactGroup) []flowFactItem {
	out := make([]flowFactItem, 0, 64)
	used := make([]bool, len(groups))
	for _, kw := range flowCoreGroupOrder {
		for gi := range groups {
			if used[gi] || !strings.Contains(groups[gi].Group, kw) {
				continue
			}
			used[gi] = true
			for _, it := range groups[gi].Items {
				nm := strings.TrimSpace(it.Name)
				if nm == "" || strings.Contains(nm, "｜") || strings.Contains(nm, "|") {
					continue
				}
				if flowFoundItemExcluded(nm) {
					continue
				}
				out = append(out, it)
			}
		}
	}
	return out
}

// flowPickValue 在 items 中按指标名取值；未命中返回 ""。
func flowPickValue(items []flowFactItem, keys ...string) string {
	if it := flowFindItem(items, keys...); it != nil {
		return it.Value
	}
	return ""
}

// storeFlowDailyFacts 把 flow_daily 归类数据映射写入运营事实表。
func (a *app) storeFlowDailyFacts(merchantID, shopID, factDate string, rawJSON, summaryJSON []byte) error {
	groups := collectFlowGroups(rawJSON, summaryJSON)
	if len(groups) == 0 {
		return nil
	}
	now := time.Now().UTC()

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// ── 1) 店铺日维度：transaction / traffic_core / product ──
	// 交易类指标与曝光类指标落在不同归类分组（经营概览 / 核心经营指标 / 交易概况 /
	// 流量概况），必须跨组汇总；只取「流量概况」会让成交金额等字段在多数日期为空。
	coreItems := flowCoreItemsFromGroups(groups)
	if len(coreItems) > 0 {
		// transaction_daily：店铺交易概况
		txRow := map[string]interface{}{
			"日期":        factDate,
			"成交金额":    cleanFlowNum(flowPickValue(coreItems, "成交金额")),
			"成交单量":    cleanFlowNum(flowPickValue(coreItems, "成交单量", "成交单数")),
			"成交客户数":  cleanFlowNum(flowPickValue(coreItems, "成交客户数")),
			"客单价":      cleanFlowNum(flowPickValue(coreItems, "客单价")),
			"成交转化率":  cleanFlowNum(flowPickValue(coreItems, "成交转化率", "支付转化率")),
			"UV价值":      cleanFlowNum(flowPickValue(coreItems, "UV价值", "UV价值")),
		}
		if _, err := a.storeShopOperationalDaily(tx, merchantID, shopID, "", "flow_daily", "transaction", []map[string]interface{}{txRow}, now); err != nil {
			return err
		}
		// traffic_core_daily：流量核心指标
		tcRow := map[string]interface{}{
			"日期":          factDate,
			"店铺访客数":    cleanFlowNum(flowPickValue(coreItems, "店铺访客数")),
			"商品访客数":    cleanFlowNum(flowPickValue(coreItems, "商品访客数")),
			"店铺浏览量":    cleanFlowNum(flowPickValue(coreItems, "店铺浏览量")),
			"商品浏览量":    cleanFlowNum(flowPickValue(coreItems, "商品浏览量")),
			"商品曝光次数":  cleanFlowNum(flowPickValue(coreItems, "商品曝光次数", "曝光次数")),
			"商品曝光人数":  cleanFlowNum(flowPickValue(coreItems, "商品曝光人数", "曝光人数")),
		}
		if _, err := a.storeShopOperationalDaily(tx, merchantID, shopID, "", "flow_daily", "traffic_core", []map[string]interface{}{tcRow}, now); err != nil {
			return err
		}
	}

	// product_daily：商品日维度（来源「商品明细」页）
	if g := findFlowGroup(groups, "商品明细"); g != nil && len(g.Items) > 0 {
		pdRow := map[string]interface{}{
			"日期":       factDate,
			"成交金额":   cleanFlowNum(flowPickValue(g.Items, "成交金额")),
			"商品访客数": cleanFlowNum(flowPickValue(g.Items, "商品访客数", "访客数")),
			"商品浏览量": cleanFlowNum(flowPickValue(g.Items, "商品浏览量", "浏览量")),
			"成交单量":   cleanFlowNum(flowPickValue(g.Items, "成交单量", "成交单数")),
			"成交商品件数": cleanFlowNum(flowPickValue(g.Items, "成交商品件数", "成交件数")),
			"成交转化率": cleanFlowNum(flowPickValue(g.Items, "成交转化率")),
		}
		if _, err := a.storeShopOperationalDaily(tx, merchantID, shopID, "", "flow_daily", "product", []map[string]interface{}{pdRow}, now); err != nil {
			return err
		}
	}

	// ── 2) 渠道日维度：流量来源结构分析（全渠道合计）→ channel_l1=全部渠道 ──
	if g := findFlowGroup(groups, "流量结构分析"); g != nil && len(g.Items) > 0 {
		chRow := map[string]interface{}{
			"日期":             factDate,
			"渠道":             "全部渠道",
			"引入商详浏览量":   cleanFlowNum(flowPickValue(g.Items, "引入商详浏览量")),
			"引入商详访客数":   cleanFlowNum(flowPickValue(g.Items, "引入商详访客数")),
			"引入成交客户数":   cleanFlowNum(flowPickValue(g.Items, "引入成交客户数")),
			"引入成交金额":     cleanFlowNum(flowPickValue(g.Items, "引入成交金额")),
			"访客-成交转化率":  cleanFlowNum(flowPickValue(g.Items, "访客-成交转化率")),
			"UV价值":           cleanFlowNum(flowPickValue(g.Items, "UV价值")),
		}
		if _, err := a.storeChannelOperationalDaily(tx, merchantID, shopID, "", "flow_daily", []map[string]interface{}{chRow}, now); err != nil {
			return err
		}
	}

	// ── 3) SKU 快照：商品排名定位 + 商品运营分析（SKU-xxx-指标）──
	skuAgg := map[string]map[string]string{} // skuID -> metric -> value
	skuNames := map[string]string{}
	if g := findFlowGroup(groups, "商品排名"); g != nil && len(g.Items) > 0 {
		skuID := cleanFlowNum(flowPickValue(g.Items, "SKU"))
		if skuID != "" {
			if _, ok := skuAgg[skuID]; !ok {
				skuAgg[skuID] = map[string]string{}
			}
			skuNames[skuID] = flowPickValue(g.Items, "商品信息", "商品名称")
			for _, key := range []string{"商品排名", "搜索人数", "曝光次数", "点击次数", "成交金额", "成交件数"} {
				if v := cleanFlowNum(flowPickValue(g.Items, key)); v != "" {
					skuAgg[skuID][key] = v
				}
			}
		}
	}
	if g := findFlowGroup(groups, "商品运营分析"); g != nil {
		for _, it := range g.Items {
			if !strings.HasPrefix(it.Name, "SKU-") {
				continue
			}
			rest := strings.TrimPrefix(it.Name, "SKU-")
			idx := strings.Index(rest, "-")
			if idx <= 0 {
				continue
			}
			skuID := strings.TrimSpace(rest[:idx])
			metric := strings.TrimSpace(rest[idx+1:])
			if skuID == "" || metric == "" {
				continue
			}
			if _, ok := skuAgg[skuID]; !ok {
				skuAgg[skuID] = map[string]string{}
			}
			if v := cleanFlowNum(it.Value); v != "" {
				skuAgg[skuID][metric] = v
			}
		}
	}
	if len(skuAgg) > 0 {
		var skuRows []map[string]interface{}
		for skuID, metrics := range skuAgg {
			row := map[string]interface{}{"skuId": skuID, "商品信息": skuNames[skuID]}
			for k, v := range metrics {
				row[k] = v
			}
			skuRows = append(skuRows, row)
		}
		if _, err := a.storeProductSKUSnapshot(tx, merchantID, shopID, "", "flow_daily", skuRows, now); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("[flow-facts] sync ok: merchant=%s shop=%s date=%s skuRows=%d", merchantID, shopID, factDate, len(skuAgg))
	return nil
}

// ── 流量来源页接口捕获（页面 structured.flowSource）→ AI 可用的精简数据组 ──
// 采集服务在商智「流量来源」页旁路捕获页面自身发出的接口（渠道表格 / 维度树 / 时段趋势），
// 压缩为权威渠道结构挂在该页 structured.flowSource 上随页入库；而 AI 单页归类对该页只产出
// 拍平且缺项严重的「渠道-指标」条目（无层级、无成交指标）。这里把渠道结构转成一条数据组
// 追加进 flow_daily 汇总 structured.dataGroups，使 AI 报告的事实文本（buildFlowDailyFactsText）
// 能拿到真实渠道层级与全指标。
const flowSourceDigestGroup = "流量来源渠道结构（采集原文）"

// ── 剔除渠道（2026-09-20 用户约定）──
// 「全域联动流量」是商智「流量来源」页的站内联动口径，与站内场域子渠道重复计数：
// 渠道分析页不展示、AI 事实注入（最新日明细 / 渠道×指标聚合 / 事件检测）与报告均不参与。
var excludedFlowChannels = map[string]bool{"全域联动流量": true}

// excludedFlowChannelItem 判断「渠道-指标」条目是否属于剔除渠道。
// 条目形态：渠道-指标 / 父渠道/本渠道-指标 / 渠道-指标环比（渠道段取第一个「-」之前）。
func excludedFlowChannelItem(name string) bool {
	label := strings.TrimSpace(name)
	if label == "" {
		return false
	}
	if idx := strings.Index(label, "-"); idx > 0 {
		label = label[:idx]
	}
	for _, seg := range strings.Split(label, "/") {
		if excludedFlowChannels[strings.TrimSpace(seg)] {
			return true
		}
	}
	return false
}

// flowSourceDigestMaxItems 注入条目上限（控制每日事实文本体积，避免挤压多日历史预算）
const flowSourceDigestMaxItems = 200

// flowSourceDigestMetrics 注入的指标（顺序即渲染顺序）
var flowSourceDigestMetrics = []string{"引入商详浏览量", "引入商详访客数", "引入成交金额", "引入成交单量", "访客-成交转化率"}

// flowSourceDigestCompareMetrics 需附环比的指标（比率，渲染为 ±x.x%）
var flowSourceDigestCompareMetrics = []string{"引入商详浏览量", "引入商详访客数", "引入成交金额"}

// flowSourceRateMetrics 比率型指标（值 0.0102 → 渲染 1.02%）
var flowSourceRateMetrics = map[string]bool{"访客-成交转化率": true, "浏览-成交转化率": true}

// flowSourceCapture 采集服务压缩后的渠道结构（仅取所需字段，未知字段忽略）
type flowSourceCapture struct {
	Date     string `json:"date"`
	Channels []struct {
		Code    string              `json:"code"`
		Name    string              `json:"name"`
		Level   int                 `json:"level"`
		Parent  string              `json:"parent"`
		Metrics map[string]*float64 `json:"metrics"`
		Compare map[string]*float64 `json:"compare"`
	} `json:"channels"`
}

// formatFlowSourceValue 指标值渲染：比率转百分比（两位小数），整数不带小数位，其余保留两位。
func formatFlowSourceValue(metric string, v float64) string {
	if flowSourceRateMetrics[metric] {
		return strconv.FormatFloat(v*100, 'f', 2, 64) + "%"
	}
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// flowSourceDigestItems 把各页 structured.flowSource 转为数据组条目（跨页同名渠道去重）。
func flowSourceDigestItems(pages []ocrSummaryPage) []interface{} {
	items := make([]interface{}, 0, 128)
	seenChannel := map[string]bool{}
	for _, p := range pages {
		if p.Structured == nil {
			continue
		}
		raw, ok := p.Structured["flowSource"]
		if !ok || raw == nil {
			continue
		}
		blob, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		var fs flowSourceCapture
		if err := json.Unmarshal(blob, &fs); err != nil {
			log.Printf("[flow-source] flowSource 解析失败（跳过该页）: %v", err)
			continue
		}
		for _, ch := range fs.Channels {
			label := strings.TrimSpace(ch.Name)
			if label == "" || seenChannel[label] {
				continue
			}
			// 剔除渠道（含其下级渠道）不进入 AI 事实
			if excludedFlowChannels[label] || excludedFlowChannels[strings.TrimSpace(ch.Parent)] {
				continue
			}
			// 二级及以下渠道以「父渠道/本渠道」表达层级，避免与父渠道小计（如站内场域）混淆
			if ch.Level > 1 && strings.TrimSpace(ch.Parent) != "" {
				label = strings.TrimSpace(ch.Parent) + "/" + label
			}
			seenChannel[label] = true
			for _, metric := range flowSourceDigestMetrics {
				v, ok := ch.Metrics[metric]
				if !ok || v == nil {
					continue
				}
				if len(items) >= flowSourceDigestMaxItems {
					return items
				}
				items = append(items, map[string]interface{}{
					"name":  label + "-" + metric,
					"value": formatFlowSourceValue(metric, *v),
					"unit":  "",
				})
			}
			for _, metric := range flowSourceDigestCompareMetrics {
				v, ok := ch.Compare[metric]
				if !ok || v == nil {
					continue
				}
				if len(items) >= flowSourceDigestMaxItems {
					return items
				}
				items = append(items, map[string]interface{}{
					"name":  label + "-" + metric + "环比",
					"value": fmt.Sprintf("%+.1f%%", *v*100),
					"unit":  "",
				})
			}
		}
	}
	return items
}

// injectFlowSourceDigest 把接口捕获的渠道结构追加为一条数据组到 AI 汇总结果中（同名组替换，幂等）。
// 无接口捕获数据时不改动 structured（历史日期、未适配页面保持一致）。
func injectFlowSourceDigest(pages []ocrSummaryPage, structured map[string]interface{}) {
	if structured == nil {
		return
	}
	items := flowSourceDigestItems(pages)
	if len(items) == 0 {
		return
	}
	groups, _ := structured["dataGroups"].([]interface{})
	kept := make([]interface{}, 0, len(groups)+1)
	for _, g := range groups {
		if gm, ok := g.(map[string]interface{}); ok {
			if name, _ := gm["group"].(string); name == flowSourceDigestGroup {
				continue
			}
		}
		kept = append(kept, g)
	}
	structured["dataGroups"] = append(kept, map[string]interface{}{
		"group": flowSourceDigestGroup,
		"items": items,
	})
	log.Printf("[flow-source] 渠道结构数据组已注入：items=%d", len(items))
}
