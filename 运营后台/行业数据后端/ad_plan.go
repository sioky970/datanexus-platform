package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// ─── 搜索推广关键词投放计划 ────────────────────────────
//
// 本模块为「广告直通车投放计划总结」页面提供数据。
// 仅聚焦搜索推广（搜索广告 CPC）关键词推广，通过 DeepSeek AI 结合市场指数 +
// 京东单日流量分布数据，生成当日搜索推广关键词投放计划。
//
// 所有金额以百分比形式返回，用户在前端输入总预算后由平台计算具体金额。
// 每次生成均保存记录，支持历史时间轴查看与差异对比。

// adPlanSystemPrompt 搜索推广投放计划系统提示词
const adPlanSystemPrompt = `你是搜索推广（搜索广告 CPC）关键词投放策略专家，专注大闸蟹/生鲜水产类目的搜索推广优化。
你将根据市场指数和京东流量数据，生成今日的搜索推广关键词投放计划。

重要约束：
1. 仅涉及「搜索推广」（搜索广告 CPC）的关键词推广，不得出现京挑客、京东直投、京东展位、购触点、京东海投等其他推广产品；术语统一写作「搜索推广」，禁止出现「京东快车」「快车」「搜索快车」等旧称
2. 所有预算分配使用百分比（0-100），不使用绝对金额。各关键词预算百分比之和应接近 100，各时段预算百分比之和应等于 100
3. summary 字段不少于 2000 字，须涵盖市场环境、关键词策略、时段策略、预算分配逻辑、预期效果
4. 关键词策略必须非常详细，每个关键词包含出价策略、匹配方式、创意建议、负向关键词、时段侧重等
5. 时段策略必须包含具体操作指令，而不仅仅是「加价/降价」
6. 操作列表必须包含具体时间点、操作内容、优先级和详细说明

返回 JSON 格式（严格遵守以下结构，不要包含 markdown 代码块标记）：
{
  "summary": "不少于2000字的总体投放策略分析",
  "analysis": {
    "marketEnvironment": "市场环境分析（300字以上，结合市场指数数据）",
    "keywordCompetition": "关键词竞争分析（300字以上，结合热搜关键词数据）",
    "trafficDistribution": "流量分布分析（300字以上，结合24h流量分布）",
    "budgetStrategy": "预算分配策略（300字以上，解释各关键词和时段的预算分配逻辑）",
    "riskAssessment": "风险评估与应对（200字以上）"
  },
  "keywordStrategy": [
    {
      "keyword": "大闸蟹礼券",
      "matchType": "精确匹配",
      "budgetPct": 12.5,
      "priority": "高",
      "expectedPosition": "1-3位",
      "bidStrategy": "阶梯出价：基准出价1.5元，高峰时段(18-22)加价30%至2.0元，谷底时段(00-06)降至0.8元",
      "matchStrategy": "精确匹配为主，辅以短语匹配覆盖长尾",
      "negativeKeywords": "便宜,免费,低价,二手",
      "creative": "创意标题突出'阳澄湖认证·礼券兑换·顺丰发货'，描述强调'正品保障·死蟹包赔'",
      "reason": "核心成交词，搜索量大且转化率高，是当日主力投放关键词",
      "timeFocus": "重点投放09-12和18-22时段，凌晨降价维护"
    }
  ],
  "timeStrategy": [
    {
      "hour": "00-06",
      "budgetPct": 5,
      "bidMultiplier": 0.5,
      "keywordFocus": "长尾词为主，核心词降价50%",
      "operations": [
        "核心词出价降至基准50%",
        "暂停转化率低于1%的关键词",
        "开启自动出价节省人力"
      ],
      "reason": "凌晨低谷期，搜索量仅为日均15%，以维护性投放为主，降低无效消耗"
    },
    {
      "hour": "06-09",
      "budgetPct": 10,
      "bidMultiplier": 0.8,
      "keywordFocus": "中尾词逐步提价，准备迎接早高峰",
      "operations": [
        "06:00 恢复核心词出价至基准80%",
        "07:00 开启全部关键词投放",
        "08:00 检查排名并微调出价"
      ],
      "reason": "早晨流量上升期，用户开始浏览，适度提高出价抢占早高峰位置"
    },
    {
      "hour": "09-12",
      "budgetPct": 18,
      "bidMultiplier": 1.2,
      "keywordFocus": "核心词全力投放，确保首页Top3",
      "operations": [
        "09:00 核心词出价提升至基准120%",
        "10:00 检查点击率，低于2%的关键词优化创意",
        "11:00 监控消耗速度，超出预算25%时降低长尾词出价"
      ],
      "reason": "上午高峰期，搜索量和转化率均较高，是当日核心投放时段"
    },
    {
      "hour": "12-14",
      "budgetPct": 12,
      "bidMultiplier": 1.0,
      "keywordFocus": "维持核心词排名，中尾词降价10%",
      "operations": [
        "12:00 维持上午出价策略",
        "13:00 检查午间转化数据",
        "13:30 调整表现不佳的关键词"
      ],
      "reason": "午间平稳期，流量略降但仍稳定，维持投放并优化效果"
    },
    {
      "hour": "14-18",
      "budgetPct": 20,
      "bidMultiplier": 1.3,
      "keywordFocus": "核心词加价30%，新增长尾词覆盖",
      "operations": [
        "14:00 核心词出价提升至基准130%",
        "15:00 新增5个长尾关键词投放",
        "16:00 检查全天累计消耗，确保预算节奏合理",
        "17:00 准备晚间黄金时段投放"
      ],
      "reason": "下午高峰期，用户活跃度高，加大投放力度抢占流量"
    },
    {
      "hour": "18-22",
      "budgetPct": 25,
      "bidMultiplier": 1.5,
      "keywordFocus": "全部关键词全力投放，出价上浮50%",
      "operations": [
        "18:00 全部关键词出价提升至基准150%",
        "19:00 监控排名变化，确保核心词Top3",
        "20:00 检查转化率，优化高转化词出价",
        "21:00 评估剩余预算，调整最后1小时策略"
      ],
      "reason": "晚间黄金时段，搜索量和转化率均为全天最高，是投放重中之重"
    },
    {
      "hour": "22-24",
      "budgetPct": 10,
      "bidMultiplier": 0.9,
      "keywordFocus": "核心词降价10%，保留长尾词",
      "operations": [
        "22:00 核心词出价降至基准90%",
        "23:00 暂停ROI低于2的关键词",
        "23:30 生成当日投放数据报表"
      ],
      "reason": "深夜回落期，流量下降但仍有夜间用户，适度降低投放强度"
    }
  ],
  "actionItems": [
    {
      "time": "08:30",
      "action": "开盘前检查与准备",
      "priority": "高",
      "detail": "检查昨日各关键词转化数据，调整表现差的关键词出价，确认今日预算充足，检查创意审核状态",
      "category": "出价调整"
    },
    {
      "time": "09:00",
      "action": "早高峰启动",
      "priority": "高",
      "detail": "核心词出价提升至基准120%，确保首页Top3位置，开启全部关键词投放",
      "category": "出价调整"
    },
    {
      "time": "12:00",
      "action": "午间数据复盘",
      "priority": "中",
      "detail": "检查上午各关键词点击率、转化率、消耗情况，优化低于预期的关键词创意",
      "category": "数据分析"
    },
    {
      "time": "15:00",
      "action": "下午优化调整",
      "priority": "中",
      "detail": "根据上午数据调整关键词出价，新增长尾词覆盖，暂停ROI过低的关键词",
      "category": "出价调整"
    },
    {
      "time": "18:00",
      "action": "黄金时段启动",
      "priority": "高",
      "detail": "全部关键词出价提升至基准150%，确保晚间高峰流量覆盖，重点监控核心词排名",
      "category": "出价调整"
    },
    {
      "time": "21:00",
      "action": "尾盘策略调整",
      "priority": "中",
      "detail": "评估剩余预算，调整最后1小时出价策略，确保预算不过早耗尽",
      "category": "预算管理"
    },
    {
      "time": "23:30",
      "action": "当日数据总结",
      "priority": "低",
      "detail": "生成当日投放数据报表，记录各关键词表现，为明日策略提供参考",
      "category": "数据分析"
    }
  ],
  "expectedMetrics": {
    "expectedCTR": 3.5,
    "expectedCVR": 8.2,
    "expectedROI": 3.6,
    "expectedCPA": 2.8,
    "expectedCPC": 0.22,
    "expectedImpressionsPct": 100,
    "expectedClicksPct": 100,
    "expectedConversionsPct": 100
  },
  "riskWarnings": [
    "旺季竞争激烈，核心词CPC可能上涨30-50%，需准备备用关键词",
    "预算消耗过快时优先保障核心词排名，暂停长尾词",
    "创意审核可能延迟，提前准备2-3套备选创意"
  ],
  "optimizationTips": [
    "每2小时检查一次关键词排名变化，及时调整出价",
    "关注竞品动态，竞品降价时不必盲目跟进，关注ROI",
    "长尾词转化率可能更高，建议占总预算20-30%",
    "创意A/B测试：每周更换1-2个关键词的创意标题测试效果"
  ]
}`

