package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// =====================================================================
// 用户彻底删除（管理后台「删除用户」）
// ---------------------------------------------------------------------
// 删除用户必须清空该用户**全部**数据，不留孤儿：
//   1) 对象存储中的用户文件（MinIO / 本地盘，按 file_assets 记录）
//   2) MySQL 中所有用户维度数据（业务数据、采集数据、AI 使用与计费、工单、行业数据等）
//
// （原「采集服务的登录环境」清理已随服务器无头浏览器采集下线移除；采集登录态
//  现由客户端 sidecar 本地 profile 维护，不在服务端存储。）
//
// 用户维度有两套标识，务必区分：
//   - UserID     = merchant_users.id          （用户主键，形如 9574b7d0c233f11388613e24）
//   - MerchantID = merchant_users.merchant_id （商户外键，形如 f758b2ff9ed5504cc1075b75）
//   - MerchantNo = merchant_users.merchant_no （历史表按编号归档时使用）
//
// 平台级表（ai_prompts / industry_catalog / page_permission_plans / workflows / collector_servers /
// 全局知识库文档 / 训练样本 / 评测集 / 管理后台账号 等）不属于任何单个用户，**不删除**；
// admin_audit_logs 为平台审计留痕，同样保留（删除动作本身会记入审计）。
// =====================================================================

// errPurgeUserCollecting 目标用户正在采集，禁止删除（避免打断运行中的采集并留下半清理状态）
var errPurgeUserCollecting = errors.New("该用户正在采集，请等待采集完成后重试")

// purgeScope 用户数据清理范围
type purgeScope struct {
	UserID     string
	MerchantID string
	MerchantNo string
	ShopIDs    []string
}

// purgeUserResult 删除结果（供管理后台展示清理明细与告警）
type purgeUserResult struct {
	Deleted      map[string]int `json:"deleted"`
	FilesDeleted int            `json:"filesDeleted"`
	EnvRemoved   bool           `json:"envRemoved"`
	Warnings     []string       `json:"warnings"`
}

