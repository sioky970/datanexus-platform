package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ════════════════════════════════════════════════════════════════════════════
// 内容生成流水线 · 执行器（2026-12-01）
//
// 一条链路的完整生命周期：
//
//	采集入库成功
//	  → POST 内部触发 startContentPipeline（同一店铺同时只允许一个作业）
//	  → 落库 content_pipeline_jobs / content_pipeline_tasks（蓝图全量展开）
//	  → 阶段1：页面任务并发（每页一次 AI 调用，产出该页全部章节）
//	  → 阶段2：行业数据（复用既有十章节链路）
//	  → 阶段3：执行方案（必须最后跑：它要读本轮刚生成的分析报告方向）
//	  → 章节逐条 UPSERT 进 analysis_report_cache（前端读取口径完全不变）
//
// 为什么能比旧链路快一个数量级
//  1. 调用次数：42 个维度 → 15 个页面（页面内章节合并，一次输出）
//  2. 上下文只装载一次，放在 system 消息最前面；15 个任务的 system 前缀逐字节相同，
//     DeepSeek 命中上下文缓存后 prompt tokens 大幅下降，首字节时间也明显变短
//  3. 并发按页面算（默认 6），同一份数据同时推进 6 个页面，不再排队等单维度跑完
//  4. 关闭思考（DisableThinking）：思考 token 与正文共用一个输出上限，开着必然截断
//
// 为什么必须异步
//  单页生成普遍 40–90 秒，同步 HTTP 会被 Cloudflare / nginx 上游读超时切断（499），
//  任务白跑、内容不落库。进度由前端轮询 GET /api/content-pipeline/jobs/{id} 获取。
// ════════════════════════════════════════════════════════════════════════════

const (
	contentJobQueued    = "queued"
	contentJobRunning   = "running"
	contentJobSucceeded = "succeeded"
	contentJobPartial   = "partial"
	contentJobFailed    = "failed"
	contentJobCanceled  = "canceled"

	contentTaskQueued    = "queued"
	contentTaskRunning   = "running"
	contentTaskSucceeded = "succeeded"
	contentTaskFailed    = "failed"
	contentTaskSkipped   = "skipped"

	contentPipelineTriggerIngestion = "ingestion"
	contentPipelineTriggerManual    = "manual"

	contentPipelinePreset = "report_standard"
)

var (
	contentPipelineConcurrency = envIntOr("CONTENT_PIPELINE_CONCURRENCY", 6)
	contentPipelineAttempts    = envIntOr("CONTENT_PIPELINE_MAX_ATTEMPTS", 2)
	contentPipelinePageTimeout = time.Duration(envIntOr("CONTENT_PIPELINE_PAGE_TIMEOUT_SEC", 420)) * time.Second

	// contentPipelineLocks 同一店铺同时只允许一个作业在跑（防重复触发叠加计费）
	contentPipelineLocks sync.Map // shopID → jobID
)

// contentPipelineJob 一次「采集入库 → 全量内容」的作业
type contentPipelineJob struct {
	ID              string
	UserID          string
	MerchantID      string
	ShopID          string
	Trigger         string
	Status          string
	TotalPages      int
	DonePages       int
	FailedPages     int
	TotalSections   int
	DoneSections    int
	IncludeIndustry bool
	IncludePlan     bool
	Message         string
	CreatedAt       time.Time
	StartedAt       sql.NullTime
	FinishedAt      sql.NullTime
}

// contentTaskSection 章节在进度面板上的静态描述
type contentTaskSection struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// contentPipelineTask 一个页面（或一条旁路任务）
type contentPipelineTask struct {
	ID         string
	JobID      string
	UserID     string
	MerchantID string
	ShopID     string

	PageKey       string
	PageLabel     string
	DomainID      string
	DomainIndex   string
	DomainLabel   string
	DomainColor   string
	Constellation string
	Kind          string

	Status       string
	Progress     int
	Message      string
	Sections     []contentTaskSection
	DoneCodes    []string
	SectionDone  int
	SectionTotal int

	Tokens     int
	DurationMS int64
	Attempts   int

	CreatedAt  time.Time
	StartedAt  sql.NullTime
	FinishedAt sql.NullTime
}

// ════════════════════════════════════════════════════════════════════════════
// 建表
// ════════════════════════════════════════════════════════════════════════════

