package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
)

type merchantShopItem struct {
	ID         string `json:"id"`
	MerchantID string `json:"merchantId"`
	JDShopID   string `json:"jdShopId"`
	ShopName   string `json:"shopName"`
	ShopType   string `json:"shopType"`
	Status     string `json:"status"`
	BindStatus string `json:"bindStatus"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// normalizeMerchantShopType 归一化店铺类型，仅允许两种取值：pop（POP店）、self（自营店）。
// 历史存量值（旗舰店/专卖店/平台店等）均归一映射到 pop，自营映射到 self。
func normalizeMerchantShopType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "pop", "pop店", "flagship", "exclusive", "franchise", "marketplace", "other":
		return "pop"
	case "self", "self_operated", "selfoperated", "自营店", "zijing":
		return "self"
	default:
		return "pop"
	}
}

func normalizeMerchantShopStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "active":
		return "active"
	case "disabled", "inactive":
		return "disabled"
	default:
		return ""
	}
}

func normalizeMerchantShopBindStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "bound":
		return "bound"
	case "pending", "unbound":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func scanMerchantShop(scanner interface {
	Scan(dest ...interface{}) error
}) (*merchantShopItem, error) {
	var (
		item      merchantShopItem
		createdAt time.Time
		updatedAt time.Time
	)
	if err := scanner.Scan(
		&item.ID,
		&item.MerchantID,
		&item.JDShopID,
		&item.ShopName,
		&item.ShopType,
		&item.Status,
		&item.BindStatus,
		&createdAt,
		&updatedAt,
	); err != nil {
		return nil, err
	}
	item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
	return &item, nil
}

func (a *app) listMerchantShops(merchantID, status, bindStatus string) ([]merchantShopItem, error) {
	query := `SELECT id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at
		FROM shops WHERE merchant_id = ?`
	args := []interface{}{merchantID}
	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}
	if bindStatus != "" {
		query += " AND bind_status = ?"
		args = append(args, bindStatus)
	}
	query += " ORDER BY created_at DESC, id DESC"
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]merchantShopItem, 0)
	for rows.Next() {
		item, scanErr := scanMerchantShop(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (a *app) countMerchantShops(merchantID string) (int, error) {
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM shops WHERE merchant_id = ?", merchantID).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (a *app) getMerchantShopByID(merchantID, shopID string) (*merchantShopItem, error) {
	item, err := scanMerchantShop(a.db.QueryRow(`SELECT id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at
		FROM shops WHERE id = ? AND merchant_id = ? LIMIT 1`, shopID, merchantID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (a *app) getMerchantShopByJDShopID(merchantID, jdShopID string) (*merchantShopItem, error) {
	item, err := scanMerchantShop(a.db.QueryRow(`SELECT id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at
		FROM shops WHERE merchant_id = ? AND jd_shop_id = ? LIMIT 1`, merchantID, jdShopID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

// resolveMerchantShopLimit 每个用户仅绑定一个店铺，上限固定为 1（不随套餐放宽）。
func (a *app) resolveMerchantShopLimit(merchantID string) (int, *merchantPlanItem, error) {
	limit := 1
	plan, err := a.getCurrentMerchantPlan(merchantID)
	if err != nil {
		return 0, nil, err
	}
	return limit, plan, nil
}

func (a *app) validateMerchantShopAccess(user *merchantUser, shopID string) error {
	shopID = strings.TrimSpace(shopID)
	// 空字符串（未配置店铺）和 __default__（无店铺用户使用默认标识）均放行，不检查绑定关系
	if shopID == "" || shopID == "__default__" {
		return nil
	}
	item, err := a.getMerchantShopByID(user.MerchantID, shopID)
	if err != nil {
		return &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to verify shop access"}
	}
	if item == nil {
		// 兜底：绑定/上报值可能是数字商家ID（京麦体系，如 1000465830），
		// 按店铺记录的 jd_shop_id 再匹配一次（管理后台店铺管理维护该字段）
		if item, err = a.getMerchantShopByJDShopID(user.MerchantID, shopID); err != nil {
			return &aiExecutionError{Status: http.StatusInternalServerError, Code: 50001, Message: "failed to verify shop access"}
		}
	}
	if item == nil {
		// 采集后置路径（分析报告生成/读取、采集上报入库）不再因「传入值不可解析」拒绝：
		// 店铺身份强校验只在采集开始前做一次（采集出队前置校验 + 数据源绑定流程），
		// 后续统一回退到用户平台绑定店铺（见 resolveEffectiveShopID），避免前端缓存串号 /
		// 历史口径值导致分析被 403 阻断。仅当该用户没有任何绑定店铺时才保留拒绝。
		if strings.TrimSpace(user.PrimaryShopID) != "" {
			return nil
		}
		return &aiExecutionError{Status: http.StatusForbidden, Code: 40013, Message: "shopId is invalid or not bound to current merchant"}
	}
	if item.Status != "active" {
		return &aiExecutionError{Status: http.StatusForbidden, Code: 40013, Message: "shop is disabled"}
	}
	if item.BindStatus != "bound" {
		return &aiExecutionError{Status: http.StatusForbidden, Code: 40013, Message: "shop is not in bound status"}
	}
	return nil
}

// resolveEffectiveShopID 归一化「采集后置」路径的店铺 ID（2026-09-24 约定：
// 店铺ID仅在采集开始前核对一次，后续分析与采集上报不再重复核对）。口径：
//   - 传入为空 / __default__ / 未绑定店铺：原样返回（无店铺用户沿用 __default__ 语义）
//   - 传入值可解析为本商户名下店铺（shops.id 或 jd_shop_id）：归一为绑定值
//   - 传入值不可解析（前端缓存串号 / 历史口径 / 店铺记录已重建）：回退为绑定值，不报错
//
// 绝不解析到其他商户的店铺，跨店数据隔离不受影响。
func (a *app) resolveEffectiveShopID(user *merchantUser, shopID string) string {
	shopID = strings.TrimSpace(shopID)
	bound := strings.TrimSpace(user.PrimaryShopID)
	if shopID == "" || shopID == "__default__" || bound == "" || shopID == bound {
		return shopID
	}
	if item, err := a.getMerchantShopByID(user.MerchantID, shopID); err == nil && item != nil {
		return bound
	}
	if item, err := a.getMerchantShopByJDShopID(user.MerchantID, shopID); err == nil && item != nil {
		return bound
	}
	// 不可解析 → 回退绑定店铺（采集后置路径不以传入值为准）
	return bound
}

// normalizeMerchantReadShopID 读路径店铺 ID 归一化（等价 resolveEffectiveShopID）。
// 采集入库（无头浏览器采集服务）统一按商户当前绑定店铺 merchant_users.primary_shop_id
// 原值归档；用户 web 前端本地缓存（datanexus_shop_id）可能仍是 shops.id 旧口径
// （shop-xxx）或历史数字商家 ID，直传查询会查不到按绑定值归档的数据（表现为
// 切换时间维度后页面无数据）。读路径统一归一到绑定值口径：
//   - 传入值等于绑定值，或绑定值未设置，或传入为空/缺省标识（__default__）：原样返回，
//     保持无店铺用户按 __default__ 取数的既有语义不变
//   - 传入值能解析为本商户名下有效店铺（shops.id 或 jd_shop_id）：归一为 primary_shop_id
//   - 其余（不可解析）统一回退为绑定值（2026-09-24 起：不再原样返回非法值）
//
// 须在 validateMerchantShopAccess 之后调用（归属校验以传入原值为准）。
func (a *app) normalizeMerchantReadShopID(user *merchantUser, shopID string) string {
	return a.resolveEffectiveShopID(user, shopID)
}

func (a *app) createMerchantShopRecord(merchantID, jdShopID, shopName, shopType, status, bindStatus string) (*merchantShopItem, error) {
	id, err := randomToken(12)
	if err != nil {
		return nil, err
	}
	item := &merchantShopItem{
		ID:         "shop-" + id,
		MerchantID: merchantID,
		JDShopID:   jdShopID,
		ShopName:   shopName,
		ShopType:   shopType,
		Status:     status,
		BindStatus: bindStatus,
	}
	now := time.Now().UTC()
	if _, err := a.db.Exec(`INSERT INTO shops (id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.MerchantID, item.JDShopID, item.ShopName, item.ShopType, item.Status, item.BindStatus, now, now); err != nil {
		return nil, err
	}
	item.CreatedAt = now.UTC().Format("2006-01-02 15:04:05")
	item.UpdatedAt = now.UTC().Format("2006-01-02 15:04:05")
	return item, nil
}

