package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ─── DeepSeek 返回的日指数条目 ───────────────────────

type dsDayIndex struct {
	Date           string  `json:"date"`
	Overall        float64 `json:"overall"`
	Fresh          float64 `json:"fresh"`
	Crab           float64 `json:"crab"`
	Voucher        float64 `json:"voucher"`
	Package        float64 `json:"package"`
	Trend          string  `json:"trend"`
	Factors        string  `json:"factors"`
	Summary        string  `json:"summary"`
	TotalGmv       float64 `json:"totalGmv"`       // 全市场总成交额（万元）
	OrderCount     float64 `json:"orderCount"`     // 订单量（万单）
	AvgPrice       float64 `json:"avgPrice"`       // 平均客单价（元）
	ActiveMerchants int    `json:"activeMerchants"`// 活跃商家数
	ConversionRate float64 `json:"conversionRate"` // 转化率（%）
	HotCategory    string  `json:"hotCategory"`    // 领涨类目
}

type dsMonthResponse struct {
	Days []dsDayIndex `json:"days"`
}

// ─── 提示词 ──────────────────────────────────────────

const marketIndexSystemPrompt = `你是大闸蟹电商行业数据分析专家，专注生鲜水产、大闸蟹类目、大闸蟹礼券、大闸蟹礼包的电商趋势分析。
根据大闸蟹行业季节性规律生成每日电商趋势指数（0-100）及交易规模多维数据。

关键季节规律：
- 1-3月：深淡季，春节礼券兑换小高峰，指数 20-35
- 4-6月：淡季养殖期，指数 30-40
- 7-8月：预售准备期，礼券开始销售，指数 40-55
- 9月：旺季启动，中秋节驱动礼券/礼包暴增，指数 70-90
- 10月：巅峰期，国庆+鲜活销售高峰，指数 85-95
- 11月：旺季后半，双十一促销，指数 70-85
- 12月：收尾期，指数 50-65

2026年中秋节10月6日，国庆10月1-7日。周末指数比工作日高5-10%。
相邻日变化不超过±15%。

交易规模多维数据生成规则（与指数强相关，随季节波动）：
- totalGmv 全市场总成交额（万元）：淡季 500-2000，旺季 8000-25000，国庆/中秋峰值可达 30000；与 overall 指数正相关
- orderCount 全市场订单量（万单）：= totalGmv / avgPrice（保持量纲自洽），旺季 30-80 万单
- avgPrice 平均客单价（元）：礼券/礼包主导期较高 350-600，鲜活主导期 200-350
- activeMerchants 活跃商家数：淡季 200-400，旺季 800-1500
- conversionRate 转化率（%）：淡季 1.5-3%，旺季 5-9%，节日当天可达 10%
- hotCategory 领涨类目：从"生鲜水产/大闸蟹生鲜类/大闸蟹礼券/大闸蟹礼包"中选当日涨幅最大或最热的类目

严格返回JSON，不要其他文字。`

// ─── 生成逻辑 ────────────────────────────────────────

// generateYearlyMarketIndex 生成本年每日市场指数（12 批，每月一批）。
// 今天之前标记 is_predicted=false（历史/模拟），今天及之后标记 is_predicted=true（预测）。
// 在 goroutine 中异步执行，通过 industry_settings 表记录进度。
func (a *app) generateYearlyMarketIndex() {
	now := cstNow()
	today := now.Format("2006-01-02")
	year := now.Year()

	// 标记开始
	_ = a.setSetting("market_index_gen_status", "running")
	_ = a.setSetting("market_index_gen_progress", "0/12")
	_ = a.setSetting("market_index_gen_error", "")
	_ = a.setSetting("market_index_gen_started_at", time.Now().Format(time.RFC3339))

	var lastErr string
	completed := 0

	for month := 1; month <= 12; month++ {
		// 构造该月的日期范围
		firstDay := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		lastDay := firstDay.AddDate(0, 1, -1)

		userPrompt := buildMonthPrompt(year, month, firstDay, lastDay)

		content, err := callDeepSeek(marketIndexSystemPrompt, userPrompt, 4000)
		if err != nil {
			lastErr = fmt.Sprintf("月份 %d 生成失败: %v", month, err)
			log.Printf("[industry_backend] 市场指数生成错误: %s", lastErr)
			break
		}

		var resp dsMonthResponse
		if err := json.Unmarshal([]byte(content), &resp); err != nil {
			lastErr = fmt.Sprintf("月份 %d JSON 解析失败: %v", month, err)
			log.Printf("[industry_backend] 市场指数解析错误: %s", lastErr)
			break
		}

		// 逐日入库
		var prevOverall float64
		for i, d := range resp.Days {
			row := marketIndexRow{
				IndexDate:        d.Date,
				OverallIndex:     d.Overall,
				FreshAquaticIdx:  d.Fresh,
				HairyCrabIdx:     d.Crab,
				GiftVoucherIdx:   d.Voucher,
				GiftPackageIdx:   d.Package,
				TrendDirection:   d.Trend,
				KeyFactors:       d.Factors,
				TotalGmv:         d.TotalGmv,
				OrderCount:       d.OrderCount,
				AvgPrice:         d.AvgPrice,
				ActiveMerchants:  d.ActiveMerchants,
				ConversionRate:   d.ConversionRate,
				HotCategory:      normalizeHotCategory(d.HotCategory),
			}
			// 今天之前 = 历史（is_predicted=false），今天及之后 = 预测（is_predicted=true）
			row.IsPredicted = d.Date >= today

			// 量纲自洽兜底：若模型漏给 orderCount，按 totalGmv/avgPrice 补
			if row.OrderCount == 0 && row.TotalGmv > 0 && row.AvgPrice > 0 {
				row.OrderCount = round2(row.TotalGmv / row.AvgPrice)
			}

			// 计算环比变化率
			if i == 0 {
				// 月初第一天：查 DB 取上月最后一天的 overall
				prev, perr := a.getMarketIndexByDate(firstDay.AddDate(0, 0, -1).Format("2006-01-02"))
				if perr == nil && prev != nil {
					prevOverall = prev.OverallIndex
				}
			}
			if prevOverall > 0 {
				row.ChangeRate = ((d.Overall - prevOverall) / prevOverall) * 100
			}
			prevOverall = d.Overall

			if err := a.upsertMarketIndex(row); err != nil {
				log.Printf("[industry_backend] 市场指数入库失败 %s: %v", d.Date, err)
			}
		}

		completed++
		_ = a.setSetting("market_index_gen_progress", fmt.Sprintf("%d/12", completed))
		log.Printf("[industry_backend] 市场指数: %d月完成 (%d 天)", month, len(resp.Days))
	}

	// 标记结束
	if lastErr != "" {
		_ = a.setSetting("market_index_gen_status", "error")
		_ = a.setSetting("market_index_gen_error", lastErr)
	} else {
		_ = a.setSetting("market_index_gen_status", "completed")
	}
	_ = a.setSetting("market_index_gen_finished_at", time.Now().Format(time.RFC3339))
	log.Printf("[industry_backend] 市场指数年度生成结束: %d/12 月完成", completed)
}

