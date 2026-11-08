// =====================================================================
// collect_binding.go 数据源绑定用户侧接口（无浏览器实现）
// ---------------------------------------------------------------------
// 业务：用户完成京东商家后台登录后，平台据其提交的店铺身份发起确认：
//   两步确认 → 签署《数据共享协议书》→ 自动绑定该商家ID为数据源。
//
// 用户侧接口（withMerchantAuth）：
//   GET  /api/collect/binding/context   绑定向导上下文（平台绑定 + 协议 + 签署状态）
//   POST /api/collect/binding/confirm   确认绑定（事务：店铺绑定 + 协议留证 + 行业落库）
//   POST /api/collect/shop-identity/probe 客户端采集预检的实采店铺身份上报（只记录+回告一致性，不阻断）
//
// ⚠️ 服务器无头浏览器采集已下线：本文件不再从采集服务读取实采登录身份与类目枚举，
//    登录身份字段降级为「未知」，不再基于实采身份阻断绑定；店铺身份改由请求体提交。
//
// 保留口径：协议正文与签署状态、平台侧已绑定店铺信息、行业绑定照旧。
// =====================================================================
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// 数据共享协议书默认文档 code（可在 legal_documents 中由管理员编辑，版本变更需重新签署）
const dataSharingDocCode = "data_sharing_agreement"

// truncateString 按字节截断超长文本，避免错误信息/留证字段过大（超出部分以 ... 结尾）。
func truncateString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// =====================================================================
// 客户端采集预检 · 实采店铺身份上报（M1-2 / M1-3）
// ---------------------------------------------------------------------
// 客户端开始采集前，把本机实采到的京东店铺身份 POST 上来，平台据此与已绑定店铺
// 做一致性比对（记录 + 回告），供前端告警。
//
// ⚠️ 口径（2026-10-18，与「服务器无头采集下线」一致）：**只记录与回告，不阻断采集**——
// 不一致时返回 consistent=false，真正的采集拦截由采集登记路径的店铺有效性闸门
// （platformShopValid / SHOP_NOT_SET）兜底；引擎侧本接口失败也仅告警不阻断。
//
// 归属由 token 解析（商户通道），请求体不参与归属判定。
// 返回：{ recorded, bound, consistent, shopId, merchantId, expectedShopId, accountType }
// =====================================================================

// shopIdentityPayload 客户端上报的实采店铺身份（identity 嵌套字段）
type shopIdentityPayload struct {
	ShopID      string `json:"shopId"`
	MerchantID  string `json:"merchantId"`
	ShopName    string `json:"shopName"`
	CompanyName string `json:"companyName"`
	AccountType string `json:"accountType"`
	// 自营供应商（VC）账号可能上报名下多个店铺，一并纳入比对
	Shops []struct {
		ShopID   string `json:"shopId"`
		ShopName string `json:"shopName"`
	} `json:"shops"`
}