func ensureContentPipelineSchema(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS content_pipeline_jobs (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			user_id VARCHAR(64) NOT NULL,
			merchant_id VARCHAR(64) NOT NULL DEFAULT '',
			shop_id VARCHAR(64) NOT NULL DEFAULT '',
			trigger_source VARCHAR(24) NOT NULL DEFAULT 'ingestion',
			status VARCHAR(20) NOT NULL DEFAULT 'queued',
			total_pages INT NOT NULL DEFAULT 0,
			done_pages INT NOT NULL DEFAULT 0,
			failed_pages INT NOT NULL DEFAULT 0,
			total_sections INT NOT NULL DEFAULT 0,
			done_sections INT NOT NULL DEFAULT 0,
			include_industry TINYINT(1) NOT NULL DEFAULT 1,
			include_plan TINYINT(1) NOT NULL DEFAULT 1,
			fingerprint_json TEXT NULL COMMENT '本轮采集数据指纹（域 → 指纹），用于判断下次是否可复用',
			message VARCHAR(500) NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			started_at DATETIME NULL,
			finished_at DATETIME NULL,
			updated_at DATETIME NOT NULL,
			KEY idx_cpj_shop (shop_id, created_at),
			KEY idx_cpj_status (status)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS content_pipeline_tasks (
			id VARCHAR(64) NOT NULL PRIMARY KEY,
			job_id VARCHAR(64) NOT NULL DEFAULT '',
			user_id VARCHAR(64) NOT NULL,
			merchant_id VARCHAR(64) NOT NULL DEFAULT '',
			shop_id VARCHAR(64) NOT NULL DEFAULT '',
			page_key VARCHAR(64) NOT NULL DEFAULT '',
			page_label VARCHAR(80) NOT NULL DEFAULT '',
			domain_id VARCHAR(32) NOT NULL DEFAULT '',
			domain_index VARCHAR(8) NOT NULL DEFAULT '',
			domain_label VARCHAR(24) NOT NULL DEFAULT '',
			domain_color VARCHAR(16) NOT NULL DEFAULT '',
			constellation VARCHAR(32) NOT NULL DEFAULT '',
			kind VARCHAR(16) NOT NULL DEFAULT 'page',
			status VARCHAR(20) NOT NULL DEFAULT 'queued',
			progress INT NOT NULL DEFAULT 0,
			message VARCHAR(500) NOT NULL DEFAULT '',
			sections_json TEXT NULL,
			done_codes_json TEXT NULL,
			section_total INT NOT NULL DEFAULT 0,
			section_done INT NOT NULL DEFAULT 0,
			tokens INT NOT NULL DEFAULT 0,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			attempts INT NOT NULL DEFAULT 0,
			sort_no INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL,
			started_at DATETIME NULL,
			finished_at DATETIME NULL,
			updated_at DATETIME NOT NULL,
			KEY idx_cpt_job (job_id, sort_no),
			KEY idx_cpt_status (status)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	// 存量库补列：指纹列是 2026-12-01 新增，CREATE TABLE IF NOT EXISTS 不会给老表加字段
	if err := addColumnIfMissing(db, "content_pipeline_jobs", "fingerprint_json",
		"ALTER TABLE content_pipeline_jobs ADD COLUMN fingerprint_json TEXT NULL COMMENT '本轮采集数据指纹（域 → 指纹），用于判断下次是否可复用' AFTER include_plan"); err != nil {
		return err
	}
	return nil
}

// ════════════════════════════════════════════════════════════════════════════
// 作业创建
// ════════════════════════════════════════════════════════════════════════════

func newContentPipelineID(prefix string) string {
	token, err := randomToken(6)
	if err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + token
}

// createContentPipelineJob 展开蓝图落库并立即启动执行，返回作业快照。
// 同一店铺已有运行中的作业时直接返回那一个（不新建、不重复计费）。
//
// force=false 时按数据指纹跳过「依赖域未变化」的页面：这些任务一开始就落成
// skipped 并带上完成计数，页面继续展示上次落库的内容，不再调用 AI。
// force=true（用户明确要求重新生成）时全量重跑。
func (a *app) createContentPipelineJob(user *merchantUser, shopID, trigger string, includeIndustry, includePlan, force bool) (*contentPipelineJob, error) {
	if user == nil {
		return nil, errors.New("用户不能为空")
	}
	shopID = strings.TrimSpace(a.resolveEffectiveShopID(user, shopID))
	if strings.TrimSpace(trigger) == "" {
		trigger = contentPipelineTriggerIngestion
	}
	if running, err := a.findRunningContentPipelineJob(shopID); err == nil && running != nil {
		return running, nil
	}

	// 数据指纹：算不出来就退化成全量重跑，绝不因为指纹异常给用户看旧内容
	fingerprints, fpErr := a.computeContentFingerprints(shopID)
	if fpErr != nil {
		log.Printf("[content-pipeline] fingerprint failed shop=%s: %v（退化为全量重跑）", shopID, fpErr)
		fingerprints = nil
	}
	var previous *contentFingerprintSet
	var cachedCodes map[string]bool
	if !force && fingerprints != nil {
		previous = a.loadLastContentFingerprint(shopID)
		if previous != nil {
			// 指纹命中只是必要条件：正文可能已被缓存清理，缺内容时必须重跑
			cachedCodes = a.loadContentPipelineCachedCodes(shopID)
		}
	}

	now := time.Now().UTC()
	job := &contentPipelineJob{
		ID:              newContentPipelineID("cpj_"),
		UserID:          user.ID,
		MerchantID:      user.MerchantID,
		ShopID:          shopID,
		Trigger:         trigger,
		Status:          contentJobQueued,
		IncludeIndustry: includeIndustry,
		IncludePlan:     includePlan,
		TotalSections:   contentPipelineChapterCount(),
		CreatedAt:       now,
	}

	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO content_pipeline_jobs
		(id, user_id, merchant_id, shop_id, trigger_source, status, total_pages,
		 total_sections, include_industry, include_plan, fingerprint_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		job.ID, job.UserID, job.MerchantID, job.ShopID, job.Trigger, job.Status,
		len(contentPipelineBlueprint), job.TotalSections, boolToTinyInt(includeIndustry),
		boolToTinyInt(includePlan), encodeContentFingerprints(fingerprints), now, now); err != nil {
		return nil, err
	}

	reusedPages := 0
	for i, page := range contentPipelineBlueprint {
		sections := make([]contentTaskSection, 0, len(page.Chapters))
		for _, chapter := range page.Chapters {
			sections = append(sections, contentTaskSection{Code: chapter.Code, Label: chapter.Label})
		}
		sectionTotal := len(sections)
		if sectionTotal == 0 {
			sectionTotal = 1 // 旁路任务按 1 个进度单元计
		}
		// 旁路任务的初始状态：市场指数走独立日更链路，本流水线只占位不执行
		status := contentTaskQueued
		message := ""
		if page.Kind == contentTaskKindMarket {
			status = contentTaskSkipped
			message = page.Note
		}
		if page.Kind == contentTaskKindIndustry && !includeIndustry {
			status = contentTaskSkipped
			message = "本次未启用行业数据生成"
		}
		if page.Kind == contentTaskKindPlan && !includePlan {
			status = contentTaskSkipped
			message = "本次未启用执行方案生成"
		}

		// 数据指纹命中：该页依赖的数据域自上次成功生成以来没有变化，直接沿用上次内容。
		// 标记成 skipped 但对进度按「已完成」计，前端看到的是这一页有内容、只是没重跑。
		progress := 0
		sectionDone := 0
		doneCodes := ""
		if page.Kind == contentTaskKindPage && status == contentTaskQueued && !force &&
			previous != nil && !contentPageDataChanged(page.Key, previous, fingerprints) &&
			contentPageCacheReady(cachedCodes, page) {
			status = contentTaskSkipped
			message = contentPipelineReusedMessage
			progress = 100
			sectionDone = sectionTotal
			codes := make([]string, 0, len(page.Chapters))
			for _, chapter := range page.Chapters {
				codes = append(codes, chapter.Code)
			}
			if raw, err := json.Marshal(codes); err == nil {
				doneCodes = string(raw)
			}
			reusedPages++
		}

		sectionsJSON, _ := json.Marshal(sections)
		if _, err := tx.Exec(`INSERT INTO content_pipeline_tasks
			(id, job_id, user_id, merchant_id, shop_id, page_key, page_label,
			 domain_id, domain_index, domain_label, domain_color, constellation, kind,
			 status, message, sections_json, section_total, section_done, done_codes_json,
			 progress, sort_no, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			newContentPipelineID("cpt_"), job.ID, job.UserID, job.MerchantID, job.ShopID,
			page.Key, page.Label, page.DomainID, page.DomainIndex, page.DomainLabel,
			page.DomainColor, page.Constellation, page.Kind,
			status, message, string(sectionsJSON), sectionTotal, sectionDone, doneCodes,
			progress, i, now, now); err != nil {
			return nil, err
		}
	}
	if reusedPages > 0 {
		log.Printf("[content-pipeline] job=%s 复用 %d/%d 个页面（数据指纹未变化）",
			job.ID, reusedPages, len(contentPipelineBlueprint))
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// 已跳过的任务不该计入进度总量
	a.recountContentPipelineJob(job.ID)

	contentPipelineLocks.Store(job.ShopID, job.ID)
	go a.runContentPipeline(job.ID)

	return a.loadContentPipelineJobRow(job.ID)
}

func boolToTinyInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// recountContentPipelineJob 用任务表重算作业的计数（页面数 / 章节数）
//
// 口径（2026-12-01 调整）：市场指数是「本流水线不执行」的占位任务，任何口径都不计入；
// 因数据未变化而 skipped 的页面则计入 total 与 done——对用户而言这些页面有内容可看，
// 只是没有重新调用 AI，若不计入会让进度显示成「4/17」这种有误导性的数字。
func (a *app) recountContentPipelineJob(jobID string) {
	var totalPages, donePages, failedPages, totalSections, doneSections int
	row := a.db.QueryRow(`SELECT
		SUM(CASE WHEN page_key <> 'market-index' THEN 1 ELSE 0 END),
		SUM(CASE WHEN status = ? THEN 1 WHEN status = ? AND page_key <> 'market-index' THEN 1 ELSE 0 END),
		SUM(CASE WHEN status = ? THEN 1 ELSE 0 END),
		SUM(CASE WHEN page_key <> 'market-index' THEN section_total ELSE 0 END),
		SUM(section_done)
		FROM content_pipeline_tasks WHERE job_id = ?`,
		contentTaskSucceeded, contentTaskSkipped, contentTaskFailed, jobID)
	if err := row.Scan(&totalPages, &donePages, &failedPages, &totalSections, &doneSections); err != nil {
		return
	}
	a.db.Exec(`UPDATE content_pipeline_jobs SET total_pages = ?, done_pages = ?, failed_pages = ?,
		total_sections = ?, done_sections = ?, updated_at = ? WHERE id = ?`,
		totalPages, donePages, failedPages, totalSections, doneSections, time.Now().UTC(), jobID)
}

// ════════════════════════════════════════════════════════════════════════════
// 执行
// ════════════════════════════════════════════════════════════════════════════

// runContentPipeline 作业主流程（goroutine）
func (a *app) runContentPipeline(jobID string) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[content-pipeline] panic job=%s: %v", jobID, rec)
			a.finishContentPipelineJob(jobID, contentJobFailed, fmt.Sprintf("内部错误：%v", rec))
		}
	}()

	job, err := a.loadContentPipelineJobRow(jobID)
	if err != nil {
		log.Printf("[content-pipeline] load job failed job=%s: %v", jobID, err)
		return
	}
	user, err := a.getMerchantUserProfile(job.UserID)
	if err != nil || user == nil {
		a.finishContentPipelineJob(jobID, contentJobFailed, "作业发起用户不存在")
		return
	}

	startedAt := time.Now().UTC()
	a.db.Exec(`UPDATE content_pipeline_jobs SET status = ?, started_at = ?, updated_at = ? WHERE id = ?`,
		contentJobRunning, startedAt, startedAt, jobID)
	job.Status = contentJobRunning

	log.Printf("[content-pipeline] start job=%s shop=%s trigger=%s pages=%d",
		jobID, job.ShopID, job.Trigger, len(contentPipelineBlueprint))

	ctx := context.Background()
	shared := a.buildContentPipelineContext(ctx, user, job.ShopID)

	// ── 阶段 1：页面任务并发 ────────────────────────────────────────────
	pageTasks, err := a.loadContentPipelineTasks(jobID, contentTaskKindPage)
	if err != nil {
		a.finishContentPipelineJob(jobID, contentJobFailed, "读取任务失败："+err.Error())
		return
	}
	concurrency := contentPipelineConcurrency
	if concurrency < 1 {
		concurrency = 1
	}
	// 数据指纹命中的页面在创建时就已落成 skipped，这里只跑还需要生成的页面。
	queuedPages := 0
	for i := range pageTasks {
		if pageTasks[i].Status == contentTaskQueued {
			queuedPages++
		}
	}
	if queuedPages < len(pageTasks) {
		log.Printf("[content-pipeline] job=%s 本轮跳过 %d 个未变化页面，实际生成 %d 个",
			jobID, len(pageTasks)-queuedPages, queuedPages)
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i := range pageTasks {
		task := pageTasks[i]
		if task.Status != contentTaskQueued {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() {
				<-sem
				if rec := recover(); rec != nil {
					log.Printf("[content-pipeline] task panic task=%s: %v", task.ID, rec)
				}
			}()
			a.runContentPageTaskWithRetry(ctx, job, user, task, shared)
		}()
	}
	wg.Wait()

	// ── 阶段 2/3：行业数据 与 执行方案 并行 ────────────────────────────
	// 两者没有数据依赖：执行方案读的是本轮已落库的页面报告 + 日历 + 上期方案，
	// 行业数据只是它的补充素材。串行会让总时长相加（实测行业 6–7 分钟、
	// 方案 2–3 分钟，全量 6.4 分钟里行业占了大头），并行后总时长取较大值。
	// 另有一个健壮性收益：行业链路复用老异步批次，偶发「僵尸 generating」
	// （记录停在 generating 但生成 goroutine 已退出），串行会把它后面的
	// 方案阶段一起卡死，并行则最坏只丢行业这一页。
	var industryWG sync.WaitGroup
	industryWG.Add(1)
	go func() {
		defer industryWG.Done()
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[content-pipeline] industry panic job=%s: %v", jobID, rec)
			}
		}()
		if industryTask, err := a.loadContentPipelineTaskByKind(jobID, contentTaskKindIndustry); err == nil && industryTask != nil &&
			industryTask.Status == contentTaskQueued {
			a.runContentIndustryTask(ctx, job, user, *industryTask)
		}
	}()

	if planTask, err := a.loadContentPipelineTaskByKind(jobID, contentTaskKindPlan); err == nil && planTask != nil &&
		planTask.Status == contentTaskQueued {
		if queuedPages == 0 || a.contentPipelineDataUnchanged(jobID, job.ShopID) {
			// ① 全部页面都沿用旧内容，前提没变；② 有页面重跑但只是因为缓存正文被清理
			// （数据指纹整体未变），方案结论不会变。两种情况都直接复用上次方案，
			// 省掉四个周期共约 11 万 token。
			a.markContentTaskSkipped(planTask.ID, contentPipelineReusedMessage)
			log.Printf("[content-pipeline] job=%s 数据未变化（重跑 %d 页仅补正文），执行方案沿用上次结果", jobID, queuedPages)
		} else {
			a.runContentPlanTask(ctx, job, user, *planTask)
		}
	}

	industryWG.Wait()

	// ── 收尾 ──────────────────────────────────────────────────────────
	var failed int
	a.db.QueryRow(`SELECT COUNT(*) FROM content_pipeline_tasks WHERE job_id = ? AND status = ?`,
		jobID, contentTaskFailed).Scan(&failed)
	var doneSections int
	a.db.QueryRow(`SELECT COALESCE(SUM(section_done), 0) FROM content_pipeline_tasks WHERE job_id = ?`, jobID).Scan(&doneSections)
	status := contentJobSucceeded
	message := "全部页面内容已生成"
	if queuedPages == 0 && failed == 0 {
		// 数据指纹判定本轮无需重算：页面全部沿用旧内容，行业与方案也各自复用
		message = "数据未变化，已沿用上次生成的全部内容"
	}
	switch {
	case failed > 0 && doneSections == 0:
		// 一条内容都没落库：整单失败，前端显示为异常而不是「部分成功」，
		// 避免用户看到 partial 误以为有内容可看。
		status = contentJobFailed
		message = fmt.Sprintf("全部 %d 个页面生成失败", failed)
	case failed > 0:
		status = contentJobPartial
		message = fmt.Sprintf("%d 个页面生成失败，其余已完成", failed)
	}
	a.finishContentPipelineJob(jobID, status, message)
	contentPipelineLocks.Delete(job.ShopID)
	log.Printf("[content-pipeline] finish job=%s status=%s failed=%d", jobID, status, failed)
}

// markContentTaskSkipped 把任务标记为「跳过但已完成」：进度按 100% 计，
// 章节数按满额计，前端表现为这一页有内容、只是本轮没有重新生成。
func (a *app) markContentTaskSkipped(taskID, message string) {
	if strings.TrimSpace(taskID) == "" {
		return
	}
	now := time.Now().UTC()
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 100,
		section_done = section_total, message = ?, duration_ms = 0, finished_at = ?, updated_at = ?
		WHERE id = ?`,
		contentTaskSkipped, truncateReportMessage(message, 480), now, now, taskID)
}

func (a *app) finishContentPipelineJob(jobID, status, message string) {
	now := time.Now().UTC()
	a.recountContentPipelineJob(jobID)
	// 只有整单成功才保留指纹。有页面失败时，这批数据对应的内容并没有全部落库，
	// 若把指纹留着，下次触发会把这些失败页面误判成「数据未变化、沿用上次」，
	// 结果是用户永远看不到它们。清空指纹等于强制下次全量重来。
	if status != contentJobSucceeded {
		a.db.Exec(`UPDATE content_pipeline_jobs SET fingerprint_json = NULL WHERE id = ?`, jobID)
	}
	a.db.Exec(`UPDATE content_pipeline_jobs SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
		status, truncateReportMessage(message, 480), now, now, jobID)
	if job, err := a.loadContentPipelineJobRow(jobID); err == nil && job != nil {
		contentPipelineLocks.Delete(job.ShopID)
	}
}

// runContentPageTaskWithRetry 页面任务执行 + 一次重试
func (a *app) runContentPageTaskWithRetry(ctx context.Context, job *contentPipelineJob, user *merchantUser, task contentPipelineTask, shared string) {
	page, ok := contentPipelinePageIndex[task.PageKey]
	if !ok {
		a.failContentTask(task.ID, "页面蓝图缺失："+task.PageKey)
		return
	}
	attempts := contentPipelineAttempts
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := a.runContentPageTaskOnce(ctx, job, user, task, page, shared, attempt); err != nil {
			lastErr = err
			log.Printf("[content-pipeline] page failed task=%s page=%s attempt=%d/%d: %v",
				task.ID, task.PageKey, attempt, attempts, err)
			if attempt < attempts {
				time.Sleep(2 * time.Second)
			}
			continue
		}
		return
	}
	if lastErr != nil {
		a.failContentTask(task.ID, lastErr.Error())
	}
}

// runContentPageTaskOnce 一个页面：一次 AI 调用 → 拆章节 → 写缓存
func (a *app) runContentPageTaskOnce(ctx context.Context, job *contentPipelineJob, user *merchantUser,
	task contentPipelineTask, page contentPageTask, shared string, attempt int) error {

	taskStarted := time.Now()
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, attempts = ?, progress = ?, started_at = COALESCE(started_at, ?), updated_at = ? WHERE id = ?`,
		contentTaskRunning, attempt, 12, taskStarted.UTC(), taskStarted.UTC(), task.ID)

	taskCtx, cancel := context.WithTimeout(ctx, contentPipelinePageTimeout)
	defer cancel()

	systemPrompt := strings.TrimSpace(getPrompt("content_pipeline.system"))
	if systemPrompt == "" {
		systemPrompt = contentPipelineSystemPrompt
	}
	fullSystem := systemPrompt + "\n\n" + shared
	userPrompt := buildContentPipelinePagePrompt(page)

	outcome, err := a.executeMerchantAIPreset(taskCtx, user, aiExecuteInput{
		RequestID:   newContentPipelineID("cpreq_"),
		ClientType:  "server",
		ShopID:      job.ShopID,
		BizModule:   "content_pipeline",
		BizID:       job.ID,
		ModelPreset: contentPipelinePreset,
		Messages:    []aiMessage{{Role: "system", Content: fullSystem}, {Role: "user", Content: userPrompt}},
		// 输出协议是分隔符分段，不是 JSON：
		// 带 json_object 会强约束模型只能吐 JSON，和提示词里的「不要输出 JSON」打架，
		// 实测结果是模型返回空内容（17 个页面全空）。这里必须不设 response_format。
		ResponseFormat:  "",
		DisableThinking: true,
		MaxTokens:       page.MaxTokens,
	})
	if err != nil {
		a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = ?, updated_at = ? WHERE id = ?`,
			contentTaskQueued, 0, time.Now().UTC(), task.ID)
		return fmt.Errorf("AI 调用失败：%w", err)
	}

	rawText := ""
	tokens := 0
	if outcome != nil {
		if text, ok := outcome.OutputPayload["text"].(string); ok {
			rawText = text
		}
		if outcome.Result != nil {
			tokens = outcome.Result.Usage.TotalTokens
		}
	}
	sections, err := parseContentSections(rawText)
	if err != nil {
		return fmt.Errorf("返回内容解析失败：%w", err)
	}

	// 按蓝图顺序对齐：模型漏章节时只写回来的那些，缺的记进 message
	expected := make(map[string]contentChapter, len(page.Chapters))
	for _, chapter := range page.Chapters {
		expected[chapter.Code] = chapter
	}
	saved := make([]string, 0, len(sections))
	var missing []string
	for _, section := range sections {
		chapter, ok := expected[section.Code]
		if !ok {
			log.Printf("[content-pipeline] unexpected section code=%s page=%s (忽略)", section.Code, page.Key)
			continue
		}
		markdown := strings.TrimSpace(section.Markdown)
		if markdown == "" {
			missing = append(missing, chapter.Label)
			continue
		}
		markdown = kwInsightTermReplacer.Replace(markdown)
		if err := a.saveContentSectionCache(user, job.ShopID, chapter.Code, markdown, task.ID); err != nil {
			return fmt.Errorf("章节「%s」写入失败：%w", chapter.Label, err)
		}
		saved = append(saved, chapter.Code)
	}
	for _, chapter := range page.Chapters {
		if !containsString(saved, chapter.Code) && !containsString(missing, chapter.Label) {
			missing = append(missing, chapter.Label)
		}
	}
	if len(saved) == 0 {
		return errors.New("模型未返回任何有效章节")
	}

	duration := time.Since(taskStarted).Milliseconds()
	message := ""
	if len(missing) > 0 {
		message = "缺章节：" + strings.Join(missing, "、")
	}
	doneJSON, _ := json.Marshal(saved)
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 100, message = ?,
		done_codes_json = ?, section_done = ?, tokens = ?, duration_ms = ?, finished_at = ?, updated_at = ?
		WHERE id = ?`,
		contentTaskSucceeded, truncateReportMessage(message, 480), string(doneJSON), len(saved),
		tokens, duration, time.Now().UTC(), time.Now().UTC(), task.ID)

	a.recountContentPipelineJob(job.ID)
	log.Printf("[content-pipeline] page done page=%s sections=%d/%d tokens=%d duration=%dms",
		page.Key, len(saved), len(page.Chapters), tokens, duration)
	return nil
}

// contentSectionResult AI 返回的单个章节
type contentSectionResult struct {
	Code     string `json:"code"`
	Markdown string `json:"markdown"`
}

type contentSectionsPayload struct {
	Sections []contentSectionResult `json:"sections"`
}

// parseContentSections 容错解析：剥掉代码块围栏、找到最外层 JSON 对象
// sectionMarkerPattern 分隔符协议的段首标记。
// 2026-12-01 更换输出协议：原 JSON 协议下，模型只要在正文里写一个英文双引号
// 就会让整段 JSON 解析失败（实测「搜索质量」「用户行为」两个页面稳定复现，
// 重试也救不回来）。分隔符协议让正文完全不需要转义，从根上消除这类失败。
var sectionMarkerPattern = regexp.MustCompile(`<<<\s*SECTION\s*code\s*=\s*([A-Za-z0-9_\-]+)\s*>>>`)

// parseSectionMarkers 按 <<<SECTION code=xxx>>> / <<<END>>> 切分章节正文。
// 第二个返回值表示是否命中分隔符协议（未命中则回落到 JSON 解析）。
func parseSectionMarkers(text string) ([]contentSectionResult, bool) {
	locs := sectionMarkerPattern.FindAllStringSubmatchIndex(text, -1)
	if len(locs) == 0 {
		return nil, false
	}
	out := make([]contentSectionResult, 0, len(locs))
	for i, loc := range locs {
		code := text[loc[2]:loc[3]]
		start := loc[1]
		end := len(text)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := text[start:end]
		body = strings.ReplaceAll(body, "<<<END>>>", "")
		body = strings.TrimSpace(body)
		// 模型偶尔仍会套一层代码围栏，剥掉
		if strings.HasPrefix(body, "```") {
			body = stripJSONFence(body)
			body = strings.TrimSpace(body)
		}
		body = strings.Trim(body, "`")
		body = strings.TrimSpace(body)
		if body == "" {
			continue
		}
		out = append(out, contentSectionResult{Code: strings.TrimSpace(code), Markdown: body})
	}
	return out, true
}

func parseContentSections(raw string) ([]contentSectionResult, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, errors.New("模型返回为空")
	}
	// 主协议：分隔符分段
	if list, ok := parseSectionMarkers(text); ok {
		if len(list) == 0 {
			return nil, errors.New("分隔符段落为空")
		}
		return list, nil
	}
	// 兼容：旧 JSON 协议
	text = stripJSONFence(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("未找到 JSON 对象，首 120 字：%s", firstRunes(text, 120))
	}
	text = text[start : end+1]

	var payload contentSectionsPayload
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		// 兼容模型直接返回数组的写法
		var list []contentSectionResult
		if err2 := json.Unmarshal([]byte(text), &list); err2 == nil && len(list) > 0 {
			return list, nil
		}
		return nil, err
	}
	if len(payload.Sections) == 0 {
		return nil, errors.New("sections 数组为空")
	}
	for i := range payload.Sections {
		payload.Sections[i].Code = strings.TrimSpace(payload.Sections[i].Code)
	}
	return payload.Sections, nil
}

// stripJSONFence 去掉 ```json / ``` 围栏
func stripJSONFence(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return text
	}
	lines = lines[1:]
	if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func firstRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// saveContentSectionCache 单章节写入报告缓存（与旧链路同一张表、同一读取口径）
func (a *app) saveContentSectionCache(user *merchantUser, shopID, entryCode, markdown, taskID string) error {
	now := time.Now().UTC()
	cacheID := analysisReportCacheID(entryCode, shopID)
	_, err := a.db.Exec(`REPLACE INTO analysis_report_cache
		(id, merchant_id, shop_id, entry_code, workflow_run_id, report_markdown, chart_payloads_json, generated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cacheID, user.MerchantID, shopID, entryCode, "cpipe_"+taskID, markdown, "[]",
		now.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))
	return err
}

func (a *app) failContentTask(taskID, message string) {
	now := time.Now().UTC()
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
		contentTaskFailed, truncateReportMessage(message, 480), now, now, taskID)
	var jobID string
	a.db.QueryRow(`SELECT job_id FROM content_pipeline_tasks WHERE id = ?`, taskID).Scan(&jobID)
	if jobID != "" {
		a.recountContentPipelineJob(jobID)
	}
}

// runContentIndustryTask 复用既有行业数据链路
func (a *app) runContentIndustryTask(ctx context.Context, job *contentPipelineJob, user *merchantUser, task contentPipelineTask) {
	now := time.Now().UTC()
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 20, started_at = ?, updated_at = ? WHERE id = ?`,
		contentTaskRunning, now, now, task.ID)
	started := time.Now()

	err := a.runReportIndustryTask(ctx, &reportGenerationTask{
		ShopID: job.ShopID,
		Kind:   reportTaskKindIndustry,
	}, user)

	duration := time.Since(started).Milliseconds()
	if err != nil {
		a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, message = ?, duration_ms = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			contentTaskFailed, truncateReportMessage(err.Error(), 480), duration, time.Now().UTC(), time.Now().UTC(), task.ID)
	} else {
		doneJSON, _ := json.Marshal([]string{"industry-data"})
		a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 100, section_done = 1,
			done_codes_json = ?, duration_ms = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			contentTaskSucceeded, string(doneJSON), duration, time.Now().UTC(), time.Now().UTC(), task.ID)
	}
	a.recountContentPipelineJob(job.ID)
}

