package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// =====================================================================
// 用户页面权限（Page Permissions）
// ---------------------------------------------------------------------
// 管理员可对每个用户独立配置其可访问的页面（用户前端 Sidebar 导航叶子项）。
// 权限以「用户 -> 已授权页面 id 集合」存储于 user_page_permissions 表。
//
// 约定：
//   - page_id 对应用户前端 Sidebar 的导航叶子节点 id，与前端保持一致。
//   - 未配置任何权限记录的用户默认仅开放 dashboard（见 defaultUserPageIDs）。
//   - system_settings 始终可见，不纳入权限（见 userPageAlwaysVisibleIDs）。
// =====================================================================

// pagePermissionNode 表示页面目录树中的单个节点（分组或叶子页面）。
type pagePermissionNode struct {
	ID       string                `json:"id"`
	Label    string                `json:"label"`
	LabelEn  string                `json:"labelEn"`
	Children []*pagePermissionNode `json:"children,omitempty"`
}

// 默认开放页面：未配置权限记录的用户仅可访问这些页面。
var defaultUserPageIDs = []string{"dashboard"}

// 始终可见（不参与权限控制）的页面 id。
var userPageAlwaysVisibleIDs = map[string]bool{
	"settings": true,
}

// pagePermissionCatalog 为管理后台「页面权限」配置界面的目录树，结构需与用户前端
// Sidebar.tsx 的 industryNavItems / shopNavItems 保持一致。
func pagePermissionCatalog() []*pagePermissionNode {
	return []*pagePermissionNode{
		{
			ID: "industry", Label: "行业数据", LabelEn: "Industry Data",
			Children: []*pagePermissionNode{
				{ID: "industry-data", Label: "行业数据", LabelEn: "Industry Data"},
				{ID: "market-index", Label: "市场指数", LabelEn: "Market Index"},
				{ID: "jd-traffic", Label: "京东流量", LabelEn: "JD Traffic"},
				{ID: "industry-keyword-analysis", Label: "关键词分析", LabelEn: "Keyword Analysis"},
				{ID: "product-copy", Label: "产品文本方案", LabelEn: "Product Copy"},
			},
		},
		{
			ID: "shop", Label: "店铺数据", LabelEn: "Shop Data",
			Children: []*pagePermissionNode{
				{ID: "dashboard", Label: "数据总览", LabelEn: "Dashboard"},
				{
					ID: "_store-ops", Label: "店铺经营", LabelEn: "Store Operations",
					Children: []*pagePermissionNode{
						// transaction-trends（交易趋势）页面已隐藏下线（2026-09-15，见用户前端 Index.tsx HIDDEN_PAGES），不再开放授权；恢复时同步还原
						// {ID: "transaction-trends", Label: "交易趋势", LabelEn: "Transaction Trends"},
						{ID: "channel-analysis", Label: "渠道分析", LabelEn: "Channel Analysis"},
						{ID: "conversion-funnel", Label: "转化漏斗", LabelEn: "Conversion Funnel"},
						{ID: "sales-analysis", Label: "销售分析", LabelEn: "Sales Analysis"},
						// marketing-analysis（营销分析）页面已删除（2026-09-17）、revenue-analysis（收入分析）页面已删除（2026-09-16），不再开放授权
						{ID: "order-analysis", Label: "订单分析", LabelEn: "Order Analysis"},
						{ID: "product-copy", Label: "产品文本方案", LabelEn: "Product Copy"},
					},
				},
				{
					ID: "_search", Label: "搜索流量", LabelEn: "Search Traffic",
					Children: []*pagePermissionNode{
						// search-overview（搜索概览）与 keyword-ranking（关键词排名）页面已删除（2026-09-15），不再开放授权
						{ID: "search-traffic-analysis", Label: "搜索流量分析", LabelEn: "Search Traffic Analysis"},
						{ID: "search-quality-analysis", Label: "搜索质量分析", LabelEn: "Search Quality Analysis"},
						{ID: "keyword-value-analysis", Label: "关键词价值", LabelEn: "Keyword Value"},
						{ID: "keyword-strategy-analysis", Label: "关键词策略", LabelEn: "Keyword Strategy"},
					},
				},
				{
					ID: "_product", Label: "商品中心", LabelEn: "Product Center",
					Children: []*pagePermissionNode{
						{ID: "product-overview", Label: "商品概览", LabelEn: "Product Overview"},
						{ID: "spu-management", Label: "SPU 管理", LabelEn: "SPU Management"},
						{ID: "sku-management", Label: "SKU 管理", LabelEn: "SKU Management"},
						{ID: "inventory-reviews", Label: "库存与评价", LabelEn: "Inventory & Reviews"},
					},
				},
				{
					ID: "_cost", Label: "成本管理", LabelEn: "Cost Management",
					Children: []*pagePermissionNode{
						{ID: "cost-overview", Label: "成本概览", LabelEn: "Cost Overview"},
						{ID: "cost-detail", Label: "成本明细", LabelEn: "Cost Detail"},
					},
				},
				{
					ID: "_traffic-conv", Label: "流量与转化", LabelEn: "Traffic & Conversion",
					Children: []*pagePermissionNode{
						{ID: "traffic-quality", Label: "流量质量", LabelEn: "Traffic Quality"},
						{ID: "channel-comparison", Label: "渠道对比", LabelEn: "Channel Compare"},
						{ID: "conversion-analysis", Label: "转化分析", LabelEn: "Conversion Analysis"},
						{ID: "user-behavior", Label: "用户行为", LabelEn: "User Behavior"},
					},
				},
				// AI 生图组（主图/详情图）已删除（2026-09-15），不再开放授权
				{ID: "reports", Label: "分析报告", LabelEn: "Analysis Reports"},
				{ID: "report-history", Label: "报告历史", LabelEn: "Report History"},
			},
		},
	}
}

