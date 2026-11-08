package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// =====================================================================
// 页面权限套餐（Page Permission Plans）
// ---------------------------------------------------------------------
// 「套餐 = 页面访问权限组」。管理员可定义多套套餐，每套套餐绑定一组可访问页面 id
// （pageIds，来自 pagePermissionCatalog 的叶子节点）。给用户「更换套餐」时，
// 会用套餐的 pageIds 全量覆盖该用户当前的页面权限（user_page_permissions）。
//
// 约定：
//   - 用户主体为 merchant_users；page_perm_plan_id 记录其当前绑定套餐。
//   - 绑定套餐后，通过 PUT /api/admin/page-permission-plans/user/{userId} 覆盖页面权限。
//   - 未绑定套餐（planId 为空）的用户仍走「单独手动配置页面权限」的旧路径，两者并存。
// =====================================================================

// pagePermissionPlan 表示一个「用户套餐」（平台唯一套餐主数据，2026-09-20 统一）：
// 套餐 = 页面访问权限组 + AI 额度；plan_definitions 退役为历史/兜底。
type pagePermissionPlan struct {
	ID                    string   `json:"id"`
	PlanCode              string   `json:"planCode"`
	PlanName              string   `json:"planName"`
	Description           string   `json:"description"`
	PageIDs               []string `json:"pageIds"`
	MonthlyRequestLimit   int      `json:"monthlyRequestLimit"`
	MonthlyTokenLimit     int      `json:"monthlyTokenLimit"`
	MonthlyCostLimit      string   `json:"monthlyCostLimit"`
	MaxShopCount          int      `json:"maxShopCount"`
	AllowAdvancedWorkflow bool     `json:"allowAdvancedWorkflow"`
	AllowPremiumModel     bool     `json:"allowPremiumModel"`
	IsActive              bool     `json:"isActive"`
	CreatedAt             string   `json:"createdAt"`
	UpdatedAt             string   `json:"updatedAt"`
}

// pagePermissionPlanColumns 统一 SELECT 列顺序，供 scanPagePermissionPlan 使用。
const pagePermissionPlanColumns = `id, plan_code, plan_name, description, page_ids,
	monthly_request_limit, monthly_token_limit, monthly_cost_limit, max_shop_count,
	allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at`

func (a *app) pagePermissionPlanID() (string, error) {
	id, err := pagePermissionID()
	if err != nil {
		return "", err
	}
	return "ppp_" + strings.TrimPrefix(id, "upp_"), nil
}

