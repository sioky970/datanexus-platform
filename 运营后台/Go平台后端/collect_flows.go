package main

// =====================================================================
// 采集流程组（Collect Flow Groups）
// ---------------------------------------------------------------------
// 采集方式已由「采集脚本（collect_scripts，按步骤数组执行）」彻底升级为
// 「采集流程组（collect_flow_groups，仅维护需识别的页面 URL 列表）」：
//
//   - 管理员在后端维护一个「流程组」，仅需填写每个需要识别的页面 URL
//     （可选填 pageType / sourceType 便于提示词分类），存入 collect_flow_groups。
//   - 客户端（Windows 桌面端）在本地内置浏览器中访问每个页面 URL →
//     选择「昨日」日期（不采今日，采昨日完整数据）→ 缓慢下拉到底部触发懒加载
//     完整渲染 → 提取 DOM XML + 整页截图 → 提交 DeepSeek 视觉模型得到该页归类结果。
//   - 所有页面归类结果获取完成后，客户端再交由 /api/analysis/ocr-summary
//     合并交给 DeepSeek 得到最终完整店铺经营日报，并以 source_type=flow_daily、
//     fact_date=昨日 写入 merchant_daily_data 作为店铺数据留存。
//   - 客户端逐页上报结果到 collect_flow_runs（本文件），供管理后台查看排障。
//
// 页面结构（pages_json 内容）：{ "pages": [ {seq,url,pageType,sourceType} ] }
// =====================================================================

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// zeroCollectionUser 哨兵零值。历史「服务器无头采集」通道以 run 记录自身归属
// （start 时按目标商户登记 merchant_id，page/finish 不由调用方指定归属）。该通道已下线，
// 现仅保留此哨兵以维持 page/finish 归属判定的兼容逻辑（商户 / 上传密钥通道均传真实
// user，此处判定恒为「非哨兵」，仍走 merchant 过滤）。
var zeroCollectionUser = &merchantUser{}

// platformShopValid 校验店铺 ID（shops.id 或 jd_shop_id）在平台有效：存在且
// status=active、bind_status=bound。用于采集前置审核，保证「先审核店铺ID，再进行采集」。
func (a *app) platformShopValid(shopID string) bool {
	shopID = strings.TrimSpace(shopID)
	if shopID == "" || shopID == "__default__" {
		return false
	}
	var cnt int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM shops WHERE (id = ? OR jd_shop_id = ?) AND status = 'active' AND bind_status = 'bound'`, shopID, shopID).Scan(&cnt); err != nil {
		log.Printf("[collect-gate] 校验店铺有效性失败 shop=%s: %v", shopID, err)
		return false
	}
	return cnt > 0
}

// collectFlowGroup 表示一个采集流程组。
type collectFlowGroup struct {
	ID          string            `json:"id"`
	FlowCode    string            `json:"flowCode"`
	FlowName    string            `json:"flowName"`
	Description string            `json:"description"`
	Status      string            `json:"status"`
	Pages       []json.RawMessage `json:"pages"`
	Policy      *policyConfig     `json:"policy,omitempty"` // 流程级策略（登录检测/未登录处理），随流程组下发
	VersionNo   int               `json:"versionNo"`
	CreatedBy   string            `json:"createdBy"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	PublishedAt string            `json:"publishedAt"`
}

// flowPage 单个待识别页面（客户端访问其 URL，选择昨日，截图+DOM XML 交给视觉模型归类）。
// 三个可选脚本字段由服务端按页面结构定制、随已发布流程组下发给客户端：
//   - extractScript  自定义「提取 DOM XML」JS（为空则客户端用内置通用脚本 DOM_XML_EXTRACT_JS；
//     collectMode=structured 时该脚本为「自包含采集脚本」：自行完成页面交互与提取并返回最终
//     结构化结果 { summary, dataGroups }）
//   - paginateScript 自定义「翻页」JS（为空则客户端用内置通用脚本 PAGINATE_NEXT_JS）
//   - dateScript     自定义「选择昨日日期」JS（为空则客户端用内置通用脚本 select_yesterday 多策略）
//
// CollectMode 采集模式（配置驱动，采集服务不内置任何具体业务页面逻辑）：
//   - ""/"classify"（默认）：DOM XML → AI 单页归类，结果并入当日 flow_daily 日报汇总；
//   - "structured"：结构化直采。页面脚本自行完成交互与提取，直接返回最终结构化结果
//     （需含非空 dataGroups），跳过慢滚动/分页/AI 单页归类；结果不并入日报，由客户端在
//     日报汇总完成后按本页 sourceType 单独汇总入库（服务端按 sourceType 决定行业快照
//     归属与优先级），故结构化直采页必须填写 sourceType。
//     脚本中可用占位符 {{subIndustry}}（用户行业绑定的细分行业）与 {{factDate}}（本页
//     数据日），客户端以 JSON 字符串字面量替换后求值。
type flowPage struct {
	Seq            int    `json:"seq"`
	URL            string `json:"url"`
	PageType       string `json:"pageType"`                 // 可选：页面类型/业务板块（如 流量概况/交易概览），辅助提示词分类
	SourceType     string `json:"sourceType"`               // 可选：来源类型（如 flow-summary / overview）；结构化直采页必填
	CollectMode    string `json:"collectMode,omitempty"`    // 可选：采集模式 ""/"classify"（AI 归类并并入日报）/ "structured"（结构化直采，单独入库）
	ExtractScript  string `json:"extractScript,omitempty"`  // 可选：自定义 DOM 提取 JS 片段（structured 模式为自包含采集脚本）
	PaginateScript string `json:"paginateScript,omitempty"` // 可选：自定义翻页 JS 片段
	DateScript     string `json:"dateScript,omitempty"`     // 可选：自定义选择昨日日期 JS 片段
}