// userPagePermission 表示单个用户的页面授权记录。
type userPagePermission struct {
	UserID string
	PageID string
}

func pagePermissionID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "upp_" + hex.EncodeToString(buf), nil
}

// getUserPageIDs 返回用户已配置授权的页面 id 集合。
// 无任何授权记录（未手动配置权限且未绑定页面权限套餐）时返回空集合：
// 登录 payload 的 pageIds 为空数组 → 用户前端视为「全部页面可见」，
// 保证新用户采集完成后即可看到完整业务导航（页面权限仅控制导航显隐，
// 不承担后端接口鉴权，放开默认不影响数据安全）。
// 返回的集合始终包含 system_settings 等始终可见页面（由调用方自行并入）。
func (a *app) getUserPageIDs(userID string) ([]string, error) {
	rows, err := a.db.Query(`SELECT page_id FROM user_page_permissions WHERE user_id = ? ORDER BY page_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0, 8)
	for rows.Next() {
		var pageID string
		if err := rows.Scan(&pageID); err != nil {
			return nil, err
		}
		ids = append(ids, pageID)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return ids, nil
}

// saveUserPageIDs 全量覆盖保存某用户的页面授权（pageIDs 为该用户可访问的页面集合）。
// 使用事务：删除旧记录 → 逐条插入新记录。空集合表示清除全部授权。
func (a *app) saveUserPageIDs(userID string, pageIDs []string) error {
	now := time.Now().UTC()
	seen := make(map[string]bool)
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM user_page_permissions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, pageID := range pageIDs {
		pageID = strings.TrimSpace(pageID)
		if pageID == "" || seen[pageID] {
			continue
		}
		id, err := pagePermissionID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO user_page_permissions (id, user_id, page_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)`, id, userID, pageID, now, now); err != nil {
			return fmt.Errorf("insert page permission failed: %w", err)
		}
		seen[pageID] = true
	}
	return tx.Commit()
}

// merchantPageIDs 返回用户可访问页面 id 列表（含始终可见页面），供登录/me/refresh 统一使用。
// 始终返回一份新切片，避免外部修改影响内部默认值与常量。
// 无任何授权记录时返回空数组：用户前端对空 pageIds 视为「全部页面可见」
// （新用户默认放开完整业务导航，采集完成后即可使用各页面）。
func (a *app) merchantPageIDs(userID string) ([]string, error) {
	ids, err := a.getUserPageIDs(userID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		// 未配置任何页面权限 → 空集合（前端语义：全部页面可见）
		return []string{}, nil
	}
	out := make([]string, 0, len(ids)+len(userPageAlwaysVisibleIDs))
	for _, id := range ids {
		if id == "" {
			continue
		}
		out = append(out, id)
	}
	for alwaysID := range userPageAlwaysVisibleIDs {
		exists := false
		for _, id := range out {
			if id == alwaysID {
				exists = true
				break
			}
		}
		if !exists {
			out = append(out, alwaysID)
		}
	}
	return out, nil
}

// =====================================================================
// Admin API Handlers
// =====================================================================

// GET /api/admin/page-permissions/catalog
// 返回可授权的页面目录树、默认开放页、始终可见页，供管理后台渲染权限配置界面。
func (a *app) handleAdminPagePermissionCatalog(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"catalog":            pagePermissionCatalog(),
		"defaultPageIDs":     defaultUserPageIDs,
		"alwaysVisibleIDs":   keysOf(userPageAlwaysVisibleIDs),
	})
}

// GET /api/admin/page-permissions/user/{userId}  → 返回某用户已授权页面 id 列表
// PUT /api/admin/page-permissions/user/{userId}  → 全量覆盖保存某用户页面授权（body: {"pageIds": [...]}）
func (a *app) handleAdminUserPagePermissionRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/page-permissions/user/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "user not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	userID := parts[0]
	if userID == "" {
		writeError(w, http.StatusNotFound, "user not found", 40404)
		return
	}

	switch r.Method {
	case http.MethodGet:
		ids, err := a.getUserPageIDs(userID)
		if err != nil {
			log.Printf("[admin_user_page_permissions] 查询失败：%v", err)
			writeError(w, http.StatusInternalServerError, "查询失败", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"pageIds": ids})
	case http.MethodPut:
		var payload struct {
			PageIDs []string `json:"pageIds"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		if err := a.saveUserPageIDs(userID, payload.PageIDs); err != nil {
			log.Printf("[admin_user_page_permissions] 保存失败：%v", err)
			writeError(w, http.StatusInternalServerError, "保存失败", 50001)
			return
		}
		ids, err := a.getUserPageIDs(userID)
		if err != nil {
			writeSuccess(w, map[string]interface{}{"message": "saved"})
			return
		}
		writeSuccess(w, map[string]interface{}{"pageIds": ids})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}