// scanPagePermissionPlan 从一行扫描结果构造用户套餐对象。
func scanPagePermissionPlan(row interface {
	Scan(dest ...interface{}) error
}) (*pagePermissionPlan, error) {
	var (
		p              pagePermissionPlan
		pageIDs        []byte
		monthlyCost    sql.NullString
		createdAt      time.Time
		updatedAt      time.Time
		isActive       int
		allowAdvanced  int
		allowPremium   int
	)
	if err := row.Scan(&p.ID, &p.PlanCode, &p.PlanName, &p.Description, &pageIDs,
		&p.MonthlyRequestLimit, &p.MonthlyTokenLimit, &monthlyCost, &p.MaxShopCount,
		&allowAdvanced, &allowPremium, &isActive, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	p.MonthlyCostLimit = parseDecimalText(monthlyCost)
	p.AllowAdvancedWorkflow = allowAdvanced == 1
	p.AllowPremiumModel = allowPremium == 1
	p.IsActive = isActive == 1
	if len(pageIDs) > 0 {
		_ = json.Unmarshal(pageIDs, &p.PageIDs)
		if p.PageIDs == nil {
			p.PageIDs = []string{}
		}
	} else {
		p.PageIDs = []string{}
	}
	p.CreatedAt = createdAt.Format(time.RFC3339)
	p.UpdatedAt = updatedAt.Format(time.RFC3339)
	return &p, nil
}

// listPagePermissionPlans 返回全部用户套餐（按创建时间倒序）。
func (a *app) listPagePermissionPlans(activeOnly bool) ([]pagePermissionPlan, error) {
	query := `SELECT ` + pagePermissionPlanColumns + `
		FROM page_permission_plans`
	args := make([]interface{}, 0, 1)
	if activeOnly {
		query += ` WHERE is_active = 1`
	}
	query += ` ORDER BY created_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]pagePermissionPlan, 0)
	for rows.Next() {
		p, err := scanPagePermissionPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// getPagePermissionPlan 按 id 返回单个用户套餐；不存在返回 (nil, nil)。
func (a *app) getPagePermissionPlan(id string) (*pagePermissionPlan, error) {
	row := a.db.QueryRow(`SELECT `+pagePermissionPlanColumns+`
		FROM page_permission_plans WHERE id = ?`, id)
	p, err := scanPagePermissionPlan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// savePagePermissionPlan 插入或更新用户套餐。id 为空表示新增，否则更新。
func (a *app) savePagePermissionPlan(p *pagePermissionPlan) error {
	now := time.Now().UTC()
	pageIDsRaw, err := json.Marshal(p.PageIDs)
	if err != nil {
		return err
	}
	cost := strings.TrimSpace(p.MonthlyCostLimit)
	if cost == "" {
		cost = "0"
	}
	if p.ID == "" {
		if p.PlanCode == "" {
			return fmt.Errorf("plan_code 不能为空")
		}
		id, err := a.pagePermissionPlanID()
		if err != nil {
			return err
		}
		p.ID = id
		_, err = a.db.Exec(`INSERT INTO page_permission_plans
			(id, plan_code, plan_name, description, page_ids, monthly_request_limit, monthly_token_limit,
			 monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, p.PlanCode, p.PlanName, p.Description, pageIDsRaw, p.MonthlyRequestLimit, p.MonthlyTokenLimit,
			cost, p.MaxShopCount, boolToInt(p.AllowAdvancedWorkflow), boolToInt(p.AllowPremiumModel), boolToInt(p.IsActive), now, now)
		return err
	}
	_, err = a.db.Exec(`UPDATE page_permission_plans SET
		plan_code = ?, plan_name = ?, description = ?, page_ids = ?, monthly_request_limit = ?, monthly_token_limit = ?,
		monthly_cost_limit = ?, max_shop_count = ?, allow_advanced_workflow = ?, allow_premium_model = ?,
		is_active = ?, updated_at = ?
		WHERE id = ?`,
		p.PlanCode, p.PlanName, p.Description, pageIDsRaw, p.MonthlyRequestLimit, p.MonthlyTokenLimit,
		cost, p.MaxShopCount, boolToInt(p.AllowAdvancedWorkflow), boolToInt(p.AllowPremiumModel), boolToInt(p.IsActive), now, p.ID)
	return err
}