func (a *app) updateMerchantShopRecord(shopID, merchantID, jdShopID, shopName, shopType, status, bindStatus string) (*merchantShopItem, error) {
	now := time.Now().UTC()
	result, err := a.db.Exec(`UPDATE shops
		SET jd_shop_id = ?, shop_name = ?, shop_type = ?, status = ?, bind_status = ?, updated_at = ?
		WHERE id = ? AND merchant_id = ?`,
		jdShopID, shopName, shopType, status, bindStatus, now, shopID, merchantID)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, sql.ErrNoRows
	}
	return a.getMerchantShopByID(merchantID, shopID)
}

func buildMerchantShopSummary(rows []merchantShopItem, limit int) map[string]int {
	summary := map[string]int{
		"total":                len(rows),
		"activeCount":          0,
		"boundCount":           0,
		"remainingBindingSlot": 0,
		"maxShopCount":         limit,
	}
	for _, item := range rows {
		if item.Status == "active" {
			summary["activeCount"]++
		}
		if item.BindStatus == "bound" {
			summary["boundCount"]++
		}
	}
	if limit-len(rows) > 0 {
		summary["remainingBindingSlot"] = limit - len(rows)
	}
	return summary
}

func (a *app) handleMerchantShopListCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		status := normalizeMerchantShopStatus(r.URL.Query().Get("status"))
		bindStatus := normalizeMerchantShopBindStatus(r.URL.Query().Get("bindStatus"))
		if strings.TrimSpace(r.URL.Query().Get("status")) != "" && status == "" {
			writeError(w, http.StatusBadRequest, "invalid status", 40002)
			return
		}
		if strings.TrimSpace(r.URL.Query().Get("bindStatus")) != "" && bindStatus == "" {
			writeError(w, http.StatusBadRequest, "invalid bindStatus", 40002)
			return
		}
		rows, err := a.listMerchantShops(user.MerchantID, status, bindStatus)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load shops", 50001)
			return
		}
		limit, plan, err := a.resolveMerchantShopLimit(user.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load shop limit", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{
			"merchantId":   user.MerchantID,
			"merchantName": user.MerchantName,
			"rows":         rows,
			"summary":      buildMerchantShopSummary(rows, limit),
			"plan":         plan,
		})
	case http.MethodPost:
		var payload struct {
			JDShopID   string `json:"jdShopId"`
			ShopName   string `json:"shopName"`
			ShopType   string `json:"shopType"`
			Status     string `json:"status"`
			BindStatus string `json:"bindStatus"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.JDShopID = strings.TrimSpace(payload.JDShopID)
		payload.ShopName = strings.TrimSpace(payload.ShopName)
		payload.ShopType = normalizeMerchantShopType(payload.ShopType)
		payload.Status = normalizeMerchantShopStatus(payload.Status)
		if payload.Status == "" {
			payload.Status = "active"
		}
		payload.BindStatus = normalizeMerchantShopBindStatus(payload.BindStatus)
		if payload.BindStatus == "" {
			payload.BindStatus = "unbound"
		}
		if payload.JDShopID == "" || payload.ShopName == "" {
			writeError(w, http.StatusBadRequest, "jdShopId and shopName are required", 40002)
			return
		}
		if payload.Status == "" || payload.BindStatus == "" {
			writeError(w, http.StatusBadRequest, "invalid shop status", 40002)
			return
		}
		limit, _, err := a.resolveMerchantShopLimit(user.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load shop limit", 50001)
			return
		}
		currentCount, err := a.countMerchantShops(user.MerchantID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load current shop count", 50001)
			return
		}
		if currentCount >= limit {
			writeError(w, http.StatusBadRequest, "shop count exceeds current plan limit", 40002)
			return
		}
		existing, err := a.getMerchantShopByJDShopID(user.MerchantID, payload.JDShopID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify shop binding", 50001)
			return
		}
		if existing != nil {
			writeError(w, http.StatusBadRequest, "jd shop already bound", 40002)
			return
		}
		item, err := a.createMerchantShopRecord(user.MerchantID, payload.JDShopID, payload.ShopName, payload.ShopType, payload.Status, payload.BindStatus)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create shop", 50001)
			return
		}
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleMerchantShopRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	id := strings.TrimPrefix(r.URL.Path, "/api/shops/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "shop route not found", 40004)
		return
	}
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	existing, err := a.getMerchantShopByID(user.MerchantID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load shop", 50001)
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "shop not found", 40004)
		return
	}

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
	if payload.JDShopID == nil && payload.ShopName == nil && payload.ShopType == nil && payload.Status == nil && payload.BindStatus == nil {
		writeError(w, http.StatusBadRequest, "at least one field is required", 40002)
		return
	}

	jdShopID := existing.JDShopID
	shopName := existing.ShopName
	shopType := existing.ShopType
	status := existing.Status
	bindStatus := existing.BindStatus

	if payload.JDShopID != nil {
		jdShopID = strings.TrimSpace(*payload.JDShopID)
		if jdShopID == "" {
			writeError(w, http.StatusBadRequest, "jdShopId cannot be empty", 40002)
			return
		}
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
	if jdShopID != existing.JDShopID {
		duplicate, err := a.getMerchantShopByJDShopID(user.MerchantID, jdShopID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify shop binding", 50001)
			return
		}
		if duplicate != nil && duplicate.ID != existing.ID {
			writeError(w, http.StatusBadRequest, "jd shop already bound", 40002)
			return
		}
	}

	item, err := a.updateMerchantShopRecord(existing.ID, user.MerchantID, jdShopID, shopName, shopType, status, bindStatus)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "shop not found", 40004)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update shop", 50001)
		return
	}
	writeSuccess(w, item)
}
