package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type merchantRecordItem struct {
	ID              string `json:"id"`
	UserID          string `json:"userId"`
	MerchantID      string `json:"merchantId"`
	MerchantNo      string `json:"merchantNo"`
	MerchantName    string `json:"merchantName"`
	Status          string `json:"status"`
	PlanType        string `json:"planType"`
	ContactName     string `json:"contactName"`
	ContactPhone    string `json:"contactPhone"`
	PrimaryShopID   string `json:"primaryShopId"`
	PrimaryShopName string `json:"primaryShopName"`
	// PrimaryShopJDID 绑定店铺对应的京东数字店铺ID（shops.jd_shop_id）。
	// 管理后台「绑定店铺 ID」按纯数字维护，列表/详情用它回显，避免展示内部标识
	// （shop- 前缀）与管理员输入值不一致造成误判。
	PrimaryShopJDID  string `json:"primaryShopJdId"`
	OwnerUserID      string `json:"ownerUserId"`
	OwnerUsername    string `json:"ownerUsername"`
	OwnerDisplayName string `json:"ownerDisplayName"`
	OwnerPhone       string `json:"ownerPhone"`
	Email            string `json:"email"`
	CurrentPlanCode  string `json:"currentPlanCode"`
	CurrentPlanName  string `json:"currentPlanName"`
	PagePermPlanID   string `json:"pagePermPlanId"`
	PagePermPlanName string `json:"pagePermPlanName"`
	HasAllCategories bool   `json:"hasAllCategories"`
	// UnlimitedCollect 无限次采集开关（管理后台按用户开启，开启后手动采集不受每日次数上限约束）
	UnlimitedCollect bool `json:"unlimitedCollect"`
	// DailyCollectLimit 每日采集次数上限（2026-11-04，管理后台按用户设置；0 = 不限）
	DailyCollectLimit int `json:"dailyCollectLimit"`
	// UnlimitedAnalysis 无限次分析开关（置 1 后「一键生成全部」每日次数不受限）
	UnlimitedAnalysis bool `json:"unlimitedAnalysis"`
	// DailyAnalysisLimit 每日分析次数上限（2026-11-05，管理后台按用户设置；0 = 不限，默认 1）
	DailyAnalysisLimit int    `json:"dailyAnalysisLimit"`
	ShopCount          int    `json:"shopCount"`
	ActiveShopCount    int    `json:"activeShopCount"`
	BoundShopCount     int    `json:"boundShopCount"`
	ExpiresAt          string `json:"expiresAt"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type adminMerchantDetailItem struct {
	Merchant *merchantRecordItem `json:"merchant"`
	Plan     *merchantPlanItem   `json:"plan"`
	Shops    []merchantShopItem  `json:"shops"`
	Summary  map[string]int      `json:"summary"`
}

type adminMerchantShopItem struct {
	ID              string `json:"id"`
	UserID          string `json:"userId"`
	MerchantID      string `json:"merchantId"`
	MerchantNo      string `json:"merchantNo"`
	MerchantName    string `json:"merchantName"`
	JDShopID        string `json:"jdShopId"`
	ShopName        string `json:"shopName"`
	ShopType        string `json:"shopType"`
	Status          string `json:"status"`
	BindStatus      string `json:"bindStatus"`
	CurrentPlanCode string `json:"currentPlanCode"`
	CurrentPlanName string `json:"currentPlanName"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

func normalizeMerchantStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "active":
		return "active"
	case "disabled", "inactive":
		return "disabled"
	default:
		return ""
	}
}

func buildMerchantNo(merchantID string) string {
	code := strings.ToUpper(strings.TrimSpace(merchantID))
	replacer := strings.NewReplacer("-", "", "_", "", " ", "")
	code = replacer.Replace(code)
	code = fallbackText(code, "MERCHANT")
	return "M-" + code
}

func (a *app) resolveMerchantIDForAdminScope(scopeID string) (string, error) {
	scopeID = strings.TrimSpace(scopeID)
	if scopeID == "" {
		return "", nil
	}
	var merchantID string
	err := a.db.QueryRow(`SELECT merchant_id FROM merchant_users WHERE id = ? LIMIT 1`, scopeID).Scan(&merchantID)
	if errors.Is(err, sql.ErrNoRows) {
		return scopeID, nil
	}
	if err != nil {
		return "", err
	}
	return merchantID, nil
}

