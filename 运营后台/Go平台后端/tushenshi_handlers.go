package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// ---------- AI 图片上传（MinIO 中转） ----------

// handleAIImageUpload 接收前端图片，上传到 MinIO，返回预签名公网 URL
func (a *app) handleAIImageUpload(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form (max 10MB)", 40001)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required", 40002)
		return
	}
	defer file.Close()

	if header.Size > 5*1024*1024 {
		writeError(w, http.StatusBadRequest, "file too large (max 5MB)", 40003)
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true}
	if !allowedExts[ext] {
		writeError(w, http.StatusBadRequest, "unsupported image format, use jpg/png/webp/bmp", 40004)
		return
	}

	now := time.Now().UTC()
	fileID := fmt.Sprintf("aiimg-%d", now.UnixNano())
	objectKey := fmt.Sprintf("ai-image/%s/%s/%s%s",
		user.MerchantID,
		now.Format("2006/01"),
		fileID,
		ext,
	)

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, "seek failed", 50001)
		return
	}

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "image/jpeg"
	}

	storagePath, err := a.fileStore.PutObject(context.Background(), objectKey, mimeType, file, header.Size)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "upload failed: "+err.Error(), 50001)
		return
	}

	// 生成预签名 URL（7 天有效），供图省事 API 访问
	publicURL, err := a.generatePresignedURL(context.Background(), storagePath, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "generate url failed: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"fileId":      fileID,
		"url":         publicURL,
		"storagePath": storagePath,
		"fileName":    header.Filename,
		"fileSize":    header.Size,
		"mimeType":    mimeType,
	})
}

// generatePresignedURL 尝试用 MinIO 生成预签名 URL
func (a *app) generatePresignedURL(ctx context.Context, storagePath string, expiry time.Duration) (string, error) {
	if mfs, ok := a.fileStore.(*minioFileStorage); ok {
		return mfs.PresignedURL(ctx, storagePath, expiry)
	}
	return "", fmt.Errorf("presigned URL not supported for current storage provider (%s)", a.fileStore.ProviderName())
}

// ---------- 图省事代理接口 ----------

