package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ─── SKU 监控 ──────────────────────────────────────────
//
// 本模块为「SKU 监控」页面提供数据。用户输入京东 SKU（或商品 URL），
// 后端通过 HTTP 抓取京东商品页 <title> 获取商品标题，并据此模拟
// 「竞争指数」等实时变化指标。数据以折线图呈现，支持历史回溯。
//
// 指标设计说明（合规）：
//   不直接展示京东搜索排名，而是以 0-100 的「竞争指数」表示排名竞争力。
//   指数越高代表搜索竞争力越强，实时变化，符合合规要求。
//
// 核心指标：
//   1. 竞争指数   — 综合搜索排名竞争力
//   2. 搜索曝光指数 — 搜索结果曝光强度
//   3. 流量指数   — 商品页访问流量强度

// ─── 类型定义 ───

// skuMonitorLiveEntry 单个 SKU 的实时模拟状态
type skuMonitorLiveEntry struct {
	SKU              string
	ProductTitle     string
	BaseIndex        float64 // 由标题派生的基准指数（40-85）
	CompetitionIndex float64 // 当前竞争指数（5-98）
	SearchIndex      float64 // 当前搜索曝光指数
	TrafficIndex     float64 // 当前流量指数
	Trend            float64 // 慢速随机漂移趋势
	LastUpdated      time.Time
}

// skuMonitorLiveState 全局实时状态（所有用户共享，按 SKU 键）
type skuMonitorLiveState struct {
	entries map[string]*skuMonitorLiveEntry
	mu      sync.RWMutex
	r       *rand.Rand
}

// ─── SKU 输入解析 ───

