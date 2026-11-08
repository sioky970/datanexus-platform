package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 分析执行业务入口异步化（2026-11-06）
//
// 背景：单次 AI 生成常超过 100 秒，同步接口会被 Cloudflare / nginx 的上游读超时切断
// （nginx 记录 499，Go 侧 r.Context() 被取消，运行被标记 context canceled），
// 导致该维度的报告不落库，前端继续展示旧日期的缓存内容。
//
// 方案：POST /api/analysis/entries/{code}/execute 同步完成参数校验后立即返回 runId，
// 后台用独立 context 执行；前端轮询 GET /api/analysis/runs/{runId} 获取结果。
// 完成的任务在内存中保留 2 小时，供轮询与刷新后补取。

const analysisAsyncTTL = 2 * time.Hour

// analysisAsyncTask 单个异步分析任务的内存状态
type analysisAsyncTask struct {
	RunID      string
	MerchantID string
	EntryCode  string
	ShopID     string
	Status     string // running / succeeded / failed
	Result     *workflowRunDetail
	ErrMessage string
	ErrStatus  int
	ErrCode    int
	CreatedAt  time.Time
	FinishedAt time.Time
}

// analysisAsyncStore 异步任务内存表（进程内，重启丢失；报告本身已落 analysis_report_cache）
type analysisAsyncStore struct {
	mu    sync.Mutex
	items map[string]*analysisAsyncTask
}

func newAnalysisAsyncStore() *analysisAsyncStore {
	return &analysisAsyncStore{items: make(map[string]*analysisAsyncTask)}
}

// add 登记新任务，并顺带清理过期条目
func (s *analysisAsyncStore) add(t *analysisAsyncTask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(time.Now())
	s.items[t.RunID] = t
}

func (s *analysisAsyncStore) setResult(runID string, result *workflowRunDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.items[runID]
	if !ok {
		return
	}
	t.Status = "succeeded"
	t.Result = result
	t.FinishedAt = time.Now()
}

func (s *analysisAsyncStore) setError(runID string, status, code int, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.items[runID]
	if !ok {
		return
	}
	t.Status = "failed"
	t.ErrStatus = status
	t.ErrCode = code
	t.ErrMessage = message
	t.FinishedAt = time.Now()
}

func (s *analysisAsyncStore) get(runID string) (*analysisAsyncTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.items[runID]
	if !ok {
		return nil, false
	}
	// 返回副本，避免调用方读取时被后台 goroutine 并发改写
	cp := *t
	return &cp, true
}

func (s *analysisAsyncStore) cleanupLocked(now time.Time) {
	for id, t := range s.items {
		finished := !t.FinishedAt.IsZero() && now.Sub(t.FinishedAt) > analysisAsyncTTL
		stale := t.FinishedAt.IsZero() && now.Sub(t.CreatedAt) > 2*analysisAsyncTTL
		if finished || stale {
			delete(s.items, id)
		}
	}
}

func newAnalysisRunID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("arun_%d", time.Now().UnixNano())
	}
	return "arun_" + hex.EncodeToString(b)
}

// startBusinessEntryAsync 同步完成校验后异步执行分析，返回 runId。
// 校验类错误仍以 4xx 同步返回（如无生效套餐 40310/40311、入口禁用、店铺无权限）。
func (a *app) startBusinessEntryAsync(user *merchantUser, entry *businessEntryItem, payload fixedAnalysisRequest) (string, string, error) {
	if entry == nil || entry.Status != "enabled" {
		return "", "", &aiExecutionError{Status: http.StatusNotFound, Code: 40404, Message: "business entry not found or disabled"}
	}
	if a.analysisRuns == nil {
		a.analysisRuns = newAnalysisAsyncStore()
	}
	if err := normalizeFixedAnalysisRequest(&payload, entry.DefaultTitle); err != nil {
		return "", "", err
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return "", "", err
	}
	// 采集后置口径：店铺ID不再重复校验，统一归一到用户平台绑定店铺
	payload.ShopID = a.resolveEffectiveShopID(user, payload.ShopID)
	workflowPayload := a.buildWorkflowExecuteFromEntry(entry, payload)

	runID := newAnalysisRunID()
	owner := *user
	shopID := payload.ShopID
	entryCode := entry.EntryCode

	a.analysisRuns.add(&analysisAsyncTask{
		RunID:      runID,
		MerchantID: owner.MerchantID,
		EntryCode:  entryCode,
		ShopID:     shopID,
		Status:     "running",
		CreatedAt:  time.Now(),
	})

	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				a.analysisRuns.setError(runID, http.StatusInternalServerError, 50001, fmt.Sprintf("分析执行异常: %v", rec))
			}
		}()
		// 独立上下文：不随 HTTP 请求生命周期结束，避免长时间生成被上游超时切断
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()

		result, err := a.executeWorkflowRunCtx(ctx, &owner, workflowPayload)
		if err != nil {
			status, code := http.StatusInternalServerError, 50001
			if apiErr, ok := err.(*aiExecutionError); ok {
				status, code = apiErr.Status, apiErr.Code
			}
			a.analysisRuns.setError(runID, status, code, err.Error())
			return
		}
		// 执行成功后缓存报告，使刷新后仍可恢复
		if result != nil && result.Status == "succeeded" {
			a.saveAnalysisReportCache(&owner, shopID, entryCode, result)
		}
		a.analysisRuns.setResult(runID, result)
	}()

	return runID, shopID, nil
}

// handleAnalysisRunStatus GET /api/analysis/runs/{runId}
// 返回 { runId, status, entryCode, shopId, result?, errorMessage? }
func (a *app) handleAnalysisRunStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	runID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/analysis/runs/"), "/")
	if runID == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	if a.analysisRuns == nil {
		writeError(w, http.StatusNotFound, "analysis run not found", 40404)
		return
	}
	task, ok := a.analysisRuns.get(runID)
	if !ok || task.MerchantID != user.MerchantID {
		writeError(w, http.StatusNotFound, "analysis run not found", 40404)
		return
	}
	payload := map[string]interface{}{
		"runId":     task.RunID,
		"status":    task.Status,
		"entryCode": task.EntryCode,
		"shopId":    task.ShopID,
		"startedAt": task.CreatedAt.In(cstZone).Format("2006-01-02 15:04:05"),
	}
	if task.Result != nil {
		payload["result"] = task.Result
	}
	if task.Status == "failed" {
		payload["errorMessage"] = task.ErrMessage
		payload["errorStatus"] = task.ErrStatus
		payload["errorCode"] = task.ErrCode
	}
	if !task.FinishedAt.IsZero() {
		payload["finishedAt"] = task.FinishedAt.In(cstZone).Format("2006-01-02 15:04:05")
	}
	writeSuccess(w, payload)
}
