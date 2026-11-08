package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// ---- 数据类型 ----

type userCostItem struct {
	ID           string          `json:"id"`
	UserID       string          `json:"userId"`
	MerchantID   string          `json:"merchantId"`
	CostDate     string          `json:"costDate"`
	CostType     string          `json:"costType"`
	CostCategory string          `json:"costCategory"`
	Amount       float64         `json:"amount"`
	Currency     string          `json:"currency"`
	Description  string          `json:"description"`
	SourceFile   string          `json:"sourceFile"`
	AnalysisID   string          `json:"analysisId"`
	RawData      json.RawMessage `json:"rawData,omitempty"`
	CreatedAt    string          `json:"createdAt"`
}

type costSummaryItem struct {
	CostType     string  `json:"costType"`
	TotalAmount  float64 `json:"totalAmount"`
	RecordCount  int     `json:"recordCount"`
	DateFrom     string  `json:"dateFrom"`
	DateTo       string  `json:"dateTo"`
}

type costDailyItem struct {
	CostDate    string  `json:"costDate"`
	TotalAmount float64 `json:"totalAmount"`
	RecordCount int     `json:"recordCount"`
}

// ---- 成本分析提示词 ----

const costAnalysisSystemPrompt = `你是一个专业的电商成本数据分析助手。你的任务是分析用户上传的成本数据文件，识别其中的成本项目和金额。

请严格按照以下 JSON 格式返回分析结果，不要添加任何额外说明：

{
  "costs": [
    {
      "cost_date": "YYYY-MM-DD",
      "cost_type": "成本类型（如：广告费/推广费/物流费/人工费/平台服务费/包装费/其他）",
      "cost_category": "成本分类（如：营销费用/运营费用/物流费用/管理费用/其他费用）",
      "amount": 1234.56,
      "currency": "CNY",
      "description": "对该笔成本的简要描述"
    }
  ],
  "unrecognized_items": [
    "无法识别或无法确定金额的数据行描述"
  ],
  "summary": "对整体成本数据的简要分析总结"
}

注意事项：
1. cost_date 必须是完整的 YYYY-MM-DD 格式日期
2. amount 必须是数字，不能包含货币符号或逗号
3. 如果无法确定某条数据的日期或金额，将其放入 unrecognized_items
4. 尽可能从文件名或内容中推断日期
5. 所有金额统一转换为 CNY（人民币）`

// costAnalysisUserUpload 成本分析-文件上传解析用户提示词模板（ai_prompts 表 cost_analysis.user-upload 存储）：
// 占位符依次为「文件名」「文件内容」。
const costAnalysisUserUpload = `请分析以下电商成本数据文件内容，提取其中的成本项目。

文件名：%s

文件内容：
%s

请严格按照 JSON 格式返回分析结果。`

// costAnalysisUserJSON 成本分析-JSON数据解析用户提示词模板（ai_prompts 表 cost_analysis.user-json 存储）：
// 占位符依次为「文件名」「表头」「数据行JSON」。
const costAnalysisUserJSON = `请分析以下电商成本数据，提取其中的成本项目。

文件名：%s
表头：%s

数据行（JSON格式）：
%s

请严格按照 JSON 格式返回分析结果。`

// ---- ID 生成 ----

func costID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "cost_" + hex.EncodeToString(buf), nil
}

func analysisID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "ca_" + hex.EncodeToString(buf), nil
}

// ---- 成本类型标准映射 ----

