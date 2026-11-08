package main

// ==================== 客户端·采集流程编辑器 ====================
// 为桌面客户端「采集流程编辑器」提供两个能力：
//   A) GET  /api/client/ai-provision  下发大模型（DeepSeek）直连配置
//      —— 复用 collectorDeepSeekProvision()：密钥取 ai_provider_api_keys 首把 active deepseek key，
//         其次环境变量兜底；仅在商户登录态下下发。
//   B) POST /api/client/flow-summary  客户端把「五阶段流水线」第 4 阶段的大模型总结结果入库
//      —— 表 flow_summaries，按商户（user_id）维度存储，仅保存数据总结表（Markdown），
//         不承担分析功能（业务口径：结果为数据总结表）。

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// truncRunes 按 rune 截断并去首尾空白，防止超长入库报错
func truncRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

// collectorDeepSeekProvision 平台级 DeepSeek 直连配置下发（客户端大模型直连用）。
// 密钥取主平台 ai_provider_api_keys 首把 active deepseek key，其次环境变量兜底；
// 仅在商户登录态下经 /api/client/ai-provision 下发，用户不可直接读该 key。
func (a *app) collectorDeepSeekProvision() map[string]interface{} {
	out := map[string]interface{}{
		"baseUrl":      envOr("AI_PROVIDER_DEEPSEEK_BASE_URL", providerDefaultBaseURL("deepseek")),
		"apiKey":       strings.TrimSpace(envOr("AI_PROVIDER_DEEPSEEK_API_KEY", "")),
		"defaultModel": "deepseek-chat",
	}
	keys, err := a.listAIProviderAPIKeyRuntimeItems("deepseek")
	if err == nil && len(keys) > 0 {
		k := keys[0]
		if strings.TrimSpace(k.BaseURL) != "" {
			out["baseUrl"] = strings.TrimSpace(k.BaseURL)
		}
		if strings.TrimSpace(k.APIKey) != "" {
			out["apiKey"] = strings.TrimSpace(k.APIKey)
		}
		if strings.TrimSpace(k.DefaultModelName) != "" {
			out["defaultModel"] = strings.TrimSpace(k.DefaultModelName)
		}
	}
	return out
}

// handleClientAIProvision 下发大模型直连配置（商户登录态）。
// GET /api/client/ai-provision → { baseUrl, apiKey, defaultModel }
func (a *app) handleClientAIProvision(w http.ResponseWriter, r *http.Request, _ *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	prov := a.collectorDeepSeekProvision()
	if strings.TrimSpace(prov["apiKey"].(string)) == "" {
		writeError(w, http.StatusExpectationFailed, "平台尚未配置 DeepSeek API Key，请联系管理员在管理后台配置", 50031)
		return
	}
	writeSuccess(w, prov)
}

// flowSummaryRequest 总结入库请求体
type flowSummaryRequest struct {
	URL         string `json:"url"`
	PageTitle   string `json:"pageTitle"`
	ModelName   string `json:"modelName"`
	SummaryMd   string `json:"summaryMd"`
	PromptText  string `json:"promptText"`
	SourceChars int    `json:"sourceChars"`
}

// handleClientFlowSummary 总结结果入库（商户登录态）。
// POST /api/client/flow-summary body {url, pageTitle, modelName, summaryMd, promptText, sourceChars}
// → { id, createdAt }
func (a *app) handleClientFlowSummary(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req flowSummaryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.URL = strings.TrimSpace(req.URL)
	if !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
		writeError(w, http.StatusBadRequest, "url 必须以 http:// 或 https:// 开头", 40001)
		return
	}
	req.SummaryMd = strings.TrimSpace(req.SummaryMd)
	req.PromptText = strings.TrimSpace(req.PromptText)
	if req.SummaryMd == "" || req.PromptText == "" {
		writeError(w, http.StatusBadRequest, "summaryMd / promptText 不能为空", 40001)
		return
	}
	// 长度收敛：URL 列宽 768、标题/模型 255，正文一律 200k rune 上限
	url := truncRunes(req.URL, 768)
	pageTitle := truncRunes(req.PageTitle, 255)
	modelName := truncRunes(req.ModelName, 64)
	summaryMd := truncRunes(req.SummaryMd, 200000)
	promptText := truncRunes(req.PromptText, 200000)
	if req.SourceChars < 0 {
		req.SourceChars = 0
	}
	now := time.Now().UTC()
	res, err := a.db.Exec(
		`INSERT INTO flow_summaries (user_id, url, page_title, model_name, summary_md, prompt_text, source_chars, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, url, pageTitle, modelName, summaryMd, promptText, req.SourceChars, now,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	id, _ := res.LastInsertId()
	writeSuccess(w, map[string]interface{}{
		"id":        id,
		"createdAt": now.Format(time.RFC3339),
	})
}

// ensureFlowSummarySchema 建表（由 ensureSchema 调用，幂等）。
func ensureFlowSummarySchema(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS flow_summaries (
  id           BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id      VARCHAR(64) NOT NULL,
  url          VARCHAR(768) NOT NULL,
  page_title   VARCHAR(255) NOT NULL DEFAULT '',
  model_name   VARCHAR(64) NOT NULL DEFAULT '',
  summary_md   MEDIUMTEXT NOT NULL,
  prompt_text  MEDIUMTEXT NOT NULL,
  source_chars INT NOT NULL DEFAULT 0,
  created_at   DATETIME NOT NULL,
  INDEX idx_flow_summaries_user (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`)
	return err
}
