package main

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

// ─── 京东单日流量分布（24h）────────────────────────────
//
// 本模块为「单日流量分布（京东）」页面提供数据，聚焦生鲜水产 / 大闸蟹生鲜类 /
// 大闸蟹礼券 / 大闸蟹礼包 四个细分类目在京东平台的 24 小时流量分布。
//
// 数据允许猜测：所有口径由公式 + 季节因子 + 确定性抖动生成，不依赖 DB 与 DeepSeek。
// 实时卡片由 5s 推进的模拟器驱动，累计型指标日内单调上扬、跨日归零；瞬时型指标
// 反映当前时段状态、跨日保留连续。

// jdHourWeights 京东平台 24 小时流量权重（电商典型日曲线）。
// 黄金时段 20-22 最高，凌晨 2-4 谷底。sum 略偏离 1，使用前归一化。
var jdHourWeights = [24]float64{
	0.012, 0.008, 0.006, 0.006, 0.008, 0.015, // 0-5 凌晨谷底
	0.025, 0.035, 0.045, 0.055,               // 6-9 早晨上升
	0.060, 0.058, 0.045,                      // 10-12 上午高峰
	0.040, 0.052,                             // 13-14 午后
	0.060, 0.062, 0.058,                      // 15-17 下午高峰
	0.060, 0.065, 0.075, 0.080,               // 18-21 晚间黄金
	0.055, 0.030,                             // 22-23 深夜回落
}

// jdNormalizedWeights 把 jdHourWeights 归一化为总和 1.0。
var jdNormalizedWeights = func() [24]float64 {
	var sum float64
	for _, w := range jdHourWeights {
		sum += w
	}
	var out [24]float64
	for i, w := range jdHourWeights {
		out[i] = w / sum
	}
	return out
}()

// jdCumulativeWeight 返回从 0 点到 t 时刻的累计权重（0..1）。
// 凌晨接近 0，午夜前接近 1；用于把日总量按时间进度分摊到「今日累计」卡片。
func jdCumulativeWeight(t time.Time) float64 {
	hour := t.Hour()
	min := t.Minute()
	sec := t.Second()
	var cum float64
	for i := 0; i < hour; i++ {
		cum += jdNormalizedWeights[i]
	}
	// 当前小时内的进度
	frac := float64(min*60+sec) / 3600.0
	cum += jdNormalizedWeights[hour] * frac
	return cum
}