var costTypeKeywords = []struct {
	Keywords []string
	Type     string
	Category string
}{
	{[]string{"广告", "推广", "直通车", "快车", "钻展", "品销宝", "超级推荐", "投放", "sem", "cpc", "cpm", "ocpx"}, "广告费", "营销费用"},
	{[]string{"物流", "快递", "运费", "配送", "仓储", "发货", "包装", "打包", "运输"}, "物流费", "物流费用"},
	{[]string{"人工", "工资", "薪酬", "社保", "公积金", "提成", "奖金", "福利", "人力"}, "人工费", "管理费用"},
	{[]string{"平台服务", "技术服务", "年费", "保证金", "扣点", "佣金", "抽成", "平台"}, "平台服务费", "运营费用"},
	{[]string{"包装", "耗材", "纸箱", "胶带", "标签"}, "包装费", "物流费用"},
	{[]string{"退款", "退货", "赔付", "赔偿", "纠纷", "客诉"}, "售后成本", "运营费用"},
	{[]string{"办公", "水电", "房租", "租金", "物业", "宽带", "通讯", "差旅"}, "办公费", "管理费用"},
	{[]string{"税费", "税收", "增值税", "所得税", "附加税"}, "税费", "管理费用"},
	{[]string{"折旧", "摊销", "设备", "固定资产"}, "折旧摊销", "管理费用"},
	{[]string{"财务", "利息", "手续费", "汇兑", "银行"}, "财务费用", "管理费用"},
}

func classifyCostType(desc string) (costType, costCategory string) {
	descLower := strings.ToLower(desc)
	for _, rule := range costTypeKeywords {
		for _, kw := range rule.Keywords {
			if strings.Contains(descLower, kw) {
				return rule.Type, rule.Category
			}
		}
	}
	return "其他", "其他费用"
}

// ---- 解析 Excel 数据文本 ----

func parseCostTableFromText(text string) ([]map[string]string, error) {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return nil, fmt.Errorf("数据行不足（至少需要表头 + 1 行数据）")
	}

	// 找到第一个非空行作为表头
	headerIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("未找到有效表头")
	}

	// 分隔符检测
	delim := detectDelimiter(lines[headerIdx])
	headers := splitLine(lines[headerIdx], delim)
	if len(headers) < 2 {
		return nil, fmt.Errorf("表头列数不足（至少需要 2 列）")
	}

	// 清理表头
	for i := range headers {
		headers[i] = cleanColumnName(headers[i])
	}

	var rows []map[string]string
	for i := headerIdx + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		cols := splitLine(line, delim)
		if len(cols) < 2 {
			continue
		}
		row := make(map[string]string)
		for j, h := range headers {
			if j < len(cols) {
				row[h] = strings.TrimSpace(cols[j])
			}
		}
		// 跳过全空行
		nonEmpty := false
		for _, v := range row {
			if v != "" {
				nonEmpty = true
				break
			}
		}
		if nonEmpty {
			rows = append(rows, row)
		}
	}

	return rows, nil
}

func detectDelimiter(line string) string {
	tabCount := strings.Count(line, "\t")
	commaCount := strings.Count(line, ",")
	pipeCount := strings.Count(line, "|")
	semicolonCount := strings.Count(line, ";")

	max := tabCount
	delim := "\t"
	if commaCount > max {
		max = commaCount
		delim = ","
	}
	if pipeCount > max {
		max = pipeCount
		delim = "|"
	}
	if semicolonCount > max {
		delim = ";"
	}
	return delim
}

func splitLine(line, delim string) []string {
	var cols []string
	if delim == "\t" {
		cols = strings.Split(line, "\t")
	} else {
		cols = strings.Split(line, delim)
	}
	result := make([]string, 0, len(cols))
	for _, c := range cols {
		result = append(result, strings.TrimSpace(c))
	}
	return result
}

func cleanColumnName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, `"'「」【】《》（）`)
	name = strings.TrimSpace(name)
	return name
}

// ---- 从 Excel 文本行提取成本数据 ----

