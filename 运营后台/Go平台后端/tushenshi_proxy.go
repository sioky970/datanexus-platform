package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// tushenshiClient 封装对图省事开放平台网关的所有 HTTP 调用。
type tushenshiClient struct {
	baseURL    string // 图省事网关基础 URL，如 https://apicommon.shuaishou.com
	apiKey     string // Bearer token
	apiPrefix  string // 网关路径前缀
	httpClient *http.Client
}

// tushenshiAPIResponse 图省事统一响应结构
type tushenshiAPIResponse struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

func newTushenshiClient() *tushenshiClient {
	apiKey := strings.TrimSpace(envOr("TUSHENSHI_API_KEY", ""))
	baseURL := strings.TrimSpace(envOr("TUSHENSHI_BASE_URL", "https://apicommon.shuaishou.com"))
	prefix := strings.TrimSpace(envOr("TUSHENSHI_API_PREFIX", "/gateway/api/tushenshi"))
	if apiKey == "" {
		log.Println("[tushenshi] WARN: TUSHENSHI_API_KEY is empty, AI image features will be unavailable")
	}
	return &tushenshiClient{
		baseURL:   strings.TrimRight(baseURL, "/"),
		apiKey:    apiKey,
		apiPrefix: strings.TrimRight(prefix, "/"),
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// IsAvailable 返回图省事客户端是否可用（API Key 已配置）
func (c *tushenshiClient) IsAvailable() bool {
	return c.apiKey != ""
}

// callAPI 统一请求/响应处理
func (c *tushenshiClient) callAPI(ctx context.Context, method, path string, body interface{}) (json.RawMessage, error) {
	if !c.IsAvailable() {
		return nil, fmt.Errorf("tushenshi API key not configured")
	}
	fullURL := c.baseURL + c.apiPrefix + path

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tushenshi API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var apiResp tushenshiAPIResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w, body: %s", err, string(respBody))
	}
	if apiResp.Code != 0 {
		return nil, fmt.Errorf("tushenshi API error code=%d msg=%s", apiResp.Code, apiResp.Msg)
	}
	return apiResp.Data, nil
}

// callAPIWithQuery 带 query 参数的请求
func (c *tushenshiClient) callAPIWithQuery(ctx context.Context, method, path string, query url.Values, body interface{}) (json.RawMessage, error) {
	if !c.IsAvailable() {
		return nil, fmt.Errorf("tushenshi API key not configured")
	}
	fullURL := c.baseURL + c.apiPrefix + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tushenshi API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var apiResp tushenshiAPIResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w, body: %s", err, string(respBody))
	}
	if apiResp.Code != 0 {
		return nil, fmt.Errorf("tushenshi API error code=%d msg=%s", apiResp.Code, apiResp.Msg)
	}
	return apiResp.Data, nil
}

// ---------- 公共接口 ----------

// GetModels 获取 AI 模型列表
func (c *tushenshiClient) GetModels(ctx context.Context, bizModule string) (json.RawMessage, error) {
	q := url.Values{}
	if bizModule != "" {
		q.Set("bizModule", bizModule)
	}
	return c.callAPIWithQuery(ctx, http.MethodGet, "/ai/models", q, nil)
}

// GetModelOptions 获取模型选项（尺寸/清晰度/语言/渠道等）
func (c *tushenshiClient) GetModelOptions(ctx context.Context, modelKey, bizModule, ecommercePlatform string) (json.RawMessage, error) {
	q := url.Values{}
	if modelKey != "" {
		q.Set("modelKey", modelKey)
	}
	if bizModule != "" {
		q.Set("bizModule", bizModule)
	}
	if ecommercePlatform != "" {
		q.Set("ecommercePlatform", ecommercePlatform)
	}
	return c.callAPIWithQuery(ctx, http.MethodGet, "/ai/model-options", q, nil)
}

// GetEcommercePlatforms 获取电商平台列表
func (c *tushenshiClient) GetEcommercePlatforms(ctx context.Context) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodGet, "/ai/ecommerce-platforms", nil)
}

// GetPointsPreview 额度预览
func (c *tushenshiClient) GetPointsPreview(ctx context.Context, params map[string]string) (json.RawMessage, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	return c.callAPIWithQuery(ctx, http.MethodGet, "/ai/points/preview", q, nil)
}

// ---------- 任务管理 ----------

// CreateTask 创建生图任务（统一入口，按 type 分发）
func (c *tushenshiClient) CreateTask(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/generate", reqBody)
}

// GetTaskStatus 查询任务状态
func (c *tushenshiClient) GetTaskStatus(ctx context.Context, taskId string) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodGet, "/ai/task/"+taskId, nil)
}

// ConfirmPlan 套图方案确认（GENERATE 类型专用）
func (c *tushenshiClient) ConfirmPlan(ctx context.Context, taskId, promptPlanJSON string) (json.RawMessage, error) {
	body := map[string]string{
		"taskId":        taskId,
		"promptPlanJson": promptPlanJSON,
	}
	return c.callAPI(ctx, http.MethodPost, "/ai/generate/confirm", body)
}

// RegenerateImage 单张重绘（通用，非套图类型）
func (c *tushenshiClient) RegenerateImage(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/regenerate", reqBody)
}

// RegenerateGenerateImage 套图单张重绘（GENERATE 类型专用）
func (c *tushenshiClient) RegenerateGenerateImage(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/generate/regenerate", reqBody)
}

// ---------- 场景裂变 ----------

// RecommendSceneStyles 场景裂变风格推荐
func (c *tushenshiClient) RecommendSceneStyles(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/scene-fission/styles/recommend", reqBody)
}

// ---------- 卖点润色 ----------

// PolishSellingPoints 卖点润色（AI 帮写）
func (c *tushenshiClient) PolishSellingPoints(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/selling-points", reqBody)
}

// ---------- 历史记录 ----------

// GetHistory 生图历史列表
func (c *tushenshiClient) GetHistory(ctx context.Context, params map[string]string) (json.RawMessage, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	return c.callAPIWithQuery(ctx, http.MethodGet, "/ai/history", q, nil)
}

// GetHistoryDetail 历史详情
func (c *tushenshiClient) GetHistoryDetail(ctx context.Context, taskId string) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodGet, "/ai/history/"+taskId, nil)
}

// ---------- 评分 ----------

// RateTask 任务评分
func (c *tushenshiClient) RateTask(ctx context.Context, reqBody map[string]interface{}) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodPost, "/ai/task/rating", reqBody)
}

// ---------- 额度查询 ----------

// GetBalance 查询额度余额
func (c *tushenshiClient) GetBalance(ctx context.Context) (json.RawMessage, error) {
	return c.callAPI(ctx, http.MethodGet, "/api/tool_api/user/getUserInfo", nil)
}