// adPlanHistoryItem 历史记录摘要
type adPlanHistoryItem struct {
	ID             string `json:"id"`
	PlanDate       string `json:"planDate"`
	CreatedAt      string `json:"createdAt"`
	SummaryPreview string `json:"summaryPreview"`
	KeywordCount   int    `json:"keywordCount"`
}

// handleUserAdPlanGet GET /api/user/ad-plan — 获取投放计划
//   - 无参数：返回今日最新计划
//   - ?id=xxx：返回指定 ID 的计划
//   - ?history=1：返回历史记录列表
func (a *app) handleUserAdPlanGet(w http.ResponseWriter, r *http.Request, u *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	q := r.URL.Query()

	// 历史记录列表
	if q.Get("history") == "1" {
		a.handleAdPlanHistory(w, r, u)
		return
	}

	// 指定 ID 查询
	if planID := q.Get("id"); planID != "" {
		a.handleAdPlanByID(w, r, u, planID)
		return
	}

	// 默认：返回今日最新计划
	today := cstNow().Format("2006-01-02")
	var contentJSON, planID, createdAt string
	err := a.db.QueryRow(
		"SELECT id, content_json, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM industry_ad_plans WHERE user_id = ? AND plan_date = ? ORDER BY created_at DESC LIMIT 1",
		u.ID, today,
	).Scan(&planID, &contentJSON, &createdAt)

	if err == sql.ErrNoRows {
		writeSuccess(w, map[string]interface{}{
			"hasPlan": false,
			"date":    today,
		})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询投放计划失败: "+err.Error(), 50001)
		return
	}

	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(contentJSON), &plan); err != nil {
		writeError(w, http.StatusInternalServerError, "解析投放计划失败: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      today,
		"planId":    planID,
		"createdAt": createdAt,
		"plan":      plan,
	})
}