// runContentPlanTask 复用既有执行方案链路
func (a *app) runContentPlanTask(ctx context.Context, job *contentPipelineJob, user *merchantUser, task contentPipelineTask) {
	now := time.Now().UTC()
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 20, started_at = ?, updated_at = ? WHERE id = ?`,
		contentTaskRunning, now, now, task.ID)
	started := time.Now()

	err := a.runReportPlanTask(ctx, &reportGenerationTask{ShopID: job.ShopID, Kind: reportTaskKindPlan}, user)

	duration := time.Since(started).Milliseconds()
	if err != nil {
		a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, message = ?, duration_ms = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			contentTaskFailed, truncateReportMessage(err.Error(), 480), duration, time.Now().UTC(), time.Now().UTC(), task.ID)
	} else {
		doneJSON, _ := json.Marshal([]string{"execution-plan"})
		a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, progress = 100, section_done = 1,
			done_codes_json = ?, duration_ms = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
			contentTaskSucceeded, string(doneJSON), duration, time.Now().UTC(), time.Now().UTC(), task.ID)
	}
	a.recountContentPipelineJob(job.ID)
}

// ════════════════════════════════════════════════════════════════════════════
// 共享上下文（每次作业只构建一次，15 个页面复用）
// ════════════════════════════════════════════════════════════════════════════

func (a *app) buildContentPipelineContext(ctx context.Context, user *merchantUser, shopID string) string {
	var b strings.Builder

	shopName := a.executionPlanShopName(shopID)
	if shopName == "" {
		shopName = user.PrimaryShopName
	}
	if shopName == "" {
		shopName = "未命名店铺"
	}
	b.WriteString("【店铺】" + shopName + "\n")
	b.WriteString("【今日】" + time.Now().Format("2006-01-02") + "\n")

	// 采集入库事实（30 天）
	execCtx := &workflowExecutionContext{
		MerchantUser: user,
		Request:      workflowExecuteRequest{ShopID: shopID},
	}
	if collected, err := a.loadWorkflowShopOperationData(execCtx); err != nil {
		log.Printf("[content-pipeline] load operation data failed shop=%s: %v", shopID, err)
		b.WriteString("\n【采集数据】读取失败，本轮所有指标按「数据未采集」输出。\n")
	} else {
		facts := strings.TrimSpace(toStringLoose(collected["collectTaskFactsText"]))
		channel := strings.TrimSpace(toStringLoose(collected["channelText"]))
		// 上下文体积（2026-12-01 调）：这段 shared 会被原样拼进 15 个页面的 system 消息，
		// 每多 1 字就是 15 份的钱。此前的 18000 字节按字节截断，既会把中文从多字节
		// 字符中间切断，又把排在末尾的关键词排名整段扔掉（关键词页只能写「数据未采集」）。
		// 改用保头保尾截断：3800 字日记录（覆盖近 30 天趋势）+ 尾部关键词榜单。
		if facts != "" {
			b.WriteString("\n【采集事实 · 近 30 天】\n" + executionPlanTruncateSmart(facts, 3800, 0.62) + "\n")
		} else {
			b.WriteString("\n【采集事实】该店铺暂无采集入库数据。\n")
		}
		if channel != "" {
			b.WriteString("\n【渠道数据】\n" + executionPlanTruncateSmart(channel, 1200, 0.7) + "\n")
		}
	}

	// 关键词实采清单
	if catalog := strings.TrimSpace(a.executionPlanKeywordCatalog(user.ID, user.MerchantID, shopID)); catalog != "" {
		b.WriteString("\n【关键词实采】\n" + executionPlanTruncateSmart(catalog, 900, 0.75) + "\n")
	}

	// 行业 / 细分行业
	if binding, err := a.getUserIndustryBinding(user.ID); err == nil && binding != nil {
		name := strings.TrimSpace(binding.IndustryName)
		sub := strings.TrimSpace(binding.SubIndustry)
		if name != "" || sub != "" {
			b.WriteString(fmt.Sprintf("\n【行业】%s（细分：%s）\n", name, sub))
		}
	}

	// 节日日历（谋势与运营规划都要用）
	if calendar := strings.TrimSpace(a.executionPlanCalendarText()); calendar != "" {
		b.WriteString("\n【日历节点】\n" + executionPlanTruncateSmart(calendar, 1000, 0.8) + "\n")
	}

	_ = ctx
	return b.String()
}

// ════════════════════════════════════════════════════════════════════════════
// 查询
// ════════════════════════════════════════════════════════════════════════════

const contentPipelineJobColumns = `id, user_id, merchant_id, shop_id, trigger_source, status,
	total_pages, done_pages, failed_pages, total_sections, done_sections,
	include_industry, include_plan, message, created_at, started_at, finished_at`

func scanContentPipelineJob(scanner interface{ Scan(...interface{}) error }) (*contentPipelineJob, error) {
	var (
		job             contentPipelineJob
		includeIndustry int
		includePlan     int
	)
	if err := scanner.Scan(&job.ID, &job.UserID, &job.MerchantID, &job.ShopID, &job.Trigger, &job.Status,
		&job.TotalPages, &job.DonePages, &job.FailedPages, &job.TotalSections, &job.DoneSections,
		&includeIndustry, &includePlan, &job.Message, &job.CreatedAt, &job.StartedAt, &job.FinishedAt); err != nil {
		return nil, err
	}
	job.IncludeIndustry = includeIndustry == 1
	job.IncludePlan = includePlan == 1
	return &job, nil
}

func (a *app) loadContentPipelineJobRow(jobID string) (*contentPipelineJob, error) {
	row := a.db.QueryRow(`SELECT `+contentPipelineJobColumns+` FROM content_pipeline_jobs WHERE id = ?`, jobID)
	return scanContentPipelineJob(row)
}

// findRunningContentPipelineJob 找某店铺当前运行中的作业（含排队）
func (a *app) findRunningContentPipelineJob(shopID string) (*contentPipelineJob, error) {
	row := a.db.QueryRow(`SELECT `+contentPipelineJobColumns+` FROM content_pipeline_jobs
		WHERE shop_id = ? AND status IN (?, ?) ORDER BY created_at DESC LIMIT 1`,
		shopID, contentJobQueued, contentJobRunning)
	job, err := scanContentPipelineJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return job, err
}

// latestContentPipelineJob 某店铺最近一次作业（运行中优先）
func (a *app) latestContentPipelineJob(shopID string) (*contentPipelineJob, error) {
	row := a.db.QueryRow(`SELECT `+contentPipelineJobColumns+` FROM content_pipeline_jobs
		WHERE shop_id = ? ORDER BY
		CASE WHEN status IN (?, ?) THEN 0 ELSE 1 END, created_at DESC LIMIT 1`,
		shopID, contentJobQueued, contentJobRunning)
	job, err := scanContentPipelineJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return job, err
}

const contentPipelineTaskColumns = `id, job_id, user_id, merchant_id, shop_id, page_key, page_label,
	domain_id, domain_index, domain_label, domain_color, constellation, kind,
	status, progress, message, sections_json, done_codes_json, section_total, section_done,
	tokens, duration_ms, attempts, created_at, started_at, finished_at`

func (a *app) loadContentPipelineTasks(jobID, kind string) ([]contentPipelineTask, error) {
	query := `SELECT ` + contentPipelineTaskColumns + ` FROM content_pipeline_tasks WHERE job_id = ?`
	args := []interface{}{jobID}
	if strings.TrimSpace(kind) != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY sort_no ASC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]contentPipelineTask, 0, 16)
	for rows.Next() {
		task, err := scanContentPipelineTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *task)
	}
	return out, rows.Err()
}

func (a *app) loadContentPipelineTaskByKind(jobID, kind string) (*contentPipelineTask, error) {
	row := a.db.QueryRow(`SELECT `+contentPipelineTaskColumns+` FROM content_pipeline_tasks
		WHERE job_id = ? AND kind = ? ORDER BY sort_no ASC LIMIT 1`, jobID, kind)
	task, err := scanContentPipelineTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return task, err
}

func scanContentPipelineTask(scanner interface{ Scan(...interface{}) error }) (*contentPipelineTask, error) {
	var (
		task        contentPipelineTask
		sectionsRaw sql.NullString
		doneRaw     sql.NullString
	)
	if err := scanner.Scan(&task.ID, &task.JobID, &task.UserID, &task.MerchantID, &task.ShopID,
		&task.PageKey, &task.PageLabel, &task.DomainID, &task.DomainIndex, &task.DomainLabel,
		&task.DomainColor, &task.Constellation, &task.Kind, &task.Status, &task.Progress,
		&task.Message, &sectionsRaw, &doneRaw, &task.SectionTotal, &task.SectionDone,
		&task.Tokens, &task.DurationMS, &task.Attempts, &task.CreatedAt, &task.StartedAt, &task.FinishedAt); err != nil {
		return nil, err
	}
	if sectionsRaw.Valid && strings.TrimSpace(sectionsRaw.String) != "" {
		json.Unmarshal([]byte(sectionsRaw.String), &task.Sections)
	}
	if doneRaw.Valid && strings.TrimSpace(doneRaw.String) != "" {
		json.Unmarshal([]byte(doneRaw.String), &task.DoneCodes)
	}
	return &task, nil
}

// recoverContentPipeline 启动恢复：running / queued 作业统一标记失败并释放锁，
// 由用户下一次入库重新触发（不自动续跑，避免重启风暴时多个作业同时抢 AI 配额）。
func (a *app) recoverContentPipeline() {
	now := time.Now().UTC()
	res, err := a.db.Exec(`UPDATE content_pipeline_jobs SET status = ?, message = ?, finished_at = ?, updated_at = ?
		WHERE status IN (?, ?)`,
		contentJobFailed, "服务重启导致作业中断，下次采集入库后自动重跑", now, now,
		contentJobQueued, contentJobRunning)
	if err != nil {
		log.Printf("[content-pipeline] recover failed: %v", err)
		return
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		log.Printf("[content-pipeline] recovered %d interrupted jobs", affected)
	}
	a.db.Exec(`UPDATE content_pipeline_tasks SET status = ?, finished_at = ?, updated_at = ?
		WHERE status IN (?, ?)`,
		contentTaskFailed, now, now, contentTaskQueued, contentTaskRunning)
	contentPipelineLocks.Range(func(key, _ interface{}) bool {
		contentPipelineLocks.Delete(key)
		return true
	})
}