// buildMonthPrompt 构造单月的 DeepSeek 用户提示词。
func buildMonthPrompt(year, month int, firstDay, lastDay time.Time) string {
	monthNames := []string{"", "1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}
	return fmt.Sprintf(`生成%d年%s（%s到%s）的每日电商趋势指数及交易规模多维数据。

要求：
1. 每天返回一个JSON对象，包含5个指数：overall(综合)、fresh(生鲜水产)、crab(大闸蟹生鲜类)、voucher(大闸蟹礼券)、package(大闸蟹礼包)
2. 指数范围0-100，保留1位小数
3. fresh指数全年较平稳（波动小）；crab/voucher/package强季节性
4. voucher在节前2周开始上升，节日当天达峰；package在节日期间最高
5. 相邻日期指数变化应平滑（日环比不超过±15%），但允许节日前后较大波动
6. trend取值：up/down/stable
7. 同时生成交易规模字段：totalGmv(总成交额万元)、orderCount(订单量万单)、avgPrice(客单价元)、activeMerchants(活跃商家数)、conversionRate(转化率%)、hotCategory(领涨类目，从"生鲜水产/大闸蟹生鲜类/大闸蟹礼券/大闸蟹礼包"中选)
8. 各字段需量纲自洽：orderCount ≈ totalGmv/avgPrice；数值随季节与指数合理波动

返回格式（严格JSON，不要其他文字）：
{"days":[{"date":"%s-01","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"stable","factors":"简短因素","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"大闸蟹礼券"}]}`,
		year, monthNames[month], firstDay.Format("2006-01-02"), lastDay.Format("2006-01-02"),
		fmt.Sprintf("%04d-%02d", year, month))
}

// generateDailyMarketIndex 生成单日市场指数（0 AM 定时任务用）。
// 传入前一天指数作为参考，生成后将该日 is_predicted 改为 false（实际值替代预测值）。
func (a *app) generateDailyMarketIndex(date time.Time) error {
	dateStr := date.Format("2006-01-02")
	yesterdayStr := date.AddDate(0, 0, -1).Format("2006-01-02")

	// 获取前一天指数作为参考
	var prevHint string
	prev, err := a.getMarketIndexByDate(yesterdayStr)
	if err == nil && prev != nil {
		prevHint = fmt.Sprintf("昨日(%s)综合指数为%.1f，趋势%s。", yesterdayStr, prev.OverallIndex, prev.TrendDirection)
	} else {
		prevHint = "无昨日数据参考。"
	}

	userPrompt := fmt.Sprintf(`今天是%s。%s基于大闸蟹行业当前季节特征，生成今日电商趋势指数及交易规模多维数据。

返回格式（严格JSON，不要其他文字）：
{"date":"%s","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"up|down|stable","factors":"简短因素","summary":"一句话分析","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"大闸蟹礼券"}`,
		dateStr, prevHint, dateStr)

	content, err := callDeepSeek(marketIndexSystemPrompt, userPrompt, 1200)
	if err != nil {
		return fmt.Errorf("调用 DeepSeek 失败: %w", err)
	}

	var d dsDayIndex
	if err := json.Unmarshal([]byte(content), &d); err != nil {
		return fmt.Errorf("解析 JSON 失败: %w", err)
	}

	// 计算环比
	var changeRate float64
	if prev != nil && prev.OverallIndex > 0 {
		changeRate = ((d.Overall - prev.OverallIndex) / prev.OverallIndex) * 100
	}

	row := marketIndexRow{
		IndexDate:        dateStr,
		OverallIndex:     d.Overall,
		FreshAquaticIdx:  d.Fresh,
		HairyCrabIdx:     d.Crab,
		GiftVoucherIdx:   d.Voucher,
		GiftPackageIdx:   d.Package,
		IsPredicted:      false, // 4 AM 生成的是实际值
		TrendDirection:   d.Trend,
		ChangeRate:       changeRate,
		KeyFactors:       d.Factors,
		AnalysisSummary:  d.Summary,
		TotalGmv:         d.TotalGmv,
		OrderCount:       d.OrderCount,
		AvgPrice:         d.AvgPrice,
		ActiveMerchants:  d.ActiveMerchants,
		ConversionRate:   d.ConversionRate,
		HotCategory:      normalizeHotCategory(d.HotCategory),
	}
	// 量纲自洽兜底
	if row.OrderCount == 0 && row.TotalGmv > 0 && row.AvgPrice > 0 {
		row.OrderCount = round2(row.TotalGmv / row.AvgPrice)
	}

	if err := a.upsertMarketIndex(row); err != nil {
		return fmt.Errorf("入库失败: %w", err)
	}

	log.Printf("[industry_backend] 市场指数: %s 生成完成 (overall=%.1f, gmv=%.0f, trend=%s)", dateStr, d.Overall, d.TotalGmv, d.Trend)
	return nil
}

// ─── API 处理器 ──────────────────────────────────────

// handleUserMarketIndex GET /api/user/market-index — 返回本年全部指数数据
func (a *app) handleUserMarketIndex(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	now := cstNow()
	year := now.Year()
	today := now.Format("2006-01-02")

	rows, err := a.getMarketIndexYear(year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询指数数据失败: "+err.Error(), 50001)
		return
	}

	// 统计
	var yearHigh, yearLow, sum, gmvSum float64
	var peakDate, peakGmvDate string
	var peakGmv float64
	count := 0
	yearHigh = -1
	yearLow = 999
	peakGmv = -1
	for _, r := range rows {
		if r.OverallIndex > yearHigh {
			yearHigh = r.OverallIndex
			peakDate = r.IndexDate
		}
		if r.OverallIndex < yearLow {
			yearLow = r.OverallIndex
		}
		if r.TotalGmv > peakGmv {
			peakGmv = r.TotalGmv
			peakGmvDate = r.IndexDate
		}
		sum += r.OverallIndex
		gmvSum += r.TotalGmv
		count++
	}
	avg := 0.0
	if count > 0 {
		avg = sum / float64(count)
	}
	avgDailyGmv := 0.0
	if count > 0 {
		avgDailyGmv = gmvSum / float64(count)
	}

	// 今日指数
	var todayIndex map[string]interface{}
	for _, r := range rows {
		if r.IndexDate == today {
			todayIndex = map[string]interface{}{
				"overall":          r.OverallIndex,
				"trend":            r.TrendDirection,
				"changeRate":       r.ChangeRate,
				"summary":          r.AnalysisSummary,
				"totalGmv":         round2(r.TotalGmv),
				"orderCount":       round2(r.OrderCount),
				"avgPrice":         round2(r.AvgPrice),
				"activeMerchants":  r.ActiveMerchants,
				"conversionRate":   round2(r.ConversionRate),
				"hotCategory":      r.HotCategory,
				// 类目指数
				"fresh":            r.FreshAquaticIdx,
				"crab":             r.HairyCrabIdx,
				"voucher":          r.GiftVoucherIdx,
				"package":          r.GiftPackageIdx,
			}
			break
		}
	}
	if todayIndex == nil {
		todayIndex = map[string]interface{}{}
	}

	writeSuccess(w, map[string]interface{}{
		"year":       year,
		"today":      today,
		"todayIndex": todayIndex,
		"rows":       rows,
		"stats": map[string]interface{}{
			"yearHigh":     round2(yearHigh),
			"yearLow":      round2(yearLow),
			"avg":          round2(avg),
			"peakDate":     peakDate,
			"totalDays":    count,
			"totalGmv":     round2(gmvSum),
			"avgDailyGmv":  round2(avgDailyGmv),
			"peakGmv":      round2(peakGmv),
			"peakGmvDate":  peakGmvDate,
		},
	})
}

// handleAdminMarketIndexGenerate POST /api/admin/market-index/generate — 触发年度生成
func (a *app) handleAdminMarketIndexGenerate(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	// 检查是否正在生成
	status, _ := a.getSetting("market_index_gen_status")
	if status == "running" {
		writeError(w, http.StatusConflict, "市场指数正在生成中，请勿重复触发", 40901)
		return
	}

	// 异步启动生成
	go a.generateYearlyMarketIndex()

	writeSuccess(w, map[string]interface{}{
		"message": "市场指数生成已启动",
		"status":  "running",
	})
}

// handleAdminMarketIndexStatus GET /api/admin/market-index/status — 查询生成状态
func (a *app) handleAdminMarketIndexStatus(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	status, _ := a.getSetting("market_index_gen_status")
	progress, _ := a.getSetting("market_index_gen_progress")
	errMsg, _ := a.getSetting("market_index_gen_error")
	startedAt, _ := a.getSetting("market_index_gen_started_at")
	finishedAt, _ := a.getSetting("market_index_gen_finished_at")

	total, _ := a.countMarketIndex()

	if status == "" {
		status = "idle"
	}

	writeSuccess(w, map[string]interface{}{
		"status":     status,
		"progress":   progress,
		"error":      errMsg,
		"startedAt":  startedAt,
		"finishedAt": finishedAt,
		"totalRows":  total,
	})
}

// ─── 定时调度器 ──────────────────────────────────────

// startMarketIndexScheduler 启动每日 0:00 AM (CST，自然日开始) 的市场指数生成定时任务。
// 确保每个自然日在 0 点即更新当日指数；服务启动时若今日指数不存在则立即补生成。
func startMarketIndexScheduler(a *app) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}

	// 启动时补漏：若今日指数不存在（服务在 0:00 时段 down 或刚部署），立即生成
	go func() {
		now := time.Now().In(loc)
		todayStr := now.Format("2006-01-02")
		existing, _ := a.getMarketIndexByDate(todayStr)
		if existing == nil {
			log.Printf("[industry_backend] 启动补漏: 生成今日市场指数 %s", todayStr)
			if err := a.generateDailyMarketIndex(now); err != nil {
				log.Printf("[industry_backend] 启动补漏: 市场指数生成失败: %v", err)
			}
		}
	}()

	// 定时 0 AM（自然日开始）
	go func() {
		for {
			now := time.Now().In(loc)
			next := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
			if !next.After(now) {
				// 当前已到/过今日 0:00，下一次执行为明日 0:00
				next = next.Add(24 * time.Hour)
			}
			sleepDur := time.Until(next)
			log.Printf("[industry_backend] 市场指数定时任务: 下次执行 %s (等待 %s)", next.Format("2006-01-02 15:04:05"), sleepDur.Round(time.Second))
			time.Sleep(sleepDur)
			log.Printf("[industry_backend] 定时任务: 开始生成今日市场指数 %s", time.Now().In(loc).Format("2006-01-02"))
			if err := a.generateDailyMarketIndex(time.Now().In(loc)); err != nil {
				log.Printf("[industry_backend] 定时任务: 市场指数生成失败: %v", err)
			} else {
				log.Printf("[industry_backend] 定时任务: 市场指数生成完成")
			}
		}
	}()
}

