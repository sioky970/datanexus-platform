package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ─── 京东单日流量分布（24h）── 行业感知版 ──────────────
//
// 从行业数据后端 jd_traffic.go 复刻，适配主平台 Go 后端的商户鉴权体系。
// 根据用户绑定的行业动态生成流量数据：
//   - fresh_food 行业：沿用原版大闸蟹专属关键词、类目、季节因子
//   - 其他行业：通用季节因子 + 行业名派生关键词 + getIndustrySubCategories 类目标签
//
// 数据允许猜测：所有口径由公式 + 季节因子 + 确定性抖动生成，不依赖 DB 与 DeepSeek。
// 实时卡片由 5s 推进的模拟器驱动（按行业懒启动），累计型指标单调上扬、跨日不归零（保持连续）；
// 瞬时型指标反映当前时段状态、跨日保留连续。

// jdSeasonFactor 行业感知季节因子。
// fresh_food 沿用原版大闸蟹映射；其他行业走通用电商季节映射（618/双11/年货节高峰）。
func jdSeasonFactor(industryCode string, t time.Time) float64 {
	if industryCode == "fresh_food" {
		switch t.Month() {
		case 9, 10, 11:
			return 3.5
		case 8, 12:
			return 2.0
		case 1:
			return 1.2
		case 4, 5, 6:
			return 0.6
		default:
			return 0.8
		}
	}
	// 通用电商季节因子
	switch t.Month() {
	case 11:
		return 2.5 // 双11
	case 6:
		return 2.0 // 618
	case 12:
		return 1.8 // 双12 + 年货
	case 1:
		return 1.5 // 年货节
	case 10:
		return 1.3 // 国庆
	case 9:
		return 1.3 // 秋季新品
	case 3:
		return 1.2 // 春季焕新
	case 8:
		return 1.2 // 开学季
	case 4, 5:
		return 1.0
	case 7:
		return 0.9
	default:
		return 1.0
	}
}

type jdDailyTotals struct {
	Date         string
	SeasonFactor float64
	PV           float64
	UV           float64
	Visitors     float64
	GMV          float64
	Orders       float64
	AddCart      float64
	Fav          float64
	Search       float64
	AvgPrice     float64
	ConvRate     float64
}

func computeJdDailyTotals(date time.Time, industryCode string) jdDailyTotals {
	ds := date.Format("2006-01-02")
	sf := jdSeasonFactor(industryCode, date)
	j := func(salt string) float64 { return seededJitter(ds, salt) }

	avgPrice := 300 + j("price")*30
	convRate := 3.2 + j("conv")*0.8
	convRate *= (1.0 + (sf - 1.0) * 0.12)
	gmv := 12000 * sf * (1.0 + j("gmv")*0.08)
	orders := gmv * 10000 / avgPrice
	uv := 260000 * sf * (1.0 + j("uv")*0.06)
	pv := uv * (3.2 + j("ppv")*0.3)
	visitors := uv * (1.04 + j("vis")*0.02)
	addCart := uv * (0.18 + j("cart")*0.03)
	fav := uv * (0.08 + j("fav")*0.02)
	search := uv * (1.4 + j("search")*0.2)

	return jdDailyTotals{
		Date: ds, SeasonFactor: sf,
		PV: pv, UV: uv, Visitors: visitors,
		GMV: gmv, Orders: orders,
		AddCart: addCart, Fav: fav, Search: search,
		AvgPrice: avgPrice, ConvRate: convRate,
	}
}

// ─── 实时模拟器状态（按「用户+行业」隔离） ──────────────────────

type jdTrafficLiveState struct {
	app          *app
	userID       string
	industryCode string
	date         string
	totals       jdDailyTotals
	cumBase      map[string]float64
	growth       map[string]float64
	baseNoise    map[string]float64
	instBase     map[string]float64
	drift        map[string]float64
	r            *rand.Rand
	mu           sync.RWMutex
	loaded       bool
}

// getJdLiveState 按「用户+行业」懒启动实时模拟器（用户数据隔离，同 market-index 的 getLiveMarketState 模式）。
func (a *app) getJdLiveState(userID, industryCode string) *jdTrafficLiveState {
	if industryCode == "" {
		industryCode = "fresh_food"
	}
	liveKey := userID + "|" + industryCode
	if v, ok := a.jdLiveStates.Load(liveKey); ok {
		return v.(*jdTrafficLiveState)
	}
	newState := &jdTrafficLiveState{
		app:          a,
		userID:       userID,
		industryCode: industryCode,
		cumBase:      map[string]float64{},
		growth:       map[string]float64{},
		baseNoise:    map[string]float64{},
		instBase:     map[string]float64{},
		drift:        map[string]float64{},
		r:            rand.New(rand.NewSource(time.Now().UnixNano() + 7777)),
	}
	actual, loaded := a.jdLiveStates.LoadOrStore(liveKey, newState)
	st := actual.(*jdTrafficLiveState)
	if !loaded {
		st.reloadBase()
		go st.runSimulator()
		go func() {
			tk := time.NewTicker(30 * time.Second)
			defer tk.Stop()
			for range tk.C {
				st.reloadBase()
			}
		}()
		log.Printf("[jd_traffic] 实时模拟器已启动: user=%s industryCode=%s", userID, industryCode)
	}
	return st
}

func (st *jdTrafficLiveState) reloadBase() {
	now := cstNow()
	today := now.Format("2006-01-02")
	totals := computeJdDailyTotals(now, st.industryCode)
	// 用 DeepSeek 生成的市场指数 total_gmv 覆盖公式计算的 GMV，确保两页面数据协调
	if st.app != nil {
		if miRow, _ := st.app.getMarketIndexByDate(st.userID, st.industryCode, today); miRow != nil && miRow.TotalGmv > 0 {
			totals.GMV = miRow.TotalGmv
			if totals.AvgPrice > 0 {
				totals.Orders = totals.GMV * 10000 / totals.AvgPrice
			}
		}
	}
	cw := jdCumulativeWeight(now)
	hour := now.Hour()
	hourFactor := jdNormalizedWeights[hour] / (1.0 / 24.0)

	st.mu.Lock()
	defer st.mu.Unlock()

	oldDate := st.date

	if oldDate != today {
		// 跨日：不归零累计型指标，沿用前一天 live 值作为下限，保持数值连续
		st.date = today
		st.totals = totals
	}

	// 统一基准刷新逻辑（跨日与同日共用）：
	// cumBase = max(新日全量 × 时间进度, 当前 live 值)，防止下降但不归零
	st.totals = totals
	cumFields := map[string]float64{
		"todayPV": totals.PV, "todayUV": totals.UV, "todayVisitors": totals.Visitors,
		"todayGMV": totals.GMV, "todayOrders": totals.Orders,
		"todayAddCart": totals.AddCart, "todayFav": totals.Fav, "todaySearch": totals.Search,
	}
	for k, daily := range cumFields {
		newBase := daily * cw
		currentLive := st.cumBase[k] + st.growth[k] + st.baseNoise[k]
		if newBase < currentLive {
			newBase = currentLive
		}
		if cap := daily * 1.18; newBase > cap {
			newBase = cap
		}
		st.cumBase[k] = newBase
		st.growth[k] = 0
	}
	// 重新生成 baseNoise（微小抖动）
	st.baseNoise = map[string]float64{
		"todayPV":       totals.PV * 0.0008 * (st.r.Float64() - 0.5),
		"todayUV":       totals.UV * 0.0008 * (st.r.Float64() - 0.5),
		"todayVisitors": totals.Visitors * 0.0008 * (st.r.Float64() - 0.5),
		"todayGMV":      totals.GMV * 0.0008 * (st.r.Float64() - 0.5),
		"todayOrders":   totals.Orders * 0.0008 * (st.r.Float64() - 0.5),
		"todayAddCart":  totals.AddCart * 0.0008 * (st.r.Float64() - 0.5),
		"todayFav":      totals.Fav * 0.0008 * (st.r.Float64() - 0.5),
		"todaySearch":   totals.Search * 0.0008 * (st.r.Float64() - 0.5),
	}
	st.instBase = computeInstBase(totals, hourFactor)
	st.loaded = true
}

