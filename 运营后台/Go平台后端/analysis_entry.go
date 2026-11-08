package main

import (
	"database/sql"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
)

type fixedAnalysisRequest struct {
	RequestID     string                  `json:"requestId"`
	BizID         string                  `json:"bizId"`
	ShopID        string                  `json:"shopId"`
	Title         string                  `json:"title"`
	Prompt        string                  `json:"prompt"`
	FileIDs       []string                `json:"fileIds"`
	ContentBlocks []aiProcessContentBlock `json:"contentBlocks"`
	Input         map[string]interface{}  `json:"input"`
}

func ensureBusinessRequestID(prefix string, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value != "" {
		return value, nil
	}
	token, err := randomToken(10)
	if err != nil {
		return "", err
	}
	return prefix + token, nil
}

func normalizeFixedAnalysisRequest(payload *fixedAnalysisRequest, defaultTitle string) error {
	var err error
	payload.RequestID, err = ensureBusinessRequestID("analysis_", payload.RequestID)
	if err != nil {
		return &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to create request id"}
	}
	payload.BizID = strings.TrimSpace(payload.BizID)
	if payload.BizID == "" {
		payload.BizID = payload.RequestID
	}
	payload.ShopID = strings.TrimSpace(payload.ShopID)
	payload.Title = fallbackText(strings.TrimSpace(payload.Title), defaultTitle)
	payload.Prompt = strings.TrimSpace(payload.Prompt)
	payload.FileIDs = normalizeAttachmentIDs(payload.FileIDs)
	if payload.Input == nil {
		payload.Input = map[string]interface{}{}
	}
	if payload.Prompt == "" && len(payload.FileIDs) == 0 && len(payload.ContentBlocks) == 0 {
		return &aiExecutionError{Status: http.StatusBadRequest, Code: 40002, Message: "prompt, fileIds or contentBlocks is required"}
	}
	for i := range payload.ContentBlocks {
		payload.ContentBlocks[i].Name = fallbackText(strings.TrimSpace(payload.ContentBlocks[i].Name), fmt.Sprintf("content_%d", i+1))
		payload.ContentBlocks[i].Content = strings.TrimSpace(payload.ContentBlocks[i].Content)
	}
	return nil
}

func (a *app) parseUploadedAnalysisFiles(r *http.Request, user *merchantUser, bizModule, requestID, shopID string) ([]string, error) {
	files := make([]*multipart.FileHeader, 0)
	if r.MultipartForm != nil {
		files = append(files, r.MultipartForm.File["files"]...)
		files = append(files, r.MultipartForm.File["file"]...)
	}
	result := make([]string, 0, len(files))
	for _, header := range files {
		src, err := header.Open()
		if err != nil {
			return nil, err
		}
		item, err := a.createMerchantFileAsset(user, fileUploadInput{
			ShopID:         shopID,
			BizModule:      bizModule,
			BizType:        "workflow_analysis",
			BizID:          requestID,
			Visibility:     "merchant",
			IsInternalOnly: false,
			RelationRole:   "source",
		}, src, header)
		src.Close()
		if err != nil {
			return nil, err
		}
		result = append(result, item.ID)
	}
	return result, nil
}

func (a *app) executeFixedAnalysis(r *http.Request, user *merchantUser, bizModule, requestType, defaultTitle string, payload fixedAnalysisRequest) (*workflowRunDetail, error) {
	if err := normalizeFixedAnalysisRequest(&payload, defaultTitle); err != nil {
		return nil, err
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		return nil, err
	}
	// 采集后置口径：店铺ID不再重复校验，统一归一到用户平台绑定店铺
	payload.ShopID = a.resolveEffectiveShopID(user, payload.ShopID)
	return a.executeWorkflowRun(r, user, workflowExecuteRequest{
		RequestID:     payload.RequestID,
		BizModule:     bizModule,
		RequestType:   requestType,
		BizID:         payload.BizID,
		ShopID:        payload.ShopID,
		Title:         payload.Title,
		Prompt:        payload.Prompt,
		FileIDs:       payload.FileIDs,
		ContentBlocks: payload.ContentBlocks,
		Input:         payload.Input,
	})
}

func (a *app) handleFixedAnalysisJSON(w http.ResponseWriter, r *http.Request, user *merchantUser, bizModule, requestType, defaultTitle string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload fixedAnalysisRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.executeFixedAnalysis(r, user, bizModule, requestType, defaultTitle, payload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleFixedAnalysisUpload(w http.ResponseWriter, r *http.Request, user *merchantUser, bizModule, requestType, defaultTitle string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "failed to parse multipart form", 40001)
		return
	}
	payload := fixedAnalysisRequest{
		RequestID: strings.TrimSpace(r.FormValue("requestId")),
		BizID:     strings.TrimSpace(r.FormValue("bizId")),
		ShopID:    strings.TrimSpace(r.FormValue("shopId")),
		Title:     strings.TrimSpace(r.FormValue("title")),
		Prompt:    strings.TrimSpace(r.FormValue("prompt")),
	}
	if err := decodeJSONField(r.FormValue("contentBlocks"), &payload.ContentBlocks); err != nil {
		writeError(w, http.StatusBadRequest, "invalid contentBlocks", 40001)
		return
	}
	if err := decodeJSONField(r.FormValue("input"), &payload.Input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid input", 40001)
		return
	}
	if err := normalizeFixedAnalysisRequest(&payload, defaultTitle); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	fileIDs, err := a.parseUploadedAnalysisFiles(r, user, bizModule, payload.RequestID, payload.ShopID)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	payload.FileIDs = append(payload.FileIDs, fileIDs...)
	result, err := a.executeFixedAnalysis(r, user, bizModule, requestType, defaultTitle, payload)
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleReportAnalysis(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	entry, err := a.getBusinessEntryByRoutePath("report")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business entry not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
		return
	}
	a.handleBusinessEntryExecuteJSON(w, r, user, entry)
}

func (a *app) handleReportAnalysisUpload(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	entry, err := a.getBusinessEntryByRoutePath("report")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business entry not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
		return
	}
	a.handleBusinessEntryExecuteUpload(w, r, user, entry)
}

func (a *app) handleAdAnalysis(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	entry, err := a.getBusinessEntryByRoutePath("ad")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business entry not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
		return
	}
	a.handleBusinessEntryExecuteJSON(w, r, user, entry)
}

func (a *app) handleAdAnalysisUpload(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	entry, err := a.getBusinessEntryByRoutePath("ad")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business entry not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load business entry", 50001)
		return
	}
	a.handleBusinessEntryExecuteUpload(w, r, user, entry)
}
