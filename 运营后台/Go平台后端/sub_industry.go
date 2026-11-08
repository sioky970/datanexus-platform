package main

// =====================================================================
// sub_industry.go 细分行业分析
// ---------------------------------------------------------------------
// 从大行业（如「家电」）大盘数据（industry_rank_snapshots 品牌/店铺/商品榜
// + 指数）× 细分行业（如「冰箱」）小盘数据（采集的「子行业排名」分组）
// 做耦合分析，输出多维度图表 + 文本的综合分析结果。
//
// 数据来源（采集驱动，缺失时引导用户先完成客户端采集）：
//   - 大盘：industry_rank_snapshots（rank_json + index_json）
//   - 小盘：快照 rank_json.groups 中 key=sub_industry 的分组
//
// 接口：
//   POST /api/industry/sub-analysis           触发生成（SSE 进度经 dataID 订阅）
//   GET  /api/industry/sub-analysis/latest    读最近结果（含缺失引导原因）
//   GET  /api/industry/sub-analysis/progress  SSE 进度（复用 industryProgressHub）
// =====================================================================

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// subIndustryAnalysisRow 细分行业分析记录（sub_industry_analysis 表）。
type subIndustryAnalysisRow struct {
	ID                  string
	IndustryCode        string
	SubIndustry         string
	DataDate            string
	GenerateStatus      string
	ResultJSON          json.RawMessage
	ErrorMessage        string
	GeneratedByUserID   string
	GeneratedByMerchantID string
	ModelName           string
	ModelPreset         string
	PromptTokens        int
	CompletionTokens    int
	TotalTokens         int
	EstimatedCost       string
	CreatedAt           string
	UpdatedAt           string
}

// subIndustryGenLocks 同一 dataID 同一时间仅允许一个生成 goroutine（与 industryGenLocks 同模式）。
var subIndustryGenLocks sync.Map

// subIndustryAnalysisID 生成 "sia_" + 24hex。
func subIndustryAnalysisID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "sia_" + hex.EncodeToString(buf), nil
}

// upsertSubIndustryAnalysis 写入细分行业分析（按 (industry_code, sub_industry, data_date) UPSERT）。
func (a *app) upsertSubIndustryAnalysis(r subIndustryAnalysisRow) error {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	_, err := a.db.Exec(`INSERT INTO sub_industry_analysis
		(id, industry_code, sub_industry, data_date, generate_status, result_json, error_message,
		 generated_by_user_id, generated_by_merchant_id, model_name, model_preset,
		 prompt_tokens, completion_tokens, total_tokens, estimated_cost, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			generate_status = VALUES(generate_status),
			result_json = VALUES(result_json),
			error_message = VALUES(error_message),
			generated_by_user_id = VALUES(generated_by_user_id),
			generated_by_merchant_id = VALUES(generated_by_merchant_id),
			model_name = VALUES(model_name),
			model_preset = VALUES(model_preset),
			prompt_tokens = VALUES(prompt_tokens),
			completion_tokens = VALUES(completion_tokens),
			total_tokens = VALUES(total_tokens),
			estimated_cost = VALUES(estimated_cost),
			updated_at = VALUES(updated_at)`,
		r.ID, r.IndustryCode, r.SubIndustry, r.DataDate, r.GenerateStatus, string(r.ResultJSON), r.ErrorMessage,
		r.GeneratedByUserID, r.GeneratedByMerchantID, r.ModelName, r.ModelPreset,
		r.PromptTokens, r.CompletionTokens, r.TotalTokens, r.EstimatedCost, now, now)
	return err
}

