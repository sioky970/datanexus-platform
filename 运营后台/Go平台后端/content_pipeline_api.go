package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// ════════════════════════════════════════════════════════════════════════════
// 内容生成流水线 · 接口层（2026-12-01）
//
// 接口清单：
//   POST /api/content-pipeline/trigger          触发一次全量生成（唯一业务触发源是采集入库，
//                                               本接口只给测试端回填/排障用）
//   GET  /api/content-pipeline/jobs/latest      某店铺最近一次作业（运行中优先），前端挂载即拉
//   GET  /api/content-pipeline/jobs/{jobId}     轮询作业进度
//
// 响应按「星域 → 页面 → 章节」三层组织，前端可直接照星图渲染，不需要自己再分组。
// ════════════════════════════════════════════════════════════════════════════

// contentPipelineSectionView 章节视图
type contentPipelineSectionView struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Done  bool   `json:"done"`
}

// contentPipelineTaskView 页面视图
type contentPipelineTaskView struct {
	Key           string                       `json:"key"`
	Label         string                       `json:"label"`
	Constellation string                       `json:"constellation"`
	Kind          string                       `json:"kind"`
	Status        string                       `json:"status"`
	Progress      int                          `json:"progress"`
	Message       string                       `json:"message"`
	SectionTotal  int                          `json:"sectionTotal"`
	SectionDone   int                          `json:"sectionDone"`
	Sections      []contentPipelineSectionView `json:"sections"`
	Tokens        int                          `json:"tokens"`
	DurationMS    int64                        `json:"durationMs"`
	StartedAt     *string                      `json:"startedAt,omitempty"`
	FinishedAt    *string                      `json:"finishedAt,omitempty"`
}

// contentPipelineDomainView 星域视图
type contentPipelineDomainView struct {
	ID         string                    `json:"id"`
	Index      string                    `json:"index"`
	Label      string                    `json:"label"`
	Color      string                    `json:"color"`
	TotalPages int                       `json:"totalPages"`
	DonePages  int                       `json:"donePages"`
	Pages      []contentPipelineTaskView `json:"pages"`
}

// contentPipelineJobView 作业视图
type contentPipelineJobView struct {
	JobID         string                      `json:"jobId"`
	ShopID        string                      `json:"shopId"`
	Trigger       string                      `json:"trigger"`
	Status        string                      `json:"status"`
	TotalPages    int                         `json:"totalPages"`
	DonePages     int                         `json:"donePages"`
	FailedPages   int                         `json:"failedPages"`
	TotalSections int                         `json:"totalSections"`
	DoneSections  int                         `json:"doneSections"`
	Progress      int                         `json:"progress"`
	Message       string                      `json:"message"`
	CreatedAt     string                      `json:"createdAt"`
	StartedAt     string                      `json:"startedAt,omitempty"`
	FinishedAt    string                      `json:"finishedAt,omitempty"`
	ElapsedMS     int64                       `json:"elapsedMs"`
	Domains       []contentPipelineDomainView `json:"domains"`
}

func formatNullTimeValue(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.UTC().Format("2006-01-02T15:04:05Z")
}