// ─── 工具函数 ────────────────────────────────────────

func round2(v float64) float64 {
	val, _ := strconv.ParseFloat(fmt.Sprintf("%.2f", v), 64)
	return val
}

// ensureStr 确保字符串非空（用于 JSON 序列化兜底）。
func ensureStr(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// normalizeHotCategory 把模型返回的领涨类目归一化到四个标准名称之一。
// 模型偶尔会返回 "礼券"/"礼包"/"蟹" 等简写，这里做模糊匹配兜底。
func normalizeHotCategory(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(s, "生鲜") || strings.Contains(lower, "fresh"):
		return "生鲜水产"
	case strings.Contains(s, "礼券") || strings.Contains(lower, "voucher"):
		return "大闸蟹礼券"
	case strings.Contains(s, "礼包") || strings.Contains(lower, "package"):
		return "大闸蟹礼包"
	case strings.Contains(s, "蟹") || strings.Contains(lower, "crab"):
		return "大闸蟹生鲜类"
	}
	return s
}

// ─── 历史数据回填 ────────────────────────────────────

// backfillMarketIndexMetrics 为 total_gmv 为 NULL 的历史行回填交易规模多维数据。
// 用于新增字段后让已有数据立即可用（无需重新生成）。基于已有指数 + 季节因子估算。
func (a *app) backfillMarketIndexMetrics() {
	// 统计需要回填的行数
	var needFill int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM industry_market_index WHERE total_gmv IS NULL").Scan(&needFill); err != nil {
		log.Printf("[industry_backend] 回填统计失败: %v", err)
		return
	}
	if needFill == 0 {
		return
	}
	log.Printf("[industry_backend] 市场指数: 开始回填 %d 行交易规模数据", needFill)

	rows, err := a.db.Query(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index
		 FROM industry_market_index WHERE total_gmv IS NULL ORDER BY index_date ASC`,
	)
	if err != nil {
		log.Printf("[industry_backend] 回填查询失败: %v", err)
		return
	}
	defer rows.Close()

	filled := 0
	for rows.Next() {
		var r marketIndexRow
		if err := rows.Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx); err != nil {
			log.Printf("[industry_backend] 回填扫描失败: %v", err)
			continue
		}
		est := estimateMetrics(r)
		if _, err := a.db.Exec(
			`UPDATE industry_market_index SET total_gmv=?, order_count=?, avg_price=?, active_merchants=?, conversion_rate=?, hot_category=? WHERE index_date=?`,
			est.TotalGmv, est.OrderCount, est.AvgPrice, est.ActiveMerchants, est.ConversionRate, est.HotCategory, r.IndexDate,
		); err != nil {
			log.Printf("[industry_backend] 回填更新失败 %s: %v", r.IndexDate, err)
			continue
		}
		filled++
	}
	log.Printf("[industry_backend] 市场指数: 回填完成 %d/%d 行", filled, needFill)
}

// round1 保留 1 位小数。
func round1(v float64) float64 {
	val, _ := strconv.ParseFloat(fmt.Sprintf("%.1f", v), 64)
	return val
}

// seededJitter 基于日期 + 盐生成确定性抖动（-1..1），让估算值呈现非整数真实感。
// 同一日期同一盐始终返回同一值（幂等），不同维度用不同盐使其互不相关。
func seededJitter(dateStr, salt string) float64 {
	s := dateStr + ":" + salt
	var h uint32 = 2166136261 // FNV offset
	for _, c := range s {
		h ^= uint32(c)
		h *= 16777619 // FNV prime
	}
	return (float64(h%2000) / 1000.0) - 1.0
}

// estimateMetrics 基于已有指数、季节因子和确定性抖动估算交易规模多维数据。
// 抖动使数值呈现非整数的真实感（如 12413.3 而非 12000），同一日期结果稳定。
// 估算口径：
//   - totalGmv(万元) = overall * 季节因子 * 基数 * (1 ± 8%)
//   - avgPrice(元) = (180 + crab指数 * 2.5) * (1 ± 5%)
//   - orderCount(万单) = totalGmv / avgPrice
//   - activeMerchants = (overall * 6 + 150) * (1 ± 6%)
//   - conversionRate(%) = (1.5 + overall * 0.05) * (1 ± 12%)
//   - hotCategory = 当日指数最高的类目
func estimateMetrics(r marketIndexRow) marketIndexRow {
	month := 6
	if len(r.IndexDate) >= 7 {
		if m, err := strconv.Atoi(r.IndexDate[5:7]); err == nil {
			month = m
		}
	}
	seasonalFactor := 0.8
	switch month {
	case 9, 10, 11:
		seasonalFactor = 3.5
	case 8, 12:
		seasonalFactor = 2.0
	case 1:
		seasonalFactor = 1.2
	case 4, 5, 6:
		seasonalFactor = 0.6
	case 2, 3, 7:
		seasonalFactor = 0.8
	}

	r.TotalGmv = round1(r.OverallIndex * 120 * seasonalFactor * (1.0 + seededJitter(r.IndexDate, "gmv")*0.08) * (1.0 + seededJitter(r.IndexDate, "gmvf")*0.0033))
	r.AvgPrice = round1((180 + r.HairyCrabIdx*2.5) * (1.0 + seededJitter(r.IndexDate, "price")*0.05) * (1.0 + seededJitter(r.IndexDate, "pricef")*0.004))
	if r.AvgPrice > 0 {
		r.OrderCount = round2(r.TotalGmv / r.AvgPrice)
	}
	r.ActiveMerchants = int((r.OverallIndex*6 + 150) * (1.0 + seededJitter(r.IndexDate, "merch")*0.06))
	r.ConversionRate = round2((1.5 + r.OverallIndex*0.05) * (1.0 + seededJitter(r.IndexDate, "conv")*0.12))

	type cat struct {
		name string
		val  float64
	}
	cats := []cat{
		{"生鲜水产", r.FreshAquaticIdx},
		{"大闸蟹生鲜类", r.HairyCrabIdx},
		{"大闸蟹礼券", r.GiftVoucherIdx},
		{"大闸蟹礼包", r.GiftPackageIdx},
	}
	best := cats[0]
	for _, c := range cats[1:] {
		if c.val > best.val {
			best = c
		}
	}
	r.HotCategory = best.name
	return r
}

// recomputeAllMarketIndexMetrics 一次性重算全部历史行的交易规模多维数据。
// 用于在估算公式升级（加抖动）后刷新已有规整数据。用 industry_settings 中的
// market_index_metrics_v3 标记保证只执行一次（每升一级公式递增版本号）。
func (a *app) recomputeAllMarketIndexMetrics() {
	done, _ := a.getSetting("market_index_metrics_v3")
	if done == "1" {
		return
	}

	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM industry_market_index").Scan(&total); err != nil {
		log.Printf("[industry_backend] 全量重算统计失败: %v", err)
		return
	}
	if total == 0 {
		_ = a.setSetting("market_index_metrics_v3", "1")
		return
	}
	log.Printf("[industry_backend] 市场指数: 开始全量重算 %d 行交易规模数据（加抖动 v3）", total)

	rows, err := a.db.Query(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index
		 FROM industry_market_index ORDER BY index_date ASC`,
	)
	if err != nil {
		log.Printf("[industry_backend] 全量重算查询失败: %v", err)
		return
	}
	defer rows.Close()

	done2 := 0
	for rows.Next() {
		var r marketIndexRow
		if err := rows.Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx); err != nil {
			log.Printf("[industry_backend] 全量重算扫描失败: %v", err)
			continue
		}
		est := estimateMetrics(r)
		if _, err := a.db.Exec(
			`UPDATE industry_market_index SET total_gmv=?, order_count=?, avg_price=?, active_merchants=?, conversion_rate=?, hot_category=? WHERE index_date=?`,
			est.TotalGmv, est.OrderCount, est.AvgPrice, est.ActiveMerchants, est.ConversionRate, est.HotCategory, r.IndexDate,
		); err != nil {
			log.Printf("[industry_backend] 全量重算更新失败 %s: %v", r.IndexDate, err)
			continue
		}
		done2++
	}
	_ = a.setSetting("market_index_metrics_v3", "1")
	log.Printf("[industry_backend] 市场指数: 全量重算完成 %d/%d 行", done2, total)
}