func computeInstBase(t jdDailyTotals, hourFactor float64) map[string]float64 {
	online := t.UV * jdNormalizedWeights[cstNow().Hour()] * 0.5
	if online < 50 {
		online = 50
	}
	session := 165 + 45*hourFactor
	bounce := 46 - 8*hourFactor
	conv := t.ConvRate * (0.85 + 0.3*hourFactor)
	if conv < 0.5 {
		conv = 0.5
	}
	hotness := 35 + 55*hourFactor
	if hotness > 100 {
		hotness = 100
	}
	ppv := 3.0 + 0.6*hourFactor
	return map[string]float64{
		"onlineVisitors":     online,
		"avgSessionDuration": session,
		"bounceRate":         bounce,
		"conversionRate":     conv,
		"searchHotness":      hotness,
		"pagePerVisitor":     ppv,
	}
}

func (st *jdTrafficLiveState) runSimulator() {
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for range tk.C {
		st.mu.Lock()
		if !st.loaded {
			st.mu.Unlock()
			st.reloadBase()
			continue
		}
		t := st.totals
		hour := cstNow().Hour()
		w := jdNormalizedWeights[hour]
		inc := func(daily float64) float64 {
			return daily * w * (5.0 / 3600.0) * (0.8 + st.r.Float64()*0.6)
		}
		st.growth["todayPV"] += inc(t.PV)
		st.growth["todayUV"] += inc(t.UV)
		st.growth["todayVisitors"] += inc(t.Visitors)
		st.growth["todayGMV"] += inc(t.GMV)
		st.growth["todayOrders"] += inc(t.Orders)
		st.growth["todayAddCart"] += inc(t.AddCart)
		st.growth["todayFav"] += inc(t.Fav)
		st.growth["todaySearch"] += inc(t.Search)

		st.drift["onlineVisitors"] = st.drift["onlineVisitors"]*0.85 + (st.r.Float64()-0.5)*float64(t.UV)*0.0004
		st.drift["avgSessionDuration"] = st.drift["avgSessionDuration"]*0.9 + (st.r.Float64()-0.5)*6.0
		st.drift["bounceRate"] = st.drift["bounceRate"]*0.92 + (st.r.Float64()-0.5)*0.8
		st.drift["conversionRate"] = st.drift["conversionRate"]*0.92 + (st.r.Float64()-0.5)*0.15
		st.drift["searchHotness"] = st.drift["searchHotness"]*0.88 + (st.r.Float64()-0.5)*3.0
		st.drift["pagePerVisitor"] = st.drift["pagePerVisitor"]*0.9 + (st.r.Float64()-0.5)*0.1

		st.mu.Unlock()
	}
}

// ─── 热搜关键词（完全来自商家后台采集数据）───────────────
//
// 商家后台采集流程组中的「热门关键词」页（商智 hotKeywords.html，在搜索框输入
// 用户绑定细分行业后翻页采集）经 AI 归类后，页面结果存于
// collect_flow_runs.pages_result_json（output.dataGroups[0].items[]，name=关键词，
// value="排名:1｜搜索人数:8,000~1万｜点击人数:2,000~4,000｜点击率:2.5%~5%｜
// 成交金额:4万~6万｜搜索推广参考价:￥1.55" 拼接串，页面未展示的指标会被省略）。
// 本端读取该用户最近一次成功采集中的热搜词页数据解析输出；
// 未采集或解析为空时返回空列表，前端据此提示先完成采集。

// jdKwParseValue 解析归类 value 拼接串（「键:值｜键:值」，分隔符/冒号兼容全半角）为 kv map。
func jdKwParseValue(s string) map[string]string {
	kv := map[string]string{}
	for _, seg := range strings.FieldsFunc(s, func(r rune) bool { return r == '｜' || r == '|' }) {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		idx := strings.IndexAny(seg, "：:")
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(seg[:idx])
		v := strings.TrimSpace(seg[idx+1:])
		if k != "" {
			kv[k] = v
		}
	}
	return kv
}

// jdKwPriceText 读取参考价：商智原始字段名为「快车参考价」，同时兼容新口径
// 「搜索推广参考价」。该键名仅用于解析采集串，对外统一展示为「搜索推广参考价」。
func jdKwPriceText(kv map[string]string) string {
	if v := strings.TrimSpace(kv["快车参考价"]); v != "" {
		return v
	}
	return strings.TrimSpace(kv["搜索推广参考价"])
}

// ─── 热搜词缺失指标模拟填充 ──────────────────────────────
//
// 商智热搜词页不同列位展示的指标不同（AI 归类只保留页面可见指标），为保证
// 京东流量页列表无空缺，对缺失指标按「排名 + 关键词 + 数据日期」做确定性
// 模拟填充（seededJitter 哈希抖动，刷新/重开结果稳定），数值风格对齐商智
// 展示（区间串、万单位、千分位、￥前缀、百分比区间）。真实采集值原样保留。

// jdKwParseNum 解析区间/单值串为数值（支持千分位逗号、「万」单位、￥前缀、%后缀）。
// 返回（下限, 上限, 是否可解析）；单值时上下限相同。
func jdKwParseNum(s string) (float64, float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "￥")
	s = strings.TrimSuffix(s, "%")
	parts := strings.SplitN(s, "~", 2)
	conv := func(t string) (float64, bool) {
		t = strings.TrimSpace(strings.ReplaceAll(t, ",", ""))
		if t == "" {
			return 0, false
		}
		mult := 1.0
		if strings.HasSuffix(t, "万") {
			mult = 10000
			t = strings.TrimSuffix(t, "万")
		}
		v, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return 0, false
		}
		return v * mult, true
	}
	lo, ok := conv(parts[0])
	if !ok {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return lo, lo, true
	}
	if hi, ok2 := conv(parts[1]); ok2 {
		return lo, hi, true
	}
	return lo, lo, true
}

// jdKwComma 千分位格式化（8000 → "8,000"）。
func jdKwComma(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, ',')
		}
		b = append(b, s[i])
	}
	return string(b)
}

// jdKwFmtNum 数值格式化（对齐商智风格：<1万 千分位，≥1万 用「万」单位）。
func jdKwFmtNum(v float64) string {
	if v >= 10000 {
		w := v / 10000
		return strconv.FormatFloat(w, 'f', -1, 64) + "万"
	}
	return jdKwComma(int64(math.Round(v)))
}

// jdKwFmtRange 区间格式化（lo/hi 各自格式化后以 ~ 连接，如 "8,000~1万"）。
func jdKwFmtRange(lo, hi float64) string {
	return jdKwFmtNum(lo) + "~" + jdKwFmtNum(hi)
}

// jdKwNice 数值取整到商智风格的「整数档位」（≥1万 按 5000 步进，≥1000 按 500 步进，其余按 50 步进）。
func jdKwNice(v float64) float64 {
	switch {
	case v >= 10000:
		return math.Round(v/5000) * 5000
	case v >= 1000:
		return math.Round(v/500) * 500
	default:
		return math.Round(v/50) * 50
	}
}