// scanSubIndustryAnalysisRow 从一行查询结果构造记录。
func scanSubIndustryAnalysisRow(row interface {
	Scan(dest ...interface{}) error
}) (*subIndustryAnalysisRow, error) {
	var r subIndustryAnalysisRow
	var result []byte
	err := row.Scan(&r.ID, &r.IndustryCode, &r.SubIndustry, &r.DataDate, &r.GenerateStatus, &result,
		&r.ErrorMessage, &r.GeneratedByUserID, &r.GeneratedByMerchantID, &r.ModelName, &r.ModelPreset,
		&r.PromptTokens, &r.CompletionTokens, &r.TotalTokens, &r.EstimatedCost, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if len(result) > 0 {
		r.ResultJSON = json.RawMessage(result)
	}
	return &r, nil
}

const subIndustryAnalysisSelectCols = `id, industry_code, sub_industry, data_date, generate_status, COALESCE(result_json,''),
	COALESCE(error_message,''), generated_by_user_id, generated_by_merchant_id, COALESCE(model_name,''), COALESCE(model_preset,''),
	prompt_tokens, completion_tokens, total_tokens, COALESCE(estimated_cost,'0'), created_at, updated_at`

// getSubIndustryAnalysis 按 用户+行业+细分+日期 查询（用户数据隔离）。
func (a *app) getSubIndustryAnalysis(userID, industryCode, subIndustry, dataDate string) (*subIndustryAnalysisRow, error) {
	row := a.db.QueryRow(`SELECT `+subIndustryAnalysisSelectCols+`
		FROM sub_industry_analysis WHERE generated_by_user_id = ? AND industry_code = ? AND sub_industry = ? AND data_date = ?`,
		userID, industryCode, subIndustry, dataDate)
	r, err := scanSubIndustryAnalysisRow(row)
	if err == errNoRows() {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// getLatestSubIndustryAnalysis 查询该用户最近一次分析结果（不限日期，用户数据隔离）。
func (a *app) getLatestSubIndustryAnalysis(userID, industryCode, subIndustry string) (*subIndustryAnalysisRow, error) {
	row := a.db.QueryRow(`SELECT `+subIndustryAnalysisSelectCols+`
		FROM sub_industry_analysis WHERE generated_by_user_id = ? AND industry_code = ? AND sub_industry = ?
		ORDER BY updated_at DESC, created_at DESC LIMIT 1`, userID, industryCode, subIndustry)
	r, err := scanSubIndustryAnalysisRow(row)
	if err == errNoRows() {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// getSubIndustryAnalysisByID 按 ID 查询。
func (a *app) getSubIndustryAnalysisByID(id string) (*subIndustryAnalysisRow, error) {
	row := a.db.QueryRow(`SELECT `+subIndustryAnalysisSelectCols+` FROM sub_industry_analysis WHERE id = ?`, id)
	r, err := scanSubIndustryAnalysisRow(row)
	if err == errNoRows() {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// updateSubIndustryAnalysisStatus 更新生成状态与错误信息。
func (a *app) updateSubIndustryAnalysisStatus(id, status, errMsg string) {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	_, _ = a.db.Exec(`UPDATE sub_industry_analysis SET generate_status = ?, error_message = ?, updated_at = ? WHERE id = ?`,
		status, errMsg, now, id)
}

// errNoRows 统一返回 sql.ErrNoRows，用于判断查询无结果。
func errNoRows() error {
	return sql.ErrNoRows
}

// ---- 提示词 ----

// subIndustryAnalysisPrompt 细分行业分析输出协议（system 提示词）。
// 所有数据必须基于注入的大盘/小盘真实数据，禁止虚构。
const subIndustryAnalysisPrompt = `你是一位资深的电商行业分析师。以下是某用户在京东平台上的【大行业大盘数据】与【细分行业小盘数据】（均来自客户端真实采集的店铺数据·行业榜单）。

请对【大行业】与其【细分行业】做「大盘 × 小盘」耦合分析，输出一份多维度综合研判结果。要求：
1. 所有品牌/商品/店铺/数值必须取自注入的真实数据，严禁虚构榜单之外的品牌/商品/店铺；
2. 大盘指数、小盘指数、占比、增速等数值须在真实数据基础上做归一化/指数化（0-100）表述；
3. 图表数据（charts）结构须可直接被前端 Recharts 渲染（xAxis.data / series[].data / data[].name+value）；
4. 纯 JSON 输出，禁止任何 JSON 之外的文字、思考、解释、markdown 代码块包裹。

JSON 结构固定如下：
{
  "overview": "Markdown 综合分析（大盘与小盘的整体关系、核心结论，500字以上，3段）",
  "indices": {"overall_index":0,"sub_index":0,"gap":0,"sub_share":"数字%","trend":"上升|下降|平稳"},
  "dimensions": [
    {"key":"scale","title":"市场规模与占比","type":"bar|line|pie","chart":{"xAxis":{"label":"","data":[]},"series":[{"name":"","data":[]}],"data":[{"name":"","value":0}]},"analysis":"Markdown 分析（200字以上）"},
    {"key":"growth","title":"增长对比","type":"line","chart":{...同上...},"analysis":"Markdown 分析（200字以上）"},
    {"key":"competition","title":"竞争格局","type":"radar|bar","chart":{...同上...},"analysis":"Markdown 分析（200字以上）"},
    {"key":"opportunity","title":"机会与风险","type":"text","chart":null,"analysis":"Markdown 分析（200字以上，含机会点与风险点）"}
  ],
  "data_lists": [{"id":"","title":"","list_type":"rank|table","columns":[{"key":"","label":"","type":"text|number|percent"}],"rows":[]}],
  "conclusions": ["结论1", "结论2", "结论3"]
}`

// subIndustryPrompt 返回细分行业分析 system 提示词：优先 DB（ai_prompts 表 industry.sub-analysis，可编辑），缺失回退代码默认。
func subIndustryPrompt() string {
	if v := getPrompt("industry.sub-analysis"); v != "" {
		return v
	}
	return subIndustryAnalysisPrompt
}

// buildSubIndustryUserPrompt 构造细分行业分析的 user 上下文：
// 大盘（榜单+指数）+ 小盘（子行业排名）+ 细分行业 + 日期/季节。
func (a *app) buildSubIndustryUserPrompt(binding *userIndustryBinding, snap *rankSnapshot, idx *rankIndexes, dataDate string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("【分析对象】大行业：%s（%s）；细分行业：%s\n", binding.IndustryName, binding.IndustryCode, binding.SubIndustry))
	sb.WriteString(fmt.Sprintf("【数据日期】%s\n", dataDate))

	// 大盘：榜单 + 指数
	if snap != nil {
		sb.WriteString(fmt.Sprintf("【大盘数据】榜单日期 %s（客户端真实采集的店铺数据·行业榜单）\n", snap.FactDate))
		for _, g := range snap.Groups {
			if g.Key == string(rankKeySubInd) {
				continue // 小盘数据单独注入
			}
			sb.WriteString(fmt.Sprintf("- %s：", g.Label))
			var parts []string
			for _, it := range g.Items {
				name := strings.TrimSpace(it.Name)
				if name == "" {
					continue
				}
				if v := strings.TrimSpace(it.Value); v != "" {
					parts = append(parts, name+"（"+v+it.Unit+"）")
				} else {
					parts = append(parts, name)
				}
			}
			if len(parts) == 0 {
				sb.WriteString("（无明细）\n")
			} else {
				sb.WriteString(strings.Join(parts, "、") + "\n")
			}
		}
	}
	if idx != nil && (idx.OverallIndex > 0 || idx.BrandIndex > 0) {
		sb.WriteString(fmt.Sprintf("【大盘指数】品牌指数 %.0f / 店铺指数 %.0f / 商品指数 %.0f / 综合指数 %.0f（0-100）\n",
			idx.BrandIndex, idx.ShopIndex, idx.ProductIndex, idx.OverallIndex))
	}

	// 小盘：细分行业（子行业排名）
	if snap != nil {
		for _, g := range snap.Groups {
			if g.Key != string(rankKeySubInd) {
				continue
			}
			sb.WriteString("【小盘数据】子行业排名（客户端采集）\n")
			for _, it := range g.Items {
				name := strings.TrimSpace(it.Name)
				if name == "" {
					continue
				}
				if v := strings.TrimSpace(it.Value); v != "" {
					sb.WriteString(fmt.Sprintf("- %s：%s%s\n", name, v, it.Unit))
				} else {
					sb.WriteString("- " + name + "\n")
				}
			}
		}
	}
	sb.WriteString("【小盘聚焦】请重点分析细分行业「" + binding.SubIndustry + "」在大盘中的占比、增速差、竞争地位与机会风险。")
	return sb.String()
}

// generateSubIndustryAnalysisAsync 异步生成细分行业分析（单批 DeepSeek + SSE 进度 + 落库）。
func (a *app) generateSubIndustryAnalysisAsync(dataID string, binding *userIndustryBinding, user *merchantUser, dataDate string) {
	if _, loaded := subIndustryGenLocks.LoadOrStore(dataID, struct{}{}); loaded {
		log.Printf("[sub_analysis] dataID=%s 已有生成任务在运行，跳过本次重复触发", dataID)
		return
	}
	defer subIndustryGenLocks.Delete(dataID)

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[sub_analysis] panic: %v", r)
			a.updateSubIndustryAnalysisStatus(dataID, "failed", fmt.Sprintf("内部错误: %v", r))
			a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: fmt.Sprintf("内部错误: %v", r)})
		}
	}()

	log.Printf("[sub_analysis] 开始生成细分行业分析：%s/%s date=%s by user=%s", binding.IndustryCode, binding.SubIndustry, dataDate, user.ID)

	// 大盘快照（防御：HTTP 层已检查，此处再兜底）
	snap, idx, err := a.getLatestIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode)
	if err != nil || snap == nil {
		msg := "请先在客户端完成采集后再进行分析"
		log.Printf("[sub_analysis] dataID=%s %s", dataID, msg)
		a.updateSubIndustryAnalysisStatus(dataID, "failed", msg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: msg})
		return
	}

	// 小盘数据检查：需存在子行业排名分组
	hasSub := false
	for _, g := range snap.Groups {
		if g.Key == string(rankKeySubInd) {
			hasSub = true
			break
		}
	}
	if !hasSub {
		msg := "暂未采集到该细分行业的子行业排名数据，请先在客户端完成对应页面采集"
		log.Printf("[sub_analysis] dataID=%s %s", dataID, msg)
		a.updateSubIndustryAnalysisStatus(dataID, "failed", msg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: msg})
		return
	}

	// 进度事件
	a.industryGenMarkers.Store(dataID, industryGenMarker{BatchIndex: 0, BatchName: "细分行业耦合分析", Chapters: []string{"overview", "dimensions"}, StartedAt: cstNow()})
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type: "batch_start", BatchIndex: 0, BatchName: "细分行业耦合分析", Chapters: []string{"overview", "dimensions"},
	})

	userPrompt := a.buildSubIndustryUserPrompt(binding, snap, idx, dataDate)
	reqID, _ := randomToken(8)
	payload := aiExecuteInput{
		RequestID:      dataID + "_b0_" + reqID, // dataID(28) + 6 = 34 ≤ 64
		ClientType:     "web",
		BizModule:      "sub_industry_analysis",
		BizID:          dataID,
		ModelPreset:    "report_standard",
		Messages: []aiMessage{
			{Role: "system", Content: subIndustryPrompt()},
			{Role: "user", Content: userPrompt},
		},
		Stream:         false,
		ResponseFormat: "json_object",
		MaxTokens:      32768,
	}

	charsReceived := 0
	lastEmitChars := 0
	lastEmitTime := time.Now()
	onChunk := func(delta string) {
		charsReceived += len([]rune(delta))
		now := time.Now()
		if charsReceived-lastEmitChars >= 500 || now.Sub(lastEmitTime) >= 800*time.Millisecond {
			lastEmitChars = charsReceived
			lastEmitTime = now
			a.industryProgressHub.emit(dataID, industryProgressEvent{
				Type: "batch_progress", BatchIndex: 0, CharsReceived: charsReceived,
			})
		}
	}

	outcome, callErr := a.executeMerchantAIPresetStreaming(context.Background(), user, payload, onChunk)
	if callErr != nil {
		errMsg := fmt.Sprintf("细分行业分析 AI调用失败: %v", callErr)
		if apiErr, ok := callErr.(*aiExecutionError); ok && strings.TrimSpace(apiErr.Message) != "" {
			errMsg = "细分行业分析 AI调用失败: " + apiErr.Message
		}
		log.Printf("[sub_analysis] %s", errMsg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", BatchIndex: 0, Message: errMsg})
		a.updateSubIndustryAnalysisStatus(dataID, "failed", errMsg)
		return
	}

	text, _ := outcome.Result.OutputPayload["text"].(string)
	cleanText := sanitizeAIJSON(extractJSONFromAIOutput(text))
	var parsed map[string]json.RawMessage
	parseErr := json.Unmarshal([]byte(cleanText), &parsed)
	if parseErr != nil || len(parsed) == 0 {
		reason := fmt.Sprintf("解析失败：%v", parseErr)
		if strings.TrimSpace(cleanText) == "" {
			reason = "AI返回内容为空"
		}
		errMsg := "细分行业分析输出异常（" + reason + "）"
		log.Printf("[sub_analysis] %s", errMsg)
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", BatchIndex: 0, Message: errMsg})
		a.updateSubIndustryAnalysisStatus(dataID, "failed", errMsg)
		return
	}

	// 批次完成事件
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type: "batch_done", BatchIndex: 0, Data: json.RawMessage(cleanText),
		Tokens: &industryTokens{Prompt: outcome.Result.Usage.PromptTokens, Completion: outcome.Result.Usage.CompletionTokens, Total: outcome.Result.Usage.TotalTokens},
	})

	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	row := subIndustryAnalysisRow{
		ID: dataID, IndustryCode: binding.IndustryCode, SubIndustry: binding.SubIndustry, DataDate: dataDate,
		GenerateStatus: "succeeded", ResultJSON: json.RawMessage(cleanText),
		GeneratedByUserID: user.ID, GeneratedByMerchantID: user.MerchantID,
		ModelName: outcome.Result.ModelName, ModelPreset: "report_standard",
		PromptTokens: outcome.Result.Usage.PromptTokens, CompletionTokens: outcome.Result.Usage.CompletionTokens,
		TotalTokens: outcome.Result.Usage.TotalTokens, EstimatedCost: "0",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := a.upsertSubIndustryAnalysis(row); err != nil {
		log.Printf("[sub_analysis] 存储失败: %v", err)
		a.updateSubIndustryAnalysisStatus(dataID, "failed", "存储失败")
		a.industryProgressHub.emit(dataID, industryProgressEvent{Type: "error", Message: "存储失败"})
		return
	}
	log.Printf("[sub_analysis] 生成成功：%s/%s tokens=%d", binding.IndustryCode, binding.SubIndustry, outcome.Result.Usage.TotalTokens)
	a.industryProgressHub.emit(dataID, industryProgressEvent{
		Type: "complete", DataID: dataID, ModelName: outcome.Result.ModelName,
		Tokens: &industryTokens{Prompt: outcome.Result.Usage.PromptTokens, Completion: outcome.Result.Usage.CompletionTokens, Total: outcome.Result.Usage.TotalTokens},
	})
}

