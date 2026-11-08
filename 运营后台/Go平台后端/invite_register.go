// =====================================================================
// invite_register.go 一次性邀请注册 + 法律文件管理
// ---------------------------------------------------------------------
// 业务：管理员在管理后台生成一次性邀请链接给客户 → 客户打开 /invite/<token>
// 自注册一个账号 → 注册成功后链接作废。每个链接仅能注册一个用户。
// 同时提供「注册协议 / 免责声明」法律文件的管理（注册页需勾选后才可提交）。
//
// 公开接口（免鉴权）：
//   GET  /api/invite/agreements      拉取已发布的法律文件（协议/免责声明）
//   GET  /api/invite/<token>         校验邀请链接是否有效
//   POST /api/invite/register        提交注册（事务内占用链接 + 建用户/商户/店铺）
//
// 管理端接口（merchant.manage）：
//   /api/admin/invite-codes          邀请链接列表 / 生成
//   /api/admin/invite-codes/{id}     作废 / 修改备注 / 删除
//   /api/admin/legal-documents       法律文件列表 / 新增
//   /api/admin/legal-documents/{id}  编辑 / 删除
// =====================================================================
package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// seedLegalDocuments 首次创建时写入占位「注册协议」「免责声明」，管理员可在管理后台编辑。
// 依赖 legal_documents.code 唯一，用 INSERT IGNORE 保证幂等。
func seedLegalDocuments(db *sql.DB) error {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	docs := []struct {
		code    string
		title   string
		content string
	}{
		{
			code:    "register_agreement",
			title:   "注册协议",
			content: "感谢您使用京策云图（DataNexus）平台。\n在注册并开始使用本平台服务前，请您务必审慎阅读、充分理解本《注册协议》及《免责声明》。\n\n一、账号注册\n1. 每个商户（商家/用户）仅保留一个登录账号，平台不提供子账号、成员账号及多账号协作。\n2. 您应保证所填写的信息真实、准确、完整，并对其合法性负责。\n3. 账号仅限本人使用，不得转让、出借或出售。\n\n二、用户行为规范\n1. 您应合规使用平台提供的各项功能，不得利用平台从事违法违规活动。\n2. 您应对账号下的所有行为负责，妥善保管账号与密码。\n\n三、服务变更与终止\n平台有权根据业务需要调整、暂停或终止部分或全部服务，相关变更将依法依约及时告知。\n\n（本文件为占位内容，正式内容由管理员在法律文件管理中维护）",
		},
		{
			code:    "disclaimer",
			title:   "免责声明",
			content: "京策云图（DataNexus）平台为商家提供数据采集与分析等辅助功能，特此声明：\n\n1. 平台生成的分析结果、经营建议与预测仅供参考，不构成任何投资、经营或决策的直接依据。\n2. 平台数据来自用户自行上传、采集及第三方公开信息，平台不对数据的真实性、完整性作任何保证。\n3. 因使用本平台服务而引致的任何直接或间接损失，在法律允许的最大范围内，平台不承担责任。\n4. 请用户结合自身经营实际情况审慎决策，并遵守所在平台及法律法规的相关要求。\n\n（本文件为占位内容，正式内容由管理员在法律文件管理中维护）",
		},
		{
			// 数据共享协议书：用户扫码登录京东商家后台后，确认将其店铺绑定为平台数据源时签署
			// （采集授权凭据）。用户侧登录页「确认绑定数据源」弹窗展示本文并勾选确认。
			code:    "data_sharing_agreement",
			title:   "数据共享协议书",
			content: "为向您提供店铺经营数据分析服务，您需要授权本平台访问您在京东商家后台的店铺数据。请您在确认绑定数据源前，仔细阅读并同意本《数据共享协议书》：\n\n一、授权范围\n1. 您授权本平台通过服务器端无头浏览器，使用您在本平台扫码登录的京东商家后台账号，访问并采集您名下该店铺的经营数据（包括但不限于经营概览、交易、商品、流量、关键词、行业榜单等页面数据）。\n2. 上述授权仅限采集与展示您本人店铺的经营数据，用于生成您账号下的分析报告与经营建议。\n\n二、数据使用与隔离\n1. 采集所得数据仅归入您本人的平台账号，用于您本人的数据分析；平台不会将您的店铺数据与其他用户的行业级数据混同，也不会向其他商家披露您的店铺明细数据。\n2. 平台不代您执行任何店铺经营操作，不进行改价、评价管理等操作。\n\n三、账号与登录态\n1. 登录态仅保存在本平台服务器为您的账号单独隔离的浏览器环境中，用于维持数据采集。\n2. 您可在用户端随时解除绑定；解除后平台将停止对该店铺的采集（已生成的历史数据仍保留在您的账号内）。\n\n四、授权确认\n1. 您确认对该店铺拥有合法的经营管理权限，并有权授权本平台采集上述数据。\n2. 若您需要更换绑定的店铺，请联系平台客服处理。\n\n（本文件为占位内容，正式内容由管理员在法律文件管理中维护）",
		},
	}
	for _, d := range docs {
		if _, err := db.Exec(`INSERT IGNORE INTO legal_documents (id, code, title, content, status, version, updated_at)
			VALUES (?, ?, ?, ?, 'published', 'v1', ?)`,
			"legal-"+d.code, d.code, d.title, d.content, now); err != nil {
			return err
		}
	}
	return nil
}