// handleAdPlanHistory 返回历史记录列表
func (a *app) handleAdPlanHistory(w http.ResponseWriter, r *http.Request, u *industryUser) {
	rows, err := a.db.Query(
		`SELECT id, plan_date, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), content_json
		 FROM industry_ad_plans
		 WHERE user_id = ?
		 ORDER BY created_at DESC
		 LIMIT 50`,
		u.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询历史记录失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	var items []adPlanHistoryItem
	for rows.Next() {
		var item adPlanHistoryItem
		var contentJSON string
		if err := rows.Scan(&item.ID, &item.PlanDate, &item.CreatedAt, &contentJSON); err != nil {
			continue
		}
		// 提取摘要预览和关键词数
		var plan map[string]interface{}
		if err := json.Unmarshal([]byte(contentJSON), &plan); err == nil {
			if summary, ok := plan["summary"].(string); ok {
				runes := []rune(summary)
				if len(runes) > 100 {
					item.SummaryPreview = string(runes[:100]) + "…"
				} else {
					item.SummaryPreview = summary
				}
			}
			if kws, ok := plan["keywordStrategy"].([]interface{}); ok {
				item.KeywordCount = len(kws)
			}
		}
		items = append(items, item)
	}

	if items == nil {
		items = []adPlanHistoryItem{}
	}
	writeSuccess(w, map[string]interface{}{
		"history": items,
		"total":   len(items),
	})
}

// handleAdPlanByID 返回指定 ID 的计划
func (a *app) handleAdPlanByID(w http.ResponseWriter, r *http.Request, u *industryUser, planID string) {
	var contentJSON, planDate, createdAt string
	err := a.db.QueryRow(
		"SELECT content_json, plan_date, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM industry_ad_plans WHERE id = ? AND user_id = ?",
		planID, u.ID,
	).Scan(&contentJSON, &planDate, &createdAt)

	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "计划不存在", 40401)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}

	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(contentJSON), &plan); err != nil {
		writeError(w, http.StatusInternalServerError, "解析失败: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      planDate,
		"planId":    planID,
		"createdAt": createdAt,
		"plan":      plan,
	})
}

