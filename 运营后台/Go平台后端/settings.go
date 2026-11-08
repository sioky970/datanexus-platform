package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// ══════════════════════════════════════════════════════════════════════════════
// 设置页 API Handlers
// ══════════════════════════════════════════════════════════════════════════════

// handleSettingsProfile 处理用户资料 GET / PUT
// GET /api/settings/profile  — 获取用户资料（含解密后的联系人信息）
// PUT /api/settings/profile  — 更新用户资料（联系人信息加密后存储）
func (a *app) handleSettingsProfile(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetSettingsProfile(w, r, user)
	case http.MethodPut:
		a.handlePutSettingsProfile(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleGetSettingsProfile(w http.ResponseWriter, _ *http.Request, user *merchantUser) {
	// 获取最新资料（find 函数已经解密过，但这里再查一次确保最新）
	profile, err := a.getMerchantUserProfile(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load profile", 50001)
		return
	}
	if profile == nil {
		writeError(w, http.StatusNotFound, "user not found", 40404)
		return
	}

	// 获取店铺信息
	shopName := profile.PrimaryShopName
	shopID := profile.PrimaryShopID
	planType := ""
	joinDate := ""

	// 从 merchants 表获取套餐类型
	var merchantPlan, merchantStatus string
	_ = a.db.QueryRow(`SELECT plan_type, status FROM merchants WHERE id = ? LIMIT 1`, profile.MerchantID).
		Scan(&merchantPlan, &merchantStatus)
	planType = merchantPlan

	// 获取入驻时间
	var createdAt time.Time
	_ = a.db.QueryRow(`SELECT created_at FROM merchant_users WHERE id = ? LIMIT 1`, profile.ID).Scan(&createdAt)
	if !createdAt.IsZero() {
		joinDate = createdAt.UTC().Format("2006-01-02")
	}

	writeSuccess(w, map[string]interface{}{
		"userId":       profile.ID,
		"merchantId":   profile.MerchantID,
		"merchantName": profile.MerchantName,
		"username":     profile.Username,
		"displayName":  profile.DisplayName,
		"contactName":  profile.ContactName,
		"contactPhone": profile.ContactPhone,
		"email":        profile.Email,
		"phone":        profile.Phone,
		"wechat":       profile.Wechat,
		"region":       profile.Region,
		"address":      profile.Address,
		"shopName":     shopName,
		"shopId":       shopID,
		"plan":         planType,
		"joinDate":     joinDate,
		"roleCode":     profile.RoleCode,
	})
}

func (a *app) handlePutSettingsProfile(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var payload struct {
		ShopName     string `json:"shopName"`
		ContactName  string `json:"contactName"`
		ContactPhone string `json:"contactPhone"`
		Email        string `json:"email"`
		Phone        string `json:"phone"`
		Wechat       string `json:"wechat"`
		Region       string `json:"region"`
		Address      string `json:"address"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	// 去除首尾空白
	shopName := strings.TrimSpace(payload.ShopName)
	contactName := strings.TrimSpace(payload.ContactName)
	contactPhone := strings.TrimSpace(payload.ContactPhone)
	email := strings.TrimSpace(payload.Email)
	phone := strings.TrimSpace(payload.Phone)
	wechat := strings.TrimSpace(payload.Wechat)
	region := strings.TrimSpace(payload.Region)
	address := strings.TrimSpace(payload.Address)

	// 基本校验
	if contactPhone != "" && len(contactPhone) > 20 {
		writeError(w, http.StatusBadRequest, "联系电话格式不正确", 40002)
		return
	}
	if email != "" && !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "电子邮箱格式不正确", 40002)
		return
	}

	if err := a.updateMerchantUserProfile(user.ID, shopName, contactName, contactPhone, email, phone, wechat, region, address); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update profile", 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"message":     "资料更新成功",
		"shopName":     shopName,
		"contactName": contactName,
		"contactPhone": contactPhone,
		"email":       email,
		"phone":       phone,
		"wechat":      wechat,
		"region":      region,
		"address":     address,
	})
}

// isDefaultShopName 判断平台店铺名称是否仍为默认值（新建用户写入「默认店铺」，老数据可能为空串）。
func isDefaultShopName(name string) bool {
	t := strings.TrimSpace(name)
	return t == "" || t == "默认店铺"
}

// handleSettingsConfirmDefaultShop 客户端确认「京东当前店铺」即本店铺后，
// 把平台默认店铺名称改为京东店铺名称；每个用户仅有一次机会。
// POST /api/settings/confirm-default-shop  body {shopName, shopId?, merchantId?}
func (a *app) handleSettingsConfirmDefaultShop(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ShopName   string `json:"shopName"`
		ShopID     string `json:"shopId"`
		MerchantID string `json:"merchantId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopName := strings.TrimSpace(payload.ShopName)
	if shopName == "" {
		writeError(w, http.StatusBadRequest, "店铺名称不能为空", 40002)
		return
	}
	if len([]rune(shopName)) > 128 {
		writeError(w, http.StatusBadRequest, "店铺名称过长", 40002)
		return
	}
	if isDefaultShopName(shopName) {
		writeError(w, http.StatusBadRequest, "店铺名称不能为默认店铺", 40002)
		return
	}

	var currentName, primaryShopID string
	var confirmed int
	err := a.db.QueryRow(`SELECT COALESCE(primary_shop_name, ''), COALESCE(primary_shop_id, ''), COALESCE(default_shop_name_confirmed, 0)
		FROM merchant_users WHERE id = ? LIMIT 1`, user.ID).Scan(&currentName, &primaryShopID, &confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "用户不存在", 40404)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取店铺信息失败", 50001)
		return
	}
	if confirmed != 0 {
		writeError(w, http.StatusConflict, "默认店铺名称修改机会已使用，不可再次修改", 40901)
		return
	}
	if !isDefaultShopName(currentName) {
		writeError(w, http.StatusConflict, "平台店铺名称已不是默认店铺，无需确认修改", 40902)
		return
	}

	// 京东店铺身份校验：优先按主店铺 jd_shop_id 比对（兼容旧数据 primary_shop_id 直接存京东数字ID）；
	// 无数字ID可比对（未绑定 / 仅内部 shop- 标识）时不做强校验。
	boundJDShopID := strings.TrimSpace(primaryShopID)
	if primaryShopID != "" {
		var jdShopID string
		if err := a.db.QueryRow(`SELECT COALESCE(jd_shop_id, '') FROM shops WHERE id = ? LIMIT 1`, primaryShopID).Scan(&jdShopID); err == nil && strings.TrimSpace(jdShopID) != "" {
			boundJDShopID = strings.TrimSpace(jdShopID)
		}
	}
	if isPureDigits(boundJDShopID) {
		reportShopID := strings.TrimSpace(payload.ShopID)
		reportMerchantID := strings.TrimSpace(payload.MerchantID)
		if reportShopID != boundJDShopID && reportMerchantID != boundJDShopID {
			writeError(w, http.StatusForbidden, "京东店铺身份与平台绑定不一致，请联系客服核对", 40301)
			return
		}
	}

	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "更新店铺名称失败", 50001)
		return
	}
	defer tx.Rollback()
	// 带 default_shop_name_confirmed=0 条件更新，保证并发请求下也只有一次成功
	res, err := tx.Exec(`UPDATE merchant_users
		SET primary_shop_name = ?, default_shop_name_confirmed = 1, updated_at = ?
		WHERE id = ? AND default_shop_name_confirmed = 0`, shopName, now, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "更新店铺名称失败", 50001)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "默认店铺名称修改机会已使用，不可再次修改", 40901)
		return
	}
	if primaryShopID != "" {
		_, _ = tx.Exec(`UPDATE shops SET shop_name = ?, updated_at = ? WHERE id = ?`, shopName, now, primaryShopID)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "更新店铺名称失败", 50001)
		return
	}
	log.Printf("[settings] 默认店铺名称确认修改 user=%s shopName=%s", user.ID, shopName)
	writeSuccess(w, map[string]interface{}{"shopName": shopName, "updated": true})
}