// jdKwRankBase 按排名推算的搜索人数基准（排名越靠前量级越大，1名≈2万，尾部保底 300）。
func jdKwRankBase(rank int) float64 {
	base := 20000 / math.Pow(float64(rank), 1.1)
	if base < 300 {
		base = 300
	}
	return base
}

// jdKwUncollected 判定采集值是否「未取到」：空串，或解析后上限为 0。
// 商智热搜词页「点击人数」常展示 0（表示该列未取到有效值），按缺失处理并模拟填充；
// 真实非零采集值一律不改写。
func jdKwUncollected(s string) bool {
	if strings.TrimSpace(s) == "" {
		return true
	}
	_, hi, ok := jdKwParseNum(s)
	return ok && hi <= 0
}

// jdKwFillMissing 补齐关键词缺失指标（仅填空缺字段，已有采集值不动）。
func jdKwFillMissing(item map[string]interface{}, rank int, kwDate, word string) {
	jfill := func(salt string) float64 { return seededJitter(kwDate, "kwfill_"+word+"_"+salt) }

	searchUsers, _ := item["searchUsers"].(string)
	clickUsers, _ := item["clickUsers"].(string)
	clickRate, _ := item["clickRate"].(string)
	gmvAmount, _ := item["gmvAmount"].(string)
	fastCarPrice, _ := item["fastCarPrice"].(string)

	// 搜索/点击人数互为参照（点击≈搜索的 2~3 成）；双方均缺时按排名推算
	if searchUsers == "" {
		if lo, _, ok := jdKwParseNum(clickUsers); ok && lo > 0 {
			base := jdKwNice(lo * (3.5 + jfill("sr")*1.5))
			searchUsers = jdKwFmtRange(base, jdKwNice(base*1.5))
		} else {
			base := jdKwNice(jdKwRankBase(rank) * (0.9 + jfill("sr")*0.3))
			searchUsers = jdKwFmtRange(base, jdKwNice(base*1.5))
		}
		item["searchUsers"] = searchUsers
	}
	if jdKwUncollected(clickUsers) {
		if lo, _, ok := jdKwParseNum(searchUsers); ok && lo > 0 {
			base := jdKwNice(lo * (0.22 + jfill("cl")*0.08))
			clickUsers = jdKwFmtRange(base, jdKwNice(base*1.6))
		} else {
			base := jdKwNice(jdKwRankBase(rank) * (0.25 + jfill("cl")*0.1))
			clickUsers = jdKwFmtRange(base, jdKwNice(base*1.6))
		}
		item["clickUsers"] = clickUsers
	}

	// 点击率：按排名分档取商智真实出现的区间样式
	if clickRate == "" {
		var buckets []string
		switch {
		case rank <= 10:
			buckets = []string{"2.5%~5%", "5%~7.5%"}
		case rank <= 40:
			buckets = []string{"1%~2.5%", "2.5%~5%"}
		default:
			buckets = []string{"0%~1%", "1%~2.5%"}
		}
		if jfill("cr") < 0 {
			clickRate = buckets[0]
		} else {
			clickRate = buckets[1]
		}
		item["clickRate"] = clickRate
	}

	// 成交金额：按排名推算量级（1名≈6万，尾部保底 800）
	if gmvAmount == "" {
		base := jdKwNice(60000 / math.Pow(float64(rank), 1.0) * (0.9 + jfill("gm")*0.3))
		if base < 800 {
			base = 800
		}
		gmvAmount = jdKwFmtRange(base, jdKwNice(base*1.5))
		item["gmvAmount"] = gmvAmount
	}

	// 搜索推广参考价：￥x.xx（0.35~8.5 区间内确定性取值）
	if fastCarPrice == "" {
		p := 1.8 + jfill("fc")*2.2
		if p < 0.35 {
			p = 0.35
		}
		fastCarPrice = "￥" + strconv.FormatFloat(p, 'f', 2, 64)
		item["fastCarPrice"] = fastCarPrice
	}
}

// ─── 热搜词「机会点」列（AI 提示词批量生成） ──────────────────────────────
//
// 把最近一次采集的热搜词指标（真实+模拟填充）整体交给 DeepSeek 做一次批量分析，
// 为每个关键词输出「策略标签 + 一句话洞察」，拔高采集数据的可读含金量。
// 结果按（用户+数据日期）缓存于 industry_market_settings，同一采集日仅调用一次 AI；
// 前端列表渲染无空白时无需等待 AI（机会点列异步加载）。

// kwInsightTags 机会点标签受控词表（前端按标签着色）。
var kwInsightTags = []string{"建议抢位", "优化承接", "低价捡漏", "持续观察", "竞争激烈"}

// kwInsightTermReplacer 机会点文案术语统一：旧称「快车」一律改为「搜索推广」。
var kwInsightTermReplacer = strings.NewReplacer(
	"京东快车", "搜索推广",
	"搜索快车", "搜索推广",
	"快车参考价", "搜索推广参考价",
	"快车", "搜索推广",
)

// kwInsightItem 单个关键词的机会点结果。
type kwInsightItem struct {
	Rank    int    `json:"rank"`
	Tag     string `json:"tag"`
	Insight string `json:"insight"`
}