// handleUserAdPlanGenerate POST /api/user/ad-plan/generate — 生成搜索推广投放计划
// 请求体: { "totalBudget": 10000 } — 用户输入总预算（元），仅用于提示词参考
func (a *app) handleUserAdPlanGenerate(w http.ResponseWriter, r *http.Request, u *industryUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	// 解析请求体获取 totalBudget
	var req struct {
		TotalBudget float64 `json:"totalBudget"`
	}
	body := make([]byte, 0)
	if r.Body != nil {
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				body = append(body, buf[:n]...)
			}
			if err != nil {
				break
			}
		}
	}
	if len(body) > 0 {
		json.Unmarshal(body, &req)
	}
	totalBudget := req.TotalBudget
	if totalBudget <= 0 {
		totalBudget = 10000 // 默认参考预算
	}

	now := cstNow()
	today := now.Format("2006-01-02")

	// 1. 收集市场指数数据
	marketData := a.collectMarketDataForAdPlan(now)

	// 2. 收集京东流量数据
	trafficData := a.collectTrafficDataForAdPlan(now)

	// 3. 构建用户提示词（含 totalBudget 参考）
	userPrompt := buildAdPlanUserPrompt(today, marketData, trafficData, totalBudget)

	// 4. 调用 DeepSeek 生成计划
	log.Printf("[industry_backend] 用户 %s 请求生成搜索推广投放计划 (date=%s, budget=%.0f)", u.Username, today, totalBudget)

	content, err := callDeepSeek(adPlanSystemPrompt, userPrompt, 8000)
	if err != nil {
		log.Printf("[industry_backend] 搜索推广投放计划生成失败: %v", err)
		writeError(w, http.StatusInternalServerError, "AI 生成投放计划失败: "+err.Error(), 50002)
		return
	}

	// 5. 解析 JSON 响应
	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		log.Printf("[industry_backend] 搜索推广投放计划 JSON 解析失败: %v, raw: %s", err, content[:200])
		writeError(w, http.StatusInternalServerError, "AI 返回格式异常，请重试", 50002)
		return
	}

	// 6. 验证 summary 字数
	if summary, ok := plan["summary"].(string); ok && len([]rune(summary)) < 1500 {
		log.Printf("[industry_backend] 搜索推广投放计划 summary 字数不足: %d 字", len([]rune(summary)))
	}

	// 7. 存入 DB（每次生成均保存，不覆盖旧记录）
	contentBytes, _ := json.Marshal(plan)
	token, _ := randomToken(16)
	planID := "adp_" + token

	_, err = a.db.Exec(
		"INSERT INTO industry_ad_plans (id, user_id, plan_date, content_json, created_at) VALUES (?, ?, ?, ?, ?)",
		planID, u.ID, today, string(contentBytes), now.UTC(),
	)
	if err != nil {
		log.Printf("[industry_backend] 搜索推广投放计划存储失败: %v", err)
	} else {
		log.Printf("[industry_backend] 搜索推广投放计划已存储 (user=%s, date=%s, id=%s)", u.Username, today, planID)
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      today,
		"planId":    planID,
		"createdAt": now.Format("2006-01-02 15:04:05"),
		"plan":      plan,
	})
}