// ══════════════════════════════════════════════════════════════════════════════

// handleSettingsChangePassword 修改密码
// POST /api/settings/change-password
func (a *app) handleSettingsChangePassword(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	payload.CurrentPassword = strings.TrimSpace(payload.CurrentPassword)
	payload.NewPassword = strings.TrimSpace(payload.NewPassword)
	payload.ConfirmPassword = strings.TrimSpace(payload.ConfirmPassword)

	if payload.CurrentPassword == "" || payload.NewPassword == "" || payload.ConfirmPassword == "" {
		writeError(w, http.StatusBadRequest, "请填写完整的密码信息", 40002)
		return
	}
	if payload.NewPassword != payload.ConfirmPassword {
		writeError(w, http.StatusBadRequest, "两次输入的新密码不一致", 40002)
		return
	}
	if len(payload.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "新密码至少需要 8 位", 40002)
		return
	}

	matched, err := a.changeMerchantUserPassword(user.ID, payload.CurrentPassword, payload.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to change password", 50001)
		return
	}
	if !matched {
		writeError(w, http.StatusUnauthorized, "当前密码不正确", 40011)
		return
	}

	writeSuccess(w, map[string]string{
		"message": "密码修改成功",
	})
}

// ══════════════════════════════════════════════════════════════════════════════

// defaultNotificationSettings 默认通知偏好
func defaultNotificationSettings() map[string]interface{} {
	return map[string]interface{}{
		"collectSuccess":    true,
		"collectFail":       true,
		"captchaAlert":      true,
		"reportReady":       true,
		"aiInsight":         true,
		"diagnosisWeekly":   false,
		"roiAlert":          true,
		"budgetWarn":        true,
		"adAbnormal":        true,
		"reviewAlert":       true,
		"stockAlert":        false,
		"competitorChange":  false,
	}
}

// handleSettingsNotifications 通知偏好 GET / PUT
// GET /api/settings/notifications  — 获取通知偏好
// PUT /api/settings/notifications  — 保存通知偏好
func (a *app) handleSettingsNotifications(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		a.handleGetSettingsNotifications(w, r, user)
	case http.MethodPut:
		a.handlePutSettingsNotifications(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleGetSettingsNotifications(w http.ResponseWriter, _ *http.Request, user *merchantUser) {
	settings, err := a.getMerchantNotificationSettings(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load notification settings", 50001)
		return
	}

	if settings == nil {
		// 返回默认设置
		writeSuccess(w, defaultNotificationSettings())
		return
	}

	// 解析 JSON 并返回
	var result map[string]interface{}
	if err := json.Unmarshal(settings, &result); err != nil {
		writeSuccess(w, defaultNotificationSettings())
		return
	}
	writeSuccess(w, result)
}

func (a *app) handlePutSettingsNotifications(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var payload map[string]interface{}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	settingsJSON, err := json.Marshal(payload)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encode settings", 50001)
		return
	}

	if err := a.upsertMerchantNotificationSettings(user.ID, settingsJSON); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save notification settings", 50001)
		return
	}

	writeSuccess(w, map[string]string{
		"message": "通知偏好已保存",
	})
}