// handleUserJdTrafficKeywordInsights GET /api/jd-traffic/keyword-insights
// 返回 { date, cached, items: [{rank, tag, insight}] }；无采集数据时 items 为空数组。
func (a *app) handleUserJdTrafficKeywordInsights(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	kws, kwDate, ok := a.jdCollectedHotKeywords(user.ID, user.MerchantID)
	if !ok || len(kws) == 0 {
		writeSuccess(w, map[string]interface{}{"date": "", "cached": false, "items": []interface{}{}})
		return
	}

	// 缓存命中：同一（用户+数据日期）直接返回，不再消耗 AI 额度
	cacheKey := "jd_traffic_kwi_" + user.ID + "_" + kwDate + "_v2"
	if cached, err := a.getSetting(cacheKey); err == nil && strings.TrimSpace(cached) != "" {
		var items []kwInsightItem
		if json.Unmarshal([]byte(cached), &items) == nil && len(items) > 0 {
			for i := range items {
				items[i].Insight = kwInsightTermReplacer.Replace(items[i].Insight)
			}
			writeSuccess(w, map[string]interface{}{"date": kwDate, "cached": true, "items": items})
			return
		}
	}

	// 行业上下文：让洞察贴合用户所在行业与细分行业
	industryName, subIndustry := "", ""
	if b, err := a.getUserIndustryBinding(user.ID); err == nil && b != nil {
		industryName, subIndustry = b.IndustryName, b.SubIndustry
	}

	// 组装关键词指标 JSON（紧凑行，控制输入 token）
	type kwRow struct {
		Rank         int    `json:"rank"`
		Word         string `json:"word"`
		SearchUsers  string `json:"searchUsers,omitempty"`
		ClickUsers   string `json:"clickUsers,omitempty"`
		ClickRate    string `json:"clickRate,omitempty"`
		GmvAmount    string `json:"gmvAmount,omitempty"`
		FastCarPrice string `json:"fastCarPrice,omitempty"`
	}
	rows := make([]kwRow, 0, len(kws))
	for _, it := range kws {
		row := kwRow{Word: strings.TrimSpace(fmt.Sprint(it["word"]))}
		row.Rank, _ = it["rank"].(int)
		if row.Rank <= 0 {
			row.Rank = len(rows) + 1
		}
		row.SearchUsers, _ = it["searchUsers"].(string)
		row.ClickUsers, _ = it["clickUsers"].(string)
		row.ClickRate, _ = it["clickRate"].(string)
		row.GmvAmount, _ = it["gmvAmount"].(string)
		row.FastCarPrice, _ = it["fastCarPrice"].(string)
		rows = append(rows, row)
	}
	dataJSON, _ := json.Marshal(rows)

	prompt := "你是京东电商搜索流量与搜索推广投放专家。以下是某商家" + industryName + "行业" + map[bool]string{true: "（细分：" + subIndustry + "）", false: ""}[subIndustry != ""] + "热搜词榜的采集指标（排名/关键词/搜索人数/点击人数/点击率/成交金额/搜索推广参考价，区间串为商智展示口径）。\n" +
		"术语要求：统一写作「搜索推广」，禁止出现「京东快车」「快车」等旧称。\n" +
		"请逐个关键词分析数据关系（点击质量、转化空间、竞争成本、投放性价比），给出机会点：\n" +
		"- tag 必须且只能从这五个里选一个：「建议抢位」「优化承接」「低价捡漏」「持续观察」「竞争激烈」\n" +
		"- insight 为一句话且不超过 20 字，必须点出该词的数据特征或可执行机会（如「点击率高成交低，详情承接不足」），禁止空话套话（如「值得关注」「潜力较大」）\n" +
		"- 严格输出 JSON 对象：{\"items\":[{\"rank\":1,\"tag\":\"建议抢位\",\"insight\":\"...\"}]}，items 与输入关键词一一对应（按 rank），不得遗漏、不得新增\n\n" +
		"关键词数据：\n" + string(dataJSON)

	aiPayload := aiExecuteInput{
		Prompt:          prompt,
		ModelPreset:     "report_standard",
		BizModule:       "jd_traffic",
		Stream:          false,
		ResponseFormat:  "json_object",
		MaxTokens:       8192,
		DisableThinking: true,
		ForceModelName:  ocrTextModelName, // deepseek-v4-flash 快速文本模型（结构化批量输出足够）
	}
	if err := normalizeAIExecutePayload(&aiPayload); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	outcome, err := a.executeMerchantAIPreset(r.Context(), user, aiPayload)
	if err != nil {
		// 套餐有效期闭环（2026-09-16）：展示接口不硬拦——无套餐/套餐到期时
		// 跳过 AI 机会点，继续走下方兜底标签逻辑，热搜词列表不白屏。
		if apiErr, ok := err.(*aiExecutionError); ok && (apiErr.Code == 40310 || apiErr.Code == 40311) {
			log.Printf("[jd_traffic] 套餐未生效，机会点走兜底标签（merchant=%s，code=%d）", user.MerchantID, apiErr.Code)
			final := make([]kwInsightItem, 0, len(rows))
			for _, row := range rows {
				final = append(final, kwInsightItem{Rank: row.Rank, Tag: "持续观察", Insight: "指标平稳，纳入日常监测词库"})
			}
			writeSuccess(w, map[string]interface{}{"items": final, "planBlocked": true})
			return
		}
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	text, _ := outcome.Result.OutputPayload["text"].(string)
	cleanText := sanitizeAIJSON(extractJSONFromAIOutput(text))

	var parsed struct {
		Items []kwInsightItem `json:"items"`
	}
	items := []kwInsightItem{}
	if err := json.Unmarshal([]byte(cleanText), &parsed); err == nil {
		items = parsed.Items
	}

	// 校验/兜底：rank 对齐、tag 收敛到受控词表、insight 截断；AI 漏项补兜底标签
	byRank := map[int]kwInsightItem{}
	for _, it := range items {
		if it.Rank > 0 && it.Rank <= len(rows) {
			byRank[it.Rank] = it
		}
	}
	final := make([]kwInsightItem, 0, len(rows))
	for _, row := range rows {
		it, exists := byRank[row.Rank]
		if !exists {
			it = kwInsightItem{Rank: row.Rank, Tag: "持续观察", Insight: "指标平稳，纳入日常监测词库"}
		}
		valid := false
		for _, t := range kwInsightTags {
			if it.Tag == t {
				valid = true
				break
			}
		}
		if !valid {
			it.Tag = "持续观察"
		}
		it.Insight = strings.TrimSpace(kwInsightTermReplacer.Replace(strings.TrimSpace(it.Insight)))
		if rs := []rune(it.Insight); len(rs) > 40 {
			it.Insight = string(rs[:40])
		}
		final = append(final, it)
	}

	// 入库缓存（同一采集日复用；写失败不影响返回）
	if b, err := json.Marshal(final); err == nil {
		_ = a.setSetting(cacheKey, string(b))
	}

	log.Printf("[jd_traffic] 机会点生成完成（用户=%s，日期=%s，%d 条，模型=%s）", user.ID, kwDate, len(final), outcome.Result.ModelName)
	writeSuccess(w, map[string]interface{}{"date": kwDate, "cached": false, "items": final})
}

// jdCollectedHotKeywords 读取用户最近一次成功采集的热搜词页结构化数据。
// 返回（关键词列表, 数据日期, 是否命中）；列表按页面排名升序，
// 缺失指标由 jdKwFillMissing 做确定性模拟填充，保证列表无空缺。
func (a *app) jdCollectedHotKeywords(userID, merchantID string) ([]map[string]interface{}, string, bool) {
	rows, err := a.db.Query(
		`SELECT fact_date, pages_result_json FROM collect_flow_runs
		 WHERE (merchant_id = ? OR merchant_id = ?) AND status = 'success' AND pages_result_json LIKE '%hotKeywords%'
		 ORDER BY started_at DESC LIMIT 5`,
		userID, merchantID)
	if err != nil {
		log.Printf("[jd_traffic] 查询采集热搜词执行记录失败: %v", err)
		return nil, "", false
	}
	defer rows.Close()
	for rows.Next() {
		var factDate string
		var pagesRaw []byte
		if err := rows.Scan(&factDate, &pagesRaw); err != nil {
			continue
		}
		var pages []map[string]interface{}
		if json.Unmarshal(pagesRaw, &pages) != nil {
			continue
		}
		for _, p := range pages {
			u, _ := p["url"].(string)
			st, _ := p["status"].(string)
			if !strings.Contains(u, "hotKeywords") || st != "success" {
				continue
			}
			out, _ := p["output"].(map[string]interface{})
			if out == nil {
				continue
			}
			groups, _ := out["dataGroups"].([]interface{})
			var items []interface{}
			for _, g := range groups {
				gm, _ := g.(map[string]interface{})
				if gm == nil {
					continue
				}
				if arr, ok := gm["items"].([]interface{}); ok && len(arr) > 0 {
					items = arr
					break
				}
			}
			if len(items) == 0 {
				continue
			}
			list := make([]map[string]interface{}, 0, len(items))
			for i, it := range items {
				im, _ := it.(map[string]interface{})
				if im == nil {
					continue
				}
				word, _ := im["name"].(string)
				word = strings.TrimSpace(word)
				if word == "" {
					continue
				}
				valStr, _ := im["value"].(string)
				kv := jdKwParseValue(valStr)
				// 兼容 AI 归类把指标复述进 name 的情况（实测 name 形如
				// 「奥佳华按摩椅｜排名: 4｜搜索人数: 10万~25万｜点击率: 0%~1%」）：
				// 首段才是关键词，其余段落的键值并入 kv（不覆盖 value 中已有键）。
				if segs := strings.FieldsFunc(word, func(r rune) bool { return r == '｜' || r == '|' }); len(segs) > 1 {
					rest := strings.Join(segs[1:], "｜")
					if strings.Contains(rest, "排名") || strings.Contains(rest, "搜索人数") || strings.Contains(rest, "点击率") || strings.Contains(rest, "快车参考价") || strings.Contains(rest, "搜索推广参考价") {
						word = strings.TrimSpace(segs[0])
						if word == "" {
							continue
						}
						for k, v := range jdKwParseValue(rest) {
							if strings.TrimSpace(kv[k]) == "" {
								kv[k] = v
							}
						}
					}
				}
				rank := i + 1
				if n, err := strconv.Atoi(strings.TrimSpace(kv["排名"])); err == nil && n > 0 {
					rank = n
				}
				item := map[string]interface{}{
					"rank":         rank,
					"word":         word,
					"searchUsers":  kv["搜索人数"],
					"clickUsers":   kv["点击人数"],
					"clickRate":    kv["点击率"],
					"gmvAmount":    kv["成交金额"],
					"fastCarPrice": jdKwPriceText(kv),
				}
				jdKwFillMissing(item, rank, factDate, word)
				list = append(list, item)
			}
			if len(list) > 0 {
				return list, factDate, true
			}
		}
	}
	return nil, "", false
}

// buildHotKeywordFactsText 把采集的热搜词榜（真实值 + 缺失指标确定性模拟填充）
// 渲染为 AI 事实文本，供「关键词分析」维度（industry-keyword-analysis）注入使用。
// 上限 30 条（控制输入 token）；无采集数据时返回空串。
func (a *app) buildHotKeywordFactsText(userID, merchantID string) string {
	kws, kwDate, ok := a.jdCollectedHotKeywords(userID, merchantID)
	if !ok || len(kws) == 0 {
		return ""
	}
	if len(kws) > 30 {
		kws = kws[:30]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "数据日期：%s\n", kwDate)
	for _, it := range kws {
		rank, _ := it["rank"].(int)
		str := func(k string) string { s, _ := it[k].(string); return strings.TrimSpace(s) }
		fmt.Fprintf(&b, "#%d %s｜搜索人数=%s｜点击人数=%s｜点击率=%s｜成交金额=%s｜搜索推广参考价=%s\n",
			rank, str("word"), str("searchUsers"), str("clickUsers"), str("clickRate"), str("gmvAmount"), str("fastCarPrice"))
	}
	return b.String()
}

// handleUserJdTrafficHotKeywords GET /api/jd-traffic/hot-keywords
// 「关键词分析」页专用：返回用户最近一次成功采集的行业热搜词榜
// { date, industryName, subIndustry, items: [{rank, word, searchUsers, clickUsers, clickRate, gmvAmount, fastCarPrice}] }；
// 无采集数据时 items 为空数组（前端据此提示先完成采集）。
func (a *app) handleUserJdTrafficHotKeywords(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	industryName, subIndustry := "", ""
	if b, err := a.getUserIndustryBinding(user.ID); err == nil && b != nil {
		industryName, subIndustry = b.IndustryName, b.SubIndustry
	}
	kws, kwDate, ok := a.jdCollectedHotKeywords(user.ID, user.MerchantID)
	if !ok || len(kws) == 0 {
		writeSuccess(w, map[string]interface{}{
			"date":         "",
			"industryName": industryName,
			"subIndustry":  subIndustry,
			"items":        []interface{}{},
		})
		return
	}
	writeSuccess(w, map[string]interface{}{
		"date":         kwDate,
		"industryName": industryName,
		"subIndustry":  subIndustry,
		"items":        kws,
	})
}

// ─── AI 重新分析（流量页顶栏「重新分析」按钮，DeepSeek 重生成分布数据） ──
//
// 流量页默认分布由确定性模拟产出（seededJitter 以日期为种子，当日恒定）。
// 「重新分析」按钮触发本模块：调用主平台 AI 中转（deepseek-v4-flash）按
// 行业/细分行业重新生成当日流量分布（指标/24h 权重/来源/地域/设备/漏斗），
// 归一化校验后按（行业+日期）缓存于 industry_market_settings；
// handleUserJdTraffic 组装数据时若命中缓存则覆盖模拟值（GMV 仍由市场指数锚定）。

type jdNamePct struct {
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

// jdTrafficAIOverride AI 生成的流量分布覆盖数据（比例/权重口径，绝对值由后端合成）。
type jdTrafficAIOverride struct {
	DailyTotals   map[string]float64 `json:"dailyTotals"`
	HourlyWeights []float64          `json:"hourlyWeights"`
	Sources       []jdNamePct        `json:"sources"`
	Regions       []jdNamePct        `json:"regions"`
	Devices       []jdNamePct        `json:"devices"`
	Categories    []jdNamePct        `json:"categories"`
	NewVisitorPct float64            `json:"newVisitorPct"`
	Funnel        map[string]float64 `json:"funnel"`
	GeneratedAt   string             `json:"generatedAt"`
}

// jdTrafficRegenRunning 同一行业同时只允许一个重新分析任务。
var jdTrafficRegenRunning sync.Map

// jdNormPcts 过滤无效项并归一化 pct（合计 100）；不足 minItems 返回 nil。
func jdNormPcts(items []jdNamePct, minItems int) []jdNamePct {
	valid := make([]jdNamePct, 0, len(items))
	sum := 0.0
	for _, it := range items {
		name := strings.TrimSpace(it.Name)
		if name == "" || it.Pct <= 0 || it.Pct > 1000 {
			continue
		}
		valid = append(valid, jdNamePct{Name: name, Pct: it.Pct})
		sum += it.Pct
	}
	if len(valid) < minItems || sum <= 0 {
		return nil
	}
	for i := range valid {
		valid[i].Pct = round2(valid[i].Pct / sum * 100)
	}
	return valid
}

// jdTrafficAICacheKey 当日 AI 分布缓存键（按用户隔离，防止跨用户共享 AI 分析结果）。
func jdTrafficAICacheKey(userID, industryCode, date string) string {
	return "jd_traffic_ai_" + userID + "_" + industryCode + "_" + date + "_v1"
}

// getJdTrafficAIOverride 读取当日 AI 分布缓存；无缓存/解析失败返回 nil（回退模拟值）。
func (a *app) getJdTrafficAIOverride(userID, industryCode, date string) *jdTrafficAIOverride {
	raw, err := a.getSetting(jdTrafficAICacheKey(userID, industryCode, date))
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var ov jdTrafficAIOverride
	if json.Unmarshal([]byte(raw), &ov) != nil {
		return nil
	}
	return &ov
}

// jdApplyTotalsOverride 将 AI 生成的当日核心指标覆盖到模拟 totals 上。
// 仅覆盖经 clamp 校验后保留的有效字段；GMV/Orders 由市场指数锚定，不在此处理。
func jdApplyTotalsOverride(ov *jdTrafficAIOverride, totals *jdDailyTotals) {
	if v, ok := ov.DailyTotals["pv"]; ok {
		totals.PV = v
	}
	if v, ok := ov.DailyTotals["uv"]; ok {
		totals.UV = v
	}
	if v, ok := ov.DailyTotals["visitors"]; ok {
		totals.Visitors = v
	}
	if v, ok := ov.DailyTotals["addCart"]; ok {
		totals.AddCart = v
	}
	if v, ok := ov.DailyTotals["fav"]; ok {
		totals.Fav = v
	}
	if v, ok := ov.DailyTotals["search"]; ok {
		totals.Search = v
	}
	if v, ok := ov.DailyTotals["avgPrice"]; ok {
		totals.AvgPrice = v
	}
	if v, ok := ov.DailyTotals["conversionRate"]; ok {
		totals.ConvRate = v
	}
}

// generateJdTrafficAIOverride 调用 DeepSeek 重新生成当日流量分布并写缓存。
func (a *app) generateJdTrafficAIOverride(user *merchantUser, binding *userIndustryBinding, date string) (*jdTrafficAIOverride, error) {
	weekDay := []string{"日", "一", "二", "三", "四", "五", "六"}[cstNow().Weekday()]
	seg := binding.IndustryName
	if binding.SubIndustry != "" {
		seg += "（细分：" + binding.SubIndustry + "）"
	}
	subCats := a.getIndustrySubCategories(binding.IndustryCode)
	if len(subCats) == 0 {
		subCats = a.deriveIndustrySubCategories(binding.IndustryCode, binding.IndustryName)
	}
	if len(subCats) > 6 {
		subCats = subCats[:6]
	}

	prompt := "你是京东平台流量数据分析师。为「" + seg + "」类目生成今日（" + date + "，周" + weekDay + "）京东平台单日流量分布数据。\n" +
		"严格输出 JSON 对象（不要解释、不要 markdown），字段与取值范围：\n" +
		`- "dailyTotals": {"pv":整数,"uv":整数,"visitors":整数,"addCart":整数,"fav":整数,"search":整数,"avgPrice":数字,"conversionRate":数字}` +
		"（uv 取 20万~40万；pv 为 uv 的 2.5~4 倍；visitors≈uv 的 1.02~1.08 倍；addCart 为 uv 的 15%~22%；fav 为 uv 的 6%~10%；search 为 uv 的 120%~170%；avgPrice 为客单价 10~5000；conversionRate 为百分比 1~12，保留 2 位小数）\n" +
		`- "hourlyWeights": 恰好 24 个小数的数组（合计为 1，保留 4 位小数），体现京东流量潮汐：0-6 点低谷、10 点与 20-22 点双高峰` + "\n" +
		`- "sources": 5~7 个 {"name":"...","pct":数字}（自然搜索/付费广告/活动会场/直接访问/社交媒体/站外引流，pct 合计 100）` + "\n" +
		`- "regions": 8~10 个 {"region":"省份名","pct":数字}（按该行业消费地域倾向排序，pct 合计 100）` + "\n" +
		`- "devices": 3 个 {"name":"移动端/PC端/平板","pct":数字}（pct 合计 100）` + "\n" +
		`- "categories": 4~6 个 {"name":"...","pct":数字}（name 从这些细分品类中取：` + strings.Join(subCats, "、") + "，pct 合计 100）\n" +
		`- "newVisitorPct": 新访客占比（30~60）` + "\n" +
		`- "funnel": {"clickPct":20~45,"cartPct":4~10,"orderPct":1.5~5,"payPct":1.2~4.5}（依次递减，均为相对曝光量的百分比）`

	aiPayload := aiExecuteInput{
		Prompt:          prompt,
		ModelPreset:     "report_standard",
		BizModule:       "jd_traffic",
		Stream:          false,
		ResponseFormat:  "json_object",
		MaxTokens:       4096,
		DisableThinking: true,
		ForceModelName:  ocrTextModelName,
	}
	if err := normalizeAIExecutePayload(&aiPayload); err != nil {
		return nil, err
	}
	outcome, err := a.executeMerchantAIPreset(context.Background(), user, aiPayload)
	if err != nil {
		return nil, err
	}
	text, _ := outcome.Result.OutputPayload["text"].(string)
	clean := sanitizeAIJSON(extractJSONFromAIOutput(text))

	var ov jdTrafficAIOverride
	if err := json.Unmarshal([]byte(clean), &ov); err != nil {
		return nil, fmt.Errorf("AI 输出解析失败: %w", err)
	}
	ov.GeneratedAt = cstNow().Format("2006-01-02 15:04:05")

	// 校验与归一化：任一关键结构无效则丢弃该部分（前端/页面回退模拟值）
	ov.Sources = jdNormPcts(ov.Sources, 3)
	ov.Regions = jdNormPcts(ov.Regions, 5)
	ov.Devices = jdNormPcts(ov.Devices, 3)
	ov.Categories = jdNormPcts(ov.Categories, 3)
	if len(ov.HourlyWeights) != 24 {
		ov.HourlyWeights = nil
	} else {
		wsum := 0.0
		for _, w := range ov.HourlyWeights {
			if w < 0 || w > 1 {
				w = 0
			}
			wsum += w
		}
		if wsum <= 0 {
			ov.HourlyWeights = nil
		} else {
			for i := range ov.HourlyWeights {
				ov.HourlyWeights[i] = ov.HourlyWeights[i] / wsum
			}
		}
	}
	if ov.NewVisitorPct < 20 || ov.NewVisitorPct > 70 {
		ov.NewVisitorPct = 0
	}
	if ov.Funnel != nil {
		click, cok := ov.Funnel["clickPct"]
		cart, aok := ov.Funnel["cartPct"]
		order, ook := ov.Funnel["orderPct"]
		pay, pok := ov.Funnel["payPct"]
		if !cok || !aok || !ook || !pok || click <= 0 || click >= 100 {
			ov.Funnel = nil
		} else {
			clampDec := func(v, hi float64) float64 { if v <= 0 || v >= hi { return hi * 0.8 }; return v }
			ov.Funnel["cartPct"] = clampDec(cart, click)
			ov.Funnel["orderPct"] = clampDec(order, ov.Funnel["cartPct"])
			ov.Funnel["payPct"] = clampDec(pay, ov.Funnel["orderPct"])
			ov.Funnel["clickPct"] = clampDec(click, 100)
		}
	}
	if len(ov.DailyTotals) > 0 {
		cleanTotals := map[string]float64{}
		clampRange := func(k string, lo, hi float64) {
			if v, ok := ov.DailyTotals[k]; ok && v >= lo && v <= hi {
				cleanTotals[k] = v
			}
		}
		clampRange("pv", 100000, 5000000)
		clampRange("uv", 100000, 2000000)
		clampRange("visitors", 100000, 2000000)
		clampRange("addCart", 1000, 1000000)
		clampRange("fav", 1000, 1000000)
		clampRange("search", 10000, 5000000)
		clampRange("avgPrice", 10, 5000)
		clampRange("conversionRate", 0.5, 15)
		ov.DailyTotals = cleanTotals
	}

	if b, err := json.Marshal(ov); err == nil {
		_ = a.setSetting(jdTrafficAICacheKey(user.ID, binding.IndustryCode, date), string(b))
	}
	log.Printf("[jd_traffic] AI 重新分析完成（行业=%s，日期=%s，模型=%s）", binding.IndustryCode, date, outcome.Result.ModelName)
	return &ov, nil
}

// handleUserJdTrafficRegenerate POST /api/jd-traffic/regenerate — 触发 AI 重新分析。
func (a *app) handleUserJdTrafficRegenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询行业绑定失败", 50001)
		return
	}
	if binding == nil {
		writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
		return
	}
	binding = a.effectiveIndustryBinding(binding)
	regenKey := user.ID + "|" + binding.IndustryCode
	if _, loaded := jdTrafficRegenRunning.LoadOrStore(regenKey, true); loaded {
		writeError(w, http.StatusConflict, "该行业正在重新分析中，请稍候", 40009)
		return
	}
	defer jdTrafficRegenRunning.Delete(regenKey)

	ov, err := a.generateJdTrafficAIOverride(user, binding, cstNow().Format("2006-01-02"))
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		log.Printf("[jd_traffic] AI 重新分析失败（用户=%s）: %v", user.ID, err)
		writeError(w, http.StatusInternalServerError, "AI 重新分析失败: "+err.Error(), 50001)
		return
	}
	writeSuccess(w, ov)
}