// ─── 实时数据模拟器 ────────────────────────────────────
//
// 模拟电商可视化后台的实时数据动效：
//   - totalGmv / orderCount：单调上扬（累计绝对增量 + 小幅噪声）
//   - avgPrice / conversionRate / activeMerchants：均值回归的随机浮动
//
// 偏移量叠加在「今日实际值」之上，5 秒推进一次；基准每 60 秒刷新一次，
// 仅在跨日（base.IndexDate 变化）时清空累计偏移，避免日内刷新把数字弹回。

// liveMarketState 实时模拟器状态。
//
// 指标分两类：
//   - 累计型（totalGmv / orderCount）：当日累计值，跨日归零、日内单调上扬。
//     live 值 = base + growth + baseNoise，三者中 base/baseNoise 固定、growth 单调递增 → 严格单调递增。
//   - 瞬时型（avgPrice / activeMerchants / conversionRate）：反映当前状态，跨日保留连续、日内可上可下。
//     live 值 = base + drift，drift 均值回归随机浮动。
//
// baseIsPlaceholder 标记「跨日后新数据尚未生成」的占位状态：此时累计型基准归零（新一天还没成交），
// 瞬时型基准沿用昨日值（连续过渡、不清空），等待 4AM 定时任务生成真实数据后升级为真实基准
// （升级时累计型用 max 保护防下降，瞬时型更新基准并保留漂移）。
type liveMarketState struct {
	base              marketIndexRow     // 基准数据（今日实际值 或 占位归零值），TotalGmv/OrderCount 为日全量
	cumBase           map[string]float64 // 累计型基准（日全量 × 当日时间进度，5s growth 叠加其上）
	growth            map[string]float64 // 累计增长（绝对量，单调上扬，累计型指标用）
	drift             map[string]float64 // 漂移量（均值回归的随机浮动，瞬时型指标用）
	baseNoise         map[string]float64 // 一次性噪声（加载基准时生成，累计型指标制造非整数真实感）
	r                 *rand.Rand         // 随机数生成器（在 mu 保护下使用）
	mu                sync.RWMutex       // 并发安全锁
	loaded            bool               // 是否已加载基准数据
	baseIsPlaceholder bool               // 基准是否为占位（跨日后新数据未生成时的归零状态）
}