// placeholdersFor 生成 n 个 SQL 占位符（"?,?,?"）
func placeholdersFor(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// loadPurgeScope 载入待删除用户的清理范围（用户主键 / 商户外键 / 编号 / 名下店铺）
func (a *app) loadPurgeScope(userID string) (*purgeScope, error) {
	scope := &purgeScope{UserID: strings.TrimSpace(userID)}
	err := a.db.QueryRow(`SELECT merchant_id, COALESCE(merchant_no, '') FROM merchant_users WHERE id = ? LIMIT 1`, scope.UserID).
		Scan(&scope.MerchantID, &scope.MerchantNo)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	rows, err := a.db.Query(`SELECT id FROM shops WHERE merchant_id = ?`, scope.MerchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var shopID string
		if err := rows.Scan(&shopID); err != nil {
			return nil, err
		}
		if strings.TrimSpace(shopID) != "" {
			scope.ShopIDs = append(scope.ShopIDs, shopID)
		}
	}
	return scope, rows.Err()
}

// userCollecting 判定目标商户是否仍有 running 状态的采集运行（正在采集则禁止删除，
// 避免打断运行中的采集并留下半清理状态）。查询异常时返回 false（不阻断删除）。
func (a *app) userCollecting(merchantID string) bool {
	merchantID = strings.TrimSpace(merchantID)
	if merchantID == "" {
		return false
	}
	var n int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM collect_flow_runs WHERE merchant_id = ? AND status = 'running'`, merchantID).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// purgeUserFileObjects 删除对象存储中的用户文件（best-effort，失败仅告警）
func (a *app) purgeUserFileObjects(paths []string) (int, []string) {
	if a.fileStore == nil || len(paths) == 0 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	deleted := 0
	warnings := make([]string, 0)
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if err := a.fileStore.DeleteObject(ctx, path); err != nil {
			warnings = append(warnings, fmt.Sprintf("文件对象删除失败(%s): %v", path, err))
			continue
		}
		deleted++
	}
	return deleted, warnings
}

// deleteAdminMerchant 彻底删除用户：先判「正在采集」（是则中止），
// 再事务内清空全部用户维度数据，最后 best-effort 删除对象存储文件。
// 用户不存在返回 sql.ErrNoRows；正在采集返回 errPurgeUserCollecting。
func (a *app) deleteAdminMerchant(id string) (*purgeUserResult, error) {
	scope, err := a.loadPurgeScope(id)
	if err != nil {
		return nil, err
	}

	// 1) 正在采集判定（查库：collect_flow_runs.status='running'）
	if a.userCollecting(scope.MerchantID) {
		return nil, errPurgeUserCollecting
	}
	warnings := make([]string, 0, 2)

	// 2) 先取出待删文件对象路径（删库后无法再查）
	filePaths := a.collectUserFilePaths(scope)

	// 3) 事务清库
	deleted, err := a.wipeUserDataTx(scope)
	if err != nil {
		return nil, err
	}

	// 4) 对象存储清理（best-effort，失败仅告警，不回滚已完成的删除）
	filesDeleted, fileWarnings := a.purgeUserFileObjects(filePaths)
	warnings = append(warnings, fileWarnings...)

	return &purgeUserResult{
		Deleted:      deleted,
		FilesDeleted: filesDeleted,
		// EnvRemoved 保留字段（管理后台展示契约）；服务器采集环境清理已下线，恒为 false。
		EnvRemoved: false,
		Warnings:   warnings,
	}, nil
}

// fileOwnerPredicate file_assets 的用户归属条件（商户 + 店铺 + 上传人维度）
func fileOwnerPredicate(scope *purgeScope) (string, []interface{}) {
	clauses := []string{"merchant_id = ?"}
	args := []interface{}{scope.MerchantID}
	if len(scope.ShopIDs) > 0 {
		clauses = append(clauses, "shop_id IN ("+placeholdersFor(len(scope.ShopIDs))+")")
		for _, shopID := range scope.ShopIDs {
			args = append(args, shopID)
		}
	}
	clauses = append(clauses, "uploader_user_id = ?")
	args = append(args, scope.UserID)
	return strings.Join(clauses, " OR "), args
}

// collectUserFilePaths 汇总用户名下文件的对象存储路径（含预览图/封面）
func (a *app) collectUserFilePaths(scope *purgeScope) []string {
	where, args := fileOwnerPredicate(scope)
	rows, err := a.db.Query(`SELECT COALESCE(storage_path, ''), COALESCE(preview_path, ''), COALESCE(cover_path, '')
		FROM file_assets WHERE `+where, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	seen := make(map[string]bool)
	paths := make([]string, 0)
	for rows.Next() {
		var storage, preview, cover string
		if err := rows.Scan(&storage, &preview, &cover); err != nil {
			continue
		}
		for _, p := range []string{storage, preview, cover} {
			p = strings.TrimSpace(p)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// wipeStep 单张表的清理定义
type wipeStep struct {
	label    string
	table    string
	userCol  string // 用户主键维度列（空 = 该表无此维度）
	merchCol string // 商户外键维度列
	shopCol  string // 店铺标识维度列
	// pk 非空表示按主键删除（值取商户外键；"user" 表示取用户主键）
	pk string
	// scopeType 非空表示按 scope_type/scope_id 维度删除（scope_id 兼容商户外键与商户编号）
	scopeType string
}

// userDataWipeSteps 用户维度表清理清单（顺序敏感：子表/明细必须先于父表/主表）
var userDataWipeSteps = []wipeStep{
	// ---- 用户侧配置与账号 ----
	{label: "用户页面权限", table: "user_page_permissions", userCol: "user_id"},
	{label: "用户行业绑定", table: "user_industry_bindings", userCol: "user_id", merchCol: "merchant_id"},
	{label: "用户行业每日请求", table: "user_industry_daily_requests", userCol: "user_id", merchCol: "merchant_id"},
	{label: "用户成本记录", table: "user_costs", userCol: "user_id", merchCol: "merchant_id"},
	{label: "用户设置", table: "merchant_user_settings", userCol: "user_id"},
	{label: "微信小程序绑定", table: "wx_miniprogram_bindings", userCol: "user_id"},
	{label: "用户登录会话", table: "merchant_sessions", userCol: "user_id"},
	{label: "用户页面布局", table: "merchant_page_layouts", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "商户标签绑定", table: "merchant_tag_bindings", userCol: "user_id", merchCol: "merchant_id"},
	{label: "密码重置令牌", table: "password_reset_tokens", userCol: "user_id"},
	{label: "通知消息", table: "notifications", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "报表记录", table: "reports", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "客户端同步日志", table: "client_sync_logs", userCol: "user_id", merchCol: "merchant_id"},

	// ---- 行业数据 ----
	{label: "行业市场指数", table: "industry_market_index", userCol: "user_id"},
	{label: "行业商品复刻", table: "industry_product_copies", userCol: "user_id"},
	{label: "行业商品复刻配置", table: "industry_product_copy_configs", userCol: "user_id"},
	{label: "行业每日数据", table: "industry_daily_data", userCol: "generated_by_user_id", merchCol: "generated_by_merchant_id"},
	{label: "细分行业分析", table: "sub_industry_analysis", userCol: "generated_by_user_id", merchCol: "generated_by_merchant_id"},
	{label: "行业榜单快照", table: "industry_rank_snapshots", merchCol: "source_merchant_id", shopCol: "source_shop_id"},
	{label: "行业文档", table: "knowledge_documents", scopeType: "merchant"},

	// ---- AI 使用与计费（明细先于主表）----
	{label: "AI 处理任务", table: "ai_processing_jobs", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 请求记录", table: "ai_requests", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 每日用量", table: "ai_usage_daily_stats", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 计费流水", table: "ai_billing_ledger", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 图片任务", table: "ai_image_tasks", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 图片用量", table: "ai_image_usage", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "AI 图片月度用量", table: "ai_image_usage_monthly", merchCol: "merchant_id"},
	{label: "AI 配额账户", table: "ai_quota_accounts", scopeType: "merchant"},
	{label: "AI 配额流水", table: "ai_quota_transactions", scopeType: "merchant"},

	// ---- 文件与附件 ----
	{label: "文件访问日志", table: "file_access_logs", userCol: "user_id"},
	{label: "文件资产", table: "file_assets", userCol: "uploader_user_id", merchCol: "merchant_id", shopCol: "shop_id"},

	// ---- 运营与采集数据 ----
	{label: "报表缓存", table: "analysis_report_cache", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "渠道运营日报", table: "channel_operational_daily", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "渠道运营汇总", table: "channel_operational_summary", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "关键词分析汇总", table: "keyword_analysis_summary", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "商户每日数据", table: "merchant_daily_data", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "商户灵活事实", table: "merchant_flexible_facts", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "上传密钥", table: "merchant_upload_keys", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "SKU 快照", table: "product_sku_snapshot", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "SPU 快照", table: "product_spu_snapshot", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "搜索词排名", table: "search_keyword_ranking", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "店铺运营日报", table: "shop_operational_daily", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "运营数据备份", table: "operation_data_backups", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "经营计划", table: "operation_plans", userCol: "user_id", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "采集任务运行", table: "collect_flow_runs", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "采集页面运行", table: "collect_page_runs", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "采集脚本运行", table: "collect_script_runs", merchCol: "merchant_id", shopCol: "shop_id"},

	// ---- 工作流与工单 ----
	{label: "工作流运行", table: "workflow_runs", merchCol: "merchant_id", shopCol: "shop_id"},
	{label: "工单", table: "tickets", merchCol: "merchant_id", shopCol: "shop_id"},

	// ---- 主体收尾（最后删）----
	{label: "用户套餐", table: "merchant_plans", merchCol: "merchant_id"},
	{label: "店铺", table: "shops", merchCol: "merchant_id"},
	{label: "商户", table: "merchants", pk: "merchant"},
	{label: "用户账号", table: "merchant_users", pk: "user"},
}

// predicate 生成单张表的用户归属删除条件
func (s wipeStep) predicate(scope *purgeScope) (string, []interface{}) {
	if s.pk == "user" {
		return "id = ?", []interface{}{scope.UserID}
	}
	if s.pk == "merchant" {
		return "id = ?", []interface{}{scope.MerchantID}
	}
	clauses := make([]string, 0, 4)
	args := make([]interface{}, 0, 6)
	if s.scopeType != "" {
		clauses = append(clauses, "scope_type = ?", "scope_id IN (?, ?)")
		args = append(args, s.scopeType, scope.MerchantID, scope.MerchantNo)
	}
	if s.userCol != "" {
		clauses = append(clauses, s.userCol+" = ?")
		args = append(args, scope.UserID)
	}
	if s.merchCol != "" {
		clauses = append(clauses, s.merchCol+" = ?")
		args = append(args, scope.MerchantID)
	}
	if s.shopCol != "" && len(scope.ShopIDs) > 0 {
		clauses = append(clauses, s.shopCol+" IN ("+placeholdersFor(len(scope.ShopIDs))+")")
		for _, shopID := range scope.ShopIDs {
			args = append(args, shopID)
		}
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return strings.Join(clauses, " OR "), args
}

// purgeChildStep 子表级联清理定义（按父表的用户维度圈定父记录）
type purgeChildStep struct {
	label string
	table string
	query string
	args  []interface{}
}

// purgeChildSteps 生成子表级联清理语句；无独立用户维度列的表通过父表子查询圈定，
// 必须在对应父表删除之前执行。
func purgeChildSteps(scope *purgeScope) []purgeChildStep {
	uid, mid, no := scope.UserID, scope.MerchantID, scope.MerchantNo
	shopArgs := make([]interface{}, 0, len(scope.ShopIDs))
	for _, s := range scope.ShopIDs {
		shopArgs = append(shopArgs, s)
	}
	shopClause := ""
	if len(shopArgs) > 0 {
		shopClause = "shop_id IN (" + placeholdersFor(len(shopArgs)) + ")"
	}

	// 商户/店铺维度条件（父表用）
	merchShopClause := "merchant_id = ?"
	merchShopArgs := []interface{}{mid}
	if shopClause != "" {
		merchShopClause += " OR " + shopClause
		merchShopArgs = append(merchShopArgs, shopArgs...)
	}

	steps := make([]purgeChildStep, 0, 12)
	add := func(label, table, fkCol, parentTable, parentPred string, parentArgs []interface{}) {
		steps = append(steps, purgeChildStep{
			label: label,
			table: table,
			query: fmt.Sprintf("DELETE FROM %s WHERE %s IN (SELECT id FROM %s WHERE %s)", table, fkCol, parentTable, parentPred),
			args:  parentArgs,
		})
	}

	// AI：明细 → 主表（ai_requests 同时含 user_id / merchant_id / shop_id 维度）
	aiReqPred := "user_id = ? OR merchant_id = ?"
	aiReqArgs := []interface{}{uid, mid}
	if shopClause != "" {
		aiReqPred += " OR " + shopClause
		aiReqArgs = append(aiReqArgs, shopArgs...)
	}
	add("AI 处理步骤", "ai_processing_steps", "job_id", "ai_processing_jobs", "user_id = ? OR merchant_id = ?", []interface{}{uid, mid})
	add("AI 请求用量", "ai_request_usage", "request_id", "ai_requests", aiReqPred, aiReqArgs)
	add("AI 配额流水", "ai_quota_transactions", "request_id", "ai_requests", aiReqPred, aiReqArgs)

	// 工作流节点运行 → workflow_runs
	add("工作流节点运行", "workflow_node_runs", "workflow_run_id", "workflow_runs", merchShopClause, merchShopArgs)

	// 工单子表 → tickets
	for _, t := range []struct{ label, table string }{
		{"工单指派日志", "ticket_assign_logs"},
		{"工单内部备注", "ticket_internal_notes"},
		{"工单消息", "ticket_messages"},
		{"工单状态日志", "ticket_status_logs"},
		{"工单时间线", "ticket_timelines"},
	} {
		add(t.label, t.table, "ticket_id", "tickets", merchShopClause, merchShopArgs)
	}

	// 行业文档分块 → knowledge_documents（按 scope_type/scope_id 圈定）
	add("行业文档分块", "knowledge_chunks", "knowledge_id", "knowledge_documents",
		"scope_type = ? AND scope_id IN (?, ?)", []interface{}{"merchant", mid, no})

	// 文件子表 → file_assets（按文件归属条件圈定）
	filePred, fileArgs := fileOwnerPredicate(scope)
	add("文件关系", "file_asset_relations", "file_id", "file_assets", filePred, fileArgs)
	add("文件生命周期日志", "file_lifecycle_logs", "file_id", "file_assets", filePred, fileArgs)

	return steps
}

// wipeUserDataTx 事务内清空该用户全部用户维度数据（删除用户模式），返回各表删除行数
func (a *app) wipeUserDataTx(scope *purgeScope) (map[string]int, error) {
	return a.wipeUserDataTxOpts(scope, false, true)
}

// wipeUserDataTxOpts 事务内清理该用户数据。
//   keepSubject=true  重置模式：保留账号主体（merchant_users / merchants / merchant_plans /
//                     merchant_sessions），店铺行留到最后单独删除，账号改为解绑
//   includeAI=false   跳过 ai_* 用量与计费流水
func (a *app) wipeUserDataTxOpts(scope *purgeScope, keepSubject bool, includeAI bool) (map[string]int, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	deleted := make(map[string]int)
	// 保留判定：账号主体表与（可选）AI 表整体跳过。子表按父表圈定，父表被保留时其子表一并保留。
	keep := func(table string) bool {
		if keepSubject && resetKeepTables[table] {
			return true
		}
		if !includeAI && isAITable(table) {
			return true
		}
		return false
	}

	// 子表先删（依赖父表的用户维度圈定）
	for _, step := range purgeChildSteps(scope) {
		if keep(step.table) {
			continue
		}
		res, err := tx.Exec(step.query, step.args...)
		if err != nil {
			return nil, fmt.Errorf("%s 清理失败: %w", step.label, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			deleted[step.label] += int(n)
		}
	}

	// 用户维度表
	for _, step := range userDataWipeSteps {
		if keep(step.table) {
			continue
		}
		where, args := step.predicate(scope)
		if where == "" {
			continue
		}
		res, err := tx.Exec("DELETE FROM "+step.table+" WHERE "+where, args...)
		if err != nil {
			return nil, fmt.Errorf("%s 清理失败: %w", step.label, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			deleted[step.label] += int(n)
		}
	}

	if keepSubject {
		// 店铺行删除（重新绑定时按实采身份重建）；必须在所有引用 shop_id 的语句之后执行
		res, err := tx.Exec(`DELETE FROM shops WHERE merchant_id = ?`, scope.MerchantID)
		if err != nil {
			return nil, fmt.Errorf("店铺清理失败: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			deleted["店铺"] += int(n)
		}
		// 账号主体保留，仅解除店铺绑定（否则 primary_shop_id 会指向已删除的店铺）
		res, err = tx.Exec(`UPDATE merchant_users SET primary_shop_id = '', primary_shop_name = '', updated_at = ? WHERE id = ?`,
			time.Now().UTC().Format("2006-01-02 15:04:05"), scope.UserID)
		if err != nil {
			return nil, fmt.Errorf("解除店铺绑定失败: %w", err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			deleted["店铺绑定（已解除）"] += int(n)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return deleted, nil
}

// =====================================================================
// 用户数据重置（管理后台「重置数据」，2026-09-29）
// ---------------------------------------------------------------------
// 与「删除用户」的区别：**保留账号主体**，仅清空该用户的业务数据与绑定关系，使账号回到
// 「全新注册」状态，便于重新走「登录 → 绑定数据源 → 采集 → 分析」全流程（调试/返测常用）。
//
// 保留：merchant_users 行（仅解绑店铺）、merchants 行、merchant_plans（套餐/权益）、
//       user_page_permissions（页面权限）、merchant_sessions（登录会话，不把用户踢下线）、
//       ai_quota_accounts（AI 配额账户，属权益不属用量）
// 清空：店铺绑定与 shops 行、行业/细分行业绑定、协议留证、采集流水、分析结果、页面布局，
//       以及（includeAI=true 时）AI 用量与计费流水
// 不动：采集服务的登录环境（浏览器 profile / 京东登录态）——重置后可直接继续采集，
//       无需重新扫码；如需清登录态请走「删除用户」或采集服务的 /env/remove
// =====================================================================

// resetKeepTables 重置模式下保留的表（账号主体与权益）
var resetKeepTables = map[string]bool{
	"merchant_users":        true, // 账号主体：改为解绑（清 primary_shop_id/primary_shop_name）
	"merchants":             true, // 商户主体
	"merchant_plans":        true, // 套餐/权益
	"merchant_sessions":     true, // 登录会话：重置不把用户踢下线
	"user_page_permissions": true, // 页面权限：清掉会导致用户登进去无任何可用页面
	"shops":                 true, // 店铺：留到最后单独删除（引用 shop_id 的语句需先执行）
}

// aiEntitlementTables AI 权益表：即便「彻底重置」也保留，仅清用量与流水
// （ai_quota_accounts 是配额账户本身，删掉等于回收该账号的 AI 配额）
var aiEntitlementTables = map[string]bool{
	"ai_quota_accounts": true,
}

// isAITable AI 用量与计费相关表（includeAI=false 时跳过）
func isAITable(table string) bool {
	return strings.HasPrefix(table, "ai_") && !aiEntitlementTables[table]
}

// resetAdminMerchantData 重置用户数据：保留账号主体，清空业务数据与绑定关系。
// 用户不存在返回 sql.ErrNoRows。
func (a *app) resetAdminMerchantData(id string, includeAI bool) (*purgeUserResult, error) {
	scope, err := a.loadPurgeScope(id)
	if err != nil {
		return nil, err
	}
	deleted, err := a.wipeUserDataTxOpts(scope, true, includeAI)
	if err != nil {
		return nil, err
	}
	return &purgeUserResult{Deleted: deleted, Warnings: []string{}}, nil
}