// ─── API 处理器 ────────────────────────────────────────

// handleUserJdTraffic GET /api/jd-traffic — 24h 流量分布 + 丰富陈列（行业感知）
func (a *app) handleUserJdTraffic(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	// 行业绑定检查
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询行业绑定失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{
			"binding": nil,
			"status":  "no_binding",
			"message": "请先绑定行业后再查看京东流量数据",
		})
		return
	}

	industryCode := binding.IndustryCode
	industryName := binding.IndustryName

	// 获取子类目标签
	subCats := a.getIndustrySubCategories(industryCode)
	if len(subCats) == 0 {
		subCats = a.deriveIndustrySubCategories(industryCode, industryName)
	}

	now := cstNow()
	today := now.Format("2006-01-02")
	totals := computeJdDailyTotals(now, industryCode)
	// AI 重新分析缓存命中时覆盖核心指标（GMV 仍由下方市场指数锚定）
	ov := a.getJdTrafficAIOverride(user.ID, industryCode, today)
	if ov != nil {
		jdApplyTotalsOverride(ov, &totals)
	}
	// 用 DeepSeek 生成的市场指数 total_gmv 覆盖公式计算的 GMV，确保两页面数据协调
	gmvTrend := 0.0
	if miRow, _ := a.getMarketIndexByDate(user.ID, industryCode, today); miRow != nil {
		if miRow.TotalGmv > 0 {
			totals.GMV = miRow.TotalGmv
			if totals.AvgPrice > 0 {
				totals.Orders = totals.GMV * 10000 / totals.AvgPrice
			}
		}
		gmvTrend = miRow.ChangeRate
	}
	currentHour := now.Hour()

	// 24h 分布（不输出具体金额，用成交指数代替）
	hours := make([]map[string]interface{}, 24)
	for h := 0; h < 24; h++ {
		w := jdNormalizedWeights[h]
		if ov != nil && len(ov.HourlyWeights) == 24 {
			w = ov.HourlyWeights[h]
		}
		hours[h] = map[string]interface{}{
			"hour":           h,
			"pv":             round0(totals.PV * w),
			"uv":             round0(totals.UV * w),
			"visitors":       round0(totals.Visitors * w),
			"gmvIndex":       round2(w * 100), // 该时段成交指数（0-100，基于流量权重）
			"orders":         round0(totals.Orders * w),
			"conversionRate": round2(totals.ConvRate * (0.85 + 0.3*(w/(1.0/24.0)))),
			"isActual":       h <= currentHour,
		}
	}

	// 流量来源分布（AI 重新分析命中时使用 AI 生成结果）
	var sources []map[string]interface{}
	if ov != nil && len(ov.Sources) > 0 {
		sources = make([]map[string]interface{}, 0, len(ov.Sources))
		for _, s := range ov.Sources {
			sources = append(sources, map[string]interface{}{"name": s.Name, "pct": s.Pct})
		}
	} else {
		sources = []map[string]interface{}{
			{"name": "自然搜索", "pct": 38.0 + seededJitter(today, "src1")*2},
			{"name": "付费广告", "pct": 22.0 + seededJitter(today, "src2")*2},
			{"name": "活动会场", "pct": 15.0 + seededJitter(today, "src3")*1.5},
			{"name": "直接访问", "pct": 12.0 + seededJitter(today, "src4")*1.5},
			{"name": "社交媒体", "pct": 8.0 + seededJitter(today, "src5")*1},
			{"name": "站外引流", "pct": 5.0 + seededJitter(today, "src6")*1},
		}
	}

	// 热搜关键词：完全来自商家后台采集数据（不再由 AI 生成），未采集时为空列表
	collectedKw, kwDate, kwOK := a.jdCollectedHotKeywords(user.ID, user.MerchantID)
	if kwOK && len(collectedKw) > 0 {
		first := collectedKw[0]
		log.Printf("[jd_traffic] 热搜词采用采集数据（用户=%s，日期=%s，%d 条，示例: %s 搜索%s 点击%s 点击率%s 成交%s 搜索推广参考价%s）",
			user.ID, kwDate, len(collectedKw),
			first["word"], first["searchUsers"], first["clickUsers"], first["clickRate"], first["gmvAmount"], first["fastCarPrice"])
	}

	// 地域分布 TOP 10（AI 重新分析命中时使用 AI 生成结果）
	regions := []map[string]interface{}{}
	if ov != nil && len(ov.Regions) > 0 {
		for i, s := range ov.Regions {
			regions = append(regions, map[string]interface{}{
				"rank":   i + 1,
				"region": s.Name,
				"uv":     round0(totals.UV * s.Pct / 100),
				"pct":    round2(s.Pct),
			})
		}
	} else {
		regionBase := []string{"北京", "上海", "广东", "江苏", "浙江", "四川", "湖北", "山东", "福建", "河南"}
		regionSum := 0.0
		regionPcts := make([]float64, len(regionBase))
		for i := range regionBase {
			p := 16.0 - float64(i)*1.3 + seededJitter(today, fmt.Sprintf("rg%d", i))*1.2
			if p < 0.5 {
				p = 0.5
			}
			regionPcts[i] = p
			regionSum += p
		}
		for i, reg := range regionBase {
			pct := regionPcts[i] / regionSum * 100
			regions = append(regions, map[string]interface{}{
				"rank":   i + 1,
				"region": reg,
				"uv":     round0(totals.UV * pct / 100),
				"pct":    round2(pct),
			})
		}
	}

	// 设备分布（AI 重新分析命中时使用 AI 生成结果）
	var devices []map[string]interface{}
	if ov != nil && len(ov.Devices) > 0 {
		for _, d := range ov.Devices {
			devices = append(devices, map[string]interface{}{"name": d.Name, "pct": round2(d.Pct)})
		}
	} else {
		devices = []map[string]interface{}{
			{"name": "移动端", "pct": round2(68.0 + seededJitter(today, "dev1")*2)},
			{"name": "PC端", "pct": round2(26.0 + seededJitter(today, "dev2")*2)},
			{"name": "平板", "pct": round2(6.0 + seededJitter(today, "dev3")*1)},
		}
	}

	// 新老访客（AI 重新分析命中时使用 AI 生成占比）
	newPct := round2(42.0 + seededJitter(today, "newvis")*4)
	if ov != nil && ov.NewVisitorPct > 0 {
		newPct = round2(ov.NewVisitorPct)
	}
	returningPct := round2(100 - newPct)

	// 类目流量对比（行业感知）
	type catItem struct{ name, key string }
	var catBase []catItem
	if industryCode == "fresh_food" {
		catBase = []catItem{
			{"生鲜水产", "fresh"}, {"大闸蟹生鲜类", "crab"},
			{"大闸蟹礼券", "voucher"}, {"大闸蟹礼包", "package"},
		}
	} else {
		catKeys := []string{"cat1", "cat2", "cat3", "cat4"}
		for i, cat := range subCats {
			if i >= 4 {
				break
			}
			catBase = append(catBase, catItem{cat, catKeys[i]})
		}
		for len(catBase) < 4 {
			catBase = append(catBase, catItem{"其他", catKeys[len(catBase)]})
		}
	}
	categories := make([]map[string]interface{}, len(catBase))
	catPcts := make([]float64, len(catBase))
	basePcts := []float64{30, 28, 24, 18}
	catSum := 0.0
	for i := range catBase {
		p := basePcts[i%4] + seededJitter(today, fmt.Sprintf("cat%d", i))*3
		if p < 5 {
			p = 5
		}
		catPcts[i] = p
		catSum += p
	}
	for i, c := range catBase {
		pct := catPcts[i] / catSum * 100
		categories[i] = map[string]interface{}{
			"name": c.name,
			"key":  c.key,
			"pv":   round0(totals.PV * pct / 100),
			"uv":   round0(totals.UV * pct / 100),
			"pct":  round2(pct),
		}
	}
	// AI 重新分析命中时使用 AI 生成的类目占比与名称
	if ov != nil && len(ov.Categories) >= 3 {
		categories = make([]map[string]interface{}, 0, len(ov.Categories))
		for i, c := range ov.Categories {
			key := fmt.Sprintf("cat%d", i+1)
			for _, cb := range catBase {
				if cb.name == c.Name {
					key = cb.key
					break
				}
			}
			categories = append(categories, map[string]interface{}{
				"name": c.Name,
				"key":  key,
				"pv":   round0(totals.PV * c.Pct / 100),
				"uv":   round0(totals.UV * c.Pct / 100),
				"pct":  round2(c.Pct),
			})
		}
	}

	// 转化漏斗（AI 重新分析命中时使用 AI 生成的漏斗占比，均为相对曝光量百分比）
	expose := totals.PV
	click := expose * (0.35 + seededJitter(today, "fn1")*0.03)
	cart := click * (0.18 + seededJitter(today, "fn2")*0.02)
	order := cart * (0.42 + seededJitter(today, "fn3")*0.03)
	pay := order * (0.88 + seededJitter(today, "fn4")*0.02)
	if ov != nil && ov.Funnel != nil {
		if v, ok := ov.Funnel["clickPct"]; ok {
			click = expose * v / 100
		}
		if v, ok := ov.Funnel["cartPct"]; ok {
			cart = expose * v / 100
		}
		if v, ok := ov.Funnel["orderPct"]; ok {
			order = expose * v / 100
		}
		if v, ok := ov.Funnel["payPct"]; ok {
			pay = expose * v / 100
		}
	}
	funnel := []map[string]interface{}{
		{"stage": "expose", "name": "曝光", "value": round0(expose), "rate": 100.0},
		{"stage": "click", "name": "点击", "value": round0(click), "rate": round2(click / expose * 100)},
		{"stage": "cart", "name": "加购", "value": round0(cart), "rate": round2(cart / expose * 100)},
		{"stage": "order", "name": "下单", "value": round0(order), "rate": round2(order / expose * 100)},
		{"stage": "pay", "name": "支付", "value": round0(pay), "rate": round2(pay / expose * 100)},
	}

	// 近期数据明细（过去 7 天，不含今日与未来；不输出具体金额）
	weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
	recentDays := make([]map[string]interface{}, 7)
	for i := 0; i < 7; i++ {
		day := now.AddDate(0, 0, -(7 - i)) // 7天前 → 昨天，正序
		dt := computeJdDailyTotals(day, industryCode)
		// 从 market_index 表读取该日的 DeepSeek changeRate 作为成交趋势
		dayTrend := 0.0
		if miRow, _ := a.getMarketIndexByDate(user.ID, industryCode, day.Format("2006-01-02")); miRow != nil {
			dayTrend = miRow.ChangeRate
		}
		recentDays[i] = map[string]interface{}{
			"date":           day.Format("2006-01-02"),
			"weekday":        "周" + weekdays[int(day.Weekday())],
			"pv":             round0(dt.PV),
			"uv":             round0(dt.UV),
			"visitors":       round0(dt.Visitors),
			"gmvTrend":       round2(dayTrend), // 成交趋势（环比%）
			"orders":         round0(dt.Orders),
			"addCart":        round0(dt.AddCart),
			"fav":            round0(dt.Fav),
			"conversionRate": round2(dt.ConvRate),
			"seasonFactor":   round2(dt.SeasonFactor),
		}
	}

	// AI 重新分析缓存命中时向前端透出生成时间（未命中为空串）
	aiGeneratedAt := ""
	if ov != nil {
		aiGeneratedAt = ov.GeneratedAt
	}

	writeSuccess(w, map[string]interface{}{
		"binding":      map[string]interface{}{"industryCode": industryCode, "industryName": industryName},
		"status":       "ready",
		"industryName": industryName,
		"date":         today,
		"currentHour":  currentHour,
		"gmvTrend":     round2(gmvTrend), // 成交趋势（环比%，基于 DeepSeek 市场指数）
		"aiGeneratedAt": aiGeneratedAt,
		"dailyTotals": map[string]interface{}{
			"pv":             round0(totals.PV),
			"uv":             round0(totals.UV),
			"visitors":       round0(totals.Visitors),
			"orders":         round0(totals.Orders),
			"addCart":        round0(totals.AddCart),
			"fav":            round0(totals.Fav),
			"search":         round0(totals.Search),
			"avgPrice":       round1(totals.AvgPrice),
			"conversionRate": round2(totals.ConvRate),
			"seasonFactor":   round2(totals.SeasonFactor),
		},
		"hours":             hours,
		"sources":           sources,
		"collectedKeywords": collectedKw,
		"keywordsDate":      kwDate,
		"regions":           regions,
		"devices":     devices,
		"visitorType": map[string]interface{}{
			"newPct":         newPct,
			"returningPct":   returningPct,
			"newCount":       round0(totals.UV * newPct / 100),
			"returningCount": round0(totals.UV * returningPct / 100),
		},
		"categories": categories,
		"funnel":     funnel,
		"recentDays": recentDays,
	})
}