// deletePagePermissionPlan 删除套餐。若仍被用户绑定则拒绝删除。
func (a *app) deletePagePermissionPlan(id string) error {
	var bound int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM merchant_users WHERE page_perm_plan_id = ?`, id).Scan(&bound); err != nil {
		return err
	}
	if bound > 0 {
		return fmt.Errorf("该套餐已绑定 %d 位用户，无法删除", bound)
	}
	if _, err := a.db.Exec(`DELETE FROM page_permission_plans WHERE id = ?`, id); err != nil {
		return err
	}
	return nil
}

// assignUserPagePermissionPlan 给用户更换套餐：更新绑定列，并用套餐 pageIds 全量覆盖页面权限。
// planID 为空表示仅解除绑定，不改动已配置的页面权限。
func (a *app) assignUserPagePermissionPlan(userID, planID string) error {
	now := time.Now().UTC()
	planID = strings.TrimSpace(planID)

	var pageIDs []string
	if planID != "" {
		plan, err := a.getPagePermissionPlan(planID)
		if err != nil {
			return err
		}
		if plan == nil {
			return fmt.Errorf("套餐不存在")
		}
		if !plan.IsActive {
			return fmt.Errorf("套餐已停用，无法绑定")
		}
		pageIDs = plan.PageIDs
	}

	if _, err := a.db.Exec(`UPDATE merchant_users SET page_perm_plan_id = ?, updated_at = ? WHERE id = ?`, planID, now, userID); err != nil {
		return err
	}
	if planID == "" {
		return nil
	}
	return a.saveUserPageIDs(userID, pageIDs)
}

// normalizeUserPlanTier 把套餐档位名归一化为用户套餐三档（pro / max / ultra）。
// 历史 AI 套餐（plan_definitions）档位为 basic / standard / enterprise，
// 与用户套餐 Pro / Max / Ultra 一一对应；同时接受直接以 pro / max / ultra 表达。
func normalizeUserPlanTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pro", "basic":
		return "pro"
	case "max", "standard":
		return "max"
	case "ultra", "enterprise":
		return "ultra"
	}
	return ""
}

// syncPlanLevelPagePermission 用户套餐统一规则联动：
// 分配生效套餐后按档位映射到用户套餐（Pro/Max/Ultra），全量覆盖该用户可访问页面。
// 档位无法归一化（自定义档位）或对应套餐已停用时不改动页面权限；
// 返回命中的用户套餐 ID（未命中为空串）。
func (a *app) syncPlanLevelPagePermission(userID, planLevel string) (string, error) {
	level := normalizeUserPlanTier(planLevel)
	if level == "" {
		return "", nil
	}
	plans, err := a.listPagePermissionPlans(false)
	if err != nil {
		return "", err
	}
	for _, p := range plans {
		if !p.IsActive {
			continue
		}
		if normalizeUserPlanTier(p.PlanCode) == level || normalizeUserPlanTier(p.PlanName) == level {
			return p.ID, a.assignUserPagePermissionPlan(userID, p.ID)
		}
	}
	return "", nil
}

// =====================================================================
// Admin API Handlers
// =====================================================================

// GET/POST /api/admin/page-permission-plans
func (a *app) handleAdminPagePermissionPlanList(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	switch r.Method {
	case http.MethodGet:
		plans, err := a.listPagePermissionPlans(false)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "查询套餐失败", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": plans})
	case http.MethodPost:
		var p pagePermissionPlan
		if err := decodeJSON(r, &p); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		p.ID = ""
		p.PlanCode = strings.TrimSpace(p.PlanCode)
		p.PlanName = strings.TrimSpace(p.PlanName)
		if p.PlanCode == "" || p.PlanName == "" {
			writeError(w, http.StatusBadRequest, "套餐编码与名称不能为空", 40010)
			return
		}
		if err := a.savePagePermissionPlan(&p); err != nil {
			writeError(w, http.StatusConflict, err.Error(), 40901)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": p.ID})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// GET/PATCH/DELETE /api/admin/page-permission-plans/{id}
func (a *app) handleAdminPagePermissionPlanRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/page-permission-plans/"), "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "套餐不存在", 40404)
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, err := a.getPagePermissionPlan(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "查询套餐失败", 50001)
			return
		}
		if p == nil {
			writeError(w, http.StatusNotFound, "套餐不存在", 40404)
			return
		}
		writeSuccess(w, map[string]interface{}{"plan": p})
	case http.MethodPatch:
		var p pagePermissionPlan
		if err := decodeJSON(r, &p); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		p.ID = id
		if strings.TrimSpace(p.PlanName) != "" {
			p.PlanName = strings.TrimSpace(p.PlanName)
		}
		if err := a.savePagePermissionPlan(&p); err != nil {
			writeError(w, http.StatusConflict, err.Error(), 40901)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id})
	case http.MethodDelete:
		if err := a.deletePagePermissionPlan(id); err != nil {
			writeError(w, http.StatusConflict, err.Error(), 40901)
			return
		}
		writeSuccess(w, map[string]interface{}{"deleted": true, "id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// PUT /api/admin/page-permission-plans/user/{userId}  body: {"planId": "..."}
// 给用户更换页面权限套餐（planId 为空表示解除绑定）。
func (a *app) handleAdminUserPagePermissionPlanRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	userID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/page-permission-plans/user/"), "/")
	userID = strings.Split(userID, "/")[0]
	if userID == "" {
		writeError(w, http.StatusNotFound, "user not found", 40404)
		return
	}
	var payload struct {
		PlanID string `json:"planId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := a.assignUserPagePermissionPlan(userID, payload.PlanID); err != nil {
		writeError(w, http.StatusConflict, err.Error(), 40901)
		return
	}
	ids, err := a.getUserPageIDs(userID)
	if err != nil {
		writeSuccess(w, map[string]interface{}{"saved": true, "planId": payload.PlanID})
	return
}
writeSuccess(w, map[string]interface{}{"saved": true, "planId": payload.PlanID, "pageIds": ids})
}

