package main

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func compactAIRecordID(prefix, rawID string) string {
	rawID = strings.TrimSpace(rawID)
	id := prefix + rawID
	if len(id) <= 64 {
		return id
	}
	sum := sha1.Sum([]byte(rawID))
	return prefix + hex.EncodeToString(sum[:])
}

type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiExecuteInput struct {
	RequestID      string      `json:"requestId"`
	ClientType     string      `json:"clientType"`
	ShopID         string      `json:"shopId"`
	BizModule      string      `json:"bizModule"`
	BizID          string      `json:"bizId"`
	WorkflowID     string      `json:"workflowId"`
	WorkflowRunID  string      `json:"workflowRunId"`
	NodeID         string      `json:"nodeId"`
	ModelPreset    string      `json:"modelPreset"`
	Prompt         string      `json:"prompt"`
	Messages       []aiMessage `json:"messages"`
	Stream         bool        `json:"stream"`
	ResponseFormat string      `json:"responseFormat,omitempty"`
	ForceAPIKeyID  string      `json:"forceApiKeyId,omitempty"`
	// ForceModelName 优先级最高：非空时直接作为下发给供应商的 model，
	// 覆盖 API Key 的 default_model_name 与预设解出的模型。用于为特定业务（如灵活入库）指定快速模型。
	ForceModelName string `json:"forceModelName,omitempty"`
	// DisableThinking 为 true 时显式关闭思考模式（thinking.type=disabled），降低延迟、提升解析速度。
	DisableThinking bool `json:"disableThinking,omitempty"`
	// MaxTokens 大于 0 时覆盖预设的 max_tokens。用于灵活入库等需要更大输出空间（避免 JSON 被截断）的场景。
	MaxTokens int `json:"maxTokens,omitempty"`
	// ImageBase64 图片（纯 base64 或 data URL）。非空时由 pickMessages 并入第一条 user 消息，
	// 以 content 数组（文本 + image_url）形式下发，配合视觉模型（如 deepseek-v4-flash-vision-exp）分析图片。
	ImageBase64 string `json:"imageBase64,omitempty"`
}

type aiExecuteResult struct {
	RequestID        string                 `json:"requestId"`
	Status           string                 `json:"status"`
	OutputPayload    map[string]interface{} `json:"outputPayload"`
	ModelName        string                 `json:"modelName"`
	PromptTokens     int                    `json:"promptTokens"`
	CompletionTokens int                    `json:"completionTokens"`
	TotalTokens      int                    `json:"totalTokens"`
	EstimatedCost    string                 `json:"estimatedCost"`
	LatencyMS        int64                  `json:"latencyMs"`
}

type aiRequestDetail struct {
	RequestID        string                 `json:"requestId"`
	ClientType       string                 `json:"clientType"`
	UserID           string                 `json:"userId"`
	MerchantID       string                 `json:"merchantId"`
	ShopID           string                 `json:"shopId"`
	BizModule        string                 `json:"bizModule"`
	BizID            string                 `json:"bizId"`
	WorkflowID       string                 `json:"workflowId"`
	WorkflowRunID    string                 `json:"workflowRunId"`
	NodeID           string                 `json:"nodeId"`
	ModelPreset      string                 `json:"modelPreset"`
	ModelName        string                 `json:"modelName"`
	Status           string                 `json:"status"`
	Stream           bool                   `json:"stream"`
	StartedAt        string                 `json:"startedAt"`
	FinishedAt       string                 `json:"finishedAt,omitempty"`
	LatencyMS        int64                  `json:"latencyMs"`
	ErrorMessage     string                 `json:"errorMessage,omitempty"`
	PromptTokens     int                    `json:"promptTokens"`
	CompletionTokens int                    `json:"completionTokens"`
	TotalTokens      int                    `json:"totalTokens"`
	EstimatedCost    string                 `json:"estimatedCost"`
	OutputPayload    map[string]interface{} `json:"outputPayload,omitempty"`
}

type aiRequestListItem struct {
	RequestID        string `json:"requestId"`
	ClientType       string `json:"clientType"`
	MerchantID       string `json:"merchantId"`
	ShopID           string `json:"shopId"`
	UserID           string `json:"userId"`
	BizModule        string `json:"bizModule"`
	BizID            string `json:"bizId"`
	WorkflowID       string `json:"workflowId"`
	WorkflowRunID    string `json:"workflowRunId"`
	NodeID           string `json:"nodeId"`
	ModelPreset      string `json:"modelPreset"`
	ModelName        string `json:"modelName"`
	Status           string `json:"status"`
	Stream           bool   `json:"stream"`
	TotalTokens      int    `json:"totalTokens"`
	PromptTokens     int    `json:"promptTokens"`
	CompletionTokens int    `json:"completionTokens"`
	EstimatedCost    string `json:"estimatedCost"`
	LatencyMS        int64  `json:"latencyMs"`
	ProviderCode     string `json:"providerCode"`
	APIKeyID         string `json:"apiKeyId"`
	StartedAt        string `json:"startedAt"`
	FinishedAt       string `json:"finishedAt"`
	ErrorMessage     string `json:"errorMessage"`
	ErrorPreview     string `json:"errorPreview"`
	CreatedAt        string `json:"createdAt"`
}

type aiUsageDailyItem struct {
	StatDate     string `json:"statDate"`
	MerchantID   string `json:"merchantId"`
	ShopID       string `json:"shopId"`
	UserID       string `json:"userId"`
	BizModule    string `json:"bizModule"`
	ModelName    string `json:"modelName"`
	RequestCount int    `json:"requestCount"`
	TotalTokens  int    `json:"totalTokens"`
	TotalCost    string `json:"totalCost"`
}

type aiModelConfigItem struct {
	ID               string `json:"id"`
	ProviderCode     string `json:"providerCode"`
	ModelName        string `json:"modelName"`
	DisplayName      string `json:"displayName"`
	InputUnitPrice   string `json:"inputUnitPrice"`
	OutputUnitPrice  string `json:"outputUnitPrice"`
	MaxContextTokens int    `json:"maxContextTokens"`
	SupportsStream   bool   `json:"supportsStream"`
	SupportsTools    bool   `json:"supportsTools"`
	IsActive         bool   `json:"isActive"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}

type aiProviderAPIKeyItem struct {
	ID                  string  `json:"id"`
	ProviderCode        string  `json:"providerCode"`
	KeyName             string  `json:"keyName"`
	MaskedKey           string  `json:"maskedKey"`
	BaseURL             string  `json:"baseUrl"`
	DefaultModelName    string  `json:"defaultModelName"`
	Priority            int     `json:"priority"`
	IsBackup            bool    `json:"isBackup"`
	IsActive            bool    `json:"isActive"`
	LastUsedAt          string  `json:"lastUsedAt,omitempty"`
	LastFailedAt        string  `json:"lastFailedAt,omitempty"`
	LastError           string  `json:"lastError,omitempty"`
	ConsecutiveFailures int     `json:"consecutiveFailures"`
	TotalFailures       int     `json:"totalFailures"`
	Notes               string  `json:"notes"`
	LowBalanceThreshold float64 `json:"lowBalanceThreshold"`
	LastBalanceTotal    float64 `json:"lastBalanceTotal"`
	LastBalanceCurrency string  `json:"lastBalanceCurrency"`
	LastBalanceStatus   string  `json:"lastBalanceStatus"`
	LastBalanceAt       string  `json:"lastBalanceAt,omitempty"`
	LastBalanceError    string  `json:"lastBalanceError,omitempty"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedAt           string  `json:"updatedAt"`
}

type aiProviderAPIKeyPayload struct {
	ProviderCode        string  `json:"providerCode"`
	KeyName             string  `json:"keyName"`
	APIKey              string  `json:"apiKey"`
	BaseURL             string  `json:"baseUrl"`
	DefaultModelName    string  `json:"defaultModelName"`
	Priority            int     `json:"priority"`
	IsBackup            bool    `json:"isBackup"`
	IsActive            bool    `json:"isActive"`
	Notes               string  `json:"notes"`
	LowBalanceThreshold float64 `json:"lowBalanceThreshold"`
}

type aiProviderAPIKeyRuntimeItem struct {
	ID                  string
	ProviderCode        string
	KeyName             string
	APIKey              string
	BaseURL             string
	DefaultModelName    string
	Priority            int
	IsBackup            bool
	IsActive            bool
	ConsecutiveFailures int
	LastError           string
}

type aiModelPresetItem struct {
	ID                string `json:"id"`
	PresetCode        string `json:"presetCode"`
	PresetName        string `json:"presetName"`
	DefaultModelName  string `json:"defaultModelName"`
	Temperature       string `json:"temperature"`
	MaxTokens         int    `json:"maxTokens"`
	TimeoutMS         int    `json:"timeoutMs"`
	RetryLimit        int    `json:"retryLimit"`
	FallbackModelName string `json:"fallbackModelName"`
	IsActive          bool   `json:"isActive"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

type aiQuotaRuleItem struct {
	ID                string `json:"id"`
	ScopeType         string `json:"scopeType"`
	ScopeID           string `json:"scopeId"`
	BizModule         string `json:"bizModule"`
	DailyRequestLimit int    `json:"dailyRequestLimit"`
	DailyTokenLimit   int    `json:"dailyTokenLimit"`
	MonthlyCostLimit  string `json:"monthlyCostLimit"`
	IsActive          bool   `json:"isActive"`
	CreatedAt         string `json:"createdAt"`
}

type aiPresetAccessRuleItem struct {
	ID          string `json:"id"`
	SubjectType string `json:"subjectType"`
	SubjectCode string `json:"subjectCode"`
	PresetCode  string `json:"presetCode"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

type aiProviderUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	EstimatedCost    float64
}