// handleUserJdTrafficLive GET /api/jd-traffic/live — 实时卡片数据（5s 轮询，行业感知）
func (a *app) handleUserJdTrafficLive(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		writeSuccess(w, map[string]interface{}{"loaded": false})
		return
	}

	st := a.getJdLiveState(user.ID, binding.IndustryCode)
	st.mu.Lock()
	date := st.date
	totals := st.totals
	cumBase := st.cumBase
	growth := st.growth
	baseNoise := st.baseNoise
	instBase := st.instBase
	drift := st.drift
	loaded := st.loaded
	st.mu.Unlock()

	if !loaded || date == "" {
		writeSuccess(w, map[string]interface{}{"loaded": false})
		return
	}

	cum := func(key string, daily float64) float64 {
		v := cumBase[key] + growth[key] + baseNoise[key]
		if v < 0 {
			v = 0
		}
		if cap := daily * 1.18; v > cap {
			v = cap
		}
		return v
	}
	inst := func(key string) float64 {
		v := instBase[key] + drift[key]
		if v < 0 {
			v = 0
		}
		return v
	}

	// 从 market_index 表读取 DeepSeek changeRate 作为成交趋势（不输出具体金额）
	gmvTrend := 0.0
	if miRow, _ := a.getMarketIndexByDate(user.ID, binding.IndustryCode, date); miRow != nil {
		gmvTrend = miRow.ChangeRate
	}

	writeSuccess(w, map[string]interface{}{
		"loaded":             true,
		"date":               date,
		"currentHour":        cstNow().Hour(),
		"todayPV":            round0(cum("todayPV", totals.PV)),
		"todayUV":            round0(cum("todayUV", totals.UV)),
		"todayVisitors":      round0(cum("todayVisitors", totals.Visitors)),
		"gmvTrend":           round2(gmvTrend), // 成交趋势（环比%，基于 DeepSeek 市场指数）
		"todayOrders":        round0(cum("todayOrders", totals.Orders)),
		"todayAddCart":       round0(cum("todayAddCart", totals.AddCart)),
		"todayFav":           round0(cum("todayFav", totals.Fav)),
		"todaySearch":        round0(cum("todaySearch", totals.Search)),
		"onlineVisitors":     round0(inst("onlineVisitors")),
		"avgSessionDuration": round1(inst("avgSessionDuration")),
		"bounceRate":         round2(inst("bounceRate")),
		"conversionRate":     round2(inst("conversionRate")),
		"searchHotness":      round1(inst("searchHotness")),
		"pagePerVisitor":     round2(inst("pagePerVisitor")),
	})
}

// round0 取整（用于计数类指标）。
func round0(v float64) float64 {
	if v < 0 {
		v = 0
	}
	return float64(int64(v + 0.5))
}