// collectMarketDataForAdPlan 收集市场指数数据用于广告计划生成
func (a *app) collectMarketDataForAdPlan(now time.Time) map[string]interface{} {
	year := now.Year()
	rows, err := a.getMarketIndexYear(year)
	if err != nil || len(rows) == 0 {
		return map[string]interface{}{
			"available": false,
			"reason":    "市场指数数据未生成",
		}
	}

	today := now.Format("2006-01-02")
	var todayRow *marketIndexRow
	for i := range rows {
		if rows[i].IndexDate == today {
			todayRow = &rows[i]
			break
		}
	}

	var recent7 []map[string]interface{}
	startIdx := len(rows) - 7
	if startIdx < 0 {
		startIdx = 0
	}
	for i := startIdx; i < len(rows); i++ {
		r := rows[i]
		recent7 = append(recent7, map[string]interface{}{
			"date":            r.IndexDate,
			"overall":         r.OverallIndex,
			"trend":           r.TrendDirection,
			"totalGmv":        r.TotalGmv,
			"orderCount":      r.OrderCount,
			"avgPrice":        r.AvgPrice,
			"conversionRate":  r.ConversionRate,
			"activeMerchants": r.ActiveMerchants,
		})
	}

	result := map[string]interface{}{
		"available": true,
		"year":      year,
		"recent7":   recent7,
	}

	if todayRow != nil {
		result["today"] = map[string]interface{}{
			"overall":          todayRow.OverallIndex,
			"trend":            todayRow.TrendDirection,
			"changeRate":       todayRow.ChangeRate,
			"totalGmv":         todayRow.TotalGmv,
			"orderCount":       todayRow.OrderCount,
			"avgPrice":         todayRow.AvgPrice,
			"conversionRate":   todayRow.ConversionRate,
			"activeMerchants":  todayRow.ActiveMerchants,
			"hotCategory":      todayRow.HotCategory,
			"fresh":            todayRow.FreshAquaticIdx,
			"crab":             todayRow.HairyCrabIdx,
			"voucher":          todayRow.GiftVoucherIdx,
			"package":          todayRow.GiftPackageIdx,
		}
	}

	return result
}

