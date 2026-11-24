package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// =====================================================================
// report_generation.go 全站报告生成统一编排
// ---------------------------------------------------------------------
// 统一口径（2026-11-10）：
//  1) 唯一入口 POST /api/report-generation/jobs：
//     scope=all | sections | entries + strategy=missing | stale | force，
//     一次请求即可执行全量内容，也可只重生成独立板块/维度。
//  2) 板块目录 reportSectionCatalog 是「全量」的唯一真源：
//     与用户端页面（ANALYSIS_PAGE_REGISTRY）一一对应，另含行业数据、执行方案两个特殊板块。
//  3) 入库粒度 = 单个分析维度（entry_code + shop_id）单行 UPSERT：
//     生成前先备份旧行，只有新结果完整落库才替换；失败/回滚不影响其他板块。
//  4) 任务队列规则（由平台统一设定，客户端不可覆盖）：
//     - 全局并发默认 16（REPORT_GEN_GLOBAL_CONCURRENCY 可覆盖）：实测单 key 16 并发无排队，
//       提高上限不会增加后端负载（AI 调用是网络等待，不占 CPU）；
//     - 单用户并发默认 8（REPORT_GEN_USER_CONCURRENCY 可覆盖）：单个用户一次大批量不会打满全局；
//     - 单用户积压上限 120：超出直接 429，提示等待（不静默丢弃）；
//     - 单用户同时活跃作业 3：避免无限堆积；
//     - 按用户轮询出队：一个用户的长队列不会饿死其他用户；
//     - 同用户+店铺+维度去重：相同维度已在排队/执行时跳过，避免重复消耗额度；
//     - 执行方案依赖：等本作业所有报告/行业任务进入终态后才排队。
//  5) 容错与回滚：
//     - 任务级 panic recover + 超时（报告 20 分钟 / 行业 50 分钟 / 方案 15 分钟）；
//     - 报告任务自动重试 1 次（共 2 次），失败不覆盖旧缓存；
//     - jobs / tasks / backups 三表持久化，服务重启把 running 置为 failed（可 retry），
//       queued 任务自动重新入队；
//     - POST /jobs/{id}/rollback 按生成前备份恢复（校验当前版本仍是本作业产物）。
// =====================================================================

const (
	reportGenUserBacklog   = 120
	reportGenMaxActiveJobs = 3

	reportGenReportAttempts = 2
	reportGenReportTimeout  = 20 * time.Minute
	reportGenIndustryExec   = 50 * time.Minute
	reportGenPlanTimeout    = 15 * time.Minute

	reportTaskKindReport   = "report"
	reportTaskKindIndustry = "industry"
	reportTaskKindPlan     = "plan"

	reportJobScopeAll      = "all"
	reportJobScopeSections = "sections"
	reportJobScopeEntries  = "entries"

	reportStrategyMissing = "missing"
	reportStrategyStale   = "stale"
	reportStrategyForce   = "force"

	reportSectionIndustry = "industry-data"
	reportSectionPlan     = "execution-plan"

	reportJobStatusQueued     = "queued"
	reportJobStatusRunning    = "running"
	reportJobStatusSucceeded  = "succeeded"
	reportJobStatusPartial    = "partial"
	reportJobStatusFailed     = "failed"
	reportJobStatusCanceled   = "canceled"
	reportJobStatusRolledBack = "rolled_back"

	reportTaskStatusQueued     = "queued"
	reportTaskStatusWaiting    = "waiting"
	reportTaskStatusRunning    = "running"
	reportTaskStatusSucceeded  = "succeeded"
	reportTaskStatusFailed     = "failed"
	reportTaskStatusSkipped    = "skipped"
	reportTaskStatusCanceled   = "canceled"
	reportTaskStatusRolledBack = "rolled_back"
)

// 并发上限可运行时调整（2026-11-24 提速改造）：
// 实测 DeepSeek flash 单 key 在 16 并发下无排队、无 429（16 并发与 4 并发总耗时一致），
// AI 调用是网络等待、不消耗 CPU，原「全局 4 / 单用户 2」使 44 项全量生成被排队拖到 37 分钟。
// 可通过环境变量按需回收：REPORT_GEN_GLOBAL_CONCURRENCY / REPORT_GEN_USER_CONCURRENCY。
var (
	reportGenGlobalConcurrency = envIntOr("REPORT_GEN_GLOBAL_CONCURRENCY", 16)
	reportGenUserConcurrency   = envIntOr("REPORT_GEN_USER_CONCURRENCY", 8)
)

// reportSectionDef 一个「板块」（用户端的一个业务页面）包含的分析维度
type reportSectionDef struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	EntryCodes []string `json:"entryCodes"`
}

// reportSectionCatalog 「全量」的唯一真源，顺序即生成顺序（报告 → 行业 → 执行方案）
var reportSectionCatalog = []reportSectionDef{
	{Key: "sales-analysis", Label: "销售分析", EntryCodes: []string{
		"sales-trend-diagnosis", "peak-valley-analysis", "anomaly-detection", "sales-forecast",
	}},
	{Key: "order-analysis", Label: "订单分析", EntryCodes: []string{
		"order-trends", "avg-order-value", "return-analysis",
	}},
	{Key: "traffic-quality", Label: "流量质量", EntryCodes: []string{
		"traffic-quality-score", "traffic-efficiency", "traffic-cost",
	}},
	{Key: "channel-comparison", Label: "渠道对比", EntryCodes: []string{
		"channel-efficiency", "channel-roi", "channel-strategy",
	}},
	{Key: "channel-analysis", Label: "渠道分析", EntryCodes: []string{
		"channel-analysis",
	}},
	{Key: "keyword-analysis", Label: "关键词分析", EntryCodes: []string{
		"industry-keyword-analysis",
	}},
	{Key: "conversion-analysis", Label: "转化分析", EntryCodes: []string{
		"funnel-diagnosis", "conversion-bottleneck", "conversion-optimization",
	}},
	{Key: "user-behavior", Label: "用户行为", EntryCodes: []string{
		"user-path", "page-dwell", "behavior-pattern",
	}},
	{Key: "search-traffic-analysis", Label: "搜索流量分析", EntryCodes: []string{
		"search-trend-diagnosis", "search-traffic-composition", "search-traffic-forecast",
	}},
	{Key: "search-quality-analysis", Label: "搜索质量分析", EntryCodes: []string{
		"search-conversion-analysis", "search-bounce-analysis", "search-intent-matching",
	}},
	{Key: "keyword-value-analysis", Label: "关键词价值分析", EntryCodes: []string{
		"keyword-roi-analysis", "keyword-competition", "long-tail-keywords",
	}},
	{Key: "keyword-strategy-analysis", Label: "关键词策略分析", EntryCodes: []string{
		"keyword-product-suggestion", "keyword-bidding-strategy", "keyword-combo-optimization",
	}},
	{Key: "reports", Label: "分析报告", EntryCodes: []string{
		"overall-analysis", "product-analysis", "traffic-analysis", "keyword-analysis",
		"operation-planning", "daily-summary", "weekly-summary", "monthly-summary", "customer-analysis",
	}},
}

// reportSpecialSections 非分析维度的特殊板块（行业数据 / 执行方案）
var reportSpecialSections = []map[string]string{
	{"key": reportSectionIndustry, "label": "行业数据"},
	{"key": reportSectionPlan, "label": "执行方案"},
}

// reportEntrySectionIndex entryCode → 所属板块（入口，scope=entries 时回填板块名）
var reportEntrySectionIndex = func() map[string]reportSectionDef {
	index := make(map[string]reportSectionDef)
	for _, sec := range reportSectionCatalog {
		for _, code := range sec.EntryCodes {
			index[code] = sec
		}
	}
	return index
}()

func findReportSection(key string) *reportSectionDef {
	key = strings.TrimSpace(key)
	for i := range reportSectionCatalog {
		if reportSectionCatalog[i].Key == key {
			return &reportSectionCatalog[i]
		}
	}
	return nil
}

func reportCatalogEntryCodes() []string {
	seen := make(map[string]struct{})
	codes := make([]string, 0, 48)
	for _, sec := range reportSectionCatalog {
		for _, code := range sec.EntryCodes {
			if _, ok := seen[code]; ok {
				continue
			}
			seen[code] = struct{}{}
			codes = append(codes, code)
		}
	}
	return codes
}

// reportGenerationJob 生成作业（一次用户提交）
type reportGenerationJob struct {
	ID              string
	UserID          string
	MerchantID      string
	ShopID          string
	Scope           string
	Strategy        string
	Status          string
	Total           int
	Succeeded       int
	Failed          int
	Skipped         int
	IncludeIndustry bool
	IncludePlan     bool
	QuotaConsumed   bool
	ErrorMessage    string
	CreatedAt       time.Time
	StartedAt       sql.NullTime
	FinishedAt      sql.NullTime
}

// reportGenerationTask 作业内的单个任务（一个维度 / 行业数据 / 执行方案）
type reportGenerationTask struct {
	ID            string
	JobID         string
	UserID        string
	MerchantID    string
	ShopID        string
	SectionKey    string
	SectionLabel  string
	EntryCode     string
	Kind          string
	Status        string
	Message       string
	WorkflowRunID string
	Attempts      int
	MaxAttempts   int
	Progress      int
	CreatedAt     time.Time
	StartedAt     sql.NullTime
	FinishedAt    sql.NullTime

	// 运行时字段（不落库）
	runtimeUser     *merchantUser
	workflowPayload *workflowExecuteRequest
	onFinish        func(task *reportGenerationTask, run *workflowRunDetail, err error)
	runResult       *workflowRunDetail
}