func (a *app) listAdminMerchants(status, keyword, shopID string) ([]merchantRecordItem, error) {
	query := `SELECT
		u.id, u.id, u.merchant_id,
		COALESCE(NULLIF(u.merchant_no, ''), COALESCE(m.merchant_no, ''), ''),
		COALESCE(NULLIF(u.merchant_name, ''), COALESCE(m.merchant_name, ''), u.display_name, u.username),
		COALESCE(NULLIF(u.merchant_status, ''), COALESCE(m.status, ''), u.status, 'active'),
		COALESCE(m.plan_type, ''),
		COALESCE(NULLIF(u.contact_name, ''), COALESCE(m.contact_name, ''), u.display_name, ''),
		COALESCE(NULLIF(u.contact_phone, ''), COALESCE(m.contact_phone, ''), u.phone, ''),
		COALESCE(NULLIF(u.primary_shop_id, ''), ''),
		COALESCE(NULLIF(u.primary_shop_name, ''), ''),
		COALESCE((
			SELECT s.jd_shop_id FROM shops s
			WHERE s.merchant_id = u.merchant_id AND s.id = u.primary_shop_id
			LIMIT 1
		), ''),
		u.id, COALESCE(u.username, ''), COALESCE(u.display_name, ''), COALESCE(u.phone, ''), COALESCE(u.email, ''),
		COALESCE((
			SELECT COALESCE(NULLIF(pp.plan_code, ''), p.plan_code, '')
			FROM merchant_plans mp
			LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
			LEFT JOIN plan_definitions p ON p.id = mp.plan_id
			WHERE mp.merchant_id = u.merchant_id AND mp.status = 'active'
			ORDER BY mp.updated_at DESC, mp.created_at DESC
			LIMIT 1
		), ''),
		COALESCE((
			SELECT COALESCE(NULLIF(pp.plan_name, ''), p.plan_name, '')
			FROM merchant_plans mp
			LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
			LEFT JOIN plan_definitions p ON p.id = mp.plan_id
			WHERE mp.merchant_id = u.merchant_id AND mp.status = 'active'
			ORDER BY mp.updated_at DESC, mp.created_at DESC
			LIMIT 1
		), ''),
		COALESCE(u.page_perm_plan_id, ''),
		COALESCE((
			SELECT pp.plan_name FROM page_permission_plans pp WHERE pp.id = u.page_perm_plan_id LIMIT 1
		), ''),
		(SELECT COUNT(*) FROM shops s WHERE s.merchant_id = u.merchant_id),
		(SELECT COUNT(*) FROM shops s WHERE s.merchant_id = u.merchant_id AND s.status = 'active'),
		(SELECT COUNT(*) FROM shops s WHERE s.merchant_id = u.merchant_id AND s.bind_status = 'bound'),
		u.created_at, u.updated_at, u.expires_at, u.has_all_categories, u.unlimited_collect, u.daily_collect_limit, u.unlimited_analysis, u.daily_analysis_limit
		FROM merchant_users u
		LEFT JOIN merchants m ON m.id = u.merchant_id
		WHERE 1 = 1`
	args := make([]interface{}, 0, 4)
	if status != "" {
		query += ` AND COALESCE(NULLIF(u.merchant_status, ''), COALESCE(m.status, ''), u.status, 'active') = ?`
		args = append(args, status)
	}
	if shopID != "" {
		query += ` AND EXISTS (
			SELECT 1 FROM shops s
			WHERE s.merchant_id = u.merchant_id AND (s.id = ? OR s.jd_shop_id = ?)
		)`
		args = append(args, shopID, shopID)
	}
	if keyword != "" {
		query += ` AND (
			u.username LIKE ? OR
			u.display_name LIKE ? OR
			u.merchant_no LIKE ? OR
			u.merchant_name LIKE ? OR
			u.contact_name LIKE ? OR
			u.contact_phone LIKE ? OR
			m.merchant_no LIKE ? OR
			m.merchant_name LIKE ? OR
			u.username LIKE ? OR
			u.display_name LIKE ?
		)`
		likeText := "%" + keyword + "%"
		args = append(args, likeText, likeText, likeText, likeText, likeText, likeText, likeText, likeText, likeText, likeText)
	}
	query += ` ORDER BY u.updated_at DESC, u.created_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]merchantRecordItem, 0)
	for rows.Next() {
		var (
			item      merchantRecordItem
			createdAt time.Time
			updatedAt time.Time
			expiresAt sql.NullTime
		)
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.MerchantID,
			&item.MerchantNo,
			&item.MerchantName,
			&item.Status,
			&item.PlanType,
			&item.ContactName,
			&item.ContactPhone,
			&item.PrimaryShopID,
			&item.PrimaryShopName,
			&item.PrimaryShopJDID,
			&item.OwnerUserID,
			&item.OwnerUsername,
			&item.OwnerDisplayName,
			&item.OwnerPhone,
			&item.Email,
			&item.CurrentPlanCode,
			&item.CurrentPlanName,
			&item.PagePermPlanID,
			&item.PagePermPlanName,
			&item.ShopCount,
			&item.ActiveShopCount,
			&item.BoundShopCount,
			&createdAt,
			&updatedAt,
			&expiresAt,
			&item.HasAllCategories,
			&item.UnlimitedCollect,
			&item.DailyCollectLimit,
			&item.UnlimitedAnalysis,
			&item.DailyAnalysisLimit,
		); err != nil {
			return nil, err
		}
		item.MerchantNo = fallbackText(strings.TrimSpace(item.MerchantNo), buildMerchantNo(item.MerchantID))
		item.MerchantName = fallbackText(
			strings.TrimSpace(item.MerchantName),
			fallbackText(item.OwnerDisplayName, fallbackText(item.OwnerUsername, item.MerchantID)),
		)
		item.ContactName = fallbackText(strings.TrimSpace(item.ContactName), item.OwnerDisplayName)
		item.ContactPhone = fallbackText(strings.TrimSpace(item.ContactPhone), item.OwnerPhone)
		// 绑定店铺的京东数字店铺ID：店铺记录缺失（存量数据直接存数字商家ID）时回退绑定值本身
		item.PrimaryShopJDID = strings.TrimSpace(item.PrimaryShopJDID)
		if item.PrimaryShopJDID == "" && isPureDigits(item.PrimaryShopID) {
			item.PrimaryShopJDID = item.PrimaryShopID
		}
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		if expiresAt.Valid {
			item.ExpiresAt = expiresAt.Time.UTC().Format("2006-01-02 15:04:05")
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) getAdminMerchantByID(id string) (*merchantRecordItem, error) {
	rows, err := a.listAdminMerchants("", "", "")
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, nil
}

func (a *app) listAdminShops(merchantID, status, bindStatus, keyword string) ([]adminMerchantShopItem, error) {
	resolvedMerchantID, err := a.resolveMerchantIDForAdminScope(merchantID)
	if err != nil {
		return nil, err
	}
	query := `SELECT
		s.id, u.id, s.merchant_id,
		COALESCE(NULLIF(u.merchant_no, ''), COALESCE(m.merchant_no, ''), ''),
		COALESCE(NULLIF(u.merchant_name, ''), COALESCE(m.merchant_name, ''), u.display_name, u.username),
		s.jd_shop_id, s.shop_name, s.shop_type, s.status, s.bind_status,
		COALESCE((
			SELECT COALESCE(NULLIF(pp.plan_code, ''), p.plan_code, '')
			FROM merchant_plans mp
			LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
			LEFT JOIN plan_definitions p ON p.id = mp.plan_id
			WHERE mp.merchant_id = s.merchant_id AND mp.status = 'active'
			ORDER BY mp.updated_at DESC, mp.created_at DESC
			LIMIT 1
		), ''),
		COALESCE((
			SELECT COALESCE(NULLIF(pp.plan_name, ''), p.plan_name, '')
			FROM merchant_plans mp
			LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
			LEFT JOIN plan_definitions p ON p.id = mp.plan_id
			WHERE mp.merchant_id = s.merchant_id AND mp.status = 'active'
			ORDER BY mp.updated_at DESC, mp.created_at DESC
			LIMIT 1
		), ''),
		s.created_at, s.updated_at
		FROM shops s
		INNER JOIN merchant_users u ON u.merchant_id = s.merchant_id
		LEFT JOIN merchants m ON m.id = s.merchant_id
		WHERE 1 = 1`
	args := make([]interface{}, 0, 4)
	if resolvedMerchantID != "" {
		query += ` AND s.merchant_id = ?`
		args = append(args, resolvedMerchantID)
	}
	if status != "" {
		query += ` AND s.status = ?`
		args = append(args, status)
	}
	if bindStatus != "" {
		query += ` AND s.bind_status = ?`
		args = append(args, bindStatus)
	}
	if keyword != "" {
		query += ` AND (s.shop_name LIKE ? OR s.jd_shop_id LIKE ? OR m.merchant_name LIKE ? OR m.merchant_no LIKE ?)`
		likeText := "%" + keyword + "%"
		args = append(args, likeText, likeText, likeText, likeText)
	}
	query += ` ORDER BY s.updated_at DESC, s.created_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminMerchantShopItem, 0)
	for rows.Next() {
		var (
			item      adminMerchantShopItem
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.MerchantID,
			&item.MerchantNo,
			&item.MerchantName,
			&item.JDShopID,
			&item.ShopName,
			&item.ShopType,
			&item.Status,
			&item.BindStatus,
			&item.CurrentPlanCode,
			&item.CurrentPlanName,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, err
		}
		item.MerchantNo = fallbackText(strings.TrimSpace(item.MerchantNo), buildMerchantNo(item.MerchantID))
		item.MerchantName = fallbackText(strings.TrimSpace(item.MerchantName), item.MerchantID)
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) getAdminShopByID(id string) (*adminMerchantShopItem, error) {
	rows, err := a.listAdminShops("", "", "", "")
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, nil
}

