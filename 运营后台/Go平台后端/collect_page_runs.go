// =====================================================================
// collect_page_runs.go 页级采集台账与补采（Phase 2）
// ---------------------------------------------------------------------
// 背景：采集流程组按页面逐页执行，单页失败此前仅计入 run 的 pages_result_json，
// 缺页当日数据成洞，次日每日采集只采「昨日」，历史缺页永远不会被补上。
// 本文件落地页级落库与补采闭环：
//   ① 页级落库：采集上报一个页面结果（handleCollectFlowRunPage）即 UPSERT
//      collect_page_runs 台账（每商户 × 每数据日 × 每页面一行，含失败次数）。
//   ② 补采待办：GET /api/collect-flow/retry-pending 与 /api/uploads/flow/retry-pending
//      按台账返回「失败且未达重试上限」的页面清单（按商户+日期分组），客户端通道
//      定时拉取并入队补采任务（trigger=retry，仅定向重采缺页）。
//   ③ 定向重采依据：GET /api/collect-flow/daily-pages 与 /api/uploads/flow/daily-pages
//      返回某商户某数据日的期望页面、已成功页（含归类结果）与失败页，补采运行把既有成功页
//      与新采集页合并后重新提交 ocr-summary，保证日报覆盖当日全量页面。
//   ④ 触发门控：flow_daily 入库时若当日仍存在待补页，暂不构建行业榜单快照、
//      不触发数据准备编排，待补采完成后（完整提交）再触发，避免用残缺数据
//      生成报告、补采完成后又重复重建（浪费 AI 额度）。
// 中断自愈：运行心跳超时（超过 collectRunHeartbeatWindow 无任何页面上报仍 running）
// 或以 failed 结束时，把「流程组期望但从未上报结果」的页面补记为台账失败行，
// 使中断运行也能进入补采候选。
// =====================================================================

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// collectPageRetryMaxAttempts 默认重试上限：单页累计失败达该次数后不再进入补采候选
//（可在 retry-pending 接口用 maxAttempts 参数覆盖）。
const collectPageRetryMaxAttempts = 3

// collectRunHeartbeatWindow 采集 run「活跃」心跳窗口：重复触发闸门拦截与残留收口
// 共用同一口径。客户端每上报一个页面结果都会刷新 collect_flow_runs.updated_at，
// 超过该窗口无任何上报即视为中断（客户端崩溃/退出且未调用 /finish）。
const collectRunHeartbeatWindow = 30 * time.Minute

// collectRunReapScanInterval 残留 run 巡检扫描间隔。
const collectRunReapScanInterval = time.Minute

// collectRunReapAfter 收口阈值：比闸门窗口提前一个扫描周期，保证闸门放行时残留
// run 一定已被置为 failed，不会出现「闸门已放行但记录仍是 running」的不一致。
const collectRunReapAfter = collectRunHeartbeatWindow - collectRunReapScanInterval

// isLedgerPage 判断页面是否应计入页级台账（即是否属于「昨日流程组页面」）。
// 快照类附加页与昨日流程组页面的补采无关，不入台账（失败也不阻断补采门控）：
//   - jdm_home：旧版京麦首页实时快照（历史数据兼容排除）；
//   - overview：商智新版经营概览最近一天快照（jdsz.jd.com，点「天」维度自落地
//     最近完整数据日，无「昨日」日期选择交互，补采语义不适用）。
func isLedgerPage(url, pageType string) bool {
	pt := strings.TrimSpace(pageType)
	if strings.EqualFold(pt, "jdm_home") || strings.EqualFold(pt, "overview") {
		return false
	}
	u := strings.ToLower(url)
	if strings.Contains(u, "shop.jd.com/jdm/home") || strings.Contains(u, "jdsz.jd.com/szweb/view/index/home.html") {
		return false
	}
	return true
}