// handleCollectShopIdentityProbe POST /api/collect/shop-identity/probe
func (a *app) handleCollectShopIdentityProbe(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Identity shopIdentityPayload `json:"identity"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid identity payload", 40001)
		return
	}
	ident := payload.Identity

	// 实采侧的店铺标识集合（京东店铺ID / 京东商家ID / VC 名下店铺）
	probed := map[string]bool{}
	addProbed := func(v string) {
		if v = strings.TrimSpace(v); v != "" {
			probed[v] = true
		}
	}
	addProbed(ident.ShopID)
	addProbed(ident.MerchantID)
	for _, s := range ident.Shops {
		addProbed(s.ShopID)
	}

	// 平台侧该商户已绑定店铺（shops.id / jd_shop_id 均可作为比对键，与闸门口径一致）
	type boundShop struct{ id, jdShopID, shopName string }
	boundShops := make([]boundShop, 0, 4)
	rows, err := a.db.Query(`SELECT id, COALESCE(jd_shop_id, ''), COALESCE(shop_name, '')
		FROM shops WHERE merchant_id = ?`, user.MerchantID)
	if err != nil {
		log.Printf("[shop-identity] 读取绑定店铺失败 merchant=%s: %v", user.MerchantID, err)
		writeError(w, http.StatusInternalServerError, "failed to load bound shops", 50001)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var b boundShop
		if err := rows.Scan(&b.id, &b.jdShopID, &b.shopName); err != nil {
			continue
		}
		boundShops = append(boundShops, b)
	}

	bound := len(boundShops) > 0 || strings.TrimSpace(user.PrimaryShopID) != ""
	// 可比对性：平台侧至少要有一个带「京东店铺ID」的绑定店铺，否则无法与实采身份比对——
	// 此时直接回告 consistent=true，避免「平台没存京东ID」被误报成身份不一致（只告警也会扰民）。
	comparable := false
	for _, b := range boundShops {
		if strings.TrimSpace(b.jdShopID) != "" {
			comparable = true
			break
		}
	}
	// 未绑定任何店铺时同样不做「不一致」判定（登记路径会以 SHOP_NOT_SET 阻断），避免误报
	consistent := true
	expectedShopID := ""
	if bound && comparable {
		consistent = false
		for _, b := range boundShops {
			if probed[b.id] || (b.jdShopID != "" && probed[b.jdShopID]) {
				consistent = true
				break
			}
		}
		if !consistent {
			if p := strings.TrimSpace(user.PrimaryShopID); p != "" {
				expectedShopID = p
			} else if len(boundShops) > 0 {
				expectedShopID = strings.TrimSpace(boundShops[0].jdShopID)
			}
		}
	}

	log.Printf("[shop-identity] 预检上报 user=%s merchant=%s probedShop=%s probedMerchant=%s accountType=%s bound=%v consistent=%v",
		user.ID, user.MerchantID, strings.TrimSpace(ident.ShopID), strings.TrimSpace(ident.MerchantID),
		strings.TrimSpace(ident.AccountType), bound, consistent)

	// 身份一致时同步店铺名称 / 公司名称（沿用既有「与平台绑定一致才回写用户信息」口径）
	if consistent && bound {
		shopName := strings.TrimSpace(ident.ShopName)
		companyName := strings.TrimSpace(ident.CompanyName)
		if shopName != "" || companyName != "" {
			if _, err := a.db.Exec(`UPDATE merchant_users
				SET primary_shop_name = COALESCE(NULLIF(?, ''), primary_shop_name),
				    company_name = COALESCE(NULLIF(?, ''), company_name),
				    updated_at = ?
				WHERE id = ?`,
				truncateString(shopName, 128), truncateString(companyName, 128),
				time.Now().UTC().Format("2006-01-02 15:04:05"), user.ID); err != nil {
				log.Printf("[shop-identity] 回写店铺/公司名称失败 user=%s: %v", user.ID, err)
			}
		}
	}

	writeSuccess(w, map[string]interface{}{
		"recorded":       true,
		"bound":          bound,
		"comparable":     comparable,
		"consistent":     consistent,
		"shopId":         strings.TrimSpace(ident.ShopID),
		"merchantId":     strings.TrimSpace(ident.MerchantID),
		"expectedShopId": expectedShopID,
		"accountType":    strings.TrimSpace(ident.AccountType),
	})
}

// legalDoc 已发布的法律文件（协议正文 + 版本）
type legalDoc struct {
	Code    string
	Title   string
	Content string
	Version string
}

// latestLegalDoc 读取指定 code 的已发布法律文件
func (a *app) latestLegalDoc(code string) (*legalDoc, error) {
	var d legalDoc
	err := a.db.QueryRow(`SELECT code, title, content, version FROM legal_documents WHERE code = ? AND status = 'published' LIMIT 1`, code).
		Scan(&d.Code, &d.Title, &d.Content, &d.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// latestSignedVersion 最近一次签署的协议版本（未签署返回空串）
func (a *app) latestSignedVersion(userID, docCode string) (string, string) {
	var version, signedAt string
	err := a.db.QueryRow(`SELECT doc_version, signed_at FROM user_agreement_signatures WHERE user_id = ? AND doc_code = ? ORDER BY signed_at DESC LIMIT 1`, userID, docCode).
		Scan(&version, &signedAt)
	if err != nil {
		return "", ""
	}
	return version, signedAt
}

// userBoundShop 用户当前绑定的店铺（primary_shop_id 归一化后的实采京东店铺ID）
type userBoundShop struct {
	Bound      bool   // primary_shop_id 是否已设置
	ShopID     string // merchant_users.primary_shop_id（内部店铺标识或存量数字ID）
	JDShopID   string // 京东数字店铺ID（shops.jd_shop_id，取不到回落 primary_shop_id）
	ShopName   string // 平台侧店铺名
	ShopStatus string
	BindStatus string
	// SameAsMerchant 与「当前登录店铺」一致。无浏览器采集下线后不再比对实采身份，
	// 该字段恒为 false（保留字段以维持既有响应契约）。
	SameAsMerchant bool
}

// loadUserBoundShop 读取用户绑定店铺。loginIDs 为「当前登录账号可用于绑定的京东数字
// 店铺ID候选集」；采集通道下线后调用方传 nil（不再比对实采身份）。
func (a *app) loadUserBoundShop(user *merchantUser, loginIDs []string) userBoundShop {
	out := userBoundShop{}
	var shopID, shopName string
	if err := a.db.QueryRow(`SELECT COALESCE(primary_shop_id,''), COALESCE(primary_shop_name,'') FROM merchant_users WHERE id = ? LIMIT 1`, user.ID).
		Scan(&shopID, &shopName); err != nil {
		log.Printf("[collect_binding] 读取用户绑定店铺失败: %v", err)
		return out
	}
	out.ShopID = strings.TrimSpace(shopID)
	out.ShopName = strings.TrimSpace(shopName)
	if out.ShopID == "" {
		return out
	}
	out.Bound = true
	out.JDShopID = out.ShopID
	// primary_shop_id 为内部店铺标识时，从 shops 取京东店铺ID与最新店铺名
	var jdShopID, dbShopName, status, bindStatus string
	if err := a.db.QueryRow(`SELECT COALESCE(jd_shop_id,''), COALESCE(shop_name,''), COALESCE(status,''), COALESCE(bind_status,'') FROM shops WHERE id = ? LIMIT 1`, out.ShopID).
		Scan(&jdShopID, &dbShopName, &status, &bindStatus); err == nil {
		if jdShopID != "" {
			out.JDShopID = jdShopID
		}
		if dbShopName != "" {
			out.ShopName = dbShopName
		}
		out.ShopStatus = status
		out.BindStatus = bindStatus
	}
	for _, id := range loginIDs {
		v := strings.TrimSpace(id)
		if v != "" && out.JDShopID == v {
			out.SameAsMerchant = true
			break
		}
	}
	return out
}

// collectBindingLogin 登录身份。无浏览器采集下线后恒为「未知」：字段保留仅为维持响应契约。
type collectBindingLogin struct {
	Account     string `json:"account"`
	LoggedIn    bool   `json:"loggedIn"`
	State       string `json:"state"`
	LoginAt     string `json:"loginAt,omitempty"`
	ShopID      string `json:"shopId,omitempty"`
	MerchantID  string `json:"merchantId,omitempty"`
	ShopName    string `json:"shopName,omitempty"`
	CompanyName string `json:"companyName,omitempty"`
	// AccountType 账号类型：vc=自营供应商 / pop=POP 商家（空=尚未判别）
	AccountType string `json:"accountType,omitempty"`
	// AccountTypeError 判别失败原因
	AccountTypeError string `json:"accountTypeError,omitempty"`
	// ShopCategory 店铺自身类目（品类）实采值
	ShopCategory string `json:"shopCategory,omitempty"`
}

// matchIndustryCatalogByName 将京东类目名映射到平台行业目录（仅精确同名匹配，
// 避免模糊匹配造成行业错配；未命中时由客服人工设定行业）。
func (a *app) matchIndustryCatalogByName(name string) (string, string, bool) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", "", false
	}
	var code, catalogName string
	err := a.db.QueryRow(`SELECT industry_code, industry_name FROM industry_catalog WHERE is_active = 1 AND industry_name = ? LIMIT 1`, n).
		Scan(&code, &catalogName)
	if err != nil {
		return "", "", false
	}
	return code, catalogName, true
}

// handleCollectBindingContext GET /api/collect/binding/context
// 返回绑定向导所需的上下文：登录身份（未知）/ 平台绑定 / 协议正文与签署状态 /
// 类目枚举状态（none），并给出「是否需要确认」的判定结论（前端据此渲染）。
// 无浏览器采集下线后 blocked 恒为 false，不再基于实采身份阻断绑定。
func (a *app) handleCollectBindingContext(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	docCode := strings.TrimSpace(r.URL.Query().Get("docCode"))
	if docCode == "" {
		docCode = dataSharingDocCode
	}
	// 服务器无头采集已下线：登录身份降级为「未知」，不再从采集服务读取实采值
	login := collectBindingLogin{}
	bound := a.loadUserBoundShop(user, nil)
	doc, err := a.latestLegalDoc(docCode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
		return
	}
	signedVersion, signedAt := a.latestSignedVersion(user.ID, docCode)
	signed := false
	docVersion := ""
	docTitle := ""
	docContent := ""
	if doc != nil {
		docVersion = doc.Version
		docTitle = doc.Title
		docContent = doc.Content
		signed = signedVersion != "" && signedVersion == doc.Version
	}
	industry, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[collect_binding] 读取用户行业绑定失败: %v", err)
	}
	industryInfo := map[string]interface{}{"bound": false}
	if industry != nil {
		industryInfo = map[string]interface{}{
			"bound":        true,
			"industryCode": industry.IndustryCode,
			"industryName": industry.IndustryName,
			"subIndustry":  industry.SubIndustry,
		}
	}

	// 需要弹窗确认的两种情形：未绑定 / 已绑定但未签署当前版本协议
	needConfirm := !bound.Bound || !signed

	writeSuccess(w, map[string]interface{}{
		"login": login,
		"binding": map[string]interface{}{
			"bound":          bound.Bound,
			"shopId":         bound.ShopID,
			"jdShopId":       bound.JDShopID,
			"shopName":       bound.ShopName,
			"shopStatus":     bound.ShopStatus,
			"bindStatus":     bound.BindStatus,
			"sameAsMerchant": bound.SameAsMerchant,
		},
		"agreement": map[string]interface{}{
			"code":      docCode,
			"title":     docTitle,
			"content":   docContent,
			"version":   docVersion,
			"available": doc != nil,
			"signed":    signed,
			"signedAt":  signedAt,
		},
		// 类目枚举已随采集通道下线：状态降级为 none（无一级/二级/三级类目）
		"categories": map[string]interface{}{
			"state":         "none",
			"permission":    nil,
			"level1":        []interface{}{},
			"level2":        []interface{}{},
			"level3":        []interface{}{},
			"reason":        "",
			"finishedAt":    "",
			"source":        "",
			"loginRequired": false,
		},
		"industry": industryInfo,
		// 店铺自身类目（品类）实采值已随采集通道下线而不可得
		"detectedCategory": map[string]interface{}{"available": false},
		"needConfirm":      needConfirm,
		"blocked":          false,
		"blockReason":      "",
	})
}

// 绑定确认请求体
type collectBindingConfirmReq struct {
	MerchantID  string `json:"merchantId"`     // 前端提交的京东数字店铺ID
	ShopID      string `json:"shopId"`         // 可选：店铺ID（仅作展示留痕）
	DocCode     string `json:"docCode"`        // 协议 code，默认 data_sharing_agreement
	CategoryL1  string `json:"categoryLevel1"` // 可选：京东一级类目（级联首段 = 平台行业）
	CategoryL2  string `json:"categoryLevel2"` // 可选：京东二级类目（级联中段）
	CategoryL3  string `json:"categoryLevel3"` // 可选：京东三级类目（级联末段；留空不生效，细分行业回退取二级）
	// FromShopCategory 表示本次类目已获用户同意「按京东类目名直接录入」：
	// ① 类目来自用户选择（选择即同意）；② 用户在类目下拉中级联显式选择后提交。
	// 置 true 时，平台行业目录无同名行业也按京东类目名直接写入行业绑定（行业名=京东类目名），
	// 避免用户「选了却保存不了」。
	FromShopCategory bool `json:"fromShopCategory"`
}

// handleCollectBindingConfirm POST /api/collect/binding/confirm
// 用户两步确认后的最终提交：事务内完成「协议留证 + 店铺绑定 + 类目落库」。
// 无浏览器采集下线后不再做登录身份复核（店铺身份改由请求体提交）。
func (a *app) handleCollectBindingConfirm(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var req collectBindingConfirmReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "无效的请求体", 40001)
		return
	}
	merchantID := strings.TrimSpace(req.MerchantID)
	if merchantID == "" || !isPureDigits(merchantID) {
		writeError(w, http.StatusBadRequest, "店铺ID无效（应为京东数字店铺ID）", 40001)
		return
	}
	if len(merchantID) < 5 || len(merchantID) > 20 {
		writeError(w, http.StatusBadRequest, "店铺ID长度异常", 40001)
		return
	}
	docCode := strings.TrimSpace(req.DocCode)
	if docCode == "" {
		docCode = dataSharingDocCode
	}

	// ① 协议校验：必须存在已发布文本
	doc, err := a.latestLegalDoc(docCode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取法律文件失败: "+err.Error(), 50000)
		return
	}
	if doc == nil {
		writeError(w, http.StatusBadRequest, "《数据共享协议书》未发布，请联系客服", 40001)
		return
	}

	bound := a.loadUserBoundShop(user, nil)
	ip, userAgent := clientIP(r), truncateString(r.UserAgent(), 250)
	now := time.Now().UTC()
	hash := sha256.Sum256([]byte(doc.Content))
	contentHash := hex.EncodeToString(hash[:])

	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "绑定失败: "+err.Error(), 50001)
		return
	}
	defer tx.Rollback()

	// ② 店铺绑定（归一化为内部店铺标识，命中/认领/补建并置 active+bound）
	shopID, err := a.resolvePrimaryShopBinding(tx, user.MerchantID, merchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "绑定店铺失败: "+err.Error(), 50001)
		return
	}
	syncedName := bound.ShopName
	if _, err := tx.Exec(`UPDATE merchant_users SET primary_shop_id = ?, primary_shop_name = ?, updated_at = ? WHERE id = ?`,
		shopID, syncedName, now, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "写入绑定失败: "+err.Error(), 50001)
		return
	}

	// ③ 协议签署留证：同一版本仅留一条（重复确认不重复落证）
	//   类目按京东级联原样留证（一级/二级/三级），便于跨端追溯用户选择；三级留空则记空串。
	alreadyVersion, _ := a.latestSignedVersion(user.ID, docCode)
	signedNow := false
	if alreadyVersion != doc.Version {
		sigID, err := randomToken(10)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "ID生成失败", 50001)
			return
		}
		if _, err := tx.Exec(`INSERT INTO user_agreement_signatures
			(id, user_id, merchant_id, doc_code, doc_version, content_hash, shop_merchant_id, shop_name,
			 jd_category_level1, jd_category_level2, jd_category_level3, ip_address, user_agent, signed_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"uas_"+sigID, user.ID, user.MerchantID, docCode, doc.Version, contentHash, merchantID, syncedName,
			truncateString(strings.TrimSpace(req.CategoryL1), 100), truncateString(strings.TrimSpace(req.CategoryL2), 100),
			truncateString(strings.TrimSpace(req.CategoryL3), 100),
			ip, userAgent, now); err != nil {
			writeError(w, http.StatusInternalServerError, "协议留证写入失败: "+err.Error(), 50001)
			return
		}
		signedNow = true
	}

	// ④ 类目落库（平台口径：行业 = 京东一级类目（级联首段）；细分行业 = 最深选中段）
	//   京东级联可能两级（一级 → 二级）或三级（一级 → 二级 → 三级）：
	//   选了三级则细分行业取三级名，三级留空不生效则回退取二级名；行业始终取一级名。
	//   注意：用户行业绑定一旦存在即不可自助更改（仅 HasAllCategories 用户可切换，见
	//   handleIndustryBind），故此处仅在「未绑定」或「同名」时写入，冲突时交由客服处理。
	l1 := strings.TrimSpace(req.CategoryL1)
	l2 := strings.TrimSpace(req.CategoryL2)
	l3 := strings.TrimSpace(req.CategoryL3)
	industryName := l1                   // 平台行业：京东一级类目（首段）
	subIndustry := firstNonEmpty(l3, l2) // 细分行业：最深选中段（三级优先，留空回退二级）
	industryResult := map[string]interface{}{"mapped": false, "bound": false}
	if industryName != "" || subIndustry != "" {
		existing, err := a.getUserIndustryBinding(user.ID)
		if err != nil {
			log.Printf("[collect_binding] 读取行业绑定失败: %v", err)
		}
		switch {
		case existing == nil:
			code, catalogName, ok := a.matchIndustryCatalogByName(industryName)
			if ok {
				bid, err := industryBindingID()
				if err != nil {
					writeError(w, http.StatusInternalServerError, "ID生成失败", 50001)
					return
				}
				if _, err := tx.Exec(`INSERT INTO user_industry_bindings (id, user_id, merchant_id, industry_code, industry_name, sub_industry, bound_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)`,
					bid, user.ID, user.MerchantID, code, catalogName, truncateString(subIndustry, 100), now.Format("2006-01-02 15:04:05")); err != nil {
					writeError(w, http.StatusInternalServerError, "行业绑定失败: "+err.Error(), 50001)
					return
				}
				industryResult = map[string]interface{}{
					"mapped": true, "bound": true, "industryCode": code, "industryName": catalogName, "subIndustry": truncateString(subIndustry, 100),
					"message": "已按京东类目匹配并绑定行业：" + catalogName,
				}
			} else {
				// 平台行业目录无同名行业：默认转客服人工确认；来自「用户同意直接录入」
				// 时，按京东类目名直接写入（行业名=京东类目名、code 同值，
				// 与存量「办公设备 / 个护健康」等绑定值口径一致），后续由客服按需调整。
				if req.FromShopCategory {
					bid, err := industryBindingID()
					if err != nil {
						writeError(w, http.StatusInternalServerError, "ID生成失败", 50001)
						return
					}
					if _, err := tx.Exec(`INSERT INTO user_industry_bindings (id, user_id, merchant_id, industry_code, industry_name, sub_industry, bound_at)
						VALUES (?, ?, ?, ?, ?, ?, ?)`,
						bid, user.ID, user.MerchantID, truncateString(industryName, 64), truncateString(industryName, 100), truncateString(subIndustry, 100), now.Format("2006-01-02 15:04:05")); err != nil {
						writeError(w, http.StatusInternalServerError, "行业绑定失败: "+err.Error(), 50001)
						return
					}
					industryResult = map[string]interface{}{
						"mapped": false, "bound": true, "industryName": industryName, "subIndustry": truncateString(subIndustry, 100),
						"source":  "shop_category",
						"message": "已按选择类目录入行业「" + industryName + "」",
					}
				} else {
					industryResult = map[string]interface{}{
						"mapped": false, "bound": false,
						"jdCategoryLevel1": l1, "jdCategoryLevel2": l2, "jdCategoryLevel3": l3,
						"message": "平台行业目录中未匹配到「" + industryName + "」，已记录您的选择，将由客服为您确认行业",
					}
				}
			}
		case existing.IndustryName == industryName:
			if subIndustry != "" && subIndustry != existing.SubIndustry {
				if _, err := tx.Exec(`UPDATE user_industry_bindings SET sub_industry = ? WHERE user_id = ?`, truncateString(subIndustry, 100), user.ID); err != nil {
					writeError(w, http.StatusInternalServerError, "细分行业更新失败: "+err.Error(), 50001)
					return
				}
			}
			industryResult = map[string]interface{}{
				"mapped": true, "bound": true, "industryCode": existing.IndustryCode, "industryName": existing.IndustryName,
				"subIndustry": firstNonEmpty(subIndustry, existing.SubIndustry), "message": "行业已存在，已同步细分行业",
			}
		default:
			industryResult = map[string]interface{}{
				"mapped": false, "bound": true, "industryCode": existing.IndustryCode, "industryName": existing.IndustryName,
				"subIndustry": existing.SubIndustry, "jdCategoryLevel1": l1,
				"message": "您已绑定行业「" + existing.IndustryName + "」，与所选京东类目不一致，如需调整请联系客服",
			}
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "绑定提交失败: "+err.Error(), 50001)
		return
	}
	log.Printf("[collect_binding] 用户 %s 绑定数据源成功：店铺 %s（京东店铺ID %s）协议 %s@%s 新签署=%v",
		user.ID, shopID, merchantID, docCode, doc.Version, signedNow)
	writeSuccess(w, map[string]interface{}{
		"binding": map[string]interface{}{
			"shopId":   shopID,
			"jdShopId": merchantID,
			"shopName": syncedName,
		},
		"signed":     true,
		"signedNow":  signedNow,
		"docCode":    docCode,
		"docVersion": doc.Version,
		"signedAt":   now.Format("2006-01-02 15:04:05"),
		"industry":   industryResult,
	})
}

// firstNonEmpty 返回第一个非空字符串（用于展示口径兜底）
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