// inviteBaseURL 邀请链接根地址（可被环境变量覆盖，默认线上正式站点）。
func inviteBaseURL() string {
	return envOr("SITE_BASE_URL", "https://www.datanexus-agent.com")
}

// ---- 公开接口 -----------------------------------------------------------

// GET /api/invite/agreements
func (a *app) handleInviteAgreements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.db.Query(`SELECT code, title, content FROM legal_documents WHERE status = 'published' ORDER BY id ASC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
		return
	}
	defer rows.Close()

	docs := []map[string]string{}
	for rows.Next() {
		var code, title, content string
		if err := rows.Scan(&code, &title, &content); err != nil {
			writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
			return
		}
		docs = append(docs, map[string]string{"code": code, "title": title, "content": content})
	}
	writeSuccess(w, map[string]interface{}{"documents": docs})
}

// GET /api/invite/<token>
func (a *app) handleInviteInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/api/invite/")
	if token == "" || token == r.URL.Path || strings.Contains(token, "/") {
		writeError(w, http.StatusBadRequest, "无效的邀请链接", 40001)
		return
	}

	valid, status, message := a.inviteStatus(token)
	writeSuccess(w, map[string]interface{}{
		"valid":   valid,
		"status":  status,
		"message": message,
	})
}

// inviteStatus 校验链接状态：返回是否有效 + 状态 + 提示文案。
func (a *app) inviteStatus(token string) (valid bool, status string, message string) {
	var codeStatus string
	var usedBy string
	var hasExpires int
	var expiresAt sql.NullTime
	err := a.db.QueryRow(`SELECT status, used_by, (expires_at IS NOT NULL), expires_at FROM invite_codes WHERE token = ? LIMIT 1`,
		token).Scan(&codeStatus, &usedBy, &hasExpires, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "invalid", "邀请注册链接不存在或已失效"
	}
	if err != nil {
		return false, "error", "校验邀请链接失败，请稍后重试"
	}
	switch codeStatus {
	case "used":
		return false, "used", "该邀请链接已被使用，请联系管理员"
	case "revoked":
		return false, "revoked", "该邀请链接已被撤销，已失效"
	case "expired":
		return false, "expired", "该邀请链接已过期，已失效"
	case "active":
		if hasExpires == 1 && expiresAt.Valid && expiresAt.Time.Before(time.Now()) {
			return false, "expired", "该邀请链接已过期，已失效"
		}
		return true, "active", ""
	default:
		return false, codeStatus, "该邀请链接已失效"
	}
}

// POST /api/invite/register
func (a *app) handleInviteRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Token           string `json:"token"`
		Username        string `json:"username"`
		Password        string `json:"password"`
		Email           string `json:"email"`
		Phone           string `json:"phone"`
		AgreeAgreement  bool   `json:"agreeAgreement"`
		AgreeDisclaimer bool   `json:"agreeDisclaimer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error(), 40001)
		return
	}

	username := strings.TrimSpace(payload.Username)
	email := strings.TrimSpace(payload.Email)
	phone := strings.TrimSpace(payload.Phone)
	token := strings.TrimSpace(payload.Token)

	if !payload.AgreeAgreement || !payload.AgreeDisclaimer {
		writeError(w, http.StatusBadRequest, "请阅读并同意《注册协议》与《免责声明》后提交", 40002)
		return
	}
	if username == "" {
		writeError(w, http.StatusBadRequest, "用户名不能为空", 40002)
		return
	}
	if len(payload.Password) < 6 {
		writeError(w, http.StatusBadRequest, "密码长度不能少于 6 位", 40002)
		return
	}
	if email == "" || phone == "" {
		writeError(w, http.StatusBadRequest, "邮箱与手机号不能为空", 40002)
		return
	}
	if token == "" {
		writeError(w, http.StatusBadRequest, "缺少邀请链接标识", 40001)
		return
	}

	passwordHash, err := hashPassword(payload.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "密码加密失败: "+err.Error(), 50000)
		return
	}

	merchantID, err := randomToken(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成商户标识失败", 50000)
		return
	}
	userID, err := randomToken(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成用户标识失败", 50000)
		return
	}
	shopToken, err := randomToken(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成店铺标识失败", 50000)
		return
	}
	shopID := "shop-" + shopToken

	now := time.Now().UTC()

	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "开启事务失败: "+err.Error(), 50000)
		return
	}
	defer tx.Rollback()

	// 1) 事务内「条件占用」链接：加 InnoDB 行锁，保证并发下同一链接仅能注册一人
	res, err := tx.Exec(`UPDATE invite_codes SET status = 'used', used_by = ?, used_at = ?
		WHERE token = ? AND status = 'active' AND (expires_at IS NULL OR expires_at > ?)`,
		userID, now, token, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "占用邀请链接失败: "+err.Error(), 50000)
		return
	}
	if affected, _ := res.RowsAffected(); affected != 1 {
		writeError(w, http.StatusBadRequest, "该邀请链接已失效或已被使用", 40002)
		return
	}

	// 2) 唯一性校验：用户名 / 邮箱不可重复（username 有 UNIQUE 索引兜底）
	var dup int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM merchant_users WHERE username = ? OR email = ?`, username, email).Scan(&dup); err != nil {
		writeError(w, http.StatusInternalServerError, "校验用户唯一性失败: "+err.Error(), 50000)
		return
	}
	if dup > 0 {
		writeError(w, http.StatusBadRequest, "用户名或邮箱已被注册，请更换后重试", 40002)
		return
	}

	// 3) 建用户 + 商户 + 默认店铺（用户 = 商户 = 店铺集合）
	merchantNo := buildMerchantNo(merchantID)
	if _, err := tx.Exec(`INSERT INTO merchant_users (id, merchant_id, merchant_name, merchant_no, merchant_status, contact_name, contact_phone, primary_shop_id, primary_shop_name, username, password, display_name, role_code, email, phone, wechat, region, address, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, merchantID, username, merchantNo, "active", username, phone, shopID, "默认店铺",
		username, passwordHash, username, "merchant_owner", email, phone, "", "", "", "active", now, now); err != nil {
		writeError(w, http.StatusInternalServerError, "创建用户失败: "+err.Error(), 50000)
		return
	}
	if _, err := tx.Exec(`INSERT INTO merchants (id, merchant_no, merchant_name, status, plan_type, contact_name, contact_phone, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		merchantID, merchantNo, username, "active", "", username, phone, now, now); err != nil {
		writeError(w, http.StatusInternalServerError, "创建商户失败: "+err.Error(), 50000)
		return
	}
	if _, err := tx.Exec(`INSERT INTO shops (id, merchant_id, jd_shop_id, shop_name, shop_type, status, bind_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		shopID, merchantID, "", "默认店铺", "", "active", "bound", now, now); err != nil {
		writeError(w, http.StatusInternalServerError, "创建默认店铺失败: "+err.Error(), 50000)
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "提交注册失败: "+err.Error(), 50000)
		return
	}
	writeSuccess(w, map[string]interface{}{"success": true, "user": username})
}