// pagesWrapper 用于把 pages_json 以 {"pages":[...], "policy":{...}} 形式序列化/反序列化。
type pagesWrapper struct {
	Pages  []json.RawMessage `json:"pages"`
	Policy *policyConfig     `json:"policy,omitempty"`
}

// policyConfig 流程级采集策略（纯配置驱动）：客户端据此执行登录检测与未登录处理，
// 缺省时回退客户端内置默认策略。字段由管理后台编排、随已发布流程组下发给客户端。
type policyConfig struct {
	LoginCheckJS  string          `json:"loginCheckJs,omitempty"`  // 可选：登录检测 JS，返回未登录匹配词（空串=已登录）
	OnNotLoggedIn *policyNotLogin `json:"onNotLoggedIn,omitempty"` // 可选：未登录时的处理（跳转 + 停止）
}

// policyNotLogin 未登录处理动作。
type policyNotLogin struct {
	Goto string `json:"goto,omitempty"` // 未登录时的跳转地址
	Stop bool   `json:"stop"`           // 是否停止本次采集
}

func collectFlowID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "cfg_" + hex.EncodeToString(buf), nil
}

func collectFlowRunID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "cfr_" + hex.EncodeToString(buf), nil
}

// scanCollectFlowGroup 从一行结果构造流程组对象，并把 pages_json 解析为页面数组。
func scanCollectFlowGroup(row interface {
	Scan(dest ...interface{}) error
}) (*collectFlowGroup, error) {
	var (
		f           collectFlowGroup
		pagesRaw    []byte
		versionNo   int
		createdAt   time.Time
		updatedAt   time.Time
		publishedAt sql.NullTime
	)
	if err := row.Scan(&f.ID, &f.FlowCode, &f.FlowName, &f.Description, &f.Status, &pagesRaw, &versionNo, &f.CreatedBy, &createdAt, &updatedAt, &publishedAt); err != nil {
		return nil, err
	}
	f.VersionNo = versionNo
	f.CreatedAt = createdAt.Format(time.RFC3339)
	f.UpdatedAt = updatedAt.Format(time.RFC3339)
	if publishedAt.Valid {
		f.PublishedAt = publishedAt.Time.Format(time.RFC3339)
	}
	if len(pagesRaw) > 0 {
		var w pagesWrapper
		if err := json.Unmarshal(pagesRaw, &w); err == nil {
			if w.Pages != nil {
				f.Pages = w.Pages
			}
			f.Policy = w.Policy
		}
	}
	if f.Pages == nil {
		f.Pages = []json.RawMessage{}
	}
	return &f, nil
}