var (
	jdSkuURLRegex   = regexp.MustCompile(`item\.jd\.com/(\d+)`)
	jdSkuNumberRegex = regexp.MustCompile(`^\d{6,}$`)
	titleRegex       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	ogTitleRegex     = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:title["'][^>]+content=["'](.*?)["']`)
)

// extractSkuFromInput 从用户输入（URL 或纯 SKU 字符串）中提取 SKU ID
func extractSkuFromInput(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", fmt.Errorf("输入不能为空")
	}

	// 匹配京东商品 URL：https://item.jd.com/100007455319.html
	if matches := jdSkuURLRegex.FindStringSubmatch(input); len(matches) > 1 {
		return matches[1], nil
	}

	// 匹配纯 SKU 数字（至少 6 位）
	if jdSkuNumberRegex.MatchString(input) {
		return input, nil
	}

	// 兜底：从输入中提取最长的连续数字串
	numRegex := regexp.MustCompile(`(\d{6,})`)
	if matches := numRegex.FindStringSubmatch(input); len(matches) > 1 {
		return matches[1], nil
	}

	return "", fmt.Errorf("无法从输入中提取 SKU: %s", input)
}

// buildJdUrl 由 SKU 构建京东商品页 URL
func buildJdUrl(sku string) string {
	return fmt.Sprintf("https://item.jd.com/%s.html", sku)
}

// ─── 京东商品标题抓取 ───

// fetchJDProductTitle 通过 HTTP GET 抓取京东商品页，解析 <title> 获取商品标题。
// 使用浏览器 User-Agent 模拟正常访问。失败时返回错误。
func fetchJDProductTitle(sku string) (string, error) {
	url := buildJdUrl(sku)

	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// 最多跟随 3 次重定向
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("创建请求失败: %w", err)
	}

	// 模拟浏览器请求头
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求京东页面失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("京东返回状态码: %d", resp.StatusCode)
	}

	// 限制读取大小（京东页面通常 < 500KB）
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", fmt.Errorf("读取页面内容失败: %w", err)
	}

	htmlContent := string(body)

	// 尝试 og:title meta 标签（更干净）
	if matches := ogTitleRegex.FindStringSubmatch(htmlContent); len(matches) > 1 {
		title := cleanJdTitle(strings.TrimSpace(matches[1]))
		if title != "" {
			return title, nil
		}
	}

	// 回退到 <title> 标签
	if matches := titleRegex.FindStringSubmatch(htmlContent); len(matches) > 1 {
		title := cleanJdTitle(strings.TrimSpace(matches[1]))
		if title != "" {
			return title, nil
		}
	}

	return "", fmt.Errorf("无法从页面中提取商品标题")
}

// cleanJdTitle 清理京东标题中的通用后缀和 HTML 实体
func cleanJdTitle(title string) string {
	// 去除常见京东后缀
	suffixes := []string{" - 京东", "-京东", " - JD.com", "-JD.com", " - 京东(JD.COM)", "【行情 报价 价格 评测】- 京东"}
	for _, s := range suffixes {
		title = strings.TrimSuffix(title, s)
	}

	// 通用清理：去除尾部的【...】价格类后缀
	title = regexp.MustCompile(`【.*?】\s*$`).ReplaceAllString(title, "")
	title = regexp.MustCompile(`-?\s*京东.*$`).ReplaceAllString(title, "")

	// HTML 实体解码
	title = strings.ReplaceAll(title, "&amp;", "&")
	title = strings.ReplaceAll(title, "&nbsp;", " ")
	title = strings.ReplaceAll(title, "&quot;", "\"")
	title = strings.ReplaceAll(title, "&#39;", "'")
	title = strings.ReplaceAll(title, "&lt;", "<")
	title = strings.ReplaceAll(title, "&gt;", ">")

	title = strings.TrimSpace(title)
	return title
}

// ─── 竞争指数基准计算 ───

// skuBaseIndex 由商品标题派生确定性的基准竞争指数（40-85）。
// 同一标题返回相同基准，不同标题返回不同基准。
func skuBaseIndex(title string) float64 {
	if title == "" {
		return 50.0
	}

	// 用标题的 hex 摘要做确定性哈希
	h := md5Hex(title)
	// 取前 8 字符作为 uint64
	hashVal, err := strconv.ParseUint(h[:8], 16, 64)
	if err != nil {
		hashVal = uint64(len(title))
	}
	base := 45.0 + float64(hashVal%31) // 45-76

	// 标题长度因子：长标题关键词覆盖更好
	titleLen := len([]rune(title))
	switch {
	case titleLen > 40:
		base += 5
	case titleLen > 25:
		base += 3
	}

	// 关键词丰富度因子
	keywordCount := strings.Count(title, " ") + strings.Count(title, "·") + strings.Count(title, "/")
	if keywordCount > 4 {
		base += 3
	}

	if base > 85 {
		base = 85
	}
	if base < 40 {
		base = 40
	}
	return base
}

// md5Hex 返回字符串的 MD5 十六进制摘要
func md5Hex(s string) string {
	h := simpleHash(s)
	return h
}

// simpleHash 简单确定性哈希（不引入 crypto/md5 依赖，用 FNV 变体）
func simpleHash(s string) string {
	var h uint64 = 14695981039346656037 // FNV offset
	for _, c := range s {
		h ^= uint64(c)
		h *= 1099511628211 // FNV prime
	}
	return fmt.Sprintf("%016x", h)
}

// skuHourFactors 24 小时竞争指数强度因子（与电商流量曲线一致）
var skuHourFactors = [24]float64{
	0.50, 0.40, 0.35, 0.35, 0.40, 0.50, // 0-5 凌晨谷底
	0.70, 0.85, 0.95, 1.05, // 6-9 早晨上升
	1.10, 1.05, 0.95, // 10-12 上午高峰
	0.90, 1.00, // 13-14 午后
	1.10, 1.15, 1.10, // 15-17 下午高峰
	1.10, 1.20, 1.30, 1.35, // 18-21 晚间黄金
	1.15, 0.80, // 22-23 深夜回落
}

// ─── 实时状态管理 ───

// initSkuMonitorSimulator 初始化 SKU 监控实时模拟器。
// 从 DB 加载所有活跃 SKU，启动 1min 循环（推进指数 + 立即入库）。
func (a *app) initSkuMonitorSimulator() {
	a.skuMonitorState = &skuMonitorLiveState{
		entries: map[string]*skuMonitorLiveEntry{},
		r:       rand.New(rand.NewSource(time.Now().UnixNano() + 9999)),
	}

	// 从 DB 加载所有活跃 SKU（去重，跨用户共享）
	rows, err := a.db.Query(
		"SELECT sku, product_title FROM industry_sku_monitors WHERE status = 'active'",
	)
	if err != nil {
		log.Printf("[industry_backend] 加载SKU监控列表失败: %v", err)
	} else {
		seen := map[string]bool{}
		defer rows.Close()
		for rows.Next() {
			var sku, title string
			if err := rows.Scan(&sku, &title); err == nil {
				if !seen[sku] {
					seen[sku] = true
					a.addSkuToLiveState(sku, title)
				}
			}
		}
	}

	count := 0
	a.skuMonitorState.mu.RLock()
	count = len(a.skuMonitorState.entries)
	a.skuMonitorState.mu.RUnlock()

	go a.runSkuMonitorSimulator()

	log.Printf("[industry_backend] SKU监控实时模拟器已启动 (1min 更新+入库, 已加载 %d 个SKU)", count)
}

// addSkuToLiveState 添加 SKU 到实时状态（如已存在则更新标题）
func (a *app) addSkuToLiveState(sku, title string) {
	a.skuMonitorState.mu.Lock()
	defer a.skuMonitorState.mu.Unlock()

	if entry, exists := a.skuMonitorState.entries[sku]; exists {
		// 已存在，仅更新标题（标题可能因重新抓取而变化）
		if title != "" && title != entry.ProductTitle {
			entry.ProductTitle = title
			entry.BaseIndex = skuBaseIndex(title)
		}
		return
	}

	base := skuBaseIndex(title)
	a.skuMonitorState.entries[sku] = &skuMonitorLiveEntry{
		SKU:              sku,
		ProductTitle:     title,
		BaseIndex:        base,
		CompetitionIndex: base,
		SearchIndex:      base * 0.92,
		TrafficIndex:     base * 0.85,
		Trend:            0,
		LastUpdated:      cstNow(),
	}
}

// runSkuMonitorSimulator 每 1 分钟推进实时指数并立即入库
func (a *app) runSkuMonitorSimulator() {
	tk := time.NewTicker(1 * time.Minute)
	defer tk.Stop()

	for range tk.C {
		now := cstNow()
		hour := now.Hour()
		hf := skuHourFactors[hour]

		// 更新所有 SKU 的实时指数，并收集用于入库的快照
		entries := make([]*skuMonitorLiveEntry, 0, len(a.skuMonitorState.entries))
		a.skuMonitorState.mu.Lock()
		for _, entry := range a.skuMonitorState.entries {
			r := a.skuMonitorState.r

			// 目标值 = 基准 × 小时因子
			compTarget := entry.BaseIndex * hf
			searchTarget := entry.BaseIndex * 0.92 * hf
			trafficTarget := entry.BaseIndex * 0.85 * hf

			// 均值回归 + 抖动 + 趋势漂移（步长放大，适配 1 分钟周期）
			entry.CompetitionIndex += (compTarget-entry.CompetitionIndex)*0.35 + (r.Float64()-0.5)*3.6 + entry.Trend*0.30
			entry.SearchIndex += (searchTarget-entry.SearchIndex)*0.35 + (r.Float64()-0.5)*3.0 + entry.Trend*0.24
			entry.TrafficIndex += (trafficTarget-entry.TrafficIndex)*0.35 + (r.Float64()-0.5)*3.2 + entry.Trend*0.20

			// 更新趋势（慢速随机游走）
			entry.Trend += (r.Float64() - 0.5) * 0.12
			if entry.Trend > 1.0 {
				entry.Trend = 1.0
			}
			if entry.Trend < -1.0 {
				entry.Trend = -1.0
			}

			// 钳制到合理范围
			entry.CompetitionIndex = clampFloat(entry.CompetitionIndex, 5, 98)
			entry.SearchIndex = clampFloat(entry.SearchIndex, 5, 98)
			entry.TrafficIndex = clampFloat(entry.TrafficIndex, 5, 98)

			entry.LastUpdated = now
			entries = append(entries, entry)
		}
		a.skuMonitorState.mu.Unlock()

		// 立即将更新后的指数入库
		for _, e := range entries {
			_, err := a.db.Exec(
				`INSERT INTO industry_sku_monitor_data (id, sku, competition_index, search_index, traffic_index, recorded_at, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				newIndustryID(), e.SKU, e.CompetitionIndex, e.SearchIndex, e.TrafficIndex, now, now,
			)
			if err != nil {
				log.Printf("[industry_backend] SKU监控数据入库失败 (sku=%s): %v", e.SKU, err)
			}
		}

		// 清理超过 7 天的旧数据
		if _, err := a.db.Exec("DELETE FROM industry_sku_monitor_data WHERE recorded_at < DATE_SUB(NOW(), INTERVAL 7 DAY)"); err != nil {
			log.Printf("[industry_backend] 清理旧SKU监控数据失败: %v", err)
		}
	}
}

