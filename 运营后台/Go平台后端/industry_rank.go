package main

// =====================================================================
// industry_rank.go 行业榜单快照
// ---------------------------------------------------------------------
// 从客户端采集的 flow_daily 归类数据（merchant_daily_data.raw_json /
// summary_json 中的 dataGroups）解析出「品牌榜/店铺榜/商品榜/子行业排名/
// 热门关键词」等真实行业榜单分组，按用户绑定行业落快照
// （industry_rank_snapshots.rank_json），并做指数运算
// （industry_rank_snapshots.index_json），作为行业数据生成与细分行业分析
// 的真实数据锚点（替代 AI 凭空生成品牌/商品/店铺信息）。
//
// 触发时机：/api/analysis/ocr-summary 入库 source_type=flow_daily 成功后
// 同步调用 buildIndustryRankSnapshot（幂等）。
// =====================================================================

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// rankGroupKey 榜单分组的标准化 key。
type rankGroupKey string

const (
	rankKeyBrand     rankGroupKey = "brand"      // 品牌榜
	rankKeyShop      rankGroupKey = "shop"       // 店铺榜/商家榜单
	rankKeyProduct   rankGroupKey = "product"    // 商品榜
	rankKeySubInd    rankGroupKey = "sub_industry" // 子行业排名
	rankKeyKeyword   rankGroupKey = "keyword"    // 热门关键词
)

// classifyRankGroup 按组名把采集分组归类到标准榜单 key；非榜单分组返回空。
func classifyRankGroup(groupName string) rankGroupKey {
	name := strings.TrimSpace(groupName)
	// 状态/健康类分组不是行业榜单：虽然含「店铺」「商品」字样，但 items 是
	// 星级/排名/数量等状态值（overview「店铺星级与级别」、flow_daily 汇总
	// AI 分组的「商品概况」动销SPU数/件单价等指标行、tab 状态「商品分析」），
	// 混入榜单会污染店铺榜/商品榜/品牌榜，显式排除。
	if strings.Contains(name, "星级") || strings.Contains(name, "概况") || name == "商品分析" || strings.Contains(name, "实时销售") {
		return ""
	}
	switch {
	case strings.Contains(name, "品牌"):
		return rankKeyBrand
	case strings.Contains(name, "子行业"):
		return rankKeySubInd
	case strings.Contains(name, "关键词"):
		return rankKeyKeyword
	case strings.Contains(name, "店铺") || strings.Contains(name, "商家") && strings.Contains(name, "榜"):
		return rankKeyShop
	case strings.Contains(name, "商品"):
		return rankKeyProduct
	}
	// 兜底：名字含「榜/排行/排名」的通用榜单分组
	if strings.Contains(name, "榜") || strings.Contains(name, "排行") || strings.Contains(name, "排名") {
		return rankKeyProduct
	}
	return ""
}

// isDirectCollectGroup 结构化直采分组判定：industry-top 专页脚本直采的条目名有固定后缀
// （商品榜「…｜SPU：xxx｜店铺：yyy」、品牌榜「品牌｜排名：N」），而 AI 归类的 summary 会
// 复述同一批分组却压缩改写条目名（实测「SKG腰部按摩仪G5【长标题】…｜SPU：x｜店铺：y」被
// 改写成「SKG腰部按摩仪G5（SKG京东旗舰店）」）并调整 value 字段顺序 —— 两版 name|value
// 签名与实体键都不同，拼接后同一商品在快照中出现两次（缺 SPU、店铺被塞进括号），污染
// 竞品分析列表。故同 key 存在直采分组时，AI 归类复述分组整体丢弃（与跨来源
// industry_top > flow_daily > overview 的权威度约定一致）。
func isDirectCollectGroup(key rankGroupKey, g flowFactGroup) bool {
	switch key {
	case rankKeyProduct:
		for _, it := range g.Items {
			if strings.Contains(it.Name, "｜SPU：") || strings.Contains(it.Name, "|SPU：") {
				return true
			}
		}
	case rankKeyBrand:
		for _, it := range g.Items {
			if strings.Contains(it.Name, "｜排名：") || strings.Contains(it.Name, "|排名：") {
				return true
			}
		}
	}
	return false
}

// filterRankGroups 从全部采集分组中筛出行业榜单分组，并把同一标准 key 的
// 多个分组（分页采集时每页会归类出同名单独分组）合并为一组：items 按
// name+value 签名去重后顺序拼接，避免榜单第 2..N 页被整体丢弃。
// 同 key 存在结构化直采分组时，仅保留直采分组（见 isDirectCollectGroup）。
func filterRankGroups(groups []flowFactGroup) []flowFactGroup {
	direct := map[rankGroupKey]bool{}
	for _, g := range groups {
		if k := classifyRankGroup(g.Group); k != "" && isDirectCollectGroup(k, g) {
			direct[k] = true
		}
	}
	var order []rankGroupKey
	byKey := map[rankGroupKey]*flowFactGroup{}
	seenItem := map[rankGroupKey]map[string]bool{}
	for _, g := range groups {
		key := classifyRankGroup(g.Group)
		if key == "" {
			continue
		}
		if direct[key] && !isDirectCollectGroup(key, g) {
			log.Printf("[industry_rank] 榜单分组丢弃 AI 归类复述（同 key 已有结构化直采）key=%s group=%s items=%d", key, g.Group, len(g.Items))
			continue
		}
		if _, ok := byKey[key]; !ok {
			ng := g
			byKey[key] = &ng
			order = append(order, key)
			seenItem[key] = map[string]bool{}
		}
		for _, it := range g.Items {
			sig := strings.TrimSpace(it.Name) + "|" + strings.TrimSpace(it.Value)
			if sig == "|" || seenItem[key][sig] {
				continue
			}
			seenItem[key][sig] = true
			byKey[key].Items = append(byKey[key].Items, it)
		}
	}
	var out []flowFactGroup
	for _, key := range order {
		out = append(out, *byKey[key])
	}
	return out
}

// ──────────────────────────────────────────────────────────────────────────────
// 快照规范化：实体级去重 + 行业品牌榜重建（2026-09-14）
//
// filterRankGroups 的 name|value 签名去重挡不住两类重复：同一商品多榜单收录
// （标题变体/指标值不同）与同一竞品店铺多来源收录。另外商智采集页没有独立的
// 「行业品牌榜」——交易概况页的「品牌构成」分组是本店品牌占比（如
// 「奥克斯（AUX）成交金额占比」），不是行业品牌事实，导致 AI 竞品分析拿不到
// 真实品牌池。行业品牌的真实数据埋在商品榜标题里（如「徕芬高速吹风机…」），
// 此处在快照组装前做实体去重，并从商品榜标题提取品牌词聚合为真实行业品牌榜。
// ──────────────────────────────────────────────────────────────────────────────

// rankSkuPattern 商品标题中的 SKU 编号（同 SKU 跨榜单/标题变体去重锚点）。
var rankSkuPattern = regexp.MustCompile(`SKU[:：]\s*(\d{6,})`)

// rankBrandParenPattern 商品标题开头的「品牌（ENGLISH）」注音模式
// （大品牌标题普遍带英文括号，如「奥克斯（AUX）…」「戴森（Dyson）…」）。
var rankBrandParenPattern = regexp.MustCompile(`^([^（(【\s|｜:：]{2,14}?)（[A-Za-z][A-Za-z0-9&\-· ]{0,24}）`)

// rankBrandCategoryChars 品牌候选剔除用品类字黑名单：高频前缀扩展可能把
// 「颈椎按摩仪」这类品类词开头标题误识别为品牌，含这些字的候选一律剔除。
const rankBrandCategoryChars = "仪机器贴罩枕垫棒刷颈腰肩背按摩械耗材"

// isBrandExtRune 品牌词前缀扩展允许的字符：汉字或英文字母。括号/标点/数字
// 一律不扩展，避免「飞科（FLYCO）」类标题把扩展词带到括号里（如「飞科（FLYCO」）。
func isBrandExtRune(ch rune) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= 0x4E00 && ch <= 0x9FFF)
}