// ---- 管理端接口 · 邀请链接 -------------------------------------------------

func (a *app) handleAdminInviteCodes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.db.Query(`SELECT id, token, created_by, status, used_by, remark, expires_at, created_at, used_at
			FROM invite_codes ORDER BY created_at DESC`)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取邀请链接失败: "+err.Error(), 50000)
			return
		}
		defer rows.Close()

		list := []map[string]interface{}{}
		for rows.Next() {
			var id, token, createdBy, status, usedBy, remark string
			var expiresAt, usedAt sql.NullTime
			var createdAt time.Time
			if err := rows.Scan(&id, &token, &createdBy, &status, &usedBy, &remark, &expiresAt, &createdAt, &usedAt); err != nil {
				writeError(w, http.StatusInternalServerError, "读取邀请链接失败: "+err.Error(), 50000)
				return
			}
			item := map[string]interface{}{
				"id":        id,
				"token":     token,
				"createdBy": createdBy,
				"status":    status,
				"usedBy":    usedBy,
				"remark":    remark,
				"inviteUrl": inviteBaseURL() + "/invite/" + token,
				"createdAt": createdAt.UTC().Format("2006-01-02 15:04:05"),
			}
			if expiresAt.Valid {
				item["expiresAt"] = expiresAt.Time.UTC().Format("2006-01-02 15:04:05")
			}
			if usedAt.Valid {
				item["usedAt"] = usedAt.Time.UTC().Format("2006-01-02 15:04:05")
			}
			list = append(list, item)
		}
		writeSuccess(w, map[string]interface{}{"list": list})

	case http.MethodPost:
		var payload struct {
			Remark    string `json:"remark"`
			ExpiresAt string `json:"expiresAt"`
		}
		_ = json.NewDecoder(strings.NewReader(mustReadBody(w, r))).Decode(&payload)

		token, err := randomToken(16)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "生成邀请链接失败: "+err.Error(), 50000)
			return
		}
		id := "inv-" + token
		now := time.Now().UTC()
		var expiresVal interface{}
		if p := strings.TrimSpace(payload.ExpiresAt); p != "" {
			if t, perr := time.Parse("2006-01-02 15:04:05", p); perr == nil {
				expiresVal = t
			}
		}
		if _, err := a.db.Exec(`INSERT INTO invite_codes (id, token, created_by, status, used_by, remark, expires_at, created_at, used_at)
			VALUES (?, ?, ?, 'active', '', ?, ?, ?, NULL)`,
			id, token, user.ID, payload.Remark, expiresVal, now); err != nil {
			writeError(w, http.StatusInternalServerError, "生成邀请链接失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "token": token, "inviteUrl": inviteBaseURL() + "/invite/" + token})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminInviteCodeRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/invite-codes/")
	if id == "" || id == r.URL.Path {
		writeError(w, http.StatusBadRequest, "缺少邀请链接标识", 40001)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		var payload struct {
			Remark *string `json:"remark"`
			Status *string `json:"status"`
		}
		_ = json.NewDecoder(strings.NewReader(mustReadBody(w, r))).Decode(&payload)
		fields := []string{}
		args := []interface{}{}
		if payload.Remark != nil {
			fields = append(fields, "remark = ?")
			args = append(args, *payload.Remark)
		}
		if payload.Status != nil {
			if *payload.Status != "active" && *payload.Status != "revoked" {
				writeError(w, http.StatusBadRequest, "无效的链接状态", 40002)
				return
			}
			fields = append(fields, "status = ?")
			args = append(args, *payload.Status)
		}
		if len(fields) == 0 {
			writeError(w, http.StatusBadRequest, "没有可更新的字段", 40002)
			return
		}
		args = append(args, id)
		if _, err := a.db.Exec(`UPDATE invite_codes SET `+strings.Join(fields, ", ")+` WHERE id = ?`, args...); err != nil {
			writeError(w, http.StatusInternalServerError, "更新邀请链接失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "updated": true})

	case http.MethodDelete:
		if _, err := a.db.Exec(`DELETE FROM invite_codes WHERE id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, "删除邀请链接失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "deleted": true})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// ---- 管理端接口 · 法律文件 -------------------------------------------------

func (a *app) handleAdminLegalDocuments(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.db.Query(`SELECT id, code, title, status, version, updated_at FROM legal_documents ORDER BY updated_at DESC`)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
			return
		}
		defer rows.Close()

		list := []map[string]interface{}{}
		for rows.Next() {
			var id, code, title, status, version string
			var updatedAt time.Time
			if err := rows.Scan(&id, &code, &title, &status, &version, &updatedAt); err != nil {
				writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
				return
			}
			list = append(list, map[string]interface{}{
				"id":        id,
				"code":      code,
				"title":     title,
				"status":    status,
				"version":   version,
				"updatedAt": updatedAt.UTC().Format("2006-01-02 15:04:05"),
			})
		}
		writeSuccess(w, map[string]interface{}{"list": list})

	case http.MethodPost:
		var payload struct {
			Code    string `json:"code"`
			Title   string `json:"title"`
			Content string `json:"content"`
			Status  string `json:"status"`
		}
		_ = json.NewDecoder(strings.NewReader(mustReadBody(w, r))).Decode(&payload)
		code := strings.TrimSpace(payload.Code)
		title := strings.TrimSpace(payload.Title)
		if code == "" || title == "" {
			writeError(w, http.StatusBadRequest, "code 与标题不能为空", 40002)
			return
		}
		status := strings.TrimSpace(payload.Status)
		if status == "" {
			status = "published"
		}
		if status != "published" && status != "draft" {
			writeError(w, http.StatusBadRequest, "无效的文件状态", 40002)
			return
		}
		now := time.Now().UTC()
		if _, err := a.db.Exec(`INSERT INTO legal_documents (id, code, title, content, status, version, updated_at)
			VALUES (?, ?, ?, ?, ?, 'v1', ?)`,
			"legal-"+code, code, title, payload.Content, status, now); err != nil {
			writeError(w, http.StatusInternalServerError, "新增法律文件失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": "legal-" + code})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminLegalDocumentRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/legal-documents/")
	if id == "" || id == r.URL.Path {
		writeError(w, http.StatusBadRequest, "缺少法律文件标识", 40001)
		return
	}
	switch r.Method {
	case http.MethodGet:
		var code, title, content, status, version string
		if err := a.db.QueryRow(`SELECT code, title, content, status, version FROM legal_documents WHERE id = ? LIMIT 1`, id).
			Scan(&code, &title, &content, &status, &version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "法律文件不存在", 40404)
				return
			}
			writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{
			"id": id, "code": code, "title": title, "content": content, "status": status, "version": version,
		})

	case http.MethodPatch:
		var payload struct {
			Title   *string `json:"title"`
			Content *string `json:"content"`
			Status  *string `json:"status"`
		}
		_ = json.NewDecoder(strings.NewReader(mustReadBody(w, r))).Decode(&payload)
		fields := []string{"updated_at = ?", "version = CONCAT('v', CAST(CAST(SUBSTRING(version,2) AS UNSIGNED) + 1 AS CHAR))"}
		args := []interface{}{time.Now().UTC()}
		if payload.Title != nil {
			fields = append(fields, "title = ?")
			args = append(args, *payload.Title)
		}
		if payload.Content != nil {
			fields = append(fields, "content = ?")
			args = append(args, *payload.Content)
		}
		if payload.Status != nil {
			if *payload.Status != "published" && *payload.Status != "draft" {
				writeError(w, http.StatusBadRequest, "无效的文件状态", 40002)
				return
			}
			fields = append(fields, "status = ?")
			args = append(args, *payload.Status)
		}
		args = append(args, id)
		if _, err := a.db.Exec(`UPDATE legal_documents SET `+strings.Join(fields, ", ")+` WHERE id = ?`, args...); err != nil {
			writeError(w, http.StatusInternalServerError, "更新法律文件失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "updated": true})

	case http.MethodDelete:
		if _, err := a.db.Exec(`DELETE FROM legal_documents WHERE id = ?`, id); err != nil {
			writeError(w, http.StatusInternalServerError, "删除法律文件失败: "+err.Error(), 50000)
			return
		}
		writeSuccess(w, map[string]interface{}{"id": id, "deleted": true})

	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

// mustReadBody 读取请求体全文（供写操作解码）。读失败时返回空串，交由上层校验处理。
func mustReadBody(w http.ResponseWriter, r *http.Request) string {
	data, _ := io.ReadAll(r.Body)
	return string(data)
}