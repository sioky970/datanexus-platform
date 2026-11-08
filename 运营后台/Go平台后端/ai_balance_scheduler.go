package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// aiProviderAPIKeyBalanceCheck 是一次余额查询的中间结果；HTTP 和调度器共用。
type aiProviderAPIKeyBalanceCheck struct {
	KeyID        string
	KeyName      string
	ProviderCode string
	BaseURL      string
	APIKey       string
	Threshold    float64

	Success      bool
	Supported    bool
	Status       string // ok / low / exhausted / error / unsupported
	TotalBalance float64
	Currency     string
	Balances     []aiProviderBalanceItem
	IsAvailable  bool
	StatusCode   int
	LatencyMS    int64
	ErrorMessage string
	Endpoint     string
	QueriedAt    time.Time
}

// queryAIProviderAPIKeyBalance 调用一次 provider 余额端点，返回规整后的检查结果。
// 不写库、不审计日志，调用方负责持久化与审计。
func (a *app) queryAIProviderAPIKeyBalance(ctx context.Context, keyID, keyName, providerCode, apiKey, baseURL string, threshold float64) aiProviderAPIKeyBalanceCheck {
	check := aiProviderAPIKeyBalanceCheck{
		KeyID:        keyID,
		KeyName:      keyName,
		ProviderCode: providerCode,
		BaseURL:      baseURL,
		APIKey:       apiKey,
		Threshold:    threshold,
		QueriedAt:    time.Now().UTC(),
		Status:       "error",
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = providerDefaultBaseURL(providerCode)
		check.BaseURL = baseURL
	}

	route, ok := aiProviderBalanceRoutes[strings.ToLower(strings.TrimSpace(providerCode))]
	if !ok || route.Method == "" {
		check.Supported = false
		check.Status = "unsupported"
		check.ErrorMessage = fallbackText(route.Note, "该 provider 当前未登记余额查询端点")
		return check
	}
	check.Supported = true
	check.Endpoint = route.Note
	endpoint := strings.TrimRight(baseURL, "/") + route.Path

	request, err := http.NewRequestWithContext(ctx, route.Method, endpoint, nil)
	if err != nil {
		check.ErrorMessage = err.Error()
		return check
	}
	if route.AuthMode == "bearer" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	request.Header.Set("Accept", "application/json")

	httpClient := &http.Client{Timeout: 12 * time.Second}
	startedAt := time.Now()
	response, err := httpClient.Do(request)
	if err != nil {
		check.ErrorMessage = err.Error()
		return check
	}
	defer response.Body.Close()
	bodyBytes, _ := io.ReadAll(response.Body)
	check.StatusCode = response.StatusCode
	check.LatencyMS = time.Since(startedAt).Milliseconds()

	if response.StatusCode >= 400 {
		check.ErrorMessage = fmt.Sprintf("HTTP %d: %s", response.StatusCode, clampString(string(bodyBytes), 240))
		return check
	}

	check.Success = true
	check.IsAvailable = parseProviderIsAvailable(providerCode, bodyBytes)
	balances := parseProviderBalance(providerCode, bodyBytes)
	if balances == nil {
		balances = []aiProviderBalanceItem{}
	}
	check.Balances = balances
	if len(balances) > 0 {
		check.TotalBalance = parseBalanceAmount(balances[0].TotalBalance)
		check.Currency = strings.TrimSpace(balances[0].Currency)
	}

	switch {
	case check.TotalBalance <= 0:
		check.Status = "exhausted"
	case threshold > 0 && check.TotalBalance <= threshold:
		check.Status = "low"
	default:
		check.Status = "ok"
	}
	return check
}

// parseBalanceAmount 把 provider 返回的字符串余额解析为 float64。
func parseBalanceAmount(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if value, err := strconv.ParseFloat(raw, 64); err == nil {
		return value
	}
	return 0
}