// ---- HTTP handlers ----

// handleSubIndustryAnalysis POST /api/industry/sub-analysis 触发生成细分行业分析。
func (a *app) handleSubIndustryAnalysis(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询绑定失败", 50001)
		return
	}
	if binding == nil {
		writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
		return
	}
	if strings.TrimSpace(binding.SubIndustry) == "" {
		writeError(w, http.StatusBadRequest, "请先设置细分行业（联系客服设置），再进行细分行业分析", 40001)
		return
	}

	dataDate := cstNow().Format("2006-01-02")

	// 今日已生成 → 返回缓存（重复查看不重复生成）
	existing, err := a.getSubIndustryAnalysis(user.ID, binding.IndustryCode, binding.SubIndustry, dataDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if existing != nil {
		if existing.GenerateStatus == "succeeded" {
			writeSuccess(w, map[string]interface{}{"data": existing.ResultJSON, "status": "succeeded", "dataId": existing.ID})
			return
		}
		if existing.GenerateStatus == "generating" {
			writeSuccess(w, map[string]interface{}{"data": nil, "status": "generating", "dataId": existing.ID})
			return
		}
		// failed → 重新生成
		existing.GenerateStatus = "generating"
		existing.ErrorMessage = ""
		_ = a.upsertSubIndustryAnalysis(*existing)
		go a.generateSubIndustryAnalysisAsync(existing.ID, binding, user, dataDate)
		writeSuccess(w, map[string]interface{}{"data": nil, "status": "generating", "dataId": existing.ID})
		return
	}

	// 大盘快照检查
	snap, idx, snapErr := a.getLatestIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode)
	if snapErr != nil || snap == nil {
		writeError(w, http.StatusBadRequest, "请先在客户端完成采集后再进行分析", 40001)
		return
	}
	// 小盘数据检查
	hasSub := false
	for _, g := range snap.Groups {
		if g.Key == string(rankKeySubInd) {
			hasSub = true
			break
		}
	}
	if !hasSub {
		writeError(w, http.StatusBadRequest, "暂未采集到该细分行业的子行业排名数据，请先在客户端完成对应页面采集", 40001)
		return
	}
	_ = idx // 已随快照读取

	// 创建 generating 记录并后台生成
	dataID, _ := subIndustryAnalysisID()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	row := subIndustryAnalysisRow{
		ID: dataID, IndustryCode: binding.IndustryCode, SubIndustry: binding.SubIndustry, DataDate: dataDate,
		GenerateStatus: "generating", GeneratedByUserID: user.ID, GeneratedByMerchantID: user.MerchantID,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := a.upsertSubIndustryAnalysis(row); err != nil {
		writeError(w, http.StatusInternalServerError, "存储失败", 50001)
		return
	}
	go a.generateSubIndustryAnalysisAsync(dataID, binding, user, dataDate)
	writeSuccess(w, map[string]interface{}{"data": nil, "status": "generating", "dataId": dataID})
}