func (a *app) handleAdminMerchants(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		status := normalizeMerchantStatus(r.URL.Query().Get("status"))
		if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" && status == "" {
			writeError(w, http.StatusBadRequest, "invalid status", 40002)
			return
		}
		rows, err := a.listAdminMerchants(
			status,
			strings.TrimSpace(r.URL.Query().Get("keyword")),
			strings.TrimSpace(r.URL.Query().Get("shopId")),
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchants", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload struct {
			MerchantName     string  `json:"merchantName"`
			Username         string  `json:"username"`
			Password         string  `json:"password"`
			Status           *string `json:"status"`
			ContactName      string  `json:"contactName"`
			ContactPhone     string  `json:"contactPhone"`
			OwnerDisplayName string  `json:"ownerDisplayName"`
			OwnerPhone       string  `json:"ownerPhone"`
			Email            string  `json:"email"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		merchantName := strings.TrimSpace(payload.MerchantName)
		username := strings.TrimSpace(payload.Username)
		password := strings.TrimSpace(payload.Password)
		if merchantName == "" {
			writeError(w, http.StatusBadRequest, "merchantName cannot be empty", 40002)
			return
		}
		if username == "" {
			writeError(w, http.StatusBadRequest, "username cannot be empty", 40002)
			return
		}
		if password == "" {
			writeError(w, http.StatusBadRequest, "password cannot be empty", 40002)
			return
		}
		status := "active"
		if payload.Status != nil {
			status = normalizeMerchantStatus(*payload.Status)
			if status == "" {
				writeError(w, http.StatusBadRequest, "invalid status", 40002)
				return
			}
		}
		created, err := a.createAdminMerchant(merchantName, username, password, status,
			strings.TrimSpace(payload.ContactName),
			strings.TrimSpace(payload.ContactPhone),
			strings.TrimSpace(payload.OwnerDisplayName),
			strings.TrimSpace(payload.OwnerPhone),
			strings.TrimSpace(payload.Email))
		if err != nil {
			log.Printf("[ERROR] createAdminMerchant failed: %v", err)
			if me, ok := err.(*mysql.MySQLError); ok {
				switch me.Number {
				case 1062:
					if field, code, mapped := mapMerchantDuplicate(me); mapped {
						writeErrorDetail(w, http.StatusConflict, "数据已存在："+field, code, withField(field), withRule("unique"), withDetail(map[string]interface{}{
							"mysqlCode":    me.Number,
							"mysqlMessage": me.Message,
						}))
						return
					}
					writeErrorDetail(w, http.StatusConflict, "数据已存在", codeUsernameExists, withRule("unique"), withDetail(map[string]interface{}{
						"mysqlCode":    me.Number,
						"mysqlMessage": me.Message,
					}))
					return
				case 1452:
					writeErrorDetail(w, http.StatusInternalServerError, "数据约束冲突：外键缺失", codeDBConstraint, withRule("foreignKey"), withDetail(map[string]interface{}{
						"mysqlCode": me.Number,
					}))
					return
				case 1048:
					writeErrorDetail(w, http.StatusInternalServerError, "数据约束冲突：字段不允许为空", codeDBConstraint, withRule("notNull"), withDetail(map[string]interface{}{
						"mysqlCode": me.Number,
					}))
					return
				case 1366, 1264, 1406:
					writeErrorDetail(w, http.StatusBadRequest, "数据约束冲突：字段值非法", codeFieldFormatInvalid, withRule("format:db"), withDetail(map[string]interface{}{
						"mysqlCode":    me.Number,
						"mysqlMessage": me.Message,
					}))
					return
				case 1213:
					writeErrorDetail(w, http.StatusInternalServerError, "数据库事务冲突，请稍后重试", codeDBDeadlock)
					return
				case 1205:
					writeErrorDetail(w, http.StatusInternalServerError, "数据库等待超时，请稍后重试", codeDBTimeout)
					return
				}
			}
			if errors.Is(err, sql.ErrNoRows) {
				writeErrorDetail(w, http.StatusNotFound, "merchant not found", 40404)
				return
			}
			if strings.Contains(err.Error(), "id generate failed") {
				writeErrorDetail(w, http.StatusInternalServerError, "资源 ID 生成失败", codeIDGenerateFailed)
				return
			}
			if strings.Contains(err.Error(), "password hash failed") {
				writeErrorDetail(w, http.StatusInternalServerError, "密码加密失败", codePasswordHashFailed)
				return
			}
			writeErrorDetail(w, http.StatusInternalServerError, "创建用户失败："+err.Error(), codeInternalError, withDetail(map[string]interface{}{
				"rawError": err.Error(),
			}))
			return
		}
		a.recordAdminAuditLog(r, user, "merchant.create", "merchant", created.ID, "后台创建商户用户", auditDetailMap(
			"merchantName", created.MerchantName,
			"username", created.OwnerUsername,
			"status", created.Status,
		))
		writeSuccess(w, created)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func mapMerchantDuplicate(err *mysql.MySQLError) (string, int, bool) {
	// me.Message 形如 "Duplicate entry 'xxx' for key 'merchant_users.username'"
	msg := strings.ToLower(err.Message)
	switch {
	case strings.Contains(msg, "merchant_users.username"), strings.Contains(msg, ".username"):
		return "username", codeUsernameExists, true
	case strings.Contains(msg, "merchant_users.email"), strings.Contains(msg, ".email"):
		return "email", 40903, true
	case strings.Contains(msg, "merchant_users.phone"), strings.Contains(msg, ".phone"):
		return "phone", 40904, true
	case strings.Contains(msg, "merchants.merchant_no"), strings.Contains(msg, "merchant_no"):
		return "merchantNo", 40902, true
	case strings.Contains(msg, "shops.jd_shop_id"), strings.Contains(msg, "jd_shop_id"):
		return "jdShopId", 40905, true
	}
	return "", 0, false
}

func (a *app) handleAdminMerchantRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/merchants/"), "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "merchant route not found", 40404)
		return
	}
	switch r.Method {
	case http.MethodGet:
		merchant, err := a.getAdminMerchantByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant", 50001)
			return
		}
		if merchant == nil {
			writeError(w, http.StatusNotFound, "merchant not found", 40404)
			return
		}
		shops, err := a.listMerchantShops(merchant.MerchantID, "", "")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant shops", 50001)
			return
		}
		limit, plan, err := a.resolveMerchantShopLimit(merchant.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant plan", 50001)
			return
		}
		writeSuccess(w, adminMerchantDetailItem{
			Merchant: merchant,
			Plan:     plan,
			Shops:    shops,
			Summary:  buildMerchantShopSummary(shops, limit),
		})
	case http.MethodPatch:
		var payload struct {
			MerchantName     *string `json:"merchantName"`
			Status           *string `json:"status"`
			ContactName      *string `json:"contactName"`
			ContactPhone     *string `json:"contactPhone"`
			OwnerDisplayName *string `json:"ownerDisplayName"`
			OwnerPhone       *string `json:"ownerPhone"`
			OwnerUsername    *string `json:"ownerUsername"`
			Email            *string `json:"email"`
			HasAllCategories *bool   `json:"hasAllCategories"`
			UnlimitedCollect *bool   `json:"unlimitedCollect"`
			// DailyCollectLimit 每日采集次数上限（0 = 不限）；CollectAutoAssignTime 自动采集时刻 HH:MM（空串 = 清除）
			DailyCollectLimit     *int    `json:"dailyCollectLimit"`
			CollectAutoAssignTime *string `json:"collectAutoAssignTime"`
			// 每日分析次数（2026-11-05）：UnlimitedAnalysis 无限次开关；DailyAnalysisLimit 0 = 不限
			UnlimitedAnalysis  *bool   `json:"unlimitedAnalysis"`
			DailyAnalysisLimit *int    `json:"dailyAnalysisLimit"`
			ExpiresAt          *string `json:"expiresAt"`
			PrimaryShopID      *string `json:"primaryShopId"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		current, err := a.getAdminMerchantByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant", 50001)
			return
		}
		if current == nil {
			writeError(w, http.StatusNotFound, "merchant not found", 40404)
			return
		}
		merchantName := current.MerchantName
		status := current.Status
		contactName := current.ContactName
		contactPhone := current.ContactPhone
		ownerDisplayName := current.OwnerDisplayName
		ownerPhone := current.OwnerPhone
		ownerUsername := current.OwnerUsername
		email := current.Email
		if payload.MerchantName != nil {
			merchantName = strings.TrimSpace(*payload.MerchantName)
			if merchantName == "" {
				writeError(w, http.StatusBadRequest, "merchantName cannot be empty", 40002)
				return
			}
		}
		if payload.Status != nil {
			status = normalizeMerchantStatus(*payload.Status)
			if status == "" {
				writeError(w, http.StatusBadRequest, "invalid status", 40002)
				return
			}
		}
		if payload.ContactName != nil {
			contactName = strings.TrimSpace(*payload.ContactName)
		}
		if payload.ContactPhone != nil {
			contactPhone = strings.TrimSpace(*payload.ContactPhone)
		}
		if payload.OwnerDisplayName != nil {
			ownerDisplayName = strings.TrimSpace(*payload.OwnerDisplayName)
		}
		if payload.OwnerPhone != nil {
			ownerPhone = strings.TrimSpace(*payload.OwnerPhone)
		}
		if payload.OwnerUsername != nil {
			ownerUsername = strings.TrimSpace(*payload.OwnerUsername)
			if ownerUsername == "" {
				writeError(w, http.StatusBadRequest, "ownerUsername cannot be empty", 40002)
				return
			}
		}
		if payload.Email != nil {
			email = strings.TrimSpace(*payload.Email)
		}
		var expiresAt *string
		if payload.ExpiresAt != nil {
			v := strings.TrimSpace(*payload.ExpiresAt)
			expiresAt = &v
		}
		updated, err := a.updateAdminMerchantRecord(id, merchantName, status, contactName, contactPhone, ownerDisplayName, ownerPhone, ownerUsername, email, payload.HasAllCategories, payload.UnlimitedCollect, payload.DailyCollectLimit, payload.CollectAutoAssignTime, payload.UnlimitedAnalysis, payload.DailyAnalysisLimit, expiresAt, payload.PrimaryShopID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "merchant not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to update merchant", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "merchant.update", "merchant", updated.ID, "后台更新商户资料", auditDetailMap(
			"merchantName", updated.MerchantName,
			"status", updated.Status,
			"contactName", updated.ContactName,
			"contactPhone", updated.ContactPhone,
			"ownerDisplayName", updated.OwnerDisplayName,
			"ownerPhone", updated.OwnerPhone,
			"ownerUsername", updated.OwnerUsername,
			"email", updated.Email,
			"expiresAt", updated.ExpiresAt,
			"primaryShopId", updated.PrimaryShopID,
			"unlimitedCollect", updated.UnlimitedCollect,
			"dailyCollectLimit", updated.DailyCollectLimit,
			"unlimitedAnalysis", updated.UnlimitedAnalysis,
			"dailyAnalysisLimit", updated.DailyAnalysisLimit,
		))
		writeSuccess(w, updated)
	case http.MethodDelete:
		current, err := a.getAdminMerchantByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load merchant", 50001)
			return
		}
		if current == nil {
			writeError(w, http.StatusNotFound, "merchant not found", 40404)
			return
		}
		result, err := a.deleteAdminMerchant(id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "merchant not found", 40404)
				return
			}
			if errors.Is(err, errPurgeUserCollecting) {
				writeError(w, http.StatusConflict, errPurgeUserCollecting.Error(), 40906)
				return
			}
			log.Printf("[admin] 删除用户失败 id=%s: %v", id, err)
			writeError(w, http.StatusInternalServerError, "failed to delete merchant", 50001)
			return
		}
		// 清理明细汇总为审计摘要（各表删除行数 + 登录环境/文件对象清理结果）
		totalRows := 0
		for _, n := range result.Deleted {
			totalRows += n
		}
		a.recordAdminAuditLog(r, user, "merchant.delete", "merchant", id, "后台删除用户并清空其全部数据", auditDetailMap(
			"merchantName", current.MerchantName,
			"username", current.OwnerUsername,
			"deletedRows", totalRows,
			"envRemoved", result.EnvRemoved,
			"filesDeleted", result.FilesDeleted,
			"warnings", strings.Join(result.Warnings, "; "),
		))
		writeSuccess(w, map[string]interface{}{
			"deleted":      true,
			"deletedRows":  totalRows,
			"deletedItems": result.Deleted,
			"envRemoved":   result.EnvRemoved,
			"filesDeleted": result.FilesDeleted,
			"warnings":     result.Warnings,
		})
	case http.MethodPost:
		// POST /api/admin/merchants/:id?action=reset-password|reset-data
		action := r.URL.Query().Get("action")
		switch action {
		case "reset-password":
			var payload struct {
				NewPassword string `json:"newPassword"`
			}
			if err := decodeJSON(r, &payload); err != nil {
				writeError(w, http.StatusBadRequest, err.Error(), 40001)
				return
			}
			newPassword := strings.TrimSpace(payload.NewPassword)
			if newPassword == "" {
				writeError(w, http.StatusBadRequest, "newPassword cannot be empty", 40002)
				return
			}
			if len(newPassword) < 6 {
				writeError(w, http.StatusBadRequest, "密码至少需要 6 位", 40015)
				return
			}
			current, err := a.getAdminMerchantByID(id)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to load merchant", 50001)
				return
			}
			if current == nil {
				writeError(w, http.StatusNotFound, "merchant not found", 40404)
				return
			}
			if err := a.resetAdminMerchantPassword(id, newPassword); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					writeError(w, http.StatusNotFound, "merchant not found", 40404)
					return
				}
				log.Printf("[ERROR] resetAdminMerchantPassword failed: %v", err)
				writeError(w, http.StatusInternalServerError, "failed to reset password", 50001)
				return
			}
			a.recordAdminAuditLog(r, user, "merchant.password.reset", "merchant", id, "后台重置商户用户密码", auditDetailMap(
				"merchantName", current.MerchantName,
				"username", current.OwnerUsername,
			))
			writeSuccess(w, map[string]interface{}{"reset": true})
		case "reset-data":
			// 重置数据：保留账号主体与权益，清空业务数据与绑定关系（账号回到全新状态）
			var payload struct {
				// IncludeAI=true 时连同 AI 用量与计费流水一并清空
				IncludeAI bool `json:"includeAI"`
				// ConfirmUsername 必须等于该用户的登录名，作为不可逆操作的二次确认
				ConfirmUsername string `json:"confirmUsername"`
			}
			if err := decodeJSON(r, &payload); err != nil {
				writeError(w, http.StatusBadRequest, err.Error(), 40001)
				return
			}
			current, err := a.getAdminMerchantByID(id)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to load merchant", 50001)
				return
			}
			if current == nil {
				writeError(w, http.StatusNotFound, "merchant not found", 40404)
				return
			}
			if strings.TrimSpace(payload.ConfirmUsername) != strings.TrimSpace(current.OwnerUsername) {
				writeError(w, http.StatusBadRequest,
					fmt.Sprintf("确认失败：请输入该用户的登录名「%s」以确认重置", current.OwnerUsername), 40002)
				return
			}
			result, err := a.resetAdminMerchantData(id, payload.IncludeAI)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					writeError(w, http.StatusNotFound, "merchant not found", 40404)
					return
				}
				log.Printf("[admin] 重置用户数据失败 id=%s: %v", id, err)
				writeError(w, http.StatusInternalServerError, "failed to reset merchant data", 50001)
				return
			}
			totalRows := 0
			for _, n := range result.Deleted {
				totalRows += n
			}
			a.recordAdminAuditLog(r, user, "merchant.data.reset", "merchant", id, "后台重置用户数据（保留账号主体与权益）", auditDetailMap(
				"merchantName", current.MerchantName,
				"username", current.OwnerUsername,
				"includeAI", payload.IncludeAI,
				"deletedRows", totalRows,
				"deletedItems", result.Deleted,
			))
			writeSuccess(w, map[string]interface{}{
				"reset":        true,
				"deletedRows":  totalRows,
				"deletedItems": result.Deleted,
				"includeAI":    payload.IncludeAI,
				"warnings":     result.Warnings,
			})
		default:
			writeError(w, http.StatusBadRequest, "invalid action", 40002)
		}
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminShops(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	status := normalizeMerchantShopStatus(r.URL.Query().Get("status"))
	bindStatus := normalizeMerchantShopBindStatus(r.URL.Query().Get("bindStatus"))
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" && status == "" {
		writeError(w, http.StatusBadRequest, "invalid status", 40002)
		return
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("bindStatus")); raw != "" && bindStatus == "" {
		writeError(w, http.StatusBadRequest, "invalid bindStatus", 40002)
		return
	}
	scopeID := strings.TrimSpace(r.URL.Query().Get("merchantId"))
	if scopeID == "" {
		scopeID = strings.TrimSpace(r.URL.Query().Get("userId"))
	}
	rows, err := a.listAdminShops(
		scopeID,
		status,
		bindStatus,
		strings.TrimSpace(r.URL.Query().Get("keyword")),
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load shops", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminShopRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/shops/"), "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "shop route not found", 40404)
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, err := a.getAdminShopByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load shop", 50001)
			return
		}
		if item == nil {
			writeError(w, http.StatusNotFound, "shop not found", 40404)
			return
		}
		writeSuccess(w, item)
	case http.MethodPatch:
		var payload struct {
			JDShopID   *string `json:"jdShopId"`
			ShopName   *string `json:"shopName"`
			ShopType   *string `json:"shopType"`
			Status     *string `json:"status"`
			BindStatus *string `json:"bindStatus"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.getAdminShopByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load shop", 50001)
			return
		}
		if item == nil {
			writeError(w, http.StatusNotFound, "shop not found", 40404)
			return
		}
		shopName := item.ShopName
		shopType := item.ShopType
		status := item.Status
		bindStatus := item.BindStatus
		if payload.JDShopID != nil {
			item.JDShopID = strings.TrimSpace(*payload.JDShopID)
		}
		if payload.ShopName != nil {
			shopName = strings.TrimSpace(*payload.ShopName)
			if shopName == "" {
				writeError(w, http.StatusBadRequest, "shopName cannot be empty", 40002)
				return
			}
		}
		if payload.ShopType != nil {
			shopType = normalizeMerchantShopType(*payload.ShopType)
		}
		if payload.Status != nil {
			status = normalizeMerchantShopStatus(*payload.Status)
			if status == "" {
				writeError(w, http.StatusBadRequest, "invalid status", 40002)
				return
			}
		}
		if payload.BindStatus != nil {
			bindStatus = normalizeMerchantShopBindStatus(*payload.BindStatus)
			if bindStatus == "" {
				writeError(w, http.StatusBadRequest, "invalid bindStatus", 40002)
				return
			}
		}
		updated, err := a.updateMerchantShopRecord(item.ID, item.MerchantID, item.JDShopID, shopName, shopType, status, bindStatus)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "shop not found", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to update shop", 50001)
			return
		}
		a.recordAdminAuditLog(r, user, "merchant.shop.update", "shop", updated.ID, "后台更新商户店铺", auditDetailMap(
			"merchantId", item.MerchantID,
			"jdShopId", updated.JDShopID,
			"shopName", updated.ShopName,
			"shopType", updated.ShopType,
			"status", updated.Status,
			"bindStatus", updated.BindStatus,
		))
		writeSuccess(w, updated)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) createAdminMerchant(merchantName, username, password, status, contactName, contactPhone, ownerDisplayName, ownerPhone, email string) (*merchantRecordItem, error) {
	merchantID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	userID, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	passwordHash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	merchantNo := buildMerchantNo(merchantID)
	displayName := fallbackText(ownerDisplayName, merchantName)
	// 提前生成 shopID，供 merchant_users.primary_shop_id 和 shops.id 共用
	shopToken, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	shopID := "shop-" + shopToken
	defaultShopName := "默认店铺"
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO merchant_users (id, merchant_id, merchant_name, merchant_no, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, password, display_name, role_code, email, phone, wechat, region, address, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, merchantID, merchantName, merchantNo, status, contactName, contactPhone,
		shopID, defaultShopName,
		username, passwordHash, displayName, "merchant_owner", email, ownerPhone, "", "", "", status, now, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO merchants (id, merchant_no, merchant_name, status, plan_type, contact_name, contact_phone, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		merchantID, merchantNo, merchantName, status, "", contactName, contactPhone, now, now); err != nil {
		return nil, err
	}
	// 自动创建“默认店铺”，用户可在后续完善店铺信息
	if _, err := tx.Exec(`INSERT INTO shops (id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		shopID, merchantID, "", defaultShopName, "", "active", "bound", now, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getAdminMerchantByID(userID)
}

// derefString 指针字符串转非指针（nil → 空串），用于可选字段写库。
func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// isPureDigits 判断字符串是否为纯数字（京东数字店铺ID/商家ID 格式）。
func isPureDigits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// resolvePrimaryShopBinding 归一化管理后台「绑定店铺 ID」的写入值。
//
// 管理后台该字段按京东数字店铺ID（纯数字，与用户商家后台登录店铺的商家ID一致）维护，
// 而 merchant_users.primary_shop_id 的既有口径是内部店铺标识（shops.id，shop- 前缀，
// 采集归档与读路径归一化均以该值为准）。两者体系不同：若把管理员输入的数字原样写入，
// 会出现「后台填 xx 数字、库内存 shop-xxx，展示与人工核对永远对不上」的错位，也会让
// 采集服务第④关（登录店铺ID 与绑定值强比对）失去可比对基准。
//
// 归一规则：
//   - 输入为空 → 原样返回（空 = 解除绑定，采集由 SHOP_NOT_SET 阻断）
//   - 输入非纯数字（内部标识/存量格式）→ 原样返回，兼容既有数据
//   - 输入纯数字：按本商户名下 shops.jd_shop_id 匹配 → 命中则用其 shops.id；
//     未命中则优先认领本商户 jd_shop_id 为空的店铺（每个商户最多一条），
//     仍无则由管理员显式绑定动作补建一条店铺记录（active + bound = 绑定即审核通过）。
//
// 绑定是管理员的显式审核动作，命中/认领/新建的店铺统一置为 active + bound，
// 使采集前置第③关（绑定店铺ID有效）与本次绑定语义保持一致。
func (a *app) resolvePrimaryShopBinding(tx *sql.Tx, merchantID, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || !isPureDigits(value) {
		return value, nil
	}
	var shopID string
	err := tx.QueryRow(`SELECT id FROM shops WHERE merchant_id = ? AND jd_shop_id = ? LIMIT 1`, merchantID, value).Scan(&shopID)
	if err == nil {
		if _, err := tx.Exec(`UPDATE shops SET status = 'active', bind_status = 'bound', updated_at = ? WHERE id = ?`, time.Now().UTC(), shopID); err != nil {
			return "", err
		}
		return shopID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	// 认领本商户 jd_shop_id 为空的店铺（唯一键 uniq_shops_merchant_jd_shop 保证每个商户最多一条）
	err = tx.QueryRow(`SELECT id FROM shops WHERE merchant_id = ? AND jd_shop_id = '' LIMIT 1`, merchantID).Scan(&shopID)
	switch {
	case err == nil:
		if _, err := tx.Exec(`UPDATE shops SET jd_shop_id = ?, status = 'active', bind_status = 'bound', updated_at = ? WHERE id = ?`,
			value, time.Now().UTC(), shopID); err != nil {
			return "", err
		}
		return shopID, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", err
	}
	// 无可用店铺记录：补建一条（店铺名占位，采集前置校验通过后由采集服务回填真实店铺名）
	token, err := randomToken(12)
	if err != nil {
		return "", err
	}
	shopID = "shop-" + token
	now := time.Now().UTC()
	if _, err := tx.Exec(`INSERT INTO shops (id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		shopID, merchantID, value, "默认店铺", "", "active", "bound", now, now); err != nil {
		return "", err
	}
	return shopID, nil
}

func (a *app) updateAdminMerchantRecord(id, merchantName, status, contactName, contactPhone, ownerDisplayName, ownerPhone, ownerUsername, email string, hasAllCategories *bool, unlimitedCollect *bool, dailyCollectLimit *int, collectAutoAssignTime *string, unlimitedAnalysis *bool, dailyAnalysisLimit *int, expiresAt *string, primaryShopID *string) (*merchantRecordItem, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var merchantID string
	if err := tx.QueryRow(`SELECT merchant_id FROM merchant_users WHERE id = ? LIMIT 1`, id).Scan(&merchantID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	now := time.Now().UTC()
	// 绑定店铺ID（采集身份强校验依据）：传入即更新（trim；空串=清除绑定，采集将被 SHOP_NOT_SET 阻断）
	// 管理员按京东数字店铺ID填写时归一化为内部店铺标识写入（见 resolvePrimaryShopBinding）
	if primaryShopID != nil {
		normalized, err := a.resolvePrimaryShopBinding(tx, merchantID, *primaryShopID)
		if err != nil {
			return nil, err
		}
		*primaryShopID = normalized
	}
	if hasAllCategories != nil {
		hasAll := 0
		if *hasAllCategories {
			hasAll = 1
		}
		if _, err := tx.Exec(`UPDATE merchant_users
			SET merchant_name = ?, merchant_status = ?, contact_name = ?, contact_phone = ?, status = ?, display_name = ?, phone = ?, username = ?, email = ?, has_all_categories = ?, primary_shop_id = ?, updated_at = ?
			WHERE id = ?`,
			merchantName, status, contactName, contactPhone, status, ownerDisplayName, ownerPhone, ownerUsername, email, hasAll, derefString(primaryShopID), now, id); err != nil {
			return nil, err
		}
	} else {
		result, err := tx.Exec(`UPDATE merchant_users
			SET merchant_name = ?, merchant_status = ?, contact_name = ?, contact_phone = ?, status = ?, display_name = ?, phone = ?, username = ?, email = ?, primary_shop_id = ?, updated_at = ?
			WHERE id = ?`,
			merchantName, status, contactName, contactPhone, status, ownerDisplayName, ownerPhone, ownerUsername, email, derefString(primaryShopID), now, id)
		if err != nil {
			return nil, err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return nil, sql.ErrNoRows
		}
	}
	// 无限次采集开关（2026-09-20）：传入即更新，未传保持原值（与 hasAllCategories 同语义）
	if unlimitedCollect != nil {
		unlimited := 0
		if *unlimitedCollect {
			unlimited = 1
		}
		if _, err := tx.Exec(`UPDATE merchant_users SET unlimited_collect = ?, updated_at = ? WHERE id = ?`,
			unlimited, now, id); err != nil {
			return nil, err
		}
	}
	// 每日采集次数上限（2026-11-04）：传入即更新；0 = 不限
	if dailyCollectLimit != nil {
		if *dailyCollectLimit < 0 {
			return nil, fmt.Errorf("dailyCollectLimit 不能为负数")
		}
		if _, err := tx.Exec(`UPDATE merchant_users SET daily_collect_limit = ?, updated_at = ? WHERE id = ?`,
			*dailyCollectLimit, now, id); err != nil {
			return nil, err
		}
	}
	// 每日分析次数（2026-11-05）：无限次开关与次数上限（0 = 不限）传入即更新
	if unlimitedAnalysis != nil {
		flag := 0
		if *unlimitedAnalysis {
			flag = 1
		}
		if _, err := tx.Exec(`UPDATE merchant_users SET unlimited_analysis = ?, updated_at = ? WHERE id = ?`,
			flag, now, id); err != nil {
			return nil, err
		}
	}
	if dailyAnalysisLimit != nil {
		if *dailyAnalysisLimit < 0 {
			return nil, fmt.Errorf("dailyAnalysisLimit 不能为负数")
		}
		if _, err := tx.Exec(`UPDATE merchant_users SET daily_analysis_limit = ?, updated_at = ? WHERE id = ?`,
			*dailyAnalysisLimit, now, id); err != nil {
			return nil, err
		}
	}
	// 自动采集时刻（2026-11-04）：管理后台指定 HH:MM；空串 = 清除（回落用户偏好或默认 10:00）
	if collectAutoAssignTime != nil {
		t := strings.TrimSpace(*collectAutoAssignTime)
		if t != "" {
			if _, err := time.Parse("15:04", t); err != nil {
				return nil, fmt.Errorf("collectAutoAssignTime 格式应为 HH:MM")
			}
		}
		if _, err := tx.Exec(`UPDATE merchant_users SET collect_auto_assign_time = ?, updated_at = ? WHERE id = ?`,
			t, now, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`UPDATE merchants
		SET merchant_name = ?, status = ?, contact_name = ?, contact_phone = ?, updated_at = ?
		WHERE id = ?`,
		merchantName, status, contactName, contactPhone, now, merchantID); err != nil {
		return nil, err
	}
	if expiresAt != nil {
		var expiry interface{}
		if *expiresAt != "" {
			t, err := parseExpiryTime(*expiresAt)
			if err != nil {
				return nil, fmt.Errorf("invalid expiresAt: %w", err)
			}
			// 写入 DATETIME 用北京时间字面量字符串，避免驱动 loc=UTC 序列化造成 8 小时偏移
			expiry = cstTimeString(t)
		}
		if _, err := tx.Exec(`UPDATE merchant_users
			SET expires_at = ?, updated_at = ?
			WHERE id = ?`, expiry, now, id); err != nil {
			return nil, err
		}
		// 到期时间双向同步（2026-09-16）：用户到期 = 套餐到期，联动 active 套餐 expired_at
		if err := a.syncActivePlanExpiry(merchantID, *expiresAt); err != nil {
			return nil, fmt.Errorf("sync active plan expiry failed: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a.getAdminMerchantByID(id)
}

func parseExpiryTime(s string) (time.Time, error) {
	// 用户到期时间按北京时间解释（管理端按北京时间设置，DB 字面量=北京时间）
	layouts := []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, cstZone); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported time format: %q", s)
}

func (a *app) resetAdminMerchantPassword(id string, newPassword string) error {
	passwordHash, err := hashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("password hash failed: %w", err)
	}
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE merchant_users SET password = ?, updated_at = ? WHERE id = ?`,
		passwordHash, now, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

type merchantTokenUsageItem struct {
	UserID       string `json:"userId"`
	MerchantID   string `json:"merchantId"`
	TotalTokens  int64  `json:"totalTokens"`
	RequestCount int    `json:"requestCount"`
}

// handleAdminMerchantTokenUsage 返回今日（北京时间自然日）各用户 AI 请求的 token 用量聚合，
// 口径与额度校验（getRuntimeQuotaUsage）、AI 中控台统计一致（ai_usage_daily_stats 日切表）。
func (a *app) handleAdminMerchantTokenUsage(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.db.Query(`SELECT user_id, merchant_id,
			COALESCE(SUM(request_count), 0) AS request_count,
			COALESCE(SUM(total_tokens), 0) AS total_tokens
		FROM ai_usage_daily_stats
		WHERE stat_date = ? AND user_id <> ''
		GROUP BY user_id, merchant_id`, beijingNow().Format("2006-01-02"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query token usage", 50001)
		return
	}
	defer rows.Close()
	items := make([]merchantTokenUsageItem, 0, 32)
	for rows.Next() {
		var item merchantTokenUsageItem
		if err := rows.Scan(&item.UserID, &item.MerchantID, &item.RequestCount, &item.TotalTokens); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to scan token usage", 50001)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read token usage", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": items})
}