// handleAIImageModels 获取模型列表
func (a *app) handleAIImageModels(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	bizModule := r.URL.Query().Get("bizModule")
	data, err := a.tushenshi.GetModels(r.Context(), bizModule)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi api error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImageModelOptions 获取模型选项
func (a *app) handleAIImageModelOptions(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	modelKey := r.URL.Query().Get("modelKey")
	bizModule := r.URL.Query().Get("bizModule")
	ecommercePlatform := r.URL.Query().Get("ecommercePlatform")
	data, err := a.tushenshi.GetModelOptions(r.Context(), modelKey, bizModule, ecommercePlatform)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi api error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImagePlatforms 获取电商平台列表
func (a *app) handleAIImagePlatforms(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	data, err := a.tushenshi.GetEcommercePlatforms(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi api error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImagePointsPreview 额度预览
func (a *app) handleAIImagePointsPreview(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	params := map[string]string{}
	for _, key := range []string{"type", "generateCount", "referenceCount", "channelMode", "modelKey", "enablePlanConfirm", "stage"} {
		if v := r.URL.Query().Get(key); v != "" {
			params[key] = v
		}
	}
	data, err := a.tushenshi.GetPointsPreview(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi api error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// ---------- 任务管理 ----------

// handleAIImageTaskCreate 创建生图任务
func (a *app) handleAIImageTaskCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var reqBody map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}

	taskType, _ := reqBody["type"].(string)
	if taskType == "" {
		writeError(w, http.StatusBadRequest, "type is required", 40002)
		return
	}

	// 调用图省事 API 创建任务
	data, err := a.tushenshi.CreateTask(r.Context(), reqBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi create task error: "+err.Error(), 50002)
		return
	}

	// 解析 taskId
	var taskResp struct {
		TaskID string `json:"taskId"`
	}
	if err := json.Unmarshal(data, &taskResp); err != nil {
		log.Printf("[ai-image] parse taskId error: %v, data: %s", err, string(data))
	}

	// 记录到数据库
	if taskResp.TaskID != "" {
		paramsJSON, _ := json.Marshal(reqBody)
		refURLs, _ := json.Marshal(extractReferenceURLs(reqBody))
		modelKey, _ := reqBody["modelKey"].(string)
		channelMode, _ := reqBody["channelMode"].(string)
		aspectRatio, _ := reqBody["aspectRatio"].(string)
		quality, _ := reqBody["quality"].(string)
		language, _ := reqBody["language"].(string)
		generateCount := 0
		if gc, ok := reqBody["generateCount"].(float64); ok {
			generateCount = int(gc)
		}

		_, dbErr := a.db.Exec(`INSERT INTO ai_image_tasks (
			merchant_id, shop_id, task_id, task_type, status,
			model_key, channel_mode, aspect_ratio, quality, language,
			generate_count, reference_urls, params_json
		) VALUES (?, ?, ?, ?, 'PENDING', ?, ?, ?, ?, ?, ?, ?, ?)`,
			user.MerchantID,
			strings.TrimSpace(fmt.Sprintf("%v", reqBody["shopId"])),
			taskResp.TaskID, taskType,
			modelKey, channelMode, aspectRatio, quality, language,
			generateCount,
			json.RawMessage(refURLs),
			json.RawMessage(paramsJSON),
		)
		if dbErr != nil {
			log.Printf("[ai-image] insert task record error: %v", dbErr)
		}

		// 记录使用次数
		a.recordAIUsage(user.MerchantID,
			strings.TrimSpace(fmt.Sprintf("%v", reqBody["shopId"])),
			taskResp.TaskID, taskType, "create", generateCount, modelKey)
	}

	writeRawData(w, data)
}

// assertAIImageTaskOwner 校验图生数任务归属当前商户（跨用户隔离：
// 禁止查询/操作他人任务）。本地无记录时视为无权限（任务只能由本平台创建）。
func (a *app) assertAIImageTaskOwner(user *merchantUser, taskId string) bool {
	var merchantID string
	if err := a.db.QueryRow(`SELECT merchant_id FROM ai_image_tasks WHERE task_id = ? LIMIT 1`, taskId).Scan(&merchantID); err != nil {
		return false
	}
	return merchantID == user.MerchantID
}

// handleAIImageTaskStatus 查询任务状态
func (a *app) handleAIImageTaskStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/ai-image/task/")
	taskId := strings.Trim(trimmed, "/")
	if taskId == "" || strings.Contains(taskId, "/") {
		writeError(w, http.StatusBadRequest, "taskId is required", 40002)
		return
	}
	// 归属校验：禁止查询他人任务状态（跨用户隔离）
	if !a.assertAIImageTaskOwner(user, taskId) {
		writeError(w, http.StatusForbidden, "无权访问此任务", 40003)
		return
	}

	data, err := a.tushenshi.GetTaskStatus(r.Context(), taskId)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi task status error: "+err.Error(), 50002)
		return
	}

	// 尝试更新数据库状态
	var statusResp struct {
		List []struct {
			Status     string `json:"status"`
			PointsCost string `json:"pointsCost"`
			Images     []struct {
				Status string `json:"status"`
			} `json:"images"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &statusResp); err == nil && len(statusResp.List) > 0 {
		item := statusResp.List[0]
		status := item.Status
		if status != "" {
			_, _ = a.db.Exec(`UPDATE ai_image_tasks SET status = ?, updated_at = NOW() WHERE task_id = ?`,
				status, taskId)
		}

		// 任务完成时更新使用记录
		if status == "COMPLETED" {
			completedCount := 0
			for _, img := range item.Images {
				if img.Status == "COMPLETED" {
					completedCount++
				}
			}
			a.completeAIUsage(taskId, completedCount, item.PointsCost)
		} else if status == "FAILED" {
			a.completeAIUsage(taskId, 0, item.PointsCost)
		}
	}

	writeRawData(w, data)
}

// handleAIImageTaskConfirm 套图方案确认
func (a *app) handleAIImageTaskConfirm(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var reqBody struct {
		TaskID        string `json:"taskId"`
		PromptPlanJSON string `json:"promptPlanJson"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}
	if reqBody.TaskID == "" || reqBody.PromptPlanJSON == "" {
		writeError(w, http.StatusBadRequest, "taskId and promptPlanJson are required", 40002)
		return
	}
	// 归属校验：禁止确认他人任务方案（跨用户隔离）
	if !a.assertAIImageTaskOwner(user, reqBody.TaskID) {
		writeError(w, http.StatusForbidden, "无权操作此任务", 40003)
		return
	}

	data, err := a.tushenshi.ConfirmPlan(r.Context(), reqBody.TaskID, reqBody.PromptPlanJSON)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi confirm error: "+err.Error(), 50002)
		return
	}

	// 更新数据库状态为 GENERATING
	_, _ = a.db.Exec(`UPDATE ai_image_tasks SET status = 'GENERATING', updated_at = NOW() WHERE task_id = ?`, reqBody.TaskID)

	writeRawData(w, data)
}

// handleAIImageRegenerate 单张重绘
func (a *app) handleAIImageRegenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var reqBody map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}

	taskId, _ := reqBody["taskId"].(string)
	isGenerate, _ := reqBody["isGenerate"].(bool)
	// 归属校验：禁止重绘他人任务（跨用户隔离）
	if taskId != "" && !a.assertAIImageTaskOwner(user, taskId) {
		writeError(w, http.StatusForbidden, "无权操作此任务", 40003)
		return
	}

	var data json.RawMessage
	var err error
	if isGenerate {
		data, err = a.tushenshi.RegenerateGenerateImage(r.Context(), reqBody)
	} else {
		data, err = a.tushenshi.RegenerateImage(r.Context(), reqBody)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi regenerate error: "+err.Error(), 50002)
		return
	}

	_ = taskId

	// 记录重绘使用次数
	if taskId != "" {
		// 查询该任务类型
		var taskType string
		_ = a.db.QueryRow(`SELECT task_type FROM ai_image_tasks WHERE task_id = ?`, taskId).Scan(&taskType)
		if taskType == "" {
			taskType = "REGENERATE"
		}
		a.recordAIUsage(user.MerchantID, "", taskId, taskType, "regenerate", 1, "")
	}

	writeRawData(w, data)
}

