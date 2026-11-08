package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

func prependModelCandidate(list []aiModelConfigItem, candidate aiModelConfigItem) []aiModelConfigItem {
	filtered := make([]aiModelConfigItem, 0, len(list)+1)
	filtered = append(filtered, candidate)
	for _, item := range list {
		if item.ModelName == candidate.ModelName {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

type aiRelayClient struct {
	defaultTimeout time.Duration
}

type aiProviderRuntimeConfig struct {
	ProviderCode     string
	KeyID            string
	KeyName          string
	Source           string
	BaseURL          string
	APIKey           string
	DefaultModelName string
	Timeout          time.Duration
	Headers          map[string]string
}

type aiRelayProviderCallError struct {
	StatusCode int
	Message    string
	Retryable  bool
}

func (e *aiRelayProviderCallError) Error() string {
	return e.Message
}

// openAIContentPart OpenAI 兼容 content 数组元素（多模态）。
// Type 取值："text"（纯文本） / "image_url"（图片）。
type openAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

// openAIImageURL 图片内容：URL 支持 data:image/png;base64,... 内联格式（视觉模型）。
type openAIImageURL struct {
	URL string `json:"url"`
}

type openAICompatibleMessage struct {
	Role    string `json:"role"`
	Content string `json:"content,omitempty"`
	// ContentParts 非空时以 content 数组（多模态：文本 + 图片）序列化，Content 字段被忽略。
	// 为兼容既有纯文本调用，MarshalJSON 按两种情况分别输出。
	ContentParts []openAIContentPart `json:"-"`
}

// MarshalJSON 向后兼容多模态：有 ContentParts 输出 content 数组，否则输出普通字符串。
func (m openAICompatibleMessage) MarshalJSON() ([]byte, error) {
	if len(m.ContentParts) > 0 {
		return json.Marshal(struct {
			Role    string             `json:"role"`
			Content []openAIContentPart `json:"content"`
		}{Role: m.Role, Content: m.ContentParts})
	}
	return json.Marshal(struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: m.Role, Content: m.Content})
}

type openAICompatibleResponseFormat struct {
	Type string `json:"type"`
}

type openAICompatibleRequest struct {
	Model          string                          `json:"model"`
	Messages       []openAICompatibleMessage       `json:"messages"`
	Temperature    float64                         `json:"temperature,omitempty"`
	MaxTokens      int                             `json:"max_tokens,omitempty"`
	Stream         bool                            `json:"stream"`
	ResponseFormat *openAICompatibleResponseFormat `json:"response_format,omitempty"`
	Thinking       *openAICompatibleThinking       `json:"thinking,omitempty"`
}

// openAICompatibleThinking 控制 DeepSeek V4 系列模型的思考模式。
// Type 取值："enabled" / "disabled"。灵活入库等追求速度的场景使用 disabled。
type openAICompatibleThinking struct {
	Type string `json:"type"`
}

type openAICompatibleResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Text    string `json:"text"`
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type aiRelayProviderResult struct {
	OutputPayload map[string]interface{}
	ModelName     string
	Usage         aiProviderUsage
}

type aiExecutionError struct {
	Status  int
	Code    int
	Message string
}

func (e *aiExecutionError) Error() string {
	return e.Message
}

// merchantAIUsageDisabledNote 是面向用户的统一提示文案：
// 用户侧不再返回 token / cost / latency 等成本/用量字段。
const merchantAIUsageDisabledNote = "本次处理已完成"

// redactMerchantAIUsage 抹除面向用户响应的 token/cost 字段。
// 输入对象可以是 *aiExecuteResult / *aiRequestDetail / *aiUsageDailyItem /
// map[string]interface{}（节点级、Stage 级）或对应 slice。
// 仅影响响应体，不改数据库；管理后台/计费接口走另一条路径，不调用此函数。
func redactMerchantAIUsage(value interface{}) {
	switch v := value.(type) {
	case *aiExecuteResult:
		if v == nil {
			return
		}
		v.PromptTokens = 0
		v.CompletionTokens = 0
		v.TotalTokens = 0
		v.EstimatedCost = ""
	case *aiRequestDetail:
		if v == nil {
			return
		}
		v.PromptTokens = 0
		v.CompletionTokens = 0
		v.TotalTokens = 0
		v.EstimatedCost = ""
	case *aiRequestListItem:
		if v == nil {
			return
		}
		v.TotalTokens = 0
		v.EstimatedCost = ""
	case *aiUsageDailyItem:
		if v == nil {
			return
		}
		v.TotalTokens = 0
		v.TotalCost = ""
	case *workflowRunDetail:
		if v == nil {
			return
		}
		v.TotalTokens = 0
		v.TotalCost = ""
		for i := range v.Nodes {
			v.Nodes[i].TokenUsageJSON = nil
			v.Nodes[i].CostAmount = ""
		}
	case *workflowNodeRunItem:
		if v == nil {
			return
		}
		v.TokenUsageJSON = nil
		v.CostAmount = ""
	case *aiProcessJobResult:
		if v == nil {
			return
		}
		v.TotalTokens = 0
		v.TotalCost = ""
		for i := range v.StageResults {
			v.StageResults[i].PromptTokens = 0
			v.StageResults[i].CompletionTokens = 0
			v.StageResults[i].TotalTokens = 0
			v.StageResults[i].EstimatedCost = ""
		}
	case *aiProcessStageResult:
		if v == nil {
			return
		}
		v.PromptTokens = 0
		v.CompletionTokens = 0
		v.TotalTokens = 0
		v.EstimatedCost = ""
	case []workflowNodeRunItem:
		for i := range v {
			redactMerchantAIUsage(&v[i])
		}
	case []aiProcessStageResult:
		for i := range v {
			redactMerchantAIUsage(&v[i])
		}
	}
}

type aiExecutionOutcome struct {
	RequestID     string
	ModelPreset   string
	UsedModel     aiModelConfigItem
	Result        *aiRelayProviderResult
	LatencyMS     int64
	FinalStatus   string
	OutputPayload map[string]interface{}
}

func newAIRelayFromEnv() *aiRelayClient {
	timeout := 60 * time.Second
	if raw := strings.TrimSpace(os.Getenv("AI_RELAY_TIMEOUT_MS")); raw != "" {
		if parsed, err := time.ParseDuration(raw + "ms"); err == nil {
			timeout = parsed
		}
	}
	return &aiRelayClient{
		defaultTimeout: timeout,
	}
}

func providerEnvCode(providerCode string) string {
	code := strings.ToUpper(strings.TrimSpace(providerCode))
	replacer := strings.NewReplacer("-", "_", ".", "_", " ", "_")
	code = replacer.Replace(code)
	if code == "" {
		return "OPENAI_COMPATIBLE"
	}
	return code
}

func providerDefaultBaseURL(providerCode string) string {
	switch strings.TrimSpace(providerCode) {
	case "deepseek":
		return "https://api.deepseek.com/v1"
	case "minimax":
		return "https://api.minimax.chat/v1"
	case "openai":
		return "https://api.openai.com/v1"
	case "siliconflow":
		return "https://api.siliconflow.cn/v1"
	case "openrouter":
		return "https://openrouter.ai/api/v1"
	case "openai_compatible":
		return envOr("AI_RELAY_BASE_URL", "https://api.deepseek.com/v1")
	default:
		return envOr("AI_RELAY_BASE_URL", "")
	}
}

func (c *aiRelayClient) buildProviderConfig(providerCode, baseURL, apiKey string) (*aiProviderRuntimeConfig, error) {
	envCode := providerEnvCode(providerCode)
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = providerDefaultBaseURL(providerCode)
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" && (providerCode == "openai_compatible" || providerCode == "" || envCode == "OPENAI_COMPATIBLE") {
		apiKey = strings.TrimSpace(os.Getenv("AI_RELAY_API_KEY"))
	}
	timeout := c.defaultTimeout
	if raw := strings.TrimSpace(os.Getenv("AI_PROVIDER_" + envCode + "_TIMEOUT_MS")); raw != "" {
		if parsed, err := time.ParseDuration(raw + "ms"); err == nil {
			timeout = parsed
		}
	}

	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("AI provider %s 未配置 BASE_URL", fallbackText(providerCode, "openai_compatible"))
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("AI provider %s 未配置 API_KEY", fallbackText(providerCode, "openai_compatible"))
	}

	headers := map[string]string{}
	if providerCode == "openrouter" {
		if referer := strings.TrimSpace(os.Getenv("AI_PROVIDER_" + envCode + "_HTTP_REFERER")); referer != "" {
			headers["HTTP-Referer"] = referer
		}
		if title := strings.TrimSpace(os.Getenv("AI_PROVIDER_" + envCode + "_APP_TITLE")); title != "" {
			headers["X-Title"] = title
		}
	}

	return &aiProviderRuntimeConfig{
		ProviderCode: fallbackText(providerCode, "openai_compatible"),
		BaseURL:      strings.TrimRight(baseURL, "/"),
		APIKey:       apiKey,
		Timeout:      timeout,
		Headers:      headers,
	}, nil
}