func extractCostsFromRows(rows []map[string]string, fileName string) ([]userCostItem, []string) {
	var items []userCostItem
	var unrecognized []string

	for _, row := range rows {
		dateStr := findDateField(row)
		amountStr := findAmountField(row)
		descStr := findDescriptionField(row)

		// 尝试从其他未匹配的列获取信息
		if descStr == "" {
			for k, v := range row {
				if v != "" && !isCommonField(k) {
					descStr = v
					break
				}
			}
		}

		if dateStr == "" || amountStr == "" {
			rowDesc := fmt.Sprintf("%v", row)
			if len(rowDesc) > 200 {
				rowDesc = rowDesc[:200] + "..."
			}
			unrecognized = append(unrecognized, fmt.Sprintf("缺少日期或金额：%s", rowDesc))
			continue
		}

		// 解析日期
		parsedDate, err := parseDateField(dateStr)
		if err != nil {
			unrecognized = append(unrecognized, fmt.Sprintf("日期格式无法识别：%s", dateStr))
			continue
		}

		// 解析金额
		amount, err := parseAmount(amountStr)
		if err != nil {
			unrecognized = append(unrecognized, fmt.Sprintf("金额格式无法识别：%s（原始行：%s）", amountStr, truncateMap(row, 150)))
			continue
		}

		costType, costCategory := classifyCostType(descStr)

		id, _ := costID()
		rawJSON, _ := json.Marshal(row)
		item := userCostItem{
			ID:           id,
			CostDate:     parsedDate.Format("2006-01-02"),
			CostType:     costType,
			CostCategory: costCategory,
			Amount:       amount,
			Currency:     "CNY",
			Description:  descStr,
			SourceFile:   fileName,
			RawData:      rawJSON,
			CreatedAt:    time.Now().UTC().Format("2006-01-02 15:04:05"),
		}
		items = append(items, item)
	}

	return items, unrecognized
}

func findDateField(row map[string]string) string {
	dateKeywords := []string{"日期", "时间", "date", "day", "日", "年月", "期间", "账期", "周期"}
	for _, kw := range dateKeywords {
		for k, v := range row {
			if strings.Contains(strings.ToLower(k), strings.ToLower(kw)) && v != "" {
				return v
			}
		}
	}
	return ""
}

func findAmountField(row map[string]string) string {
	amountKeywords := []string{"金额", "费用", "成本", "花费", "支出", "金额(元)", "金额（元）", "总额", "总计",
		"amount", "cost", "fee", "spend", "price", "money", "expense", "total"}
	for _, kw := range amountKeywords {
		for k, v := range row {
			if strings.Contains(strings.ToLower(k), strings.ToLower(kw)) && v != "" {
				return v
			}
		}
	}
	// 尝试找第一个数值列
	for _, v := range row {
		if v != "" && isNumeric(v) {
			return v
		}
	}
	return ""
}

func findDescriptionField(row map[string]string) string {
	descKeywords := []string{"说明", "描述", "备注", "项目", "名称", "用途", "明细", "内容", "费用项目",
		"description", "desc", "note", "remark", "name", "item", "detail", "title"}
	for _, kw := range descKeywords {
		for k, v := range row {
			if strings.Contains(strings.ToLower(k), strings.ToLower(kw)) && v != "" {
				return v
			}
		}
	}
	return ""
}

func isCommonField(k string) bool {
	commonFields := []string{"序号", "编号", "id", "no", "序号", "行号", "row", "列"}
	for _, cf := range commonFields {
		if strings.EqualFold(k, cf) {
			return true
		}
	}
	return false
}

func isNumeric(s string) bool {
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, "-", "")
	_, err := fmt.Sscanf(s, "%f", new(float64))
	return err == nil && s != ""
}

var datePatterns = []struct {
	Pattern string
	Format  string
}{
	{`^\d{4}-\d{1,2}-\d{1,2}$`, "2006-1-2"},
	{`^\d{4}/\d{1,2}/\d{1,2}$`, "2006/1/2"},
	{`^\d{4}\.\d{1,2}\.\d{1,2}$`, "2006.1.2"},
	{`^\d{4}年\d{1,2}月\d{1,2}日$`, "2006年1月2日"},
	{`^\d{4}\d{2}\d{2}$`, "20060102"},
}

