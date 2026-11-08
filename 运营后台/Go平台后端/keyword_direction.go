package main

// keyword_direction.go —— 关键词方向 AI 分析（搜索概览 / 关键词排名 两页共用）
//
// 数据源：平台自动采集的热搜词榜（复用 jd_traffic.go 的 jdCollectedHotKeywords，
// 真实采集指标 + 确定性补齐），关键词方向结论全部由大模型基于榜内真实数据产出。
// 缓存：同一（用户 + 采集数据日期）复用一份报告（settings 表），不重复消耗 AI 额度；
// 「重新分析」删除缓存后强制重新生成，单飞锁保证同用户并发只跑一次。
//
// 接口：
//   GET  /api/keywords/direction            读报告（无缓存则同步生成）
//   POST /api/keywords/direction/regenerate 强制重新生成（忽略缓存）

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// kwDirectionRegenRunning 同一用户同时只允许一个重新分析任务
var kwDirectionRegenRunning sync.Map

// kwDirectionCacheKey 报告缓存键（同一用户同一采集日复用）
func kwDirectionCacheKey(userID, kwDate string) string {
	return "kw_direction_" + userID + "_" + kwDate + "_v1"
}

// kwDirectionResult 报告接口统一响应
type kwDirectionResult struct {
	HasData     bool     `json:"hasData"`
	Date        string   `json:"date"`
	Cached      bool     `json:"cached"`
	Markdown    string   `json:"markdown"`
	GeneratedAt string   `json:"generatedAt"`
	Keywords    []kwItem `json:"keywords"`
	// PlanBlocked 套餐有效期闭环（2026-09-16）：用户无生效套餐时跳过 AI 生成，
	// 返回热搜词榜 + 该标记，前端显示占位文案而非报错。
	PlanBlocked bool `json:"planBlocked,omitempty"`
}

// kwItem 热搜词行（前端图表/表格直接消费）
type kwItem struct {
	Rank         int    `json:"rank"`
	Word         string `json:"word"`
	SearchUsers  string `json:"searchUsers"`
	ClickUsers   string `json:"clickUsers"`
	ClickRate    string `json:"clickRate"`
	GmvAmount    string `json:"gmvAmount"`
	FastCarPrice string `json:"fastCarPrice"`
}

// kwItemsFromCollected 把采集热搜词 map 列表转为响应行
func kwItemsFromCollected(kws []map[string]interface{}) []kwItem {
	items := make([]kwItem, 0, len(kws))
	for _, it := range kws {
		rank := 0
		if n, ok := it["rank"].(int); ok {
			rank = n
		}
		items = append(items, kwItem{
			Rank:         rank,
			Word:         strOf(it["word"]),
			SearchUsers:  strOf(it["searchUsers"]),
			ClickUsers:   strOf(it["clickUsers"]),
			ClickRate:    strOf(it["clickRate"]),
			GmvAmount:    strOf(it["gmvAmount"]),
			FastCarPrice: strOf(it["fastCarPrice"]),
		})
	}
	return items
}