// jdSeasonFactor 大闸蟹行业季节因子（与 market_index 一致）。
func jdSeasonFactor(t time.Time) float64 {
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

// jdDailyTotals 由日期 + 季节因子 + 确定性抖动估算的当日全量口径。
// 同一日期结果稳定（幂等），不同日期因抖动呈现非整数真实感。
type jdDailyTotals struct {
	Date         string
	SeasonFactor float64
	PV           float64 // 页面浏览量
	UV           float64 // 独立访客
	Visitors     float64 // 访客数（略高于 UV，统计口径）
	GMV          float64 // 成交额（万元）
	Orders       float64 // 订单量（单）
	AddCart      float64 // 加购数
	Fav          float64 // 收藏数
	Search       float64 // 搜索次数
	AvgPrice     float64 // 客单价（元）
	ConvRate     float64 // 转化率（%）
}

func computeJdDailyTotals(date time.Time) jdDailyTotals {
	ds := date.Format("2006-01-02")
	sf := jdSeasonFactor(date)
	j := func(salt string) float64 { return seededJitter(ds, salt) } // -1..1 确定性抖动

	avgPrice := 300 + j("price")*30      // 270-330 元
	convRate := 3.2 + j("conv")*0.8      // 2.4-4.0 %（旺季会更高，下面再调）
	convRate *= (1.0 + (sf - 1.0) * 0.12) // 旺季转化率上浮
	gmv := 12000 * sf * (1.0 + j("gmv")*0.08)           // 万元
	orders := gmv * 10000 / avgPrice                      // 单（gmv 万元 → 元 ÷ 客单价）
	uv := 260000 * sf * (1.0 + j("uv")*0.06)             // 独立访客
	pv := uv * (3.2 + j("ppv")*0.3)                       // 人均 2.9-3.5 页
	visitors := uv * (1.04 + j("vis")*0.02)               // 访客数略高于 UV
	addCart := uv * (0.18 + j("cart")*0.03)               // 加购率 15-21%
	fav := uv * (0.08 + j("fav")*0.02)                    // 收藏率 6-10%
	search := uv * (1.4 + j("search")*0.2)                // 人均搜索 1.2-1.6 次

	return jdDailyTotals{
		Date: ds, SeasonFactor: sf,
		PV: pv, UV: uv, Visitors: visitors,
		GMV: gmv, Orders: orders,
		AddCart: addCart, Fav: fav, Search: search,
		AvgPrice: avgPrice, ConvRate: convRate,
	}
}

// ─── 实时模拟器状态 ────────────────────────────────────

// jdTrafficLiveState 京东流量实时模拟器状态。
//
// 指标分两类：
//   - 累计型（todayPV/UV/Visitors/GMV/Orders/AddCart/Fav/Search）：当日累计，跨日归零、
//     日内单调上扬。live = cumBase + growth + baseNoise，cumBase 每 60s 按 cumulativeWeight
//     重算（max 保护防下降），growth 每 5s 单调递增，baseNoise 一次性噪声。
//   - 瞬时型（onlineVisitors/avgSessionDuration/bounceRate/convRate/searchHotness/pagePerVisitor）：
//     反映当前时段状态，跨日保留连续。live = instBase + drift，instBase 随当前小时强度变化，
//     drift 均值回归随机浮动。
type jdTrafficLiveState struct {
	date      string
	totals    jdDailyTotals // 当日全量口径（跨日重算）
	cumBase   map[string]float64 // 累计型基准（按 cumulativeWeight 算）
	growth    map[string]float64 // 累计型增长（单调递增）
	baseNoise map[string]float64 // 累计型一次性噪声
	instBase  map[string]float64 // 瞬时型基准（随当前小时强度）
	drift     map[string]float64 // 瞬时型漂移（均值回归）
	r         *rand.Rand
	mu        sync.RWMutex
	loaded    bool
}

// initJdTrafficSimulator 初始化京东流量实时模拟器。
func initJdTrafficSimulator(a *app) {
	a.jdLiveState = &jdTrafficLiveState{
		cumBase:   map[string]float64{},
		growth:    map[string]float64{},
		baseNoise: map[string]float64{},
		instBase:  map[string]float64{},
		drift:     map[string]float64{},
		r:         rand.New(rand.NewSource(time.Now().UnixNano() + 7777)),
	}
	a.reloadJdBase()

	go a.runJdTrafficSimulator()

	// 每 30s 刷新基准（重算累计型 cumBase + 瞬时型 instBase；跨日归零）
	go func() {
		tk := time.NewTicker(30 * time.Second)
		defer tk.Stop()
		for range tk.C {
			a.reloadJdBase()
		}
	}()

	log.Printf("[industry_backend] 京东流量实时模拟器已启动 (5s 推进 / 30s 基准刷新)")
}

// reloadJdBase 重算京东流量基准。
//   - 跨日：重算当日 totals，累计型归零、瞬时型按新日 + 当前小时重算、保留 drift（连续）。
//   - 同日：累计型 cumBase = totals × cumulativeWeight，max 保护防下降；瞬时型 instBase 按当前小时重算。
func (a *app) reloadJdBase() {
	now := cstNow()
	today := now.Format("2006-01-02")
	totals := computeJdDailyTotals(now)
	cw := jdCumulativeWeight(now)
	hour := now.Hour()
	hourFactor := jdNormalizedWeights[hour] / (1.0 / 24.0) // 当前小时强度 vs 日均（>1 高峰，<1 谷底）

	a.jdLiveState.mu.Lock()
	defer a.jdLiveState.mu.Unlock()

	oldDate := a.jdLiveState.date

	if oldDate != today {
		// 跨日：累计归零，瞬时重算，保留 drift
		a.jdLiveState.date = today
		a.jdLiveState.totals = totals
		a.jdLiveState.cumBase = map[string]float64{
			"todayPV":       0,
			"todayUV":       0,
			"todayVisitors": 0,
			"todayGMV":      0,
			"todayOrders":   0,
			"todayAddCart":  0,
			"todayFav":      0,
			"todaySearch":   0,
		}
		a.jdLiveState.growth = map[string]float64{}
		a.jdLiveState.baseNoise = map[string]float64{
			"todayPV":       totals.PV * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayUV":       totals.UV * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayVisitors": totals.Visitors * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayGMV":      totals.GMV * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayOrders":   totals.Orders * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayAddCart":  totals.AddCart * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todayFav":      totals.Fav * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
			"todaySearch":   totals.Search * 0.0008 * (a.jdLiveState.r.Float64() - 0.5),
		}
		a.jdLiveState.instBase = a.computeInstBase(totals, hourFactor)
		a.jdLiveState.loaded = true
		log.Printf("[industry_backend] 京东流量模拟器: 切换到 %s (累计归零, season=%.1f)", today, totals.SeasonFactor)
		return
	}

	// 同日：刷新 totals（防跨日边界抖动）+ 重算 cumBase（max 保护）+ 重算 instBase
	a.jdLiveState.totals = totals

	// 累计型 cumBase = totals × cumulativeWeight，max(新基准, 当前live) 防下降
	cumFields := map[string]float64{
		"todayPV":       totals.PV,
		"todayUV":       totals.UV,
		"todayVisitors": totals.Visitors,
		"todayGMV":      totals.GMV,
		"todayOrders":   totals.Orders,
		"todayAddCart":  totals.AddCart,
		"todayFav":      totals.Fav,
		"todaySearch":   totals.Search,
	}
	for k, daily := range cumFields {
		newBase := daily * cw
		currentLive := a.jdLiveState.cumBase[k] + a.jdLiveState.growth[k] + a.jdLiveState.baseNoise[k]
		if newBase < currentLive {
			newBase = currentLive // max 保护：累计型不可下降
		}
		// 上限：日总量的 1.18 倍，防止 growth 长期累积跑飞
		if cap := daily * 1.18; newBase > cap {
			newBase = cap
		}
		a.jdLiveState.cumBase[k] = newBase
		a.jdLiveState.growth[k] = 0 // 折入基准，重新累计
	}
	a.jdLiveState.instBase = a.computeInstBase(totals, hourFactor)
}

// computeInstBase 按当前小时强度计算瞬时型基准。
func (a *app) computeInstBase(t jdDailyTotals, hourFactor float64) map[string]float64 {
	// 当前在线访客 ≈ 日 UV × 当前小时权重 × 并发系数（高峰多、谷底少）
	// 系数 0.5：按平均会话 3-4 分钟估算，峰值在线 ≈ 日 UV × 8% × 0.5 ≈ 日 UV × 4%
	online := t.UV * jdNormalizedWeights[cstNow().Hour()] * 0.5
	if online < 50 {
		online = 50
	}
	// 停留时长：高峰略长（用户沉浸），谷底略短
	session := 165 + 45*hourFactor // 120-255 秒
	// 跳出率：谷底高（零散访问）、高峰低（目的性强）
	bounce := 46 - 8*hourFactor // 30-54 %
	// 转化率：沿用当日口径，高峰时段略升
	conv := t.ConvRate * (0.85 + 0.3*hourFactor)
	if conv < 0.5 {
		conv = 0.5
	}
	// 搜索热度指数（0-100）
	hotness := 35 + 55*hourFactor
	if hotness > 100 {
		hotness = 100
	}
	// 人均页面
	ppv := 3.0 + 0.6*hourFactor
	return map[string]float64{
		"onlineVisitors":      online,
		"avgSessionDuration":  session,
		"bounceRate":          bounce,
		"conversionRate":      conv,
		"searchHotness":       hotness,
		"pagePerVisitor":      ppv,
	}
}

// runJdTrafficSimulator 每 5s 推进一次：累计型按当前小时速率单调递增，瞬时型均值回归浮动。
func (a *app) runJdTrafficSimulator() {
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for range tk.C {
		a.jdLiveState.mu.Lock()
		if !a.jdLiveState.loaded {
			a.jdLiveState.mu.Unlock()
			a.reloadJdBase()
			continue
		}
		t := a.jdLiveState.totals
		hour := cstNow().Hour()
		w := jdNormalizedWeights[hour]
		// 每 5s 的累计增量 ≈ 日总量 × 当前小时权重 × (5/3600) × (0.8..1.4 随机)
		inc := func(daily float64) float64 {
			return daily * w * (5.0 / 3600.0) * (0.8 + a.jdLiveState.r.Float64()*0.6)
		}
		a.jdLiveState.growth["todayPV"] += inc(t.PV)
		a.jdLiveState.growth["todayUV"] += inc(t.UV)
		a.jdLiveState.growth["todayVisitors"] += inc(t.Visitors)
		a.jdLiveState.growth["todayGMV"] += inc(t.GMV)
		a.jdLiveState.growth["todayOrders"] += inc(t.Orders)
		a.jdLiveState.growth["todayAddCart"] += inc(t.AddCart)
		a.jdLiveState.growth["todayFav"] += inc(t.Fav)
		a.jdLiveState.growth["todaySearch"] += inc(t.Search)

		// 瞬时型：均值回归浮动（drift 衰减 + 随机扰动）
		a.jdLiveState.drift["onlineVisitors"] = a.jdLiveState.drift["onlineVisitors"]*0.85 + (a.jdLiveState.r.Float64()-0.5)*float64(t.UV)*0.0004
		a.jdLiveState.drift["avgSessionDuration"] = a.jdLiveState.drift["avgSessionDuration"]*0.9 + (a.jdLiveState.r.Float64()-0.5)*6.0
		a.jdLiveState.drift["bounceRate"] = a.jdLiveState.drift["bounceRate"]*0.92 + (a.jdLiveState.r.Float64()-0.5)*0.8
		a.jdLiveState.drift["conversionRate"] = a.jdLiveState.drift["conversionRate"]*0.92 + (a.jdLiveState.r.Float64()-0.5)*0.15
		a.jdLiveState.drift["searchHotness"] = a.jdLiveState.drift["searchHotness"]*0.88 + (a.jdLiveState.r.Float64()-0.5)*3.0
		a.jdLiveState.drift["pagePerVisitor"] = a.jdLiveState.drift["pagePerVisitor"]*0.9 + (a.jdLiveState.r.Float64()-0.5)*0.1

		a.jdLiveState.mu.Unlock()
	}
}

// ─── API 处理器 ────────────────────────────────────────

// handleUserJdTraffic GET /api/user/jd-traffic — 24h 流量分布 + 丰富陈列
func (a *app) handleUserJdTraffic(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}
	now := cstNow()
	today := now.Format("2006-01-02")
	totals := computeJdDailyTotals(now)
	currentHour := now.Hour()

	// 24h 分布：每小时按权重分摊日总量；已过小时标 actual，未来小时标 forecast
	hours := make([]map[string]interface{}, 24)
	for h := 0; h < 24; h++ {
		w := jdNormalizedWeights[h]
		hours[h] = map[string]interface{}{
			"hour":           h,
			"pv":             round0(totals.PV * w),
			"uv":             round0(totals.UV * w),
			"visitors":       round0(totals.Visitors * w),
			"gmv":            round1(totals.GMV * w),
			"orders":         round0(totals.Orders * w),
			"conversionRate": round2(totals.ConvRate * (0.85 + 0.3*(w/(1.0/24.0)))),
			"isActual":       h <= currentHour,
		}
	}

	// 流量来源分布（6 渠道）
	sources := []map[string]interface{}{
		{"name": "自然搜索", "pct": 38.0 + seededJitter(today, "src1")*2},
		{"name": "付费广告", "pct": 22.0 + seededJitter(today, "src2")*2},
		{"name": "活动会场", "pct": 15.0 + seededJitter(today, "src3")*1.5},
		{"name": "直接访问", "pct": 12.0 + seededJitter(today, "src4")*1.5},
		{"name": "社交媒体", "pct": 8.0 + seededJitter(today, "src5")*1},
		{"name": "站外引流", "pct": 5.0 + seededJitter(today, "src6")*1},
	}

	// 热搜关键词 TOP 50（含长尾词），使用热度指数（0-100）+ 7 日走势
	kwBase := []string{
		// 核心词（头部高指数 80-98）
		"大闸蟹礼券", "阳澄湖大闸蟹", "大闸蟹价格", "大闸蟹礼盒", "生鲜水产",
		"大闸蟹哪家好", "大闸蟹鲜活", "蟹券兑换", "大闸蟹团购", "精品大闸蟹",
		"大闸蟹公母", "大闸蟹几两", "大闸蟹品牌", "阳澄湖认证", "大闸蟹礼卡",
		// 中尾词（40-75）
		"大闸蟹直销", "太湖大闸蟹", "固城湖大闸蟹", "大闸蟹优惠", "大闸蟹多少钱",
		"大闸蟹礼盒装", "大闸蟹4两", "大闸蟹3两", "母蟹蟹黄", "公蟹蟹膏",
		"大闸蟹顺丰", "大闸蟹冷链", "大闸蟹活鲜", "大闸蟹包邮", "大闸蟹券",
		// 长尾词（8-38）
		"阳澄湖大闸蟹礼券兑换", "大闸蟹礼盒4公4母", "阳澄湖大闸蟹价格表2026",
		"大闸蟹团购优惠活动", "精品大闸蟹礼盒定制", "大闸蟹鲜活顺丰发货",
		"太湖大闸蟹直销价格", "固城湖大闸蟹礼券", "大闸蟹3两母蟹多少钱",
		"大闸蟹4两公蟹价格", "阳澄湖大闸蟹防伪查询", "大闸蟹蟹黄饱满",
		"大闸蟹蟹膏哪个好吃", "大闸蟹礼卡电子券", "大闸蟹礼盒6只装",
		"大闸蟹礼盒8只装", "阳澄湖大闸蟹哪家正宗", "大闸蟹团购10份起",
		"大闸蟹鲜活冷链配送", "大闸蟹券有效期多久",
	}
	keywords := make([]map[string]interface{}, len(kwBase))
	for i, kw := range kwBase {
		// 热度指数（0-100）：头部词 80-98，中尾词 40-75，长尾词 8-38
		var idx float64
		if i < 15 {
			idx = 98 - float64(i)*1.3 + seededJitter(today, fmt.Sprintf("kwidx_%d", i))*2
		} else if i < 30 {
			idx = 76 - float64(i-15)*2.2 + seededJitter(today, fmt.Sprintf("kwidx_%d", i))*2
		} else {
			idx = 38 - float64(i-30)*0.7 + seededJitter(today, fmt.Sprintf("kwidx_%d", i))*1.5
		}
		if idx < 5 {
			idx = 5
		}

		trend := "down"
		switch i % 3 {
		case 0:
			trend = "up"
		case 1:
			trend = "stable"
		}

		// 7 日热度指数走势（d=0 为 6 天前，d=6 为今日）
		trend7d := make([]float64, 7)
		for d := 0; d < 7; d++ {
			dayStr := now.AddDate(0, 0, -(6 - d)).Format("2006-01-02")
			// 模拟走势：往前的日期指数略低，加上确定性抖动
			baseVal := idx - float64(6-d)*2.5
			jitter := seededJitter(dayStr, fmt.Sprintf("kw7d_%d", i)) * 3
			val := baseVal + jitter
			if val < 5 {
				val = 5
			}
			if val > 100 {
				val = 100
			}
			trend7d[d] = round1(val)
		}

		keywords[i] = map[string]interface{}{
			"rank":    i + 1,
			"word":    kw,
			"index":   round1(idx),
			"trend":   trend,
			"trend7d": trend7d,
		}
	}

	// 地域分布 TOP 10
	regionBase := []string{"北京", "上海", "广东", "江苏", "浙江", "四川", "湖北", "山东", "福建", "河南"}
	regions := make([]map[string]interface{}, len(regionBase))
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
		regions[i] = map[string]interface{}{
			"rank":   i + 1,
			"region": reg,
			"uv":     round0(totals.UV * pct / 100),
			"pct":    round2(pct),
		}
	}

	// 设备分布
	devices := []map[string]interface{}{
		{"name": "移动端", "pct": round2(68.0 + seededJitter(today, "dev1")*2)},
		{"name": "PC端", "pct": round2(26.0 + seededJitter(today, "dev2")*2)},
		{"name": "平板", "pct": round2(6.0 + seededJitter(today, "dev3")*1)},
	}

	// 新老访客
	newPct := round2(42.0 + seededJitter(today, "newvis")*4)
	returningPct := round2(100 - newPct)

	// 类目流量对比
	catBase := []struct{ name, key string }{
		{"生鲜水产", "fresh"}, {"大闸蟹生鲜类", "crab"}, {"大闸蟹礼券", "voucher"}, {"大闸蟹礼包", "package"},
	}
	categories := make([]map[string]interface{}, len(catBase))
	catPcts := []float64{30, 28, 24, 18} // 基础占比
	catSum := 0.0
	for i := range catBase {
		p := catPcts[i] + seededJitter(today, fmt.Sprintf("cat%d", i))*3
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

	// 转化漏斗：曝光 → 点击 → 加购 → 下单 → 支付
	expose := totals.PV
	click := expose * (0.35 + seededJitter(today, "fn1")*0.03)
	cart := click * (0.18 + seededJitter(today, "fn2")*0.02)
	order := cart * (0.42 + seededJitter(today, "fn3")*0.03)
	pay := order * (0.88 + seededJitter(today, "fn4")*0.02)
	funnel := []map[string]interface{}{
		{"stage": "expose", "name": "曝光", "value": round0(expose), "rate": 100.0},
		{"stage": "click", "name": "点击", "value": round0(click), "rate": round2(click/expose*100)},
		{"stage": "cart", "name": "加购", "value": round0(cart), "rate": round2(cart/expose*100)},
		{"stage": "order", "name": "下单", "value": round0(order), "rate": round2(order/expose*100)},
		{"stage": "pay", "name": "支付", "value": round0(pay), "rate": round2(pay/expose*100)},
	}

	writeSuccess(w, map[string]interface{}{
		"date":        today,
		"currentHour": currentHour,
		"dailyTotals": map[string]interface{}{
			"pv":           round0(totals.PV),
			"uv":           round0(totals.UV),
			"visitors":     round0(totals.Visitors),
			"gmv":          round1(totals.GMV),
			"orders":       round0(totals.Orders),
			"addCart":      round0(totals.AddCart),
			"fav":          round0(totals.Fav),
			"search":       round0(totals.Search),
			"avgPrice":     round1(totals.AvgPrice),
			"conversionRate": round2(totals.ConvRate),
			"seasonFactor": round2(totals.SeasonFactor),
		},
		"hours":      hours,
		"sources":    sources,
		"keywords":   keywords,
		"regions":    regions,
		"devices":    devices,
		"visitorType": map[string]interface{}{
			"newPct":         newPct,
			"returningPct":   returningPct,
			"newCount":       round0(totals.UV * newPct / 100),
			"returningCount": round0(totals.UV * returningPct / 100),
		},
		"categories": categories,
		"funnel":     funnel,
	})
}