type aiQuotaCheckResult struct {
	Allowed              bool
	Rule                 string
	Message              string
	Level                string
	Action               string
	DelayMS              int
	RecommendedModelName string
	TriggeredMetric      string
	CurrentValue         string
	ThresholdValue       string
}

type aiPresetAccessCheckResult struct {
	Allowed bool   `json:"allowed"`
	RuleID  string `json:"ruleId,omitempty"`
	Message string `json:"message,omitempty"`
}

type aiAdminUsageStatistic struct {
	ShopID              string                        `json:"shopId"`
	MerchantCount       int                           `json:"merchantCount"`
	RequestCount        int                           `json:"requestCount"`
	TotalTokens         int                           `json:"totalTokens"`
	TotalCost           string                        `json:"totalCost"`
	TodayRequestCount   int                           `json:"todayRequestCount"`
	TodayTokens         int                           `json:"todayTokens"`
	TodayCost           string                        `json:"todayCost"`
	MonthlyRequestCount int                           `json:"monthlyRequestCount"`
	MonthlyTokens       int                           `json:"monthlyTokens"`
	MonthlyCost         string                        `json:"monthlyCost"`
	ByBizModule         []aiUsageDailyItem            `json:"byBizModule"`
	ByBizModuleSummary  []aiUsageDimensionItem        `json:"byBizModuleSummary"`
	ByProvider          []aiUsageDimensionItem        `json:"byProvider"`
	ByModel             []aiUsageDimensionItem        `json:"byModel"`
	ProviderRuntime     []aiProviderRuntimeStatusItem `json:"providerRuntime"`
	RuntimeSummary      aiProviderRuntimeSummaryItem  `json:"runtimeSummary"`
	OverviewCards       []aiUsageOverviewCardItem     `json:"overviewCards"`
	RiskPolicy          aiPlatformRiskPolicyItem      `json:"riskPolicy"`
	RiskDecision        aiQuotaCheckResult            `json:"riskDecision"`
}

type aiUsageOverviewCardItem struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Value  string `json:"value"`
	Hint   string `json:"hint"`
	Status string `json:"status"`
}

type aiUsageDimensionItem struct {
	Dimension    string `json:"dimension"`
	RequestCount int    `json:"requestCount"`
	TotalTokens  int    `json:"totalTokens"`
	TotalCost    string `json:"totalCost"`
}

type aiProviderRuntimeSummaryItem struct {
	TotalProviders             int `json:"totalProviders"`
	ReadyProviders             int `json:"readyProviders"`
	MissingAPIKeyProviders     int `json:"missingApiKeyProviders"`
	MissingBaseURLProviders    int `json:"missingBaseUrlProviders"`
	BalanceConfiguredProviders int `json:"balanceConfiguredProviders"`
}

type aiProviderRuntimeStatusItem struct {
	ProviderCode     string   `json:"providerCode"`
	BaseURL          string   `json:"baseUrl"`
	TimeoutMS        int      `json:"timeoutMs"`
	APIKeyConfigured bool     `json:"apiKeyConfigured"`
	Ready            bool     `json:"ready"`
	Status           string   `json:"status"`
	Message          string   `json:"message"`
	ActiveModelCount int      `json:"activeModelCount"`
	ActiveModels     []string `json:"activeModels"`
	TokenBalance     string   `json:"tokenBalance,omitempty"`
	CreditBalance    string   `json:"creditBalance,omitempty"`
	BalanceUpdatedAt string   `json:"balanceUpdatedAt,omitempty"`
}

type aiPlatformRiskPolicyItem struct {
	ID                       string `json:"id"`
	PolicyCode               string `json:"policyCode"`
	PolicyName               string `json:"policyName"`
	TokenSoftLimit           int    `json:"tokenSoftLimit"`
	TokenCriticalLimit       int    `json:"tokenCriticalLimit"`
	MonthlyCostSoftLimit     string `json:"monthlyCostSoftLimit"`
	MonthlyCostCriticalLimit string `json:"monthlyCostCriticalLimit"`
	RiskDelayMS              int    `json:"riskDelayMs"`
	LowCostModelName         string `json:"lowCostModelName"`
	IsActive                 bool   `json:"isActive"`
	Source                   string `json:"source"`
	CreatedAt                string `json:"createdAt,omitempty"`
	UpdatedAt                string `json:"updatedAt,omitempty"`
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func nullTimeToString(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.UTC().Format("2006-01-02 15:04:05")
}

func parseDecimalText(value sql.NullString) string {
	if value.Valid {
		return value.String
	}
	return "0"
}

func maskAPIKeyValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= 8 {
		if len(runes) <= 4 {
			return strings.Repeat("*", len(runes))
		}
		return string(runes[:2]) + strings.Repeat("*", len(runes)-4) + string(runes[len(runes)-2:])
	}
	return string(runes[:4]) + strings.Repeat("*", len(runes)-8) + string(runes[len(runes)-4:])
}

func formatFloatPrice(value float64) string {
	return fmt.Sprintf("%.6f", value)
}

func normalizeBizModule(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "chat"
	}
	return value
}

func normalizeClientType(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "merchant_web"
	}
	return value
}