func (c *aiRelayClient) resolveProviderConfig(providerCode string) (*aiProviderRuntimeConfig, error) {
	envCode := providerEnvCode(providerCode)
	baseURL := strings.TrimSpace(os.Getenv("AI_PROVIDER_" + envCode + "_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("AI_PROVIDER_" + envCode + "_API_KEY"))
	config, err := c.buildProviderConfig(providerCode, baseURL, apiKey)
	if err != nil {
		return nil, err
	}
	config.KeyName = "环境变量默认 Key"
	config.Source = "env"
	return config, nil
}

func shouldRetryWithNextAPIKey(statusCode int, message string) bool {
	text := strings.ToLower(strings.TrimSpace(message))
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden || statusCode == http.StatusTooManyRequests {
		return true
	}
	if statusCode == http.StatusPaymentRequired || statusCode >= http.StatusInternalServerError {
		return true
	}
	keywords := []string{
		"quota",
		"insufficient",
		"balance",
		"credit",
		"rate limit",
		"api key",
		"token",
		"expired",
		"exhausted",
		"额度",
		"余额",
		"欠费",
		"超限",
		"限流",
		"鉴权",
		"密钥",
	}
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

func (a *app) resolveProviderConfigs(providerCode string) ([]aiProviderRuntimeConfig, error) {
	items, err := a.listAIProviderAPIKeyRuntimeItems(providerCode)
	if err != nil {
		return nil, err
	}
	configs := make([]aiProviderRuntimeConfig, 0, len(items)+1)
	var firstErr error
	for _, item := range items {
		config, buildErr := a.aiRelay.buildProviderConfig(providerCode, item.BaseURL, item.APIKey)
		if buildErr != nil {
			if firstErr == nil {
				firstErr = buildErr
			}
			continue
		}
		config.KeyID = item.ID
		config.KeyName = item.KeyName
		config.DefaultModelName = strings.TrimSpace(item.DefaultModelName)
		config.Source = "pool"
		configs = append(configs, *config)
	}
	envConfig, envErr := a.aiRelay.resolveProviderConfig(providerCode)
	if envErr == nil {
		configs = append(configs, *envConfig)
	} else if firstErr == nil {
		firstErr = envErr
	}
	if len(configs) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, fmt.Errorf("AI provider %s 未找到可用 API Key", fallbackText(providerCode, "openai_compatible"))
	}
	return configs, nil
}

// resolveProviderConfigByAPIKeyID 根据工作流绑定的 API Key ID 返回唯一可用的
// provider 配置。绑定 API Key 后，节点 AI 调用只走这一把 key，不再进入池轮换。
// 若该 key 已被禁用或不存在，直接返回错误，避免回退到未授权的 key。
func (a *app) resolveProviderConfigByAPIKeyID(apiKeyID string) (*aiProviderRuntimeConfig, error) {
	apiKeyID = strings.TrimSpace(apiKeyID)
	if apiKeyID == "" {
		return nil, fmt.Errorf("apiKeyId is required")
	}
	item, err := a.findAIProviderAPIKeyRuntimeByID(apiKeyID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("bound API Key %s 不存在或已删除", apiKeyID)
		}
		return nil, err
	}
	if !item.IsActive {
		return nil, fmt.Errorf("bound API Key %s 已被禁用，请联系 Agent 技术部", apiKeyID)
	}
	config, buildErr := a.aiRelay.buildProviderConfig(item.ProviderCode, item.BaseURL, item.APIKey)
	if buildErr != nil {
		return nil, buildErr
	}
	config.KeyID = item.ID
	config.KeyName = item.KeyName
	config.DefaultModelName = strings.TrimSpace(item.DefaultModelName)
	config.Source = "workflow_bound"
	return config, nil
}

func estimateTextTokens(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	runes := len([]rune(text))
	if runes <= 4 {
		return 1
	}
	return runes / 4
}

// imageMessageTokens 单张图片近似消耗 token（DeepSeek vision 单图 ≤384 tokens）。
const imageMessageTokens = 384

func messageTokens(messages []openAICompatibleMessage) int {
	total := 0
	for _, item := range messages {
		total += estimateTextTokens(item.Role)
		total += estimateTextTokens(item.Content)
		if len(item.ContentParts) > 0 {
			total += imageMessageTokens
		}
	}
	return total
}

func pickMessages(input aiExecuteInput) []openAICompatibleMessage {
	var messages []openAICompatibleMessage
	if len(input.Messages) > 0 {
		items := make([]openAICompatibleMessage, 0, len(input.Messages))
		for _, item := range input.Messages {
			role := strings.TrimSpace(item.Role)
			if role == "" {
				role = "user"
			}
			items = append(items, openAICompatibleMessage{
				Role:    role,
				Content: strings.TrimSpace(item.Content),
			})
		}
		messages = items
	} else {
		messages = []openAICompatibleMessage{{
			Role:    "user",
			Content: strings.TrimSpace(input.Prompt),
		}}
	}
	// 多模态：input.ImageBase64 非空时，把图片并入第一条 user 消息的 content 数组（与文本共存）。
	if img := strings.TrimSpace(input.ImageBase64); img != "" {
		if !strings.HasPrefix(img, "data:") {
			img = "data:image/png;base64," + img
		}
		for i := range messages {
			if messages[i].Role == "user" {
				parts := make([]openAIContentPart, 0, 2)
				if text := strings.TrimSpace(messages[i].Content); text != "" {
					parts = append(parts, openAIContentPart{Type: "text", Text: text})
				}
				parts = append(parts, openAIContentPart{Type: "image_url", ImageURL: &openAIImageURL{URL: img}})
				messages[i].Content = ""
				messages[i].ContentParts = parts
				break
			}
		}
	}
	return messages
}

func (c *aiRelayClient) executeWithProviderConfig(ctx context.Context, input aiExecuteInput, preset aiModelPresetItem, model aiModelConfigItem, providerConfig aiProviderRuntimeConfig) (*aiRelayProviderResult, error) {
	messages := pickMessages(input)
	if len(messages) == 0 || (strings.TrimSpace(messages[0].Content) == "" && len(messages[0].ContentParts) == 0) {
		return nil, errors.New("prompt or messages is required")
	}

	// 模型版本解析优先级：
	// 1. input.ForceModelName（调用方指定，最高优先，用于灵活入库等特定业务指定快速模型）
	// 2. providerConfig.DefaultModelName（API Key 级覆盖，/ai/api-key 页设置）
	// 3. model.ModelName（ai_model_presets + ai_model_configs 解出的原始 model）
	effectiveModel := strings.TrimSpace(input.ForceModelName)
	if effectiveModel == "" {
		effectiveModel = strings.TrimSpace(providerConfig.DefaultModelName)
	}
	if effectiveModel == "" {
		effectiveModel = model.ModelName
	}

	reqBody := openAICompatibleRequest{
		Model:       effectiveModel,
		Messages:    messages,
		Temperature: parseFloatLoose(preset.Temperature),
		MaxTokens:   preset.MaxTokens,
		Stream:      false,
	}
	// 调用方可覆盖 max_tokens（如灵活入库需更大输出空间避免 JSON 截断）
	if input.MaxTokens > 0 {
		reqBody.MaxTokens = input.MaxTokens
	}
	if strings.TrimSpace(input.ResponseFormat) == "json_object" {
		reqBody.ResponseFormat = &openAICompatibleResponseFormat{Type: "json_object"}
	}
	if input.DisableThinking {
		reqBody.Thinking = &openAICompatibleThinking{Type: "disabled"}
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, providerConfig.BaseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+providerConfig.APIKey)
	for key, value := range providerConfig.Headers {
		request.Header.Set(key, value)
	}

	clientTimeout := providerConfig.Timeout
	if presetTimeout := time.Duration(preset.TimeoutMS) * time.Millisecond; presetTimeout > clientTimeout {
		clientTimeout = presetTimeout
	}
	httpClient := &http.Client{Timeout: clientTimeout}
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, &aiRelayProviderCallError{
			StatusCode: 0,
			Message:    err.Error(),
			Retryable:  true,
		}
	}
	defer response.Body.Close()

	responseBytes, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	var providerResp openAICompatibleResponse
	if err := json.Unmarshal(responseBytes, &providerResp); err != nil {
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    fmt.Sprintf("invalid provider response: %v", err),
			Retryable:  response.StatusCode >= http.StatusInternalServerError,
		}
	}
	if response.StatusCode >= 400 {
		if providerResp.Error != nil && strings.TrimSpace(providerResp.Error.Message) != "" {
			return nil, &aiRelayProviderCallError{
				StatusCode: response.StatusCode,
				Message:    providerResp.Error.Message,
				Retryable:  shouldRetryWithNextAPIKey(response.StatusCode, providerResp.Error.Message),
			}
		}
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    fmt.Sprintf("provider request failed: %s", response.Status),
			Retryable:  shouldRetryWithNextAPIKey(response.StatusCode, response.Status),
		}
	}
	if len(providerResp.Choices) == 0 {
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    "provider response has no choices",
			Retryable:  false,
		}
	}

	choice := providerResp.Choices[0]
	outputText := strings.TrimSpace(choice.Message.Content)
	reasoningText := strings.TrimSpace(choice.Message.ReasoningContent)
	if outputText == "" {
		outputText = reasoningText
	}
	if outputText == "" {
		outputText = strings.TrimSpace(choice.Text)
	}
	promptTokens := providerResp.Usage.PromptTokens
	completionTokens := providerResp.Usage.CompletionTokens
	totalTokens := providerResp.Usage.TotalTokens
	if promptTokens == 0 && completionTokens == 0 && totalTokens == 0 {
		promptTokens = messageTokens(messages)
		completionTokens = estimateTextTokens(outputText)
		totalTokens = promptTokens + completionTokens
	}

	inputPrice := parseFloatLoose(model.InputUnitPrice)
	outputPrice := parseFloatLoose(model.OutputUnitPrice)
	estimatedCost := (float64(promptTokens) * inputPrice / 1000.0) + (float64(completionTokens) * outputPrice / 1000.0)

	outputPayload := map[string]interface{}{
		"text":          outputText,
		"providerModel": fallbackText(strings.TrimSpace(providerResp.Model), effectiveModel),
		"providerCode":  providerConfig.ProviderCode,
		"providerKey":   fallbackText(providerConfig.KeyName, providerConfig.Source),
	}
	if reasoningText != "" {
		outputPayload["reasoningText"] = reasoningText
	}
	return &aiRelayProviderResult{
		OutputPayload: outputPayload,
		ModelName:     fallbackText(strings.TrimSpace(providerResp.Model), effectiveModel),
		Usage: aiProviderUsage{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      totalTokens,
			EstimatedCost:    estimatedCost,
		},
	}, nil
}

func mustJSONText(payload interface{}) string {
	bytes, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(bytes)
}

func normalizeAIExecutePayload(payload *aiExecuteInput) error {
	if strings.TrimSpace(payload.Prompt) == "" && len(payload.Messages) == 0 {
		return &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "prompt or messages is required"}
	}
	if payload.Stream {
		return &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "stream mode is not enabled in current MVP"}
	}
	payload.BizModule = normalizeBizModule(payload.BizModule)
	payload.ClientType = normalizeClientType(payload.ClientType)
	payload.ModelPreset = fallbackText(strings.TrimSpace(payload.ModelPreset), "chat_fast")
	if strings.TrimSpace(payload.RequestID) == "" {
		token, err := randomToken(10)
		if err != nil {
			return &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to create request id"}
		}
		payload.RequestID = "req_" + token
	}
	return nil
}

