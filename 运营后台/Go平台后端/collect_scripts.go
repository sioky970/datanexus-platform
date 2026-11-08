package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// =====================================================================
// 采集脚本（Collect Scripts）
// ---------------------------------------------------------------------
// 客户端（Windows 桌面端）的实际采集流程由管理后台在本模块动态编排：
//   - 管理员通过后端维护「采集脚本」（有序 CDP 步骤数组），存入 collect_scripts 表。
//   - 脚本状态流转：draft（草稿）→ published（已发布）；客户端只执行 published 脚本。
//   - 客户端按脚本拉取的 steps 顺序在本地内置浏览器逐步骤执行，并实时上报
//     每个步骤的状态与结果到 collect_script_runs，供管理后台查看与排障。
//
// 步骤结构（steps_json 内容）：{ "steps": [ {seq,action,name,args,outputKey,retryCount,onError} ] }
//   - action：客户端内置可执行的动作原语（navigate/click/input/wait/extract/screenshot/
//     download/collect_data/collect_shop_data/collect_products/collect_product_analytics/
//     parse_excel/evaluate_js/upload/emit）。
//   - onError："fail"（失败即中止整段脚本，默认）或 "continue"（忽略该步骤继续执行）。
// =====================================================================

// collectScript 表示一个采集脚本。
type collectScript struct {
	ID          string            `json:"id"`
	ScriptCode  string            `json:"scriptCode"`
	ScriptName  string            `json:"scriptName"`
	Description string            `json:"description"`
	Status      string            `json:"status"`
	Steps       []json.RawMessage `json:"steps"`
	VersionNo   int               `json:"versionNo"`
	CreatedBy   string            `json:"createdBy"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	PublishedAt string            `json:"publishedAt"`
}

// stepsWrapper 用于把 steps_json 以 {"steps":[...]} 形式序列化/反序列化。
type stepsWrapper struct {
	Steps []json.RawMessage `json:"steps"`
}

func collectScriptID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "cs_" + hex.EncodeToString(buf), nil
}

func collectScriptRunID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "csr_" + hex.EncodeToString(buf), nil
}

// scanCollectScript 从一行结果构造脚本对象，并把 steps_json 解析为步骤数组。
func scanCollectScript(row interface {
	Scan(dest ...interface{}) error
}) (*collectScript, error) {
	var (
		s           collectScript
		stepsRaw    []byte
		versionNo   int
		createdAt   time.Time
		updatedAt   time.Time
		publishedAt sql.NullTime
	)
	if err := row.Scan(&s.ID, &s.ScriptCode, &s.ScriptName, &s.Description, &s.Status, &stepsRaw, &versionNo, &s.CreatedBy, &createdAt, &updatedAt, &publishedAt); err != nil {
		return nil, err
	}
	s.VersionNo = versionNo
	s.CreatedAt = createdAt.Format(time.RFC3339)
	s.UpdatedAt = updatedAt.Format(time.RFC3339)
	if publishedAt.Valid {
		s.PublishedAt = publishedAt.Time.Format(time.RFC3339)
	}
	if len(stepsRaw) > 0 {
		var w stepsWrapper
		if err := json.Unmarshal(stepsRaw, &w); err == nil && w.Steps != nil {
			s.Steps = w.Steps
		}
	}
	if s.Steps == nil {
		s.Steps = []json.RawMessage{}
	}
	return &s, nil
}

func (a *app) listCollectScripts(status string) ([]collectScript, error) {
	query := `SELECT id, script_code, script_name, description, status, steps_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_scripts`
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

	out := make([]collectScript, 0)
	for rows.Next() {
		s, err := scanCollectScript(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (a *app) getCollectScript(id string) (*collectScript, error) {
	row := a.db.QueryRow(`SELECT id, script_code, script_name, description, status, steps_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_scripts WHERE id = ?`, id)
	s, err := scanCollectScript(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// getPublishedCollectScriptByCode 返回指定 script_code 下处于 published 状态的脚本；不存在返回 (nil, nil)。
func (a *app) getPublishedCollectScriptByCode(code string) (*collectScript, error) {
	row := a.db.QueryRow(`SELECT id, script_code, script_name, description, status, steps_json, version_no, created_by, created_at, updated_at, published_at
		FROM collect_scripts WHERE script_code = ? AND status = 'published' ORDER BY version_no DESC LIMIT 1`, code)
	s, err := scanCollectScript(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// saveCollectScript 新增或更新脚本。id 为空表示新增（draft）。已发布脚本被编辑后回到 draft。
func (a *app) saveCollectScript(s *collectScript) error {
	now := time.Now().UTC()
	stepsRaw, err := json.Marshal(stepsWrapper{Steps: s.Steps})
	if err != nil {
		return err
	}
	if s.Steps == nil {
		stepsRaw = []byte(`{"steps":[]}`)
	}
	if s.ID == "" {
		if s.ScriptCode == "" {
			return fmt.Errorf("script_code 不能为空")
		}
		id, err := collectScriptID()
		if err != nil {
			return err
		}
		s.ID = id
		s.Status = "draft"
		s.VersionNo = 1
		_, err = a.db.Exec(`INSERT INTO collect_scripts
			(id, script_code, script_name, description, status, steps_json, version_no, created_by, created_at, updated_at, published_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,NULL)`,
			s.ID, s.ScriptCode, s.ScriptName, s.Description, s.Status, string(stepsRaw), s.VersionNo, s.CreatedBy, now, now)
		return err
	}
	// 更新：字段落回草稿态，已发布版本号校验在 publish 时递增
	_, err = a.db.Exec(`UPDATE collect_scripts
		SET script_name=?, description=?, status='draft', steps_json=?, updated_at=?
		WHERE id=?`,
		s.ScriptName, s.Description, string(stepsRaw), now, s.ID)
	return err
}

// publishCollectScript 把脚本发布：status=published，版本号 +1。
func (a *app) publishCollectScript(id string) error {
	now := time.Now().UTC()
	res, err := a.db.Exec(`UPDATE collect_scripts
		SET status='published', version_no = version_no + 1, published_at=?, updated_at=?
		WHERE id=?`, now, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("脚本不存在")
	}
	return nil
}

// ===================== 管理后台 =====================

// 采集脚本列表 / 新建（GET 查列表，POST 新建草稿）
func (a *app) handleAdminCollectScripts(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		list, err := a.listCollectScripts(status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		// 列表不返回完整 steps，仅返回步骤数以减少负载
		items := make([]map[string]interface{}, 0, len(list))
		for _, s := range list {
			items = append(items, map[string]interface{}{
				"id": s.ID, "scriptCode": s.ScriptCode, "scriptName": s.ScriptName,
				"description": s.Description, "status": s.Status, "versionNo": s.VersionNo,
				"stepCount": len(s.Steps), "createdAt": s.CreatedAt, "updatedAt": s.UpdatedAt,
				"publishedAt": s.PublishedAt,
			})
		}
		writeSuccess(w, map[string]interface{}{"list": items})
	case http.MethodPost:
		var req struct {
			ScriptCode  string            `json:"scriptCode"`
			ScriptName  string            `json:"scriptName"`
			Description string            `json:"description"`
			Steps       []json.RawMessage `json:"steps"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		req.ScriptCode = strings.TrimSpace(req.ScriptCode)
		req.ScriptName = strings.TrimSpace(req.ScriptName)
		if req.ScriptCode == "" || req.ScriptName == "" {
			writeError(w, http.StatusBadRequest, "scriptCode 与 scriptName 不能为空", 40002)
			return
		}
		s := &collectScript{ScriptCode: req.ScriptCode, ScriptName: req.ScriptName, Description: req.Description, Steps: req.Steps, CreatedBy: user.Username}
		if err := a.saveCollectScript(s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": s.ID, "scriptCode": s.ScriptCode, "status": s.Status})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// 采集脚本单个资源：GET/{id} PUT/{id} DELETE/{id} POST/{id}/publish
func (a *app) handleAdminCollectScriptRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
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
		if err := a.publishCollectScript(id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		s, _ := a.getCollectScript(id)
		writeSuccess(w, map[string]interface{}{"id": id, "status": "published", "versionNo": mapVersion(s)})
		return
	}

	s, err := a.getCollectScript(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if s == nil {
		writeError(w, http.StatusNotFound, "脚本不存在", 40004)
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeSuccess(w, map[string]interface{}{
			"id": s.ID, "scriptCode": s.ScriptCode, "scriptName": s.ScriptName,
			"description": s.Description, "status": s.Status, "versionNo": s.VersionNo,
			"steps": s.Steps, "createdAt": s.CreatedAt, "updatedAt": s.UpdatedAt,
			"publishedAt": s.PublishedAt,
		})
	case http.MethodPut:
		var req struct {
			ScriptName  string            `json:"scriptName"`
			Description string            `json:"description"`
			Steps       []json.RawMessage `json:"steps"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
			return
		}
		s.ScriptName = req.ScriptName
		s.Description = req.Description
		s.Steps = req.Steps
		if err := a.saveCollectScript(s); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": s.ID, "status": "draft"})
	case http.MethodDelete:
		if _, err := a.db.Exec(`DELETE FROM collect_scripts WHERE id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func mapVersion(s *collectScript) int {
	if s == nil {
		return 0
	}
	return s.VersionNo
}

// 采集执行记录查询（管理后台）：GET /api/admin/collect-script-runs[?scriptCode=&limit=&status=]
func (a *app) handleAdminCollectScriptRuns(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	q := r.URL.Query()
	scriptCode := strings.TrimSpace(q.Get("scriptCode"))
	status := strings.TrimSpace(q.Get("status"))
	limit := 50
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	query := `SELECT id, script_id, script_code, script_version, merchant_id, shop_id, status, error_message, started_at, finished_at, updated_at
		FROM collect_script_runs WHERE 1=1`
	args := make([]interface{}, 0, 3)
	if scriptCode != "" {
		query += ` AND script_code = ?`
		args = append(args, scriptCode)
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
			rid, scriptID, rcode, merchantID, shopID, rstatus, errMsg string
			scriptVersion                                             int
			startedAt, updatedAt                                      time.Time
			finishedAt                                                sql.NullTime
		)
		if err := rows.Scan(&rid, &scriptID, &rcode, &scriptVersion, &merchantID, &shopID, &rstatus, &errMsg, &startedAt, &updatedAt, &finishedAt); err != nil {
			continue
		}
		item := map[string]interface{}{
			"id": rid, "scriptId": scriptID, "scriptCode": rcode, "scriptVersion": scriptVersion,
			"merchantId": merchantID, "shopId": shopID, "status": rstatus,
			"errorMessage": errMsg, "startedAt": startedAt.Format(time.RFC3339), "updatedAt": updatedAt.Format(time.RFC3339),
		}
		if finishedAt.Valid {
			item["finishedAt"] = finishedAt.Time.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	writeSuccess(w, map[string]interface{}{"list": out})
}

// 采集执行记录详情（管理后台）：GET /api/admin/collect-script-runs/{runId}
func (a *app) handleAdminCollectScriptRunDetail(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	runID := path[strings.LastIndex(path, "/")+1:]
	var (
		rid, scriptID, rcode, merchantID, shopID, rstatus, errMsg string
		scriptVersion                                             int
		stepsRaw                                                  []byte
		startedAt, updatedAt                                      time.Time
		finishedAt                                                sql.NullTime
	)
	err := a.db.QueryRow(`SELECT id, script_id, script_code, script_version, merchant_id, shop_id, status, steps_result_json, error_message, started_at, finished_at, updated_at
		FROM collect_script_runs WHERE id = ?`, runID).
		Scan(&rid, &scriptID, &rcode, &scriptVersion, &merchantID, &shopID, &rstatus, &stepsRaw, &errMsg, &startedAt, &finishedAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "执行记录不存在", 40004)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	resp := map[string]interface{}{
		"id": rid, "scriptId": scriptID, "scriptCode": rcode, "scriptVersion": scriptVersion,
		"merchantId": merchantID, "shopId": shopID, "status": rstatus,
		"errorMessage": errMsg, "startedAt": startedAt.Format(time.RFC3339), "updatedAt": updatedAt.Format(time.RFC3339),
	}
	if finishedAt.Valid {
		resp["finishedAt"] = finishedAt.Time.Format(time.RFC3339)
	}
	var stepsResult []json.RawMessage
	if len(stepsRaw) > 0 {
		_ = json.Unmarshal(stepsRaw, &stepsResult)
	}
	if stepsResult == nil {
		stepsResult = []json.RawMessage{}
	}
	resp["stepsResult"] = stepsResult
	writeSuccess(w, resp)
}

// ===================== 客户端（商户鉴权） =====================

// 拉取已发布脚本：GET /api/collect-script/active?code=xxx
func (a *app) handleCollectScriptActive(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		// 未传 code：返回全部已发布脚本清单（供客户端下拉选择 / 运行全部）
		list, err := a.listCollectScripts("")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50000)
			return
		}
		items := make([]map[string]interface{}, 0, len(list))
		for _, s := range list {
			if s.Status == "published" {
				items = append(items, map[string]interface{}{
					"id": s.ID, "scriptCode": s.ScriptCode, "scriptName": s.ScriptName,
					"versionNo": s.VersionNo, "stepCount": len(s.Steps),
				})
			}
		}
		writeSuccess(w, map[string]interface{}{"list": items})
		return
	}
	s, err := a.getPublishedCollectScriptByCode(code)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if s == nil {
		writeError(w, http.StatusNotFound, "未找到已发布的采集脚本: "+code, 40004)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"id": s.ID, "scriptCode": s.ScriptCode, "scriptName": s.ScriptName,
		"versionNo": s.VersionNo, "steps": s.Steps,
	})
}

// 客户端开始执行脚本：POST /api/collect-script-runs（body {scriptId,scriptCode,scriptVersion,shopId}）
func (a *app) handleCollectScriptRunStart(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req struct {
		ScriptID      string `json:"scriptId"`
		ScriptCode    string `json:"scriptCode"`
		ScriptVersion int    `json:"scriptVersion"`
		ShopID        string `json:"shopId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}
	if req.ScriptCode == "" {
		writeError(w, http.StatusBadRequest, "缺少参数 scriptCode", 40002)
		return
	}
	id, err := collectScriptRunID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO collect_script_runs
		(id, script_id, script_code, script_version, merchant_id, shop_id, status, steps_result_json, error_message, started_at, finished_at, updated_at)
		VALUES (?,?,?,?,?,?,'running',?,?,?,NULL,?)`,
		id, req.ScriptID, req.ScriptCode, req.ScriptVersion, user.MerchantID, req.ShopID,
		`[]`, "", now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"runId": id})
}

// 客户端上报单步结果：POST /api/collect-script-runs/{runId}/step（body {seq,action,name,status,output,error,latencyMs}）
func (a *app) handleCollectScriptRunStep(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	runID := parts[len(parts)-2]

	var step map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&step); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}

	// 追加或更新步骤结果
	var cur []byte
	err := a.db.QueryRow(`SELECT steps_result_json FROM collect_script_runs WHERE id = ?`, runID).Scan(&cur)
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
	// 若已存在同 seq 步骤则原位替换，否则追加
	replaced := false
	for i, it := range list {
		if seq, _ := it["seq"].(float64); seq == numOrZero(step["seq"]) {
			list[i] = step
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, step)
	}
	raw, _ := json.Marshal(list)
	now := time.Now().UTC()
	_, err = a.db.Exec(`UPDATE collect_script_runs SET steps_result_json=?, updated_at=? WHERE id=?`, string(raw), now, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"ok": true})
}

func numOrZero(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	}
	return 0
}

// 客户端上报执行记录：POST /api/collect-script-runs/{runId}/finish（body {status, error}）
func (a *app) handleCollectScriptStepFinishRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	trimmed := strings.TrimSuffix(r.URL.Path, "/")
	seg := trimmed[strings.LastIndex(trimmed, "/")+1:]
	switch seg {
	case "step":
		a.handleCollectScriptRunStep(w, r, user)
	case "finish":
		a.handleCollectScriptRunFinish(w, r, user)
	default:
		writeError(w, http.StatusNotFound, "未知的操作，仅支持 /step 与 /finish", 40004)
	}
}

// 客户端上报脚本执行完成：POST /api/collect-script-runs/{runId}/finish（body {status, error}）
func (a *app) handleCollectScriptRunFinish(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	runID := parts[len(parts)-2]

	var req struct {
		Status string `json:"status"`
		Error  string `json:"error"`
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
	res, err := a.db.Exec(`UPDATE collect_script_runs
		SET status=?, error_message=?, finished_at=?, updated_at=? WHERE id=?`,
		status, req.Error, now, now, runID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50000)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "执行记录不存在", 40004)
		return
	}
	writeSuccess(w, map[string]interface{}{"ok": true, "status": status})
}