func (a *app) listAIModelConfigs() ([]aiModelConfigItem, error) {
	rows, err := a.db.Query(`SELECT id, provider_code, model_name, display_name, input_unit_price, output_unit_price, max_context_tokens,
		supports_stream, supports_tools, is_active, created_at, updated_at
		FROM ai_model_configs ORDER BY is_active DESC, updated_at DESC, model_name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiModelConfigItem, 0)
	for rows.Next() {
		var (
			item      aiModelConfigItem
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.ProviderCode, &item.ModelName, &item.DisplayName, &item.InputUnitPrice, &item.OutputUnitPrice,
			&item.MaxContextTokens, &item.SupportsStream, &item.SupportsTools, &item.IsActive, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIProviderAPIKeys(providerCode string, isActive *bool) ([]aiProviderAPIKeyItem, error) {
	query := `SELECT id, provider_code, key_name, api_key_value, base_url, default_model_name, priority, is_backup, is_active,
		last_used_at, last_failed_at, last_error, consecutive_failures, total_failures, notes,
		low_balance_threshold, last_balance_total, last_balance_currency, last_balance_status, last_balance_at, last_balance_error,
		created_at, updated_at
		FROM ai_provider_api_keys WHERE 1 = 1`
	args := make([]interface{}, 0)
	if strings.TrimSpace(providerCode) != "" {
		query += ` AND provider_code = ?`
		args = append(args, strings.TrimSpace(providerCode))
	}
	if isActive != nil {
		query += ` AND is_active = ?`
		args = append(args, boolToInt(*isActive))
	}
	query += ` ORDER BY provider_code ASC, CASE WHEN consecutive_failures > 0 THEN 1 ELSE 0 END ASC, priority ASC, updated_at DESC`

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiProviderAPIKeyItem, 0)
	for rows.Next() {
		var (
			item          aiProviderAPIKeyItem
			rawKey        string
			lastUsedAt    sql.NullTime
			lastFailedAt  sql.NullTime
			lastBalanceAt sql.NullTime
			createdAt     time.Time
			updatedAt     time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.ProviderCode,
			&item.KeyName,
			&rawKey,
			&item.BaseURL,
			&item.DefaultModelName,
			&item.Priority,
			&item.IsBackup,
			&item.IsActive,
			&lastUsedAt,
			&lastFailedAt,
			&item.LastError,
			&item.ConsecutiveFailures,
			&item.TotalFailures,
			&item.Notes,
			&item.LowBalanceThreshold,
			&item.LastBalanceTotal,
			&item.LastBalanceCurrency,
			&item.LastBalanceStatus,
			&lastBalanceAt,
			&item.LastBalanceError,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, err
		}
		item.MaskedKey = maskAPIKeyValue(rawKey)
		item.LastUsedAt = nullTimeToString(lastUsedAt)
		item.LastFailedAt = nullTimeToString(lastFailedAt)
		item.LastBalanceAt = nullTimeToString(lastBalanceAt)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIProviderAPIKeyRuntimeItems(providerCode string) ([]aiProviderAPIKeyRuntimeItem, error) {
	rows, err := a.db.Query(`SELECT id, provider_code, key_name, api_key_value, base_url, default_model_name, priority, is_backup, is_active,
		consecutive_failures, last_error
		FROM ai_provider_api_keys
		WHERE provider_code = ? AND is_active = 1
		ORDER BY CASE WHEN consecutive_failures > 0 THEN 1 ELSE 0 END ASC, priority ASC, updated_at DESC`, strings.TrimSpace(providerCode))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiProviderAPIKeyRuntimeItem, 0)
	for rows.Next() {
		var item aiProviderAPIKeyRuntimeItem
		if err := rows.Scan(
			&item.ID,
			&item.ProviderCode,
			&item.KeyName,
			&item.APIKey,
			&item.BaseURL,
			&item.DefaultModelName,
			&item.Priority,
			&item.IsBackup,
			&item.IsActive,
			&item.ConsecutiveFailures,
			&item.LastError,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) createAIProviderAPIKey(payload aiProviderAPIKeyPayload) (*aiProviderAPIKeyItem, error) {
	now := time.Now().UTC()
	token, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	id := "ai-key-" + token
	threshold := payload.LowBalanceThreshold
	if threshold < 0 {
		threshold = 0
	}
	if threshold == 0 {
		threshold = 10
	}
	_, err = a.db.Exec(`INSERT INTO ai_provider_api_keys (
		id, provider_code, key_name, api_key_value, base_url, default_model_name, priority, is_backup, is_active,
		last_error, consecutive_failures, total_failures, notes, low_balance_threshold, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', 0, 0, ?, ?, ?, ?)`,
		id,
		strings.TrimSpace(payload.ProviderCode),
		strings.TrimSpace(payload.KeyName),
		strings.TrimSpace(payload.APIKey),
		strings.TrimSpace(payload.BaseURL),
		strings.TrimSpace(payload.DefaultModelName),
		payload.Priority,
		boolToInt(payload.IsBackup),
		boolToInt(payload.IsActive),
		strings.TrimSpace(payload.Notes),
		threshold,
		now,
		now,
	)
	if err != nil {
		return nil, err
	}
	return a.findAIProviderAPIKeyByID(id)
}

func (a *app) updateAIProviderAPIKey(id string, payload aiProviderAPIKeyPayload) (*aiProviderAPIKeyItem, error) {
	current, err := a.findAIProviderAPIKeyRuntimeByID(id)
	if err != nil {
		return nil, err
	}
	apiKeyValue := current.APIKey
	if strings.TrimSpace(payload.APIKey) != "" {
		apiKeyValue = strings.TrimSpace(payload.APIKey)
	}
	threshold := payload.LowBalanceThreshold
	if threshold < 0 {
		threshold = 0
	}
	result, err := a.db.Exec(`UPDATE ai_provider_api_keys
		SET provider_code = ?, key_name = ?, api_key_value = ?, base_url = ?, default_model_name = ?, priority = ?, is_backup = ?, is_active = ?, notes = ?, low_balance_threshold = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(payload.ProviderCode),
		strings.TrimSpace(payload.KeyName),
		apiKeyValue,
		strings.TrimSpace(payload.BaseURL),
		strings.TrimSpace(payload.DefaultModelName),
		payload.Priority,
		boolToInt(payload.IsBackup),
		boolToInt(payload.IsActive),
		strings.TrimSpace(payload.Notes),
		threshold,
		time.Now().UTC(),
		id,
	)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findAIProviderAPIKeyByID(id)
}

func (a *app) findAIProviderAPIKeyRuntimeByID(id string) (*aiProviderAPIKeyRuntimeItem, error) {
	var item aiProviderAPIKeyRuntimeItem
	err := a.db.QueryRow(`SELECT id, provider_code, key_name, api_key_value, base_url, default_model_name, priority, is_backup, is_active,
		consecutive_failures, last_error
		FROM ai_provider_api_keys WHERE id = ? LIMIT 1`, id).
		Scan(
			&item.ID,
			&item.ProviderCode,
			&item.KeyName,
			&item.APIKey,
			&item.BaseURL,
			&item.DefaultModelName,
			&item.Priority,
			&item.IsBackup,
			&item.IsActive,
			&item.ConsecutiveFailures,
			&item.LastError,
		)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (a *app) findAIProviderAPIKeyByID(id string) (*aiProviderAPIKeyItem, error) {
	items, err := a.listAIProviderAPIKeys("", nil)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID == id {
			current := item
			return &current, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (a *app) markAIProviderAPIKeySuccess(id string) error {
	_, err := a.db.Exec(`UPDATE ai_provider_api_keys
		SET last_used_at = ?, consecutive_failures = 0, last_error = '', updated_at = ?
		WHERE id = ?`,
		time.Now().UTC(),
		time.Now().UTC(),
		id,
	)
	return err
}

func (a *app) markAIProviderAPIKeyFailure(id, message string) error {
	message = strings.TrimSpace(message)
	if len(message) > 255 {
		message = message[:255]
	}
	_, err := a.db.Exec(`UPDATE ai_provider_api_keys
		SET last_failed_at = ?, last_error = ?, consecutive_failures = consecutive_failures + 1,
			total_failures = total_failures + 1, updated_at = ?
		WHERE id = ?`,
		time.Now().UTC(),
		message,
		time.Now().UTC(),
		id,
	)
	return err
}

func (a *app) findAIModelConfigByName(modelName string) (*aiModelConfigItem, error) {
	var (
		item      aiModelConfigItem
		createdAt time.Time
		updatedAt time.Time
	)
	err := a.db.QueryRow(`SELECT id, provider_code, model_name, display_name, input_unit_price, output_unit_price, max_context_tokens,
		supports_stream, supports_tools, is_active, created_at, updated_at
		FROM ai_model_configs WHERE model_name = ? LIMIT 1`, modelName).
		Scan(&item.ID, &item.ProviderCode, &item.ModelName, &item.DisplayName, &item.InputUnitPrice, &item.OutputUnitPrice,
			&item.MaxContextTokens, &item.SupportsStream, &item.SupportsTools, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) createAIModelConfig(item aiModelConfigItem) (*aiModelConfigItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "ai-model-" + id
	_, err = a.db.Exec(`INSERT INTO ai_model_configs (id, provider_code, model_name, display_name, input_unit_price, output_unit_price,
		max_context_tokens, supports_stream, supports_tools, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ProviderCode, item.ModelName, item.DisplayName, item.InputUnitPrice, item.OutputUnitPrice,
		item.MaxContextTokens, boolToInt(item.SupportsStream), boolToInt(item.SupportsTools), boolToInt(item.IsActive), now, now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	item.UpdatedAt = item.CreatedAt
	return &item, nil
}

func (a *app) updateAIModelConfig(id string, item aiModelConfigItem) (*aiModelConfigItem, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE ai_model_configs
		SET provider_code = ?, model_name = ?, display_name = ?, input_unit_price = ?, output_unit_price = ?,
			max_context_tokens = ?, supports_stream = ?, supports_tools = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.ProviderCode, item.ModelName, item.DisplayName, item.InputUnitPrice, item.OutputUnitPrice,
		item.MaxContextTokens, boolToInt(item.SupportsStream), boolToInt(item.SupportsTools), boolToInt(item.IsActive), now, id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findAIModelConfigByID(id)
}

func (a *app) findAIModelConfigByID(id string) (*aiModelConfigItem, error) {
	var (
		item      aiModelConfigItem
		createdAt time.Time
		updatedAt time.Time
	)
	err := a.db.QueryRow(`SELECT id, provider_code, model_name, display_name, input_unit_price, output_unit_price, max_context_tokens,
		supports_stream, supports_tools, is_active, created_at, updated_at
		FROM ai_model_configs WHERE id = ? LIMIT 1`, id).
		Scan(&item.ID, &item.ProviderCode, &item.ModelName, &item.DisplayName, &item.InputUnitPrice, &item.OutputUnitPrice,
			&item.MaxContextTokens, &item.SupportsStream, &item.SupportsTools, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) listAIModelPresets() ([]aiModelPresetItem, error) {
	rows, err := a.db.Query(`SELECT id, preset_code, preset_name, default_model_name, temperature, max_tokens, timeout_ms,
		retry_limit, fallback_model_name, is_active, created_at, updated_at
		FROM ai_model_presets ORDER BY is_active DESC, updated_at DESC, preset_code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiModelPresetItem, 0)
	for rows.Next() {
		var (
			item      aiModelPresetItem
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.PresetCode, &item.PresetName, &item.DefaultModelName, &item.Temperature, &item.MaxTokens,
			&item.TimeoutMS, &item.RetryLimit, &item.FallbackModelName, &item.IsActive, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) findAIModelPresetByCode(presetCode string) (*aiModelPresetItem, error) {
	var (
		item      aiModelPresetItem
		createdAt time.Time
		updatedAt time.Time
	)
	err := a.db.QueryRow(`SELECT id, preset_code, preset_name, default_model_name, temperature, max_tokens, timeout_ms,
		retry_limit, fallback_model_name, is_active, created_at, updated_at
		FROM ai_model_presets WHERE preset_code = ? LIMIT 1`, presetCode).
		Scan(&item.ID, &item.PresetCode, &item.PresetName, &item.DefaultModelName, &item.Temperature, &item.MaxTokens,
			&item.TimeoutMS, &item.RetryLimit, &item.FallbackModelName, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) createAIModelPreset(item aiModelPresetItem) (*aiModelPresetItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "ai-preset-" + id
	_, err = a.db.Exec(`INSERT INTO ai_model_presets (id, preset_code, preset_name, default_model_name, temperature, max_tokens,
		timeout_ms, retry_limit, fallback_model_name, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.PresetCode, item.PresetName, item.DefaultModelName, item.Temperature, item.MaxTokens,
		item.TimeoutMS, item.RetryLimit, item.FallbackModelName, boolToInt(item.IsActive), now, now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	item.UpdatedAt = item.CreatedAt
	return &item, nil
}

func (a *app) updateAIModelPreset(id string, item aiModelPresetItem) (*aiModelPresetItem, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE ai_model_presets
		SET preset_code = ?, preset_name = ?, default_model_name = ?, temperature = ?, max_tokens = ?, timeout_ms = ?,
			retry_limit = ?, fallback_model_name = ?, is_active = ?, updated_at = ?
		WHERE id = ?`,
		item.PresetCode, item.PresetName, item.DefaultModelName, item.Temperature, item.MaxTokens,
		item.TimeoutMS, item.RetryLimit, item.FallbackModelName, boolToInt(item.IsActive), now, id)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.findAIModelPresetByID(id)
}

func (a *app) findAIModelPresetByID(id string) (*aiModelPresetItem, error) {
	var (
		item      aiModelPresetItem
		createdAt time.Time
		updatedAt time.Time
	)
	err := a.db.QueryRow(`SELECT id, preset_code, preset_name, default_model_name, temperature, max_tokens, timeout_ms,
		retry_limit, fallback_model_name, is_active, created_at, updated_at
		FROM ai_model_presets WHERE id = ? LIMIT 1`, id).
		Scan(&item.ID, &item.PresetCode, &item.PresetName, &item.DefaultModelName, &item.Temperature, &item.MaxTokens,
			&item.TimeoutMS, &item.RetryLimit, &item.FallbackModelName, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) listAIQuotaRules() ([]aiQuotaRuleItem, error) {
	rows, err := a.db.Query(`SELECT id, scope_type, scope_id, biz_module, daily_request_limit, daily_token_limit, monthly_cost_limit,
		is_active, created_at FROM ai_quota_rules ORDER BY is_active DESC, scope_type ASC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiQuotaRuleItem, 0)
	for rows.Next() {
		var (
			item      aiQuotaRuleItem
			costText  sql.NullString
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.ScopeType, &item.ScopeID, &item.BizModule, &item.DailyRequestLimit, &item.DailyTokenLimit,
			&costText, &item.IsActive, &createdAt); err != nil {
			return nil, err
		}
		item.MonthlyCostLimit = parseDecimalText(costText)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIPresetAccessRules() ([]aiPresetAccessRuleItem, error) {
	rows, err := a.db.Query(`SELECT id, subject_type, subject_code, preset_code, effect, created_at
		FROM ai_preset_access_rules ORDER BY created_at DESC, preset_code ASC, subject_type ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiPresetAccessRuleItem, 0)
	for rows.Next() {
		var (
			item      aiPresetAccessRuleItem
			createdAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.SubjectType, &item.SubjectCode, &item.PresetCode, &item.Effect, &createdAt); err != nil {
			return nil, err
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) createAIPresetAccessRule(item aiPresetAccessRuleItem) (*aiPresetAccessRuleItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "ai-access-" + id
	_, err = a.db.Exec(`INSERT INTO ai_preset_access_rules (id, subject_type, subject_code, preset_code, effect, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		item.ID, item.SubjectType, item.SubjectCode, item.PresetCode, item.Effect, now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) createAIQuotaRule(item aiQuotaRuleItem) (*aiQuotaRuleItem, error) {
	now := time.Now().UTC()
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item.ID = "ai-quota-" + id
	_, err = a.db.Exec(`INSERT INTO ai_quota_rules (id, scope_type, scope_id, biz_module, daily_request_limit, daily_token_limit,
		monthly_cost_limit, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.ScopeType, item.ScopeID, item.BizModule, item.DailyRequestLimit, item.DailyTokenLimit, item.MonthlyCostLimit, boolToInt(item.IsActive), now)
	if err != nil {
		return nil, err
	}
	item.CreatedAt = now.Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) createAIRequest(request aiRequestDetail) error {
	now := time.Now().UTC()
	_, err := a.db.Exec(`INSERT INTO ai_requests (id, request_id, client_type, user_id, merchant_id, shop_id, biz_module, biz_id,
		workflow_id, workflow_run_id, node_id, model_preset, model_name, status, stream, output_payload_json,
		started_at, finished_at, latency_ms, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
		compactAIRecordID("ai-request-", request.RequestID), request.RequestID, request.ClientType, request.UserID, request.MerchantID, request.ShopID,
		request.BizModule, request.BizID, request.WorkflowID, request.WorkflowRunID, request.NodeID, request.ModelPreset,
		request.ModelName, request.Status, boolToInt(request.Stream), "{}", now, 0, "", now)
	return err
}

func (a *app) finishAIRequest(requestID, status, modelName, errorMessage string, latencyMS int64, outputPayloadJSON string) error {
	_, err := a.db.Exec(`UPDATE ai_requests
		SET status = ?, model_name = ?, finished_at = ?, latency_ms = ?, error_message = ?, output_payload_json = ?
		WHERE request_id = ?`,
		status, modelName, time.Now().UTC(), latencyMS, errorMessage, outputPayloadJSON, requestID)
	return err
}

func (a *app) createAIUsage(requestID string, usage aiProviderUsage, model aiModelConfigItem) error {
	_, err := a.db.Exec(`INSERT INTO ai_request_usage (id, request_id, prompt_tokens, completion_tokens, total_tokens,
		input_unit_price, output_unit_price, estimated_cost, settlement_cost, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		compactAIRecordID("ai-usage-", requestID), requestID, usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
		model.InputUnitPrice, model.OutputUnitPrice, formatFloatPrice(usage.EstimatedCost), formatFloatPrice(usage.EstimatedCost), time.Now().UTC())
	return err
}

func (a *app) upsertAIUsageDailyStat(request aiRequestDetail, usage aiProviderUsage) error {
	// 日切按北京时间自然日（2026-09-16 口径统一），与管理端「今日」展示一致
	statDate := beijingNow().Format("2006-01-02")
	_, err := a.db.Exec(`INSERT INTO ai_usage_daily_stats (id, stat_date, merchant_id, shop_id, user_id, biz_module, model_name,
		request_count, total_tokens, total_cost, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE request_count = request_count + VALUES(request_count),
			total_tokens = total_tokens + VALUES(total_tokens),
			total_cost = total_cost + VALUES(total_cost)`,
		fmt.Sprintf("ai-stat-%s-%s-%s-%s-%s", statDate, request.MerchantID, request.UserID, request.BizModule, request.ModelName),
		statDate, request.MerchantID, request.ShopID, request.UserID, request.BizModule, request.ModelName, 1, usage.TotalTokens, formatFloatPrice(usage.EstimatedCost), time.Now().UTC())
	return err
}

func (a *app) getAIRequestDetail(requestID, merchantID string, adminView bool) (*aiRequestDetail, error) {
	query := `SELECT r.request_id, r.client_type, r.user_id, r.merchant_id, r.shop_id, r.biz_module, r.biz_id, r.workflow_id,
		r.workflow_run_id, r.node_id, r.model_preset, r.model_name, r.status, r.stream, r.output_payload_json, r.started_at,
		r.finished_at, r.latency_ms, r.error_message, u.prompt_tokens, u.completion_tokens, u.total_tokens, u.estimated_cost
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.request_id = ?`
	args := []interface{}{requestID}
	if !adminView {
		query += " AND r.merchant_id = ?"
		args = append(args, merchantID)
	}
	query += " LIMIT 1"

	var (
		item             aiRequestDetail
		outputPayloadRaw string
		startedAt        time.Time
		finishedAt       sql.NullTime
		promptTokens     sql.NullInt64
		completionTokens sql.NullInt64
		totalTokens      sql.NullInt64
		estimatedCost    sql.NullString
	)
	err := a.db.QueryRow(query, args...).Scan(&item.RequestID, &item.ClientType, &item.UserID, &item.MerchantID, &item.ShopID, &item.BizModule,
		&item.BizID, &item.WorkflowID, &item.WorkflowRunID, &item.NodeID, &item.ModelPreset, &item.ModelName, &item.Status, &item.Stream,
		&outputPayloadRaw, &startedAt, &finishedAt, &item.LatencyMS, &item.ErrorMessage, &promptTokens, &completionTokens, &totalTokens, &estimatedCost)
	if err != nil {
		return nil, err
	}
	item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
	item.FinishedAt = nullTimeToString(finishedAt)
	item.PromptTokens = int(promptTokens.Int64)
	item.CompletionTokens = int(completionTokens.Int64)
	item.TotalTokens = int(totalTokens.Int64)
	item.EstimatedCost = parseDecimalText(estimatedCost)
	if strings.TrimSpace(outputPayloadRaw) != "" && outputPayloadRaw != "{}" {
		payload := map[string]interface{}{}
		if err := jsonUnmarshalNoFail(outputPayloadRaw, &payload); err == nil {
			item.OutputPayload = payload
		}
	}
	return &item, nil
}

type aiRequestListFilter struct {
	Keyword   string
	Status    string
	BizModule string
	Client    string
	UserID    string
	ModelName string
	TimeFrom  time.Time
	TimeTo    time.Time
	Page      int
	PageSize  int
}

type aiRequestListResponse struct {
	Rows         []aiRequestListItem `json:"rows"`
	Total        int                 `json:"total"`
	Page         int                 `json:"page"`
	PageSize     int                 `json:"pageSize"`
	TotalPages   int                 `json:"totalPages"`
	SuccessCount int                 `json:"successCount"`
	FailedCount  int                 `json:"failedCount"`
	TotalCost    string              `json:"totalCost"`
	AvgLatencyMS int64               `json:"avgLatencyMs"`
	P95LatencyMS int64               `json:"p95LatencyMs"`
	ClientTypes  []string            `json:"clientTypes"`
	BizModules   []string            `json:"bizModules"`
	ModelNames   []string            `json:"modelNames"`
}

type aiRequestDetailItem struct {
	RequestID        string                 `json:"requestId"`
	ClientType       string                 `json:"clientType"`
	UserID           string                 `json:"userId"`
	MerchantID       string                 `json:"merchantId"`
	ShopID           string                 `json:"shopId"`
	BizModule        string                 `json:"bizModule"`
	BizID            string                 `json:"bizId"`
	WorkflowID       string                 `json:"workflowId"`
	WorkflowRunID    string                 `json:"workflowRunId"`
	NodeID           string                 `json:"nodeId"`
	ModelPreset      string                 `json:"modelPreset"`
	ModelName        string                 `json:"modelName"`
	Status           string                 `json:"status"`
	Stream           bool                   `json:"stream"`
	OutputPayload    map[string]interface{} `json:"outputPayload"`
	StartedAt        string                 `json:"startedAt"`
	FinishedAt       string                 `json:"finishedAt"`
	LatencyMS        int64                  `json:"latencyMs"`
	ErrorMessage     string                 `json:"errorMessage"`
	CreatedAt        string                 `json:"createdAt"`
	TotalTokens      int                    `json:"totalTokens"`
	PromptTokens     int                    `json:"promptTokens"`
	CompletionTokens int                    `json:"completionTokens"`
	EstimatedCost    string                 `json:"estimatedCost"`
	ProviderCode     string                 `json:"providerCode"`
	APIKeyMasked     string                 `json:"apiKeyMasked"`
}

func (a *app) listAdminAIRequests(filter aiRequestListFilter) (aiRequestListResponse, error) {
	resp := aiRequestListResponse{
		Rows:        make([]aiRequestListItem, 0),
		Page:        filter.Page,
		PageSize:    filter.PageSize,
		ClientTypes: []string{},
		BizModules:  []string{},
		ModelNames:  []string{},
	}
	if resp.PageSize <= 0 {
		resp.PageSize = 20
	}
	if resp.PageSize > 200 {
		resp.PageSize = 200
	}
	if resp.Page <= 0 {
		resp.Page = 1
	}

	// 1) facet 列表：client_types / biz_modules / model_names，用于筛选下拉
	facets := []struct {
		column string
		target *[]string
	}{
		{"client_type", &resp.ClientTypes},
		{"biz_module", &resp.BizModules},
		{"model_name", &resp.ModelNames},
	}
	for _, facet := range facets {
		facetRows, err := a.db.Query(
			fmt.Sprintf(`SELECT DISTINCT %s FROM ai_requests WHERE %s IS NOT NULL AND %s != '' ORDER BY %s LIMIT 200`,
				facet.column, facet.column, facet.column, facet.column))
		if err == nil {
			defer facetRows.Close()
			for facetRows.Next() {
				var v string
				if scanErr := facetRows.Scan(&v); scanErr == nil && v != "" {
					*facet.target = append(*facet.target, v)
				}
			}
		}
	}

	// 2) 主查询 WHERE
	whereSQL, args := buildAIRequestFilterWhere(filter)

	// 3) total count
	if err := a.db.QueryRow("SELECT COUNT(*) FROM ai_requests r "+whereSQL, args...).Scan(&resp.Total); err != nil {
		return resp, err
	}
	if resp.Total == 0 {
		resp.TotalPages = 0
		return resp, nil
	}

	// 4) 主列表
	offset := (resp.Page - 1) * resp.PageSize
	listQuery := `SELECT r.request_id, r.client_type, r.merchant_id, r.shop_id, r.user_id, r.biz_module, r.biz_id,
		r.workflow_id, r.workflow_run_id, r.node_id, r.model_preset, r.model_name,
		r.status, COALESCE(u.total_tokens, 0), COALESCE(u.estimated_cost, '0'),
		COALESCE(u.prompt_tokens, 0), COALESCE(u.completion_tokens, 0),
		r.latency_ms, r.started_at, r.finished_at, r.error_message, r.created_at
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id ` + whereSQL +
		` ORDER BY r.created_at DESC LIMIT ? OFFSET ?`
	listArgs := append([]interface{}{}, args...)
	listArgs = append(listArgs, resp.PageSize, offset)

	listRows, err := a.db.Query(listQuery, listArgs...)
	if err != nil {
		return resp, err
	}
	defer listRows.Close()
	for listRows.Next() {
		var (
			item       aiRequestListItem
			workflowID string
			runID      string
			nodeID     string
			startedAt  time.Time
			finishedAt sql.NullTime
			createdAt  time.Time
		)
		if err := listRows.Scan(
			&item.RequestID,
			&item.ClientType,
			&item.MerchantID,
			&item.ShopID,
			&item.UserID,
			&item.BizModule,
			&item.BizID,
			&workflowID,
			&runID,
			&nodeID,
			&item.ModelPreset,
			&item.ModelName,
			&item.Status,
			&item.TotalTokens,
			&item.EstimatedCost,
			&item.PromptTokens,
			&item.CompletionTokens,
			&item.LatencyMS,
			&startedAt,
			&finishedAt,
			&item.ErrorMessage,
			&createdAt,
		); err != nil {
			return resp, err
		}
		item.WorkflowID = workflowID
		item.WorkflowRunID = runID
		item.NodeID = nodeID
		item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
		item.FinishedAt = nullTimeToString(finishedAt)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		if item.ErrorPreview == "" && item.ErrorMessage != "" {
			item.ErrorPreview = clampString(item.ErrorMessage, 160)
		}
		resp.Rows = append(resp.Rows, item)
	}
	if err := listRows.Err(); err != nil {
		return resp, err
	}

	// 5) 汇总：成功 / 失败 / 总成本 / 平均延迟 / P95
	summaryQuery := `SELECT
		SUM(CASE WHEN r.status = 'succeeded' THEN 1 ELSE 0 END),
		SUM(CASE WHEN r.status = 'failed' THEN 1 ELSE 0 END),
		COALESCE(SUM(CAST(u.estimated_cost AS DECIMAL(18,6))), 0),
		COALESCE(AVG(r.latency_ms), 0)
		FROM ai_requests r LEFT JOIN ai_request_usage u ON u.request_id = r.request_id ` + whereSQL
	var (
		successSum sql.NullFloat64
		failedSum  sql.NullFloat64
		totalCost  sql.NullFloat64
		avgLatency sql.NullFloat64
	)
	if err := a.db.QueryRow(summaryQuery, args...).Scan(&successSum, &failedSum, &totalCost, &avgLatency); err == nil {
		resp.SuccessCount = int(successSum.Float64)
		resp.FailedCount = int(failedSum.Float64)
		resp.TotalCost = fmt.Sprintf("%.6f", totalCost.Float64)
		resp.AvgLatencyMS = int64(avgLatency.Float64)
	}

	// 6) P95 latency — 在结果集里取
	latencyQuery := `SELECT r.latency_ms FROM ai_requests r ` + whereSQL + ` ORDER BY r.latency_ms ASC`
	latencyRows, err := a.db.Query(latencyQuery, args...)
	if err == nil {
		defer latencyRows.Close()
		var latencies []int64
		for latencyRows.Next() {
			var v int64
			if scanErr := latencyRows.Scan(&v); scanErr == nil {
				latencies = append(latencies, v)
			}
		}
		if n := len(latencies); n > 0 {
			idx := int(float64(n) * 0.95)
			if idx >= n {
				idx = n - 1
			}
			resp.P95LatencyMS = latencies[idx]
		}
	}

	// 7) total pages
	if resp.Total > 0 {
		resp.TotalPages = (resp.Total + resp.PageSize - 1) / resp.PageSize
	}
	return resp, nil
}

type aiUserUsageModelItem struct {
	ModelName        string `json:"modelName"`
	RequestCount     int    `json:"requestCount"`
	SuccessCount     int    `json:"successCount"`
	TotalTokens      int64  `json:"totalTokens"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	EstimatedCost    string `json:"estimatedCost"`
}

// listAdminAIUserUsage 按用户聚合各 AI 模型的调用次数与 Token 用量。
func (a *app) listAdminAIUserUsage(userID string) ([]aiUserUsageModelItem, error) {
	query := `SELECT
		COALESCE(NULLIF(r.model_name, ''), '未知'),
		COUNT(*),
		SUM(CASE WHEN r.status = 'succeeded' THEN 1 ELSE 0 END),
		COALESCE(SUM(u.total_tokens), 0),
		COALESCE(SUM(u.prompt_tokens), 0),
		COALESCE(SUM(u.completion_tokens), 0),
		COALESCE(SUM(CAST(u.estimated_cost AS DECIMAL(18,6))), 0)
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.user_id = ?
		GROUP BY COALESCE(NULLIF(r.model_name, ''), '未知')
		ORDER BY request_count DESC`
	rows, err := a.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]aiUserUsageModelItem, 0)
	for rows.Next() {
		var (
			item      aiUserUsageModelItem
			requestSum sql.NullFloat64
			successSum sql.NullFloat64
			cost       sql.NullFloat64
		)
		if err := rows.Scan(&item.ModelName, &requestSum, &successSum,
			&item.TotalTokens, &item.PromptTokens, &item.CompletionTokens, &cost); err != nil {
			return nil, err
		}
		item.RequestCount = int(requestSum.Float64)
		item.SuccessCount = int(successSum.Float64)
		item.EstimatedCost = fmt.Sprintf("%.6f", cost.Float64)
		items = append(items, item)
	}
	return items, rows.Err()
}

// aiUsageWindowSummary 用户维度窗口用量汇总（今日/本月）。
type aiUsageWindowSummary struct {
	Requests int64
	Tokens   int64
}

// listAdminAIUserUsageWindow 按北京时间自然日/月聚合某用户的请求次数与 Token 用量
// （数据源 ai_usage_daily_stats，与额度校验同口径）。
func (a *app) listAdminAIUserUsageWindow(userID string) (aiUsageWindowSummary, aiUsageWindowSummary, error) {
	var today, month aiUsageWindowSummary
	if err := a.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0)
		FROM ai_usage_daily_stats WHERE stat_date = ? AND user_id = ?`,
		beijingNow().Format("2006-01-02"), userID).Scan(&today.Requests, &today.Tokens); err != nil {
		return today, month, err
	}
	if err := a.db.QueryRow(`SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0)
		FROM ai_usage_daily_stats WHERE DATE_FORMAT(stat_date, '%Y-%m') = ? AND user_id = ?`,
		beijingNow().Format("2006-01"), userID).Scan(&month.Requests, &month.Tokens); err != nil {
		return today, month, err
	}
	return today, month, nil
}

func buildAIRequestFilterWhere(filter aiRequestListFilter) (string, []interface{}) {
	clauses := []string{}
	args := []interface{}{}
	if strings.TrimSpace(filter.Status) != "" {
		clauses = append(clauses, "r.status = ?")
		args = append(args, strings.TrimSpace(filter.Status))
	}
	if strings.TrimSpace(filter.BizModule) != "" {
		clauses = append(clauses, "r.biz_module = ?")
		args = append(args, strings.TrimSpace(filter.BizModule))
	}
	if strings.TrimSpace(filter.Client) != "" {
		clauses = append(clauses, "r.client_type = ?")
		args = append(args, strings.TrimSpace(filter.Client))
	}
	if strings.TrimSpace(filter.UserID) != "" {
		clauses = append(clauses, "r.user_id = ?")
		args = append(args, strings.TrimSpace(filter.UserID))
	}
	if strings.TrimSpace(filter.ModelName) != "" {
		clauses = append(clauses, "r.model_name = ?")
		args = append(args, strings.TrimSpace(filter.ModelName))
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		clauses = append(clauses, "(r.request_id LIKE ? OR r.merchant_id LIKE ? OR r.shop_id LIKE ? OR r.user_id LIKE ? OR r.biz_id LIKE ? OR r.model_name LIKE ? OR r.error_message LIKE ?)")
		args = append(args, like, like, like, like, like, like, like)
	}
	if !filter.TimeFrom.IsZero() {
		clauses = append(clauses, "r.created_at >= ?")
		args = append(args, filter.TimeFrom.UTC())
	}
	if !filter.TimeTo.IsZero() {
		clauses = append(clauses, "r.created_at <= ?")
		args = append(args, filter.TimeTo.UTC())
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (a *app) getAdminAIRequestDetail(requestID string) (*aiRequestDetailItem, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return nil, sql.ErrNoRows
	}
	var (
		item          aiRequestDetailItem
		startedAt     time.Time
		finishedAt    sql.NullTime
		createdAt     time.Time
		outputJSON    sql.NullString
		stream        int
		workflowID    string
		runID         string
		nodeID        string
		totalTokens   int
		promptT       int
		compT         int
		estimatedCost string
	)
	err := a.db.QueryRow(`SELECT r.request_id, r.client_type, r.user_id, r.merchant_id, r.shop_id, r.biz_module, r.biz_id,
		r.workflow_id, r.workflow_run_id, r.node_id, r.model_preset, r.model_name,
		r.status, r.stream, r.output_payload_json, r.started_at, r.finished_at, r.latency_ms, r.error_message, r.created_at,
		COALESCE(u.total_tokens, 0), COALESCE(u.prompt_tokens, 0), COALESCE(u.completion_tokens, 0),
		COALESCE(u.estimated_cost, '0')
		FROM ai_requests r
		LEFT JOIN ai_request_usage u ON u.request_id = r.request_id
		WHERE r.request_id = ?`, requestID).Scan(
		&item.RequestID, &item.ClientType, &item.UserID, &item.MerchantID, &item.ShopID, &item.BizModule, &item.BizID,
		&workflowID, &runID, &nodeID, &item.ModelPreset, &item.ModelName,
		&item.Status, &stream, &outputJSON, &startedAt, &finishedAt, &item.LatencyMS, &item.ErrorMessage, &createdAt,
		&totalTokens, &promptT, &compT, &estimatedCost)
	if err != nil {
		return nil, err
	}
	item.WorkflowID = workflowID
	item.WorkflowRunID = runID
	item.NodeID = nodeID
	item.Stream = stream != 0
	item.StartedAt = startedAt.UTC().Format("2006-01-02 15:04:05")
	item.FinishedAt = nullTimeToString(finishedAt)
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.TotalTokens = totalTokens
	item.PromptTokens = promptT
	item.CompletionTokens = compT
	item.EstimatedCost = estimatedCost
	if outputJSON.Valid && strings.TrimSpace(outputJSON.String) != "" && outputJSON.String != "{}" {
		var payload map[string]interface{}
		if json.Unmarshal([]byte(outputJSON.String), &payload) == nil {
			item.OutputPayload = payload
		}
	}
	return &item, nil
}

func (a *app) listMerchantAIUsage(user *merchantUser, shopID string) ([]aiUsageDailyItem, error) {
	query := `SELECT stat_date, merchant_id, shop_id, user_id, biz_module, model_name, request_count, total_tokens, total_cost
		FROM ai_usage_daily_stats WHERE merchant_id = ?`
	args := []interface{}{user.MerchantID}
	if strings.TrimSpace(shopID) != "" {
		query += ` AND shop_id = ?`
		args = append(args, strings.TrimSpace(shopID))
	}
	query += ` ORDER BY stat_date DESC, biz_module ASC, model_name ASC LIMIT 90`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]aiUsageDailyItem, 0)
	for rows.Next() {
		var item aiUsageDailyItem
		if err := rows.Scan(&item.StatDate, &item.MerchantID, &item.ShopID, &item.UserID, &item.BizModule, &item.ModelName, &item.RequestCount, &item.TotalTokens, &item.TotalCost); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listMerchantAIUsageSummary(user *merchantUser, shopID string) (map[string]interface{}, error) {
	rows, err := a.listMerchantAIUsage(user, shopID)
	if err != nil {
		return nil, err
	}
	totalRequests := 0
	totalTokens := 0
	totalCost := 0.0
	for _, item := range rows {
		totalRequests += item.RequestCount
		totalTokens += item.TotalTokens
		totalCost += parseFloatLoose(item.TotalCost)
	}
	return map[string]interface{}{
		"merchantId":   user.MerchantID,
		"shopId":       strings.TrimSpace(shopID),
		"requestCount": totalRequests,
		"totalTokens":  totalTokens,
		"totalCost":    formatFloatPrice(totalCost),
		"dailyRows":    rows,
	}, nil
}

func parseEnvIntLoose(key string, fallback int) int {
	raw := strings.TrimSpace(envOr(key, ""))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseEnvFloatLoose(key string, fallback float64) float64 {
	raw := strings.TrimSpace(envOr(key, ""))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func defaultAIPlatformRiskPolicy() aiPlatformRiskPolicyItem {
	return aiPlatformRiskPolicyItem{
		PolicyCode:               "global_default",
		PolicyName:               "平台 AI 风控策略",
		TokenSoftLimit:           parseEnvIntLoose("AI_PLATFORM_TOKEN_SOFT_LIMIT", 0),
		TokenCriticalLimit:       parseEnvIntLoose("AI_PLATFORM_TOKEN_CRITICAL_LIMIT", 0),
		MonthlyCostSoftLimit:     formatFloatPrice(parseEnvFloatLoose("AI_PLATFORM_MONTHLY_COST_SOFT_LIMIT", 0)),
		MonthlyCostCriticalLimit: formatFloatPrice(parseEnvFloatLoose("AI_PLATFORM_MONTHLY_COST_CRITICAL_LIMIT", 0)),
		RiskDelayMS:              parseEnvIntLoose("AI_PLATFORM_RISK_DELAY_MS", 0),
		LowCostModelName:         strings.TrimSpace(envOr("AI_PLATFORM_LOW_COST_MODEL", "")),
		IsActive:                 true,
		Source:                   "environment",
	}
}

func (a *app) getActiveAIPlatformRiskPolicy() (*aiPlatformRiskPolicyItem, error) {
	var (
		item                aiPlatformRiskPolicyItem
		monthlyCostSoft     sql.NullString
		monthlyCostCritical sql.NullString
		createdAt           time.Time
		updatedAt           time.Time
	)
	err := a.db.QueryRow(`SELECT id, policy_code, policy_name, token_soft_limit, token_critical_limit, monthly_cost_soft_limit,
		monthly_cost_critical_limit, risk_delay_ms, low_cost_model_name, is_active, created_at, updated_at
		FROM ai_platform_risk_policies
		WHERE is_active = 1
		ORDER BY updated_at DESC
		LIMIT 1`).
		Scan(&item.ID, &item.PolicyCode, &item.PolicyName, &item.TokenSoftLimit, &item.TokenCriticalLimit, &monthlyCostSoft,
			&monthlyCostCritical, &item.RiskDelayMS, &item.LowCostModelName, &item.IsActive, &createdAt, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fallback := defaultAIPlatformRiskPolicy()
			return &fallback, nil
		}
		return nil, err
	}
	item.MonthlyCostSoftLimit = parseDecimalText(monthlyCostSoft)
	item.MonthlyCostCriticalLimit = parseDecimalText(monthlyCostCritical)
	item.Source = "database"
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) upsertAIPlatformRiskPolicy(payload aiPlatformRiskPolicyItem) (*aiPlatformRiskPolicyItem, error) {
	now := time.Now().UTC()
	var existingID string
	err := a.db.QueryRow(`SELECT id FROM ai_platform_risk_policies WHERE policy_code = ? LIMIT 1`, fallbackText(strings.TrimSpace(payload.PolicyCode), "global_default")).Scan(&existingID)
	switch {
	case err == nil:
		_, err = a.db.Exec(`UPDATE ai_platform_risk_policies
			SET policy_name = ?, token_soft_limit = ?, token_critical_limit = ?, monthly_cost_soft_limit = ?, monthly_cost_critical_limit = ?,
				risk_delay_ms = ?, low_cost_model_name = ?, is_active = ?, updated_at = ?
			WHERE id = ?`,
			payload.PolicyName, payload.TokenSoftLimit, payload.TokenCriticalLimit, payload.MonthlyCostSoftLimit, payload.MonthlyCostCriticalLimit,
			payload.RiskDelayMS, payload.LowCostModelName, boolToInt(payload.IsActive), now, existingID)
		if err != nil {
			return nil, err
		}
	case errors.Is(err, sql.ErrNoRows):
		token, genErr := randomToken(12)
		if genErr != nil {
			return nil, genErr
		}
		existingID = "ai-risk-policy-" + token
		_, err = a.db.Exec(`INSERT INTO ai_platform_risk_policies (
			id, policy_code, policy_name, token_soft_limit, token_critical_limit, monthly_cost_soft_limit,
			monthly_cost_critical_limit, risk_delay_ms, low_cost_model_name, is_active, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			existingID, payload.PolicyCode, payload.PolicyName, payload.TokenSoftLimit, payload.TokenCriticalLimit,
			payload.MonthlyCostSoftLimit, payload.MonthlyCostCriticalLimit, payload.RiskDelayMS, payload.LowCostModelName,
			boolToInt(payload.IsActive), now, now)
		if err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return a.getActiveAIPlatformRiskPolicy()
}

func buildProviderRuntimeSummary(items []aiProviderRuntimeStatusItem) aiProviderRuntimeSummaryItem {
	summary := aiProviderRuntimeSummaryItem{TotalProviders: len(items)}
	for _, item := range items {
		if item.Ready {
			summary.ReadyProviders++
		}
		if item.Status == "missing_api_key" {
			summary.MissingAPIKeyProviders++
		}
		if item.Status == "missing_base_url" {
			summary.MissingBaseURLProviders++
		}
		if strings.TrimSpace(item.TokenBalance) != "" || strings.TrimSpace(item.CreditBalance) != "" {
			summary.BalanceConfiguredProviders++
		}
	}
	return summary
}

func buildAIUsageOverviewCards(stats *aiAdminUsageStatistic) []aiUsageOverviewCardItem {
	return []aiUsageOverviewCardItem{
		{Key: "monthly_tokens", Title: "本月 Token", Value: strconv.Itoa(stats.MonthlyTokens), Hint: "平台累计 Token 使用量", Status: stats.RiskDecision.Level},
		{Key: "monthly_cost", Title: "本月成本", Value: stats.MonthlyCost, Hint: "平台累计 AI 成本", Status: stats.RiskDecision.Level},
		{Key: "today_tokens", Title: "今日 Token", Value: strconv.Itoa(stats.TodayTokens), Hint: "今日累计 Token 使用量", Status: "info"},
		{Key: "today_requests", Title: "今日请求数", Value: strconv.Itoa(stats.TodayRequestCount), Hint: "今日累计 AI 请求数", Status: "info"},
		{Key: "ready_providers", Title: "可用 Provider", Value: strconv.Itoa(stats.RuntimeSummary.ReadyProviders), Hint: "当前已就绪的真实 Provider 数量", Status: "ready"},
		{Key: "risk_action", Title: "当前风控动作", Value: fallbackText(stats.RiskDecision.Action, "allow"), Hint: stats.RiskDecision.Message, Status: stats.RiskDecision.Level},
	}
}

func normalizeAIPlatformRiskPolicyPayload(payload aiPlatformRiskPolicyItem) aiPlatformRiskPolicyItem {
	payload.PolicyCode = fallbackText(strings.TrimSpace(payload.PolicyCode), "global_default")
	payload.PolicyName = fallbackText(strings.TrimSpace(payload.PolicyName), "平台 AI 风控策略")
	payload.MonthlyCostSoftLimit = formatFloatPrice(parseFloatLoose(payload.MonthlyCostSoftLimit))
	payload.MonthlyCostCriticalLimit = formatFloatPrice(parseFloatLoose(payload.MonthlyCostCriticalLimit))
	payload.LowCostModelName = strings.TrimSpace(payload.LowCostModelName)
	payload.IsActive = true
	return payload
}

func (a *app) listUsageDimensions(query string, args ...interface{}) ([]aiUsageDimensionItem, error) {
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]aiUsageDimensionItem, 0)
	for rows.Next() {
		var (
			item      aiUsageDimensionItem
			totalCost sql.NullString
		)
		if err := rows.Scan(&item.Dimension, &item.RequestCount, &item.TotalTokens, &totalCost); err != nil {
			return nil, err
		}
		item.TotalCost = parseDecimalText(totalCost)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) listAIProviderRuntimeStatus() ([]aiProviderRuntimeStatusItem, error) {
	models, err := a.listAIModelConfigs()
	if err != nil {
		return nil, err
	}
	keys, err := a.listAIProviderAPIKeys("", nil)
	if err != nil {
		return nil, err
	}
	providerOrder := []string{"deepseek", "minimax", "openai", "siliconflow", "openrouter", "openai_compatible"}
	seen := map[string]bool{}
	groupedModels := map[string][]string{}
	groupedActiveCount := map[string]int{}
	groupedKeyCount := map[string]int{}
	groupedKeyBaseURL := map[string]string{}
	for _, item := range models {
		code := strings.TrimSpace(item.ProviderCode)
		if code == "" {
			continue
		}
		if !seen[code] {
			providerOrder = append(providerOrder, code)
			seen[code] = true
		}
		if item.IsActive {
			groupedActiveCount[code]++
			groupedModels[code] = append(groupedModels[code], item.ModelName)
		}
	}
	for _, item := range keys {
		code := strings.TrimSpace(item.ProviderCode)
		if code == "" {
			continue
		}
		if !seen[code] {
			providerOrder = append(providerOrder, code)
			seen[code] = true
		}
		if item.IsActive {
			groupedKeyCount[code]++
			if groupedKeyBaseURL[code] == "" && strings.TrimSpace(item.BaseURL) != "" {
				groupedKeyBaseURL[code] = strings.TrimSpace(item.BaseURL)
			}
		}
	}
	items := make([]aiProviderRuntimeStatusItem, 0, len(providerOrder))
	known := map[string]bool{}
	for _, providerCode := range providerOrder {
		if strings.TrimSpace(providerCode) == "" || known[providerCode] {
			continue
		}
		known[providerCode] = true
		envCode := providerEnvCode(providerCode)
		baseURL := strings.TrimSpace(envOr("AI_PROVIDER_"+envCode+"_BASE_URL", ""))
		if baseURL == "" && groupedKeyBaseURL[providerCode] != "" {
			baseURL = groupedKeyBaseURL[providerCode]
		}
		if baseURL == "" {
			baseURL = providerDefaultBaseURL(providerCode)
		}
		apiKey := strings.TrimSpace(envOr("AI_PROVIDER_"+envCode+"_API_KEY", ""))
		if apiKey == "" && (providerCode == "openai_compatible" || providerCode == "") {
			apiKey = strings.TrimSpace(envOr("AI_RELAY_API_KEY", ""))
		}
		apiKeyConfigured := groupedKeyCount[providerCode] > 0 || strings.TrimSpace(apiKey) != ""
		timeoutMS := parseEnvIntLoose("AI_PROVIDER_"+envCode+"_TIMEOUT_MS", int(a.aiRelay.defaultTimeout/time.Millisecond))
		status := "ready"
		message := "provider runtime ready"
		ready := true
		switch {
		case strings.TrimSpace(baseURL) == "":
			status = "missing_base_url"
			message = "缺少 BASE_URL"
			ready = false
		case !apiKeyConfigured:
			status = "missing_api_key"
			message = "缺少 API_KEY"
			ready = false
		case groupedKeyCount[providerCode] > 0:
			message = fmt.Sprintf("已配置 %d 把 API Key，按优先级自动轮换", groupedKeyCount[providerCode])
		}
		items = append(items, aiProviderRuntimeStatusItem{
			ProviderCode:     providerCode,
			BaseURL:          baseURL,
			TimeoutMS:        timeoutMS,
			APIKeyConfigured: apiKeyConfigured,
			Ready:            ready,
			Status:           status,
			Message:          message,
			ActiveModelCount: groupedActiveCount[providerCode],
			ActiveModels:     groupedModels[providerCode],
			TokenBalance:     strings.TrimSpace(envOr("AI_PROVIDER_"+envCode+"_TOKEN_BALANCE", "")),
			CreditBalance:    strings.TrimSpace(envOr("AI_PROVIDER_"+envCode+"_CREDIT_BALANCE", "")),
			BalanceUpdatedAt: strings.TrimSpace(envOr("AI_PROVIDER_"+envCode+"_BALANCE_UPDATED_AT", "")),
		})
	}
	return items, nil
}

func (a *app) buildPlatformAIRiskDecision(policy aiPlatformRiskPolicyItem, monthlyTokens int, monthlyCost float64) aiQuotaCheckResult {
	softTokenLimit := policy.TokenSoftLimit
	criticalTokenLimit := policy.TokenCriticalLimit
	softCostLimit := parseFloatLoose(policy.MonthlyCostSoftLimit)
	criticalCostLimit := parseFloatLoose(policy.MonthlyCostCriticalLimit)
	delayMS := policy.RiskDelayMS
	lowCostModel := strings.TrimSpace(policy.LowCostModelName)
	decision := aiQuotaCheckResult{
		Allowed: true,
		Level:   "normal",
		Action:  "allow",
		Message: "平台 AI 运行正常",
	}
	switch {
	case criticalTokenLimit > 0 && monthlyTokens >= criticalTokenLimit:
		decision.Allowed = false
		decision.Level = "critical"
		decision.Action = "switch_model_delay"
		decision.Message = "平台月度 Token 使用已达到严重阈值，建议切换低成本模型并进入延迟风控"
		decision.DelayMS = delayMS
		decision.RecommendedModelName = lowCostModel
		decision.TriggeredMetric = "monthly_tokens"
		decision.CurrentValue = strconv.Itoa(monthlyTokens)
		decision.ThresholdValue = strconv.Itoa(criticalTokenLimit)
	case criticalCostLimit > 0 && monthlyCost >= criticalCostLimit:
		decision.Allowed = false
		decision.Level = "critical"
		decision.Action = "switch_model_delay"
		decision.Message = "平台月度成本已达到严重阈值，建议切换低成本模型并进入延迟风控"
		decision.DelayMS = delayMS
		decision.RecommendedModelName = lowCostModel
		decision.TriggeredMetric = "monthly_cost"
		decision.CurrentValue = formatFloatPrice(monthlyCost)
		decision.ThresholdValue = formatFloatPrice(criticalCostLimit)
	case softTokenLimit > 0 && monthlyTokens >= softTokenLimit:
		decision.Allowed = false
		decision.Level = "warn"
		decision.Action = "switch_model"
		decision.Message = "平台月度 Token 使用已达到预警阈值，建议切换低成本模型"
		decision.RecommendedModelName = lowCostModel
		decision.TriggeredMetric = "monthly_tokens"
		decision.CurrentValue = strconv.Itoa(monthlyTokens)
		decision.ThresholdValue = strconv.Itoa(softTokenLimit)
	case softCostLimit > 0 && monthlyCost >= softCostLimit:
		decision.Allowed = false
		decision.Level = "warn"
		decision.Action = "switch_model"
		decision.Message = "平台月度成本已达到预警阈值，建议切换低成本模型"
		decision.RecommendedModelName = lowCostModel
		decision.TriggeredMetric = "monthly_cost"
		decision.CurrentValue = formatFloatPrice(monthlyCost)
		decision.ThresholdValue = formatFloatPrice(softCostLimit)
	}
	return decision
}

func (a *app) listAdminAIUsageStatistics(shopID string) (*aiAdminUsageStatistic, error) {
	stats := &aiAdminUsageStatistic{ShopID: strings.TrimSpace(shopID)}
	baseWhere := ""
	args := make([]interface{}, 0, 1)
	if stats.ShopID != "" {
		baseWhere = ` WHERE shop_id = ?`
		args = append(args, stats.ShopID)
	}
	err := a.db.QueryRow(`SELECT COUNT(DISTINCT merchant_id), COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats`+baseWhere, args...).
		Scan(&stats.MerchantCount, &stats.RequestCount, &stats.TotalTokens, &stats.TotalCost)
	if err != nil {
		return nil, err
	}
	// 今日/本月按北京时间自然日（2026-09-16 口径统一）
	today := beijingNow().Format("2006-01-02")
	monthStart := beijingNow().Format("2006-01")
	todayArgs := []interface{}{today}
	todayQuery := `SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats WHERE stat_date = ?`
	if stats.ShopID != "" {
		todayQuery += ` AND shop_id = ?`
		todayArgs = append(todayArgs, stats.ShopID)
	}
	if err := a.db.QueryRow(todayQuery, todayArgs...).
		Scan(&stats.TodayRequestCount, &stats.TodayTokens, &stats.TodayCost); err != nil {
		return nil, err
	}
	monthArgs := []interface{}{monthStart}
	monthQuery := `SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats WHERE DATE_FORMAT(stat_date, '%Y-%m') = ?`
	if stats.ShopID != "" {
		monthQuery += ` AND shop_id = ?`
		monthArgs = append(monthArgs, stats.ShopID)
	}
	if err := a.db.QueryRow(monthQuery, monthArgs...).
		Scan(&stats.MonthlyRequestCount, &stats.MonthlyTokens, &stats.MonthlyCost); err != nil {
		return nil, err
	}
	listArgs := make([]interface{}, 0, 1)
	listQuery := `SELECT stat_date, merchant_id, shop_id, user_id, biz_module, model_name, request_count, total_tokens, total_cost
		FROM ai_usage_daily_stats`
	if stats.ShopID != "" {
		listQuery += ` WHERE shop_id = ?`
		listArgs = append(listArgs, stats.ShopID)
	}
	listQuery += ` ORDER BY stat_date DESC, total_tokens DESC LIMIT 100`
	rows, err := a.db.Query(listQuery, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stats.ByBizModule = make([]aiUsageDailyItem, 0)
	for rows.Next() {
		var item aiUsageDailyItem
		if err := rows.Scan(&item.StatDate, &item.MerchantID, &item.ShopID, &item.UserID, &item.BizModule, &item.ModelName, &item.RequestCount, &item.TotalTokens, &item.TotalCost); err != nil {
			return nil, err
		}
		stats.ByBizModule = append(stats.ByBizModule, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byBizModuleSummaryQuery := `SELECT biz_module AS dimension, COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats WHERE DATE_FORMAT(stat_date, '%Y-%m') = ?`
	byBizModuleSummaryArgs := []interface{}{monthStart}
	if stats.ShopID != "" {
		byBizModuleSummaryQuery += ` AND shop_id = ?`
		byBizModuleSummaryArgs = append(byBizModuleSummaryArgs, stats.ShopID)
	}
	byBizModuleSummaryQuery += ` GROUP BY biz_module ORDER BY SUM(total_tokens) DESC LIMIT 20`
	if stats.ByBizModuleSummary, err = a.listUsageDimensions(byBizModuleSummaryQuery, byBizModuleSummaryArgs...); err != nil {
		return nil, err
	}
	byModelQuery := `SELECT model_name AS dimension, COALESCE(SUM(request_count), 0), COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats WHERE DATE_FORMAT(stat_date, '%Y-%m') = ?`
	byModelArgs := []interface{}{monthStart}
	if stats.ShopID != "" {
		byModelQuery += ` AND shop_id = ?`
		byModelArgs = append(byModelArgs, stats.ShopID)
	}
	byModelQuery += ` GROUP BY model_name ORDER BY SUM(total_tokens) DESC LIMIT 20`
	if stats.ByModel, err = a.listUsageDimensions(byModelQuery, byModelArgs...); err != nil {
		return nil, err
	}
	byProviderQuery := `SELECT COALESCE(m.provider_code, 'unknown') AS dimension,
		COALESCE(SUM(s.request_count), 0), COALESCE(SUM(s.total_tokens), 0), COALESCE(SUM(s.total_cost), 0)
		FROM ai_usage_daily_stats s
		LEFT JOIN ai_model_configs m ON m.model_name = s.model_name
		WHERE DATE_FORMAT(s.stat_date, '%Y-%m') = ?`
	byProviderArgs := []interface{}{monthStart}
	if stats.ShopID != "" {
		byProviderQuery += ` AND s.shop_id = ?`
		byProviderArgs = append(byProviderArgs, stats.ShopID)
	}
	byProviderQuery += `
		GROUP BY COALESCE(m.provider_code, 'unknown')
		ORDER BY SUM(s.total_tokens) DESC LIMIT 20`
	if stats.ByProvider, err = a.listUsageDimensions(byProviderQuery, byProviderArgs...); err != nil {
		return nil, err
	}
	if stats.ProviderRuntime, err = a.listAIProviderRuntimeStatus(); err != nil {
		return nil, err
	}
	stats.RuntimeSummary = buildProviderRuntimeSummary(stats.ProviderRuntime)
	policy, err := a.getActiveAIPlatformRiskPolicy()
	if err != nil {
		return nil, err
	}
	stats.RiskPolicy = *policy
	stats.RiskDecision = a.buildPlatformAIRiskDecision(*policy, stats.MonthlyTokens, parseFloatLoose(stats.MonthlyCost))
	stats.OverviewCards = buildAIUsageOverviewCards(stats)
	return stats, nil
}

func (a *app) checkAIQuota(user *merchantUser, bizModule string) (*aiQuotaCheckResult, error) {
	_ = user
	_ = bizModule
	monthStart := beijingNow().Format("2006-01")
	var (
		monthlyTokens int
		monthlyCost   sql.NullString
	)
	if err := a.db.QueryRow(`SELECT COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM ai_usage_daily_stats WHERE DATE_FORMAT(stat_date, '%Y-%m') = ?`, monthStart).
		Scan(&monthlyTokens, &monthlyCost); err != nil {
		return nil, err
	}
	policy, err := a.getActiveAIPlatformRiskPolicy()
	if err != nil {
		return nil, err
	}
	decision := a.buildPlatformAIRiskDecision(*policy, monthlyTokens, parseFloatLoose(parseDecimalText(monthlyCost)))
	return &decision, nil
}

func (a *app) checkAIPresetAccess(user *merchantUser, presetCode string) (*aiPresetAccessCheckResult, error) {
	rows, err := a.db.Query(`SELECT id, subject_type, subject_code, effect
		FROM ai_preset_access_rules
		WHERE preset_code = ?
		  AND (
			(subject_type = 'merchant_user' AND subject_code = ?) OR
			(subject_type = 'merchant' AND subject_code = ?) OR
			(subject_type = 'merchant_role' AND subject_code = ?)
		  )
		ORDER BY FIELD(subject_type, 'merchant_user', 'merchant', 'merchant_role'), FIELD(effect, 'deny', 'allow')`,
		presetCode, user.ID, user.MerchantID, user.RoleCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var rule aiPresetAccessRuleItem
		if err := rows.Scan(&rule.ID, &rule.SubjectType, &rule.SubjectCode, &rule.Effect); err != nil {
			return nil, err
		}
		if rule.Effect == "deny" {
			return &aiPresetAccessCheckResult{
				Allowed: false,
				RuleID:  rule.ID,
				Message: "当前账号无权使用该 AI 预设",
			}, nil
		}
		if rule.Effect == "allow" {
			return &aiPresetAccessCheckResult{
				Allowed: true,
				RuleID:  rule.ID,
			}, nil
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &aiPresetAccessCheckResult{
		Allowed: false,
		Message: "当前账号未开通该 AI 预设",
	}, nil
}

func parseFloatLoose(value string) float64 {
	var result float64
	fmt.Sscanf(strings.TrimSpace(value), "%f", &result)
	return result
}

func jsonUnmarshalNoFail(text string, target interface{}) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	return decoder.Decode(target)
}