// upsertCollectPageRun 页级结果落库（辅助台账，失败仅记日志不影响主流程）。
// 失败上报使 retry_count +1（首次插入即为 1），成功/跳过上报清零。
// status=skipped：页面按业务判定跳过（未设置细分行业、未开通/无权限等），不计失败、
// 不进补采候选（补采候选仅取 status='failed'）。
func (a *app) upsertCollectPageRun(merchantID, shopID, factDate, flowCode, runID string, seq int, url, pageType, status, errMsg string) {
	merchantID = strings.TrimSpace(merchantID)
	factDate = normalizeDate10(factDate)
	url = strings.TrimSpace(url)
	if merchantID == "" || factDate == "" || url == "" || len(url) > 512 {
		return
	}
	if status != "success" && status != "failed" && status != "skipped" {
		status = "failed"
	}
	retryStart := 0
	if status == "failed" {
		retryStart = 1
	}
	now := time.Now().UTC()
	_, err := a.db.Exec(`INSERT INTO collect_page_runs
		(merchant_id, shop_id, fact_date, flow_code, page_url, page_type, seq, status, error_message, retry_count, last_run_id, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE
			shop_id = VALUES(shop_id),
			flow_code = VALUES(flow_code),
			page_type = VALUES(page_type),
			seq = VALUES(seq),
			status = VALUES(status),
			error_message = VALUES(error_message),
			retry_count = IF(VALUES(status) = 'failed', retry_count + 1, 0),
			last_run_id = VALUES(last_run_id),
			updated_at = VALUES(updated_at)`,
		merchantID, shopID, factDate, flowCode, url, pageType, seq, status,
		truncateRunes(errMsg, 500), retryStart, runID, now, now)
	if err != nil {
		log.Printf("[collect_page_runs] 页级结果落库失败 merchant=%s date=%s url=%s: %v", merchantID, factDate, url, err)
	}
}

// hasPendingRetryPages 判断某商户某数据日是否仍有待补采页（failed 且失败次数未达上限）。
// 查询异常时返回 false（放行），保持既有触发行为不受台账故障影响。
func (a *app) hasPendingRetryPages(merchantID, factDate string) bool {
	var n int
	err := a.db.QueryRow(`SELECT COUNT(*) FROM collect_page_runs
		WHERE merchant_id = ? AND fact_date = ? AND status = 'failed' AND retry_count < ?`,
		merchantID, normalizeDate10(factDate), collectPageRetryMaxAttempts).Scan(&n)
	if err != nil {
		return false
	}
	return n > 0
}

// collectPageCounts 统计某商户某数据日台账页数快照（总数/成功/失败）。
func (a *app) collectPageCounts(merchantID, factDate string) (total, success, failed int) {
	var t, s, f sql.NullInt64
	err := a.db.QueryRow(`SELECT COUNT(*), SUM(status = 'success'), SUM(status = 'failed')
		FROM collect_page_runs WHERE merchant_id = ? AND fact_date = ?`,
		merchantID, normalizeDate10(factDate)).Scan(&t, &s, &f)
	if err != nil {
		return 0, 0, 0
	}
	return int(t.Int64), int(s.Int64), int(f.Int64)
}