func parseDateField(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, dp := range datePatterns {
		matched, _ := regexp.MatchString(dp.Pattern, s)
		if matched {
			t, err := time.Parse(dp.Format, s)
			if err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date format: %s", s)
}

func parseAmount(s string) (float64, error) {
	s = strings.TrimSpace(s)
	// 移除货币符号和千位分隔符
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "¥", "")
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, "￥", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "+", "")
	if s == "" || s == "-" || s == "—" || s == "--" {
		return 0, fmt.Errorf("empty amount")
	}
	// 处理括号表示的负数如 (123.45)
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		s = "-" + strings.Trim(s, "()")
	}
	var amount float64
	if _, err := fmt.Sscanf(s, "%f", &amount); err != nil {
		return 0, err
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, fmt.Errorf("invalid amount")
	}
	return amount, nil
}

func truncateMap(m map[string]string, maxLen int) string {
	bytes, _ := json.Marshal(m)
	s := string(bytes)
	if len(s) > maxLen {
		s = s[:maxLen] + "..."
	}
	return s
}

// ---- 数据库操作 ----

func (a *app) createUserCost(item userCostItem) error {
	_, err := a.db.Exec(`
		INSERT INTO user_costs (id, user_id, merchant_id, cost_date, cost_type, cost_category, amount, currency, description, source_file, analysis_id, raw_data, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, item.ID, item.UserID, item.MerchantID, item.CostDate, item.CostType, item.CostCategory, item.Amount, item.Currency, item.Description, item.SourceFile, item.AnalysisID, string(item.RawData), item.CreatedAt)
	return err
}

func (a *app) batchCreateUserCosts(items []userCostItem) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO user_costs (id, user_id, merchant_id, cost_date, cost_type, cost_category, amount, currency, description, source_file, analysis_id, raw_data, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range items {
		if _, err := stmt.Exec(item.ID, item.UserID, item.MerchantID, item.CostDate, item.CostType, item.CostCategory, item.Amount, item.Currency, item.Description, item.SourceFile, item.AnalysisID, string(item.RawData), item.CreatedAt); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (a *app) listUserCosts(userID, merchantID, shopID string, dateFrom, dateTo string, costType string, page, pageSize int) ([]userCostItem, int, error) {
	where := []string{"uc.user_id = ?"}
	args := []interface{}{userID}

	if merchantID != "" {
		where = append(where, "uc.merchant_id = ?")
		args = append(args, merchantID)
	}
	if dateFrom != "" {
		where = append(where, "uc.cost_date >= ?")
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		where = append(where, "uc.cost_date <= ?")
		args = append(args, dateTo)
	}
	if costType != "" {
		where = append(where, "uc.cost_type = ?")
		args = append(args, costType)
	}

	whereClause := strings.Join(where, " AND ")

	// 查询总数
	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM user_costs uc WHERE %s", whereClause)
	if err := a.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// 分页查询
	offset := (page - 1) * pageSize
	query := fmt.Sprintf(`
		SELECT uc.id, uc.user_id, uc.merchant_id, uc.cost_date, uc.cost_type, uc.cost_category, uc.amount, uc.currency, 
		       COALESCE(uc.description, ''), COALESCE(uc.source_file, ''), COALESCE(uc.analysis_id, ''), uc.raw_data, uc.created_at
		FROM user_costs uc
		WHERE %s
		ORDER BY uc.cost_date DESC, uc.created_at DESC
		LIMIT ? OFFSET ?
	`, whereClause)
	args = append(args, pageSize, offset)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []userCostItem
	for rows.Next() {
		var item userCostItem
		var rawData sql.NullString
		var desc, sourceFile, analysisID sql.NullString
		if err := rows.Scan(&item.ID, &item.UserID, &item.MerchantID, &item.CostDate, &item.CostType, &item.CostCategory, &item.Amount, &item.Currency, &desc, &sourceFile, &analysisID, &rawData, &item.CreatedAt); err != nil {
			return nil, 0, err
		}
		item.Description = desc.String
		item.SourceFile = sourceFile.String
		item.AnalysisID = analysisID.String
		if rawData.Valid {
			item.RawData = json.RawMessage(rawData.String)
		}
		items = append(items, item)
	}

	return items, total, nil
}

func (a *app) sumUserCostsByType(userID, merchantID string, dateFrom, dateTo string) ([]costSummaryItem, error) {
	where := []string{"user_id = ?"}
	args := []interface{}{userID}

	if merchantID != "" {
		where = append(where, "merchant_id = ?")
		args = append(args, merchantID)
	}
	if dateFrom != "" {
		where = append(where, "cost_date >= ?")
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		where = append(where, "cost_date <= ?")
		args = append(args, dateTo)
	}

	whereClause := strings.Join(where, " AND ")
	query := fmt.Sprintf(`
		SELECT cost_type, SUM(amount) as total_amount, COUNT(*) as record_count, 
		       MIN(cost_date) as date_from, MAX(cost_date) as date_to
		FROM user_costs
		WHERE %s
		GROUP BY cost_type
		ORDER BY total_amount DESC
	`, whereClause)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []costSummaryItem
	for rows.Next() {
		var item costSummaryItem
		if err := rows.Scan(&item.CostType, &item.TotalAmount, &item.RecordCount, &item.DateFrom, &item.DateTo); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) sumUserCostsDaily(userID, merchantID string, dateFrom, dateTo string) ([]costDailyItem, error) {
	where := []string{"user_id = ?"}
	args := []interface{}{userID}

	if merchantID != "" {
		where = append(where, "merchant_id = ?")
		args = append(args, merchantID)
	}
	if dateFrom != "" {
		where = append(where, "cost_date >= ?")
		args = append(args, dateFrom)
	}
	if dateTo != "" {
		where = append(where, "cost_date <= ?")
		args = append(args, dateTo)
	}

	whereClause := strings.Join(where, " AND ")
	query := fmt.Sprintf(`
		SELECT cost_date, SUM(amount) as total_amount, COUNT(*) as record_count
		FROM user_costs
		WHERE %s
		GROUP BY cost_date
		ORDER BY cost_date ASC
	`, whereClause)

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []costDailyItem
	for rows.Next() {
		var item costDailyItem
		if err := rows.Scan(&item.CostDate, &item.TotalAmount, &item.RecordCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// ---- AI 分析回调 ----

type costAnalysisAICallback struct {
	app *app
}

func (c *costAnalysisAICallback) analyzeCostData(prompt string, user *merchantUser) (string, error) {
	sysPrompt := getPrompt("cost_analysis.system")
	payload := aiExecuteInput{
		Prompt:      prompt,
		ModelPreset: "report_standard", // 使用报告标准模式，适合分析任务
		BizModule:   "cost_analysis",
		Stream:      false,
	}
	if strings.TrimSpace(sysPrompt) != "" {
		// 系统提示词由 ai_prompts 表 cost_analysis.system 提供（DB 缺失时回退 costAnalysisSystemPrompt）
		payload.Messages = []aiMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: prompt},
		}
		payload.Prompt = ""
	}
	if err := normalizeAIExecutePayload(&payload); err != nil {
		return "", err
	}

	outcome, err := c.app.executeMerchantAIPreset(context.Background(), user, payload)
	if err != nil {
		return "", err
	}

	text, _ := outcome.Result.OutputPayload["text"].(string)
	return text, nil
}

// ---- HTTP 处理器 ----

// ---- JSON 上传处理器（前端已解析 Excel）----

func (a *app) handleCostAnalysisUploadJSON(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		FileName string                 `json:"fileName"`
		Headers  []string               `json:"headers"`
		Rows     []map[string]string `json:"rows"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "无效的请求数据", 40001)
		return
	}

	if len(payload.Rows) == 0 {
		writeError(w, http.StatusBadRequest, "没有数据行", 40002)
		return
	}

	// 生成分析ID
	aid, _ := analysisID()

	// 本地规则解析
	items, unrecognized := extractCostsFromRows(payload.Rows, payload.FileName)

	// 如果本地解析失败，尝试 AI 分析
	if len(items) == 0 {
		// 构造 JSON 提示
		rowJSON, _ := json.Marshal(payload.Rows)
		aiPrompt := getPromptf("cost_analysis.user-json", payload.FileName, strings.Join(payload.Headers, ", "), truncateText(string(rowJSON), 30000))

		callback := &costAnalysisAICallback{app: a}
		aiResult, aiErr := callback.analyzeCostData(aiPrompt, user)
		if aiErr != nil {
			log.Printf("[cost_analysis] AI 分析失败：%v", aiErr)
			writeError(w, http.StatusBadGateway, fmt.Sprintf("AI 分析失败：%v", aiErr), 50021)
			return
		}

		// 解析 AI 返回的 JSON
		var aiResponse struct {
			Costs []struct {
				CostDate     string  `json:"cost_date"`
				CostType     string  `json:"cost_type"`
				CostCategory string  `json:"cost_category"`
				Amount       float64 `json:"amount"`
				Description  string  `json:"description"`
			} `json:"costs"`
			Unrecognized []string `json:"unrecognized"`
		}
		jsonText := extractJSONFromText(aiResult)
		if parseErr := json.Unmarshal([]byte(jsonText), &aiResponse); parseErr != nil {
			// AI 输出容错重试（裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
			if parseErr2 := json.Unmarshal([]byte(cleanIndustryJSONText(jsonText)), &aiResponse); parseErr2 != nil {
				log.Printf("[cost_analysis] AI 返回结果解析失败：%v", parseErr2)
				writeError(w, http.StatusBadGateway, "AI 返回结果解析失败", 50022)
				return
			}
		}

		for _, c := range aiResponse.Costs {
			id, _ := costID()
			items = append(items, userCostItem{
				ID:           id,
				UserID:       user.ID,
				MerchantID:   user.MerchantID,
				CostDate:     c.CostDate,
				CostType:     c.CostType,
				CostCategory: c.CostCategory,
				Amount:       c.Amount,
				Currency:     "CNY",
				Description:  c.Description,
				SourceFile:   payload.FileName,
				AnalysisID:   aid,
				CreatedAt:    time.Now().UTC().Format("2006-01-02 15:04:05"),
			})
		}
		unrecognized = append(unrecognized, aiResponse.Unrecognized...)
	}

	// 写入数据库
	if len(items) > 0 {
		for i := range items {
			if items[i].UserID == "" {
				items[i].UserID = user.ID
			}
			if items[i].MerchantID == "" {
				items[i].MerchantID = user.MerchantID
			}
			if items[i].AnalysisID == "" {
				items[i].AnalysisID = aid
			}
		}

		if err := a.batchCreateUserCosts(items); err != nil {
			log.Printf("[cost_analysis] 批量写入成本数据失败：%v", err)
			writeError(w, http.StatusInternalServerError, "数据写入失败", 50001)
			return
		}
	}

	// 汇总统计
	totalAmount := 0.0
	typeCount := make(map[string]float64)
	for _, item := range items {
		totalAmount += item.Amount
		typeCount[item.CostType] += item.Amount
	}

	typeSummary := make([]map[string]interface{}, 0)
	for ct, amt := range typeCount {
		typeSummary = append(typeSummary, map[string]interface{}{
			"costType": ct,
			"amount":   round2(amt),
		})
	}

	writeSuccess(w, map[string]interface{}{
		"analysisId":   aid,
		"totalRecords": len(items),
		"totalAmount":  round2(totalAmount),
		"typeSummary":  typeSummary,
		"unrecognized": unrecognized,
		"items":        items,
	})
}