// =====================================================================
// 用户等级（User Level）默认模板初始化
// ---------------------------------------------------------------------
// 「用户等级」是「页面权限套餐」的管理后台整合：复用 page_permission_plans 表，
// 仅预置 Pro / Max / Ultra 三档固定等级（与官网首页一致），后续扩展可在表中追加更高档。
// 初始化幂等：对应 plan_code 已存在则跳过，避免覆盖人工调整。
// =====================================================================

// defaultUserLevelTemplate 描述一个预置的「用户套餐」默认模板。
type defaultUserLevelTemplate struct {
	planCode              string
	planName              string
	desc                  string
	pageIDs               []string
	monthlyRequestLimit   int
	monthlyTokenLimit     int
	monthlyCostLimit      string
	maxShopCount          int
	allowAdvancedWorkflow bool
	allowPremiumModel     bool
}

// defaultUserLevelTemplates 返回当前预置的三档等级模板：
// Ultra 全量 / Max 除 AI 生图外的大部分 / Pro 基础核心页面。
// 注：AI 生图页面已删除（2026-09-15），目录中不再含 ai-product-image / ai-detail-image，
// Max 的排除条件保留以兼容历史库中残留授权 id。
func defaultUserLevelTemplates() []defaultUserLevelTemplate {
	all := collectPagePermissionLeafIDs(pagePermissionCatalog())

	maxIDs := make([]string, 0, len(all))
	for _, id := range all {
		if id != "ai-product-image" && id != "ai-detail-image" {
			maxIDs = append(maxIDs, id)
		}
	}

	return []defaultUserLevelTemplate{
		{
			planCode: "ULTRA",
			planName: "Ultra",
			desc:     "用户最高等级，开放全部功能页面权限",
			pageIDs:  all,

			monthlyRequestLimit:   100000,
			monthlyTokenLimit:     100000000,
			monthlyCostLimit:      "15000",
			maxShopCount:          20,
			allowAdvancedWorkflow: true,
			allowPremiumModel:     true,
		},
		{
			planCode: "MAX",
			planName: "Max",
			desc:     "开放大部分功能页面（不含 AI 生图）",
			pageIDs:  maxIDs,

			monthlyRequestLimit:   12000,
			monthlyTokenLimit:     12000000,
			monthlyCostLimit:      "1200",
			maxShopCount:          3,
			allowAdvancedWorkflow: true,
			allowPremiumModel:     false,
		},
		{
			planCode: "PRO",
			planName: "Pro",
			desc:     "开放基础核心功能页面",
			pageIDs: []string{
				"industry-data", "market-index",
				"dashboard",
				"sales-analysis", "order-analysis", "product-copy",
				"product-overview", "spu-management",
				"cost-overview",
				"reports", "report-history",
			},

			monthlyRequestLimit:   3000,
			monthlyTokenLimit:     3000000,
			monthlyCostLimit:      "300",
			maxShopCount:          1,
			allowAdvancedWorkflow: false,
			allowPremiumModel:     false,
		},
	}
}

// collectPagePermissionLeafIDs 递归收集页面权限目录中的所有叶子节点 id。
func collectPagePermissionLeafIDs(nodes []*pagePermissionNode) []string {
	out := make([]string, 0)
	var walk func([]*pagePermissionNode)
	walk = func(list []*pagePermissionNode) {
		for _, n := range list {
			if n.Children != nil && len(n.Children) > 0 {
				walk(n.Children)
			} else {
				out = append(out, n.ID)
			}
		}
	}
	walk(nodes)
	return out
}