// rankEntityKey 榜单条目的实体归一键：商品按 SKU 优先（无 SKU 用归一化标题
// 前 48 字），店铺按「｜」前的店名，其余（品牌/关键词/子行业）按条目名。
func rankEntityKey(key rankGroupKey, it flowFactItem) string {
	name := strings.TrimSpace(it.Name)
	switch key {
	case rankKeyProduct:
		if m := rankSkuPattern.FindStringSubmatch(name); len(m) > 1 {
			return "sku:" + m[1]
		}
		norm := strings.Join(strings.Fields(name), "")
		if r := []rune(norm); len(r) > 48 {
			norm = string(r[:48])
		}
		return "t:" + norm
	case rankKeyShop:
		shop := name
		if i := strings.IndexAny(shop, "｜|"); i >= 0 {
			shop = shop[:i]
		}
		return "s:" + strings.TrimSpace(shop)
	default:
		return "n:" + name
	}
}

// dedupeRankItems 榜单条目实体级去重：保留首次出现（榜单排名靠前优先），
// 丢弃空名条目。
func dedupeRankItems(key rankGroupKey, items []flowFactItem) []flowFactItem {
	if len(items) <= 1 {
		return items
	}
	seen := map[string]bool{}
	out := make([]flowFactItem, 0, len(items))
	for _, it := range items {
		name := strings.TrimSpace(it.Name)
		if name == "" {
			continue
		}
		k := rankEntityKey(key, it)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, it)
	}
	return out
}

// extractProductBrandParen 括号注音模式提取品牌名；括号前超过 6 字的视为
// 「商品名（英文）」结构而非品牌注音，返回空。
func extractProductBrandParen(title string) string {
	m := rankBrandParenPattern.FindStringSubmatch(strings.TrimSpace(title))
	if len(m) < 2 {
		return ""
	}
	b := strings.TrimSpace(m[1])
	if r := []rune(b); len(r) < 2 || len(r) > 6 {
		return ""
	}
	return b
}

// extractBrandWords 从商品标题集合提取品牌词表（去重、最长优先排序）：
//  1. 括号注音模式直接提取；
//  2. 高频前缀贪心扩展——中文标题无分隔符，对 2 字前缀出现 ≥2 次的候选逐字
//     扩展（下一字符频次不下降则继续），收敛于频次峰值即完整品牌词
//     （如「飞利」→「飞利浦」停在下降处），跨行业通用、不硬编码品牌词典。
func extractBrandWords(titles []string) []string {
	set := map[string]bool{}
	for _, t := range titles {
		if b := extractProductBrandParen(t); b != "" {
			set[b] = true
		}
	}
	// 2..8 字前缀频次表
	freq := map[string]int{}
	for _, t := range titles {
		r := []rune(strings.TrimSpace(t))
		seen := map[string]bool{}
		for l := 2; l <= 8 && l <= len(r); l++ {
			pre := string(r[:l])
			if seen[pre] {
				continue
			}
			seen[pre] = true
			freq[pre]++
		}
	}
	for pre, c := range freq {
		if len([]rune(pre)) != 2 || c < 2 {
			continue
		}
		cur, curc := pre, c
		for len([]rune(cur)) < 8 {
			rl := len([]rune(cur))
			nextCnt := map[rune]int{}
			for _, t := range titles {
				r := []rune(strings.TrimSpace(t))
				if len(r) > rl && string(r[:rl]) == cur {
					nextCnt[r[rl]]++
				}
			}
			bn, bc := rune(0), 0
			for ch, n := range nextCnt {
				if !isBrandExtRune(ch) {
					continue
				}
				if n > bc {
					bn, bc = ch, n
				}
			}
			if bn == 0 || bc < curc {
				break // 频次开始下降：已达完整品牌词
			}
			cur, curc = cur+string(bn), bc
		}
		if curc >= 2 {
			set[cur] = true
		}
	}
	// 黑名单剔除：品类字 + 指标类杂项（含数字/括号/标点、SPU/SKU、或以
	// 数/价/率/比/额/量/客 结尾的候选是汇总指标行前缀，不是品牌）
	out := make([]string, 0, len(set))
	for b := range set {
		bad := false
		for _, ch := range rankBrandCategoryChars {
			if strings.ContainsRune(b, ch) {
				bad = true
				break
			}
		}
		if !bad && (strings.ContainsAny(b, "0123456789（(【）】:：|｜%．.，,、；;") ||
			strings.Contains(b, "SPU") || strings.Contains(b, "SKU")) {
			bad = true
		}
		if !bad {
			r := []rune(b)
			if strings.ContainsRune("数价率比额量客", r[len(r)-1]) {
				bad = true
			}
		}
		if !bad {
			out = append(out, b)
		}
	}
	// 最长优先：保证「奥克斯（AUX）」类先于其前缀子串匹配
	sort.Slice(out, func(i, j int) bool {
		return len([]rune(out[i])) > len([]rune(out[j]))
	})
	return out
}

// buildBrandRankFromProducts 从去重后的商品榜标题聚合真实行业品牌榜：
// name=品牌名，value=「上榜商品: N」（N=该品牌去重商品数），按商品数降序。
// 品牌榜条目数与商品榜覆盖直接相关，真实主体有几个输出几个。
func buildBrandRankFromProducts(products []flowFactItem) []flowFactItem {
	if len(products) == 0 {
		return nil
	}
	titles := make([]string, 0, len(products))
	for _, it := range products {
		titles = append(titles, it.Name)
	}
	words := extractBrandWords(titles)
	if len(words) == 0 {
		return nil
	}
	cnt := map[string]int{}
	for _, t := range titles {
		t = strings.TrimSpace(t)
		for _, w := range words { // 最长优先
			if strings.HasPrefix(t, w) {
				cnt[w]++
				break
			}
		}
	}
	type brandCount struct {
		name string
		n    int
	}
	arr := make([]brandCount, 0, len(cnt))
	for b, n := range cnt {
		if n >= 2 { // 至少 2 个上榜商品才算行业活跃品牌
			arr = append(arr, brandCount{b, n})
		}
	}
	sort.Slice(arr, func(i, j int) bool {
		if arr[i].n != arr[j].n {
			return arr[i].n > arr[j].n
		}
		return arr[i].name < arr[j].name
	})
	items := make([]flowFactItem, 0, len(arr))
	for _, bc := range arr {
		items = append(items, flowFactItem{
			Name:  bc.name,
			Value: fmt.Sprintf("上榜商品: %d", bc.n),
		})
	}
	return items
}

// normalizeRankGroups 快照组装前规范化：
//  1. 各榜单组实体级去重（商品按 SKU/标题、店铺按店名、其余按条目名）；
//  2. 品牌榜重建——原「品牌构成」组为本店品牌占比数据（条目名含「占比/构成」）
//     时，用商品榜提取的真实行业品牌榜替换；提取失败则丢弃无效组（brand 维度
//     缺失时综合指数权重自动均摊到其余维度）。
func normalizeRankGroups(groups []flowFactGroup) []flowFactGroup {
	for i := range groups {
		groups[i].Items = dedupeRankItems(classifyRankGroup(groups[i].Group), groups[i].Items)
	}
	var products []flowFactItem
	brandIdx := -1
	for i, g := range groups {
		switch classifyRankGroup(g.Group) {
		case rankKeyProduct:
			products = append(products, g.Items...)
		case rankKeyBrand:
			brandIdx = i
		}
	}
	if brandIdx < 0 || len(products) == 0 {
		return groups
	}
	invalid := false
	for _, it := range groups[brandIdx].Items {
		if strings.Contains(it.Name, "占比") || strings.Contains(it.Name, "构成") {
			invalid = true
			break
		}
	}
	if !invalid {
		return groups // 已是真实品牌榜（未来采集到独立品牌榜页时），保留
	}
	if brands := buildBrandRankFromProducts(products); len(brands) > 0 {
		log.Printf("[industry_rank] 品牌榜重建: 原品牌构成 %d 条（本店占比）→ 商品榜提取 %d 个真实品牌", len(groups[brandIdx].Items), len(brands))
		groups[brandIdx] = flowFactGroup{Group: "行业品牌榜（商品榜提取）", Items: brands}
	} else {
		log.Printf("[industry_rank] 品牌榜重建: 原品牌构成 %d 条（本店占比）且商品榜无可提取品牌，丢弃", len(groups[brandIdx].Items))
		groups = append(groups[:brandIdx], groups[brandIdx+1:]...)
	}
	return groups
}