// backfillMissingPagesForRun 运行中断自愈：把「流程组期望但该运行从未上报结果」的
// 页面补记为台账失败行（error=RUN_ABORTED），使中断运行也进入补采候选。
// 流程组按 run 的 flow_code 解析（已发布版本优先，其次任意状态最新版本）。
func (a *app) backfillMissingPagesForRun(runID string) {
	var merchantID, shopID, factDate, flowCode string
	var pagesJSON []byte
	err := a.db.QueryRow(`SELECT merchant_id, shop_id, fact_date, flow_code, pages_result_json
		FROM collect_flow_runs WHERE id = ?`, runID).Scan(&merchantID, &shopID, &factDate, &flowCode, &pagesJSON)
	if err != nil {
		return
	}
	factDate = normalizeDate10(factDate)
	if merchantID == "" || factDate == "" {
		return
	}
	flow := a.findCollectFlowByCode(flowCode)
	if flow == nil {
		return
	}
	expected := flowPagesOf(flow)
	if len(expected) == 0 {
		return
	}
	reported := make(map[string]bool)
	var pages []map[string]interface{}
	if len(pagesJSON) > 0 {
		_ = json.Unmarshal(pagesJSON, &pages)
	}
	for _, p := range pages {
		if u := strOrEmpty(p["url"]); u != "" {
			reported[u] = true
		}
	}
	n := 0
	for _, fp := range expected {
		if reported[fp.URL] || !isLedgerPage(fp.URL, fp.PageType) {
			continue
		}
		a.upsertCollectPageRun(merchantID, shopID, factDate, flowCode, runID,
			fp.Seq, fp.URL, fp.PageType, "failed", "RUN_ABORTED:运行中断，该页未上报采集结果")
		n++
	}
	if n > 0 {
		log.Printf("[collect_page_runs] 运行中断自愈：run=%s 补记 %d 个未上报页为失败（进入补采候选）", runID, n)
	}
}

// startCollectRunReaper 后台定时收口残留 running run（每分钟扫描一次）。
// 与采集闸门共用 collectRunHeartbeatWindow 口径，不再依赖客户端调用 retry-pending
// 才惰性执行——客户端崩溃后即使再不发起任何请求，残留记录也会被主动收口。
func (a *app) startCollectRunReaper(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(collectRunReapScanInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.reapStaleCollectRuns()
			}
		}
	}()
}

// reapStaleCollectRuns 把「updated_at 超过收口阈值仍 running」的运行判定中断：
// 先补记缺失页台账（进入补采候选），再置 failed 并按最后一次页面上报写可读原因。
func (a *app) reapStaleCollectRuns() {
	cutoff := time.Now().UTC().Add(-collectRunReapAfter)
	rows, err := a.db.Query(`SELECT id, COALESCE(pages_result_json, ''),
		TIMESTAMPDIFF(MINUTE, updated_at, UTC_TIMESTAMP())
		FROM collect_flow_runs
		WHERE status = 'running' AND updated_at < ?`, cutoff)
	if err != nil {
		log.Printf("[collect_page_runs] 残留 run 巡检查询失败: %v", err)
		return
	}
	type staleRun struct {
		id       string
		pages    string
		idleMins int
	}
	var list []staleRun
	for rows.Next() {
		var s staleRun
		if err := rows.Scan(&s.id, &s.pages, &s.idleMins); err == nil {
			list = append(list, s)
		}
	}
	rows.Close()
	for _, s := range list {
		reason := collectRunCloseReason(s.pages, s.idleMins)
		a.backfillMissingPagesForRun(s.id)
		now := time.Now().UTC()
		res, err := a.db.Exec(`UPDATE collect_flow_runs
			SET status = 'failed', error_message = ?, finished_at = ?, updated_at = ?
			WHERE id = ? AND status = 'running'`, reason, now, now, s.id)
		if err != nil {
			log.Printf("[collect_page_runs] 残留 run 收口失败 run=%s: %v", s.id, err)
			continue
		}
		if n, _ := res.RowsAffected(); n == 0 {
			// 已被 /finish 正常收尾或并发收口，无需处理
			continue
		}
		log.Printf("[collect_page_runs] 残留 run 收口 run=%s 静默=%d分钟 依据=%s", s.id, s.idleMins, reason)
	}
}