// ensureDefaultUserLevels 写入三档「用户套餐」默认模板到 page_permission_plans，并保持预置档位
// 的页面权限与当前页面目录一致，然后对老库执行一次性回填（历史 plan_definitions 额度 / 用户套餐绑定）。
// 预置档位（Pro/Max/Ultra）的 page_ids 以代码模板为权威：已存在但 page_ids 与当前目录不一致时
// 刷新为模板值（不动名称/额度等人工维护字段），并全量重写绑定该套餐用户的页面权限，
// 保证「开通 Pro/Max/Ultra 即拥有当前版本对应档位的全部页面权限」（2026-09-20 修复）。
func ensureDefaultUserLevels(db *sql.DB) error {
	for _, tpl := range defaultUserLevelTemplates() {
		want, err := json.Marshal(tpl.pageIDs)
		if err != nil {
			return err
		}
		var (
			id     string
			curRaw []byte
		)
		err = db.QueryRow(`SELECT id, page_ids FROM page_permission_plans WHERE plan_code = ?`, tpl.planCode).Scan(&id, &curRaw)
		if errors.Is(err, sql.ErrNoRows) {
			id, err = pagePermissionID()
			if err != nil {
				return err
			}
			id = "ppp_" + strings.TrimPrefix(id, "upp_")
			now := time.Now().UTC()
			if _, err := db.Exec(`INSERT INTO page_permission_plans
				(id, plan_code, plan_name, description, page_ids, monthly_request_limit, monthly_token_limit,
				 monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model, is_active, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
				id, tpl.planCode, tpl.planName, tpl.desc, want,
				tpl.monthlyRequestLimit, tpl.monthlyTokenLimit, tpl.monthlyCostLimit, tpl.maxShopCount,
				boolToInt(tpl.allowAdvancedWorkflow), boolToInt(tpl.allowPremiumModel), now, now); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !bytes.Equal(curRaw, want) {
			if _, err := db.Exec(`UPDATE page_permission_plans SET page_ids = ?, updated_at = ? WHERE id = ?`, want, time.Now().UTC(), id); err != nil {
				return err
			}
			log.Printf("[plan-seed] 预置套餐 %s(%s) 页面权限已刷新为当前版本目录（%d 页）", tpl.planCode, id, len(tpl.pageIDs))
			if err := syncPlanBoundUserPermissions(db, id, tpl.pageIDs); err != nil {
				return err
			}
		}
	}
	return backfillUserPlanUnification(db)
}

// syncPlanBoundUserPermissions 将套餐 pageIDs 全量覆盖到所有绑定该套餐用户的页面权限
// （user_page_permissions），与 saveUserPageIDs 语义一致（去重、跳过空 id）。
func syncPlanBoundUserPermissions(db *sql.DB, planID string, pageIDs []string) error {
	rows, err := db.Query(`SELECT id FROM merchant_users WHERE page_perm_plan_id = ?`, planID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var users []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return err
		}
		users = append(users, uid)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, uid := range users {
		seen := make(map[string]bool)
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM user_page_permissions WHERE user_id = ?`, uid); err != nil {
			tx.Rollback()
			return err
		}
		for _, pageID := range pageIDs {
			pageID = strings.TrimSpace(pageID)
			if pageID == "" || seen[pageID] {
				continue
			}
			pid, err := pagePermissionID()
			if err != nil {
				tx.Rollback()
				return err
			}
			if _, err := tx.Exec(`INSERT INTO user_page_permissions (id, user_id, page_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?)`, pid, uid, pageID, now, now); err != nil {
				tx.Rollback()
				return err
			}
			seen[pageID] = true
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		log.Printf("[plan-seed] 套餐 %s 已同步 %d 页权限到用户 %s", planID, len(pageIDs), uid)
	}
	return nil
}

// backfillUserPlanUnification 用户套餐统一迁移（2026-09-20），幂等：
//  1. 历史 AI 套餐（plan_definitions）的档位额度，按档位归一化（basic/standard/enterprise
//     ↔ pro/max/ultra）回填到额度仍为全默认的用户套餐行，不覆盖管理端已维护的额度；
//  2. 已开通生效 AI 套餐但未绑定用户套餐的用户，按档位补写 page_perm_plan_id
//     （仅补绑定，不改动已手动配置的页面权限）。
func backfillUserPlanUnification(db *sql.DB) error {
	plans, err := listPagePermissionPlansStatic(db)
	if err != nil {
		return err
	}
	byTier := make(map[string]*pagePermissionPlan, len(plans))
	for i := range plans {
		tier := normalizeUserPlanTier(plans[i].PlanCode)
		if tier == "" {
			tier = normalizeUserPlanTier(plans[i].PlanName)
		}
		if tier == "" {
			continue
		}
		if _, exists := byTier[tier]; !exists {
			byTier[tier] = &plans[i]
		}
	}

	tierQuotas, err := listLegacyTierQuotas(db)
	if err != nil {
		return err
	}
	for tier, q := range tierQuotas {
		plan := byTier[tier]
		if plan == nil || !plan.hasDefaultQuota() {
			continue
		}
		if _, err := db.Exec(`UPDATE page_permission_plans SET
			monthly_request_limit = ?, monthly_token_limit = ?, monthly_cost_limit = ?,
			max_shop_count = ?, allow_advanced_workflow = ?, allow_premium_model = ?, updated_at = ?
			WHERE id = ?`,
			q.monthlyRequestLimit, q.monthlyTokenLimit, q.monthlyCostLimit,
			q.maxShopCount, boolToInt(q.allowAdvancedWorkflow), boolToInt(q.allowPremiumModel),
			time.Now().UTC(), plan.ID); err != nil {
			return err
		}
	}

	// 未绑定用户套餐的用户：按当前生效套餐补绑定（plan_id 已是用户套餐时直接绑定该套餐；
	// 仍指向历史套餐定义时按档位归一化匹配，仅补绑定，不改动已配置的页面权限）。
	rows, err := db.Query(`SELECT u.id, pp.id, pd.plan_level, pd.plan_name
		FROM merchant_users u
		INNER JOIN merchant_plans mp ON mp.merchant_id = u.merchant_id AND mp.status = 'active'
		LEFT JOIN page_permission_plans pp ON pp.id = mp.plan_id
		LEFT JOIN plan_definitions pd ON pd.id = mp.plan_id
		WHERE u.page_perm_plan_id IS NULL OR u.page_perm_plan_id = ''`)
	if err != nil {
		return err
	}
	defer rows.Close()

	now := time.Now().UTC()
	for rows.Next() {
		var (
			userID      string
			userPlanID  sql.NullString
			legacyLevel sql.NullString
			legacyName  sql.NullString
		)
		if err := rows.Scan(&userID, &userPlanID, &legacyLevel, &legacyName); err != nil {
			return err
		}
		target := strings.TrimSpace(userPlanID.String)
		if target == "" {
			for _, raw := range []string{legacyLevel.String, legacyName.String} {
				if plan := byTier[normalizeUserPlanTier(raw)]; plan != nil {
					target = plan.ID
					break
				}
			}
		}
		if target == "" {
			continue
		}
		if _, err := db.Exec(`UPDATE merchant_users SET page_perm_plan_id = ?, updated_at = ? WHERE id = ?`, target, now, userID); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	// 3. 订阅记录归一：merchant_plans.plan_id 由历史 plan_definitions id 改写为对应用户套餐 id，
	//    使套餐元数据完全以用户套餐为唯一来源（改写后再次执行不再命中，幂等）。
	return rewriteLegacyMerchantPlanIDs(db, byTier)
}

// rewriteLegacyMerchantPlanIDs 把 merchant_plans 中仍指向历史套餐定义的 plan_id
// 改写为对应用户套餐 id（按档位归一化匹配）。
func rewriteLegacyMerchantPlanIDs(db *sql.DB, byTier map[string]*pagePermissionPlan) error {
	rows, err := db.Query(`SELECT mp.id, pd.plan_level
		FROM merchant_plans mp
		INNER JOIN plan_definitions pd ON pd.id = mp.plan_id`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type rewrite struct {
		planRowID  string
		userPlanID string
	}
	pending := make([]rewrite, 0)
	for rows.Next() {
		var planRowID, planLevel string
		if err := rows.Scan(&planRowID, &planLevel); err != nil {
			return err
		}
		plan := byTier[normalizeUserPlanTier(planLevel)]
		if plan == nil {
			continue
		}
		pending = append(pending, rewrite{planRowID: planRowID, userPlanID: plan.ID})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	now := time.Now().UTC()
	for _, item := range pending {
		if _, err := db.Exec(`UPDATE merchant_plans SET plan_id = ?, updated_at = ? WHERE id = ?`, item.userPlanID, now, item.planRowID); err != nil {
			return err
		}
	}
	return nil
}

// listPagePermissionPlansStatic 无 app 依赖的用户套餐列表（供启动期迁移使用）。
func listPagePermissionPlansStatic(db *sql.DB) ([]pagePermissionPlan, error) {
	rows, err := db.Query(`SELECT ` + pagePermissionPlanColumns + ` FROM page_permission_plans`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]pagePermissionPlan, 0)
	for rows.Next() {
		p, err := scanPagePermissionPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// legacyTierQuota 历史 AI 套餐的行额度（按档位归一化后取用）。
type legacyTierQuota struct {
	monthlyRequestLimit   int
	monthlyTokenLimit     int
	monthlyCostLimit      string
	maxShopCount          int
	allowAdvancedWorkflow bool
	allowPremiumModel     bool
}

// listLegacyTierQuotas 读取历史 AI 套餐额度，按归一化档位建立索引。
func listLegacyTierQuotas(db *sql.DB) (map[string]legacyTierQuota, error) {
	rows, err := db.Query(`SELECT plan_level, monthly_request_limit, monthly_token_limit,
		monthly_cost_limit, max_shop_count, allow_advanced_workflow, allow_premium_model
		FROM plan_definitions WHERE is_active = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]legacyTierQuota)
	for rows.Next() {
		var (
			planLevel     string
			cost          sql.NullString
			allowAdvanced int
			allowPremium  int
			q             legacyTierQuota
		)
		if err := rows.Scan(&planLevel, &q.monthlyRequestLimit, &q.monthlyTokenLimit,
			&cost, &q.maxShopCount, &allowAdvanced, &allowPremium); err != nil {
			return nil, err
		}
		tier := normalizeUserPlanTier(planLevel)
		if tier == "" {
			continue
		}
		if _, exists := out[tier]; exists {
			continue
		}
		q.monthlyCostLimit = parseDecimalText(cost)
		q.allowAdvancedWorkflow = allowAdvanced == 1
		q.allowPremiumModel = allowPremium == 1
		out[tier] = q
	}
	return out, rows.Err()
}

// hasDefaultQuota 判断用户套餐额度是否仍为全默认（未被管理端维护过）。
func (p *pagePermissionPlan) hasDefaultQuota() bool {
	costText := strings.TrimSpace(p.MonthlyCostLimit)
	cost, err := strconv.ParseFloat(costText, 64)
	if err != nil && costText != "" {
		return false
	}
	return p.MonthlyRequestLimit == 0 && p.MonthlyTokenLimit == 0 && cost == 0 &&
		p.MaxShopCount <= 1 && !p.AllowAdvancedWorkflow && !p.AllowPremiumModel
}

// findMerchantUserIDByMerchantID 由商户 id 解析唯一用户账号 id（单商户单账号模型）。
func (a *app) findMerchantUserIDByMerchantID(merchantID string) (string, error) {
	merchantID = strings.TrimSpace(merchantID)
	if merchantID == "" {
		return "", nil
	}
	var userID string
	err := a.db.QueryRow(`SELECT id FROM merchant_users WHERE merchant_id = ? ORDER BY created_at ASC LIMIT 1`, merchantID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return userID, nil
}