// clampFloat 将 v 钳制到 [min, max]
func clampFloat(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// ─── API 处理函数 ───

// handleUserSkuMonitor GET(列表) / POST(添加) / DELETE(删除)
func (a *app) handleUserSkuMonitor(w http.ResponseWriter, r *http.Request, u *industryUser) {
	switch r.Method {
	case http.MethodGet:
		a.listSkuMonitors(w, r, u)
	case http.MethodPost:
		a.addSkuMonitor(w, r, u)
	case http.MethodDelete:
		a.deleteSkuMonitor(w, r, u)
	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET / POST / DELETE", 40500)
	}
}

// listSkuMonitors 返回用户的 SKU 监控列表（含实时指数）
func (a *app) listSkuMonitors(w http.ResponseWriter, r *http.Request, u *industryUser) {
	rows, err := a.db.Query(
		`SELECT id, sku, url, product_title, DATE_FORMAT(title_updated_at, '%Y-%m-%d %H:%i:%s'),
		        status, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s')
		 FROM industry_sku_monitors WHERE user_id = ? AND status = 'active' ORDER BY created_at ASC`,
		u.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询SKU监控列表失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	type listItem struct {
		ID               string  `json:"id"`
		SKU              string  `json:"sku"`
		URL              string  `json:"url"`
		ProductTitle     string  `json:"productTitle"`
		TitleUpdatedAt   *string `json:"titleUpdatedAt"`
		Status           string  `json:"status"`
		CompetitionIndex float64 `json:"competitionIndex"`
		SearchIndex      float64 `json:"searchIndex"`
		TrafficIndex     float64 `json:"trafficIndex"`
		CreatedAt        string  `json:"createdAt"`
	}

	items := []listItem{}
	for rows.Next() {
		var item listItem
		var titleUpdatedAt sql.NullString
		if err := rows.Scan(&item.ID, &item.SKU, &item.URL, &item.ProductTitle, &titleUpdatedAt, &item.Status, &item.CreatedAt); err != nil {
			continue
		}
		if titleUpdatedAt.Valid {
			item.TitleUpdatedAt = &titleUpdatedAt.String
		}

		// 从实时状态获取当前指数
		a.skuMonitorState.mu.RLock()
		if entry, ok := a.skuMonitorState.entries[item.SKU]; ok {
			item.CompetitionIndex = round2(entry.CompetitionIndex)
			item.SearchIndex = round2(entry.SearchIndex)
			item.TrafficIndex = round2(entry.TrafficIndex)
		} else {
			// 不在实时状态中，用基准值
			base := skuBaseIndex(item.ProductTitle)
			item.CompetitionIndex = base
			item.SearchIndex = base * 0.92
			item.TrafficIndex = base * 0.85
		}
		a.skuMonitorState.mu.RUnlock()

		items = append(items, item)
	}

	writeSuccess(w, map[string]interface{}{
		"items": items,
		"total": len(items),
	})
}

// addSkuMonitor 添加 SKU 监控（输入 SKU 或 URL，后端抓取标题）
func (a *app) addSkuMonitor(w http.ResponseWriter, r *http.Request, u *industryUser) {
	var req struct {
		SKU string `json:"sku"`
		URL string `json:"url"`
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取请求体失败", 40001)
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error(), 40001)
		return
	}

	// 从输入中提取 SKU
	input := req.SKU
	if input == "" {
		input = req.URL
	}
	sku, err := extractSkuFromInput(input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}

	// 检查是否已监控
	var existingID string
	err = a.db.QueryRow(
		"SELECT id FROM industry_sku_monitors WHERE user_id = ? AND sku = ? AND status = 'active'",
		u.ID, sku,
	).Scan(&existingID)
	if err == nil {
		writeError(w, http.StatusConflict, "该SKU已在监控中", 40901)
		return
	}
	if err != sql.ErrNoRows {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}

	// 抓取京东商品标题
	title, fetchErr := fetchJDProductTitle(sku)
	titleFetched := fetchErr == nil && title != ""
	if !titleFetched {
		// 抓取失败，使用 SKU 作为占位标题
		title = fmt.Sprintf("京东商品 %s", sku)
		log.Printf("[industry_backend] SKU %s 标题抓取失败: %v (使用占位标题)", sku, fetchErr)
	}

	jdURL := buildJdUrl(sku)
	now := time.Now().UTC()
	id := newIndustryID()

	// UPSERT：如果 (user_id, sku) 已存在（含软删除记录），则重新激活并更新标题与监控起始时间；
	// 否则插入新记录。避免软删除后重新添加时的唯一键冲突。
	_, err = a.db.Exec(
		`INSERT INTO industry_sku_monitors (id, user_id, sku, url, product_title, title_updated_at, monitor_started_at, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?, ?)
		 ON DUPLICATE KEY UPDATE url = VALUES(url), product_title = VALUES(product_title), title_updated_at = VALUES(title_updated_at), monitor_started_at = VALUES(monitor_started_at), status = 'active', updated_at = VALUES(updated_at)`,
		id, u.ID, sku, jdURL, title, now, now, now, now,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存SKU监控失败: "+err.Error(), 50001)
		return
	}

	// UPSERT 后查询实际 ID（更新场景下 ID 不会变，但保险起见统一查询）
	var actualID string
	err = a.db.QueryRow(
		"SELECT id FROM industry_sku_monitors WHERE user_id = ? AND sku = ?",
		u.ID, sku,
	).Scan(&actualID)
	if err != nil {
		actualID = id
	}

	// 添加到实时状态
	a.addSkuToLiveState(sku, title)

	// 立即存档一个初始数据点，确保折线图从添加时刻开始就有数据
	a.skuMonitorState.mu.RLock()
	if entry, ok := a.skuMonitorState.entries[sku]; ok {
		nowCST := cstNow()
		_, _ = a.db.Exec(
			`INSERT INTO industry_sku_monitor_data (id, sku, competition_index, search_index, traffic_index, recorded_at, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			newIndustryID(), sku, entry.CompetitionIndex, entry.SearchIndex, entry.TrafficIndex, nowCST, nowCST,
		)
	}
	a.skuMonitorState.mu.RUnlock()

	log.Printf("[industry_backend] 用户 %s 添加SKU监控: sku=%s title=%q (标题抓取: %v)",
		u.Username, sku, title, titleFetched)

	writeSuccess(w, map[string]interface{}{
		"id":              actualID,
		"sku":             sku,
		"url":             jdURL,
		"productTitle":    title,
		"titleFetched":    titleFetched,
		"titleFetchError": func() string { if fetchErr != nil { return fetchErr.Error() }; return "" }(),
		"status":          "active",
	})
}

// deleteSkuMonitor 删除 SKU 监控
func (a *app) deleteSkuMonitor(w http.ResponseWriter, r *http.Request, u *industryUser) {
	monitorID := r.URL.Query().Get("id")
	if monitorID == "" {
		writeError(w, http.StatusBadRequest, "缺少 id 参数", 40001)
		return
	}

	result, err := a.db.Exec(
		"UPDATE industry_sku_monitors SET status = 'deleted', updated_at = ? WHERE id = ? AND user_id = ?",
		time.Now().UTC(), monitorID, u.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除失败: "+err.Error(), 50001)
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "监控记录不存在", 40401)
		return
	}

	log.Printf("[industry_backend] 用户 %s 删除SKU监控: id=%s", u.Username, monitorID)
	writeSuccess(w, map[string]interface{}{"success": true})
}

// handleUserSkuMonitorData GET /api/user/sku-monitor/data — 获取历史数据（折线图用）
func (a *app) handleUserSkuMonitorData(w http.ResponseWriter, r *http.Request, u *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	sku := r.URL.Query().Get("sku")
	if sku == "" {
		writeError(w, http.StatusBadRequest, "缺少 sku 参数", 40001)
		return
	}

	// 验证该 SKU 属于当前用户，同时获取监控起始时间
	var productTitle string
	var monitorStarted sql.NullTime
	err := a.db.QueryRow(
		"SELECT product_title, COALESCE(monitor_started_at, created_at) FROM industry_sku_monitors WHERE user_id = ? AND sku = ? AND status = 'active' LIMIT 1",
		u.ID, sku,
	).Scan(&productTitle, &monitorStarted)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "未监控该SKU", 40401)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}

	hours := 24
	if h := r.URL.Query().Get("hours"); h != "" {
		if v, err := strconv.Atoi(h); err == nil && v > 0 && v <= 168 {
			hours = v
		}
	}

	// 数据时间范围：取「时间窗口起点」和「监控起始时间」的较晚者
	// 确保只返回从用户添加 SKU 那一刻起的数据，不包含之前残留的旧数据
	since := cstNow().Add(-time.Duration(hours) * time.Hour)
	if monitorStarted.Valid && monitorStarted.Time.After(since) {
		since = monitorStarted.Time
	}

	rows, err := a.db.Query(
		`SELECT competition_index, search_index, traffic_index,
		        DATE_FORMAT(recorded_at, '%Y-%m-%d %H:%i:%s')
		 FROM industry_sku_monitor_data
		 WHERE sku = ? AND recorded_at >= ?
		 ORDER BY recorded_at ASC`,
		sku, since,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询历史数据失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	type dataPoint struct {
		RecordedAt       string  `json:"recordedAt"`
		CompetitionIndex float64 `json:"competitionIndex"`
		SearchIndex      float64 `json:"searchIndex"`
		TrafficIndex     float64 `json:"trafficIndex"`
	}

	points := []dataPoint{}
	for rows.Next() {
		var p dataPoint
		if err := rows.Scan(&p.CompetitionIndex, &p.SearchIndex, &p.TrafficIndex, &p.RecordedAt); err != nil {
			continue
		}
		p.CompetitionIndex = round2(p.CompetitionIndex)
		p.SearchIndex = round2(p.SearchIndex)
		p.TrafficIndex = round2(p.TrafficIndex)
		points = append(points, p)
	}

	// 如果历史数据不足（刚添加的SKU），补充当前实时值作为起始点
	if len(points) == 0 {
		a.skuMonitorState.mu.RLock()
		if entry, ok := a.skuMonitorState.entries[sku]; ok {
			points = append(points, dataPoint{
				RecordedAt:       cstNow().Format("2006-01-02 15:04:05"),
				CompetitionIndex: round2(entry.CompetitionIndex),
				SearchIndex:      round2(entry.SearchIndex),
				TrafficIndex:     round2(entry.TrafficIndex),
			})
		}
		a.skuMonitorState.mu.RUnlock()
	}

	writeSuccess(w, map[string]interface{}{
		"sku":          sku,
		"productTitle": productTitle,
		"hours":        hours,
		"points":       points,
	})
}

// handleUserSkuMonitorLive GET /api/user/sku-monitor/live — 获取实时指数
func (a *app) handleUserSkuMonitorLive(w http.ResponseWriter, r *http.Request, u *industryUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	// 查询用户的所有活跃 SKU
	rows, err := a.db.Query(
		"SELECT sku, product_title FROM industry_sku_monitors WHERE user_id = ? AND status = 'active'",
		u.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	type liveItem struct {
		SKU              string  `json:"sku"`
		ProductTitle     string  `json:"productTitle"`
		CompetitionIndex float64 `json:"competitionIndex"`
		SearchIndex      float64 `json:"searchIndex"`
		TrafficIndex     float64 `json:"trafficIndex"`
		LastUpdated      string  `json:"lastUpdated"`
	}

	items := []liveItem{}
	for rows.Next() {
		var sku, title string
		if err := rows.Scan(&sku, &title); err != nil {
			continue
		}

		item := liveItem{SKU: sku, ProductTitle: title}

		a.skuMonitorState.mu.RLock()
		if entry, ok := a.skuMonitorState.entries[sku]; ok {
			item.CompetitionIndex = round2(entry.CompetitionIndex)
			item.SearchIndex = round2(entry.SearchIndex)
			item.TrafficIndex = round2(entry.TrafficIndex)
			item.LastUpdated = entry.LastUpdated.Format("2006-01-02 15:04:05")
		} else {
			base := skuBaseIndex(title)
			item.CompetitionIndex = base
			item.SearchIndex = base * 0.92
			item.TrafficIndex = base * 0.85
			item.LastUpdated = cstNow().Format("2006-01-02 15:04:05")
		}
		a.skuMonitorState.mu.RUnlock()

		items = append(items, item)
	}

	writeSuccess(w, map[string]interface{}{
		"items": items,
		"total": len(items),
		"now":   cstNow().Format("2006-01-02 15:04:05"),
	})
}

// handleUserSkuMonitorRefresh POST /api/user/sku-monitor/refresh — 重新抓取商品标题
func (a *app) handleUserSkuMonitorRefresh(w http.ResponseWriter, r *http.Request, u *industryUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	monitorID := r.URL.Query().Get("id")
	if monitorID == "" {
		writeError(w, http.StatusBadRequest, "缺少 id 参数", 40001)
		return
	}

	var sku string
	err := a.db.QueryRow(
		"SELECT sku FROM industry_sku_monitors WHERE id = ? AND user_id = ? AND status = 'active'",
		monitorID, u.ID,
	).Scan(&sku)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "监控记录不存在", 40401)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}

	// 重新抓取标题
	title, fetchErr := fetchJDProductTitle(sku)
	titleFetched := fetchErr == nil && title != ""
	if !titleFetched {
		writeError(w, http.StatusBadGateway, "标题抓取失败: "+fmt.Sprintf("%v", fetchErr), 50201)
		return
	}

	now := time.Now().UTC()
	_, err = a.db.Exec(
		"UPDATE industry_sku_monitors SET product_title = ?, title_updated_at = ?, updated_at = ? WHERE id = ?",
		title, now, now, monitorID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "更新标题失败: "+err.Error(), 50001)
		return
	}

	// 更新实时状态中的标题
	a.addSkuToLiveState(sku, title)

	log.Printf("[industry_backend] 用户 %s 刷新SKU标题: sku=%s title=%q", u.Username, sku, title)

	writeSuccess(w, map[string]interface{}{
		"id":           monitorID,
		"sku":          sku,
		"productTitle": title,
		"titleFetched": titleFetched,
	})
}