func (t *reportGenerationTask) terminal() bool {
	switch t.Status {
	case reportTaskStatusSucceeded, reportTaskStatusFailed, reportTaskStatusSkipped,
		reportTaskStatusCanceled, reportTaskStatusRolledBack:
		return true
	}
	return false
}

func reportTaskMaxAttempts(kind string) int {
	if kind == reportTaskKindReport {
		return reportGenReportAttempts
	}
	return 1
}

func reportTaskTimeout(kind string) time.Duration {
	switch kind {
	case reportTaskKindIndustry:
		return reportGenIndustryExec
	case reportTaskKindPlan:
		return reportGenPlanTimeout
	default:
		return reportGenReportTimeout
	}
}

// reportGenerationQueue 进程内调度队列。任务状态同时落库，内存队列只负责「谁先跑」。
type reportGenerationQueue struct {
	app *app
	mu  sync.Mutex

	pending map[string][]*reportGenerationTask // userID → FIFO
	order   []string                           // 用户轮询顺序
	cursor  int

	runningGlobal int
	runningUser   map[string]int

	active map[string]*reportGenerationTask // 去重键 → 运行中的任务
	byID   map[string]*reportGenerationTask // 运行中的任务（用于取消/完成）
}

func newReportGenerationQueue(a *app) *reportGenerationQueue {
	return &reportGenerationQueue{
		app:         a,
		pending:     make(map[string][]*reportGenerationTask),
		runningUser: make(map[string]int),
		active:      make(map[string]*reportGenerationTask),
		byID:        make(map[string]*reportGenerationTask),
	}
}

func reportTaskDedupKey(t *reportGenerationTask) string {
	return t.UserID + "|" + t.ShopID + "|" + t.Kind + "|" + t.EntryCode
}

// ensureCapacity 创建作业前检查单用户积压（避免接收后无法调度）
func (q *reportGenerationQueue) ensureCapacity(userID string, count int) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pendingCountLocked(userID)+count > reportGenUserBacklog {
		return fmt.Errorf("任务积压已达上限（%d 项），请等待当前分析完成后再试", reportGenUserBacklog)
	}
	return nil
}

func (q *reportGenerationQueue) pendingCountLocked(userID string) int {
	return len(q.pending[userID])
}

var (
	errReportTaskDuplicate = errors.New("same report task is already queued or running")
	errReportTaskBacklog   = errors.New("report task backlog exceeded")
)

// enqueue 入队并尝试立刻调度。重复维度返回 errReportTaskDuplicate，积压返回 errReportTaskBacklog。
func (q *reportGenerationQueue) enqueue(t *reportGenerationTask) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if t == nil {
		return nil
	}
	if _, ok := q.active[reportTaskDedupKey(t)]; ok {
		return errReportTaskDuplicate
	}
	// 排队中的同维度任务同样去重，避免重复消耗模型额度
	dedupKey := reportTaskDedupKey(t)
	for _, queue := range q.pending {
		for _, queued := range queue {
			if queued != nil && reportTaskDedupKey(queued) == dedupKey {
				return errReportTaskDuplicate
			}
		}
	}
	if q.pendingCountLocked(t.UserID) >= reportGenUserBacklog {
		return errReportTaskBacklog
	}
	q.addUserLocked(t.UserID)
	q.pending[t.UserID] = append(q.pending[t.UserID], t)
	t.Status = reportTaskStatusQueued
	q.pumpLocked()
	return nil
}

func (q *reportGenerationQueue) addUserLocked(userID string) {
	for _, id := range q.order {
		if id == userID {
			return
		}
	}
	q.order = append(q.order, userID)
}

// pumpLocked 按用户轮询补足并发。调用方需持锁。
func (q *reportGenerationQueue) pumpLocked() {
	for q.runningGlobal < reportGenGlobalConcurrency {
		started := false
		n := len(q.order)
		if n == 0 {
			return
		}
		for i := 0; i < n; i++ {
			idx := (q.cursor + i) % n
			userID := q.order[idx]
			if q.runningUser[userID] >= reportGenUserConcurrency {
				continue
			}
			queue := q.pending[userID]
			if len(queue) == 0 {
				continue
			}
			task := queue[0]
			q.pending[userID] = queue[1:]
			if task == nil || task.Status != reportTaskStatusQueued {
				continue
			}
			q.runningGlobal++
			q.runningUser[userID]++
			q.active[reportTaskDedupKey(task)] = task
			q.byID[task.ID] = task
			task.Status = reportTaskStatusRunning
			q.cursor = (idx + 1) % n
			go q.app.runReportGenerationTask(q, task)
			started = true
			break
		}
		if !started {
			return
		}
	}
}

// finish 任务结束后归还并发额度并继续调度
func (q *reportGenerationQueue) finish(taskID string) {
	q.mu.Lock()
	task := q.byID[taskID]
	if task != nil {
		delete(q.byID, taskID)
		delete(q.active, reportTaskDedupKey(task))
		if q.runningGlobal > 0 {
			q.runningGlobal--
		}
		if q.runningUser[task.UserID] > 0 {
			q.runningUser[task.UserID]--
		}
	}
	q.mu.Unlock()
	q.mu.Lock()
	q.pumpLocked()
	q.mu.Unlock()
}

// removeJob 取消时从内存队列移除该作业尚未开始的任务
func (q *reportGenerationQueue) removeJob(jobID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for userID, queue := range q.pending {
		kept := queue[:0]
		for _, t := range queue {
			if t != nil && t.JobID == jobID {
				continue
			}
			kept = append(kept, t)
		}
		q.pending[userID] = kept
	}
}

// ───────────────────────── 调度执行 ─────────────────────────

func (a *app) runReportGenerationTask(q *reportGenerationQueue, task *reportGenerationTask) {
	defer q.finish(task.ID)

	fail := func(message string) {
		a.finishReportTask(task, reportTaskStatusFailed, message, 0)
		if task.onFinish != nil {
			task.onFinish(task, nil, errors.New(message))
		}
	}
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[report-generation] task %s panic: %v", task.ID, rec)
			fail(fmt.Sprintf("任务执行异常：%v", rec))
		}
	}()

	user := task.runtimeUser
	if user == nil {
		loaded, err := a.getMerchantUserProfile(task.UserID)
		if err != nil || loaded == nil {
			fail("用户不存在或已删除")
			return
		}
		user = loaded
	}
	task.runtimeUser = user

	if task.JobID != "" {
		now := time.Now().UTC()
		a.db.Exec(`UPDATE report_generation_tasks SET status = ?, started_at = COALESCE(started_at, ?), updated_at = ? WHERE id = ?`,
			reportTaskStatusRunning, now, now, task.ID)
		a.db.Exec(`UPDATE report_generation_jobs SET status = ?, started_at = COALESCE(started_at, ?), updated_at = ? WHERE id = ? AND status = ?`,
			reportJobStatusRunning, now, now, task.JobID, reportJobStatusQueued)
	} else if task.onFinish != nil {
		if a.analysisRuns != nil {
			a.analysisRuns.setRunning(task.ID)
		}
	}

	maxAttempts := task.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = reportTaskMaxAttempts(task.Kind)
	}
	ctx, cancel := context.WithTimeout(context.Background(), reportTaskTimeout(task.Kind))
	defer cancel()

	var lastErr error
	for attempt := task.Attempts + 1; attempt <= maxAttempts; attempt++ {
		task.Attempts = attempt
		if task.JobID != "" {
			a.db.Exec(`UPDATE report_generation_tasks SET attempts = ?, progress = ?, updated_at = ? WHERE id = ?`,
				attempt, 10, time.Now().UTC(), task.ID)
		}
		run, err := a.executeReportGenerationTaskOnce(ctx, task, user)
		if err == nil {
			task.runResult = run
			if task.JobID != "" {
				a.db.Exec(`UPDATE report_generation_tasks SET status = ?, progress = 100, workflow_run_id = ?, message = '', finished_at = ?, updated_at = ? WHERE id = ?`,
					reportTaskStatusSucceeded, task.WorkflowRunID, time.Now().UTC(), time.Now().UTC(), task.ID)
			}
			task.Status = reportTaskStatusSucceeded
			if task.JobID != "" {
				a.afterReportTaskTerminal(task.JobID, task.Kind)
			}
			if task.onFinish != nil {
				task.onFinish(task, run, nil)
			}
			return
		}
		lastErr = err
		// 非临时性错误（参数/权限/数据缺失）不重试
		if !isRetryableReportTaskError(err) {
			break
		}
		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				lastErr = errors.New("任务执行超时")
			case <-time.After(5 * time.Second):
				continue
			}
		}
		break
	}

	message := "任务执行失败"
	if lastErr != nil {
		message = lastErr.Error()
	}
	fail(message)
}

// isRetryableReportTaskError 仅对执行层临时错误重试；参数类错误直接失败
func isRetryableReportTaskError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *aiExecutionError
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 {
		return false
	}
	msg := err.Error()
	for _, marker := range []string{"不支持", "未绑定", "暂无", "不存在", "无权限", "未配置", "已取消"} {
		if strings.Contains(msg, marker) {
			return false
		}
	}
	return true
}