// initLiveMarketSimulator 初始化实时模拟器：创建状态、加载今日基准、启动 5s 推进循环 + 60s 基准刷新。
func (a *app) initLiveMarketSimulator() {
	a.liveState = &liveMarketState{
		cumBase:   map[string]float64{},
		growth:    map[string]float64{},
		drift:     map[string]float64{},
		baseNoise: map[string]float64{},
		r:         rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	a.reloadLiveBase()

	go a.runLiveMarketSimulator()

	// 每分钟刷新一次基准（捕获 4 AM 生成后的新数据；跨日时重置偏移）
	go func() {
		refreshTicker := time.NewTicker(60 * time.Second)
		defer refreshTicker.Stop()
		for range refreshTicker.C {
			a.reloadLiveBase()
		}
	}()

	log.Printf("[industry_backend] 实时数据模拟器已启动 (5s 推进 / 60s 基准刷新)")
}

// reloadLiveBase 从数据库重新加载今日基准数据。
//
// 指标分两类，跨日处理规则不同：
//   - 累计型（totalGmv / orderCount）：当日累计，跨日归零、日内单调上扬、不可下降。
//   - 瞬时型（activeMerchants / avgPrice / conversionRate）：反映当前状态，跨日保留连续、不清空。
//
// 四种场景：
//  1. 跨日 + 今日已有数据（0AM 生成完成后）：加载真实基准；累计型归零（新一天重新累计）；
//     瞬时型更新基准、保留 drift（连续过渡）。
//  2. 跨日 + 今日无数据（0:00 后 DeepSeek 生成中的短暂占位窗口）：累计型基准归零、瞬时型沿用昨日值
//     （不清空）；标记 baseIsPlaceholder，等待生成完成后升级。
//  3. 占位升级（0AM 生成完成）：累计型用 max(新基准, 当前live) 防下降；瞬时型更新基准、保留 drift。
//  4. 同日刷新（非占位）：保留累计型旧基准（防管理员重生成导致下降），仅更新瞬时型基准与元数据。
func (a *app) reloadLiveBase() {
	now := cstNow()
	today := now.Format("2006-01-02")
	row, err := a.getMarketIndexByDate(today)
	cw := jdCumulativeWeight(now) // 当日时间进度 0..1（凌晨接近 0，午夜前接近 1）

	a.liveState.mu.Lock()
	defer a.liveState.mu.Unlock()

	oldDate := a.liveState.base.IndexDate
	currentIsPlaceholder := a.liveState.baseIsPlaceholder

	if oldDate != today {
		// ── 跨日 ──
		if err == nil && row != nil {
			// 场景 1：跨日 + 今日已有数据（0AM 生成完成后或服务在 0AM 后启动）
			a.liveState.base = *row
			// 累计型 cumBase = 日全量 × 时间进度（凌晨少量、晚间接近全天）
			a.liveState.cumBase = map[string]float64{
				"totalGmv":   row.TotalGmv * cw,
				"orderCount": row.OrderCount * cw,
			}
			a.liveState.growth = map[string]float64{}
			// baseNoise 按日全量的 0.08% 制造非整数真实感
			a.liveState.baseNoise = map[string]float64{
				"totalGmv":   row.TotalGmv * 0.0008 * (a.liveState.r.Float64() - 0.5),
				"orderCount": row.OrderCount * 0.0008 * (a.liveState.r.Float64() - 0.5),
			}
			a.liveState.baseIsPlaceholder = false
			a.liveState.loaded = true
			log.Printf("[industry_backend] 实时模拟器: 切换基准到 %s (overall=%.1f, 日gmv=%.1f, cw=%.4f, 累计gmv=%.1f)",
				today, row.OverallIndex, row.TotalGmv, cw, row.TotalGmv*cw)
			return
		}

		// 场景 2：跨日 + 今日无数据（0:00 后 DeepSeek 生成中的短暂占位窗口）
		// 累计型归零（新一天还没成交）；瞬时型沿用昨日基准值（连续、不清空）
		prevBase := a.liveState.base
		if prevBase.IndexDate == "" {
			// 服务在占位窗口内启动：从 DB 拉昨日行填充瞬时型基准
			yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
			if yrow, yerr := a.getMarketIndexByDate(yesterday); yerr == nil && yrow != nil {
				prevBase = *yrow
				log.Printf("[industry_backend] 实时模拟器: 占位初始化载入昨日 %s 瞬时值", yesterday)
			}
		}
		a.liveState.base = marketIndexRow{
			IndexDate:        today,
			OverallIndex:     prevBase.OverallIndex,
			FreshAquaticIdx:  prevBase.FreshAquaticIdx,
			HairyCrabIdx:     prevBase.HairyCrabIdx,
			GiftVoucherIdx:   prevBase.GiftVoucherIdx,
			GiftPackageIdx:   prevBase.GiftPackageIdx,
			TrendDirection:   prevBase.TrendDirection,
			KeyFactors:       prevBase.KeyFactors,
			AnalysisSummary:  prevBase.AnalysisSummary,
			TotalGmv:         prevBase.TotalGmv, // 保留日全量（供 growth 速率计算）
			OrderCount:       prevBase.OrderCount,
			AvgPrice:         prevBase.AvgPrice,        // 瞬时型保留
			ActiveMerchants:  prevBase.ActiveMerchants, // 瞬时型保留
			ConversionRate:   prevBase.ConversionRate,  // 瞬时型保留
			HotCategory:      prevBase.HotCategory,
			ChangeRate:       prevBase.ChangeRate,
		}
		a.liveState.cumBase = map[string]float64{
			"totalGmv":   0, // 占位状态累计归零
			"orderCount": 0,
		}
		a.liveState.growth = map[string]float64{}
		a.liveState.baseNoise = map[string]float64{
			"totalGmv":   0,
			"orderCount": 0,
		}
		a.liveState.baseIsPlaceholder = true
		a.liveState.loaded = true
		log.Printf("[industry_backend] 实时模拟器: 跨日占位 %s (累计归零, 瞬时保留: 商家=%d 客单价=%.1f 转化率=%.2f%%)",
			today, prevBase.ActiveMerchants, prevBase.AvgPrice, prevBase.ConversionRate)
		return
	}

	// ── 同日 ──
	if currentIsPlaceholder && err == nil && row != nil {
		// 场景 3：占位升级到真实基准（0AM 定时任务刚生成今日数据）
		// 累计型：cumBase = 日全量 × cw，max(新cumBase, 当前live) 防下降
		currentGmv := a.liveState.cumBase["totalGmv"] + a.liveState.growth["totalGmv"] + a.liveState.baseNoise["totalGmv"]
		newGmvBase := row.TotalGmv * cw
		if newGmvBase < currentGmv {
			newGmvBase = currentGmv
		}
		currentOrders := a.liveState.cumBase["orderCount"] + a.liveState.growth["orderCount"] + a.liveState.baseNoise["orderCount"]
		newOrdersBase := row.OrderCount * cw
		if newOrdersBase < currentOrders {
			newOrdersBase = currentOrders
		}
		a.liveState.base = *row
		a.liveState.cumBase = map[string]float64{
			"totalGmv":   newGmvBase,
			"orderCount": newOrdersBase,
		}
		a.liveState.growth = map[string]float64{}
		a.liveState.baseNoise = map[string]float64{
			"totalGmv":   row.TotalGmv * 0.0008 * (a.liveState.r.Float64() - 0.5),
			"orderCount": row.OrderCount * 0.0008 * (a.liveState.r.Float64() - 0.5),
		}
		a.liveState.baseIsPlaceholder = false
		log.Printf("[industry_backend] 实时模拟器: 占位升级到真实基准 %s (日gmv=%.1f, cw=%.4f, 累计gmv=%.1f→%.1f)",
			today, row.TotalGmv, cw, currentGmv, newGmvBase)
		return
	}

	if !currentIsPlaceholder && err == nil && row != nil {
		// 场景 4：同日刷新（非占位）
		// 累计型 cumBase = 日全量 × cw，max(新cumBase, 当前live) 防下降；growth 折入 cumBase 后归零
		currentGmv := a.liveState.cumBase["totalGmv"] + a.liveState.growth["totalGmv"] + a.liveState.baseNoise["totalGmv"]
		newGmvBase := row.TotalGmv * cw
		if newGmvBase < currentGmv {
			newGmvBase = currentGmv
		}
		currentOrders := a.liveState.cumBase["orderCount"] + a.liveState.growth["orderCount"] + a.liveState.baseNoise["orderCount"]
		newOrdersBase := row.OrderCount * cw
		if newOrdersBase < currentOrders {
			newOrdersBase = currentOrders
		}
		a.liveState.base = *row
		a.liveState.cumBase = map[string]float64{
			"totalGmv":   newGmvBase,
			"orderCount": newOrdersBase,
		}
		a.liveState.growth = map[string]float64{}
		// baseNoise 保持不变（同日不重新生成，避免抖动）
		a.liveState.loaded = true
		return
	}

	// 其余情况（同日占位 + 仍无数据 / 同日非占位 + 无数据）：保持现状
}

// runLiveMarketSimulator 每 5 秒推进一次实时数据偏移，带时段感知增长速率。
//
// 累计型（totalGmv / orderCount）增长量按「日全量 × 当前小时权重 × (5/3600) × 随机系数」计算，
// 与 cumBase 的时间进度推进速率匹配：60s 刷新时 cumBase 更新量 ≈ growth 60s 累计量，过渡平滑。
// 凌晨小时权重低 → 增量小（符合电商夜间低活跃）；晚间黄金时段权重大 → 增量大。
//
// 瞬时型（avgPrice / conversionRate / activeMerchants）做均值回归随机浮动，跨日不清零。
func (a *app) runLiveMarketSimulator() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		a.liveState.mu.Lock()
		if !a.liveState.loaded {
			a.liveState.mu.Unlock()
			// 未加载基准，尝试重新加载（不持有锁）
			a.reloadLiveBase()
			continue
		}

		base := a.liveState.base
		hour := cstNow().Hour()
		hw := jdNormalizedWeights[hour]

		// 累计型增量：日全量 × 当前小时权重 × (5s/3600s) × (0.8..1.4 随机)
		// 例：日 gmv=23422, hour=0 weight=0.012 → 5s 增量 ≈ 23422 × 0.012 × 0.00139 ≈ 0.39 万元
		//     hour=20 weight=0.080 → 5s 增量 ≈ 23422 × 0.080 × 0.00139 ≈ 2.60 万元
		inc := func(daily float64) float64 {
			if daily <= 0 {
				return 0
			}
			return daily * hw * (5.0 / 3600.0) * (0.8 + a.liveState.r.Float64()*0.6)
		}
		a.liveState.growth["totalGmv"] += inc(base.TotalGmv)
		a.liveState.growth["orderCount"] += inc(base.OrderCount)

		// 客单价：±0.5 元 均值回归（漂移衰减 0.9）
		a.liveState.drift["avgPrice"] = a.liveState.drift["avgPrice"]*0.9 + (a.liveState.r.Float64()-0.5)*1.0

		// 转化率：±0.05% 均值回归（漂移衰减 0.92）
		a.liveState.drift["conversionRate"] = a.liveState.drift["conversionRate"]*0.92 + (a.liveState.r.Float64()-0.5)*0.1

		// 活跃商家：±2 家 均值回归（漂移衰减 0.85）
		a.liveState.drift["activeMerchants"] = a.liveState.drift["activeMerchants"]*0.85 + (a.liveState.r.Float64()-0.5)*4.0

		a.liveState.mu.Unlock()
	}
}