// handleUserJdTrafficLive GET /api/user/jd-traffic/live — 实时卡片数据（5s 轮询）
func (a *app) handleUserJdTrafficLive(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}
	a.jdLiveState.mu.Lock()
	date := a.jdLiveState.date
	totals := a.jdLiveState.totals
	cumBase := a.jdLiveState.cumBase
	growth := a.jdLiveState.growth
	baseNoise := a.jdLiveState.baseNoise
	instBase := a.jdLiveState.instBase
	drift := a.jdLiveState.drift
	loaded := a.jdLiveState.loaded
	a.jdLiveState.mu.Unlock()

	if !loaded || date == "" {
		writeSuccess(w, map[string]interface{}{"loaded": false})
		return
	}

	// 累计型：cumBase + growth + baseNoise（单调上扬，clamp ≥ 0）
	cum := func(key string, daily float64) float64 {
		v := cumBase[key] + growth[key] + baseNoise[key]
		if v < 0 {
			v = 0
		}
		// 上限保护
		if cap := daily * 1.18; v > cap {
			v = cap
		}
		return v
	}
	// 瞬时型：instBase + drift（clamp ≥ 0）
	inst := func(key string) float64 {
		v := instBase[key] + drift[key]
		if v < 0 {
			v = 0
		}
		return v
	}

	writeSuccess(w, map[string]interface{}{
		"loaded":             true,
		"date":               date,
		"currentHour":        cstNow().Hour(),
		"todayPV":            round0(cum("todayPV", totals.PV)),
		"todayUV":            round0(cum("todayUV", totals.UV)),
		"todayVisitors":      round0(cum("todayVisitors", totals.Visitors)),
		"todayGMV":           round1(cum("todayGMV", totals.GMV)),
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