// buildContentPipelineJobView 组装三层进度视图
func (a *app) buildContentPipelineJobView(job *contentPipelineJob) (*contentPipelineJobView, error) {
	tasks, err := a.loadContentPipelineTasks(job.ID, "")
	if err != nil {
		return nil, err
	}

	progress := 0
	if job.TotalSections > 0 {
		progress = job.DoneSections * 100 / job.TotalSections
	}
	if progress > 100 {
		progress = 100
	}
	if job.Status == contentJobSucceeded {
		progress = 100
	}

	elapsed := int64(0)
	if job.StartedAt.Valid {
		end := time.Now().UTC()
		if job.FinishedAt.Valid {
			end = job.FinishedAt.Time.UTC()
		}
		elapsed = end.Sub(job.StartedAt.Time.UTC()).Milliseconds()
		if elapsed < 0 {
			elapsed = 0
		}
	}

	view := &contentPipelineJobView{
		JobID:         job.ID,
		ShopID:        job.ShopID,
		Trigger:       job.Trigger,
		Status:        job.Status,
		TotalPages:    job.TotalPages,
		DonePages:     job.DonePages,
		FailedPages:   job.FailedPages,
		TotalSections: job.TotalSections,
		DoneSections:  job.DoneSections,
		Progress:      progress,
		Message:       job.Message,
		CreatedAt:     job.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		StartedAt:     formatNullTimeValue(job.StartedAt),
		FinishedAt:    formatNullTimeValue(job.FinishedAt),
		ElapsedMS:     elapsed,
		Domains:       make([]contentPipelineDomainView, 0, 5),
	}

	// 按蓝图顺序聚合（保证星域顺序固定为 01→05，不受任务表排序影响）
	domainIndex := make(map[string]int)
	for _, task := range tasks {
		idx, ok := domainIndex[task.DomainID]
		if !ok {
			view.Domains = append(view.Domains, contentPipelineDomainView{
				ID:    task.DomainID,
				Index: task.DomainIndex,
				Label: task.DomainLabel,
				Color: task.DomainColor,
				Pages: make([]contentPipelineTaskView, 0, 4),
			})
			idx = len(view.Domains) - 1
			domainIndex[task.DomainID] = idx
		}
		doneSet := make(map[string]struct{}, len(task.DoneCodes))
		for _, code := range task.DoneCodes {
			doneSet[code] = struct{}{}
		}
		sections := make([]contentPipelineSectionView, 0, len(task.Sections))
		for _, section := range task.Sections {
			_, done := doneSet[section.Code]
			sections = append(sections, contentPipelineSectionView{
				Code:  section.Code,
				Label: section.Label,
				Done:  done,
			})
		}
		started := formatNullTimeValue(task.StartedAt)
		finished := formatNullTimeValue(task.FinishedAt)
		pageView := contentPipelineTaskView{
			Key:           task.PageKey,
			Label:         task.PageLabel,
			Constellation: task.Constellation,
			Kind:          task.Kind,
			Status:        task.Status,
			Progress:      task.Progress,
			Message:       task.Message,
			SectionTotal:  task.SectionTotal,
			SectionDone:   task.SectionDone,
			Sections:      sections,
			Tokens:        task.Tokens,
			DurationMS:    task.DurationMS,
		}
		if started != "" {
			pageView.StartedAt = &started
		}
		if finished != "" {
			pageView.FinishedAt = &finished
		}
		d := &view.Domains[idx]
		d.Pages = append(d.Pages, pageView)
		if task.Status != contentTaskSkipped {
			d.TotalPages++
			if task.Status == contentTaskSucceeded {
				d.DonePages++
			}
		}
	}

	return view, nil
}