func (a *app) executeMerchantAIPreset(ctx context.Context, user *merchantUser, payload aiExecuteInput) (*aiExecutionOutcome, error) {
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return nil, err
	}
	quota, err := a.checkAIQuota(user, payload.BizModule)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to check quota"}
	}
	if quota != nil && !quota.Allowed {
		// 商家侧采用包月模式，超阈值只做平台内部风控，不中断已授权的 AI 请求。
		log.Printf("ai soft quota exceeded: merchant=%s user=%s rule=%s message=%s", user.MerchantID, user.ID, quota.Rule, quota.Message)
	}

	preset, err := a.findAIModelPresetByCode(payload.ModelPreset)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "model preset not found"}
		}
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to load model preset"}
	}
	if !preset.IsActive {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "model preset is disabled"}
	}

	accessResult, err := a.checkAIPresetAccess(user, preset.PresetCode)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to check ai preset access"}
	}
	if accessResult != nil && !accessResult.Allowed {
		return nil, &aiExecutionError{Status: http.StatusForbidden, Code: 40013, Message: accessResult.Message}
	}

	model, err := a.findAIModelConfigByName(preset.DefaultModelName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "default model not found"}
		}
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to load model config"}
	}
	if !model.IsActive {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "default model is disabled"}
	}

	candidateModels := []aiModelConfigItem{*model}
	if fallbackModelName := strings.TrimSpace(preset.FallbackModelName); fallbackModelName != "" && fallbackModelName != model.ModelName {
		fallbackModel, fallbackErr := a.findAIModelConfigByName(fallbackModelName)
		if fallbackErr == nil && fallbackModel.IsActive {
			candidateModels = append(candidateModels, *fallbackModel)
		}
	}
	if quota != nil {
		if recommendedModelName := strings.TrimSpace(quota.RecommendedModelName); recommendedModelName != "" {
			if recommendedModel, recommendedErr := a.findAIModelConfigByName(recommendedModelName); recommendedErr == nil && recommendedModel.IsActive {
				candidateModels = prependModelCandidate(candidateModels, *recommendedModel)
			}
		}
		if quota.DelayMS > 0 {
			delay := time.Duration(quota.DelayMS) * time.Millisecond
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, &aiExecutionError{Status: http.StatusGatewayTimeout, Code: 50024, Message: "ai request cancelled during risk delay"}
			case <-timer.C:
			}
		}
	}

	requestRecord := aiRequestDetail{
		RequestID:     payload.RequestID,
		ClientType:    payload.ClientType,
		UserID:        user.ID,
		MerchantID:    user.MerchantID,
		ShopID:        strings.TrimSpace(payload.ShopID),
		BizModule:     payload.BizModule,
		BizID:         strings.TrimSpace(payload.BizID),
		WorkflowID:    strings.TrimSpace(payload.WorkflowID),
		WorkflowRunID: strings.TrimSpace(payload.WorkflowRunID),
		NodeID:        strings.TrimSpace(payload.NodeID),
		ModelPreset:   preset.PresetCode,
		ModelName:     model.ModelName,
		Status:        "running",
		Stream:        false,
	}
	if err := a.createAIRequest(requestRecord); err != nil {
		log.Printf("[ai-relay] failed to persist ai request requestId=%s workflowRunId=%s nodeId=%s err=%v", requestRecord.RequestID, requestRecord.WorkflowRunID, requestRecord.NodeID, err)
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: fmt.Sprintf("failed to persist ai request: %v", err)}
	}

	startedAt := time.Now()
	execCtx, cancel := context.WithTimeout(ctx, time.Duration(preset.TimeoutMS)*time.Millisecond)
	defer cancel()

	var (
		result       *aiRelayProviderResult
		execErr      error
		usedModel    aiModelConfigItem
		lastErrMsg   string
		usedProvider aiProviderRuntimeConfig
	)
	for _, candidate := range candidateModels {
		var (
			providerConfigs []aiProviderRuntimeConfig
			configErr       error
		)
		if boundID := strings.TrimSpace(payload.ForceAPIKeyID); boundID != "" {
			boundConfig, boundErr := a.resolveProviderConfigByAPIKeyID(boundID)
			if boundErr != nil {
				lastErrMsg = boundErr.Error()
				execErr = boundErr
				break
			}
			if strings.TrimSpace(boundConfig.ProviderCode) != "" && !strings.EqualFold(strings.TrimSpace(boundConfig.ProviderCode), candidate.ProviderCode) {
				// 绑定的 key 供应商与当前候选模型不一致：跳过这个候选，继续看下一个候选
				continue
			}
			providerConfigs = []aiProviderRuntimeConfig{*boundConfig}
		} else {
			providerConfigs, configErr = a.resolveProviderConfigs(candidate.ProviderCode)
			if configErr != nil {
				lastErrMsg = configErr.Error()
				execErr = configErr
				continue
			}
		}
		for _, providerConfig := range providerConfigs {
			relayResult, relayErr := a.aiRelay.executeWithProviderConfig(execCtx, payload, *preset, candidate, providerConfig)
			if relayErr == nil {
				if strings.TrimSpace(providerConfig.KeyID) != "" {
					_ = a.markAIProviderAPIKeySuccess(providerConfig.KeyID)
				}
				result = relayResult
				usedModel = candidate
				usedProvider = providerConfig
				execErr = nil
				lastErrMsg = ""
				break
			}
			if strings.TrimSpace(providerConfig.KeyID) != "" {
				_ = a.markAIProviderAPIKeyFailure(providerConfig.KeyID, relayErr.Error())
			}
			lastErrMsg = relayErr.Error()
			execErr = relayErr
			if strings.TrimSpace(payload.ForceAPIKeyID) != "" {
				// 工作流绑定的 key：失败时不再切换到其他 key
				break
			}
			callErr := &aiRelayProviderCallError{}
			if errors.As(relayErr, &callErr) && !callErr.Retryable {
				break
			}
		}
		if execErr == nil {
			break
		}
		if strings.TrimSpace(payload.ForceAPIKeyID) != "" {
			// 绑定 key 模式下不切换候选模型
			break
		}
	}
	latencyMS := time.Since(startedAt).Milliseconds()
	if execErr != nil {
		_ = a.finishAIRequest(payload.RequestID, "failed", "", lastErrMsg, latencyMS, "{}")
		return nil, &aiExecutionError{Status: http.StatusBadGateway, Code: 50021, Message: lastErrMsg}
	}

	requestRecord.Status = "succeeded"
	requestRecord.ModelName = result.ModelName
	requestRecord.OutputPayload = result.OutputPayload
	if usedProvider.KeyName != "" {
		requestRecord.OutputPayload["providerKey"] = usedProvider.KeyName
	}
	requestRecord.LatencyMS = latencyMS
	requestRecord.PromptTokens = result.Usage.PromptTokens
	requestRecord.CompletionTokens = result.Usage.CompletionTokens
	requestRecord.TotalTokens = result.Usage.TotalTokens
	requestRecord.EstimatedCost = formatFloatPrice(result.Usage.EstimatedCost)
	if err := a.finishAIRequest(payload.RequestID, "succeeded", result.ModelName, "", latencyMS, mustJSONText(result.OutputPayload)); err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to finalize ai request"}
	}
	if err := a.createAIUsage(payload.RequestID, result.Usage, usedModel); err != nil {
		log.Printf("create ai usage failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.createAIBillingLedger(requestRecord, result.Usage, usedModel); err != nil {
		log.Printf("create ai billing ledger failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.applyRuntimeQuotaUsage(user, requestRecord, result.Usage); err != nil {
		log.Printf("apply runtime quota usage failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.createRuntimeBudgetAlertsForRequest(requestRecord); err != nil {
		log.Printf("create runtime budget alerts failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.upsertAIUsageDailyStat(requestRecord, result.Usage); err != nil {
		log.Printf("upsert ai usage daily stat failed: request=%s err=%v", payload.RequestID, err)
	}

	return &aiExecutionOutcome{
		RequestID:     payload.RequestID,
		ModelPreset:   preset.PresetCode,
		UsedModel:     usedModel,
		Result:        result,
		LatencyMS:     latencyMS,
		FinalStatus:   "succeeded",
		OutputPayload: result.OutputPayload,
	}, nil
}

func (a *app) handleAIExecute(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload aiExecuteInput
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := normalizeAIExecutePayload(&payload); err != nil {
		apiErr, ok := err.(*aiExecutionError)
		if ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	outcome, err := a.executeMerchantAIPreset(r.Context(), user, payload)
	if err != nil {
		apiErr, ok := err.(*aiExecutionError)
		if ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}

	resp := aiExecuteResult{
		RequestID:        outcome.RequestID,
		Status:           outcome.FinalStatus,
		OutputPayload:    outcome.Result.OutputPayload,
		ModelName:        outcome.Result.ModelName,
		PromptTokens:     outcome.Result.Usage.PromptTokens,
		CompletionTokens: outcome.Result.Usage.CompletionTokens,
		TotalTokens:      outcome.Result.Usage.TotalTokens,
		EstimatedCost:    formatFloatPrice(outcome.Result.Usage.EstimatedCost),
		LatencyMS:        outcome.LatencyMS,
	}
	// 用户侧不返回 token/cost；仅保留执行结果摘要
	redactMerchantAIUsage(&resp)
	writeSuccess(w, resp)
}

func (a *app) handleAIRequestRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	requestID := strings.TrimPrefix(r.URL.Path, "/api/ai/requests/")
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || strings.Contains(requestID, "/") {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	item, err := a.getAIRequestDetail(requestID, user.MerchantID, false)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai request not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load ai request", 50001)
		return
	}
	// 用户侧不返回 token/cost；仅保留执行状态与结果摘要
	redactMerchantAIUsage(item)
	writeSuccess(w, item)
}

func (a *app) handleMerchantAIUsageMe(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 用户侧不再展示用量/成本汇总；仅返回请求条数（脱敏后）
	rows, err := a.listMerchantAIUsage(user, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai usage", 50001)
		return
	}
	totalRequests := 0
	for i := range rows {
		totalRequests += rows[i].RequestCount
		redactMerchantAIUsage(&rows[i])
	}
	writeSuccess(w, map[string]interface{}{
		"merchantId":   user.MerchantID,
		"shopId":       strings.TrimSpace(shopID),
		"requestCount": totalRequests,
		"note":         merchantAIUsageDisabledNote,
		"dailyRows":    rows,
	})
}

func (a *app) handleMerchantAIUsageMerchant(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	a.handleMerchantAIUsageMe(w, r, user)
}

func (a *app) handleAdminAIRequestList(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("pageSize"))
	timeFrom, _ := parseAdminFlexibleTime(q.Get("timeFrom"))
	timeTo, _ := parseAdminFlexibleTime(q.Get("timeTo"))
	filter := aiRequestListFilter{
		Keyword:   q.Get("keyword"),
		Status:    q.Get("status"),
		BizModule: q.Get("bizModule"),
		Client:    q.Get("client"),
		UserID:    q.Get("userId"),
		ModelName: q.Get("modelName"),
		TimeFrom:  timeFrom,
		TimeTo:    timeTo,
		Page:      page,
		PageSize:  pageSize,
	}
	resp, err := a.listAdminAIRequests(filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai requests", 50001)
		return
	}
	writeSuccess(w, resp)
}

func (a *app) handleAdminAIRequestDetail(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	requestID := strings.TrimSpace(r.URL.Query().Get("requestId"))
	if requestID == "" {
		writeError(w, http.StatusBadRequest, "requestId is required", 40002)
		return
	}
	item, err := a.getAdminAIRequestDetail(requestID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai request not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load ai request detail", 50001)
		return
	}
	writeSuccess(w, item)
}

// handleAdminAIUserUsage 返回某用户按 AI 模型聚合的调用次数与 Token 用量（用于用户管理页 AI 用量抽屉）。
func (a *app) handleAdminAIUserUsage(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	if userID == "" {
		writeError(w, http.StatusBadRequest, "userId is required", 40002)
		return
	}
	items, err := a.listAdminAIUserUsage(userID)
	if err != nil {
		log.Printf("[admin_ai_user_usage] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "failed to load ai user usage", 50001)
		return
	}
	var requestSum, tokenSum int64
	for _, item := range items {
		requestSum += int64(item.RequestCount)
		tokenSum += item.TotalTokens
	}
	// 今日/本月汇总：与额度校验、用户列表「今日 Token」同口径（ai_usage_daily_stats，北京时间自然日）
	today, month, err := a.listAdminAIUserUsageWindow(userID)
	if err != nil {
		log.Printf("[admin_ai_user_usage] 今日/本月汇总查询失败：%v", err)
	}
	writeSuccess(w, map[string]interface{}{
		"rows":           items,
		"requestSum":     requestSum,
		"tokenSum":       tokenSum,
		"todayRequests":  today.Requests,
		"todayTokens":    today.Tokens,
		"monthRequests":  month.Requests,
		"monthTokens":    month.Tokens,
	})
}

// parseAdminFlexibleTime 支持 RFC3339 / "YYYY-MM-DD HH:MM:SS" / 时间戳秒数；空字符串返回零值。
func parseAdminFlexibleTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if ts, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return time.Unix(ts, 0).UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, nil
}

func (a *app) handleAdminAIUsageStatistics(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	stats, err := a.listAdminAIUsageStatistics(strings.TrimSpace(r.URL.Query().Get("shopId")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai usage statistics", 50001)
		return
	}
	writeSuccess(w, stats)
}

// handleAdminAIClearUsageStatistics 清空 ai_usage_daily_stats 中的累计用量统计。
// 可选 shopId 仅清空指定店铺；不传则清空全量用量（用于演示环境/重置）。
// 注意：这是不可逆操作，仅清理统计汇总行，不影响 ai_requests / ai_request_usage 原始请求记录。
func (a *app) handleAdminAIClearUsageStatistics(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ShopID  string `json:"shopId"`
		Confirm string `json:"confirm"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.Confirm) != "CLEAR" {
		writeError(w, http.StatusBadRequest, "请在 confirm 字段输入 CLEAR 以确认清空", 40002)
		return
	}

	shopID := strings.TrimSpace(payload.ShopID)
	args := make([]interface{}, 0)
	query := `DELETE FROM ai_usage_daily_stats`
	if shopID != "" {
		query += ` WHERE shop_id = ?`
		args = append(args, shopID)
	}
	result, err := a.db.Exec(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to clear usage statistics", 50001)
		return
	}
	affected, _ := result.RowsAffected()

	scope := "all"
	if shopID != "" {
		scope = "shop:" + shopID
	}
	a.recordAdminAuditLog(r, user, "ai.usage.clear", "ai_usage_daily_stats", scope,
		"清空 AI 用量统计",
		auditDetailMap("shopId", shopID, "rowsDeleted", affected))

	writeSuccess(w, map[string]interface{}{
		"rowsDeleted": affected,
		"shopId":      shopID,
		"scope":       scope,
		"note":        fmt.Sprintf("已清空 %d 行用量统计（%s）；原始请求日志 ai_requests / ai_request_usage 未受影响。", affected, scope),
	})
}

func (a *app) handleAdminAIProviderRuntime(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listAIProviderRuntimeStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai provider runtime", 50001)
		return
	}
	readyCount := 0
	for _, item := range rows {
		if item.Ready {
			readyCount++
		}
	}
	writeSuccess(w, map[string]interface{}{
		"rows":        rows,
		"readyCount":  readyCount,
		"totalCount":  len(rows),
		"serverReady": readyCount > 0,
	})
}

func riskPolicyFieldLabel(field string) string {
	switch field {
	case "policyCode":
		return "策略编码"
	case "tokenSoftLimit":
		return "Token 预警阈值"
	case "tokenCriticalLimit":
		return "Token 严重阈值"
	case "monthlyCostSoftLimit":
		return "成本预警阈值"
	case "monthlyCostCriticalLimit":
		return "成本严重阈值"
	case "riskDelayMs":
		return "风险延迟毫秒"
	case "lowCostModelName":
		return "低成本模型"
	default:
		return field
	}
}

func riskPolicyFieldValue(detail map[string]interface{}, field string) string {
	if detail == nil {
		return ""
	}
	value, ok := detail[field]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func buildRiskPolicyHistoryRows(rows []adminAuditLogItem) []map[string]interface{} {
	fields := []string{"policyCode", "tokenSoftLimit", "tokenCriticalLimit", "monthlyCostSoftLimit", "monthlyCostCriticalLimit", "riskDelayMs", "lowCostModelName"}
	items := make([]map[string]interface{}, 0, len(rows))
	for index, row := range rows {
		var previousDetail map[string]interface{}
		if index+1 < len(rows) {
			previousDetail = rows[index+1].Detail
		}
		changes := make([]map[string]string, 0)
		for _, field := range fields {
			after := riskPolicyFieldValue(row.Detail, field)
			before := riskPolicyFieldValue(previousDetail, field)
			if before == after && after != "" {
				continue
			}
			if before == "" && after == "" {
				continue
			}
			changes = append(changes, map[string]string{
				"field":  field,
				"label":  riskPolicyFieldLabel(field),
				"before": before,
				"after":  after,
			})
		}
		items = append(items, map[string]interface{}{
			"id":            row.ID,
			"actorUserId":   row.ActorUserID,
			"actorUsername": row.ActorUsername,
			"actorRole":     row.ActorRole,
			"action":        row.Action,
			"targetType":    row.TargetType,
			"targetId":      row.TargetID,
			"summary":       row.Summary,
			"ipAddress":     row.IPAddress,
			"userAgent":     row.UserAgent,
			"createdAt":     row.CreatedAt,
			"detail":        row.Detail,
			"changes":       changes,
		})
	}
	return items
}

func (a *app) handleAdminAIRiskPolicy(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		policy, err := a.getActiveAIPlatformRiskPolicy()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai risk policy", 50001)
			return
		}
		models, err := a.listAIModelConfigs()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai models", 50001)
			return
		}
		stats, err := a.listAdminAIUsageStatistics("")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai usage statistics", 50001)
			return
		}
		historyRows, err := a.listAdminAuditLogsByTarget("ai.risk_policy.update", "", "ai_platform_risk_policy", "", 20)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai risk policy history", 50001)
			return
		}
		availableModels := make([]map[string]string, 0)
		for _, item := range models {
			if !item.IsActive {
				continue
			}
			availableModels = append(availableModels, map[string]string{
				"modelName":    item.ModelName,
				"displayName":  item.DisplayName,
				"providerCode": item.ProviderCode,
			})
		}
		writeSuccess(w, map[string]interface{}{
			"policy":          policy,
			"availableModels": availableModels,
			"currentDecision": stats.RiskDecision,
			"runtimeSummary":  stats.RuntimeSummary,
			"usageSnapshot": map[string]interface{}{
				"todayRequestCount":   stats.TodayRequestCount,
				"todayTokens":         stats.TodayTokens,
				"todayCost":           stats.TodayCost,
				"monthlyRequestCount": stats.MonthlyRequestCount,
				"monthlyTokens":       stats.MonthlyTokens,
				"monthlyCost":         stats.MonthlyCost,
			},
			"historyPreview": buildRiskPolicyHistoryRows(historyRows),
			"filterOptions": map[string]interface{}{
				"decisionLevels":      []string{"normal", "warn", "critical"},
				"actions":             []string{"allow", "switch_model", "switch_model_delay"},
				"historyLimitOptions": []int{20, 50, 100, 200},
			},
		})
	case http.MethodPost:
		var payload aiPlatformRiskPolicyItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload = normalizeAIPlatformRiskPolicyPayload(payload)
		if payload.TokenSoftLimit < 0 || payload.TokenCriticalLimit < 0 || payload.RiskDelayMS < 0 {
			writeError(w, http.StatusBadRequest, "risk policy numeric fields must be >= 0", 40002)
			return
		}
		if payload.TokenCriticalLimit > 0 && payload.TokenSoftLimit > 0 && payload.TokenCriticalLimit < payload.TokenSoftLimit {
			writeError(w, http.StatusBadRequest, "tokenCriticalLimit must be >= tokenSoftLimit", 40002)
			return
		}
		softCost := parseFloatLoose(payload.MonthlyCostSoftLimit)
		criticalCost := parseFloatLoose(payload.MonthlyCostCriticalLimit)
		if softCost < 0 || criticalCost < 0 {
			writeError(w, http.StatusBadRequest, "monthly cost limits must be >= 0", 40002)
			return
		}
		if criticalCost > 0 && softCost > 0 && criticalCost < softCost {
			writeError(w, http.StatusBadRequest, "monthlyCostCriticalLimit must be >= monthlyCostSoftLimit", 40002)
			return
		}
		if payload.LowCostModelName != "" {
			model, err := a.findAIModelConfigByName(payload.LowCostModelName)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					writeError(w, http.StatusBadRequest, "lowCostModelName not found", 40002)
					return
				}
				writeError(w, http.StatusInternalServerError, "failed to validate low cost model", 50001)
				return
			}
			if !model.IsActive {
				writeError(w, http.StatusBadRequest, "lowCostModelName is disabled", 40002)
				return
			}
		}
		item, err := a.upsertAIPlatformRiskPolicy(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save ai risk policy", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "ai.risk_policy.update", "ai_platform_risk_policy", item.ID, "更新平台 AI 风控策略",
			auditDetailMap("policyCode", item.PolicyCode, "tokenSoftLimit", item.TokenSoftLimit, "tokenCriticalLimit", item.TokenCriticalLimit,
				"monthlyCostSoftLimit", item.MonthlyCostSoftLimit, "monthlyCostCriticalLimit", item.MonthlyCostCriticalLimit,
				"riskDelayMs", item.RiskDelayMS, "lowCostModelName", item.LowCostModelName))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminAIRiskPolicyHistory(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	actorUserID := strings.TrimSpace(r.URL.Query().Get("actorUserId"))
	actorKeyword := strings.TrimSpace(r.URL.Query().Get("actorKeyword"))
	targetID := strings.TrimSpace(r.URL.Query().Get("targetId"))
	page := 1
	pageSize := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("pageSize")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			pageSize = parsed
		}
	}
	startAt := strings.TrimSpace(r.URL.Query().Get("startAt"))
	if len(startAt) == len("2006-01-02") {
		startAt += " 00:00:00"
	}
	endAt := strings.TrimSpace(r.URL.Query().Get("endAt"))
	if len(endAt) == len("2006-01-02") {
		endAt += " 23:59:59"
	}
	rows, total, err := a.listAdminAuditLogsByTargetPaged("ai.risk_policy.update", actorUserID, actorKeyword, "ai_platform_risk_policy", targetID, startAt, endAt, page, pageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ai risk policy history", 50001)
		return
	}
	pageCount := 0
	if total > 0 {
		pageCount = (total + pageSize - 1) / pageSize
	}
	writeSuccess(w, map[string]interface{}{
		"rows": buildRiskPolicyHistoryRows(rows),
		"pagination": map[string]int{
			"page":      page,
			"pageSize":  pageSize,
			"total":     total,
			"pageCount": pageCount,
		},
		"filterOptions": map[string]interface{}{
			"actions":         []string{"ai.risk_policy.update"},
			"pageSizeOptions": []int{20, 50, 100, 200},
			"datePresetHints": []string{"today", "last7days", "last30days"},
		},
	})
}

func normalizeAIProviderAPIKeyPayload(payload aiProviderAPIKeyPayload) aiProviderAPIKeyPayload {
	payload.ProviderCode = strings.TrimSpace(payload.ProviderCode)
	payload.KeyName = strings.TrimSpace(payload.KeyName)
	payload.APIKey = strings.TrimSpace(payload.APIKey)
	payload.BaseURL = strings.TrimSpace(payload.BaseURL)
	payload.Notes = strings.TrimSpace(payload.Notes)
	if payload.Priority <= 0 {
		payload.Priority = 100
	}
	return payload
}

func collectAIProviderOptions(models []aiModelConfigItem, keys []aiProviderAPIKeyItem) []string {
	known := map[string]bool{
		"deepseek":          true,
		"minimax":           true,
		"siliconflow":       true,
		"openrouter":        true,
		"openai":            true,
		"openai_compatible": true,
	}
	for _, item := range models {
		if code := strings.TrimSpace(item.ProviderCode); code != "" {
			known[code] = true
		}
	}
	for _, item := range keys {
		if code := strings.TrimSpace(item.ProviderCode); code != "" {
			known[code] = true
		}
	}
	options := make([]string, 0, len(known))
	for code := range known {
		options = append(options, code)
	}
	sort.Strings(options)
	return options
}

func (a *app) handleAdminAIProviderAPIKeys(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		providerCode := strings.TrimSpace(r.URL.Query().Get("providerCode"))
		var activeFilter *bool
		if raw := strings.TrimSpace(r.URL.Query().Get("isActive")); raw != "" {
			value := raw == "true" || raw == "1"
			activeFilter = &value
		}
		rows, err := a.listAIProviderAPIKeys(providerCode, activeFilter)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai provider api keys", 50001)
			return
		}
		models, err := a.listAIModelConfigs()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai model configs", 50001)
			return
		}
		activeCount := 0
		backupCount := 0
		providerSet := map[string]bool{}
		for _, item := range rows {
			if item.IsActive {
				activeCount++
			}
			if item.IsBackup {
				backupCount++
			}
			if item.ProviderCode != "" {
				providerSet[item.ProviderCode] = true
			}
		}
		writeSuccess(w, map[string]interface{}{
			"rows":             rows,
			"providerOptions":  collectAIProviderOptions(models, rows),
			"activeCount":      activeCount,
			"backupCount":      backupCount,
			"providerCount":    len(providerSet),
			"failureKeyCount":  len(filterProviderAPIKeysWithFailures(rows)),
			"envFallbackNotes": "当数据库未配置可用 Key 时，系统仍会回退环境变量默认 Key。",
		})
	case http.MethodPost:
		var payload aiProviderAPIKeyPayload
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload = normalizeAIProviderAPIKeyPayload(payload)
		if payload.ProviderCode == "" || payload.KeyName == "" || payload.APIKey == "" {
			writeError(w, http.StatusBadRequest, "providerCode, keyName and apiKey are required", 40002)
			return
		}
		item, err := a.createAIProviderAPIKey(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create ai provider api key", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "ai.provider_api_key.create", "ai_provider_api_key", item.ID, "创建 AI Provider API Key",
			auditDetailMap("providerCode", item.ProviderCode, "keyName", item.KeyName, "priority", item.Priority, "isBackup", item.IsBackup))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func filterProviderAPIKeysWithFailures(rows []aiProviderAPIKeyItem) []aiProviderAPIKeyItem {
	items := make([]aiProviderAPIKeyItem, 0)
	for _, item := range rows {
		if item.ConsecutiveFailures > 0 || strings.TrimSpace(item.LastError) != "" {
			items = append(items, item)
		}
	}
	return items
}

func (a *app) handleAdminAIProviderAPIKeyRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/ai/api-keys/")
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	var payload aiProviderAPIKeyPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload = normalizeAIProviderAPIKeyPayload(payload)
	if payload.ProviderCode == "" || payload.KeyName == "" {
		writeError(w, http.StatusBadRequest, "providerCode and keyName are required", 40002)
		return
	}
	item, err := a.updateAIProviderAPIKey(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai provider api key not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update ai provider api key", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "ai.provider_api_key.update", "ai_provider_api_key", item.ID, "更新 AI Provider API Key",
		auditDetailMap("providerCode", item.ProviderCode, "keyName", item.KeyName, "priority", item.Priority, "isBackup", item.IsBackup, "isActive", item.IsActive))
	writeSuccess(w, item)
}

type aiProviderAPIKeyTestPayload struct {
	KeyID        string `json:"keyId"`
	ProviderCode string `json:"providerCode"`
	APIKey       string `json:"apiKey"`
	BaseURL      string `json:"baseUrl"`
	ModelName    string `json:"modelName"`
	Prompt       string `json:"prompt"`
}

type aiProviderAPIKeyTestResult struct {
	Success      bool   `json:"success"`
	ProviderCode string `json:"providerCode"`
	ModelName    string `json:"modelName"`
	BaseURL      string `json:"baseUrl"`
	StatusCode   int    `json:"statusCode"`
	LatencyMS    int64  `json:"latencyMs"`
	OutputText   string `json:"outputText,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	ErrorCode    int    `json:"errorCode,omitempty"`
}

// handleAdminAITestAPIKey 验证一把 API Key 是否可用：
// - 通过 keyId 验证已保存的 Key（不要求前端重新输入明文）；
// - 通过 providerCode + apiKey 验证表单中尚未保存的 Key。
// 不写库、不更新 lastUsed/lastFailed；只发送一次最小 chat/completions 请求并返回结果。
func (a *app) handleAdminAITestAPIKey(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload aiProviderAPIKeyTestPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.KeyID = strings.TrimSpace(payload.KeyID)
	payload.ProviderCode = strings.TrimSpace(payload.ProviderCode)
	payload.APIKey = strings.TrimSpace(payload.APIKey)
	payload.BaseURL = strings.TrimSpace(payload.BaseURL)
	payload.ModelName = strings.TrimSpace(payload.ModelName)
	payload.Prompt = fallbackText(strings.TrimSpace(payload.Prompt), "ping")

	providerCode := payload.ProviderCode
	baseURL := payload.BaseURL
	apiKey := payload.APIKey
	keyName := ""
	var loadedKeyID string
	storedDefaultModelName := ""

	if payload.KeyID != "" {
		stored, err := a.findAIProviderAPIKeyRuntimeByID(payload.KeyID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "ai provider api key not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load ai provider api key", 50001)
			return
		}
		loadedKeyID = stored.ID
		providerCode = fallbackText(providerCode, stored.ProviderCode)
		baseURL = fallbackText(baseURL, stored.BaseURL)
		apiKey = stored.APIKey
		keyName = stored.KeyName
		storedDefaultModelName = strings.TrimSpace(stored.DefaultModelName)
	}

	if providerCode == "" {
		writeError(w, http.StatusBadRequest, "providerCode is required", 40002)
		return
	}
	if apiKey == "" {
		writeError(w, http.StatusBadRequest, "apiKey is required (provide keyId or apiKey)", 40002)
		return
	}

	modelName := payload.ModelName
	if modelName == "" {
		modelName = fallbackText(storedDefaultModelName, defaultModelForProvider(providerCode))
	}
	if baseURL == "" {
		baseURL = providerDefaultBaseURL(providerCode)
	}

	config, err := a.aiRelay.buildProviderConfig(providerCode, baseURL, apiKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	config.KeyName = fallbackText(keyName, "test-input")
	config.Source = "admin_test"

	result, callErr := a.executeAITestPing(r.Context(), config, modelName, payload.Prompt)
	resp := aiProviderAPIKeyTestResult{
		ProviderCode: providerCode,
		ModelName:    modelName,
		BaseURL:      config.BaseURL,
	}
	if callErr != nil {
		resp.Success = false
		resp.ErrorMessage = callErr.Message
		resp.StatusCode = callErr.StatusCode
		resp.ErrorCode = callErr.StatusCode
		a.recordAdminAuditLog(r, user, "ai.provider_api_key.test", "ai_provider_api_key", fallbackText(loadedKeyID, providerCode),
			"测试 AI Provider API Key",
			auditDetailMap("providerCode", providerCode, "modelName", modelName, "success", false, "error", resp.ErrorMessage))
		writeSuccess(w, resp)
		return
	}
	resp.Success = true
	resp.StatusCode = result.StatusCode
	resp.LatencyMS = result.LatencyMS
	resp.OutputText = result.OutputText
	a.recordAdminAuditLog(r, user, "ai.provider_api_key.test", "ai_provider_api_key", fallbackText(loadedKeyID, providerCode),
		"测试 AI Provider API Key",
		auditDetailMap("providerCode", providerCode, "modelName", modelName, "success", true, "latencyMs", resp.LatencyMS))
	writeSuccess(w, resp)
}

// defaultModelForProvider 给出与 provider 默认对齐的最小测试模型，避免依赖数据库种子
func defaultModelForProvider(providerCode string) string {
	switch strings.ToLower(strings.TrimSpace(providerCode)) {
	case "deepseek":
		return "deepseek-v4-flash"
	case "openai":
		return "gpt-4o-mini"
	case "anthropic", "claude":
		return "claude-3-5-haiku-latest"
	case "moonshot":
		return "moonshot-v1-8k"
	case "zhipu", "glm":
		return "glm-4-flash"
	case "qwen", "tongyi", "dashscope":
		return "qwen-turbo"
	case "doubao":
		return "doubao-lite-32k"
	case "baichuan":
		return "Baichuan4-Turbo"
	default:
		return "deepseek-v4-flash"
	}
}

type aiProviderAPIKeyBalancePayload struct {
	KeyID        string `json:"keyId"`
	ProviderCode string `json:"providerCode"`
	APIKey       string `json:"apiKey"`
	BaseURL      string `json:"baseUrl"`
}

type aiProviderBalanceItem struct {
	Currency       string `json:"currency"`
	TotalBalance   string `json:"totalBalance"`
	GrantedBalance string `json:"grantedBalance"`
	TopUpBalance   string `json:"topUpBalance"`
}

type aiProviderAPIKeyBalanceResult struct {
	Success         bool                    `json:"success"`
	ProviderCode    string                  `json:"providerCode"`
	BaseURL         string                  `json:"baseUrl"`
	IsAvailable     bool                    `json:"isAvailable"`
	StatusCode      int                     `json:"statusCode"`
	LatencyMS       int64                   `json:"latencyMs"`
	Balances        []aiProviderBalanceItem `json:"balances"`
	RawResponse     string                  `json:"rawResponse,omitempty"`
	Endpoint        string                  `json:"endpoint,omitempty"`
	ErrorMessage    string                  `json:"errorMessage,omitempty"`
	SupportNote     string                  `json:"supportNote,omitempty"`
	SupportedByData bool                    `json:"supportedByData"`
}

type aiProviderBalanceRoute struct {
	Method   string
	Path     string
	AuthMode string // bearer / none
	Note     string
}

// aiProviderBalanceRoutes 维护各 provider 余额查询端点。
// 若未命中，下方会走"通过 sendCompletion 调用一次最小 chat 请求估算剩余"兜底。
var aiProviderBalanceRoutes = map[string]aiProviderBalanceRoute{
	"deepseek":    {Method: http.MethodGet, Path: "/user/balance", AuthMode: "bearer", Note: "官方 GET /user/balance，Bearer 鉴权"},
	"siliconflow": {Method: http.MethodGet, Path: "/v1/user/balance", AuthMode: "bearer", Note: "SiliconFlow GET /v1/user/balance"},
	"moonshot":    {Method: http.MethodGet, Path: "/v1/users/me/balance", AuthMode: "bearer", Note: "Moonshot GET /v1/users/me/balance"},
	"qwen":        {Method: http.MethodGet, Path: "/compatible-mode/v1/balance", AuthMode: "bearer", Note: "阿里通义百炼 GET /compatible-mode/v1/balance"},
	"dashscope":   {Method: http.MethodGet, Path: "/compatible-mode/v1/balance", AuthMode: "bearer", Note: "阿里 DashScope GET /compatible-mode/v1/balance"},
	"doubao":      {Method: http.MethodGet, Path: "/api/v3/billing/balance", AuthMode: "bearer", Note: "火山豆包 GET /api/v3/billing/balance"},
	"baichuan":    {Method: http.MethodGet, Path: "/v1/account/balance", AuthMode: "bearer", Note: "百川 GET /v1/account/balance"},
	"openai":      {Method: http.MethodGet, Path: "/v1/dashboard/billing/credit_grants", AuthMode: "bearer", Note: "OpenAI 余额/额度接口（仅部分账号支持）"},
	"anthropic":   {Method: "", Path: "", AuthMode: "", Note: "Anthropic 当前不提供官方余额查询接口"},
}

func (a *app) handleAdminAICheckAPIKeyBalance(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload aiProviderAPIKeyBalancePayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.KeyID = strings.TrimSpace(payload.KeyID)
	payload.ProviderCode = strings.TrimSpace(payload.ProviderCode)
	payload.APIKey = strings.TrimSpace(payload.APIKey)
	payload.BaseURL = strings.TrimSpace(payload.BaseURL)

	providerCode := payload.ProviderCode
	baseURL := payload.BaseURL
	apiKey := payload.APIKey
	loadedKeyID := payload.KeyID
	threshold := float64(0)

	if payload.KeyID != "" {
		stored, err := a.findAIProviderAPIKeyRuntimeByID(payload.KeyID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "ai provider api key not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to load ai provider api key", 50001)
			return
		}
		loadedKeyID = stored.ID
		providerCode = fallbackText(providerCode, stored.ProviderCode)
		baseURL = fallbackText(baseURL, stored.BaseURL)
		apiKey = stored.APIKey
		threshold = a.loadLowBalanceThreshold(stored.ID)
	}

	if providerCode == "" {
		writeError(w, http.StatusBadRequest, "providerCode is required", 40002)
		return
	}
	if apiKey == "" {
		writeError(w, http.StatusBadRequest, "apiKey is required (provide keyId or apiKey)", 40002)
		return
	}
	if baseURL == "" {
		baseURL = providerDefaultBaseURL(providerCode)
	}

	check := a.queryAIProviderAPIKeyBalance(r.Context(), loadedKeyID, "", providerCode, apiKey, baseURL, threshold)
	if loadedKeyID != "" {
		_ = a.persistAIProviderAPIKeyBalance(check, "manual-http")
	}

	resp := aiProviderAPIKeyBalanceResult{
		Success:         check.Success,
		ProviderCode:    check.ProviderCode,
		BaseURL:         check.BaseURL,
		IsAvailable:     check.IsAvailable,
		StatusCode:      check.StatusCode,
		LatencyMS:       check.LatencyMS,
		Balances:        check.Balances,
		SupportedByData: check.Supported,
		Endpoint:        check.Endpoint,
		ErrorMessage:    check.ErrorMessage,
	}
	if resp.Balances == nil {
		resp.Balances = []aiProviderBalanceItem{}
	}
	if !check.Supported {
		resp.SupportNote = check.ErrorMessage
	}

	a.recordAdminAuditLog(r, user, "ai.provider_api_key.balance", "ai_provider_api_key", fallbackText(loadedKeyID, providerCode),
		"查询 AI Provider API Key 余额",
		auditDetailMap("providerCode", providerCode, "success", check.Success, "status", check.Status, "statusCode", check.StatusCode, "error", check.ErrorMessage))
	writeSuccess(w, resp)
}

// handleAdminAIRefreshAllAPIKeyBalances 手动触发一次全量余额刷新（管理端操作）。
func (a *app) handleAdminAIRefreshAllAPIKeyBalances(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	go a.refreshAllAIProviderAPIKeyBalances(context.Background(), "manual-all")
	a.recordAdminAuditLog(r, user, "ai.provider_api_key.balance.refresh_all", "ai_provider_api_key", "all",
		"手动刷新所有 AI Provider API Key 余额",
		auditDetailMap("triggeredBy", fallbackText(user.Username, user.ID)))
	writeSuccess(w, map[string]interface{}{
		"triggered": true,
		"note":      "已启动后台刷新，列表会随下一次查询或下一次整点同步更新。",
	})
}

// loadLowBalanceThreshold 从 DB 读取单条 key 的低余额阈值；失败时返回 0（不影响查询）。
func (a *app) loadLowBalanceThreshold(keyID string) float64 {
	var threshold float64
	if keyID == "" {
		return 0
	}
	if err := a.db.QueryRow(`SELECT low_balance_threshold FROM ai_provider_api_keys WHERE id = ? LIMIT 1`, keyID).Scan(&threshold); err != nil {
		return 0
	}
	return threshold
}

// parseProviderBalance 将不同 provider 的余额响应规整为 aiProviderBalanceItem 列表
func parseProviderBalance(providerCode string, raw []byte) []aiProviderBalanceItem {
	lower := strings.ToLower(strings.TrimSpace(providerCode))
	trim := func(s string) string { return strings.TrimSpace(s) }
	switch lower {
	case "deepseek":
		var payload struct {
			BalanceInfos []struct {
				Currency       string `json:"currency"`
				TotalBalance   string `json:"total_balance"`
				GrantedBalance string `json:"granted_balance"`
				ToppedUpBal    string `json:"topped_up_balance"`
			} `json:"balance_infos"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil
		}
		out := make([]aiProviderBalanceItem, 0, len(payload.BalanceInfos))
		for _, item := range payload.BalanceInfos {
			out = append(out, aiProviderBalanceItem{
				Currency:       trim(item.Currency),
				TotalBalance:   trim(item.TotalBalance),
				GrantedBalance: trim(item.GrantedBalance),
				TopUpBalance:   trim(item.ToppedUpBal),
			})
		}
		return out
	case "siliconflow":
		var payload struct {
			Data struct {
				Balance  string `json:"balance"`
				Currency string `json:"currency"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil
		}
		if payload.Data.Balance == "" {
			return nil
		}
		return []aiProviderBalanceItem{{
			Currency:     trim(payload.Data.Currency),
			TotalBalance: trim(payload.Data.Balance),
		}}
	case "openai":
		var payload struct {
			TotalGrantedUSD float64 `json:"total_granted_usd"`
			TotalUsedUSD    float64 `json:"total_used_usd"`
			TotalRemaining  float64 `json:"total_remaining_usd"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil
		}
		return []aiProviderBalanceItem{{
			Currency:     "USD",
			TotalBalance: trim(fmt.Sprintf("%.4f", payload.TotalRemaining)),
		}}
	default:
		var probe map[string]interface{}
		if err := json.Unmarshal(raw, &probe); err != nil {
			return nil
		}
		var items []aiProviderBalanceItem
		for _, key := range []string{"balance", "total_balance", "totalBalance", "remaining", "credit"} {
			if v, ok := probe[key]; ok {
				switch val := v.(type) {
				case string:
					if val != "" {
						items = append(items, aiProviderBalanceItem{TotalBalance: trim(val)})
					}
				case float64:
					items = append(items, aiProviderBalanceItem{TotalBalance: trim(fmt.Sprintf("%.4f", val))})
				}
			}
		}
		if currency, ok := probe["currency"].(string); ok && currency != "" && len(items) > 0 {
			items[0].Currency = trim(currency)
		}
		return items
	}
}

// parseProviderIsAvailable 提取 provider 给出的"账户是否可用"标识
func parseProviderIsAvailable(providerCode string, raw []byte) bool {
	lower := strings.ToLower(strings.TrimSpace(providerCode))
	switch lower {
	case "deepseek":
		var payload struct {
			IsAvailable bool `json:"is_available"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return false
		}
		return payload.IsAvailable
	default:
		var probe map[string]interface{}
		if err := json.Unmarshal(raw, &probe); err != nil {
			return false
		}
		if v, ok := probe["is_available"]; ok {
			if b, ok := v.(bool); ok {
				return b
			}
		}
		return true
	}
}

func clampString(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

type aiTestPingResult struct {
	StatusCode int
	LatencyMS  int64
	OutputText string
}

func (a *app) executeAITestPing(ctx context.Context, config *aiProviderRuntimeConfig, modelName, prompt string) (*aiTestPingResult, *aiRelayProviderCallError) {
	if config == nil {
		return nil, &aiRelayProviderCallError{StatusCode: 0, Message: "nil provider config", Retryable: false}
	}
	if prompt == "" {
		prompt = "ping"
	}
	bodyBytes, err := json.Marshal(map[string]interface{}{
		"model": modelName,
		"messages": []map[string]string{
			{"role": "system", "content": "You are a connectivity probe. Reply with the single word: ok"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0,
		"max_tokens":  8,
		"stream":      false,
	})
	if err != nil {
		return nil, &aiRelayProviderCallError{StatusCode: 0, Message: err.Error(), Retryable: false}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.BaseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, &aiRelayProviderCallError{StatusCode: 0, Message: err.Error(), Retryable: false}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+config.APIKey)
	for key, value := range config.Headers {
		request.Header.Set(key, value)
	}
	timeout := 15 * time.Second
	if config.Timeout > 0 && config.Timeout < timeout {
		timeout = config.Timeout
	}
	httpClient := &http.Client{Timeout: timeout}
	startedAt := time.Now()
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, &aiRelayProviderCallError{StatusCode: 0, Message: err.Error(), Retryable: true}
	}
	defer response.Body.Close()
	responseBytes, _ := io.ReadAll(response.Body)
	latencyMS := time.Since(startedAt).Milliseconds()
	if response.StatusCode >= 400 {
		msg := response.Status
		var probe struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(responseBytes, &probe) == nil && probe.Error != nil && strings.TrimSpace(probe.Error.Message) != "" {
			msg = probe.Error.Message
		}
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    msg,
			Retryable:  shouldRetryWithNextAPIKey(response.StatusCode, msg),
		}
	}
	var parsed openAICompatibleResponse
	if err := json.Unmarshal(responseBytes, &parsed); err != nil {
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    fmt.Sprintf("invalid provider response: %v", err),
			Retryable:  false,
		}
	}
	output := ""
	if len(parsed.Choices) > 0 {
		output = strings.TrimSpace(parsed.Choices[0].Message.Content)
	}
	return &aiTestPingResult{
		StatusCode: response.StatusCode,
		LatencyMS:  latencyMS,
		OutputText: output,
	}, nil
}

func (a *app) handleAdminAIModels(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAIModelConfigs()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai models", 50001)
			return
		}
		// 可选按 providerCode 过滤；非空则只返回该 provider 的模型
		if providerCode := strings.TrimSpace(r.URL.Query().Get("providerCode")); providerCode != "" {
			filtered := make([]aiModelConfigItem, 0, len(rows))
			for _, item := range rows {
				if item.ProviderCode == providerCode {
					filtered = append(filtered, item)
				}
			}
			rows = filtered
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload aiModelConfigItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if strings.TrimSpace(payload.ProviderCode) == "" || strings.TrimSpace(payload.ModelName) == "" || strings.TrimSpace(payload.DisplayName) == "" {
			writeError(w, http.StatusBadRequest, "providerCode, modelName and displayName are required", 40002)
			return
		}
		payload.ModelName = strings.TrimSpace(payload.ModelName)
		payload.DisplayName = strings.TrimSpace(payload.DisplayName)
		payload.ProviderCode = strings.TrimSpace(payload.ProviderCode)
		payload.InputUnitPrice = fallbackText(strings.TrimSpace(payload.InputUnitPrice), "0")
		payload.OutputUnitPrice = fallbackText(strings.TrimSpace(payload.OutputUnitPrice), "0")
		item, err := a.createAIModelConfig(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create ai model", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "ai.model.create", "ai_model_config", item.ID, "创建 AI 模型配置", auditDetailMap("providerCode", item.ProviderCode, "modelName", item.ModelName))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminAIModelRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/ai/models/")
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	var payload aiModelConfigItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateAIModelConfig(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai model not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update ai model", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "ai.model.update", "ai_model_config", item.ID, "更新 AI 模型配置", auditDetailMap("providerCode", item.ProviderCode, "modelName", item.ModelName, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func (a *app) handleAdminAIPresets(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAIModelPresets()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai presets", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload aiModelPresetItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if strings.TrimSpace(payload.PresetCode) == "" || strings.TrimSpace(payload.PresetName) == "" || strings.TrimSpace(payload.DefaultModelName) == "" {
			writeError(w, http.StatusBadRequest, "presetCode, presetName and defaultModelName are required", 40002)
			return
		}
		payload.PresetCode = strings.TrimSpace(payload.PresetCode)
		payload.PresetName = strings.TrimSpace(payload.PresetName)
		payload.DefaultModelName = strings.TrimSpace(payload.DefaultModelName)
		payload.Temperature = fallbackText(strings.TrimSpace(payload.Temperature), "0.3")
		item, err := a.createAIModelPreset(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create ai preset", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "ai.preset.create", "ai_model_preset", item.ID, "创建 AI 预设", auditDetailMap("presetCode", item.PresetCode, "defaultModelName", item.DefaultModelName))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// ===== 流式 AI 调用（行业数据专用） =====
//
// 以下两个函数为「行业数据流式传输」专用，不复用 executeWithProviderConfig /
// executeMerchantAIPreset 的非流式路径，避免影响其他业务。
// 关键差异：
//   1. HTTP 请求 stream=true，响应体以 SSE 帧逐行解析；
//   2. 双层超时安全阀：streamingTotalTimeout 总时长 + streamingIdleTimeout 空闲看门狗，
//      超时返回 retryable 错误，避免永久卡死导致 ai_requests 永久 running；
//   3. executeMerchantAIPresetStreaming 不应用 preset.TimeoutMS，由调用方决定 ctx 生命周期；
//   4. 通过 onChunk 回调将 delta 片段实时回传，供上层推送 batch_progress 事件。

// openAICompatibleStreamChunk 是 OpenAI 兼容流式响应的单个 chunk。
type openAICompatibleStreamChunk struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int `json:"index"`
		Delta        struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

// 流式调用安全阀：防止供应商异常（长时间不返回数据也不结束连接）导致永久卡死，
// 进而使 ai_requests 记录永久 running、行业数据任务永远无法失败重试。
//   · streamingTotalTimeout：单次流式调用总时长上限（整体兜底，覆盖建连 + 读取全过程）；
//   · streamingIdleTimeout：空闲看门狗，连续 N 分钟未收到任何数据即中断本次调用。
const (
	streamingTotalTimeout = 15 * time.Minute
	streamingIdleTimeout  = 3 * time.Minute
)

// executeWithProviderConfigStreaming 以 stream:true 调用供应商，逐 chunk 回调。
// 内置双层超时安全阀（streamingTotalTimeout 总时长 + streamingIdleTimeout 空闲看门狗），
// 超时后返回 retryable 错误，交由上层换 key / 换模型重试；全部失败则任务标记 failed 可重新生成。
// onChunk 收到每个 delta.content 片段时被调用（用于推送 batch_progress 事件）。
// 返回累计完整文本 + usage + provider 元信息，结构与 executeWithProviderConfig 对齐。
func (c *aiRelayClient) executeWithProviderConfigStreaming(
	ctx context.Context,
	input aiExecuteInput,
	preset aiModelPresetItem,
	model aiModelConfigItem,
	providerConfig aiProviderRuntimeConfig,
	onChunk func(delta string),
) (*aiRelayProviderResult, error) {
	messages := pickMessages(input)
	if len(messages) == 0 || (strings.TrimSpace(messages[0].Content) == "" && len(messages[0].ContentParts) == 0) {
		return nil, errors.New("prompt or messages is required")
	}

	// 模型版本解析优先级同 executeWithProviderConfig
	effectiveModel := strings.TrimSpace(input.ForceModelName)
	if effectiveModel == "" {
		effectiveModel = strings.TrimSpace(providerConfig.DefaultModelName)
	}
	if effectiveModel == "" {
		effectiveModel = model.ModelName
	}

	// 总时长上限：以调用方 ctx 为根派生，超时后取消整个请求（覆盖建连 + 响应读取全过程）
	streamCtx, cancel := context.WithTimeout(ctx, streamingTotalTimeout)
	defer cancel()

	reqBody := openAICompatibleRequest{
		Model:          effectiveModel,
		Messages:       messages,
		Temperature:    parseFloatLoose(preset.Temperature),
		MaxTokens:      preset.MaxTokens,
		Stream:         true, // 流式
	}
	if input.MaxTokens > 0 {
		reqBody.MaxTokens = input.MaxTokens
	}
	if strings.TrimSpace(input.ResponseFormat) == "json_object" {
		reqBody.ResponseFormat = &openAICompatibleResponseFormat{Type: "json_object"}
	}
	if input.DisableThinking {
		reqBody.Thinking = &openAICompatibleThinking{Type: "disabled"}
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(streamCtx, http.MethodPost, providerConfig.BaseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+providerConfig.APIKey)
	request.Header.Set("Accept", "text/event-stream")
	for key, value := range providerConfig.Headers {
		request.Header.Set(key, value)
	}

	// Client 整体超时兜底：与 streamCtx 总时长一致（覆盖建连 + 首字节等待 + 响应读取）
	httpClient := &http.Client{Timeout: streamingTotalTimeout}
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, &aiRelayProviderCallError{
			StatusCode: 0,
			Message:    err.Error(),
			Retryable:  true,
		}
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		// 读取错误响应体（非流式 JSON）
		errBytes, _ := io.ReadAll(response.Body)
		var errResp openAICompatibleResponse
		_ = json.Unmarshal(errBytes, &errResp)
		msg := strings.TrimSpace(response.Status)
		if errResp.Error != nil && strings.TrimSpace(errResp.Error.Message) != "" {
			msg = errResp.Error.Message
		} else if len(errBytes) > 0 {
			msg = strings.TrimSpace(string(errBytes))
		}
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    msg,
			Retryable:  shouldRetryWithNextAPIKey(response.StatusCode, msg),
		}
	}

	// 逐行解析 SSE 帧：形如 `data: {...}` 或 `data: [DONE]`
	var outputText strings.Builder
	var providerModel string
	var promptTokens, completionTokens, totalTokens int
	var hasUsage bool

	scanner := bufio.NewScanner(response.Body)
	// 单行最大提升到 1MB，避免极长 JSON chunk 被截断
	scanner.Buffer(make([]byte, 0, 65536), 1024*1024)

	// 空闲看门狗：连续 streamingIdleTimeout 未收到任何数据 → 取消 streamCtx 中断本次调用
	// （DeepSeek 等供应商极端场景可能长时间不返回数据也不结束连接，导致永久卡死）
	var idleTimedOut atomic.Bool
	idleTimer := time.NewTimer(streamingIdleTimeout)
	defer idleTimer.Stop()
	watchdogDone := make(chan struct{})
	defer close(watchdogDone)
	go func() {
		select {
		case <-idleTimer.C:
			idleTimedOut.Store(true)
			cancel()
		case <-watchdogDone:
		case <-streamCtx.Done():
		}
	}()

	for scanner.Scan() {
		// 取消（总时长超时 / 空闲看门狗 / 调用方取消）时立即停止
		if err := streamCtx.Err(); err != nil {
			if streamCtx.Err() == context.DeadlineExceeded || idleTimedOut.Load() {
				return nil, &aiRelayProviderCallError{StatusCode: 0, Message: "stream timed out: no data received for too long or total duration exceeded", Retryable: true}
			}
			return nil, &aiRelayProviderCallError{StatusCode: 0, Message: err.Error(), Retryable: false}
		}
		line := scanner.Text()
		if line == "" {
			continue // SSE 帧间空行
		}
		// 收到任何数据 → 重置空闲计时器（连接仍活跃）
		if !idleTimer.Stop() {
			select {
			case <-idleTimer.C:
			default:
			}
		}
		idleTimer.Reset(streamingIdleTimeout)
		if !strings.HasPrefix(line, "data:") {
			continue // 忽略非 data 行（如 event:/id:/comment）
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if payload == "[DONE]" {
			break
		}
		var chunk openAICompatibleStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			// 单行解析失败不致命，跳过继续（容错）
			continue
		}
		if strings.TrimSpace(chunk.Model) != "" && providerModel == "" {
			providerModel = chunk.Model
		}
		for _, choice := range chunk.Choices {
			delta := choice.Delta.Content
			if delta == "" {
				continue
			}
			outputText.WriteString(delta)
			if onChunk != nil {
				onChunk(delta)
			}
		}
		if chunk.Usage != nil {
			promptTokens = chunk.Usage.PromptTokens
			completionTokens = chunk.Usage.CompletionTokens
			totalTokens = chunk.Usage.TotalTokens
			hasUsage = true
		}
	}
	if err := scanner.Err(); err != nil {
		// 总时长或空闲超时导致读取中断 → 标记 retryable，交由上层换 key / 换模型重试
		if streamCtx.Err() == context.DeadlineExceeded || idleTimedOut.Load() {
			return nil, &aiRelayProviderCallError{StatusCode: 0, Message: "stream timed out: no data received for too long or total duration exceeded", Retryable: true}
		}
		return nil, &aiRelayProviderCallError{StatusCode: 0, Message: "stream read error: " + err.Error(), Retryable: true}
	}

	finalText := outputText.String()
	if strings.TrimSpace(finalText) == "" {
		return nil, &aiRelayProviderCallError{
			StatusCode: response.StatusCode,
			Message:    "provider stream response has no content",
			Retryable:  false,
		}
	}

	// usage 缺失时估算（同 executeWithProviderConfig L565-L569）
	if !hasUsage {
		promptTokens = messageTokens(messages)
		completionTokens = estimateTextTokens(finalText)
		totalTokens = promptTokens + completionTokens
	}

	inputPrice := parseFloatLoose(model.InputUnitPrice)
	outputPrice := parseFloatLoose(model.OutputUnitPrice)
	estimatedCost := (float64(promptTokens) * inputPrice / 1000.0) + (float64(completionTokens) * outputPrice / 1000.0)

	outputPayload := map[string]interface{}{
		"text":          finalText,
		"providerModel": fallbackText(strings.TrimSpace(providerModel), effectiveModel),
		"providerCode":  providerConfig.ProviderCode,
		"providerKey":   fallbackText(providerConfig.KeyName, providerConfig.Source),
	}
	return &aiRelayProviderResult{
		OutputPayload: outputPayload,
		ModelName:     fallbackText(strings.TrimSpace(providerModel), effectiveModel),
		Usage: aiProviderUsage{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      totalTokens,
			EstimatedCost:    estimatedCost,
		},
	}, nil
}

// executeMerchantAIPresetStreaming 镜像 executeMerchantAIPreset，但：
//   - 不应用 preset.TimeoutMS（execCtx = ctx，无 context.WithTimeout）；
//   - 调用 executeWithProviderConfigStreaming（stream=true，onChunk 回调）；
//   - requestRecord.Stream = true。
// 用于行业数据流式生成等「需要逐 chunk 实时回传 + 不限时」的场景。
func (a *app) executeMerchantAIPresetStreaming(
	ctx context.Context,
	user *merchantUser,
	payload aiExecuteInput,
	onChunk func(delta string),
) (*aiExecutionOutcome, error) {
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return nil, err
	}
	quota, err := a.checkAIQuota(user, payload.BizModule)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to check quota"}
	}
	if quota != nil && !quota.Allowed {
		log.Printf("ai soft quota exceeded: merchant=%s user=%s rule=%s message=%s", user.MerchantID, user.ID, quota.Rule, quota.Message)
	}

	preset, err := a.findAIModelPresetByCode(payload.ModelPreset)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "model preset not found"}
		}
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to load model preset"}
	}
	if !preset.IsActive {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "model preset is disabled"}
	}

	accessResult, err := a.checkAIPresetAccess(user, preset.PresetCode)
	if err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to check ai preset access"}
	}
	if accessResult != nil && !accessResult.Allowed {
		return nil, &aiExecutionError{Status: http.StatusForbidden, Code: 40013, Message: accessResult.Message}
	}

	model, err := a.findAIModelConfigByName(preset.DefaultModelName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "default model not found"}
		}
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to load model config"}
	}
	if !model.IsActive {
		return nil, &aiExecutionError{Status: http.StatusBadRequest, Code: 40003, Message: "default model is disabled"}
	}

	candidateModels := []aiModelConfigItem{*model}
	if fallbackModelName := strings.TrimSpace(preset.FallbackModelName); fallbackModelName != "" && fallbackModelName != model.ModelName {
		fallbackModel, fallbackErr := a.findAIModelConfigByName(fallbackModelName)
		if fallbackErr == nil && fallbackModel.IsActive {
			candidateModels = append(candidateModels, *fallbackModel)
		}
	}
	if quota != nil {
		if recommendedModelName := strings.TrimSpace(quota.RecommendedModelName); recommendedModelName != "" {
			if recommendedModel, recommendedErr := a.findAIModelConfigByName(recommendedModelName); recommendedErr == nil && recommendedModel.IsActive {
				candidateModels = prependModelCandidate(candidateModels, *recommendedModel)
			}
		}
		if quota.DelayMS > 0 {
			delay := time.Duration(quota.DelayMS) * time.Millisecond
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, &aiExecutionError{Status: http.StatusGatewayTimeout, Code: 50024, Message: "ai request cancelled during risk delay"}
			case <-timer.C:
			}
		}
	}

	requestRecord := aiRequestDetail{
		RequestID:     payload.RequestID,
		ClientType:    payload.ClientType,
		UserID:        user.ID,
		MerchantID:    user.MerchantID,
		ShopID:        strings.TrimSpace(payload.ShopID),
		BizModule:     payload.BizModule,
		BizID:         strings.TrimSpace(payload.BizID),
		WorkflowID:    strings.TrimSpace(payload.WorkflowID),
		WorkflowRunID: strings.TrimSpace(payload.WorkflowRunID),
		NodeID:        strings.TrimSpace(payload.NodeID),
		ModelPreset:   preset.PresetCode,
		ModelName:     model.ModelName,
		Status:        "running",
		Stream:        true,
	}
	if err := a.createAIRequest(requestRecord); err != nil {
		log.Printf("[ai-relay-stream] failed to persist ai request requestId=%s err=%v", requestRecord.RequestID, err)
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: fmt.Sprintf("failed to persist ai request: %v", err)}
	}

	startedAt := time.Now()
	// 不应用 preset.TimeoutMS，直接用调用方传入的 ctx（行业场景为 context.Background()）；
	// 单次流式调用的总时长 / 空闲超时由 executeWithProviderConfigStreaming 内部安全阀兜底。
	execCtx := ctx

	var (
		result       *aiRelayProviderResult
		execErr      error
		usedModel    aiModelConfigItem
		lastErrMsg   string
		usedProvider aiProviderRuntimeConfig
	)
	for _, candidate := range candidateModels {
		var (
			providerConfigs []aiProviderRuntimeConfig
			configErr       error
		)
		if boundID := strings.TrimSpace(payload.ForceAPIKeyID); boundID != "" {
			boundConfig, boundErr := a.resolveProviderConfigByAPIKeyID(boundID)
			if boundErr != nil {
				lastErrMsg = boundErr.Error()
				execErr = boundErr
				break
			}
			if strings.TrimSpace(boundConfig.ProviderCode) != "" && !strings.EqualFold(strings.TrimSpace(boundConfig.ProviderCode), candidate.ProviderCode) {
				continue
			}
			providerConfigs = []aiProviderRuntimeConfig{*boundConfig}
		} else {
			providerConfigs, configErr = a.resolveProviderConfigs(candidate.ProviderCode)
			if configErr != nil {
				lastErrMsg = configErr.Error()
				execErr = configErr
				continue
			}
		}
		for _, providerConfig := range providerConfigs {
			relayResult, relayErr := a.aiRelay.executeWithProviderConfigStreaming(execCtx, payload, *preset, candidate, providerConfig, onChunk)
			if relayErr == nil {
				if strings.TrimSpace(providerConfig.KeyID) != "" {
					_ = a.markAIProviderAPIKeySuccess(providerConfig.KeyID)
				}
				result = relayResult
				usedModel = candidate
				usedProvider = providerConfig
				execErr = nil
				lastErrMsg = ""
				break
			}
			if strings.TrimSpace(providerConfig.KeyID) != "" {
				_ = a.markAIProviderAPIKeyFailure(providerConfig.KeyID, relayErr.Error())
			}
			lastErrMsg = relayErr.Error()
			execErr = relayErr
			if strings.TrimSpace(payload.ForceAPIKeyID) != "" {
				break
			}
			callErr := &aiRelayProviderCallError{}
			if errors.As(relayErr, &callErr) && !callErr.Retryable {
				break
			}
		}
		if execErr == nil {
			break
		}
		if strings.TrimSpace(payload.ForceAPIKeyID) != "" {
			break
		}
	}
	latencyMS := time.Since(startedAt).Milliseconds()
	if execErr != nil {
		_ = a.finishAIRequest(payload.RequestID, "failed", "", lastErrMsg, latencyMS, "{}")
		return nil, &aiExecutionError{Status: http.StatusBadGateway, Code: 50021, Message: lastErrMsg}
	}

	requestRecord.Status = "succeeded"
	requestRecord.ModelName = result.ModelName
	requestRecord.OutputPayload = result.OutputPayload
	if usedProvider.KeyName != "" {
		requestRecord.OutputPayload["providerKey"] = usedProvider.KeyName
	}
	requestRecord.LatencyMS = latencyMS
	requestRecord.PromptTokens = result.Usage.PromptTokens
	requestRecord.CompletionTokens = result.Usage.CompletionTokens
	requestRecord.TotalTokens = result.Usage.TotalTokens
	requestRecord.EstimatedCost = formatFloatPrice(result.Usage.EstimatedCost)
	if err := a.finishAIRequest(payload.RequestID, "succeeded", result.ModelName, "", latencyMS, mustJSONText(result.OutputPayload)); err != nil {
		return nil, &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to finalize ai request"}
	}
	if err := a.createAIUsage(payload.RequestID, result.Usage, usedModel); err != nil {
		log.Printf("create ai usage failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.createAIBillingLedger(requestRecord, result.Usage, usedModel); err != nil {
		log.Printf("create ai billing ledger failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.applyRuntimeQuotaUsage(user, requestRecord, result.Usage); err != nil {
		log.Printf("apply runtime quota usage failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.createRuntimeBudgetAlertsForRequest(requestRecord); err != nil {
		log.Printf("create runtime budget alerts failed: request=%s err=%v", payload.RequestID, err)
	}
	if err := a.upsertAIUsageDailyStat(requestRecord, result.Usage); err != nil {
		log.Printf("upsert ai usage daily stat failed: request=%s err=%v", payload.RequestID, err)
	}

	return &aiExecutionOutcome{
		RequestID:     payload.RequestID,
		ModelPreset:   preset.PresetCode,
		UsedModel:     usedModel,
		Result:        result,
		LatencyMS:     latencyMS,
		FinalStatus:   "succeeded",
		OutputPayload: result.OutputPayload,
	}, nil
}

func (a *app) handleAdminAIPresetRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/ai/presets/")
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, "/") {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	var payload aiModelPresetItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateAIModelPreset(id, payload)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ai preset not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update ai preset", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "ai.preset.update", "ai_model_preset", item.ID, "更新 AI 预设", auditDetailMap("presetCode", item.PresetCode, "defaultModelName", item.DefaultModelName, "isActive", item.IsActive))
	writeSuccess(w, item)
}

func (a *app) handleAdminAIQuotas(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAIQuotaRules()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai quotas", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload aiQuotaRuleItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if strings.TrimSpace(payload.ScopeType) == "" || strings.TrimSpace(payload.ScopeID) == "" {
			writeError(w, http.StatusBadRequest, "scopeType and scopeId are required", 40002)
			return
		}
		payload.ScopeType = strings.TrimSpace(payload.ScopeType)
		payload.ScopeID = strings.TrimSpace(payload.ScopeID)
		payload.BizModule = strings.TrimSpace(payload.BizModule)
		payload.MonthlyCostLimit = fallbackText(strings.TrimSpace(payload.MonthlyCostLimit), "0")
		item, err := a.createAIQuotaRule(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create ai quota", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "quota.rule.create", "ai_quota_rule", item.ID, "创建 AI 配额规则", auditDetailMap("scopeType", item.ScopeType, "scopeId", item.ScopeID, "bizModule", item.BizModule))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminAIPresetAccess(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAIPresetAccessRules()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load ai preset access", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload aiPresetAccessRuleItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.SubjectType = strings.TrimSpace(payload.SubjectType)
		payload.SubjectCode = strings.TrimSpace(payload.SubjectCode)
		payload.PresetCode = strings.TrimSpace(payload.PresetCode)
		payload.Effect = strings.TrimSpace(payload.Effect)
		if payload.SubjectType == "" || payload.SubjectCode == "" || payload.PresetCode == "" || payload.Effect == "" {
			writeError(w, http.StatusBadRequest, "subjectType, subjectCode, presetCode and effect are required", 40002)
			return
		}
		switch payload.SubjectType {
		case "merchant_role", "merchant", "merchant_user", "admin_role":
		default:
			writeError(w, http.StatusBadRequest, "invalid subjectType", 40003)
			return
		}
		switch payload.Effect {
		case "allow", "deny":
		default:
			writeError(w, http.StatusBadRequest, "invalid effect", 40003)
			return
		}
		item, err := a.createAIPresetAccessRule(payload)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create ai preset access", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "ai.preset_access.create", "ai_preset_access_rule", item.ID, "创建 AI 预设访问规则", auditDetailMap("subjectType", item.SubjectType, "subjectCode", item.SubjectCode, "presetCode", item.PresetCode, "effect", item.Effect))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}