// strOf interface{} → string（nil 安全）
func strOf(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// generateKeywordDirection 调用 DeepSeek 生成关键词方向 Markdown 报告。
// 输入为真实采集热搜词指标，要求结论全部引用榜内数据、禁止编造榜外词。
func (a *app) generateKeywordDirection(ctx context.Context, user *merchantUser, items []kwItem, kwDate, industryName, subIndustry string) (string, string, error) {
	// 行内紧凑 JSON 控制输入 token
	dataJSON, _ := json.Marshal(items)

	sec := map[bool]string{true: "（细分：" + subIndustry + "）", false: ""}[subIndustry != ""]
	prompt := "你是京东电商搜索运营与关键词策略专家。以下是某商家" + industryName + "行业" + sec +
		"热搜词榜的真实采集指标（数据日期 " + kwDate + "，字段：排名/关键词/搜索人数/点击人数/点击率/成交金额/搜索推广参考价，区间串为商智展示口径）。\n\n" +
		"请基于这份榜单输出一份「关键词方向分析报告」，直接输出 Markdown 正文（禁止用代码块包裹），结构如下：\n" +
		"## 总体判断\n（2-3 句：当前搜索流量的整体特征与最值得投入的机会主线，必须引用具体数字）\n" +
		"## 关键词方向\n（2-4 个方向，每个方向格式如下）\n" +
		"### 方向一：<方向名>\n- 结论：...\n- 支撑词：词A、词B（写出对应真实数据依据，如点击率/成交金额/搜索推广价）\n- 建议动作：...\n" +
		"## 优先词清单\n（Markdown 表格，列：优先级 | 关键词 | 数据特征 | 建议动作，5-8 行）\n" +
		"## 风险提示\n（1-3 条，如竞争成本过高、流量集中于头部词等）\n\n" +
		"硬性要求：\n" +
		"- 术语统一：投放与出价相关表述统一写作「搜索推广」，禁止出现「京东快车」「快车」「搜索快车」等旧称\n" +
		"- 所有结论必须引用榜内真实数据（数字），禁止编造榜外关键词或虚构数据\n" +
		"- 建议动作必须具体可执行（如「搜索推广抢位，参考价 ¥x.x 以内」「优化主图与标题承接」「放弃高出价低转化词」）\n" +
		"- 语言精炼专业，不写空话套话，总长度 600-1000 字\n\n" +
		"热搜词榜数据：\n" + string(dataJSON)

	aiPayload := aiExecuteInput{
		Prompt:          prompt,
		ModelPreset:     "report_standard",
		BizModule:       "keyword_direction",
		Stream:          false,
		MaxTokens:       8192,
		DisableThinking: true,
		ForceModelName:  ocrTextModelName, // deepseek-v4-flash 快速文本模型
	}
	if err := normalizeAIExecutePayload(&aiPayload); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			return "", "", fmt.Errorf("%s", apiErr.Message)
		}
		return "", "", err
	}
	outcome, err := a.executeMerchantAIPreset(ctx, user, aiPayload)
	if err != nil {
		return "", "", err
	}
	text, _ := outcome.Result.OutputPayload["text"].(string)
	text = strings.TrimSpace(text)
	// 去掉可能出现的 markdown 代码块包裹
	text = strings.TrimPrefix(text, "```markdown")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = kwInsightTermReplacer.Replace(strings.TrimSpace(text))
	return strings.TrimSpace(text), outcome.Result.ModelName, nil
}

// loadKeywordDirection 拉取热搜词 + 行业上下文的公共前置；ok=false 表示无采集数据。
func (a *app) loadKeywordDirection(user *merchantUser) (items []kwItem, kwDate, industryName, subIndustry string, ok bool) {
	kws, kwDate, ok := a.jdCollectedHotKeywords(user.ID, user.MerchantID)
	if !ok || len(kws) == 0 {
		return nil, "", "", "", false
	}
	if b, err := a.getUserIndustryBinding(user.ID); err == nil && b != nil {
		industryName, subIndustry = b.IndustryName, b.SubIndustry
	}
	return kwItemsFromCollected(kws), kwDate, industryName, subIndustry, true
}