// collectRunCloseReason 依据最后一次页面上报生成收口原因，便于用户与运维定位。
// 最后一次上报即为失败页 → COLLECT_ABORTED（可指出具体页与错误）；
// 无任何页面上报 / 最后一次为成功 → RUN_TIMEOUT（纯静默）。
func collectRunCloseReason(pagesJSON string, idleMins int) string {
	last := lastReportedPage(pagesJSON)
	if last == nil {
		return fmt.Sprintf("RUN_TIMEOUT:运行中 %d 分钟无任何页面上报，判定中断", idleMins)
	}
	seq := int(numOrZero(last["seq"]))
	status := strings.TrimSpace(strOrEmpty(last["status"]))
	if status == "failed" {
		errText := truncateRunes(strings.TrimSpace(strOrEmpty(last["error"])), 160)
		if errText == "" {
			errText = "未返回错误详情"
		}
		return fmt.Sprintf("COLLECT_ABORTED:第 %d 页采集失败（%s）后客户端静默 %d 分钟无上报，判定中断", seq, errText, idleMins)
	}
	return fmt.Sprintf("RUN_TIMEOUT:最后一次页面上报（第 %d 页 %s）后静默 %d 分钟无上报，判定中断", seq, status, idleMins)
}

// lastReportedPage 取 pages_result_json 中 seq 最大的一条（即最后一次页面上报）。
func lastReportedPage(pagesJSON string) map[string]interface{} {
	if strings.TrimSpace(pagesJSON) == "" {
		return nil
	}
	var list []map[string]interface{}
	if err := json.Unmarshal([]byte(pagesJSON), &list); err != nil || len(list) == 0 {
		return nil
	}
	best := list[0]
	bestSeq := numOrZero(best["seq"])
	for _, it := range list[1:] {
		if s := numOrZero(it["seq"]); s >= bestSeq {
			best, bestSeq = it, s
		}
	}
	return best
}

// findCollectFlowByCode 按 flow_code 查找流程组（已发布版本优先，其次任意状态最新版本）。
func (a *app) findCollectFlowByCode(code string) *collectFlowGroup {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	if f, err := a.getPublishedCollectFlowByCode(code); err == nil && f != nil {
		return f
	}
	list, err := a.listCollectFlowGroups("")
	if err != nil {
		return nil
	}
	for i := range list {
		if list[i].FlowCode == code {
			return &list[i]
		}
	}
	return nil
}

// flowPagesOf 解析流程组页面定义数组。
func flowPagesOf(f *collectFlowGroup) []flowPage {
	if f == nil {
		return nil
	}
	out := make([]flowPage, 0, len(f.Pages))
	for _, raw := range f.Pages {
		var fp flowPage
		if json.Unmarshal(raw, &fp) == nil && strings.TrimSpace(fp.URL) != "" {
			out = append(out, fp)
		}
	}
	return out
}

// ---- 一次性回填 ----