func (a *app) listCollectFlowGroups(status string) ([]collectFlowGroup, error) {
	query := `SELECT id, flow_code, flow_name, description, status, pages_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_flow_groups`
	args := make([]interface{}, 0, 1)
	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]collectFlowGroup, 0)
	for rows.Next() {
		f, err := scanCollectFlowGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (a *app) getCollectFlowGroup(id string) (*collectFlowGroup, error) {
	row := a.db.QueryRow(`SELECT id, flow_code, flow_name, description, status, pages_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_flow_groups WHERE id = ?`, id)
	f, err := scanCollectFlowGroup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return f, err
}

// getPublishedCollectFlowByCode 返回指定 flow_code 下处于 published 状态的流程组；不存在返回 (nil, nil)。
func (a *app) getPublishedCollectFlowByCode(code string) (*collectFlowGroup, error) {
	row := a.db.QueryRow(`SELECT id, flow_code, flow_name, description, status, pages_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_flow_groups WHERE flow_code = ? AND status = 'published' ORDER BY version_no DESC LIMIT 1`, code)
	f, err := scanCollectFlowGroup(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return f, err
}

// saveCollectFlowGroup 新增或更新流程组。id 为空表示新增（draft）。已发布流程组被编辑后回到 draft。
func (a *app) saveCollectFlowGroup(f *collectFlowGroup) error {
	now := time.Now().UTC()
	pagesRaw, err := json.Marshal(pagesWrapper{Pages: f.Pages, Policy: f.Policy})
	if err != nil {
		return err
	}
	if f.Pages == nil && f.Policy == nil {
		pagesRaw = []byte(`{"pages":[]}`)
	}
	if f.ID == "" {
		if f.FlowCode == "" {
			return fmt.Errorf("flow_code 不能为空")
		}
		id, err := collectFlowID()
		if err != nil {
			return err
		}
		f.ID = id
		f.Status = "draft"
		f.VersionNo = 1
		_, err = a.db.Exec(`INSERT INTO collect_flow_groups
			(id, flow_code, flow_name, description, status, pages_json, version_no, created_by, created_at, updated_at, published_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,NULL)`,
			f.ID, f.FlowCode, f.FlowName, f.Description, f.Status, string(pagesRaw), f.VersionNo, f.CreatedBy, now, now)
		return err
	}
	// 更新：字段落回草稿态，已发布版本号校验在 publish 时递增
	_, err = a.db.Exec(`UPDATE collect_flow_groups
		SET flow_name=?, description=?, status='draft', pages_json=?, updated_at=?
		WHERE id=?`,
		f.FlowName, f.Description, string(pagesRaw), now, f.ID)
	return err
}

// publishCollectFlow 把流程组发布：status=published，版本号 +1。
func (a *app) publishCollectFlow(id string) error {
	now := time.Now().UTC()
	res, err := a.db.Exec(`UPDATE collect_flow_groups
		SET status='published', version_no = version_no + 1, published_at=?, updated_at=?
		WHERE id=?`, now, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("流程组不存在")
	}
	return nil
}

// ===================== 管理后台 =====================

// 采集流程组列表 / 新建（GET 查列表，POST 新建草稿）
func (a *app) handleAdminCollectFlows(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		list, err := a.listCollectFlowGroups(status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		// 列表不返回完整 pages，仅返回页面数以减少负载
		items := make([]map[string]interface{}, 0, len(list))
		for _, f := range list {
			items = append(items, map[string]interface{}{
				"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
				"description": f.Description, "status": f.Status, "versionNo": f.VersionNo,
				"pageCount": len(f.Pages), "createdAt": f.CreatedAt, "updatedAt": f.UpdatedAt,
				"publishedAt": f.PublishedAt,
			})
		}
		writeSuccess(w, map[string]interface{}{"list": items})
	case http.MethodPost:
		var req struct {
			FlowCode    string            `json:"flowCode"`
			FlowName    string            `json:"flowName"`
			Description string            `json:"description"`
			Pages       []json.RawMessage `json:"pages"`
			Policy      *policyConfig     `json:"policy,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		req.FlowCode = strings.TrimSpace(req.FlowCode)
		req.FlowName = strings.TrimSpace(req.FlowName)
		if req.FlowCode == "" || req.FlowName == "" {
			writeError(w, http.StatusBadRequest, "flowCode 与 flowName 不能为空", 40002)
			return
		}
		if err := validateFlowPages(req.Pages); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		f := &collectFlowGroup{FlowCode: req.FlowCode, FlowName: req.FlowName, Description: req.Description, Pages: req.Pages, Policy: req.Policy, CreatedBy: user.Username}
		if err := a.saveCollectFlowGroup(f); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": f.ID, "flowCode": f.FlowCode, "status": f.Status})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// validateFlowPages 校验页面 URL 列表：至少 1 页、url 非空、seq 不重复、
// collectMode 取值合法（""/"classify"/"structured"）且结构化直采页必须填写 sourceType。
func validateFlowPages(pages []json.RawMessage) error {
	if len(pages) == 0 {
		return fmt.Errorf("至少需要配置 1 个待识别页面 URL")
	}
	var seen = make(map[int]bool, len(pages))
	for i, raw := range pages {
		var p flowPage
		if err := json.Unmarshal(raw, &p); err != nil {
			return fmt.Errorf("第 %d 个页面配置解析失败: %v", i+1, err)
		}
		if strings.TrimSpace(p.URL) == "" {
			return fmt.Errorf("第 %d 个页面缺少 URL", i+1)
		}
		mode := strings.ToLower(strings.TrimSpace(p.CollectMode))
		switch mode {
		case "", "classify":
			// AI 归类并并入日报，无需额外字段
		case "structured":
			if strings.TrimSpace(p.SourceType) == "" {
				return fmt.Errorf("第 %d 个页面为结构化直采页（collectMode=structured），必须填写 sourceType", i+1)
			}
		default:
			return fmt.Errorf("第 %d 个页面 collectMode 取值非法（仅支持 classify/structured）", i+1)
		}
		seq := p.Seq
		if seq <= 0 {
			seq = i + 1
		}
		if seen[seq] {
			return fmt.Errorf("第 %d 个页面 seq 重复", i+1)
		}
		seen[seq] = true
	}
	return nil
}

// 采集流程组单个资源：GET/{id} PUT/{id} DELETE/{id} POST/{id}/publish
func (a *app) handleAdminCollectFlowRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	id := parts[len(parts)-1]

	// POST /{id}/publish
	if len(parts) >= 2 && parts[len(parts)-1] == "publish" {
		id = parts[len(parts)-2]
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
			return
		}
		if err := a.publishCollectFlow(id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		f, _ := a.getCollectFlowGroup(id)
		writeSuccess(w, map[string]interface{}{"id": id, "status": "published", "versionNo": mapFlowVersion(f)})
		return
	}

	f, err := a.getCollectFlowGroup(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if f == nil {
		writeError(w, http.StatusNotFound, "流程组不存在", 40004)
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeSuccess(w, map[string]interface{}{
			"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
			"description": f.Description, "status": f.Status, "versionNo": f.VersionNo,
			"pages": f.Pages, "policy": f.Policy, "createdAt": f.CreatedAt, "updatedAt": f.UpdatedAt,
			"publishedAt": f.PublishedAt,
		})
	case http.MethodPut:
		var req struct {
			FlowName    string            `json:"flowName"`
			Description string            `json:"description"`
			Pages       []json.RawMessage `json:"pages"`
			Policy      *policyConfig     `json:"policy,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		if strings.TrimSpace(req.FlowName) == "" {
			writeError(w, http.StatusBadRequest, "flowName 不能为空", 40002)
			return
		}
		if err := validateFlowPages(req.Pages); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		f.FlowName = req.FlowName
		f.Description = req.Description
		f.Pages = req.Pages
		f.Policy = req.Policy
		if err := a.saveCollectFlowGroup(f); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": f.ID, "status": "draft"})
	case http.MethodDelete:
		if _, err := a.db.Exec(`DELETE FROM collect_flow_groups WHERE id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func mapFlowVersion(f *collectFlowGroup) int {
	if f == nil {
		return 0
	}
	return f.VersionNo
}

// 采集流程组执行记录查询（管理后台）：GET /api/admin/collect-flow-runs[?flowCode=&status=&limit=]
func (a *app) handleAdminCollectFlowRuns(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	q := r.URL.Query()
	flowCode := strings.TrimSpace(q.Get("flowCode"))
	status := strings.TrimSpace(q.Get("status"))
	limit := 50
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	query := `SELECT id, flow_id, flow_code, flow_version, merchant_id, shop_id, fact_date, status, error_message, started_at, finished_at, updated_at
		FROM collect_flow_runs WHERE 1=1`
	args := make([]interface{}, 0, 3)
	if flowCode != "" {
		query += ` AND flow_code = ?`
		args = append(args, flowCode)
	}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY started_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	defer rows.Close()
	out := make([]map[string]interface{}, 0)
	for rows.Next() {
		var (
			rid, flowID, fcode, merchantID, shopID, factDate, rstatus, errMsg string
			flowVersion                                                       int
			startedAt, updatedAt                                              time.Time
			finishedAt                                                        sql.NullTime
		)
		if err := rows.Scan(&rid, &flowID, &fcode, &flowVersion, &merchantID, &shopID, &factDate, &rstatus, &errMsg, &startedAt, &updatedAt, &finishedAt); err != nil {
			continue
		}
		item := map[string]interface{}{
			"id": rid, "flowId": flowID, "flowCode": fcode, "flowVersion": flowVersion,
			"merchantId": merchantID, "shopId": shopID, "factDate": factDate, "status": rstatus,
			"errorMessage": errMsg, "startedAt": startedAt.Format(time.RFC3339), "updatedAt": updatedAt.Format(time.RFC3339),
		}
		if finishedAt.Valid {
			item["finishedAt"] = finishedAt.Time.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	writeSuccess(w, map[string]interface{}{"list": out})
}

// 采集流程组执行记录详情（管理后台）：GET /api/admin/collect-flow-runs/{runId}
func (a *app) handleAdminCollectFlowRunDetail(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	runID := path[strings.LastIndex(path, "/")+1:]
	var (
		rid, flowID, fcode, merchantID, shopID, factDate, rstatus, errMsg string
		flowVersion                                                       int
		pagesRaw, summaryRaw                                              []byte
		startedAt, updatedAt                                              time.Time
		finishedAt                                                        sql.NullTime
	)
	err := a.db.QueryRow(`SELECT id, flow_id, flow_code, flow_version, merchant_id, shop_id, fact_date, status, pages_result_json, summary_json, error_message, started_at, finished_at, updated_at
		FROM collect_flow_runs WHERE id = ?`, runID).
		Scan(&rid, &flowID, &fcode, &flowVersion, &merchantID, &shopID, &factDate, &rstatus, &pagesRaw, &summaryRaw, &errMsg, &startedAt, &finishedAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "执行记录不存在", 40004)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	resp := map[string]interface{}{
		"id": rid, "flowId": flowID, "flowCode": fcode, "flowVersion": flowVersion,
		"merchantId": merchantID, "shopId": shopID, "factDate": factDate, "status": rstatus,
		"errorMessage": errMsg, "startedAt": startedAt.Format(time.RFC3339), "updatedAt": updatedAt.Format(time.RFC3339),
	}
	if finishedAt.Valid {
		resp["finishedAt"] = finishedAt.Time.Format(time.RFC3339)
	}
	if len(pagesRaw) > 0 {
		var v interface{}
		if err := json.Unmarshal(pagesRaw, &v); err == nil {
			resp["pagesResult"] = v
		} else {
			resp["pagesResult"] = []interface{}{}
		}
	} else {
		resp["pagesResult"] = []interface{}{}
	}
	if len(summaryRaw) > 0 {
		var v interface{}
		if err := json.Unmarshal(summaryRaw, &v); err == nil {
			resp["summary"] = v
		} else {
			resp["summary"] = string(summaryRaw)
		}
	}
	writeSuccess(w, resp)
}

// ===================== 客户端（商户鉴权） =====================

// 拉取已发布流程组：GET /api/collect-flow/active?code=xxx
func (a *app) handleCollectFlowActive(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		// 未传 code：返回全部已发布流程组清单（供客户端下拉选择 / 运行全部）
		list, err := a.listCollectFlowGroups("")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		items := make([]map[string]interface{}, 0, len(list))
		for _, f := range list {
			if f.Status == "published" {
				items = append(items, map[string]interface{}{
					"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
					"versionNo": f.VersionNo, "pageCount": len(f.Pages),
				})
			}
		}
		writeSuccess(w, map[string]interface{}{"list": items})
		return
	}
	f, err := a.getPublishedCollectFlowByCode(code)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if f == nil {
		writeError(w, http.StatusNotFound, "未找到已发布的采集流程组: "+code, 40004)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
		"versionNo": f.VersionNo, "pages": f.Pages, "policy": f.Policy,
	})
}

// 客户端开始执行流程组：POST /api/collect-flow-runs（body {flowId,flowCode,flowVersion,shopId,factDate,trigger}）
func (a *app) handleCollectFlowRunStart(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		FlowID      string `json:"flowId"`
		FlowCode    string `json:"flowCode"`
		FlowVersion int    `json:"flowVersion"`
		ShopID      string `json:"shopId"`
		FactDate    string `json:"factDate"`
		Trigger     string `json:"trigger"` // 触发方式：daily/manual/first_login/retry（补采）
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	if req.FlowCode == "" {
		writeError(w, http.StatusBadRequest, "缺少参数 flowCode", 40002)
		return
	}
	trigger := strings.TrimSpace(req.Trigger)
	if trigger != "daily" && trigger != "manual" && trigger != "first_login" && trigger != "retry" {
		trigger = "" // 未知触发方式不落库（历史客户端不传）
	}
	// 每日采集次数上限（2026-11-04）：daily_collect_limit > 0 时校验今日已发起次数（补采 retry 不计入）。
	// 2026-11-06：定时自动采集（trigger=daily）不受此上限限制——到点必须采集一次，
	// 当日手动采集已用掉次数不影响定时采集。
	if user != zeroCollectionUser && trigger != "daily" {
		if err := a.checkDailyCollectLimit(user.ID, user.MerchantID); err != nil {
			writeError(w, http.StatusForbidden, err.Error(), 40305)
			return
		}
	}
	shopID := strings.TrimSpace(req.ShopID)
	if shopID == "" {
		shopID = user.PrimaryShopID
	}
	// 店铺ID审核（采集页面之前）：run 登记前校验店铺在平台有效（shops 存在且 active+bound），
	// 无效或未设置则阻断，避免建 run 后跑完页面才在入库环节失败。
	if strings.TrimSpace(shopID) == "" || shopID == "__default__" {
		writeError(w, http.StatusForbidden, "平台尚未设置店铺ID，请联系客服设置后再试", 40302)
		return
	}
	if !a.platformShopValid(shopID) {
		writeError(w, http.StatusForbidden, "平台绑定店铺ID未审核或无效，请联系客服核对后再采集", 40304)
		return
	}
	factDate := strings.TrimSpace(req.FactDate)
	if factDate == "" {
		factDate = cstYesterday()
	}
	if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
		writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
		return
	} else {
		factDate = t.Format("2006-01-02")
	}
	// 重复触发闸门（2026-11-12）：同一商户 + 店铺 + 流程组 + 事实日期已有「活跃」采集 run 时，
	// 直接拒绝并回传已有 runId，避免两份采集并发写同一批页面、互相覆盖数据与状态。
	// 判定以数据库状态为准（多进程 / 重启后依旧有效）；超过 collectRunHeartbeatWindow
	// 无心跳的 run 由后台巡检收口为 failed，不参与拦截。
	// 补采（trigger=retry）不建新 run 且用于修复失败页面，不受此限制。
	if trigger != "retry" {
		if activeRunID, aerr := a.findActiveCollectFlowRun(user.MerchantID, shopID, req.FlowCode, factDate); aerr != nil {
			log.Printf("[collect_flow] 重复采集检查失败：%v", aerr)
		} else if activeRunID != "" {
			writeError(w, http.StatusConflict, "该店铺的采集流程正在执行中，请等待完成后再触发（runId="+activeRunID+"）", 40901)
			return
		}
	}
	id, err := collectFlowRunID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO collect_flow_runs
		(id, flow_id, flow_code, flow_version, trigger_type, merchant_id, shop_id, fact_date, status, pages_result_json, summary_json, error_message, started_at, finished_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?, 'running',?,?,?,?,NULL,?)`,
		id, req.FlowID, req.FlowCode, req.FlowVersion, trigger, user.MerchantID, shopID, factDate,
		`[]`, "", "", now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"runId": id, "factDate": factDate})
}

// findActiveCollectFlowRun 查询同商户 + 店铺 + 流程组 + 事实日期下仍在运行的采集 run。
// 以 updated_at 作为心跳判定活跃（页面上报会刷新），超过 collectRunHeartbeatWindow
// 未更新视为僵死，避免客户端崩溃残留的 running 记录把用户一整天都拦住。
// 阈值与后台巡检（collectRunReapAfter）同源，避免闸门口径与收口口径不一致。
func (a *app) findActiveCollectFlowRun(merchantID, shopID, flowCode, factDate string) (string, error) {
	var runID string
	cutoff := time.Now().UTC().Add(-collectRunHeartbeatWindow)
	err := a.db.QueryRow(`SELECT id FROM collect_flow_runs
		WHERE merchant_id = ? AND shop_id = ? AND flow_code = ? AND fact_date = ?
		  AND status = 'running'
		  AND updated_at > ?
		ORDER BY started_at DESC LIMIT 1`, merchantID, shopID, flowCode, factDate, cutoff).Scan(&runID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return runID, nil
}

// cstDayRangeUTC 返回「今天（北京时间）」起止时刻的 UTC 值（collect_flow_runs.started_at 以 UTC 落库）
func cstDayRangeUTC() (time.Time, time.Time) {
	loc := time.FixedZone("CST", 8*60*60)
	nowCST := time.Now().In(loc)
	start := time.Date(nowCST.Year(), nowCST.Month(), nowCST.Day(), 0, 0, 0, 0, loc)
	return start.UTC(), start.Add(24 * time.Hour).UTC()
}

// dailyCollectCount 统计商户今日已发起且未失败的采集 run 数（补采 retry 不计入每日口径）
func (a *app) dailyCollectCount(merchantID string) int {
	if merchantID == "" {
		return 0
	}
	start, end := cstDayRangeUTC()
	var n int
	_ = a.db.QueryRow(`SELECT COUNT(*) FROM collect_flow_runs
		WHERE merchant_id = ? AND status IN ('running','success')
		AND COALESCE(trigger_type,'') <> 'retry'
		AND started_at >= ? AND started_at < ?`, merchantID, start, end).Scan(&n)
	return n
}

// checkDailyCollectLimit 每日采集次数上限校验（2026-11-04）：
// daily_collect_limit=0 不限；unlimited_collect=1 视为不限；超限返回错误信息
func (a *app) checkDailyCollectLimit(userID, merchantID string) error {
	if userID == "" || merchantID == "" {
		return nil
	}
	var limit, unlimited int
	if err := a.db.QueryRow(`SELECT COALESCE(daily_collect_limit, 0), COALESCE(unlimited_collect, 0)
		FROM merchant_users WHERE id = ?`, userID).Scan(&limit, &unlimited); err != nil || limit <= 0 || unlimited == 1 {
		return nil
	}
	if a.dailyCollectCount(merchantID) >= limit {
		return fmt.Errorf("今日采集次数已达上限（%d 次/日），请联系客服调整或明日再试", limit)
	}
	return nil
}

// 客户端定时采集排期（2026-11-04）：采集时刻与每日次数从平台读取，客户端不再硬编码
// GET /api/collect-schedule → { time, hour, minute, dailyLimit, collectedToday, allowed }
func (a *app) handleCollectSchedule(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var assignTime, prefTime string
	var dailyLimit, unlimited int
	if err := a.db.QueryRow(`SELECT COALESCE(collect_auto_assign_time,''), COALESCE(collect_auto_pref_time,''),
		COALESCE(daily_collect_limit,0), COALESCE(unlimited_collect,0)
		FROM merchant_users WHERE id = ?`, user.ID).
		Scan(&assignTime, &prefTime, &dailyLimit, &unlimited); err != nil {
		// 读取失败按默认排期返回，不阻断定时任务
		dailyLimit, unlimited = 0, 0
	}
	timeStr := strings.TrimSpace(assignTime)
	if timeStr == "" {
		timeStr = strings.TrimSpace(prefTime)
	}
	hour, minute := 10, 0
	if t, err := time.Parse("15:04", timeStr); err == nil {
		hour, minute = t.Hour(), t.Minute()
	} else {
		timeStr = "10:00"
	}
	collected := a.dailyCollectCount(user.MerchantID)
	effectiveLimit := dailyLimit
	if unlimited == 1 {
		effectiveLimit = 0
	}
	allowed := effectiveLimit == 0 || collected < effectiveLimit
	writeSuccess(w, map[string]interface{}{
		"time":           timeStr,
		"hour":           hour,
		"minute":         minute,
		"dailyLimit":     effectiveLimit,
		"collectedToday": collected,
		"allowed":        allowed,
	})
}

// 客户端上报单页结果：POST /api/collect-flow-runs/{runId}/page（body {seq,url,pageType,status,output,error}）
func (a *app) handleCollectFlowRunPage(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	runID := parts[len(parts)-2]

	var page map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&page); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	if page["seq"] == nil && page["url"] == nil {
		writeError(w, http.StatusBadRequest, "缺少参数 seq 或 url", 40002)
		return
	}

	// 追加或更新页面结果
	// 归属规则：上传密钥通道（X-Upload-Key 鉴权，哨兵零值 user）以 run 记录自身归属为准——
	// start 时已按目标商户登记 merchant_id，page/finish 不由调用方指定归属；
	// 商户直连通道保持 merchant 过滤（跨用户隔离：禁止操作他人 run）。
	var merchantID, shopID, factDate, flowCode string
	var cur []byte
	pageQuery := `SELECT merchant_id, shop_id, fact_date, flow_code, pages_result_json
		FROM collect_flow_runs WHERE id = ?`
	pageArgs := []interface{}{runID}
	if user != zeroCollectionUser {
		pageQuery += ` AND merchant_id = ?`
		pageArgs = append(pageArgs, user.MerchantID)
	}
	err := a.db.QueryRow(pageQuery, pageArgs...).Scan(&merchantID, &shopID, &factDate, &flowCode, &cur)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "执行记录不存在", 40004)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	var list []map[string]interface{}
	if len(cur) > 0 {
		_ = json.Unmarshal(cur, &list)
	}
	if list == nil {
		list = []map[string]interface{}{}
	}
	// 若已存在同 seq 或同 url 页面则原位替换，否则追加
	replaced := false
	match := func(idx int) bool {
		it := list[idx]
		if s, _ := it["seq"].(float64); s == numOrZero(page["seq"]) {
			return true
		}
		if u, _ := it["url"].(string); u != "" && u == strOrEmpty(page["url"]) {
			return true
		}
		return false
	}
	for i := range list {
		if match(i) {
			list[i] = page
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, page)
	}
	raw, _ := json.Marshal(list)
	now := time.Now().UTC()
	_, err = a.db.Exec(`UPDATE collect_flow_runs SET pages_result_json=?, updated_at=? WHERE id=?`, string(raw), now, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}

	// 页级落库（Phase 2 补采台账）：单页结果同步 UPSERT collect_page_runs，
	// 失败页累计 retry_count，供 retry-pending 拉取补采候选。落库失败仅记日志。
	pageURL := strOrEmpty(page["url"])
	pageType := strOrEmpty(page["pageType"])
	pageStatus := strOrEmpty(page["status"])
	pageErr := strOrEmpty(page["error"])
	pageSeq := 0
	if f, ok := page["seq"].(float64); ok {
		pageSeq = int(f)
	}
	if isLedgerPage(pageURL, pageType) {
		a.upsertCollectPageRun(merchantID, shopID, factDate, flowCode, runID, pageSeq, pageURL, pageType, pageStatus, pageErr)
	}

	writeSuccess(w, map[string]interface{}{"ok": true})
}

func strOrEmpty(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

// 客户端上报流程执行完成：POST /api/collect-flow-runs/{runId}/finish（body {status, summary, pagesCount, stored, error}）
func (a *app) handleCollectFlowRunFinish(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	runID := parts[len(parts)-2]

	var req struct {
		Status     string      `json:"status"`
		Error      string      `json:"error"`
		Summary    interface{} `json:"summary"`
		PagesCount int         `json:"pagesCount"`
		Stored     interface{} `json:"stored"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	status := req.Status
	if status != "success" && status != "failed" {
		status = "failed"
	}
	now := time.Now().UTC()
	var summaryJSON []byte
	if req.Summary != nil {
		summaryJSON, _ = json.Marshal(req.Summary)
	}
	// 归属规则与 handleCollectFlowRunPage 一致：上传密钥通道按 runID 结束（归属取 run 记录），
	// 商户直连通道带 merchant 过滤。
	finishQuery := `UPDATE collect_flow_runs
		SET status=?, summary_json=?, error_message=?, finished_at=?, updated_at=? WHERE id=?`
	finishArgs := []interface{}{status, string(summaryJSON), req.Error, now, now, runID}
	if user != zeroCollectionUser {
		finishQuery += ` AND merchant_id=?`
		finishArgs = append(finishArgs, user.MerchantID)
	}
	res, err := a.db.Exec(finishQuery, finishArgs...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "执行记录不存在", 40004)
		return
	}
	// 中断自愈（Phase 2 补采）：以 failed 结束的运行，把「流程组期望但从未上报结果」
	// 的页面补记为台账失败行（如未登录终止、崩溃退出），使其进入补采候选。
	if status == "failed" {
		a.backfillMissingPagesForRun(runID)
	}
	writeSuccess(w, map[string]interface{}{"ok": true, "status": status})
}

// 客户端上报接口分发：POST /api/collect-flow-runs/{runId}/{page|finish}
func (a *app) handleCollectFlowRunRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimSuffix(r.URL.Path, "/")
	seg := trimmed[strings.LastIndex(trimmed, "/")+1:]
	switch seg {
	case "page":
		a.handleCollectFlowRunPage(w, r, user)
	case "finish":
		a.handleCollectFlowRunFinish(w, r, user)
	case "failure":
		a.handleCollectFlowRunFailure(w, r, user)
	default:
		writeError(w, http.StatusNotFound, "未知的操作，仅支持 /page、/finish 与 /failure", 40004)
	}
}

// cstYesterday 返回昨日日期（东八区，YYYY-MM-DD）。用于用户「采集昨日完整数据」的口径。
func cstYesterday() string {
	return cstNow().AddDate(0, 0, -1).Format("2006-01-02")
}

// ===================== 客户端（商户通道）采集组管理 =====================
// Windows 桌面端「采集流程编辑器」直接管理平台采集流程组（与 admin 通道同一张
// collect_flow_groups 表、同一套读写逻辑）。动作式路由，与客户端 get_json/post_json
// 助手对齐：
//   GET  /api/collect-flow/groups          列表（全状态，含 pageCount，不含 pages 明细）
//   GET  /api/collect-flow/groups/detail   单组完整内容（含 pages/policy，?id=）
//   POST /api/collect-flow/groups/create   新建草稿组 {flowName, description, pages?}（flowCode 缺省自动生成）
//   POST /api/collect-flow/groups/update   保存组 {id, flowName, description, pages}（改名/改页面统一入口，保存后回草稿）
//   POST /api/collect-flow/groups/copy     复制组 {id, flowName?} → 新草稿组（复制 pages/policy）
//   POST /api/collect-flow/groups/delete   删除组 {id}

// clientFlowCode 客户端建组时 flowCode 缺省自动生成（与 cfg_ 前缀区分开）
func clientFlowCode() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "cf_" + hex.EncodeToString(buf), nil
}

// validateClientFlowPages 与 validateFlowPages 同口径，但允许空页面列表
// （编辑器允许「先建组、后补 URL」，保存空组不报错）。
func validateClientFlowPages(pages []json.RawMessage) error {
	if len(pages) == 0 {
		return nil
	}
	return validateFlowPages(pages)
}

// 客户端采集组列表：GET /api/collect-flow/groups
func (a *app) handleCollectFlowGroups(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	list, err := a.listCollectFlowGroups("")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	items := make([]map[string]interface{}, 0, len(list))
	for _, f := range list {
		items = append(items, map[string]interface{}{
			"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
			"description": f.Description, "status": f.Status, "versionNo": f.VersionNo,
			"pageCount": len(f.Pages), "createdAt": f.CreatedAt, "updatedAt": f.UpdatedAt,
			"publishedAt": f.PublishedAt,
		})
	}
	writeSuccess(w, map[string]interface{}{"list": items})
}

// 客户端采集组操作分发：/api/collect-flow/groups/{detail|create|update|copy|delete}
func (a *app) handleCollectFlowGroupRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	sub := strings.Trim(strings.TrimPrefix(strings.TrimSuffix(r.URL.Path, "/"), "/api/collect-flow/groups/"), "/")
	switch sub {
	case "detail":
		a.handleClientGroupDetail(w, r, user)
	case "create":
		a.handleClientGroupCreate(w, r, user)
	case "update":
		a.handleClientGroupUpdate(w, r, user)
	case "copy":
		a.handleClientGroupCopy(w, r, user)
	case "delete":
		a.handleClientGroupDelete(w, r, user)
	default:
		writeError(w, http.StatusNotFound, "未知的操作，仅支持 detail/create/update/copy/delete", 40004)
	}
}

// 单组完整内容：GET /api/collect-flow/groups/detail?id=
func (a *app) handleClientGroupDetail(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id 不能为空", 40002)
		return
	}
	f, err := a.getCollectFlowGroup(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if f == nil {
		writeError(w, http.StatusNotFound, "流程组不存在", 40004)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName,
		"description": f.Description, "status": f.Status, "versionNo": f.VersionNo,
		"pages": f.Pages, "policy": f.Policy, "createdAt": f.CreatedAt, "updatedAt": f.UpdatedAt,
		"publishedAt": f.PublishedAt,
	})
}

// 新建草稿组：POST /api/collect-flow/groups/create
func (a *app) handleClientGroupCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		FlowName    string            `json:"flowName"`
		Description string            `json:"description"`
		Pages       []json.RawMessage `json:"pages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.FlowName = strings.TrimSpace(req.FlowName)
	if req.FlowName == "" {
		writeError(w, http.StatusBadRequest, "flowName 不能为空", 40002)
		return
	}
	if err := validateClientFlowPages(req.Pages); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	code, err := clientFlowCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	f := &collectFlowGroup{FlowCode: code, FlowName: req.FlowName, Description: req.Description, Pages: req.Pages, CreatedBy: user.Username}
	if err := a.saveCollectFlowGroup(f); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName, "status": f.Status})
}

// 保存组（改名/改备注/改页面统一入口）：POST /api/collect-flow/groups/update
func (a *app) handleClientGroupUpdate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ID          string            `json:"id"`
		FlowName    string            `json:"flowName"`
		Description string            `json:"description"`
		Pages       []json.RawMessage `json:"pages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.FlowName = strings.TrimSpace(req.FlowName)
	if req.ID == "" || req.FlowName == "" {
		writeError(w, http.StatusBadRequest, "id 与 flowName 不能为空", 40002)
		return
	}
	if err := validateClientFlowPages(req.Pages); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	f, err := a.getCollectFlowGroup(req.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if f == nil {
		writeError(w, http.StatusNotFound, "流程组不存在", 40004)
		return
	}
	f.FlowName = req.FlowName
	f.Description = req.Description
	f.Pages = req.Pages
	if err := a.saveCollectFlowGroup(f); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"id": f.ID, "status": "draft"})
}

// 复制组：POST /api/collect-flow/groups/copy {id, flowName?}
func (a *app) handleClientGroupCopy(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ID       string `json:"id"`
		FlowName string `json:"flowName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, "id 不能为空", 40002)
		return
	}
	src, err := a.getCollectFlowGroup(req.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if src == nil {
		writeError(w, http.StatusNotFound, "流程组不存在", 40004)
		return
	}
	code, err := clientFlowCode()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	name := strings.TrimSpace(req.FlowName)
	if name == "" {
		name = src.FlowName + " 副本"
	}
	f := &collectFlowGroup{
		FlowCode:    code,
		FlowName:    name,
		Description: src.Description,
		Pages:       src.Pages,
		Policy:      src.Policy,
		CreatedBy:   user.Username,
	}
	if err := a.saveCollectFlowGroup(f); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"id": f.ID, "flowCode": f.FlowCode, "flowName": f.FlowName, "status": f.Status})
}

// 删除组：POST /api/collect-flow/groups/delete {id}
func (a *app) handleClientGroupDelete(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, "id 不能为空", 40002)
		return
	}
	res, err := a.db.Exec(`DELETE FROM collect_flow_groups WHERE id = ?`, req.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "流程组不存在", 40004)
		return
	}
	writeSuccess(w, map[string]interface{}{"id": req.ID, "deleted": true})
}
