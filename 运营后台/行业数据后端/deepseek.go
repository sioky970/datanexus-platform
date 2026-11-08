package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// deepseekConfig 从环境变量读取 DeepSeek 配置。
// 与主平台共用同一把密钥，独立配置（不跨库读主平台 ai_provider_api_keys 表）。
type deepseekConfig struct {
	APIKey  string
	BaseURL string // 默认 https://api.deepseek.com/v1
	Model   string // 默认 deepseek-v4-flash
}

func loadDeepSeekConfig() deepseekConfig {
	return deepseekConfig{
		APIKey:  strings.TrimSpace(envOr("DEEPSEEK_API_KEY", "")),
		BaseURL: strings.TrimRight(strings.TrimSpace(envOr("DEEPSEEK_BASE_URL", "https://api.deepseek.com/v1")), "/"),
		Model:   strings.TrimSpace(envOr("DEEPSEEK_MODEL", "deepseek-v4-flash")),
	}
}

// deepSeekMessage 表示 OpenAI 兼容的聊天消息。
type deepSeekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// deepSeekRequest 是 chat/completions 请求体。
type deepSeekRequest struct {
	Model          string            `json:"model"`
	Messages       []deepSeekMessage `json:"messages"`
	Temperature    float64           `json:"temperature"`
	MaxTokens      int               `json:"max_tokens"`
	Stream         bool              `json:"stream"`
	ResponseFormat *deepSeekRespFmt  `json:"response_format,omitempty"`
	Thinking       *deepSeekThinking `json:"thinking,omitempty"`
}

type deepSeekRespFmt struct {
	Type string `json:"type"`
}

type deepSeekThinking struct {
	Type string `json:"type"`
}

// deepSeekResponse 是 chat/completions 响应体（仅取需要的字段）。
type deepSeekResponse struct {
	Choices []struct {
		Message deepSeekMessage `json:"message"`
	} `json:"choices"`
	Error *deepSeekAPIError `json:"error,omitempty"`
}

type deepSeekAPIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// deepSeekHTTPClient 复用 HTTP 连接池，超时 300s（20 个 SKU 生成可能需要较长思考时间）。
var deepSeekHTTPClient = &http.Client{
	Timeout: 300 * time.Second,
}

// callDeepSeek 调用 DeepSeek flash 模型（非流式），返回 choices[0].message.content。
// systemPrompt 为系统提示词，userPrompt 为用户提示词，maxTokens 限制输出长度。
func callDeepSeek(systemPrompt, userPrompt string, maxTokens int) (string, error) {
	cfg := loadDeepSeekConfig()
	if cfg.APIKey == "" {
		return "", fmt.Errorf("DEEPSEEK_API_KEY 未配置")
	}

	reqBody := deepSeekRequest{
		Model: cfg.Model,
		Messages: []deepSeekMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:    0.3,
		MaxTokens:      maxTokens,
		Stream:         false,
		ResponseFormat: &deepSeekRespFmt{Type: "json_object"},
		Thinking:       &deepSeekThinking{Type: "disabled"},
	}

	raw, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	url := cfg.BaseURL + "/chat/completions"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := deepSeekHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("调用 DeepSeek 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("DeepSeek 返回 HTTP %d: %s", resp.StatusCode, string(body))
	}

	var dsResp deepSeekResponse
	if err := json.Unmarshal(body, &dsResp); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}

	if dsResp.Error != nil {
		return "", fmt.Errorf("DeepSeek API 错误: %s", dsResp.Error.Message)
	}

	if len(dsResp.Choices) == 0 {
		return "", fmt.Errorf("DeepSeek 返回空 choices")
	}

	content := strings.TrimSpace(dsResp.Choices[0].Message.Content)
	log.Printf("[industry_backend] DeepSeek 调用成功 (model=%s, tokens=%d)", cfg.Model, maxTokens)
	return content, nil
}