// backfillCollectPageRuns 一次性回填（collect_page_runs 为空表时执行）：把存量
// collect_flow_runs.pages_result_json 页级结果展开为台账行，存量失败页自动进入补采候选。
// UPSERT 幂等，回填中断重跑安全。
func backfillCollectPageRuns(db *sql.DB) error {
	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM collect_page_runs`).Scan(&total); err != nil {
		return err
	}
	if total > 0 {
		return nil
	}
	rows, err := db.Query(`SELECT id, merchant_id, shop_id, fact_date, flow_code, pages_result_json
		FROM collect_flow_runs WHERE status IN ('success','failed')`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type ledgerRow struct {
		merchantID, shopID, factDate, flowCode, runID string
		seq                                           int
		url, pageType, status, errMsg                 string
	}
	var batch []ledgerRow
	for rows.Next() {
		var runID, merchantID, shopID, factDate, flowCode string
		var pagesJSON []byte
		if err := rows.Scan(&runID, &merchantID, &shopID, &factDate, &flowCode, &pagesJSON); err != nil {
			return err
		}
		factDate = normalizeDate10(factDate)
		if merchantID == "" || factDate == "" {
			continue
		}
		var pages []map[string]interface{}
		if len(pagesJSON) > 0 {
			_ = json.Unmarshal(pagesJSON, &pages)
		}
		for _, p := range pages {
			url := strOrEmpty(p["url"])
			st := strOrEmpty(p["status"])
			if url == "" || (st != "success" && st != "failed") || !isLedgerPage(url, strOrEmpty(p["pageType"])) {
				continue
			}
			seq := 0
			if f, ok := p["seq"].(float64); ok {
				seq = int(f)
			}
			batch = append(batch, ledgerRow{
				merchantID: merchantID, shopID: shopID, factDate: factDate, flowCode: flowCode, runID: runID,
				seq: seq, url: url, pageType: strOrEmpty(p["pageType"]), status: st,
				errMsg: truncateRunes(strOrEmpty(p["error"]), 500),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(batch) == 0 {
		return nil
	}
	now := time.Now().UTC()
	var inserted int
	for _, b := range batch {
		retryStart := 0
		if b.status == "failed" {
			retryStart = 1
		}
		_, err := db.Exec(`INSERT INTO collect_page_runs
			(merchant_id, shop_id, fact_date, flow_code, page_url, page_type, seq, status, error_message, retry_count, last_run_id, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON DUPLICATE KEY UPDATE updated_at = VALUES(updated_at)`,
			b.merchantID, b.shopID, b.factDate, b.flowCode, b.url, b.pageType, b.seq, b.status,
			b.errMsg, retryStart, b.runID, now, now)
		if err != nil {
			return err
		}
		inserted++
	}
	log.Printf("[collect_page_runs] 一次性回填完成：collect_flow_runs → collect_page_runs 共 %d 行", inserted)
	return nil
}

// backfillDailyDataPageCounts 一次性回填（幂等）：flow_daily 行 pages_total=0 时
// 从 raw_json.pages 统计页数快照写入完整性列（提交页均为成功归类页）。
func backfillDailyDataPageCounts(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, raw_json FROM merchant_daily_data
		WHERE source_type = 'flow_daily' AND pages_total = 0`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type cntRow struct {
		id    string
		total int
	}
	var batch []cntRow
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		var parsed struct {
			Pages []json.RawMessage `json:"pages"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			continue
		}
		if len(parsed.Pages) == 0 {
			continue
		}
		batch = append(batch, cntRow{id: id, total: len(parsed.Pages)})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, b := range batch {
		if _, err := db.Exec(`UPDATE merchant_daily_data
			SET pages_total = ?, pages_success = ?, pages_failed = 0 WHERE id = ?`, b.total, b.total, b.id); err != nil {
			return err
		}
	}
	if len(batch) > 0 {
		log.Printf("[collect_page_runs] 完整性列回填完成：merchant_daily_data.flow_daily 共 %d 行", len(batch))
	}
	return nil
}

// ---- serverApiKey 自鉴权接口（供无头浏览器采集服务调用）----

// truncateRunes 按字符数截断字符串（台账 error_message 列宽保护）。
func truncateRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// retryPendingPage 补采候选页。
type retryPendingPage struct {
	Seq        int    `json:"seq"`
	URL        string `json:"url"`
	PageType   string `json:"pageType"`
	Error      string `json:"error"`
	RetryCount int    `json:"retryCount"`
}

// retryPendingGroup 补采待办分组（按商户+数据日）。
type retryPendingGroup struct {
	Account     string             `json:"account"` // 浏览器环境键（u_<用户ID>）
	UserID      string             `json:"userId"`
	MerchantID  string             `json:"merchantId"`
	ShopID      string             `json:"shopId"`
	FactDate    string             `json:"factDate"`
	FlowCode    string             `json:"flowCode"`
	PageTotal   int                `json:"pageTotal"`
	PageSuccess int                `json:"pageSuccess"`
	Pages       []retryPendingPage `json:"pages"`
}

// 页级补采待办清单（商户 / 上传密钥两条通道共用核心）。
//
//	GET /api/collect-flow/retry-pending?days=3&maxAttempts=3  （商户通道）
//	GET /api/uploads/flow/retry-pending?days=3&maxAttempts=3  （上传密钥通道）
//
// 返回最近 N 天「存在待补采页」的分组清单（页级台账 status=failed 且 retry_count
// 未达上限），采集端据此入队补采任务（trigger=retry）。
func (a *app) handleCollectFlowRetryPending(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	a.handleRetryPendingCore(w, r, user.MerchantID)
}

// handleRetryPendingCore 是两条通道共用的补采待办查询。
// scopeMerchantID 非空时**必须**限定该商户，否则会把其他商户的待补采页返回给调用方
// （跨商户数据泄露）。
func (a *app) handleRetryPendingCore(w http.ResponseWriter, r *http.Request, scopeMerchantID string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	days := clampInt(parseQueryInt(r, "days", 3), 1, 7)
	maxAttempts := clampInt(parseQueryInt(r, "maxAttempts", collectPageRetryMaxAttempts), 1, 10)
	since := cstNow().AddDate(0, 0, -days).Format("2006-01-02")

	// 中断运行自愈：超时 running 先补记缺失页并标记 failed，使其进入补采候选
	a.reapStaleCollectRuns()

	sqlText := `SELECT merchant_id, shop_id, fact_date, flow_code, page_url, page_type, seq, error_message, retry_count
		FROM collect_page_runs
		WHERE status = 'failed' AND retry_count < ? AND fact_date >= ?`
	args := []interface{}{maxAttempts, since}
	if scopeMerchantID != "" {
		sqlText += ` AND merchant_id = ?`
		args = append(args, scopeMerchantID)
	}
	sqlText += ` ORDER BY fact_date DESC, seq ASC`

	rows, err := a.db.Query(sqlText, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询补采待办失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	groups := make(map[string]*retryPendingGroup)
	order := make([]string, 0, 8)
	for rows.Next() {
		var merchantID, shopID, factDate, flowCode, url string
		var pageType, errMsg sql.NullString
		var seq, retryCount int
		if err := rows.Scan(&merchantID, &shopID, &factDate, &flowCode, &url, &pageType, &seq, &errMsg, &retryCount); err != nil {
			writeError(w, http.StatusInternalServerError, "读取补采待办失败: "+err.Error(), 50001)
			return
		}
		factDate = normalizeDate10(factDate)
		key := merchantID + "|" + factDate
		g, ok := groups[key]
		if !ok {
			g = &retryPendingGroup{MerchantID: merchantID, ShopID: shopID, FactDate: factDate}
			groups[key] = g
			order = append(order, key)
		}
		if g.FlowCode == "" && flowCode != "" {
			g.FlowCode = flowCode
		}
		g.Pages = append(g.Pages, retryPendingPage{
			Seq: seq, URL: url, PageType: pageType.String, Error: errMsg.String, RetryCount: retryCount,
		})
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "读取补采待办失败: "+err.Error(), 50001)
		return
	}

	out := make([]retryPendingGroup, 0, len(groups))
	for _, key := range order {
		g := groups[key]
		// 页数快照 + 登录账号（u_<用户ID>）解析
		g.PageTotal, g.PageSuccess, _ = a.collectPageCounts(g.MerchantID, g.FactDate)
		userID, _, _, err := a.resolveMerchantUserAccount(g.MerchantID)
		if err != nil || userID == "" {
			log.Printf("[collect_page_runs] 补采待办跳过：商户 %s 无法解析登录账号: %v", g.MerchantID, err)
			continue
		}
		g.UserID = userID
		g.Account = "u_" + userID
		out = append(out, *g)
	}
	writeSuccess(w, map[string]interface{}{"list": out})
}

// 某数据日的页面采集现状（商户 / 上传密钥两条通道共用核心）：
//
//	GET /api/collect-flow/daily-pages?date=YYYY-MM-DD  （商户通道）
//	GET /api/uploads/flow/daily-pages?date=YYYY-MM-DD  （上传密钥通道）
//
// 返回，供补采运行定向重采与既有页合并：
//   - pages          期望页面（流程组定义，含自定义脚本；流程组已下线时回退台账 URL）
//   - succeededPages 已成功页（含归类结果 structured，补采直接并入 ocr-summary 提交）
//   - failedPages    失败页（含失败原因与失败次数）
func (a *app) handleCollectFlowDailyPages(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	a.handleDailyPagesCore(w, r, user.MerchantID)
}

// handleDailyPagesCore 为两条通道共用的页面现状查询（merchantID 由调用方保证可信）。
func (a *app) handleDailyPagesCore(w http.ResponseWriter, r *http.Request, merchantID string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	if merchantID == "" {
		writeError(w, http.StatusBadRequest, "缺少参数 merchantId", 40002)
		return
	}
	factDate := strings.TrimSpace(r.URL.Query().Get("date"))
	if factDate == "" {
		factDate = cstYesterday()
	}
	if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
		writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
		return
	} else {
		factDate = t.Format("2006-01-02")
	}

	// 归属解析（merchantId 语义为商户 id，兼容按用户 id 定位）
	target, err := a.loadCollectionTarget(merchantID)
	if err != nil || target == nil {
		writeError(w, http.StatusNotFound, "目标用户不存在: "+merchantID, 40004)
		return
	}

	// 期望页面：该日期最近一次运行的 flow_code → 流程组定义（含脚本）
	runs, err := a.recentCollectRuns(merchantID, factDate, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询采集运行失败: "+err.Error(), 50001)
		return
	}
	var flowCode string
	var succeededPages []map[string]interface{}
	if len(runs) > 0 {
		for _, run := range runs {
			if flowCode == "" && run.flowCode != "" {
				flowCode = run.flowCode
			}
			// 已成功页（新运行优先，同 URL 只取最新一次成功归类结果）
			for _, p := range run.pages {
				if strOrEmpty(p["status"]) != "success" || p["output"] == nil {
					continue
				}
				url := strOrEmpty(p["url"])
				if url == "" || !isLedgerPage(url, strOrEmpty(p["pageType"])) {
					continue
				}
				dup := false
				for _, sp := range succeededPages {
					if sp["pageUrl"] == url {
						dup = true
						break
					}
				}
				if dup {
					continue
				}
				succeededPages = append(succeededPages, map[string]interface{}{
					"pageUrl":    url,
					"pageType":   strOrEmpty(p["pageType"]),
					"sourceType": "",
					"structured": p["output"],
				})
			}
		}
	}

	// sourceType / pageType 以流程组定义为准回填（页面报告未携带 sourceType）
	flowPages := flowPagesOf(a.findCollectFlowByCode(flowCode))
	sourceTypeByURL := make(map[string]flowPage, len(flowPages))
	for _, fp := range flowPages {
		sourceTypeByURL[fp.URL] = fp
	}
	for _, sp := range succeededPages {
		if fp, ok := sourceTypeByURL[sp["pageUrl"].(string)]; ok {
			if sp["sourceType"] == "" {
				sp["sourceType"] = fp.SourceType
			}
			if sp["pageType"] == "" {
				sp["pageType"] = fp.PageType
			}
		}
	}

	// 流程组已下线时的兜底：期望页面用台账 URL 还原（无脚本，走通用采集脚本）
	if len(flowPages) == 0 {
		ledger, err := a.ledgerPageURLs(merchantID, factDate)
		if err == nil {
			for i, u := range ledger {
				flowPages = append(flowPages, flowPage{Seq: i + 1, URL: u})
			}
		}
	}

	// 失败页清单（台账）
	failedPages := make([]retryPendingPage, 0)
	rows, err := a.db.Query(`SELECT page_url, page_type, seq, error_message, retry_count
		FROM collect_page_runs
		WHERE merchant_id = ? AND fact_date = ? AND status = 'failed'
		ORDER BY seq ASC`, merchantID, factDate)
	if err == nil {
		for rows.Next() {
			var url string
			var pageType, errMsg sql.NullString
			var seq, retryCount int
			if err := rows.Scan(&url, &pageType, &seq, &errMsg, &retryCount); err == nil {
				failedPages = append(failedPages, retryPendingPage{
					Seq: seq, URL: url, PageType: pageType.String, Error: errMsg.String, RetryCount: retryCount,
				})
			}
		}
		rows.Close()
	}

	writeSuccess(w, map[string]interface{}{
		"merchantId":     merchantID,
		"shopId":         target.PrimaryShopID,
		"factDate":       factDate,
		"flowCode":       flowCode,
		"pages":          flowPages,
		"succeededPages": succeededPages,
		"failedPages":    failedPages,
	})
}

// loadCollectionTarget 按 merchantId（商户 id，兼容用户 id）加载目标用户。
func (a *app) loadCollectionTarget(merchantID string) (*merchantUser, error) {
	target, err := a.getMerchantUserProfile(merchantID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		target, err = a.findMerchantUserByMerchantID(merchantID)
		if err != nil {
			return nil, err
		}
	}
	return target, nil
}

// recentCollectRun 单次运行解析结果。
type recentCollectRun struct {
	id       string
	flowCode string
	pages    []map[string]interface{}
}

// recentCollectRuns 查询某商户某数据日最近 N 次运行（started_at 倒序），解析页面结果。
func (a *app) recentCollectRuns(merchantID, factDate string, limit int) ([]recentCollectRun, error) {
	rows, err := a.db.Query(`SELECT id, flow_code, pages_result_json
		FROM collect_flow_runs
		WHERE merchant_id = ? AND fact_date = ?
		ORDER BY started_at DESC LIMIT ?`, merchantID, factDate, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []recentCollectRun
	for rows.Next() {
		var id, flowCode string
		var pagesJSON []byte
		if err := rows.Scan(&id, &flowCode, &pagesJSON); err != nil {
			return nil, err
		}
		run := recentCollectRun{id: id, flowCode: flowCode}
		if len(pagesJSON) > 0 {
			_ = json.Unmarshal(pagesJSON, &run.pages)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// ledgerPageURLs 回退口径：台账中该商户该日期的全部页面 URL（seq 升序去重）。
func (a *app) ledgerPageURLs(merchantID, factDate string) ([]string, error) {
	rows, err := a.db.Query(`SELECT page_url FROM collect_page_runs
		WHERE merchant_id = ? AND fact_date = ? ORDER BY seq ASC, id ASC`, merchantID, factDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := make(map[string]bool)
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out, rows.Err()
}

// resolveMerchantUserAccount 按 merchant_id（兜底用户 id）解析 merchant_users 行，
// 返回 (userID, merchantID, shopID)。
func (a *app) resolveMerchantUserAccount(merchantID string) (userID, realMerchantID, shopID string, err error) {
	var id, mid, sid sql.NullString
	err = a.db.QueryRow(`SELECT id, merchant_id, primary_shop_id FROM merchant_users
		WHERE merchant_id = ? LIMIT 1`, merchantID).Scan(&id, &mid, &sid)
	if err == sql.ErrNoRows {
		err = a.db.QueryRow(`SELECT id, merchant_id, primary_shop_id FROM merchant_users
			WHERE id = ? LIMIT 1`, merchantID).Scan(&id, &mid, &sid)
	}
	if err != nil {
		return "", "", "", err
	}
	return id.String, mid.String, sid.String, nil
}

// parseQueryInt 读取整型查询参数（缺省/非法回退默认值）。
func parseQueryInt(r *http.Request, key string, def int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

// clampInt 数值夹取。
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