// handleAIImageSceneStyles 场景裂变风格推荐
func (a *app) handleAIImageSceneStyles(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var reqBody map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}
	data, err := a.tushenshi.RecommendSceneStyles(r.Context(), reqBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi scene styles error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImageHistory 生图历史记录
func (a *app) handleAIImageHistory(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	params := map[string]string{}
	for _, key := range []string{"page", "pageSize", "type", "startTime", "endTime"} {
		if v := r.URL.Query().Get(key); v != "" {
			params[key] = v
		}
	}

	data, err := a.tushenshi.GetHistory(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi history error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImageHistoryDetail 历史详情
func (a *app) handleAIImageHistoryDetail(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/ai-image/history/")
	taskId := strings.Trim(trimmed, "/")
	if taskId == "" || strings.Contains(taskId, "/") {
		writeError(w, http.StatusBadRequest, "taskId is required", 40002)
		return
	}

	data, err := a.tushenshi.GetHistoryDetail(r.Context(), taskId)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi history detail error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImageTaskRating 任务评分
func (a *app) handleAIImageTaskRating(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var reqBody map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}
	data, err := a.tushenshi.RateTask(r.Context(), reqBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi rating error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// handleAIImageSellingPoints 卖点润色
func (a *app) handleAIImageSellingPoints(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var reqBody map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body", 40001)
		return
	}
	data, err := a.tushenshi.PolishSellingPoints(r.Context(), reqBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, "tushenshi selling points error: "+err.Error(), 50002)
		return
	}
	writeRawData(w, data)
}

// ---------- 路由分发 ----------

// handleAIImageTaskRoutes 处理 /api/ai-image/task/ 下的子路由
func (a *app) handleAIImageTaskRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/ai-image/task/")
	trimmed = strings.Trim(trimmed, "/")

	switch {
	case trimmed == "confirm" && r.Method == http.MethodPost:
		a.handleAIImageTaskConfirm(w, r, user)
	case trimmed == "rating" && r.Method == http.MethodPost:
		a.handleAIImageTaskRating(w, r, user)
	case trimmed != "" && r.Method == http.MethodGet:
		// /api/ai-image/task/{taskId}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/api/ai-image/task/" + trimmed
		a.handleAIImageTaskStatus(w, r2, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

// handleAIImageHistoryRoutes 处理 /api/ai-image/history/ 下的子路由
func (a *app) handleAIImageHistoryRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/ai-image/history/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "route not found", 40404)
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/api/ai-image/history/" + trimmed
	a.handleAIImageHistoryDetail(w, r2, user)
}

// ---------- 工具函数 ----------

// writeRawData 将图省事返回的原始 JSON data 直接包装为成功响应
func writeRawData(w http.ResponseWriter, data json.RawMessage) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	// 直接构造 {"code":20000,"msg":"ok","data":...} 响应
	if _, err := fmt.Fprintf(w, `{"code":%d,"msg":"ok","data":`, successCode); err != nil {
		log.Printf("write raw data header failed: %v", err)
		return
	}
	if _, err := w.Write(data); err != nil {
		log.Printf("write raw data body failed: %v", err)
		return
	}
	if _, err := w.Write([]byte("}")); err != nil {
		log.Printf("write raw data closing failed: %v", err)
	}
}

// extractReferenceURLs 从请求体中提取素材图 URL 列表
func extractReferenceURLs(reqBody map[string]interface{}) []string {
	urls := []string{}
	if arr, ok := reqBody["referenceUrls"].([]interface{}); ok {
		for _, u := range arr {
			if s, ok := u.(string); ok {
				urls = append(urls, s)
			}
		}
	}
	return urls
}

// ---------- AI 生图使用次数记录 ----------

// recordAIUsage 记录一次 AI 生图使用事件
func (a *app) recordAIUsage(merchantID, shopID, taskID, taskType, usageType string, requestedCount int, modelKey string) {
	_, err := a.db.Exec(`INSERT INTO ai_image_usage (
		merchant_id, shop_id, task_id, task_type, usage_type,
		requested_count, status, model_key
	) VALUES (?, ?, ?, ?, ?, ?, 'PENDING', ?)`,
		merchantID, shopID, taskID, taskType, usageType, requestedCount, modelKey)
	if err != nil {
		log.Printf("[ai-usage] record error: %v", err)
	}
}

// completeAIUsage 任务完成/失败时更新使用记录并汇总月度数据
func (a *app) completeAIUsage(taskID string, completedCount int, pointsCostStr string) {
	// 解析 pointsCost
	pointsCost := 0
	if pointsCostStr != "" {
		fmt.Sscanf(pointsCostStr, "%d", &pointsCost)
	}

	// 更新使用记录
	_, err := a.db.Exec(`UPDATE ai_image_usage
		SET status = CASE WHEN ? > 0 THEN 'COMPLETED' ELSE 'FAILED' END,
		    completed_count = ?,
		    points_cost = ?,
		    completed_at = NOW()
		WHERE task_id = ? AND status = 'PENDING'`,
		completedCount, completedCount, pointsCost, taskID)
	if err != nil {
		log.Printf("[ai-usage] complete error: %v", err)
		return
	}

	// 查找该任务的 merchant_id 和 task_type，用于更新月度汇总
	var merchantID, taskType string
	var createdAt time.Time
	err = a.db.QueryRow(`SELECT merchant_id, task_type, created_at FROM ai_image_usage WHERE task_id = ? LIMIT 1`, taskID).
		Scan(&merchantID, &taskType, &createdAt)
	if err != nil {
		log.Printf("[ai-usage] query for monthly summary error: %v", err)
		return
	}

	month := createdAt.Format("2006-01")
	requestedCount := 0
	_ = a.db.QueryRow(`SELECT COALESCE(SUM(requested_count), 0) FROM ai_image_usage WHERE task_id = ?`, taskID).Scan(&requestedCount)

	// UPSERT 月度汇总
	_, err = a.db.Exec(`INSERT INTO ai_image_usage_monthly (
		merchant_id, month, task_type, total_tasks, total_requested, total_completed, total_points
	) VALUES (?, ?, ?, 1, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		total_tasks     = total_tasks + 1,
		total_requested = total_requested + VALUES(total_requested),
		total_completed = total_completed + VALUES(total_completed),
		total_points    = total_points + VALUES(total_points)`,
		merchantID, month, taskType, requestedCount, completedCount, pointsCost)
	if err != nil {
		log.Printf("[ai-usage] monthly summary upsert error: %v", err)
	}

	// 同步更新 ai_image_tasks 表的 points_cost
	if pointsCost > 0 {
		_, _ = a.db.Exec(`UPDATE ai_image_tasks SET points_cost = ? WHERE task_id = ?`, pointsCost, taskID)
	}
}

// ---------- 使用统计查询接口 ----------

// handleAIImageUsageStats 查询商户 AI 生图使用统计
// GET /api/ai-image/usage-stats?month=2025-01&type=GENERATE
func (a *app) handleAIImageUsageStats(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	month := r.URL.Query().Get("month")
	taskType := r.URL.Query().Get("type")

	if month == "" {
		month = time.Now().Format("2006-01")
	}

	// 查询月度汇总
	type monthlyRow struct {
		TaskType       string `json:"taskType"`
		TotalTasks     int    `json:"totalTasks"`
		TotalRequested int    `json:"totalRequested"`
		TotalCompleted int    `json:"totalCompleted"`
		TotalPoints    int    `json:"totalPoints"`
	}

	query := `SELECT task_type, total_tasks, total_requested, total_completed, total_points
		FROM ai_image_usage_monthly
		WHERE merchant_id = ? AND month = ?`
	args := []interface{}{user.MerchantID, month}

	if taskType != "" {
		query += ` AND task_type = ?`
		args = append(args, taskType)
	}

	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query error: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	var items []monthlyRow
	var sumTasks, sumRequested, sumCompleted, sumPoints int
	for rows.Next() {
		var m monthlyRow
		if err := rows.Scan(&m.TaskType, &m.TotalTasks, &m.TotalRequested, &m.TotalCompleted, &m.TotalPoints); err != nil {
			continue
		}
		items = append(items, m)
		sumTasks += m.TotalTasks
		sumRequested += m.TotalRequested
		sumCompleted += m.TotalCompleted
		sumPoints += m.TotalPoints
	}

	if items == nil {
		items = []monthlyRow{}
	}

	// 查询当月总使用次数（直接从 usage 表计数，包含未完成的）
	var totalUsageCount int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM ai_image_usage WHERE merchant_id = ? AND created_at >= ? AND created_at < ?`,
		user.MerchantID, month+"-01", month+"-32").Scan(&totalUsageCount)

	writeSuccess(w, map[string]interface{}{
		"month":          month,
		"details":        items,
		"totalTasks":     sumTasks,
		"totalRequested": sumRequested,
		"totalCompleted": sumCompleted,
		"totalPoints":    sumPoints,
		"totalUsageCount": totalUsageCount,
	})
}