// handleUserMarketIndexLive GET /api/user/market-index/live — 返回实时模拟数据。
// 返回值：基于今日实际值叠加累计增长 + 随机浮动后的多维数据。
func (a *app) handleUserMarketIndexLive(w http.ResponseWriter, r *http.Request, _ *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	a.liveState.mu.Lock()
	base := a.liveState.base
	cumBase := a.liveState.cumBase
	growth := a.liveState.growth
	drift := a.liveState.drift
	baseNoise := a.liveState.baseNoise
	loaded := a.liveState.loaded
	a.liveState.mu.Unlock()

	if !loaded || base.IndexDate == "" {
		writeSuccess(w, map[string]interface{}{
			"loaded": false,
		})
		return
	}

	// ── 累计型指标（单调上扬，不可下降）──
	// cumBase = 日全量 × 时间进度（60s 刷新重算，max 保护防下降）
	// + baseNoise 固定（加载时一次性生成）+ growth 单调递增（5s 推进）
	// → live 值 = cumBase + growth + baseNoise，严格单调递增
	liveGmv := round1(cumBase["totalGmv"] + growth["totalGmv"] + baseNoise["totalGmv"])
	if liveGmv < 0 {
		liveGmv = 0
	}
	liveOrders := round2(cumBase["orderCount"] + growth["orderCount"] + baseNoise["orderCount"])
	if liveOrders < 0 {
		liveOrders = 0
	}
	// ── 瞬时型指标（可上下浮动）──
	// base + drift，drift 均值回归随机浮动
	livePrice := round1(base.AvgPrice + drift["avgPrice"])
	if livePrice < 0 {
		livePrice = 0
	}
	liveMerch := int(float64(base.ActiveMerchants) + drift["activeMerchants"])
	if liveMerch < 0 {
		liveMerch = 0
	}
	liveConv := round2(base.ConversionRate + drift["conversionRate"])
	if liveConv < 0 {
		liveConv = 0
	}

	writeSuccess(w, map[string]interface{}{
		"loaded":          true,
		"date":            base.IndexDate,
		"totalGmv":        liveGmv,
		"orderCount":      liveOrders,
		"avgPrice":        livePrice,
		"activeMerchants": liveMerch,
		"conversionRate":  liveConv,
		"hotCategory":     base.HotCategory,
		"trend":           base.TrendDirection,
		"overall":         base.OverallIndex,
	})
}