// handleUserKeywordDirection GET /api/keywords/direction
// 返回热搜词榜 + AI 方向报告（无缓存时同步生成，请求秒级返回）。
func (a *app) handleUserKeywordDirection(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	items, kwDate, industryName, subIndustry, ok := a.loadKeywordDirection(user)
	if !ok {
		writeSuccess(w, kwDirectionResult{HasData: false, Keywords: []kwItem{}})
		return
	}

	// 缓存命中：同一（用户+采集日）直接复用
	cacheKey := kwDirectionCacheKey(user.ID, kwDate)
	if cached, err := a.getSetting(cacheKey); err == nil && strings.TrimSpace(cached) != "" {
		var rep struct {
			Markdown    string `json:"markdown"`
			GeneratedAt string `json:"generatedAt"`
		}
		if json.Unmarshal([]byte(cached), &rep) == nil && strings.TrimSpace(rep.Markdown) != "" {
			rep.Markdown = kwInsightTermReplacer.Replace(rep.Markdown)
			writeSuccess(w, kwDirectionResult{HasData: true, Date: kwDate, Cached: true, Markdown: rep.Markdown, GeneratedAt: rep.GeneratedAt, Keywords: items})
			return
		}
	}

	// 套餐有效期闭环（2026-09-16）：无生效套餐时不触发懒生成（展示不拦），
	// 返回热搜词榜 + planBlocked 标记，前端显示占位文案。
	if planErr := a.ensureMerchantPlanActive(user); planErr != nil {
		log.Printf("[keyword_direction] 套餐未生效，跳过懒生成（用户=%s，code=%d）", user.ID, planErr.Code)
		writeSuccess(w, kwDirectionResult{HasData: true, Date: kwDate, PlanBlocked: true, Keywords: items})
		return
	}

	markdown, model, err := a.generateKeywordDirection(r.Context(), user, items, kwDate, industryName, subIndustry)
	if err != nil {
		log.Printf("[keyword_direction] 报告生成失败（用户=%s，日期=%s）: %v", user.ID, kwDate, err)
		writeError(w, http.StatusInternalServerError, "关键词方向分析生成失败，请稍后重试", 50001)
		return
	}
	generatedAt := time.Now().Format("2006-01-02 15:04:05")
	if b, err := json.Marshal(map[string]string{"markdown": markdown, "generatedAt": generatedAt}); err == nil {
		_ = a.setSetting(cacheKey, string(b))
	}
	log.Printf("[keyword_direction] 报告生成完成（用户=%s，日期=%s，模型=%s）", user.ID, kwDate, model)
	writeSuccess(w, kwDirectionResult{HasData: true, Date: kwDate, Cached: false, Markdown: markdown, GeneratedAt: generatedAt, Keywords: items})
}

// handleUserKeywordDirectionRegenerate POST /api/keywords/direction/regenerate
// 忽略缓存强制重新生成；同一用户并发触发只跑一次。
func (a *app) handleUserKeywordDirectionRegenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	items, kwDate, industryName, subIndustry, ok := a.loadKeywordDirection(user)
	if !ok {
		writeError(w, http.StatusBadRequest, "暂无热搜词采集数据，无法生成关键词方向分析", 40010)
		return
	}

	if _, running := kwDirectionRegenRunning.LoadOrStore(user.ID, true); running {
		writeError(w, http.StatusConflict, "正在重新分析中，请稍候", 40901)
		return
	}
	defer kwDirectionRegenRunning.Delete(user.ID)

	markdown, model, err := a.generateKeywordDirection(r.Context(), user, items, kwDate, industryName, subIndustry)
	if err != nil {
		log.Printf("[keyword_direction] 重新生成失败（用户=%s，日期=%s）: %v", user.ID, kwDate, err)
		writeError(w, http.StatusInternalServerError, "关键词方向分析生成失败，请稍后重试", 50001)
		return
	}
	generatedAt := time.Now().Format("2006-01-02 15:04:05")
	if b, err := json.Marshal(map[string]string{"markdown": markdown, "generatedAt": generatedAt}); err == nil {
		_ = a.setSetting(kwDirectionCacheKey(user.ID, kwDate), string(b))
	}
	log.Printf("[keyword_direction] 报告重新生成完成（用户=%s，日期=%s，模型=%s）", user.ID, kwDate, model)
	writeSuccess(w, kwDirectionResult{HasData: true, Date: kwDate, Cached: false, Markdown: markdown, GeneratedAt: generatedAt, Keywords: items})
}