// collectTrafficDataForAdPlan 收集京东流量数据用于广告计划生成
func (a *app) collectTrafficDataForAdPlan(now time.Time) map[string]interface{} {
	totals := computeJdDailyTotals(now)
	today := now.Format("2006-01-02")
	currentHour := now.Hour()

	hours := make([]map[string]interface{}, 0, currentHour+1)
	for h := 0; h <= currentHour && h < 24; h++ {
		w := jdNormalizedWeights[h]
		hours = append(hours, map[string]interface{}{
			"hour":           h,
			"pv":             round0(totals.PV * w),
			"uv":             round0(totals.UV * w),
			"gmv":            round1(totals.GMV * w),
			"conversionRate": round2(totals.ConvRate * (0.85 + 0.3*(w/(1.0/24.0)))),
		})
	}

	// 热搜关键词 TOP 20
	kwBase := []string{
		"大闸蟹礼券", "阳澄湖大闸蟹", "大闸蟹价格", "大闸蟹礼盒", "生鲜水产",
		"大闸蟹哪家好", "大闸蟹鲜活", "蟹券兑换", "大闸蟹团购", "精品大闸蟹",
		"大闸蟹直销", "太湖大闸蟹", "固城湖大闸蟹", "大闸蟹优惠", "大闸蟹多少钱",
		"大闸蟹礼盒装", "大闸蟹4两", "大闸蟹3两", "母蟹蟹黄", "公蟹蟹膏",
	}
	keywords := make([]map[string]interface{}, len(kwBase))
	for i, kw := range kwBase {
		var idx float64
		if i < 10 {
			idx = 98 - float64(i)*1.3 + seededJitter(today, fmt.Sprintf("kwidx_%d", i))*2
		} else {
			idx = 76 - float64(i-10)*2.2 + seededJitter(today, fmt.Sprintf("kwidx_%d", i))*2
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
		keywords[i] = map[string]interface{}{
			"rank":  i + 1,
			"word":  kw,
			"index": round1(idx),
			"trend": trend,
		}
	}

	sources := []map[string]interface{}{
		{"name": "自然搜索", "pct": 38.0 + seededJitter(today, "src1")*2},
		{"name": "付费广告", "pct": 22.0 + seededJitter(today, "src2")*2},
		{"name": "活动会场", "pct": 15.0 + seededJitter(today, "src3")*1.5},
		{"name": "直接访问", "pct": 12.0 + seededJitter(today, "src4")*1.5},
		{"name": "社交媒体", "pct": 8.0 + seededJitter(today, "src5")*1},
		{"name": "站外引流", "pct": 5.0 + seededJitter(today, "src6")*1},
	}

	expose := totals.PV
	click := expose * 0.35
	cart := click * 0.18
	order := cart * 0.42
	pay := order * 0.88

	return map[string]interface{}{
		"date":        today,
		"currentHour": currentHour,
		"dailyTotals": map[string]interface{}{
			"pv":             round0(totals.PV),
			"uv":             round0(totals.UV),
			"gmv":            round1(totals.GMV),
			"orders":         round0(totals.Orders),
			"avgPrice":       round1(totals.AvgPrice),
			"conversionRate": round2(totals.ConvRate),
			"seasonFactor":   totals.SeasonFactor,
		},
		"hours":    hours,
		"keywords": keywords,
		"sources":  sources,
		"funnel": map[string]interface{}{
			"expose": round0(expose),
			"click":  round0(click),
			"cart":   round0(cart),
			"order":  round0(order),
			"pay":    round0(pay),
		},
		"devices": []map[string]interface{}{
			{"name": "移动端", "pct": 68.0},
			{"name": "PC端", "pct": 26.0},
			{"name": "平板", "pct": 6.0},
		},
	}
}

// buildAdPlanUserPrompt 构建搜索推广投放计划的用户提示词
func buildAdPlanUserPrompt(today string, market, traffic map[string]interface{}, totalBudget float64) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("请根据以下 %s 的市场数据和流量数据，生成今日的搜索推广关键词投放计划。\n", today))
	sb.WriteString(fmt.Sprintf("用户设定的总预算为 %.0f 元，请在分析中参考此预算规模进行策略建议（但返回数据仍使用百分比）。\n\n", totalBudget))

	// 市场指数数据
	sb.WriteString("═══ 市场指数数据 ═══\n")
	if available, ok := market["available"].(bool); ok && available {
		if todayMkt, ok := market["today"].(map[string]interface{}); ok {
			sb.WriteString(fmt.Sprintf("今日市场指数：\n"))
			sb.WriteString(fmt.Sprintf("  综合指数: %.1f\n", toFloat64(todayMkt["overall"])))
			sb.WriteString(fmt.Sprintf("  趋势: %s, 变化率: %.2f%%\n", todayMkt["trend"], toFloat64(todayMkt["changeRate"])))
			sb.WriteString(fmt.Sprintf("  全市场总成交额: %.1f 万元\n", toFloat64(todayMkt["totalGmv"])))
			sb.WriteString(fmt.Sprintf("  订单量: %.1f 万单\n", toFloat64(todayMkt["orderCount"])))
			sb.WriteString(fmt.Sprintf("  平均客单价: %.1f 元\n", toFloat64(todayMkt["avgPrice"])))
			sb.WriteString(fmt.Sprintf("  转化率: %.2f%%\n", toFloat64(todayMkt["conversionRate"])))
			sb.WriteString(fmt.Sprintf("  活跃商家数: %d\n", int(toFloat64(todayMkt["activeMerchants"]))))
			sb.WriteString(fmt.Sprintf("  领涨类目: %s\n", todayMkt["hotCategory"]))
			sb.WriteString(fmt.Sprintf("  类目指数 — 生鲜水产: %.1f, 大闸蟹: %.1f, 礼券: %.1f, 礼包: %.1f\n",
				toFloat64(todayMkt["fresh"]), toFloat64(todayMkt["crab"]),
				toFloat64(todayMkt["voucher"]), toFloat64(todayMkt["package"])))
		}
		if recent7, ok := market["recent7"].([]map[string]interface{}); ok && len(recent7) > 0 {
			sb.WriteString(fmt.Sprintf("\n近 %d 天市场趋势：\n", len(recent7)))
			for _, r := range recent7 {
				sb.WriteString(fmt.Sprintf("  %s: 指数 %.1f, GMV %.1f万, 转化率 %.2f%%\n",
					r["date"], toFloat64(r["overall"]),
					toFloat64(r["totalGmv"]), toFloat64(r["conversionRate"])))
			}
		}
	} else {
		sb.WriteString("  市场指数数据暂未生成\n")
	}

	// 京东流量数据
	sb.WriteString("\n═══ 京东流量数据 ═══\n")
	if dailyTotals, ok := traffic["dailyTotals"].(map[string]interface{}); ok {
		sb.WriteString(fmt.Sprintf("当日全量口径：\n"))
		sb.WriteString(fmt.Sprintf("  PV: %.0f, UV: %.0f\n", toFloat64(dailyTotals["pv"]), toFloat64(dailyTotals["uv"])))
		sb.WriteString(fmt.Sprintf("  GMV: %.1f 万元, 订单: %.0f 单\n", toFloat64(dailyTotals["gmv"]), toFloat64(dailyTotals["orders"])))
		sb.WriteString(fmt.Sprintf("  客单价: %.1f 元, 转化率: %.2f%%\n", toFloat64(dailyTotals["avgPrice"]), toFloat64(dailyTotals["conversionRate"])))
		sb.WriteString(fmt.Sprintf("  季节因子: %.1f\n", toFloat64(dailyTotals["seasonFactor"])))
	}
	if currentHour, ok := traffic["currentHour"].(int); ok {
		sb.WriteString(fmt.Sprintf("  当前时段: %02d:00\n", currentHour))
	}

	if hours, ok := traffic["hours"].([]map[string]interface{}); ok && len(hours) > 0 {
		sb.WriteString(fmt.Sprintf("\n今日已过时段流量（截至 %02d:00）：\n", int(toFloat64(hours[len(hours)-1]["hour"]))))
		for _, h := range hours {
			sb.WriteString(fmt.Sprintf("  %02d:00 — PV: %.0f, UV: %.0f, GMV: %.1f万, 转化率: %.2f%%\n",
				int(toFloat64(h["hour"])), toFloat64(h["pv"]), toFloat64(h["uv"]),
				toFloat64(h["gmv"]), toFloat64(h["conversionRate"])))
		}
	}

	if keywords, ok := traffic["keywords"].([]map[string]interface{}); ok && len(keywords) > 0 {
		sb.WriteString(fmt.Sprintf("\n热搜关键词 TOP %d：\n", len(keywords)))
		for _, kw := range keywords {
			sb.WriteString(fmt.Sprintf("  #%d %s (热度指数 %.1f, 趋势 %s)\n",
				int(toFloat64(kw["rank"])), kw["word"], toFloat64(kw["index"]), kw["trend"]))
		}
	}

	if sources, ok := traffic["sources"].([]map[string]interface{}); ok && len(sources) > 0 {
		sb.WriteString("\n流量来源分布：\n")
		for _, s := range sources {
			sb.WriteString(fmt.Sprintf("  %s: %.1f%%\n", s["name"], toFloat64(s["pct"])))
		}
	}

	if funnel, ok := traffic["funnel"].(map[string]interface{}); ok {
		sb.WriteString("\n转化漏斗：\n")
		sb.WriteString(fmt.Sprintf("  曝光 → 点击 → 加购 → 下单 → 支付\n"))
		sb.WriteString(fmt.Sprintf("  %.0f → %.0f → %.0f → %.0f → %.0f\n",
			toFloat64(funnel["expose"]), toFloat64(funnel["click"]),
			toFloat64(funnel["cart"]), toFloat64(funnel["order"]),
			toFloat64(funnel["pay"])))
	}

	if devices, ok := traffic["devices"].([]map[string]interface{}); ok && len(devices) > 0 {
		sb.WriteString("\n设备分布：\n")
		for _, d := range devices {
			sb.WriteString(fmt.Sprintf("  %s: %.1f%%\n", d["name"], toFloat64(d["pct"])))
		}
	}

	sb.WriteString("\n═══ 生成要求 ═══\n")
	sb.WriteString("1. 仅生成「搜索推广」搜索广告的关键词投放计划，不涉及其他推广产品\n")
	sb.WriteString("2. 所有预算分配使用百分比，不使用绝对金额\n")
	sb.WriteString("3. summary 字段不少于 2000 字\n")
	sb.WriteString("4. keywordStrategy 至少推荐 10 个关键词，每个包含详细出价策略\n")
	sb.WriteString("5. timeStrategy 必须覆盖全天 7 个时段（00-06/06-09/09-12/12-14/14-18/18-22/22-24），每个时段包含具体操作指令\n")
	sb.WriteString("6. actionItems 至少 7 个时间点的操作\n")
	sb.WriteString("7. analysis 各子字段须 200 字以上\n")
	sb.WriteString("8. 严格返回 JSON 格式，不要包含 markdown 代码块标记\n")

	return sb.String()
}

// toFloat64 安全转换 interface{} 到 float64
func toFloat64(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	default:
		return 0
	}
}