func (a *app) executeReportGenerationTaskOnce(ctx context.Context, task *reportGenerationTask, user *merchantUser) (*workflowRunDetail, error) {
	switch task.Kind {
	case reportTaskKindIndustry:
		return nil, a.runReportIndustryTask(ctx, task, user)
	case reportTaskKindPlan:
		return nil, a.runReportPlanTask(ctx, task, user)
	default:
		return a.runReportEntryTask(ctx, task, user)
	}
}

// runReportEntryTask 执行一个分析维度的工作流，成功后原子写入报告缓存
func (a *app) runReportEntryTask(ctx context.Context, task *reportGenerationTask, user *merchantUser) (*workflowRunDetail, error) {
	entry, err := a.getBusinessEntryByCode(task.EntryCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("分析入口「%s」不存在", task.EntryCode)
		}
		return nil, err
	}
	if entry == nil || entry.Status != "enabled" {
		return nil, fmt.Errorf("分析入口「%s」已禁用", task.EntryCode)
	}
	var workflowPayload workflowExecuteRequest
	if task.workflowPayload != nil {
		// 单维度按需生成：沿用调用方提交的 prompt / 文件 / 输入参数
		workflowPayload = *task.workflowPayload
	} else {
		payload := fixedAnalysisRequest{
			ShopID: task.ShopID,
			Title:  entry.DefaultTitle,
			Prompt: "请基于本店铺最新的经营采集数据，自动完成本维度的分析报告。",
		}
		if err := normalizeFixedAnalysisRequest(&payload, entry.DefaultTitle); err != nil {
			return nil, err
		}
		workflowPayload = a.buildWorkflowExecuteFromEntry(entry, payload)
	}
	run, err := a.executeWorkflowRunCtx(ctx, user, workflowPayload)
	if err != nil {
		return nil, fmt.Errorf("AI 分析执行失败：%w", err)
	}
	if run == nil {
		return nil, errors.New("AI 分析未返回结果")
	}
	if strings.TrimSpace(run.Status) != "succeeded" {
		msg := strings.TrimSpace(run.ErrorMessage)
		if msg == "" {
			msg = run.Status
		}
		return nil, fmt.Errorf("AI 分析未完成：%s", msg)
	}
	task.WorkflowRunID = run.ID
	if task.JobID != "" {
		if err := a.saveAnalysisReportCacheWithBackup(task, user, run); err != nil {
			return nil, fmt.Errorf("报告写入失败：%w", err)
		}
	} else if !a.saveAnalysisReportCache(user, task.ShopID, task.EntryCode, run) {
		return nil, errors.New("报告写入失败")
	}
	return run, nil
}

// runReportIndustryTask 生成当日行业数据（复用既有行业生成链路与进度中心）
func (a *app) runReportIndustryTask(ctx context.Context, task *reportGenerationTask, user *merchantUser) error {
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		return err
	}
	if binding == nil {
		return errors.New("未绑定行业，无法生成行业数据")
	}
	binding = a.effectiveIndustryBinding(binding)
	if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
		return errors.New("暂无行业榜单采集数据，无法生成行业数据")
	}
	state := newPrepState(user.ID, task.ShopID)
	a.runPrepIndustryStage(user, state)
	state.mu.Lock()
	stage := state.Stages[prepStageIndustryData]
	status, message := "", ""
	if stage != nil {
		status, message = stage.Status, stage.Message
	}
	state.mu.Unlock()
	switch status {
	case "done":
		return nil
	case "skipped":
		if message == "" {
			message = "行业数据已跳过"
		}
		return errors.New(message)
	default:
		if message == "" {
			message = "行业数据生成未完成"
		}
		return errors.New(message)
	}
}

// runReportPlanTask 生成执行方案（版本追加，不覆盖历史版本）
func (a *app) runReportPlanTask(ctx context.Context, task *reportGenerationTask, user *merchantUser) error {
	result, err := a.generateExecutionPlan(ctx, user, task.ShopID)
	if err != nil {
		return fmt.Errorf("执行方案生成失败：%w", err)
	}
	if result == nil || strings.TrimSpace(result.PlanID) == "" {
		return errors.New("执行方案生成失败：未落库")
	}
	return nil
}

// afterReportTaskTerminal 报告/行业任务终态后：执行方案依赖检查 + 刷新作业状态
func (a *app) afterReportTaskTerminal(jobID, kind string) {
	if jobID == "" {
		return
	}
	if kind != reportTaskKindPlan {
		a.tryQueuePlanTask(jobID)
	}
	a.refreshReportGenerationJob(jobID)
}

// tryQueuePlanTask 当本作业所有非方案任务都进入终态后，才把执行方案任务入队
func (a *app) tryQueuePlanTask(jobID string) {
	if jobID == "" {
		return
	}
	var pending int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM report_generation_tasks
		WHERE job_id = ? AND kind <> ? AND status IN (?, ?, ?)`,
		jobID, reportTaskKindPlan, reportTaskStatusQueued, reportTaskStatusWaiting, reportTaskStatusRunning).Scan(&pending); err != nil {
		return
	}
	if pending > 0 {
		return
	}
	task, err := a.loadReportGenerationTaskByJobKind(jobID, reportTaskKindPlan, reportTaskStatusWaiting)
	if err != nil || task == nil {
		return
	}
	// 抢占式更新，避免并发任务同时把执行方案入队
	res, err := a.db.Exec(`UPDATE report_generation_tasks SET status = ?, updated_at = ? WHERE id = ? AND status = ?`,
		reportTaskStatusQueued, time.Now().UTC(), task.ID, reportTaskStatusWaiting)
	if err != nil {
		return
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return
	}
	task.Status = reportTaskStatusQueued
	if err := a.reportQueue.enqueue(task); err != nil {
		now := time.Now().UTC()
		status, message := reportTaskStatusFailed, "执行方案排队失败："+err.Error()
		if errors.Is(err, errReportTaskDuplicate) {
			status, message = reportTaskStatusSkipped, "同店铺执行方案正在生成，已跳过"
		}
		a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			status, message, now, now, task.ID)
		a.refreshReportGenerationJob(jobID)
	}
}

// finishReportTask 任务失败/异常时统一落库并回调
func (a *app) finishReportTask(task *reportGenerationTask, status, message string, progress int) {
	task.Status = status
	task.Message = message
	if task.JobID != "" {
		now := time.Now().UTC()
		a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, progress = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			status, truncateReportMessage(message, 480), progress, now, now, task.ID)
		a.afterReportTaskTerminal(task.JobID, task.Kind)
	}
}

// refreshReportGenerationJob 按任务真值重算作业汇总状态
func (a *app) refreshReportGenerationJob(jobID string) {
	if jobID == "" {
		return
	}
	var (
		total, succeeded, failed, skipped, canceled, active int
	)
	err := a.db.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status = ?), 0),
		COALESCE(SUM(status IN (?, ?, ?)), 0)
		FROM report_generation_tasks WHERE job_id = ?`,
		reportTaskStatusSucceeded, reportTaskStatusFailed, reportTaskStatusSkipped,
		reportTaskStatusCanceled, reportTaskStatusQueued, reportTaskStatusWaiting, reportTaskStatusRunning,
		jobID).Scan(&total, &succeeded, &failed, &skipped, &canceled, &active)
	if err != nil {
		return
	}

	status := reportJobStatusSucceeded
	switch {
	case active > 0:
		status = reportJobStatusRunning
	case failed > 0 && succeeded == 0 && canceled == 0:
		status = reportJobStatusFailed
	case failed > 0:
		status = reportJobStatusPartial
	case canceled > 0:
		// 用户取消优先于「已完成」：已完成的维度保留成果，但作业整体标记为已取消
		status = reportJobStatusCanceled
	}

	now := time.Now().UTC()
	if active > 0 {
		a.db.Exec(`UPDATE report_generation_jobs SET status = ?, total = ?, succeeded = ?, failed = ?, skipped = ?, updated_at = ? WHERE id = ? AND status <> ?`,
			status, total, succeeded, failed, skipped, now, jobID, reportJobStatusRolledBack)
		return
	}
	// 终态：写 finished_at；若作业从未启动（全部 skipped）也标记已完成
	a.db.Exec(`UPDATE report_generation_jobs SET status = ?, total = ?, succeeded = ?, failed = ?, skipped = ?,
		finished_at = COALESCE(finished_at, ?), updated_at = ? WHERE id = ? AND status <> ?`,
		status, total, succeeded, failed, skipped, now, now, jobID, reportJobStatusRolledBack)
}

func truncateReportMessage(msg string, max int) string {
	msg = strings.TrimSpace(msg)
	if len(msg) <= max {
		return msg
	}
	return msg[:max]
}

// ───────────────────────── 建表 ─────────────────────────