// handleContentPipelineTrigger POST /api/content-pipeline/trigger
func (a *app) handleContentPipelineTrigger(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ShopID          string `json:"shopId"`
		IncludeIndustry *bool  `json:"includeIndustry"`
		IncludePlan     *bool  `json:"includePlan"`
		// Force=true 强制全量重跑，忽略数据指纹（用户明确要求「重新生成」时使用）。
		Force bool `json:"force"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopID := strings.TrimSpace(payload.ShopID)
	if shopID == "" {
		writeError(w, http.StatusBadRequest, "shopId is required", 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	includeIndustry, includePlan := true, true
	if payload.IncludeIndustry != nil {
		includeIndustry = *payload.IncludeIndustry
	}
	if payload.IncludePlan != nil {
		includePlan = *payload.IncludePlan
	}
	job, err := a.createContentPipelineJob(user, shopID, contentPipelineTriggerManual, includeIndustry, includePlan, payload.Force)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	view, err := a.buildContentPipelineJobView(job)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, view)
}

// handleContentPipelineLatest GET /api/content-pipeline/jobs/latest?shopId=
func (a *app) handleContentPipelineLatest(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID == "" {
		// 注意：resolveEffectiveShopID 对空串是「原样返回」，不会补绑定店铺，
		// 所以这里必须先用 primary_shop_id 兜底，否则查 shop_id='' 永远返回空。
		shopID = strings.TrimSpace(user.PrimaryShopID)
	}
	if shopID == "" {
		writeSuccess(w, map[string]interface{}{"job": nil})
		return
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		writeError(w, http.StatusForbidden, err.Error(), 40301)
		return
	}
	job, err := a.latestContentPipelineJob(a.resolveEffectiveShopID(user, shopID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	if job == nil {
		writeSuccess(w, map[string]interface{}{"job": nil})
		return
	}
	view, err := a.buildContentPipelineJobView(job)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"job": view})
}

// handleContentPipelineJobRoutes GET /api/content-pipeline/jobs/{jobId}
func (a *app) handleContentPipelineJobRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	jobID := strings.TrimPrefix(r.URL.Path, "/api/content-pipeline/jobs/")
	jobID = strings.Trim(strings.TrimSpace(jobID), "/")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "jobId is required", 40001)
		return
	}
	job, err := a.loadContentPipelineJobRow(jobID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "job not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	if job.UserID != user.ID {
		writeError(w, http.StatusForbidden, "无权访问该作业", 40301)
		return
	}
	view, err := a.buildContentPipelineJobView(job)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, view)
}

// ════════════════════════════════════════════════════════════════════════════
// 入库触发
// ════════════════════════════════════════════════════════════════════════════

// contentPipelineTriggerCooldown 同一店铺两次自动触发的最小间隔。
// 采集常一次上传多个文件，逐文件入库会连续打点，冷却把这一批合并成一次全量生成。
var contentPipelineTriggerCooldown = time.Duration(envIntOr("CONTENT_PIPELINE_TRIGGER_COOLDOWN_MIN", 30)) * time.Minute

// maybeTriggerContentPipeline 采集数据入库成功后自动触发全量内容生成。
// 这是流水线唯一的业务触发源：前端不提供生成按钮，也不做「进页面自动补齐」。
// 任何异常都只打日志，绝不影响入库本身的结果。
func (a *app) maybeTriggerContentPipeline(user *merchantUser, shopID string) {
	if a == nil || user == nil || a.db == nil {
		return
	}
	effectiveShop := strings.TrimSpace(a.resolveEffectiveShopID(user, shopID))

	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[content-pipeline] trigger panic shop=%s: %v", effectiveShop, rec)
			}
		}()

		if running, err := a.findRunningContentPipelineJob(effectiveShop); err == nil && running != nil {
			log.Printf("[content-pipeline] trigger skipped: job=%s still running shop=%s", running.ID, effectiveShop)
			return
		}
		if !contentPipelineCooldownElapsed(a.db, effectiveShop, contentPipelineTriggerCooldown) {
			log.Printf("[content-pipeline] trigger skipped: in cooldown shop=%s", effectiveShop)
			return
		}
		job, err := a.createContentPipelineJob(user, effectiveShop, contentPipelineTriggerIngestion, true, true, false)
		if err != nil {
			log.Printf("[content-pipeline] trigger failed shop=%s: %v", effectiveShop, err)
			return
		}
		log.Printf("[content-pipeline] triggered by ingestion job=%s shop=%s", job.ID, effectiveShop)
	}()
}

// contentPipelineCooldownElapsed 冷却窗口内是否已经触发过
func contentPipelineCooldownElapsed(db *sql.DB, shopID string, cooldown time.Duration) bool {
	if cooldown <= 0 {
		return true
	}
	var last time.Time
	err := db.QueryRow(`SELECT created_at FROM content_pipeline_jobs
		WHERE shop_id = ? AND trigger_source = ? ORDER BY created_at DESC LIMIT 1`,
		shopID, contentPipelineTriggerIngestion).Scan(&last)
	if err != nil {
		return true
	}
	return time.Since(last.UTC()) >= cooldown
}