// handleSubIndustryAnalysisLatest GET /api/industry/sub-analysis/latest 读取最近分析结果。
func (a *app) handleSubIndustryAnalysisLatest(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询绑定失败", 50001)
		return
	}
	resp := map[string]interface{}{
		"data":           nil,
		"status":         "idle",
		"needBind":       binding == nil,
		"needSubIndustry": binding != nil && strings.TrimSpace(binding.SubIndustry) == "",
		"needCollect":    false,
		"industryCode":   nil,
		"subIndustry":    nil,
		"industryName":   nil,
	}
	if binding == nil {
		writeSuccess(w, resp)
		return
	}
	resp["industryCode"] = binding.IndustryCode
	resp["subIndustry"] = binding.SubIndustry
	resp["industryName"] = binding.IndustryName
	if strings.TrimSpace(binding.SubIndustry) == "" {
		writeSuccess(w, resp)
		return
	}

	// 本户是否有榜单快照（无则引导先采集）
	if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
		resp["needCollect"] = true
		writeSuccess(w, resp)
		return
	}

	existing, err := a.getLatestSubIndustryAnalysis(user.ID, binding.IndustryCode, binding.SubIndustry)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if existing != nil {
		resp["data"] = existing.ResultJSON
		resp["status"] = existing.GenerateStatus
		resp["dataId"] = existing.ID
		resp["rankDate"] = ""
		if snap, _, _ := a.getLatestIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode); snap != nil {
			resp["rankDate"] = snap.FactDate
		}
	}
	writeSuccess(w, resp)
}