// normalizeSnapshotGroups 对最终快照分组（含按 key 合并进来的既有快照分组）
// 应用与采集分组同一套规范化。修复（2026-09-14）之前落库的旧快照中，
// 「品牌构成」组仍是本店品牌占比数据，合并时会原样带出，落库前统一清洗。
func normalizeSnapshotGroups(groups []rankSnapshotGroup) []rankSnapshotGroup {
	in := make([]flowFactGroup, 0, len(groups))
	for _, g := range groups {
		in = append(in, flowFactGroup{Group: g.Label, Items: g.Items})
	}
	out := normalizeRankGroups(in)
	res := make([]rankSnapshotGroup, 0, len(out))
	for _, g := range out {
		res = append(res, rankSnapshotGroup{Key: string(classifyRankGroup(g.Group)), Label: g.Group, Items: g.Items})
	}
	return res
}

// rankSnapshot 榜单快照（rank_json 结构）。
type rankSnapshot struct {
	FactDate   string           `json:"fact_date"`
	SourceType string           `json:"source_type"`
	Groups     []rankSnapshotGroup `json:"groups"`
}

// rankSnapshotGroup 单个榜单分组（保留采集指标原样）。
type rankSnapshotGroup struct {
	Key   string           `json:"key"`
	Label string           `json:"label"`
	Items []flowFactItem   `json:"items"`
}

// rankIndexes 指数运算结果（index_json 结构）。
type rankIndexes struct {
	BrandIndex       float64 `json:"brand_index,omitempty"`
	ShopIndex        float64 `json:"shop_index,omitempty"`
	ProductIndex     float64 `json:"product_index,omitempty"`
	SubIndustryIndex float64 `json:"sub_industry_index,omitempty"`
	OverallIndex     float64 `json:"overall_index,omitempty"`
}

// buildIndustryRankSnapshot 解析并落库行业榜单快照（幂等，无绑定/无榜单分组时静默跳过）。
// 在 ocr_summary 入库成功后调用。sourceType 为数据来源（flow_daily / overview /
// industry_top）：同一 (merchant, industry, fact_date) 下多来源分组按 key 合并 ——
// 同 key 冲突时按来源权威度取舍：industry_top（行业榜单专页，结构化直采 SPU Top20，
// 商品榜权威来源）> flow_daily（品牌/商品/关键词榜归类来源）> overview（仅补充
// flow_daily 未覆盖的 key，其「行竞分析-行业成交TOP店铺」是行业竞品店铺的唯一
// 真实来源）；同源重采以最新数据替换，保证多类榜单共存于同一快照、互不覆盖。
func (a *app) buildIndustryRankSnapshot(merchantID, shopID, factDate, sourceType string, rawJSON, summaryJSON []byte) {
	if merchantID == "" || factDate == "" {
		return
	}
	// 行业归属：按 merchant_id 查用户行业绑定（约定 用户=商户=店铺集合，一个商户一个用户绑定）。
	var industryCode, industryName string
	if err := a.db.QueryRow(`SELECT industry_code, industry_name FROM user_industry_bindings WHERE merchant_id = ? LIMIT 1`, merchantID).Scan(&industryCode, &industryName); err != nil || industryCode == "" {
		return // 未绑定行业，无法归属快照
	}

	// 规范化（2026-09-14）：实体级去重 + 无效品牌榜（本店占比）重建为真实行业品牌榜
	groups := normalizeRankGroups(filterRankGroups(collectFlowGroups(rawJSON, summaryJSON)))
	if len(groups) == 0 {
		return // 本批数据不含行业榜单分组（或规范化后无有效榜单）
	}

	// 跨来源行业口径一致（2026-09-14）：优先沿用该商户最近一次 flow_daily 快照的
	// 采集行业。overview 等附加页的「我的行业」条目位于「店铺星级与级别」等被
	// classifyRankGroup 排除的状态分组中，filterRankGroups 后不存在，若直接回退
	// 平台绑定，会与 flow_daily 快照（按采集行业归档）归属到不同 industry_code 行，
	// UPSERT 无法命中、按 key 合并失效（竞品店铺榜丢失）。
	var prevIndustryCode string
	if err := a.db.QueryRow(`SELECT industry_code FROM industry_rank_snapshots
		WHERE source_merchant_id = ? AND rank_json LIKE '%"source_type":"flow_daily"%'
		ORDER BY fact_date DESC LIMIT 1`, merchantID).Scan(&prevIndustryCode); err == nil && prevIndustryCode != "" {
		if prevIndustryCode != industryCode {
			log.Printf("[industry_rank] 快照行业沿用最近 flow_daily 采集口径: merchant=%s 平台绑定=%s(%s) → 采集行业=%s", merchantID, industryName, industryCode, prevIndustryCode)
		}
		industryCode = prevIndustryCode
	} else {
		// 无 flow_daily 快照（首次归属）：按采集数据为准（2026-09-11 约定：商智后台
		// 「我的行业」与平台绑定冲突时，快照按采集数据实际行业归档，避免饰品数据
		// 污染家电等行业快照空间）。「我的行业」值精确匹配平台类目时用类目 code；
		// 匹配不到（商智行业命名与类目体系不一致）时用 sz_ 前缀的商智行业名作为
		// 归属 code，消费端经 effectiveIndustryBinding 以同一 code 取榜单，两端自洽。
	snapshotIndustry:
		for _, g := range groups {
			for _, it := range g.Items {
				myInd := strings.TrimSpace(it.Name)
				if myInd != "我的行业" {
					continue
				}
				val := strings.TrimSpace(it.Value)
				if val == "" {
					continue
				}
				var catCode string
				_ = a.db.QueryRow(`SELECT industry_code FROM industry_catalog WHERE industry_name = ? AND is_active = 1 ORDER BY sort_order LIMIT 1`, val).Scan(&catCode)
				if catCode == "" {
					catCode = "sz_" + val
				}
				if catCode != industryCode {
					log.Printf("[industry_rank] WARN 行业冲突，快照以采集行业归档: merchant=%s 平台绑定=%s(%s) → 采集行业=%s", merchantID, industryName, industryCode, catCode)
				}
				industryCode = catCode
				break snapshotIndustry
			}
		}
	}

	// 组装 rank_json：本次来源分组 + 既有快照按 key 合并
	snap := rankSnapshot{
		FactDate:   factDate,
		SourceType: sourceType,
		Groups:     make([]rankSnapshotGroup, 0, len(groups)),
	}
	newSrcRank := 0
	switch sourceType {
	case "industry_top": // 行业榜单专页（结构化直采 SPU Top20）：商品榜权威来源，优先级最高
		newSrcRank = 3
	case "flow_daily":
		newSrcRank = 2
	case "overview":
		newSrcRank = 1
	}
	// 既有快照（同 merchant+industry+fact_date）：存在时做按 key 合并
	existingJSON := ""
	_ = a.db.QueryRow(`SELECT COALESCE(rank_json,'') FROM industry_rank_snapshots
		WHERE source_merchant_id = ? AND industry_code = ? AND fact_date = ?`,
		merchantID, industryCode, factDate).Scan(&existingJSON)
	var ex rankSnapshot
	if json.Unmarshal([]byte(existingJSON), &ex) == nil && len(ex.Groups) > 0 {
		exSrcRank := 0
		switch {
		case strings.Contains(ex.SourceType, "industry_top"): // 合并来源含行业榜单专页：商品榜权威分组优先保留
			exSrcRank = 3
		case strings.Contains(ex.SourceType, "flow_daily"):
			exSrcRank = 2
		case strings.Contains(ex.SourceType, "overview"):
			exSrcRank = 1
		}
		exByKey := map[string]rankSnapshotGroup{}
		for _, eg := range ex.Groups {
			exByKey[eg.Key] = eg
		}
		for _, g := range groups {
			key := string(classifyRankGroup(g.Group))
			// 同 key 冲突：来源优先级高者胜（flow_daily 品牌榜/商品榜优先，
			// overview 行竞店铺榜补充 flow_daily 未覆盖的店铺维度）
			if eg, ok := exByKey[key]; ok && exSrcRank > newSrcRank {
				snap.Groups = append(snap.Groups, eg)
				continue
			}
			snap.Groups = append(snap.Groups, rankSnapshotGroup{Key: key, Label: g.Group, Items: g.Items})
		}
		// 既有快照中本次来源未覆盖的 key 原样保留
		for _, eg := range ex.Groups {
			dup := false
			for _, ng := range snap.Groups {
				if ng.Key == eg.Key {
					dup = true
					break
				}
			}
			if !dup {
				snap.Groups = append(snap.Groups, eg)
			}
		}
		// SourceType 合并（来源透明化，仅记录用）
		srcSet := map[string]bool{sourceType: true}
		for _, s := range strings.Split(ex.SourceType, "+") {
			if s = strings.TrimSpace(s); s != "" {
				srcSet[s] = true
			}
		}
		var srcs []string
		for _, c := range []string{"industry_top", "flow_daily", "overview"} {
			if srcSet[c] {
				srcs = append(srcs, c)
				delete(srcSet, c)
			}
		}
		for s := range srcSet {
			srcs = append(srcs, s)
		}
		snap.SourceType = strings.Join(srcs, "+")
	} else {
		for _, g := range groups {
			key := classifyRankGroup(g.Group)
			snap.Groups = append(snap.Groups, rankSnapshotGroup{
				Key:   string(key),
				Label: g.Group,
				Items: g.Items,
			})
		}
	}
	// 落库前统一清洗（含合并进来的旧快照分组，兼容修复前的存量数据）；
	// 清洗后无有效分组时不落库，避免用空快照覆盖既有数据
	snap.Groups = normalizeSnapshotGroups(snap.Groups)
	if len(snap.Groups) == 0 {
		log.Printf("[industry_rank] 规范化后无有效榜单分组，跳过落库 industry=%s date=%s source=%s", industryCode, factDate, sourceType)
		return
	}
	rankJSON, _ := json.Marshal(snap)

	// 指数运算
	idx := computeRankIndexes(snap)
	indexJSON, _ := json.Marshal(idx)

	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	id, err := randomToken(12)
	if err != nil {
		log.Printf("[industry_rank] 生成 id 失败: %v", err)
		return
	}
	id = "irs_" + id
	_, err = a.db.Exec(`INSERT INTO industry_rank_snapshots
		(id, industry_code, fact_date, source_merchant_id, source_shop_id, rank_json, index_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			source_merchant_id = VALUES(source_merchant_id),
			source_shop_id = VALUES(source_shop_id),
			rank_json = VALUES(rank_json),
			index_json = VALUES(index_json),
			updated_at = VALUES(updated_at)`,
		id, industryCode, factDate, merchantID, shopID, string(rankJSON), string(indexJSON), now, now)
	if err != nil {
		log.Printf("[industry_rank] 落库快照失败 industry=%s date=%s: %v", industryCode, factDate, err)
		return
	}
	log.Printf("[industry_rank] 榜单快照已更新 industry=%s date=%s source=%s groups=%d", industryCode, factDate, snap.SourceType, len(snap.Groups))
}