func (a *app) handleCostAnalysisList(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	q := r.URL.Query()
	dateFrom := strings.TrimSpace(q.Get("dateFrom"))
	dateTo := strings.TrimSpace(q.Get("dateTo"))
	costType := strings.TrimSpace(q.Get("costType"))
	page, _ := parseIntParam(q.Get("page"), 1)
	pageSize, _ := parseIntParam(q.Get("pageSize"), 50)

	shopID := strings.TrimSpace(q.Get("shopId"))

	items, total, err := a.listUserCosts(user.ID, user.MerchantID, shopID, dateFrom, dateTo, costType, page, pageSize)
	if err != nil {
		log.Printf("[cost_analysis] 查询成本列表失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	if items == nil {
		items = []userCostItem{}
	}

	pageCount := 0
	if total > 0 {
		pageCount = (total + pageSize - 1) / pageSize
	}

	writeSuccess(w, map[string]interface{}{
		"rows": items,
		"pagination": map[string]int{
			"page":      page,
			"pageSize":  pageSize,
			"total":     total,
			"pageCount": pageCount,
		},
	})
}

func (a *app) handleCostAnalysisSummary(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	q := r.URL.Query()
	dateFrom := strings.TrimSpace(q.Get("dateFrom"))
	dateTo := strings.TrimSpace(q.Get("dateTo"))

	// 按类型汇总
	typeSummary, err := a.sumUserCostsByType(user.ID, user.MerchantID, dateFrom, dateTo)
	if err != nil {
		log.Printf("[cost_analysis] 类型汇总失败：%v", err)
		writeError(w, http.StatusInternalServerError, "汇总查询失败", 50001)
		return
	}

	// 按日汇总
	dailySummary, err := a.sumUserCostsDaily(user.ID, user.MerchantID, dateFrom, dateTo)
	if err != nil {
		log.Printf("[cost_analysis] 每日汇总失败：%v", err)
		writeError(w, http.StatusInternalServerError, "汇总查询失败", 50001)
		return
	}

	// 计算总金额
	totalAmount := 0.0
	for _, item := range typeSummary {
		totalAmount += item.TotalAmount
	}

	if typeSummary == nil {
		typeSummary = []costSummaryItem{}
	}
	if dailySummary == nil {
		dailySummary = []costDailyItem{}
	}

	writeSuccess(w, map[string]interface{}{
		"totalAmount": round2(totalAmount),
		"typeSummary": typeSummary,
		"dailySummary": dailySummary,
	})
}

// ---- 手动录入成本 ----

func (a *app) handleCostManualCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		Items []struct {
			CostDate     string  `json:"costDate"`
			CostType     string  `json:"costType"`
			CostCategory string  `json:"costCategory"`
			Amount       float64 `json:"amount"`
			Description  string  `json:"description"`
		} `json:"items"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "无效的请求数据", 40001)
		return
	}

	if len(payload.Items) == 0 {
		writeError(w, http.StatusBadRequest, "至少需要一条成本明细", 40002)
		return
	}

	aid, _ := analysisID()
	now := time.Now().UTC().Format("2006-01-02 15:04:05")

	var costItems []userCostItem
	for _, item := range payload.Items {
		if item.CostDate == "" || item.Amount == 0 {
			continue
		}
		costType := item.CostType
		costCategory := item.CostCategory
		if costType == "" {
			costType, costCategory = classifyCostType(item.Description)
		}
		if costCategory == "" {
			_, costCategory = classifyCostType(item.Description)
		}
		id, _ := costID()
		costItems = append(costItems, userCostItem{
			ID:           id,
			UserID:       user.ID,
			MerchantID:   user.MerchantID,
			CostDate:     item.CostDate,
			CostType:     costType,
			CostCategory: costCategory,
			Amount:       item.Amount,
			Currency:     "CNY",
			Description:  item.Description,
			SourceFile:   "manual",
			AnalysisID:   aid,
			RawData:      json.RawMessage(`{}`),
			CreatedAt:    now,
		})
	}

	if len(costItems) == 0 {
		writeError(w, http.StatusBadRequest, "没有有效的成本记录（日期和金额不能为空）", 40002)
		return
	}

	if err := a.batchCreateUserCosts(costItems); err != nil {
		log.Printf("[cost_manual] 批量写入失败：%v", err)
		writeError(w, http.StatusInternalServerError, "数据写入失败", 50001)
		return
	}

	totalAmount := 0.0
	for _, item := range costItems {
		totalAmount += item.Amount
	}

	writeSuccess(w, map[string]interface{}{
		"totalRecords": len(costItems),
		"totalAmount":  round2(totalAmount),
		"items":        costItems,
	})
}

// ---- 成本路由分发（DELETE /api/costs/{id}）----

func (a *app) handleCostRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/costs/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "cost route not found", 40004)
		return
	}

	// DELETE /api/costs/{id}
	if r.Method == http.MethodDelete {
		a.handleCostDelete(w, r, user, trimmed)
		return
	}

	writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
}

// ---- 删除单条成本 ----

func (a *app) handleCostDelete(w http.ResponseWriter, r *http.Request, user *merchantUser, costItemID string) {
	if costItemID == "" {
		writeError(w, http.StatusBadRequest, "缺少成本记录ID", 40001)
		return
	}

	// 验证该记录属于当前用户
	var ownerUserID string
	err := a.db.QueryRow("SELECT user_id FROM user_costs WHERE id = ?", costItemID).Scan(&ownerUserID)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "成本记录不存在", 40004)
		return
	}
	if err != nil {
		log.Printf("[cost_delete] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}
	if ownerUserID != user.ID {
		writeError(w, http.StatusForbidden, "无权删除此记录", 40003)
		return
	}

	_, err = a.db.Exec("DELETE FROM user_costs WHERE id = ? AND user_id = ?", costItemID, user.ID)
	if err != nil {
		log.Printf("[cost_delete] 删除失败：%v", err)
		writeError(w, http.StatusInternalServerError, "删除失败", 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{"deleted": true})
}

// ---- 工具函数 ----

func parseExcelToText(content []byte) (string, error) {
	// 使用 excelize 库解析 xlsx 文件
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		// 如果 excelize 解析失败，可能是 csv 或其他格式，尝试作为文本处理
		text := string(content)
		if strings.TrimSpace(text) != "" {
			return text, nil
		}
		return "", fmt.Errorf("无法解析 Excel 文件：%v", err)
	}
	defer f.Close()

	// 获取第一个工作表
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("Excel 文件没有工作表")
	}

	var lines []string
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return "", fmt.Errorf("读取工作表失败：%v", err)
	}

	for _, row := range rows {
		// 用制表符连接每个单元格
		line := strings.Join(row, "\t")
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n"), nil
}

func extractPrintableASCII(s string) string {
	var result []rune
	for _, r := range s {
		if r >= 32 && r <= 126 || r == '\n' || r == '\t' || r == '\r' {
			result = append(result, r)
		}
	}
	return string(result)
}

func extractJSONFromText(text string) string {
	start := strings.Index(text, "{")
	if start < 0 {
		return text
	}
	depth := 0
	for i := start; i < len(text); i++ {
		if text[i] == '{' {
			depth++
		} else if text[i] == '}' {
			depth--
			if depth == 0 {
				return text[start : i+1]
			}
		}
	}
	return text
}

func extractCodeBlock(text string) string {
	re := regexp.MustCompile("```(?:json)?\n?([\\s\\S]*?)```")
	matches := re.FindStringSubmatch(text)
	if len(matches) >= 2 {
		return strings.TrimSpace(matches[1])
	}
	return text
}

func truncateText(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}

func parseIntParam(s string, defaultVal int) (int, error) {
	if s == "" {
		return defaultVal, nil
	}
	val, err := fmt.Sscanf(s, "%d", &defaultVal)
	if err != nil || val == 0 {
		return defaultVal, nil
	}
	return defaultVal, nil
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}