// persistAIProviderAPIKeyBalance 把一次余额检查写入快照表并刷新 key 缓存字段。
func (a *app) persistAIProviderAPIKeyBalance(check aiProviderAPIKeyBalanceCheck, source string) error {
	if check.KeyID == "" {
		return errors.New("balance snapshot keyId required")
	}
	token, err := randomToken(12)
	if err != nil {
		return err
	}
	snapshotID := "ai-balance-" + token
	now := check.QueriedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	currency := strings.TrimSpace(check.Currency)
	if currency == "" && len(check.Balances) > 0 {
		currency = strings.TrimSpace(check.Balances[0].Currency)
	}

	if _, err := a.db.Exec(`INSERT INTO ai_provider_api_key_balance_snapshots (
		id, key_id, provider_code, total_balance, currency, success, status, error_message, latency_ms, source, queried_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		snapshotID,
		check.KeyID,
		strings.TrimSpace(check.ProviderCode),
		check.TotalBalance,
		currency,
		boolToInt(check.Success),
		check.Status,
		clampString(check.ErrorMessage, 240),
		check.LatencyMS,
		fallbackText(source, "manual"),
		now,
	); err != nil {
		return err
	}

	_, err = a.db.Exec(`UPDATE ai_provider_api_keys
		SET last_balance_total = ?, last_balance_currency = ?, last_balance_status = ?, last_balance_at = ?, last_balance_error = ?
		WHERE id = ?`,
		check.TotalBalance,
		currency,
		check.Status,
		now,
		clampString(check.ErrorMessage, 240),
		check.KeyID,
	)
	return err
}

// refreshAllAIProviderAPIKeyBalances 拉取所有启用主用 key 的余额，写入快照并刷新缓存。
// 仅对"主用 Key + 启用"的项执行；备用 key 不参与周期刷新。
func (a *app) refreshAllAIProviderAPIKeyBalances(ctx context.Context, source string) {
	if a.db == nil {
		return
	}
	rows, err := a.db.Query(`SELECT id, provider_code, key_name, api_key_value, base_url, low_balance_threshold
		FROM ai_provider_api_keys
		WHERE is_active = 1 AND is_backup = 0`)
	if err != nil {
		log.Printf("[balance-scheduler] query keys failed: %v", err)
		return
	}
	defer rows.Close()
	type keyRow struct {
		id        string
		provider  string
		keyName   string
		apiKey    string
		baseURL   string
		threshold float64
	}
	var keys []keyRow
	for rows.Next() {
		var (
			id        string
			provider  string
			keyName   string
			apiKey    string
			baseURL   string
			threshold float64
		)
		if err := rows.Scan(&id, &provider, &keyName, &apiKey, &baseURL, &threshold); err != nil {
			log.Printf("[balance-scheduler] scan key failed: %v", err)
			continue
		}
		keys = append(keys, keyRow{id: id, provider: provider, keyName: keyName, apiKey: apiKey, baseURL: baseURL, threshold: threshold})
	}
	rows.Close()

	if len(keys) == 0 {
		return
	}

	log.Printf("[balance-scheduler] refresh start: %d keys (source=%s)", len(keys), source)
	var (
		mu         sync.Mutex
		okCount    int
		lowCount   int
		errCount   int
		unsupCount int
	)

	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, k := range keys {
		wg.Add(1)
		go func(k keyRow) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			requestCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			check := a.queryAIProviderAPIKeyBalance(requestCtx, k.id, k.keyName, k.provider, k.apiKey, k.baseURL, k.threshold)
			if err := a.persistAIProviderAPIKeyBalance(check, source); err != nil {
				log.Printf("[balance-scheduler] persist failed key=%s err=%v", k.id, err)
			}
			mu.Lock()
			switch check.Status {
			case "ok":
				okCount++
			case "low":
				lowCount++
			case "error":
				errCount++
			case "unsupported":
				unsupCount++
			}
			mu.Unlock()
		}(k)
	}
	wg.Wait()
	log.Printf("[balance-scheduler] refresh done: ok=%d low=%d err=%d unsup=%d (source=%s)", okCount, lowCount, errCount, unsupCount, source)
}

// startAIProviderAPIKeyBalanceScheduler 启动后台 goroutine，每分钟检查一次；
// 当分钟为 0（整点）时刷新所有启用主用 Key 的余额。
func (a *app) startAIProviderAPIKeyBalanceScheduler(ctx context.Context) {
	go func() {
		// 启动后 8s 先做一次初始同步，避免冷启动期间页面空白
		select {
		case <-ctx.Done():
			return
		case <-time.After(8 * time.Second):
		}
		a.refreshAllAIProviderAPIKeyBalances(ctx, "scheduler-initial")

		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		lastHour := -1
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if now.Minute() != 0 {
					continue
				}
				if now.Hour() == lastHour {
					continue
				}
				lastHour = now.Hour()
				a.refreshAllAIProviderAPIKeyBalances(ctx, "scheduler-hourly")
			}
		}
	}()
}