// getMerchantLatestRankIndustry 查询商户最近一次采集快照的行业归属（以采集数据
// 实际行业为准）。返回 (industryCode, industryName, ok)；industryName 取快照中
// 「我的行业」值，缺失时回退类目表标准名，再缺失回退 code 本身。
func (a *app) getMerchantLatestRankIndustry(merchantID string) (string, string, bool) {
	if merchantID == "" {
		return "", "", false
	}
	var code string
	var rankJSON []byte
	err := a.db.QueryRow(`SELECT industry_code, rank_json FROM industry_rank_snapshots
		WHERE source_merchant_id = ? ORDER BY fact_date DESC LIMIT 1`, merchantID).Scan(&code, &rankJSON)
	if err != nil || code == "" {
		return "", "", false
	}
	name := ""
	var snap rankSnapshot
	if json.Unmarshal(rankJSON, &snap) == nil {
		for _, g := range snap.Groups {
			for _, it := range g.Items {
				if strings.TrimSpace(it.Name) == "我的行业" && strings.TrimSpace(it.Value) != "" {
					name = strings.TrimSpace(it.Value)
				}
			}
		}
	}
	if name == "" {
		_ = a.db.QueryRow(`SELECT industry_name FROM industry_catalog WHERE industry_code = ? LIMIT 1`, code).Scan(&name)
	}
	return code, name, true
}

// effectiveIndustryBinding 行业冲突时以采集数据为准（2026-09-11 约定）：若该商户
// 最近一次采集快照归属行业与平台绑定行业不一致（商智后台「我的行业」为准），
// 返回以采集行业构造的虚拟绑定（不改写绑定表）；无快照或行业一致时原样返回。
func (a *app) effectiveIndustryBinding(binding *userIndustryBinding) *userIndustryBinding {
	if binding == nil || binding.MerchantID == "" {
		return binding
	}
	code, name, ok := a.getMerchantLatestRankIndustry(binding.MerchantID)
	if !ok || code == "" || code == binding.IndustryCode {
		return binding
	}
	if name == "" {
		name = code
	}
	log.Printf("[industry] WARN 行业冲突，以采集数据为准: merchant=%s 平台绑定=%s(%s) → 采集行业=%s(%s)",
		binding.MerchantID, binding.IndustryName, binding.IndustryCode, name, code)
	nb := *binding
	nb.IndustryCode = code
	nb.IndustryName = name
	return &nb
}

// hasIndustryRankSnapshot 判断该商户是否已有指定行业的真实榜单快照。
// 按采集归属商户隔离（2026-09-13 用户数据隔离约定）：A 商户的快照不作为 B 商户的生成门槛。
func (a *app) hasIndustryRankSnapshot(merchantID, industryCode string) bool {
	if merchantID == "" || industryCode == "" {
		return false
	}
	var one int
	err := a.db.QueryRow(`SELECT 1 FROM industry_rank_snapshots WHERE industry_code = ? AND source_merchant_id = ? LIMIT 1`, industryCode, merchantID).Scan(&one)
	return err == nil
}