func ensureReportGenerationSchema(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS report_generation_jobs (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			merchant_id VARCHAR(64) NOT NULL DEFAULT '',
			shop_id VARCHAR(64) NOT NULL DEFAULT '',
			scope VARCHAR(16) NOT NULL DEFAULT 'all',
			strategy VARCHAR(16) NOT NULL DEFAULT 'missing',
			status VARCHAR(20) NOT NULL DEFAULT 'queued',
			total INT NOT NULL DEFAULT 0,
			succeeded INT NOT NULL DEFAULT 0,
			failed INT NOT NULL DEFAULT 0,
			skipped INT NOT NULL DEFAULT 0,
			include_industry TINYINT(1) NOT NULL DEFAULT 0,
			include_plan TINYINT(1) NOT NULL DEFAULT 0,
			quota_consumed TINYINT(1) NOT NULL DEFAULT 0,
			error_message VARCHAR(500) NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			started_at DATETIME NULL,
			finished_at DATETIME NULL,
			updated_at DATETIME NOT NULL,
			KEY idx_rgj_user (user_id, created_at),
			KEY idx_rgj_shop (shop_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS report_generation_tasks (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			job_id VARCHAR(64) NOT NULL DEFAULT '',
			user_id VARCHAR(64) NOT NULL,
			merchant_id VARCHAR(64) NOT NULL DEFAULT '',
			shop_id VARCHAR(64) NOT NULL DEFAULT '',
			section_key VARCHAR(64) NOT NULL DEFAULT '',
			section_label VARCHAR(100) NOT NULL DEFAULT '',
			entry_code VARCHAR(64) NOT NULL DEFAULT '',
			kind VARCHAR(16) NOT NULL DEFAULT 'report',
			status VARCHAR(20) NOT NULL DEFAULT 'queued',
			message VARCHAR(500) NOT NULL DEFAULT '',
			workflow_run_id VARCHAR(64) NOT NULL DEFAULT '',
			attempts INT NOT NULL DEFAULT 0,
			max_attempts INT NOT NULL DEFAULT 1,
			progress INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL,
			started_at DATETIME NULL,
			finished_at DATETIME NULL,
			updated_at DATETIME NOT NULL,
			KEY idx_rgt_job (job_id, created_at),
			KEY idx_rgt_status (status)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS report_generation_backups (
			id VARCHAR(80) NOT NULL PRIMARY KEY,
			job_id VARCHAR(64) NOT NULL,
			task_id VARCHAR(64) NOT NULL,
			user_id VARCHAR(64) NOT NULL,
			merchant_id VARCHAR(64) NOT NULL DEFAULT '',
			shop_id VARCHAR(64) NOT NULL DEFAULT '',
			entry_code VARCHAR(64) NOT NULL DEFAULT '',
			existed TINYINT(1) NOT NULL DEFAULT 0,
			report_markdown LONGTEXT NULL,
			chart_payloads_json LONGTEXT NULL,
			workflow_run_id VARCHAR(64) NOT NULL DEFAULT '',
			generated_at DATETIME NULL,
			created_at DATETIME NOT NULL,
			KEY idx_rgb_job (job_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// recoverReportGeneration 启动恢复：
//   - running 任务视为中断失败（可 retry）；
//   - queued 任务重新入队（依赖用户仍存在）；
//   - waiting 的执行方案任务在依赖满足后入队；
//   - 顺带清理 90 天前的作业与 30 天前的备份。
func (a *app) recoverReportGeneration() {
	if a.reportQueue == nil {
		a.reportQueue = newReportGenerationQueue(a)
	}
	now := time.Now().UTC()
	if _, err := a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE status = ?`,
		reportTaskStatusFailed, "服务重启导致任务中断，可在作业详情重试", now, now, reportTaskStatusRunning); err != nil {
		log.Printf("[report-generation] recover running tasks: %v", err)
	}

	rows, err := a.db.Query(`SELECT id FROM report_generation_jobs WHERE status IN (?, ?) ORDER BY created_at ASC`,
		reportJobStatusQueued, reportJobStatusRunning)
	if err == nil {
		jobIDs := make([]string, 0)
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				jobIDs = append(jobIDs, id)
			}
		}
		rows.Close()
		for _, jobID := range jobIDs {
			tasks, err := a.loadQueuedReportGenerationTasks(jobID)
			if err == nil {
				for _, task := range tasks {
					if err := a.reportQueue.enqueue(task); err != nil {
						taskNow := time.Now().UTC()
						if errors.Is(err, errReportTaskDuplicate) {
							a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
								reportTaskStatusSkipped, "重启恢复时同维度已有任务在执行，已跳过", taskNow, taskNow, task.ID)
							continue
						}
						a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
							reportTaskStatusFailed, "重启恢复入队失败："+err.Error(), taskNow, taskNow, task.ID)
					}
				}
			}
			a.tryQueuePlanTask(jobID)
			a.refreshReportGenerationJob(jobID)
		}
	} else {
		log.Printf("[report-generation] recover jobs: %v", err)
	}

	a.db.Exec(`DELETE FROM report_generation_backups WHERE created_at < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 30 DAY)`)
	a.db.Exec(`DELETE FROM report_generation_tasks WHERE job_id IN (SELECT id FROM report_generation_jobs WHERE created_at < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 90 DAY))`)
	a.db.Exec(`DELETE FROM report_generation_jobs WHERE created_at < DATE_SUB(UTC_TIMESTAMP(), INTERVAL 90 DAY)`)
}

func (a *app) loadQueuedReportGenerationTasks(jobID string) ([]*reportGenerationTask, error) {
	rows, err := a.db.Query(`SELECT id, job_id, user_id, merchant_id, shop_id, section_key, section_label,
		entry_code, kind, status, message, workflow_run_id, attempts, max_attempts, progress, created_at
		FROM report_generation_tasks WHERE job_id = ? AND status = ? ORDER BY created_at ASC`,
		jobID, reportTaskStatusQueued)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]*reportGenerationTask, 0)
	for rows.Next() {
		task := &reportGenerationTask{}
		if err := rows.Scan(&task.ID, &task.JobID, &task.UserID, &task.MerchantID, &task.ShopID,
			&task.SectionKey, &task.SectionLabel, &task.EntryCode, &task.Kind, &task.Status,
			&task.Message, &task.WorkflowRunID, &task.Attempts, &task.MaxAttempts, &task.Progress,
			&task.CreatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (a *app) loadReportGenerationTaskByJobKind(jobID, kind, status string) (*reportGenerationTask, error) {
	task := &reportGenerationTask{}
	err := a.db.QueryRow(`SELECT id, job_id, user_id, merchant_id, shop_id, section_key, section_label,
		entry_code, kind, status, message, workflow_run_id, attempts, max_attempts, progress, created_at
		FROM report_generation_tasks WHERE job_id = ? AND kind = ? AND status = ? ORDER BY created_at ASC LIMIT 1`,
		jobID, kind, status).Scan(&task.ID, &task.JobID, &task.UserID, &task.MerchantID, &task.ShopID,
		&task.SectionKey, &task.SectionLabel, &task.EntryCode, &task.Kind, &task.Status,
		&task.Message, &task.WorkflowRunID, &task.Attempts, &task.MaxAttempts, &task.Progress, &task.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return task, nil
}

func newReportGenerationID(prefix string) string {
	token, err := randomToken(9)
	if err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + token
}

// ───────────────────────── 报告缓存：备份 + 原子写入 ─────────────────────────

// extractAnalysisReportPayload 从工作流结果提取报告正文与图表数据
func extractAnalysisReportPayload(run *workflowRunDetail) (string, string, bool) {
	if run == nil || run.OutputJSON == nil {
		return "", "[]", false
	}
	reportMarkdown := ""
	if text, ok := run.OutputJSON["text"].(string); ok && strings.TrimSpace(text) != "" {
		reportMarkdown = text
	} else if finalOutput, ok := run.OutputJSON["finalOutput"].(map[string]interface{}); ok {
		if md, ok := finalOutput["finalReportMarkdown"].(string); ok && strings.TrimSpace(md) != "" {
			reportMarkdown = md
		}
	}
	if strings.TrimSpace(reportMarkdown) == "" {
		return "", "[]", false
	}
	reportMarkdown = kwInsightTermReplacer.Replace(reportMarkdown)
	chartPayloadsJSON := "[]"
	if charts, ok := run.OutputJSON["chartPayloads"]; ok && charts != nil {
		if raw, err := json.Marshal(charts); err == nil {
			chartPayloadsJSON = string(raw)
		}
	} else if finalOutput, ok := run.OutputJSON["finalOutput"].(map[string]interface{}); ok {
		if charts, ok := finalOutput["chartPayloads"]; ok && charts != nil {
			if raw, err := json.Marshal(charts); err == nil {
				chartPayloadsJSON = string(raw)
			}
		}
	}
	return reportMarkdown, chartPayloadsJSON, true
}

func analysisReportCacheID(entryCode, shopID string) string {
	return fmt.Sprintf("arc_%s_%s", entryCode, shopID)
}

// saveAnalysisReportCacheWithBackup 生成前备份旧缓存，再与新结果同事务写入。
// 任一步失败回滚事务，旧内容保持不变。
func (a *app) saveAnalysisReportCacheWithBackup(task *reportGenerationTask, user *merchantUser, run *workflowRunDetail) error {
	reportMarkdown, chartPayloadsJSON, ok := extractAnalysisReportPayload(run)
	if !ok {
		return errors.New("报告内容为空，未写入缓存")
	}
	cacheID := analysisReportCacheID(task.EntryCode, task.ShopID)
	now := time.Now().UTC()
	generatedAt := strings.TrimSpace(run.FinishedAt)
	if generatedAt == "" {
		generatedAt = now.Format("2006-01-02 15:04:05")
	}

	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var (
		prevMarkdown sql.NullString
		prevCharts   sql.NullString
		prevRunID    sql.NullString
		prevGen      sql.NullTime
	)
	err = tx.QueryRow(`SELECT report_markdown, chart_payloads_json, workflow_run_id, generated_at
		FROM analysis_report_cache WHERE id = ?`, cacheID).
		Scan(&prevMarkdown, &prevCharts, &prevRunID, &prevGen)
	existed := true
	if errors.Is(err, sql.ErrNoRows) {
		existed = false
	} else if err != nil {
		return err
	}

	// 备份只写一次（INSERT IGNORE）：重试/重复回滚都不会覆盖最初的生成前快照
	if _, err := tx.Exec(`INSERT IGNORE INTO report_generation_backups
		(id, job_id, task_id, user_id, merchant_id, shop_id, entry_code, existed,
		 report_markdown, chart_payloads_json, workflow_run_id, generated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"rgb_"+task.ID, task.JobID, task.ID, user.ID, user.MerchantID, task.ShopID, task.EntryCode,
		existed, prevMarkdown.String, prevCharts.String, prevRunID.String, nullTimeValue(prevGen), now); err != nil {
		return err
	}

	if _, err := tx.Exec(`REPLACE INTO analysis_report_cache
		(id, merchant_id, shop_id, entry_code, workflow_run_id, report_markdown, chart_payloads_json, generated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cacheID, user.MerchantID, task.ShopID, task.EntryCode, run.ID, reportMarkdown, chartPayloadsJSON,
		generatedAt, now.Format("2006-01-02 15:04:05")); err != nil {
		return err
	}
	return tx.Commit()
}

func nullTimeValue(t sql.NullTime) interface{} {
	if !t.Valid {
		return nil
	}
	return t.Time
}

// ───────────────────────── 作业构造 ─────────────────────────

type reportTaskPlanItem struct {
	SectionKey   string
	SectionLabel string
	EntryCode    string
	Kind         string
	Status       string
	Message      string
}

type reportGenerationRequest struct {
	ShopID          string   `json:"shopId"`
	Scope           string   `json:"scope"`
	Strategy        string   `json:"strategy"`
	Sections        []string `json:"sections"`
	EntryCodes      []string `json:"entryCodes"`
	IncludeIndustry *bool    `json:"includeIndustry"`
	IncludePlan     *bool    `json:"includePlan"`
}

func normalizeReportGenerationRequest(req *reportGenerationRequest) error {
	req.ShopID = strings.TrimSpace(req.ShopID)
	if req.ShopID == "" {
		return errors.New("shopId is required")
	}
	req.Scope = strings.ToLower(strings.TrimSpace(req.Scope))
	if req.Scope == "" {
		req.Scope = reportJobScopeAll
	}
	switch req.Scope {
	case reportJobScopeAll, reportJobScopeSections, reportJobScopeEntries:
	default:
		return fmt.Errorf("unsupported scope: %s", req.Scope)
	}
	req.Strategy = strings.ToLower(strings.TrimSpace(req.Strategy))
	if req.Strategy == "" {
		req.Strategy = reportStrategyMissing
	}
	switch req.Strategy {
	case reportStrategyMissing, reportStrategyStale, reportStrategyForce:
	default:
		return fmt.Errorf("unsupported strategy: %s", req.Strategy)
	}
	if req.Scope == reportJobScopeSections && len(req.Sections) == 0 {
		return errors.New("sections is required when scope=sections")
	}
	if req.Scope == reportJobScopeEntries && len(req.EntryCodes) == 0 {
		return errors.New("entryCodes is required when scope=entries")
	}
	return nil
}

// buildReportGenerationTaskPlans 依据 scope/strategy 计算本次需要生成的板块与维度。
// 已是最新的维度会以 skipped 任务落库，便于前端展示「为什么没生成」。
func (a *app) buildReportGenerationTaskPlans(user *merchantUser, shopID string,
	req reportGenerationRequest) ([]reportTaskPlanItem, []map[string]interface{}, error) {

	items := make([]reportTaskPlanItem, 0)
	sectionPayload := make([]map[string]interface{}, 0)

	entrySet := make(map[string]struct{})
	includeIndustry := false
	includePlan := false
	if req.IncludeIndustry != nil {
		includeIndustry = *req.IncludeIndustry
	}
	if req.IncludePlan != nil {
		includePlan = *req.IncludePlan
	}

	appendEntry := func(sectionKey, sectionLabel, code string) {
		code = strings.TrimSpace(code)
		if code == "" {
			return
		}
		if _, ok := entrySet[code]; ok {
			return
		}
		entrySet[code] = struct{}{}
		items = append(items, reportTaskPlanItem{
			SectionKey: sectionKey, SectionLabel: sectionLabel, EntryCode: code,
			Kind: reportTaskKindReport, Status: reportTaskStatusQueued,
		})
	}

	switch req.Scope {
	case reportJobScopeAll:
		includeIndustry = true
		includePlan = true
		for _, sec := range reportSectionCatalog {
			sectionPayload = append(sectionPayload, map[string]interface{}{
				"key": sec.Key, "label": sec.Label, "entryCodes": sec.EntryCodes,
			})
			for _, code := range sec.EntryCodes {
				appendEntry(sec.Key, sec.Label, code)
			}
		}
	case reportJobScopeSections:
		for _, key := range req.Sections {
			key = strings.TrimSpace(key)
			switch key {
			case reportSectionIndustry:
				includeIndustry = true
			case reportSectionPlan:
				includePlan = true
			default:
				sec := findReportSection(key)
				if sec == nil {
					return nil, nil, fmt.Errorf("unknown section: %s", key)
				}
				sectionPayload = append(sectionPayload, map[string]interface{}{
					"key": sec.Key, "label": sec.Label, "entryCodes": sec.EntryCodes,
				})
				for _, code := range sec.EntryCodes {
					appendEntry(sec.Key, sec.Label, code)
				}
			}
		}
	case reportJobScopeEntries:
		for _, code := range req.EntryCodes {
			code = strings.TrimSpace(code)
			sec, ok := reportEntrySectionIndex[code]
			if !ok {
				items = append(items, reportTaskPlanItem{
					SectionKey: "unknown", SectionLabel: "未知维度", EntryCode: code,
					Kind: reportTaskKindReport, Status: reportTaskStatusSkipped,
					Message: "未在当前板块目录中登记，已跳过",
				})
				continue
			}
			appendEntry(sec.Key, sec.Label, code)
		}
	}

	// 维度级策略过滤：missing = 已有缓存即跳过；stale = 缓存过期才生成；force = 全部重生成
	cacheInfo, latestDate, latestUpdated, err := a.loadReportCacheFreshness(user, shopID)
	if err != nil {
		return nil, nil, err
	}
	filtered := make([]reportTaskPlanItem, 0, len(items))
	for _, item := range items {
		if item.Status == reportTaskStatusSkipped {
			filtered = append(filtered, item)
			continue
		}
		entry, entryErr := a.getBusinessEntryByCode(item.EntryCode)
		if entryErr != nil || entry == nil {
			item.Status = reportTaskStatusSkipped
			item.Message = "分析入口不存在或已删除"
			filtered = append(filtered, item)
			continue
		}
		if entry.Status != "enabled" {
			item.Status = reportTaskStatusSkipped
			item.Message = "分析入口已禁用，已跳过"
			filtered = append(filtered, item)
			continue
		}
		if !shouldGenerateReportByStrategy(req.Strategy, cacheInfo[item.EntryCode], latestDate, latestUpdated) {
			item.Status = reportTaskStatusSkipped
			item.Message = "已是最新，无需重复生成"
		}
		filtered = append(filtered, item)
	}
	items = filtered

	if includeIndustry {
		include, message, err := a.shouldGenerateIndustryTask(user, shopID, req.Strategy)
		if err != nil {
			return nil, nil, err
		}
		status := reportTaskStatusQueued
		if !include {
			status = reportTaskStatusSkipped
		}
		items = append(items, reportTaskPlanItem{
			SectionKey: reportSectionIndustry, SectionLabel: "行业数据",
			EntryCode: "", Kind: reportTaskKindIndustry, Status: status, Message: message,
		})
	}
	if includePlan {
		include, message := a.shouldGeneratePlanTask(user, shopID, req.Strategy)
		status := reportTaskStatusWaiting
		if !include {
			status = reportTaskStatusSkipped
		}
		items = append(items, reportTaskPlanItem{
			SectionKey: reportSectionPlan, SectionLabel: "执行方案",
			EntryCode: "", Kind: reportTaskKindPlan, Status: status, Message: message,
		})
	}
	return items, sectionPayload, nil
}

type reportCacheFreshness struct {
	generatedAt time.Time
	exists      bool
}

func (a *app) loadReportCacheFreshness(user *merchantUser, shopID string) (map[string]reportCacheFreshness, string, string, error) {
	info := make(map[string]reportCacheFreshness)
	rows, err := a.db.Query(`SELECT entry_code, generated_at FROM analysis_report_cache WHERE merchant_id = ? AND shop_id = ?`,
		user.MerchantID, shopID)
	if err != nil {
		return nil, "", "", err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			code string
			gen  sql.NullTime
		)
		if err := rows.Scan(&code, &gen); err != nil {
			return nil, "", "", err
		}
		item := reportCacheFreshness{exists: true}
		if gen.Valid {
			item.generatedAt = gen.Time
		}
		info[code] = item
	}
	if err := rows.Err(); err != nil {
		return nil, "", "", err
	}
	latestDate, err := a.latestFlowDailyDate(user.MerchantID, shopID)
	if err != nil {
		return nil, "", "", err
	}
	latestUpdated, err := a.latestFlowDailyUpdatedAt(user.MerchantID, shopID)
	if err != nil {
		return nil, "", "", err
	}
	return info, latestDate, latestUpdated, nil
}

func shouldGenerateReportByStrategy(strategy string, cache reportCacheFreshness, latestDate, latestUpdated string) bool {
	if strategy == reportStrategyForce {
		return true
	}
	if !cache.exists {
		return true
	}
	if strategy == reportStrategyMissing {
		return false
	}
	// stale：生成时间必须覆盖最新采集日，且晚于采集数据最后更新时刻
	gen := cache.generatedAt
	if gen.IsZero() {
		return true
	}
	raw := gen.UTC().Format(time.RFC3339)
	return !(prepCacheCoversDate(raw, latestDate) && prepCacheAfterDataUpdate(raw, latestUpdated))
}

// shouldGenerateIndustryTask 判定行业数据任务是否执行
func (a *app) shouldGenerateIndustryTask(user *merchantUser, shopID, strategy string) (bool, string, error) {
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		return false, "", err
	}
	if binding == nil {
		return false, "未绑定行业，已跳过行业数据生成", nil
	}
	binding = a.effectiveIndustryBinding(binding)
	if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
		return false, "暂无行业榜单采集数据，已跳过行业数据生成", nil
	}
	if strategy == reportStrategyForce {
		return true, "", nil
	}
	rec, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, cstToday())
	if err != nil {
		return false, "", err
	}
	if rec != nil {
		switch rec.GenerateStatus {
		case "succeeded":
			return false, "今日行业数据已是最新，已跳过", nil
		case "generating":
			return false, "行业数据正在生成中，已跳过", nil
		}
	}
	return true, "", nil
}

// shouldGeneratePlanTask 判定执行方案任务是否执行（按当日是否已有方案）
func (a *app) shouldGeneratePlanTask(user *merchantUser, shopID, strategy string) (bool, string) {
	if strategy == reportStrategyForce {
		return true, ""
	}
	var latest sql.NullTime
	err := a.db.QueryRow(`SELECT MAX(generated_at) FROM operation_plans WHERE user_id = ? AND shop_id = ? AND plan_type = ?`,
		user.ID, shopID, executionPlanType).Scan(&latest)
	if err != nil || !latest.Valid {
		return true, ""
	}
	if latest.Time.In(cstZone).Format("2006-01-02") == cstToday() {
		return false, "今日执行方案已是最新，已跳过"
	}
	return true, ""
}

// ───────────────────────── HTTP handlers ─────────────────────────

// handleReportGenerationCatalog GET /api/report-generation/catalog
func (a *app) handleReportGenerationCatalog(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	sections := make([]map[string]interface{}, 0, len(reportSectionCatalog))
	for _, sec := range reportSectionCatalog {
		sections = append(sections, map[string]interface{}{
			"key": sec.Key, "label": sec.Label, "entryCodes": sec.EntryCodes,
		})
	}
	entries, err := a.listEnabledBusinessEntries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load business entries", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"sections":        sections,
		"specialSections": reportSpecialSections,
		"entries":         entries,
	})
}

// handleReportGenerationJobs GET 列表 / POST 创建
func (a *app) handleReportGenerationJobs(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		a.handleReportGenerationJobList(w, r, user)
	case http.MethodPost:
		a.handleReportGenerationJobCreate(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleReportGenerationJobList(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	query := `SELECT id, scope, strategy, status, total, succeeded, failed, skipped, include_industry, include_plan,
		COALESCE(error_message, ''), created_at, started_at, finished_at
		FROM report_generation_jobs WHERE user_id = ?`
	args := []interface{}{user.ID}
	if shopID != "" {
		query += " AND shop_id = ?"
		args = append(args, shopID)
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load jobs", 50001)
		return
	}
	defer rows.Close()
	jobs := make([]map[string]interface{}, 0)
	for rows.Next() {
		var (
			job                          reportGenerationJob
			includeIndustry, includePlan bool
		)
		if err := rows.Scan(&job.ID, &job.Scope, &job.Strategy, &job.Status, &job.Total, &job.Succeeded,
			&job.Failed, &job.Skipped, &includeIndustry, &includePlan, &job.ErrorMessage,
			&job.CreatedAt, &job.StartedAt, &job.FinishedAt); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to scan jobs", 50001)
			return
		}
		job.IncludeIndustry = includeIndustry
		job.IncludePlan = includePlan
		jobs = append(jobs, reportGenerationJobSummaryPayload(&job))
	}
	writeSuccess(w, map[string]interface{}{"items": jobs})
}

// findConflictingReportJob 返回与本次待执行维度存在重叠的活跃作业 ID。
// 判定完全以数据库为准（jobs.status + tasks.status + section_key），
// 多进程 / 重启后依旧有效，不依赖内存锁，用于拦截重复点击与自动+手动叠加触发。
func (a *app) findConflictingReportJob(userID, shopID string, sectionKeys []string) (string, error) {
	if len(sectionKeys) == 0 {
		return "", nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(sectionKeys)), ",")
	args := make([]interface{}, 0, len(sectionKeys)+2)
	args = append(args, userID, shopID)
	for _, key := range sectionKeys {
		args = append(args, key)
	}
	var jobID string
	err := a.db.QueryRow(`SELECT t.job_id
		FROM report_generation_tasks t
		JOIN report_generation_jobs j ON j.id = t.job_id
		WHERE t.user_id = ? AND j.shop_id = ?
		  AND j.status IN ('queued','running')
		  AND t.status IN ('queued','running','waiting')
		  AND t.section_key IN (`+placeholders+`)
		ORDER BY t.created_at DESC
		LIMIT 1`, args...).Scan(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return jobID, nil
}

func (a *app) handleReportGenerationJobCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var req reportGenerationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", 40001)
		return
	}
	if err := normalizeReportGenerationRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, req.ShopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	shopID := a.resolveEffectiveShopID(user, req.ShopID)

	// 单用户同时活跃作业上限，防止无限堆积
	var activeJobs int
	a.db.QueryRow(`SELECT COUNT(*) FROM report_generation_jobs WHERE user_id = ? AND status IN (?, ?)`,
		user.ID, reportJobStatusQueued, reportJobStatusRunning).Scan(&activeJobs)
	if activeJobs >= reportGenMaxActiveJobs {
		writeError(w, http.StatusTooManyRequests, fmt.Sprintf("已有 %d 个分析作业在执行或排队，请等待完成后再发起", activeJobs), 42902)
		return
	}

	items, sections, err := a.buildReportGenerationTaskPlans(user, shopID, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	// 重复触发闸门（2026-11-12）：同一用户同一店铺下，若有活跃作业已覆盖本次待执行的维度，
	// 直接复用已有作业返回，不再新建；可拦截重复点击与「自动 + 手动」叠加触发。
	conflictSections := make([]string, 0, len(items))
	seenSection := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.Status != reportTaskStatusQueued && item.Status != reportTaskStatusWaiting {
			continue
		}
		if _, ok := seenSection[item.SectionKey]; ok {
			continue
		}
		seenSection[item.SectionKey] = struct{}{}
		conflictSections = append(conflictSections, item.SectionKey)
	}
	if existingJobID, cerr := a.findConflictingReportJob(user.ID, shopID, conflictSections); cerr != nil {
		log.Printf("[report_generation] 重复作业检查失败：%v", cerr)
	} else if existingJobID != "" {
		if detail, derr := a.reportGenerationJobDetail(existingJobID, user); derr == nil {
			detail["deduplicated"] = true
			detail["message"] = "同一维度已有分析任务在执行或排队，本次未重复创建"
			log.Printf("[report_generation] 重复触发已拦截：user=%s shop=%s existingJob=%s", user.ID, shopID, existingJobID)
			writeSuccess(w, detail)
			return
		}
	}

	runnable := 0
	for _, item := range items {
		if item.Status == reportTaskStatusQueued || item.Status == reportTaskStatusWaiting {
			runnable++
		}
	}
	if a.reportQueue == nil {
		a.reportQueue = newReportGenerationQueue(a)
	}
	if err := a.reportQueue.ensureCapacity(user.ID, runnable); err != nil {
		writeError(w, http.StatusTooManyRequests, err.Error(), 42902)
		return
	}

	// 全量生成消耗当日额度；板块/维度重生成不消耗（与原「按维度重新分析」口径一致）
	quotaID := ""
	if req.Scope == reportJobScopeAll && runnable > 0 {
		id, allowed, message := a.claimReportGenerationQuota(user)
		if !allowed {
			writeError(w, http.StatusTooManyRequests, message, 42901)
			return
		}
		quotaID = id
	}
	quotaConsumed := quotaID != ""

	jobID := newReportGenerationID("rgj_")
	now := time.Now().UTC()
	includeIndustry, includePlan := false, false
	for _, item := range items {
		if item.Kind == reportTaskKindIndustry {
			includeIndustry = true
		}
		if item.Kind == reportTaskKindPlan {
			includePlan = true
		}
	}

	tx, err := a.db.Begin()
	if err != nil {
		a.refundReportGenerationQuota(quotaID, user)
		writeError(w, http.StatusInternalServerError, "failed to create job", 50001)
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO report_generation_jobs
		(id, user_id, merchant_id, shop_id, scope, strategy, status, total, succeeded, failed, skipped,
		 include_industry, include_plan, quota_consumed, error_message, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, ?, ?, ?, '', ?, ?)`,
		jobID, user.ID, user.MerchantID, shopID, req.Scope, req.Strategy, reportJobStatusQueued,
		len(items), includeIndustry, includePlan, quotaConsumed, now, now); err != nil {
		a.refundReportGenerationQuota(quotaID, user)
		writeError(w, http.StatusInternalServerError, "failed to create job", 50001)
		return
	}

	createdTasks := make([]*reportGenerationTask, 0, len(items))
	for _, item := range items {
		task := &reportGenerationTask{
			ID:           newReportGenerationID("rgt_"),
			JobID:        jobID,
			UserID:       user.ID,
			MerchantID:   user.MerchantID,
			ShopID:       shopID,
			SectionKey:   item.SectionKey,
			SectionLabel: item.SectionLabel,
			EntryCode:    item.EntryCode,
			Kind:         item.Kind,
			Status:       item.Status,
			Message:      item.Message,
			MaxAttempts:  reportTaskMaxAttempts(item.Kind),
			CreatedAt:    now,
		}
		finishedAt := interface{}(nil)
		if task.Status == reportTaskStatusSkipped {
			finishedAt = now
		}
		if _, err := tx.Exec(`INSERT INTO report_generation_tasks
			(id, job_id, user_id, merchant_id, shop_id, section_key, section_label, entry_code, kind, status,
			 message, workflow_run_id, attempts, max_attempts, progress, created_at, finished_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', 0, ?, 0, ?, ?, ?)`,
			task.ID, task.JobID, task.UserID, task.MerchantID, task.ShopID, task.SectionKey, task.SectionLabel,
			task.EntryCode, task.Kind, task.Status, truncateReportMessage(task.Message, 480), task.MaxAttempts,
			now, finishedAt, now); err != nil {
			a.refundReportGenerationQuota(quotaID, user)
			writeError(w, http.StatusInternalServerError, "failed to create job tasks", 50001)
			return
		}
		createdTasks = append(createdTasks, task)
	}
	if err := tx.Commit(); err != nil {
		a.refundReportGenerationQuota(quotaID, user)
		writeError(w, http.StatusInternalServerError, "failed to commit job", 50001)
		return
	}

	for _, task := range createdTasks {
		switch task.Status {
		case reportTaskStatusQueued:
			if err := a.reportQueue.enqueue(task); err != nil {
				taskNow := time.Now().UTC()
				if errors.Is(err, errReportTaskDuplicate) {
					a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
						reportTaskStatusSkipped, "同维度已有任务在执行，已跳过", taskNow, taskNow, task.ID)
				} else {
					a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
						reportTaskStatusFailed, "入队失败："+err.Error(), taskNow, taskNow, task.ID)
				}
			}
		case reportTaskStatusWaiting:
			// 执行方案任务由 afterReportTaskTerminal 在依赖满足后入队
		}
	}
	// 报告维度全部 skipped 时，执行方案任务在这里立即满足依赖
	a.tryQueuePlanTask(jobID)
	// 汇总初始状态：全为 skipped 时直接收口为 succeeded，有排队/运行任务则为 running
	a.refreshReportGenerationJob(jobID)

	detail, err := a.reportGenerationJobDetail(jobID, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load job", 50001)
		return
	}
	detail["sections"] = sections
	writeSuccess(w, detail)
}

// handleReportGenerationJobRoutes /api/report-generation/jobs/{id}[/action]
func (a *app) handleReportGenerationJobRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/report-generation/jobs/"), "/")
	if rest == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	parts := strings.Split(rest, "/")
	jobID := strings.TrimSpace(parts[0])
	action := ""
	if len(parts) > 1 {
		action = strings.ToLower(strings.TrimSpace(parts[1]))
	}
	if jobID == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	job, err := a.loadReportGenerationJob(jobID, user.ID)
	if err != nil || job == nil {
		writeError(w, http.StatusNotFound, "job not found", 40404)
		return
	}

	switch action {
	case "":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
			return
		}
		detail, err := a.reportGenerationJobDetail(jobID, user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load job", 50001)
			return
		}
		writeSuccess(w, detail)
	case "cancel":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
			return
		}
		a.cancelReportGenerationJob(job, user)
		detail, _ := a.reportGenerationJobDetail(jobID, user)
		writeSuccess(w, detail)
	case "retry":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
			return
		}
		if err := a.retryReportGenerationJob(job, user); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		detail, _ := a.reportGenerationJobDetail(jobID, user)
		writeSuccess(w, detail)
	case "rollback":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
			return
		}
		restored, deleted, err := a.rollbackReportGenerationJob(job, user)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		detail, _ := a.reportGenerationJobDetail(jobID, user)
		detail["rollback"] = map[string]interface{}{"restored": restored, "deleted": deleted}
		writeSuccess(w, detail)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) loadReportGenerationJob(jobID, userID string) (*reportGenerationJob, error) {
	job := &reportGenerationJob{}
	err := a.db.QueryRow(`SELECT id, user_id, merchant_id, shop_id, scope, strategy, status, total, succeeded,
		failed, skipped, include_industry, include_plan, quota_consumed, COALESCE(error_message, ''),
		created_at, started_at, finished_at
		FROM report_generation_jobs WHERE id = ? AND user_id = ?`, jobID, userID).
		Scan(&job.ID, &job.UserID, &job.MerchantID, &job.ShopID, &job.Scope, &job.Strategy, &job.Status,
			&job.Total, &job.Succeeded, &job.Failed, &job.Skipped, &job.IncludeIndustry, &job.IncludePlan,
			&job.QuotaConsumed, &job.ErrorMessage, &job.CreatedAt, &job.StartedAt, &job.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return job, nil
}

func (a *app) reportGenerationJobDetail(jobID string, user *merchantUser) (map[string]interface{}, error) {
	job, err := a.loadReportGenerationJob(jobID, user.ID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, errors.New("job not found")
	}
	rows, err := a.db.Query(`SELECT id, section_key, section_label, entry_code, kind, status,
		COALESCE(message, ''), workflow_run_id, attempts, max_attempts, progress, created_at, started_at, finished_at
		FROM report_generation_tasks WHERE job_id = ? ORDER BY created_at ASC, id ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]map[string]interface{}, 0)
	terminal := 0
	recommendSections := make(map[string]interface{})
	recommendOrder := make([]string, 0)
	for rows.Next() {
		var (
			task                  reportGenerationTask
			createdAt             time.Time
			startedAt, finishedAt sql.NullTime
		)
		if err := rows.Scan(&task.ID, &task.SectionKey, &task.SectionLabel, &task.EntryCode, &task.Kind,
			&task.Status, &task.Message, &task.WorkflowRunID, &task.Attempts, &task.MaxAttempts,
			&task.Progress, &createdAt, &startedAt, &finishedAt); err != nil {
			return nil, err
		}
		task.CreatedAt, task.StartedAt, task.FinishedAt = createdAt, startedAt, finishedAt
		if task.terminal() {
			terminal++
		}
		if _, ok := recommendSections[task.SectionKey]; !ok {
			recommendSections[task.SectionKey] = map[string]interface{}{
				"key": task.SectionKey, "label": task.SectionLabel, "entryCodes": []string{},
			}
			recommendOrder = append(recommendOrder, task.SectionKey)
		}
		if task.Kind == reportTaskKindReport {
			sec := recommendSections[task.SectionKey].(map[string]interface{})
			sec["entryCodes"] = append(sec["entryCodes"].([]string), task.EntryCode)
		}
		tasks = append(tasks, reportGenerationTaskPayload(&task))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sections := make([]interface{}, 0, len(recommendOrder))
	for _, key := range recommendOrder {
		sections = append(sections, recommendSections[key])
	}
	payload := reportGenerationJobSummaryPayload(job)
	payload["tasks"] = tasks
	payload["sections"] = sections
	payload["progress"] = 0
	if job.Total > 0 {
		payload["progress"] = terminal * 100 / job.Total
	}
	if job.Status == reportJobStatusRolledBack {
		payload["progress"] = 100
	}
	return payload, nil
}

func reportGenerationJobSummaryPayload(job *reportGenerationJob) map[string]interface{} {
	return map[string]interface{}{
		"jobId":           job.ID,
		"shopId":          job.ShopID,
		"scope":           job.Scope,
		"strategy":        job.Strategy,
		"status":          job.Status,
		"total":           job.Total,
		"succeeded":       job.Succeeded,
		"failed":          job.Failed,
		"skipped":         job.Skipped,
		"includeIndustry": job.IncludeIndustry,
		"includePlan":     job.IncludePlan,
		"quotaConsumed":   job.QuotaConsumed,
		"message":         job.ErrorMessage,
		"createdAt":       reportGenTimeString(job.CreatedAt),
		"startedAt":       reportGenTimeString(job.StartedAt.Time),
		"finishedAt":      reportGenTimeString(job.FinishedAt.Time),
	}
}

func reportGenerationTaskPayload(task *reportGenerationTask) map[string]interface{} {
	return map[string]interface{}{
		"id":            task.ID,
		"sectionKey":    task.SectionKey,
		"sectionLabel":  task.SectionLabel,
		"entryCode":     task.EntryCode,
		"kind":          task.Kind,
		"status":        task.Status,
		"message":       task.Message,
		"attempts":      task.Attempts,
		"maxAttempts":   task.MaxAttempts,
		"progress":      task.Progress,
		"workflowRunId": task.WorkflowRunID,
		"createdAt":     reportGenTimeString(task.CreatedAt),
		"startedAt":     reportGenTimeString(task.StartedAt.Time),
		"finishedAt":    reportGenTimeString(task.FinishedAt.Time),
	}
}

func reportGenTimeString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(cstZone).Format("2006-01-02 15:04:05")
}

// ───────────────────────── 取消 / 重试 / 回滚 ─────────────────────────

func (a *app) cancelReportGenerationJob(job *reportGenerationJob, user *merchantUser) {
	if job == nil {
		return
	}
	now := time.Now().UTC()
	a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ?
		WHERE job_id = ? AND status IN (?, ?)`,
		reportTaskStatusCanceled, "已取消", now, now, job.ID, reportTaskStatusQueued, reportTaskStatusWaiting)
	a.reportQueue.removeJob(job.ID)
	// 清掉内存里尚未开始的任务状态，避免 pump 再次启动
	a.reportQueue.mu.Lock()
	for _, queue := range a.reportQueue.pending {
		for _, task := range queue {
			if task != nil && task.JobID == job.ID {
				task.Status = reportTaskStatusCanceled
			}
		}
	}
	a.reportQueue.mu.Unlock()
	a.refreshReportGenerationJob(job.ID)
}

func (a *app) retryReportGenerationJob(job *reportGenerationJob, user *merchantUser) error {
	if job == nil {
		return errors.New("job not found")
	}
	if job.Status == reportJobStatusRolledBack {
		return errors.New("已回滚的作业不能重试，请重新发起生成")
	}
	rows, err := a.db.Query(`SELECT id, section_key, section_label, entry_code, kind, status, message,
		workflow_run_id, attempts, max_attempts, progress, created_at
		FROM report_generation_tasks WHERE job_id = ? AND status = ? ORDER BY created_at ASC`,
		job.ID, reportTaskStatusFailed)
	if err != nil {
		return err
	}
	failedTasks := make([]*reportGenerationTask, 0)
	for rows.Next() {
		task := &reportGenerationTask{}
		if err := rows.Scan(&task.ID, &task.SectionKey, &task.SectionLabel, &task.EntryCode, &task.Kind,
			&task.Status, &task.Message, &task.WorkflowRunID, &task.Attempts, &task.MaxAttempts,
			&task.Progress, &task.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		task.JobID = job.ID
		task.UserID = job.UserID
		task.MerchantID = job.MerchantID
		task.ShopID = job.ShopID
		task.Status = reportTaskStatusQueued
		failedTasks = append(failedTasks, task)
	}
	rows.Close()
	if len(failedTasks) == 0 {
		return errors.New("没有失败的任务可重试")
	}
	if err := a.reportQueue.ensureCapacity(job.UserID, len(failedTasks)); err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := a.db.Exec(`UPDATE report_generation_tasks SET status = ?, attempts = 0, progress = 0,
		message = '', workflow_run_id = '', started_at = NULL, finished_at = NULL, updated_at = ?
		WHERE job_id = ? AND status = ?`, reportTaskStatusQueued, now, job.ID, reportTaskStatusFailed); err != nil {
		return err
	}
	a.db.Exec(`UPDATE report_generation_jobs SET status = ?, finished_at = NULL, error_message = '', updated_at = ? WHERE id = ?`,
		reportJobStatusQueued, now, job.ID)

	planRetry := false
	for _, task := range failedTasks {
		if task.Kind == reportTaskKindPlan {
			planRetry = true
			continue
		}
		if err := a.reportQueue.enqueue(task); err != nil {
			a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
				reportTaskStatusFailed, "重试入队失败："+err.Error(), now, now, task.ID)
		}
	}
	if planRetry {
		a.tryQueuePlanTask(job.ID)
	}
	a.refreshReportGenerationJob(job.ID)
	return nil
}

// rollbackReportGenerationJob 按备份恢复被本作业覆盖的报告缓存。
// 只恢复「当前缓存仍是本作业产物」的维度，避免覆盖后续新生成的报告。
func (a *app) rollbackReportGenerationJob(job *reportGenerationJob, user *merchantUser) (int, int, error) {
	if job == nil {
		return 0, 0, errors.New("job not found")
	}
	switch job.Status {
	case reportJobStatusRolledBack:
		return 0, 0, errors.New("该作业已回滚，不能重复回滚")
	case reportJobStatusQueued, reportJobStatusRunning:
		return 0, 0, errors.New("作业仍在执行，请完成或取消后再回滚")
	}

	rows, err := a.db.Query(`SELECT b.entry_code, b.existed, b.report_markdown, b.chart_payloads_json,
		b.workflow_run_id, b.generated_at, b.task_id, t.workflow_run_id
		FROM report_generation_backups b
		JOIN report_generation_tasks t ON t.id = b.task_id
		WHERE b.job_id = ?`, job.ID)
	if err != nil {
		return 0, 0, err
	}
	type backupRow struct {
		entryCode string
		existed   bool
		markdown  sql.NullString
		charts    sql.NullString
		prevRunID sql.NullString
		prevGen   sql.NullTime
		taskID    string
		taskRunID sql.NullString
	}
	backups := make([]backupRow, 0)
	for rows.Next() {
		var b backupRow
		if err := rows.Scan(&b.entryCode, &b.existed, &b.markdown, &b.charts, &b.prevRunID,
			&b.prevGen, &b.taskID, &b.taskRunID); err != nil {
			rows.Close()
			return 0, 0, err
		}
		backups = append(backups, b)
	}
	rows.Close()
	if len(backups) == 0 {
		return 0, 0, errors.New("该作业没有可回滚的报告变更")
	}

	tx, err := a.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	restored, deleted := 0, 0
	rolledTasks := make([]string, 0)
	for _, b := range backups {
		cacheID := analysisReportCacheID(b.entryCode, job.ShopID)
		var currentRunID sql.NullString
		err := tx.QueryRow(`SELECT workflow_run_id FROM analysis_report_cache WHERE id = ?`, cacheID).Scan(&currentRunID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		// 当前内容已不是本作业生成的版本 → 跳过，避免覆盖更新的报告
		if strings.TrimSpace(currentRunID.String) != strings.TrimSpace(b.taskRunID.String) {
			continue
		}
		if b.existed {
			restoreGen := time.Now().UTC()
			if b.prevGen.Valid {
				restoreGen = b.prevGen.Time
			}
			if _, err := tx.Exec(`REPLACE INTO analysis_report_cache
				(id, merchant_id, shop_id, entry_code, workflow_run_id, report_markdown, chart_payloads_json, generated_at, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				cacheID, job.MerchantID, job.ShopID, b.entryCode, b.prevRunID.String, b.markdown.String,
				b.charts.String, restoreGen, time.Now().UTC().Format("2006-01-02 15:04:05")); err != nil {
				return 0, 0, err
			}
			restored++
		} else {
			if _, err := tx.Exec(`DELETE FROM analysis_report_cache WHERE id = ?`, cacheID); err != nil {
				return 0, 0, err
			}
			deleted++
		}
		rolledTasks = append(rolledTasks, b.taskID)
	}
	if restored == 0 && deleted == 0 {
		return 0, 0, errors.New("当前报告已被更新，无法回滚（未找到仍属于本作业的版本）")
	}
	if _, err := tx.Exec(`DELETE FROM report_generation_backups WHERE job_id = ?`, job.ID); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}

	now := time.Now().UTC()
	for _, taskID := range rolledTasks {
		a.db.Exec(`UPDATE report_generation_tasks SET status = ?, message = ?, updated_at = ? WHERE id = ? AND status = ?`,
			reportTaskStatusRolledBack, "已回滚到生成前内容", now, taskID, reportTaskStatusSucceeded)
	}
	a.db.Exec(`UPDATE report_generation_jobs SET status = ?, error_message = ?, updated_at = ? WHERE id = ?`,
		reportJobStatusRolledBack,
		fmt.Sprintf("已回滚：恢复 %d 项、删除新增 %d 项", restored, deleted), now, job.ID)
	return restored, deleted, nil
}

// ───────────────────────── 额度 ─────────────────────────

// claimReportGenerationQuota 全量生成消耗一次当日额度（与 /api/analysis/daily-run/claim 同表同口径）。
// 返回 quotaID（非空表示本次确实占用了一条记录，失败时可退）。
func (a *app) claimReportGenerationQuota(user *merchantUser) (string, bool, string) {
	used, limit, unlimited := a.analysisDailyQuota(user.ID)
	if !unlimited && used >= limit {
		return "", false, fmt.Sprintf("今日方案分析已执行 %d 次，已达每日上限（%d 次），请明日再试", used, limit)
	}
	now := beijingNow()
	quotaID := fmt.Sprintf("adr_%s_%s_%d", user.ID, now.Format("2006-01-02"), now.UnixNano())
	if _, err := a.db.Exec(`INSERT INTO analysis_daily_runs (id, user_id, run_date, created_at) VALUES (?, ?, ?, ?)`,
		quotaID, user.ID, now.Format("2006-01-02"), cstTimeString(now)); err != nil {
		return "", false, "记录每日分析额度失败，请稍后重试"
	}
	return quotaID, true, ""
}

func (a *app) refundReportGenerationQuota(quotaID string, user *merchantUser) {
	if quotaID == "" || user == nil {
		return
	}
	a.db.Exec(`DELETE FROM analysis_daily_runs WHERE id = ? AND user_id = ?`, quotaID, user.ID)
}