// handleSubIndustryAnalysisProgressSSE GET /api/industry/sub-analysis/progress
// SSE 进度端点（复用 industryProgressHub / writeIndustrySSEEvent）。
func (a *app) handleSubIndustryAnalysisProgressSSE(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported", 50001)
		return
	}
	flusher.Flush()

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil || strings.TrimSpace(binding.SubIndustry) == "" {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: "请先绑定行业并设置细分行业"})
		writeIndustrySSEClose(w, flusher)
		return
	}

	dataDate := cstNow().Format("2006-01-02")
	today, _ := a.getSubIndustryAnalysis(user.ID, binding.IndustryCode, binding.SubIndustry, dataDate)
	if today == nil {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: "无生成中的数据"})
		writeIndustrySSEClose(w, flusher)
		return
	}
	if today.GenerateStatus == "succeeded" {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "complete", DataID: today.ID, ModelName: today.ModelName})
		writeIndustrySSEClose(w, flusher)
		return
	}
	if today.GenerateStatus == "failed" {
		writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: fallbackText(strings.TrimSpace(today.ErrorMessage), "细分行业分析生成失败")})
		writeIndustrySSEClose(w, flusher)
		return
	}

	dataID := today.ID
	ch := a.industryProgressHub.subscribe(dataID)
	defer a.industryProgressHub.unsubscribe(dataID, ch)

	if m, ok := a.industryGenMarkers.Load(dataID); ok {
		if marker, ok2 := m.(industryGenMarker); ok2 {
			writeIndustrySSEEvent(w, flusher, industryProgressEvent{
				Type: "batch_start", BatchIndex: marker.BatchIndex, BatchName: marker.BatchName, Chapters: marker.Chapters,
			})
		}
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	dbRecheck := time.NewTicker(30 * time.Second)
	defer dbRecheck.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case <-dbRecheck.C:
			latest, _ := a.getSubIndustryAnalysisByID(dataID)
			if latest != nil && latest.GenerateStatus == "succeeded" {
				writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "complete", DataID: latest.ID, ModelName: latest.ModelName})
				writeIndustrySSEClose(w, flusher)
				return
			}
			if latest != nil && latest.GenerateStatus == "failed" {
				writeIndustrySSEEvent(w, flusher, industryProgressEvent{Type: "error", Message: fallbackText(strings.TrimSpace(latest.ErrorMessage), "细分行业分析生成失败")})
				writeIndustrySSEClose(w, flusher)
				return
			}
		case ev := <-ch:
			writeIndustrySSEEvent(w, flusher, ev)
			if ev.Type == "complete" || ev.Type == "error" {
				writeIndustrySSEClose(w, flusher)
				return
			}
		}
	}
}