// getLatestIndustryRankSnapshot 读取该商户在指定行业最近一张榜单快照；无则返回 nil。
// 只取 source_merchant_id = merchantID 的快照，跨商户互不可见。
func (a *app) getLatestIndustryRankSnapshot(merchantID, industryCode string) (*rankSnapshot, *rankIndexes, error) {
	if merchantID == "" || industryCode == "" {
		return nil, nil, nil
	}
	var factDate string
	var rankJSON, indexJSON []byte
	err := a.db.QueryRow(`SELECT fact_date, COALESCE(rank_json,''), COALESCE(index_json,'') FROM industry_rank_snapshots
		WHERE industry_code = ? AND source_merchant_id = ? ORDER BY fact_date DESC LIMIT 1`, industryCode, merchantID).Scan(&factDate, &rankJSON, &indexJSON)
	if err != nil {
		if err.Error() == "sql: no rows in result set" {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var snap rankSnapshot
	var idx rankIndexes
	if json.Unmarshal(rankJSON, &snap) != nil {
		snap = rankSnapshot{FactDate: factDate}
	}
	if json.Unmarshal(indexJSON, &idx) != nil {
		idx = rankIndexes{}
	}
	if snap.FactDate == "" {
		snap.FactDate = factDate
	}
	return &snap, &idx, nil
}

// fetchIndustryRankContext 构造【行业榜单真实数据】上下文文本，注入行业数据生成提示词。
// 只使用该商户自己的采集快照（用户数据隔离）。返回可读文本；无快照时返回空串（调用方据此决定是否允许生成）。
func (a *app) fetchIndustryRankContext(merchantID, industryCode string) string {
	snap, idx, err := a.getLatestIndustryRankSnapshot(merchantID, industryCode)
	if err != nil || snap == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("【行业榜单真实数据】数据日期 %s（来自店铺数据·行业榜单的客户端真实采集，严禁虚构榜单之外的品牌/商品/店铺）：\n", snap.FactDate))
	for _, g := range snap.Groups {
		sb.WriteString(fmt.Sprintf("- %s：", g.Label))
		if len(g.Items) == 0 {
			sb.WriteString("（无明细）\n")
			continue
		}
		parts := make([]string, 0, len(g.Items))
		for _, it := range g.Items {
			name := strings.TrimSpace(it.Name)
			if name == "" {
				continue
			}
			if v := strings.TrimSpace(it.Value); v != "" {
				parts = append(parts, name+"（"+v+it.Unit+"）")
			} else {
				parts = append(parts, name)
			}
		}
		if len(parts) == 0 {
			sb.WriteString("（无明细）\n")
			continue
		}
		sb.WriteString(strings.Join(parts, "、"))
		sb.WriteString("\n")
	}
	if idx != nil && (idx.OverallIndex > 0 || idx.BrandIndex > 0) {
		sb.WriteString(fmt.Sprintf("【榜单指数】品牌指数 %.0f / 店铺指数 %.0f / 商品指数 %.0f / 综合指数 %.0f（0-100，由真实榜单指标归一化计算）\n",
			idx.BrandIndex, idx.ShopIndex, idx.ProductIndex, idx.OverallIndex))
	}
	return sb.String()
}

// ---- 指数运算 ----

var rankNumCleanRe = regexp.MustCompile(`[^\d.\-]`)

// parseRankNum 从采集指标值中解析数值（去千分位/百分比/单位），失败返回 0。
func parseRankNum(v string) float64 {
	v = rankNumCleanRe.ReplaceAllString(strings.TrimSpace(v), "")
	if v == "" || v == "-" || v == "." {
		return 0
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return n
}

// rankNums 从分组 items 中提取全部数值（去零值）。
func rankNums(items []flowFactItem) []float64 {
	var nums []float64
	for _, it := range items {
		if n := parseRankNum(it.Value); n > 0 {
			nums = append(nums, n)
		}
	}
	return nums
}

// minMaxIndex 把一组数值 min-max 归一化到 0-100。
// 单值/全等值返回 50（中间位）；无数值返回 0。
func minMaxIndex(nums []float64) float64 {
	if len(nums) == 0 {
		return 0
	}
	min, max := nums[0], nums[0]
	for _, n := range nums[1:] {
		if n < min {
			min = n
		}
		if n > max {
			max = n
		}
	}
	if max <= min {
		return 50
	}
	return 100.0 * (1 - (max-nums[0])/(max-min))
}

// computeRankIndexes 对榜单快照做指数运算：各榜单数值 min-max 归一化到 0-100，
// 综合指数 = 品牌/店铺/商品 加权（缺某榜时权重均摊到其余）。
func computeRankIndexes(snap rankSnapshot) rankIndexes {
	vals := map[rankGroupKey]float64{}
	for _, g := range snap.Groups {
		key := rankGroupKey(g.Key)
		if key == rankKeyKeyword || key == rankKeySubInd {
			continue // 关键词/子行业不参与综合指数
		}
		if n := minMaxIndex(rankNums(g.Items)); n > 0 {
			vals[key] = n
		}
	}
	idx := rankIndexes{}
	idx.BrandIndex = vals[rankKeyBrand]
	idx.ShopIndex = vals[rankKeyShop]
	idx.ProductIndex = vals[rankKeyProduct]
	if v, ok := vals[rankKeySubInd]; ok {
		idx.SubIndustryIndex = v
	}
	// 综合指数：品牌30% + 店铺30% + 商品40%，缺失维度权重均摊
	weights := map[rankGroupKey]float64{rankKeyBrand: 0.3, rankKeyShop: 0.3, rankKeyProduct: 0.4}
	var wSum, acc float64
	for k, w := range weights {
		if v, ok := vals[k]; ok && v > 0 {
			acc += v * w
			wSum += w
		}
	}
	if wSum > 0 {
		idx.OverallIndex = acc / wSum
	}
	return idx
}

// sortRankGroups 按标准 key 固定顺序输出分组（品牌→店铺→商品→子行业→关键词），便于展示稳定。
func sortRankGroups(groups []rankSnapshotGroup) {
	order := map[string]int{string(rankKeyBrand): 0, string(rankKeyShop): 1, string(rankKeyProduct): 2, string(rankKeySubInd): 3, string(rankKeyKeyword): 4}
	sort.SliceStable(groups, func(i, j int) bool {
		oi, oj := order[groups[i].Key], order[groups[j].Key]
		if oi != oj {
			return oi < oj
		}
		return groups[i].Label < groups[j].Label
	})
}

// ──────────────────────────────────────────────────────────────────────────────
// 采集真实性列表（2026-09-18）
//
// 「行业商机-热门商品深度分析」与「竞品分析-主要竞品」两张表格历史上由 AI 生成，
// 其中 参考价/月销/份额/增长/评分/卖点 等字段在采集数据里并不存在（采集的行业商品榜
// 只有 成交金额/成交单量/访客数/浏览量/搜索点击次数/排名较上期），AI 只能编造。
// 现改为：两张表格一律由客户端采集的「商智行业榜单-热销商品榜」（快照商品榜分组，
// 来源 industry_top）的真实条目组装，AI 只保留文字分析；采集侧无商品榜时置为空数组
// （前端不渲染表格），绝不放行 AI 编造内容。
// ──────────────────────────────────────────────────────────────────────────────

// rankProductRow 商品榜条目解析结果：字段与采集指标一一对应，不含任何推算值。
type rankProductRow struct {
	Name         string `json:"name"`          // 商品标题（采集原文）
	Brand        string `json:"brand"`         // 品牌（标题注音/前缀或店铺名提取）
	Shop         string `json:"shop"`          // 上榜店铺（采集原文）
	Gmv          string `json:"gmv"`           // 成交金额
	Orders       string `json:"orders"`        // 成交单量
	Visitors     string `json:"visitors"`      // 访客数
	Views        string `json:"views"`         // 浏览量
	SearchClicks string `json:"search_clicks"` // 搜索点击次数
	RankChange   string `json:"rank_change"`   // 排名较上期
}

// rankShopSuffixPattern 店铺名尾部业态词，用于从店铺名兜底提取品牌
// （如「SKG官方旗舰店」→「SKG」）。
var rankShopSuffixPattern = regexp.MustCompile(`(官方)?(旗舰店|专卖店|专营店|自营店|店)$`)

// parseRankProductItem 解析商品榜条目：Name 形如
// 「商品标题 【规格】｜SPU：xxx｜店铺：xxx」，Value 形如
// 「成交金额 ￥2万~￥4万；成交单量 10~50；…；排名较上期 上升5位」。
func parseRankProductItem(it flowFactItem) (rankProductRow, bool) {
	segs := strings.Split(strings.TrimSpace(it.Name), "｜")
	row := rankProductRow{Name: strings.TrimSpace(segs[0])}
	if row.Name == "" {
		return rankProductRow{}, false
	}
	for _, s := range segs[1:] {
		if i := strings.Index(s, "："); i > 0 && strings.TrimSpace(s[:i]) == "店铺" {
			row.Shop = strings.TrimSpace(s[i+len("："):])
		}
	}
	for _, seg := range strings.Split(it.Value, "；") {
		seg = strings.TrimSpace(seg)
		k, v := seg, ""
		if i := strings.Index(seg, " "); i > 0 {
			k, v = seg[:i], strings.TrimSpace(seg[i+1:])
		}
		switch k {
		case "成交金额":
			row.Gmv = v
		case "成交单量":
			row.Orders = v
		case "访客数":
			row.Visitors = v
		case "浏览量":
			row.Views = v
		case "搜索点击次数":
			row.SearchClicks = v
		case "排名较上期":
			row.RankChange = v
		}
	}
	return row, true
}

// brandFromShopRank 从店铺名兜底提取品牌：去掉商智的「竞品」标记与业态后缀。
func brandFromShopRank(shop string) string {
	s := strings.TrimSuffix(strings.TrimSpace(shop), "竞品")
	for i := 0; i < 2; i++ {
		loc := rankShopSuffixPattern.FindStringIndex(s)
		if loc == nil || loc[1] != len(s) {
			break
		}
		s = s[:loc[0]]
	}
	return strings.TrimSpace(s)
}

// realRankProducts 读取该商户最新榜单快照中商品榜分组的真实商品行（保持榜单顺序）。
// 无快照/无商品榜时返回空切片（调用方据此清空列表，而不是放行 AI 生成内容）。
func (a *app) realRankProducts(merchantID, industryCode string) []rankProductRow {
	rows := []rankProductRow{}
	if merchantID == "" || industryCode == "" {
		return rows
	}
	snap, _, err := a.getLatestIndustryRankSnapshot(merchantID, industryCode)
	if err != nil || snap == nil {
		return rows
	}
	var items []flowFactItem
	for _, g := range snap.Groups {
		if rankGroupKey(g.Key) == rankKeyProduct {
			items = append(items, g.Items...)
		}
	}
	if len(items) == 0 {
		return rows
	}
	// 品牌提取：优先标题括号注音，其次跨榜单标题统计出的品牌词（最长优先），
	// 最后回退店铺名，全部来自采集原文，不做任何凭空推测。
	titles := make([]string, 0, len(items))
	for _, it := range items {
		titles = append(titles, it.Name)
	}
	brandWords := extractBrandWords(titles)
	for _, it := range items {
		row, ok := parseRankProductItem(it)
		if !ok {
			continue
		}
		row.Brand = extractProductBrandParen(row.Name)
		if row.Brand == "" {
			for _, b := range brandWords {
				if strings.HasPrefix(row.Name, b) {
					row.Brand = b
					break
				}
			}
		}
		if row.Brand == "" {
			row.Brand = brandFromShopRank(row.Shop)
		}
		rows = append(rows, row)
	}
	return rows
}

// ──────────────────────────────────────────────────────────────────────────────
// 品牌汇总列表（2026-09-19）
//
// 「行业商机」章节参与分析的数据与列表由商品维度改为品牌维度：同一品牌的上榜商品
// 合并为一行（不重复出现），成交金额/成交单量/访客数/浏览量/搜索点击次数按区间
// 上下限分别求和，排名较上期取该品牌最佳名次变化，另附「上榜商品数」。
// 竞品分析章节仍使用商品明细（realRankProducts）。
// ──────────────────────────────────────────────────────────────────────────────

// rankBrandRow 品牌行：优先来自客户端采集的「行业品牌榜」（真实名次+指标），
// 无品牌榜数据时回退为该商户商品榜按品牌聚合的结果，指标口径与采集原文一致。
type rankBrandRow struct {
	Brand        string `json:"brand"`         // 品牌（品牌榜原文 / 商品标题·店铺名提取）
	Rank         string `json:"rank,omitempty"` // 品牌榜名次（仅真实品牌榜采集条目有值）
	ProductCount int    `json:"product_count"` // 上榜商品数（去重后；无商品榜聚合时为 0）
	Gmv          string `json:"gmv"`           // 成交金额（区间求和）
	Orders       string `json:"orders"`        // 成交单量（区间求和）
	Visitors     string `json:"visitors"`      // 访客数（区间求和）
	Views        string `json:"views"`         // 浏览量（区间求和）
	SearchClicks string `json:"search_clicks"` // 搜索点击次数（区间求和）
	RankChange   string `json:"rank_change"`   // 排名较上期（该品牌最佳名次变化）
}

// rankMetricRangeSplitRe 采集区间值的分隔符（如「￥2万~￥4万」「10~50」）。
var rankMetricRangeSplitRe = regexp.MustCompile(`[~～至]`)

// rankMetricNumRe 采集指标值中的数值（含千分位与小数）。
var rankMetricNumRe = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)

// parseRankMetricSingle 解析单个数值片段（识别「万/千」量级），无数值返回 false。
func parseRankMetricSingle(s string) (float64, bool) {
	m := rankMetricNumRe.FindString(s)
	if m == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	if err != nil {
		return 0, false
	}
	switch {
	case strings.Contains(s, "万"):
		n *= 10000
	case strings.Contains(s, "千"):
		n *= 1000
	}
	return n, true
}

// parseRankMetricInterval 解析采集指标值为区间 [low,high]；缺失值（空/「-」）返回 false。
func parseRankMetricInterval(v string) (float64, float64, bool) {
	s := strings.TrimSpace(v)
	if s == "" || s == "-" || s == "—" {
		return 0, 0, false
	}
	var nums []float64
	for _, p := range rankMetricRangeSplitRe.Split(s, -1) {
		if n, ok := parseRankMetricSingle(p); ok {
			nums = append(nums, n)
		}
	}
	if len(nums) == 0 {
		return 0, 0, false
	}
	low, high := nums[0], nums[0]
	for _, n := range nums[1:] {
		if n < low {
			low = n
		}
		if n > high {
			high = n
		}
	}
	return low, high, true
}

// formatRankMetricNum 数值回格式化为商智风格：≥1万用「万」（最多 1 位小数），否则千分位整数。
func formatRankMetricNum(n float64) string {
	if n >= 10000 {
		s := strconv.FormatFloat(n/10000, 'f', 1, 64)
		s = strings.TrimSuffix(strings.TrimSuffix(s, "0"), ".")
		return s + "万"
	}
	return addThousands(strconv.FormatInt(int64(math.Round(n)), 10))
}

// addThousands 整数串加千分位。
func addThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// rankMetricSum 同一指标在多个商品上的区间求和累加器。
type rankMetricSum struct {
	low, high float64
	seen      bool
}

// add 累加一个采集指标值；解析失败（缺失值）直接跳过。
func (s *rankMetricSum) add(v string) {
	lo, hi, ok := parseRankMetricInterval(v)
	if !ok {
		return
	}
	if s.seen {
		s.low, s.high = s.low+lo, s.high+hi
		return
	}
	s.low, s.high, s.seen = lo, hi, true
}

// text 输出求和结果：单值输出单值，区间输出「下限~上限」；全部缺失返回空串。
func (s *rankMetricSum) text(currency bool) string {
	if !s.seen {
		return ""
	}
	prefix := ""
	if currency {
		prefix = "￥"
	}
	if math.Abs(s.high-s.low) < 1e-9 {
		return prefix + formatRankMetricNum(s.low)
	}
	return prefix + formatRankMetricNum(s.low) + "~" + prefix + formatRankMetricNum(s.high)
}

// rankChangeScore 排名变化的优劣评分（越大越好）：上升N=1000+N、新入榜=500、
// 持平=0、下降N=-N；空值返回 false。
func rankChangeScore(v string) (int, bool) {
	s := strings.TrimSpace(v)
	if s == "" || s == "-" || s == "—" {
		return 0, false
	}
	switch {
	case strings.Contains(s, "新"):
		return 500, true
	case strings.Contains(s, "升"):
		return 1000 + int(parseRankNum(s)), true
	case strings.Contains(s, "降") || strings.Contains(s, "跌"):
		return -int(parseRankNum(s)), true
	}
	return 0, true
}

// aggregateRankBrands 把商品榜真实行按品牌聚合为品牌行（同品牌仅一行）：
// 指标区间求和、排名较上期取最佳、按成交金额上限降序排列。
func aggregateRankBrands(products []rankProductRow) []rankBrandRow {
	rows := []rankBrandRow{}
	if len(products) == 0 {
		return rows
	}
	type brandAgg struct {
		row          rankBrandRow
		gmv          rankMetricSum
		orders       rankMetricSum
		visitors     rankMetricSum
		views        rankMetricSum
		searchClicks rankMetricSum
		change       string
		changeScore  int
	}
	aggs := map[string]*brandAgg{}
	var keys []string
	for _, p := range products {
		brand := strings.TrimSpace(p.Brand)
		if brand == "" {
			brand = "其他品牌"
		}
		ag, ok := aggs[brand]
		if !ok {
			ag = &brandAgg{}
			aggs[brand] = ag
			keys = append(keys, brand)
		}
		ag.row.Brand = brand
		ag.row.ProductCount++
		ag.gmv.add(p.Gmv)
		ag.orders.add(p.Orders)
		ag.visitors.add(p.Visitors)
		ag.views.add(p.Views)
		ag.searchClicks.add(p.SearchClicks)
		if sc, ok := rankChangeScore(p.RankChange); ok && (ag.change == "" || sc > ag.changeScore) {
			ag.change, ag.changeScore = strings.TrimSpace(p.RankChange), sc
		}
	}
	sort.SliceStable(keys, func(i, j int) bool {
		ai, aj := aggs[keys[i]], aggs[keys[j]]
		if ai.gmv.high != aj.gmv.high {
			return ai.gmv.high > aj.gmv.high
		}
		if ai.row.ProductCount != aj.row.ProductCount {
			return ai.row.ProductCount > aj.row.ProductCount
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		ag := aggs[k]
		ag.row.Gmv = ag.gmv.text(true)
		ag.row.Orders = ag.orders.text(false)
		ag.row.Visitors = ag.visitors.text(false)
		ag.row.Views = ag.views.text(false)
		ag.row.SearchClicks = ag.searchClicks.text(false)
		ag.row.RankChange = ag.change
		rows = append(rows, ag.row)
	}
	return rows
}

// hasBrandMetrics 品牌行是否携带采集指标/名次：用于把采集的「行业品牌榜」真实条目与
// 「商品榜提取」兜底分组的纯品牌名条目（name=品牌、value=「上榜商品: N」）区分开，
// 后者不含任何指标，不能当作品牌榜真实数据使用。
func (r rankBrandRow) hasMetrics() bool {
	return r.Rank != "" || r.Gmv != "" || r.Orders != "" || r.Visitors != "" ||
		r.Views != "" || r.SearchClicks != "" || r.RankChange != ""
}

// parseRankBrandItem 解析品牌榜条目：Name 形如「品牌名｜排名：3」（与商品榜条目的
// 「标题｜SPU：x｜店铺：y」同构），Value 形如
// 「成交金额 ￥8,000~￥1万；成交单量 10~50；…；排名较上期 上升2位」，键名与商品榜一致。
func parseRankBrandItem(it flowFactItem) (rankBrandRow, bool) {
	segs := strings.Split(strings.TrimSpace(it.Name), "｜")
	row := rankBrandRow{Brand: strings.TrimSpace(segs[0])}
	if row.Brand == "" {
		return rankBrandRow{}, false
	}
	for _, s := range segs[1:] {
		if i := strings.Index(s, "："); i > 0 && strings.TrimSpace(s[:i]) == "排名" {
			row.Rank = strings.TrimSpace(s[i+len("："):])
		}
	}
	for _, seg := range strings.Split(it.Value, "；") {
		seg = strings.TrimSpace(seg)
		k, v := seg, ""
		if i := strings.Index(seg, " "); i > 0 {
			k, v = seg[:i], strings.TrimSpace(seg[i+1:])
		}
		switch k {
		case "成交金额":
			row.Gmv = v
		case "成交单量":
			row.Orders = v
		case "访客数":
			row.Visitors = v
		case "浏览量":
			row.Views = v
		case "搜索点击次数":
			row.SearchClicks = v
		case "排名较上期":
			row.RankChange = v
		case "上榜商品数":
			if n, err := strconv.Atoi(v); err == nil {
				row.ProductCount = n
			}
		}
	}
	return row, true
}

// realRankBrands 读取该商户最新榜单快照中品牌榜分组的真实品牌行（保持榜单顺序，含名次）。
// 仅接受带指标/名次的条目（自动排除「商品榜提取」兜底分组的纯品牌名条目）；过滤空品牌与
// 商智「无品牌」兜底聚合行；无品牌榜采集数据时返回空切片。
func (a *app) realRankBrands(merchantID, industryCode string) []rankBrandRow {
	rows := []rankBrandRow{}
	if merchantID == "" || industryCode == "" {
		return rows
	}
	snap, _, err := a.getLatestIndustryRankSnapshot(merchantID, industryCode)
	if err != nil || snap == nil {
		return rows
	}
	var items []flowFactItem
	for _, g := range snap.Groups {
		if rankGroupKey(g.Key) == rankKeyBrand {
			items = append(items, g.Items...)
		}
	}
	for _, it := range items {
		row, ok := parseRankBrandItem(it)
		if !ok || !row.hasMetrics() {
			continue
		}
		if b := strings.TrimSpace(row.Brand); b == "" || b == "无品牌" {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

// resolveRankBrands 解析「行业商机」章节的品牌行：优先客户端采集的「行业品牌榜」真实
// 条目（含真实名次），无品牌榜数据时回退「商品榜按商品品牌汇总」。回填上榜商品数：
// 品牌榜条目未带该项时，用商品榜聚合结果按品牌名精确匹配补齐。
// 第二个返回值表示数据是否来自真实品牌榜（用于提示词口径说明）。
func (a *app) resolveRankBrands(merchantID, industryCode string) ([]rankBrandRow, bool) {
	return a.resolveRankBrandsFrom(a.realRankProducts(merchantID, industryCode), merchantID, industryCode)
}

// resolveRankBrandsFrom 同 resolveRankBrands，但商品榜真实行由调用方传入（避免重复解析）。
func (a *app) resolveRankBrandsFrom(products []rankProductRow, merchantID, industryCode string) ([]rankBrandRow, bool) {
	agg := aggregateRankBrands(products)
	rows := a.realRankBrands(merchantID, industryCode)
	if len(rows) == 0 {
		return agg, false
	}
	counts := map[string]int{}
	for _, r := range agg {
		counts[normBrandKey(r.Brand)] = r.ProductCount
	}
	for i := range rows {
		if n, ok := counts[normBrandKey(rows[i].Brand)]; ok {
			rows[i].ProductCount = n
		}
	}
	return rows, true
}

// normBrandKey 品牌名归一化键：商品榜品牌名常带注音后缀（「奥克斯（AUX）」）、
// 品牌榜名称则可能只写中文（「奥克斯」），去掉括号注音与空白后再比对，避免同名品牌
// 因写法差异匹配不上导致上榜商品数恒为 0。
func normBrandKey(name string) string {
	s := strings.TrimSpace(name)
	if i := strings.IndexAny(s, "（("); i > 0 {
		s = s[:i]
	}
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// rankBrandRowLines 渲染品牌行明细（品牌名 + 榜单指标），行业商机/竞品分析两章节共用。
func rankBrandRowLines(rows []rankBrandRow) string {
	var sb strings.Builder
	for _, r := range rows {
		var parts []string
		if r.Rank != "" {
			parts = append(parts, "榜单排名 "+r.Rank)
		}
		if r.ProductCount > 0 {
			parts = append(parts, fmt.Sprintf("上榜商品数 %d", r.ProductCount))
		}
		if r.Gmv != "" {
			parts = append(parts, "成交金额 "+r.Gmv)
		}
		if r.Orders != "" {
			parts = append(parts, "成交单量 "+r.Orders)
		}
		if r.Visitors != "" {
			parts = append(parts, "访客数 "+r.Visitors)
		}
		if r.Views != "" {
			parts = append(parts, "浏览量 "+r.Views)
		}
		if r.SearchClicks != "" {
			parts = append(parts, "搜索点击次数 "+r.SearchClicks)
		}
		if r.RankChange != "" {
			parts = append(parts, "排名较上期 "+r.RankChange)
		}
		sb.WriteString(fmt.Sprintf("- %s：%s\n", r.Brand, strings.Join(parts, "；")))
	}
	return sb.String()
}

// rankBrandContextText 构造「行业商机」章节的品牌数据段与使用约束（注入该章节提示词）。
// fromBrandRank=true 表示数据来自采集的真实行业品牌榜（含榜单名次）；
// false 表示该商户暂无品牌榜采集数据，回退商品榜按品牌汇总。
func rankBrandContextText(rows []rankBrandRow, fromBrandRank bool) string {
	if len(rows) == 0 {
		return ""
	}
	var sb strings.Builder
	if fromBrandRank {
		sb.WriteString("【行业品牌榜（客户端采集真实数据，同一品牌仅一行）】\n")
	} else {
		sb.WriteString("【行业商品榜品牌汇总（商品榜按商品品牌聚合，同一品牌仅一行）】\n")
	}
	sb.WriteString(rankBrandRowLines(rows))
	src := "客户端采集的行业品牌榜（真实品牌条目，含真实榜单名次）"
	if !fromBrandRank {
		src = "客户端采集的行业商品榜按商品品牌聚合（该用户暂无品牌榜采集数据，为其兜底口径）"
	}
	sb.WriteString("【品牌数据使用约束（本章节生效）】\n" +
		"1. 以上品牌数据来自" + src + "，同一品牌只出现一行，是「行业商机」章节的唯一数据底料；\n" +
		"2. 分析文本必须按品牌展开（品牌梯队与份额格局、价格带分布、上新与增长节奏、机会品牌与切入策略），同一品牌不得重复叙述，更不得逐个罗列其商品；\n" +
		"3. 严禁出现本数据之外的品牌，严禁编造榜单不存在的指标（参考价/月销/市场份额/增长率/评分/评价数等）；\n" +
		"4. 金额/单量/访客/浏览/搜索点击为商智模糊区间口径，引用时保持区间原样，不得改写为单点精确值；榜单名次为采集真实名次，不得自行重排。\n")
	return sb.String()
}

// rankBrandWhitelistText 构造「竞品分析」章节的品牌白名单段与具名硬约束（注入该章节提示词）。
// 竞品分析章节的全部文本字段、图表与数据列表中出现的品牌名只允许取自本白名单（即客户端
// 采集的行业品牌榜）：此前提示词允许「未上榜品牌基于公开商业信息做定性分析」，导致 AI 把
// 通用商业知识里的同类目品牌（实测徕芬/飞科/瑞尔罗德/小米等）与用户设定但未上榜的竞品
// 品牌写进正文，页面上出现榜单外的品牌。此处把白名单与硬约束成对注入，从提示词层面收口。
func rankBrandWhitelistText(rows []rankBrandRow, fromBrandRank bool) string {
	if len(rows) == 0 {
		return ""
	}
	var sb strings.Builder
	if fromBrandRank {
		sb.WriteString("【竞品分析品牌白名单（唯一允许具名的品牌来源：客户端采集的行业品牌榜）】\n")
	} else {
		sb.WriteString("【竞品分析品牌白名单（该用户暂无品牌榜采集数据，回退商品榜按商品品牌聚合兜底，无榜单名次）】\n")
	}
	sb.WriteString(rankBrandRowLines(rows))
	sb.WriteString("【品牌具名硬约束（竞品分析章节强制，违反视为输出错误）】\n" +
		"1. competitor_analysis 的全部文本字段（analysis/price_tracking/strategy_analysis/product_comparison/marketing_tactics/strength_weakness/market_share/response_prediction/benchmarking）以及 competitor 类图表与数据列表中出现的品牌名，必须严格取自上述白名单，不得增补、不得改写为中英文别名或其他写法；\n" +
		"2. 白名单之外的任何品牌一律不得具名，包括通用商业知识中的同类目品牌、品牌榜未收录的品牌、以及用户/管理员设定但未出现在白名单中的竞品品牌；这些参与者只能以「某头部品牌」「某腰部竞品」「某新锐品牌」等泛称出现在叙述中；\n" +
		"3. 严禁编造品牌与商品；白名单未覆盖的指标（市场份额/价格带/增速/评分/评价数等）不得杜撰为确定值，份额与价格带一律用 0-100 指数描述；\n" +
		"4. 金额/单量/访客/浏览/搜索点击为商智模糊区间口径，引用时保持区间原样，不得改写为单点精确值；榜单名次为采集真实名次，不得自行重排。\n")
	return sb.String()
}

// selfShopNames 该商户自营店铺名集合（merchant_users.primary_shop_name 优先，
// 兜底 shops.shop_name），用于把自店商品从竞品列表中剔除。
func (a *app) selfShopNames(merchantID string) map[string]bool {
	set := map[string]bool{}
	if merchantID == "" {
		return set
	}
	collect := func(query string) {
		rs, err := a.db.Query(query, merchantID)
		if err != nil {
			return
		}
		defer rs.Close()
		for rs.Next() {
			var n string
			if rs.Scan(&n) == nil {
				if n = strings.TrimSpace(n); n != "" {
					set[n] = true
				}
			}
		}
	}
	collect(`SELECT COALESCE(primary_shop_name,'') FROM merchant_users WHERE merchant_id = ?`)
	collect(`SELECT COALESCE(shop_name,'') FROM shops WHERE merchant_id = ?`)
	return set
}

// setJSONArrayField 把 JSON 对象中某个 key 整体替换为给定数组，其余字段原样保留。
func setJSONArrayField(raw json.RawMessage, key string, val interface{}) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil
	}
	b, err := json.Marshal(val)
	if err != nil {
		return nil
	}
	m[key] = b
	out, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return out
}

// applyRealRankLists 用采集榜单真实条目覆盖 AI 输出的品牌/竞品列表：
//   - product_analysis.brands         = 品牌行（优先客户端采集的「行业品牌榜」真实条目，
//     无品牌榜数据时回退「商品榜按商品品牌汇总」，同品牌仅一行）；
//   - competitor_analysis.competitors = 商品榜中剔除本店店铺的上榜商品（竞品）。
//
// 覆盖发生在 AI 结果解析之后、合并/写库/SSE 之前，因此全量生成、SSE 渐进渲染与
// 单章节重算三条路径共用同一份真实列表。
func (a *app) applyRealRankLists(batchParsed map[string]json.RawMessage, binding *userIndustryBinding) {
	if binding == nil || binding.MerchantID == "" {
		return
	}
	productRaw, hasProduct := batchParsed["product_analysis"]
	_, hasCompetitor := batchParsed["competitor_analysis"]
	if !hasProduct && !hasCompetitor {
		return
	}
	rows := a.realRankProducts(binding.MerchantID, binding.IndustryCode)
	brandCount := 0
	if hasProduct {
		brands, fromBrandRank := a.resolveRankBrandsFrom(rows, binding.MerchantID, binding.IndustryCode)
		brandCount = len(brands)
		if v := setJSONArrayField(productRaw, "brands", brands); v != nil {
			batchParsed["product_analysis"] = v
		}
		if fromBrandRank {
			log.Printf("[industry_rank] 行业商机品牌行取采集品牌榜: merchant=%s industry=%s 品牌=%d", binding.MerchantID, binding.IndustryCode, brandCount)
		}
	}
	compCount := 0
	if hasCompetitor {
		self := a.selfShopNames(binding.MerchantID)
		// 品牌白名单：竞品分析列表只保留品牌属于采集「行业品牌榜」的上榜商品，
		// 避免品牌榜之外的品牌（如「云望创新」）出现在页面上；无品牌榜数据时不过滤
		// （回退口径下商品榜就是唯一真实来源）。
		brandKeys := map[string]bool{}
		for _, b := range a.realRankBrands(binding.MerchantID, binding.IndustryCode) {
			if k := normBrandKey(b.Brand); k != "" {
				brandKeys[k] = true
			}
		}
		competitors := []rankProductRow{}
		for _, r := range rows {
			if self[strings.TrimSpace(r.Shop)] {
				continue
			}
			if len(brandKeys) > 0 && !brandKeys[normBrandKey(r.Brand)] {
				continue
			}
			competitors = append(competitors, r)
		}
		compCount = len(competitors)
		if v := setJSONArrayField(batchParsed["competitor_analysis"], "competitors", competitors); v != nil {
			batchParsed["competitor_analysis"] = v
		}
		log.Printf("[industry_rank] 竞品列表品牌榜过滤 merchant=%s 品牌榜品牌=%d 商品=%d→%d",
			binding.MerchantID, len(brandKeys), len(rows), compCount)
	}
	log.Printf("[industry_rank] 采集真实性列表覆盖 merchant=%s industry=%s 品牌=%d 商品=%d 竞品=%d",
		binding.MerchantID, binding.IndustryCode, brandCount, len(rows), compCount)
}

// rankLatestData 权威榜单读取接口响应 data（前端用于展示真实采集榜单作为品牌/商品事实底座）。
type rankLatestData struct {
	FactDate   string              `json:"fact_date"`
	SourceType string              `json:"source_type"`
	Groups     []rankSnapshotGroup `json:"groups"`
	Indexes    rankIndexes         `json:"indexes"`
}

// handleIndustryRankLatest 返回当前用户行业最新采集榜单快照（真实品牌/商品/店铺排行 + 指数）。
// 无绑定或无快照时返回 { data: null }，不视为错误。
func (a *app) handleIndustryRankLatest(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[industry_rank_latest] 查询绑定失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{"data": nil})
		return
	}
	snap, idx, err := a.getLatestIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode)
	if err != nil {
		log.Printf("[industry_rank_latest] 查询榜单失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if snap == nil {
		writeSuccess(w, map[string]interface{}{"data": nil})
		return
	}
	groups := make([]rankSnapshotGroup, len(snap.Groups))
	copy(groups, snap.Groups)
	sortRankGroups(groups)
	var idxVal rankIndexes
	if idx != nil {
		idxVal = *idx
	}
	writeSuccess(w, map[string]interface{}{
		"data": rankLatestData{
			FactDate:   snap.FactDate,
			SourceType: snap.SourceType,
			Groups:     groups,
			Indexes:    idxVal,
		},
	})
}
