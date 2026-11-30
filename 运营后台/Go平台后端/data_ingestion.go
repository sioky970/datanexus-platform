package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type dataFieldMappingItem struct {
	ID                string `json:"id"`
	SourceType        string `json:"sourceType"`
	SourceFieldName   string `json:"sourceFieldName"`
	StandardFieldName string `json:"standardFieldName"`
	DataType          string `json:"dataType"`
	TransformRule     string `json:"transformRule"`
	IsRequired        bool   `json:"isRequired"`
	IsKept            bool   `json:"isKept"`
	CreatedAt         string `json:"createdAt,omitempty"`
	UpdatedAt         string `json:"updatedAt,omitempty"`
}

type dataFieldMappingSeed struct {
	ID                string
	SourceType        string
	SourceFieldName   string
	StandardFieldName string
	DataType          string
	TransformRule     string
	IsRequired        bool
	IsKept            bool
}

func defaultDataFieldMappings() []dataFieldMappingSeed {
	return []dataFieldMappingSeed{
		{ID: "dfm-1", SourceType: "common", SourceFieldName: "日期", StandardFieldName: "fact_date", DataType: "date", TransformRule: "date", IsRequired: true, IsKept: true},
		{ID: "dfm-2", SourceType: "common", SourceFieldName: "统计日期", StandardFieldName: "fact_date", DataType: "date", TransformRule: "date", IsRequired: true, IsKept: true},
		{ID: "dfm-3", SourceType: "common", SourceFieldName: "店铺名称", StandardFieldName: "shop_name", DataType: "string", TransformRule: "text_trim", IsKept: true},
		{ID: "dfm-4", SourceType: "common", SourceFieldName: "店铺", StandardFieldName: "shop_name", DataType: "string", TransformRule: "text_trim", IsKept: true},
		{ID: "dfm-5", SourceType: "report_analysis", SourceFieldName: "销售额", StandardFieldName: "sales_amount", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-6", SourceType: "report_analysis", SourceFieldName: "下单金额", StandardFieldName: "sales_amount", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-7", SourceType: "report_analysis", SourceFieldName: "订单量", StandardFieldName: "order_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-8", SourceType: "report_analysis", SourceFieldName: "订单数", StandardFieldName: "order_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-9", SourceType: "report_analysis", SourceFieldName: "点击量", StandardFieldName: "click_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-10", SourceType: "report_analysis", SourceFieldName: "展现量", StandardFieldName: "impression_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-11", SourceType: "report_analysis", SourceFieldName: "加购量", StandardFieldName: "cart_add_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-12", SourceType: "report_analysis", SourceFieldName: "评论数", StandardFieldName: "review_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-13", SourceType: "report_analysis", SourceFieldName: "评分", StandardFieldName: "rating", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-14", SourceType: "report_analysis", SourceFieldName: "SKU编码", StandardFieldName: "sku_code", DataType: "string", TransformRule: "text_trim", IsKept: true},
		{ID: "dfm-15", SourceType: "report_analysis", SourceFieldName: "SKU名称", StandardFieldName: "sku_name", DataType: "string", TransformRule: "text_trim", IsKept: true},
		{ID: "dfm-16", SourceType: "ad_analysis", SourceFieldName: "消耗", StandardFieldName: "ad_cost", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-17", SourceType: "ad_analysis", SourceFieldName: "花费", StandardFieldName: "ad_cost", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-18", SourceType: "ad_analysis", SourceFieldName: "点击量", StandardFieldName: "click_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-19", SourceType: "ad_analysis", SourceFieldName: "展现量", StandardFieldName: "impression_count", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-20", SourceType: "ad_analysis", SourceFieldName: "点击率", StandardFieldName: "ctr", DataType: "number", TransformRule: "percent_decimal", IsKept: true},
		{ID: "dfm-21", SourceType: "ad_analysis", SourceFieldName: "转化率", StandardFieldName: "cvr", DataType: "number", TransformRule: "percent_decimal", IsKept: true},
		{ID: "dfm-22", SourceType: "ad_analysis", SourceFieldName: "ROI", StandardFieldName: "roi", DataType: "number", TransformRule: "number", IsKept: true},
		{ID: "dfm-23", SourceType: "ad_analysis", SourceFieldName: "广告计划", StandardFieldName: "campaign_name", DataType: "string", TransformRule: "text_trim", IsKept: true},
		{ID: "dfm-24", SourceType: "ad_analysis", SourceFieldName: "关键词", StandardFieldName: "keyword", DataType: "string", TransformRule: "text_trim", IsKept: true},
	}
}

func normalizeDataIngestionSourceType(value string) string {
	switch strings.TrimSpace(value) {
	case "report_analysis", "ad_analysis", "keyword_analysis", "sku_analysis", "review_analysis":
		return strings.TrimSpace(value)
	default:
		if strings.TrimSpace(value) == "" {
			return "report_analysis"
		}
		return "report_analysis"
	}
}

func normalizeDataIngestionTriggerType(value string) string {
	switch strings.TrimSpace(value) {
	case "desktop_upload", "desktop_collect", "manual_upload", "api_push":
		return strings.TrimSpace(value)
	default:
		if strings.TrimSpace(value) == "" {
			return "desktop_upload"
		}
		return "desktop_upload"
	}
}

func normalizeFieldKey(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	replacer := strings.NewReplacer(" ", "", "_", "", "-", "", "\t", "", "\n", "")
	return replacer.Replace(value)
}

func inferFactTypeBySourceType(sourceType string) string {
	switch normalizeDataIngestionSourceType(sourceType) {
	case "ad_analysis":
		return "ad_daily_fact"
	case "keyword_analysis":
		return "keyword_daily_fact"
	case "sku_analysis":
		return "sku_daily_fact"
	case "review_analysis":
		return "review_daily_fact"
	default:
		return "shop_daily_fact"
	}
}

func isDataIngestionDimensionField(field string) bool {
	switch field {
	case "shop_name", "sku_code", "sku_name", "campaign_name", "keyword":
		return true
	default:
		return false
	}
}

func isDataIngestionMetricField(field string) bool {
	switch field {
	case "sales_amount", "order_count", "click_count", "impression_count", "ad_cost", "roi", "ctr", "cvr", "cart_add_count", "rating", "review_count":
		return true
	default:
		return false
	}
}

func applyDataTransform(value interface{}, rule string) interface{} {
	text := strings.TrimSpace(toStringLoose(value))
	switch rule {
	case "number":
		text = strings.ReplaceAll(text, ",", "")
		text = strings.ReplaceAll(text, "￥", "")
		text = strings.ReplaceAll(text, "¥", "")
		return parseFloatLoose(text)
	case "percent_decimal":
		text = strings.TrimSuffix(text, "%")
		text = strings.ReplaceAll(text, ",", "")
		number := parseFloatLoose(text)
		if strings.Contains(toStringLoose(value), "%") {
			return number / 100
		}
		if number > 1 {
			return number / 100
		}
		return number
	case "date":
		return parseTimeLoose(text).Format("2006-01-02")
	default:
		return text
	}
}

func parseCSVRows(data []byte) ([]string, []map[string]interface{}, error) {
	reader := csv.NewReader(strings.NewReader(string(data)))
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return []string{}, []map[string]interface{}{}, nil
	}
	headers := make([]string, 0, len(rows[0]))
	for _, item := range rows[0] {
		headers = append(headers, strings.TrimSpace(item))
	}
	parsedRows := make([]map[string]interface{}, 0, len(rows)-1)
	for _, row := range rows[1:] {
		entry := map[string]interface{}{}
		for index, header := range headers {
			if header == "" {
				continue
			}
			value := ""
			if index < len(row) {
				value = strings.TrimSpace(row[index])
			}
			entry[header] = value
		}
		if len(entry) > 0 {
			parsedRows = append(parsedRows, entry)
		}
	}
	return headers, parsedRows, nil
}

func parseJSONRows(data []byte) ([]string, []map[string]interface{}, error) {
	var listPayload []map[string]interface{}
	if err := json.Unmarshal(data, &listPayload); err == nil {
		return collectJSONHeaders(listPayload), listPayload, nil
	}

	var objectPayload map[string]interface{}
	if err := json.Unmarshal(data, &objectPayload); err != nil {
		return nil, nil, err
	}
	if rowsValue, ok := objectPayload["rows"]; ok {
		if rowsBytes, err := json.Marshal(rowsValue); err == nil {
			var rows []map[string]interface{}
			if err := json.Unmarshal(rowsBytes, &rows); err == nil {
				return collectJSONHeaders(rows), rows, nil
			}
		}
	}
	return collectJSONHeaders([]map[string]interface{}{objectPayload}), []map[string]interface{}{objectPayload}, nil
}

func collectJSONHeaders(rows []map[string]interface{}) []string {
	seen := map[string]struct{}{}
	headers := make([]string, 0)
	for _, row := range rows {
		for key := range row {
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			headers = append(headers, key)
		}
	}
	sort.Strings(headers)
	return headers
}

func parseDataIngestionAsset(fileName string, content []byte) ([]string, []map[string]interface{}, string, error) {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".csv":
		headers, rows, err := parseCSVRows(content)
		return headers, rows, "csv", err
	case ".json":
		headers, rows, err := parseJSONRows(content)
		return headers, rows, "json", err
	default:
		text := trimAIText(string(content), 16000)
		return []string{"text_content"}, []map[string]interface{}{{"text_content": text}}, "text", nil
	}
}

func (a *app) loadDataFieldMappings(sourceType string) ([]dataFieldMappingItem, error) {
	rows, err := a.db.Query(`SELECT id, source_type, source_field_name, standard_field_name, data_type, transform_rule, is_required, is_kept, created_at, updated_at
		FROM data_field_mappings WHERE source_type IN ('common', ?) ORDER BY source_type ASC, source_field_name ASC`, sourceType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]dataFieldMappingItem, 0)
	for rows.Next() {
		var (
			item                 dataFieldMappingItem
			isRequired, isKept   int
			createdAt, updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.SourceType, &item.SourceFieldName, &item.StandardFieldName, &item.DataType, &item.TransformRule, &isRequired, &isKept, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.IsRequired = isRequired == 1
		item.IsKept = isKept == 1
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, nil
}

func buildDataMappingIndex(items []dataFieldMappingItem) map[string]dataFieldMappingItem {
	index := make(map[string]dataFieldMappingItem, len(items))
	for _, item := range items {
		index[normalizeFieldKey(item.SourceFieldName)] = item
	}
	return index
}

func normalizeDataFieldMappingPayload(payload *dataFieldMappingItem) error {
	payload.SourceType = normalizeDataIngestionSourceType(payload.SourceType)
	payload.SourceFieldName = strings.TrimSpace(payload.SourceFieldName)
	payload.StandardFieldName = strings.TrimSpace(payload.StandardFieldName)
	payload.DataType = fallbackText(strings.TrimSpace(payload.DataType), "string")
	payload.TransformRule = fallbackText(strings.TrimSpace(payload.TransformRule), "text_trim")
	if payload.SourceFieldName == "" || payload.StandardFieldName == "" {
		return fmt.Errorf("sourceFieldName and standardFieldName are required")
	}
	return nil
}

func (a *app) listAdminDataFieldMappings(sourceType string) ([]dataFieldMappingItem, error) {
	query := `SELECT id, source_type, source_field_name, standard_field_name, data_type, transform_rule, is_required, is_kept, created_at, updated_at
		FROM data_field_mappings WHERE 1=1`
	args := make([]interface{}, 0, 1)
	if strings.TrimSpace(sourceType) != "" {
		query += ` AND source_type = ?`
		args = append(args, normalizeDataIngestionSourceType(sourceType))
	}
	query += ` ORDER BY source_type ASC, source_field_name ASC LIMIT 300`
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]dataFieldMappingItem, 0)
	for rows.Next() {
		var (
			item                 dataFieldMappingItem
			isRequired, isKept   int
			createdAt, updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.SourceType, &item.SourceFieldName, &item.StandardFieldName, &item.DataType, &item.TransformRule, &isRequired, &isKept, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.IsRequired = isRequired == 1
		item.IsKept = isKept == 1
		item.CreatedAt = createdAt.UTC().Format("2006-01-02 15:04:05")
		item.UpdatedAt = updatedAt.UTC().Format("2006-01-02 15:04:05")
		items = append(items, item)
	}
	return items, nil
}

func (a *app) createAdminDataFieldMapping(payload dataFieldMappingItem) (*dataFieldMappingItem, error) {
	if err := normalizeDataFieldMappingPayload(&payload); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	payload.ID = fmt.Sprintf("dfm-%d", time.Now().UnixNano())
	_, err := a.db.Exec(`INSERT INTO data_field_mappings (id, source_type, source_field_name, standard_field_name, data_type, transform_rule, is_required, is_kept, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		payload.ID, payload.SourceType, payload.SourceFieldName, payload.StandardFieldName, payload.DataType, payload.TransformRule, boolToInt(payload.IsRequired), boolToInt(payload.IsKept), now, now)
	if err != nil {
		return nil, err
	}
	items, err := a.listAdminDataFieldMappings(payload.SourceType)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID == payload.ID {
			return &item, nil
		}
	}
	return nil, fmt.Errorf("mapping created but not found")
}

func (a *app) updateAdminDataFieldMapping(id string, payload dataFieldMappingItem) (*dataFieldMappingItem, error) {
	if err := normalizeDataFieldMappingPayload(&payload); err != nil {
		return nil, err
	}
	_, err := a.db.Exec(`UPDATE data_field_mappings
		SET source_type = ?, source_field_name = ?, standard_field_name = ?, data_type = ?, transform_rule = ?, is_required = ?, is_kept = ?, updated_at = ?
		WHERE id = ?`,
		payload.SourceType, payload.SourceFieldName, payload.StandardFieldName, payload.DataType, payload.TransformRule, boolToInt(payload.IsRequired), boolToInt(payload.IsKept), time.Now().UTC(), id)
	if err != nil {
		return nil, err
	}
	items, err := a.listAdminDataFieldMappings(payload.SourceType)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, fmt.Errorf("mapping not found")
}

func (a *app) handleAdminDataFieldMappings(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAdminDataFieldMappings(strings.TrimSpace(r.URL.Query().Get("sourceType")))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load field mappings", 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload dataFieldMappingItem
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		result, err := a.createAdminDataFieldMapping(payload)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeSuccess(w, result)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminDataFieldMappingRoutes(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/data-field-mappings/"), "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "mapping not found", 40404)
		return
	}
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload dataFieldMappingItem
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.updateAdminDataFieldMapping(id, payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

// ===== Full Operational Data Storage (全量运营数据入库) =====

type operationalDataItem struct {
	DataType string                   `json:"dataType"`
	FileName string                   `json:"fileName"`
	Headers  []string                 `json:"headers"`
	Rows     []map[string]interface{} `json:"rows"`
}

type operationalDataStoreRequest struct {
	ShopID string                `json:"shopId"`
	Items  []operationalDataItem `json:"items"`
}

// detectOperationalDataType 根据文件名或表头自动识别数据类型
func detectOperationalDataType(fileName string, headers []string) string {
	if strings.Contains(fileName, "交易概况") {
		return "transaction_daily"
	}
	if (strings.Contains(fileName, "商品概况") || strings.Contains(fileName, "商品明细") || strings.Contains(fileName, "商品运营分析")) && !strings.Contains(strings.ToUpper(fileName), "SPU") && !strings.Contains(strings.ToUpper(fileName), "SKU") {
		return "product_daily"
	}
	if strings.Contains(fileName, "流量概况") && strings.Contains(fileName, "核心指标") {
		return "traffic_core_daily"
	}
	if strings.Contains(fileName, "流量来源") || strings.Contains(fileName, "流量结构分析") {
		return "traffic_channel_daily"
	}
	if strings.Contains(fileName, "来源渠道") && strings.Contains(fileName, "汇总") {
		return "traffic_channel_summary"
	}
	if strings.Contains(fileName, "搜索流量") || strings.Contains(fileName, "排名定位") || strings.Contains(fileName, "商品词下排名") || strings.Contains(fileName, "搜索数据概览") {
		return "search_keyword_ranking"
	}
	if strings.Contains(strings.ToUpper(fileName), "SPU") {
		return "product_spu"
	}
	if strings.Contains(strings.ToUpper(fileName), "SKU") {
		return "product_sku"
	}
	headerStr := strings.Join(headers, "|")
	if strings.Contains(headerStr, "搜索词") && strings.Contains(headerStr, "商品排名") {
		return "search_keyword_ranking"
	}
	if strings.Contains(headerStr, "SKUID") {
		return "product_sku"
	}
	if strings.Contains(headerStr, "商品编码") && !strings.Contains(headerStr, "SKUID") && !strings.Contains(headerStr, "时间") {
		return "product_spu"
	}
	return ""
}

// ===== 模糊字段匹配系统 =====

// fuzzyField 按优先级尝试多个候选列名，返回第一个非空值。
// 先精确匹配（大小写敏感），再大小写不敏感匹配，最后子串匹配（key 包含 candidate）。
func fuzzyField(row map[string]interface{}, candidates ...string) string {
	// Pass 1: 精确匹配
	for _, key := range candidates {
		if v, ok := row[key]; ok {
			if s := strings.TrimSpace(toStringLoose(v)); s != "" {
				return s
			}
		}
	}
	// Pass 2: 大小写不敏感精确匹配
	for _, key := range candidates {
		upperKey := strings.ToUpper(key)
		for k, val := range row {
			if strings.ToUpper(k) == upperKey {
				if s := strings.TrimSpace(toStringLoose(val)); s != "" {
					return s
				}
			}
		}
	}
	// Pass 3: 子串匹配（row 的 key 包含 candidate）
	for _, key := range candidates {
		upperKey := strings.ToUpper(key)
		for k, val := range row {
			if strings.Contains(strings.ToUpper(k), upperKey) {
				if s := strings.TrimSpace(toStringLoose(val)); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// flexibleParseDate 尝试多种日期格式，处理日期范围和合计行。
func flexibleParseDate(dateStr string) (time.Time, error) {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	// 处理日期范围如 "2026-06-29~2026-06-29"
	if idx := strings.Index(dateStr, "~"); idx > 0 {
		dateStr = strings.TrimSpace(dateStr[:idx])
	}
	// 跳过合计/总计行
	if dateStr == "合计" || dateStr == "总计" || dateStr == "全部" || dateStr == "汇总" {
		return time.Time{}, fmt.Errorf("summary row: %s", dateStr)
	}
	formats := []string{
		"2006-01-02", "2006/01/02",
		"2006-01-02 15:04:05", "2006/01/02 15:04:05",
		"2006-1-2", "2006/1/2",
		"20060102", "2006/01/02 15:04",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, dateStr); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析日期: %s", dateStr)
}

// ===== 字段候选列表 =====
var (
	dateFields        = []string{"时间", "日期", "统计时间", "统计日期", "交易时间", "交易日期", "下单时间"}
	channelL1Fields   = []string{"一级渠道", "渠道", "流量来源", "场域来源", "场域", "流量渠道"}
	channelSumFields  = []string{"来源渠道", "渠道", "一级渠道", "流量来源", "场域来源"}
	spuIDFields       = []string{"商品编码", "SPU", "SPU编码", "SPUID", "spuId", "spu_id", "商品ID"}
	skuIDFields       = []string{"SKUID", "SKU", "SKU编码", "skuId", "sku_id"}
	productNameFields = []string{"商品名称", "商品信息", "SPU名称", "SKU名称", "产品名称", "商品标题", "商品名"}
	keywordFields     = []string{"搜索词", "关键词", "搜索关键字", "搜索内容", "关键字"}
	itemNoFields      = []string{"货号", "itemNo", "item_no", "商家货号"}
	catL1Fields       = []string{"一级类目", "一级分类"}
	catL2Fields       = []string{"二级类目", "二级分类"}
	catL3Fields       = []string{"三级类目", "三级分类"}
	catL4Fields       = []string{"四级类目", "四级分类"}
	catLastFields     = []string{"末级类目", "末级分类", "四级类目", "四级分类"}
	shopCatFields     = []string{"店内分类", "店铺分类", "内部分类"}
	brandFields       = []string{"品牌", "品牌名称"}
	priceFields       = []string{"京东价", "京东价格", "商品价格", "价格"}
	totalStockFields  = []string{"商品总库存", "总库存", "库存"}
	availStockFields  = []string{"商品可用库存", "可用库存", "可售库存"}
	statusFields      = []string{"商品状态", "状态"}
	merchantSkuFields = []string{"商家SKU", "商家sku", "商家编码", "merchantSku"}
	salesAttrFields   = []string{"销售属性", "规格属性", "属性"}
	createdTimeFields = []string{"创建时间", "上架时间", "创建日期"}
	reviewCountFields = []string{"累计评价数", "评价数", "评论数"}
	goodRateFields    = []string{"好评度", "好评率"}
	productLinkFields = []string{"商品链接", "链接", "url"}
	reservationFields = []string{"是否预订", "预订"}
	shortTitleFields  = []string{"短标题", "短名称"}
)

// ===== 存储函数 =====

func (a *app) storeShopOperationalDaily(tx *sql.Tx, merchantID, shopID, jobID, fileName, dataCategory string, rows []map[string]interface{}, now time.Time) (int, error) {
	stored := 0
	for _, row := range rows {
		dateStr := fuzzyField(row, dateFields...)
		if dateStr == "" {
			continue
		}
		factDate, err := flexibleParseDate(dateStr)
		if err != nil {
			continue
		}
		metricsJSON := mustJSONText(row)
		id := fmt.Sprintf("sod-%d-%d", time.Now().UnixNano(), stored)
		sourceRef := fmt.Sprintf("%s#%s", fileName, dateStr)
		_, err = tx.Exec(`INSERT INTO shop_operational_daily (id, merchant_id, shop_id, fact_date, data_category, metrics_json, source_file_name, source_ref, job_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE metrics_json = VALUES(metrics_json), source_file_name = VALUES(source_file_name), source_ref = VALUES(source_ref), job_id = VALUES(job_id), created_at = VALUES(created_at)`,
			id, merchantID, shopID, factDate, dataCategory, metricsJSON, fileName, sourceRef, jobID, now)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

func (a *app) storeChannelOperationalDaily(tx *sql.Tx, merchantID, shopID, jobID, fileName string, rows []map[string]interface{}, now time.Time) (int, error) {
	stored := 0
	for _, row := range rows {
		dateStr := fuzzyField(row, dateFields...)
		channelL1 := fuzzyField(row, channelL1Fields...)
		if dateStr == "" || channelL1 == "" {
			continue
		}
		factDate, err := flexibleParseDate(dateStr)
		if err != nil {
			continue
		}
		metricsJSON := mustJSONText(row)
		id := fmt.Sprintf("cod-%d-%d", time.Now().UnixNano(), stored)
		sourceRef := fmt.Sprintf("%s#%s#%s", fileName, dateStr, channelL1)
		_, err = tx.Exec(`INSERT INTO channel_operational_daily (id, merchant_id, shop_id, fact_date, channel_l1, metrics_json, source_file_name, source_ref, job_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE metrics_json = VALUES(metrics_json), source_file_name = VALUES(source_file_name), source_ref = VALUES(source_ref), job_id = VALUES(job_id), created_at = VALUES(created_at)`,
			id, merchantID, shopID, factDate, channelL1, metricsJSON, fileName, sourceRef, jobID, now)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

func (a *app) storeChannelOperationalSummary(tx *sql.Tx, merchantID, shopID, jobID, fileName string, rows []map[string]interface{}, now time.Time) (int, error) {
	stored := 0
	for _, row := range rows {
		dateRange := fuzzyField(row, dateFields...)
		channel := fuzzyField(row, channelSumFields...)
		if dateRange == "" || channel == "" {
			continue
		}
		metricsJSON := mustJSONText(row)
		id := fmt.Sprintf("cos-%d-%d", time.Now().UnixNano(), stored)
		sourceRef := fmt.Sprintf("%s#%s#%s", fileName, dateRange, channel)
		_, err := tx.Exec(`INSERT INTO channel_operational_summary (id, merchant_id, shop_id, date_range, channel, metrics_json, source_file_name, source_ref, job_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE metrics_json = VALUES(metrics_json), source_file_name = VALUES(source_file_name), source_ref = VALUES(source_ref), job_id = VALUES(job_id), created_at = VALUES(created_at)`,
			id, merchantID, shopID, dateRange, channel, metricsJSON, fileName, sourceRef, jobID, now)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

func (a *app) storeProductSPUSnapshot(tx *sql.Tx, merchantID, shopID, jobID, fileName string, rows []map[string]interface{}, now time.Time) (int, error) {
	snapshotDate := now.Format("2006-01-02")
	stored := 0
	for _, row := range rows {
		spuID := fuzzyField(row, spuIDFields...)
		if spuID == "" {
			continue
		}
		productName := fuzzyField(row, productNameFields...)
		if len(productName) > 65000 {
			productName = productName[:65000]
		}
		rawJSON := mustJSONText(row)
		id := fmt.Sprintf("sps-%d-%d", time.Now().UnixNano(), stored)
		_, err := tx.Exec(`REPLACE INTO product_spu_snapshot (id, merchant_id, shop_id, spu_id, snapshot_date, product_name, item_no, category_l1, category_l2, category_l3, category_l4, brand, jd_price, total_stock, product_status, raw_data_json, source_file_name, job_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, merchantID, shopID, spuID, snapshotDate, productName,
			fuzzyField(row, itemNoFields...), fuzzyField(row, catL1Fields...), fuzzyField(row, catL2Fields...),
			fuzzyField(row, catL3Fields...), fuzzyField(row, catL4Fields...), fuzzyField(row, brandFields...),
			fuzzyField(row, priceFields...), fuzzyField(row, totalStockFields...), fuzzyField(row, statusFields...),
			rawJSON, fileName, jobID, now)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

func (a *app) storeProductSKUSnapshot(tx *sql.Tx, merchantID, shopID, jobID, fileName string, rows []map[string]interface{}, now time.Time) (int, error) {
	snapshotDate := now.Format("2006-01-02")
	stored := 0
	for _, row := range rows {
		skuID := fuzzyField(row, skuIDFields...)
		if skuID == "" {
			continue
		}
		productName := fuzzyField(row, productNameFields...)
		if len(productName) > 65000 {
			productName = productName[:65000]
		}
		rawJSON := mustJSONText(row)
		id := fmt.Sprintf("sks-%d-%d", time.Now().UnixNano(), stored)
		args := []interface{}{id, merchantID, shopID, skuID, fuzzyField(row, spuIDFields...),
			snapshotDate, productName, fuzzyField(row, merchantSkuFields...), fuzzyField(row, salesAttrFields...),
			fuzzyField(row, itemNoFields...), fuzzyField(row, catL1Fields...), fuzzyField(row, catL2Fields...),
			fuzzyField(row, catL3Fields...), fuzzyField(row, catLastFields...), fuzzyField(row, shopCatFields...),
			fuzzyField(row, brandFields...), fuzzyField(row, priceFields...), fuzzyField(row, totalStockFields...),
			fuzzyField(row, availStockFields...), fuzzyField(row, statusFields...), fuzzyField(row, createdTimeFields...),
			fuzzyField(row, reviewCountFields...), fuzzyField(row, goodRateFields...), fuzzyField(row, productLinkFields...),
			fuzzyField(row, reservationFields...), fuzzyField(row, shortTitleFields...), rawJSON, fileName, jobID, now}
		_, err := tx.Exec(`REPLACE INTO product_sku_snapshot (id, merchant_id, shop_id, sku_id, spu_id, snapshot_date, product_name, merchant_sku, sales_attribute, item_no, category_l1, category_l2, category_l3, category_l4, shop_category, brand, jd_price, total_stock, available_stock, product_status, created_time, review_count, good_rate, product_link, is_reservation, short_title, raw_data_json, source_file_name, job_id, created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, args...)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

func (a *app) storeSearchKeywordRanking(tx *sql.Tx, merchantID, shopID, jobID, fileName string, rows []map[string]interface{}, now time.Time) (int, error) {
	stored := 0
	for _, row := range rows {
		dateStr := fuzzyField(row, dateFields...)
		if dateStr == "" {
			continue
		}
		factDate, err := flexibleParseDate(dateStr)
		if err != nil {
			continue
		}
		skuID := fuzzyField(row, skuIDFields...)
		keyword := fuzzyField(row, keywordFields...)
		productName := fuzzyField(row, productNameFields...)
		if len(productName) > 65000 {
			productName = productName[:65000]
		}
		metricsJSON := mustJSONText(row)
		id := fmt.Sprintf("skr-%d-%d", time.Now().UnixNano(), stored)
		sourceRef := fmt.Sprintf("%s#%s#%s#%s", fileName, dateStr, skuID, keyword)
		_, err = tx.Exec(`INSERT INTO search_keyword_ranking (id, merchant_id, shop_id, fact_date, sku_id, product_name, keyword, metrics_json, source_file_name, source_ref, job_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE product_name = VALUES(product_name), metrics_json = VALUES(metrics_json), source_file_name = VALUES(source_file_name), source_ref = VALUES(source_ref), job_id = VALUES(job_id), created_at = VALUES(created_at)`,
			id, merchantID, shopID, factDate, skuID, productName, keyword, metricsJSON, fileName, sourceRef, jobID, now)
		if err != nil {
			return stored, err
		}
		stored++
	}
	return stored, nil
}

// analyzeAndStoreKeywordSummary 二次分析：按关键词维度聚合 search_keyword_ranking 原始数据，
// 交叉引用 product_sku_snapshot 的价格/品牌/类目属性，分级后存入 keyword_analysis_summary。
// 在 handleOperationDataFactsStore 事务提交后调用。
func (a *app) analyzeAndStoreKeywordSummary(merchantID, shopID string) error {
	rows, err := a.db.Query(`SELECT fact_date, sku_id, keyword, metrics_json
		FROM search_keyword_ranking
		WHERE merchant_id = ? AND shop_id = ?
		ORDER BY fact_date ASC`, merchantID, shopID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type kwAgg struct {
		keyword          string
		factDate         string
		skuSet           map[string]struct{}
		totalImpressions float64
		totalClicks      float64
		totalOrders      float64
		totalRevenue     float64
		totalItemsSold   float64
		totalBuyers      float64
		rankSum          float64
		rankCount        int
		bestRank         int
		worstRank        int
		searchVolume     string
		skuRevenueMap    map[string]float64
	}
	type groupKey struct {
		factDate string
		keyword  string
	}
	groups := map[groupKey]*kwAgg{}

	for rows.Next() {
		var factDate time.Time
		var skuID, keyword, metricsJSON string
		if err := rows.Scan(&factDate, &skuID, &keyword, &metricsJSON); err != nil {
			continue
		}
		var metrics map[string]interface{}
		if jsonErr := json.Unmarshal([]byte(metricsJSON), &metrics); jsonErr != nil {
			metrics = map[string]interface{}{}
		}
		key := groupKey{factDate: factDate.Format("2006-01-02"), keyword: keyword}
		agg, exists := groups[key]
		if !exists {
			agg = &kwAgg{
				keyword:       keyword,
				factDate:      key.factDate,
				skuSet:        map[string]struct{}{},
				skuRevenueMap: map[string]float64{},
				bestRank:      999999,
			}
			groups[key] = agg
		}
		if skuID != "" {
			agg.skuSet[skuID] = struct{}{}
		}
		agg.totalImpressions += metricNumber(metrics, "曝光次数", "impressions", "曝光量")
		agg.totalClicks += metricNumber(metrics, "点击次数", "clicks", "点击量")
		agg.totalOrders += metricNumber(metrics, "成交单量", "orders", "订单量")
		agg.totalRevenue += metricNumber(metrics, "成交金额", "sales", "销售额")
		agg.totalItemsSold += metricNumber(metrics, "成交商品件数", "items_sold")
		agg.totalBuyers += metricNumber(metrics, "成交用户数", "buyers")
		if rank := int(metricNumber(metrics, "商品排名", "排名", "rank", "position")); rank > 0 {
			agg.rankSum += float64(rank)
			agg.rankCount++
			if rank < agg.bestRank {
				agg.bestRank = rank
			}
			if rank > agg.worstRank {
				agg.worstRank = rank
			}
		}
		if sv := toStringLoose(metrics["搜索人数"]); sv != "" && agg.searchVolume == "" {
			agg.searchVolume = sv
		}
		if skuID != "" {
			agg.skuRevenueMap[skuID] += metricNumber(metrics, "成交金额", "sales", "销售额")
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(groups) == 0 {
		return nil
	}

	// 交叉引用 product_sku_snapshot 获取价格/品牌/类目
	type skuAttr struct {
		price    float64
		brand    string
		category string
	}
	skuAttrs := map[string]skuAttr{}
	skuRows, err := a.db.Query(`SELECT sku_id, jd_price, brand, category_l4
		FROM product_sku_snapshot
		WHERE merchant_id = ? AND shop_id = ?`, merchantID, shopID)
	if err == nil {
		defer skuRows.Close()
		for skuRows.Next() {
			var skuID, jdPrice, brand, category string
			if err := skuRows.Scan(&skuID, &jdPrice, &brand, &category); err != nil {
				continue
			}
			price := 0.0
			if p, pErr := strconv.ParseFloat(jdPrice, 64); pErr == nil {
				price = p
			}
			skuAttrs[skuID] = skuAttr{price: price, brand: brand, category: category}
		}
	}

	now := time.Now().UTC()
	stored := 0
	for _, agg := range groups {
		// 找出表现最佳 SKU
		topSkuID := ""
		topSkuRevenue := 0.0
		for skuID, rev := range agg.skuRevenueMap {
			if rev > topSkuRevenue {
				topSkuRevenue = rev
				topSkuID = skuID
			}
		}

		// 交叉引用 SKU 属性
		priceMin, priceMax := 0.0, 0.0
		brandSet := map[string]struct{}{}
		categorySet := map[string]struct{}{}
		for skuID := range agg.skuSet {
			if attrs, ok := skuAttrs[skuID]; ok {
				if attrs.price > 0 {
					if priceMin == 0 || attrs.price < priceMin {
						priceMin = attrs.price
					}
					if attrs.price > priceMax {
						priceMax = attrs.price
					}
				}
				if attrs.brand != "" && attrs.brand != "--" {
					brandSet[attrs.brand] = struct{}{}
				}
				if attrs.category != "" && attrs.category != "--" {
					categorySet[attrs.category] = struct{}{}
				}
			}
		}
		brands := strings.Join(sortedKeys(brandSet), ", ")
		categories := strings.Join(sortedKeys(categorySet), ", ")

		avgRank := 0.0
		if agg.rankCount > 0 {
			avgRank = agg.rankSum / float64(agg.rankCount)
		}
		avgClickRate := 0.0
		if agg.totalImpressions > 0 {
			avgClickRate = agg.totalClicks / agg.totalImpressions
		}
		avgConversionRate := 0.0
		if agg.totalClicks > 0 {
			avgConversionRate = agg.totalOrders / agg.totalClicks
		}
		avgOrderValue := 0.0
		if agg.totalOrders > 0 {
			avgOrderValue = agg.totalRevenue / agg.totalOrders
		}
		if agg.bestRank == 999999 {
			agg.bestRank = 0
		}
		tier := classifyKeywordTier(agg.totalImpressions, avgConversionRate, agg.totalOrders)

		metricsJSON, _ := json.Marshal(map[string]interface{}{
			"keyword":           agg.keyword,
			"factDate":          agg.factDate,
			"skuCount":          len(agg.skuSet),
			"totalImpressions":  agg.totalImpressions,
			"totalClicks":       agg.totalClicks,
			"totalOrders":       agg.totalOrders,
			"totalRevenue":      agg.totalRevenue,
			"totalItemsSold":    agg.totalItemsSold,
			"totalBuyers":       agg.totalBuyers,
			"avgRank":           avgRank,
			"bestRank":          agg.bestRank,
			"worstRank":         agg.worstRank,
			"avgClickRate":      avgClickRate,
			"avgConversionRate": avgConversionRate,
			"avgOrderValue":     avgOrderValue,
			"searchVolumeRange": agg.searchVolume,
			"keywordTier":       tier,
			"topSkuId":          topSkuID,
			"topSkuRevenue":     topSkuRevenue,
			"priceRangeMin":     priceMin,
			"priceRangeMax":     priceMax,
			"brands":            brands,
			"categories":        categories,
		})

		id := fmt.Sprintf("kas-%d-%d", time.Now().UnixNano(), stored)
		factDate, _ := time.Parse("2006-01-02", agg.factDate)
		_, err := a.db.Exec(`INSERT INTO keyword_analysis_summary
			(id, merchant_id, shop_id, fact_date, keyword, sku_count,
			 total_impressions, total_clicks, total_orders, total_revenue,
			 total_items_sold, total_buyers, avg_rank, best_rank, worst_rank,
			 avg_click_rate, avg_conversion_rate, avg_order_value,
			 search_volume_range, keyword_tier, top_sku_id, top_sku_revenue,
			 price_range_min, price_range_max, brands, categories,
			 metrics_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
			 sku_count=VALUES(sku_count), total_impressions=VALUES(total_impressions),
			 total_clicks=VALUES(total_clicks), total_orders=VALUES(total_orders),
			 total_revenue=VALUES(total_revenue), total_items_sold=VALUES(total_items_sold),
			 total_buyers=VALUES(total_buyers), avg_rank=VALUES(avg_rank),
			 best_rank=VALUES(best_rank), worst_rank=VALUES(worst_rank),
			 avg_click_rate=VALUES(avg_click_rate), avg_conversion_rate=VALUES(avg_conversion_rate),
			 avg_order_value=VALUES(avg_order_value), search_volume_range=VALUES(search_volume_range),
			 keyword_tier=VALUES(keyword_tier), top_sku_id=VALUES(top_sku_id),
			 top_sku_revenue=VALUES(top_sku_revenue), price_range_min=VALUES(price_range_min),
			 price_range_max=VALUES(price_range_max), brands=VALUES(brands),
			 categories=VALUES(categories), metrics_json=VALUES(metrics_json),
			 created_at=VALUES(created_at)`,
			id, merchantID, shopID, factDate, agg.keyword, len(agg.skuSet),
			int(agg.totalImpressions), int(agg.totalClicks), int(agg.totalOrders), agg.totalRevenue,
			int(agg.totalItemsSold), int(agg.totalBuyers), avgRank, agg.bestRank, agg.worstRank,
			avgClickRate, avgConversionRate, avgOrderValue,
			agg.searchVolume, tier, topSkuID, topSkuRevenue,
			priceMin, priceMax, brands, categories,
			string(metricsJSON), now)
		if err != nil {
			log.Printf("[keyword-analysis] store error: keyword=%s err=%v", agg.keyword, err)
		} else {
			stored++
		}
	}

	log.Printf("[keyword-analysis] summary stored: merchantID=%s shopID=%s groups=%d stored=%d", merchantID, shopID, len(groups), stored)
	return nil
}

func classifyKeywordTier(impressions, conversionRate, orders float64) string {
	if impressions == 0 {
		return "no_traffic"
	}
	highExposure := impressions >= 200
	lowExposure := impressions < 50
	highConv := conversionRate >= 0.05
	lowConv := conversionRate < 0.02
	if highExposure && highConv {
		return "core"
	}
	if highExposure && lowConv {
		return "high_exposure_low_conv"
	}
	if lowExposure && highConv && orders > 0 {
		return "low_exposure_high_conv"
	}
	if lowExposure && orders > 0 {
		return "long_tail"
	}
	return "general"
}

// handleOperationDataAnalyzeKeywords 手动触发关键词二次分析汇总
func (a *app) handleOperationDataAnalyzeKeywords(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		ShopID string `json:"shopId"`
	}
	if r.Body != nil && r.ContentLength > 0 {
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
	}

	shopID := strings.TrimSpace(payload.ShopID)
	if shopID == "" {
		// 查询该商户的第一个店铺
		var sid string
		err := a.db.QueryRow("SELECT id FROM shops WHERE merchant_id = ? ORDER BY created_at ASC LIMIT 1", user.MerchantID).Scan(&sid)
		if err != nil {
			writeError(w, http.StatusBadRequest, "no shop found for merchant", 40003)
			return
		}
		shopID = sid
	} else {
		if err := a.validateMerchantShopAccess(user, shopID); err != nil {
			writeError(w, http.StatusBadRequest, "shopId is invalid", 40003)
			return
		}
	}

	log.Printf("[operation-data] manual keyword analysis trigger: merchant=%s shop=%s", user.MerchantID, shopID)
	if err := a.analyzeAndStoreKeywordSummary(user.MerchantID, shopID); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("keyword analysis failed: %v", err), 50001)
		return
	}

	// 返回汇总结果统计
	var count int
	a.db.QueryRow("SELECT COUNT(*) FROM keyword_analysis_summary WHERE merchant_id = ? AND shop_id = ?", user.MerchantID, shopID).Scan(&count)

	writeSuccess(w, map[string]interface{}{
		"success":      true,
		"message":      "keyword analysis completed",
		"summaryCount": count,
	})
}

func (a *app) handleOperationDataFacts(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodPost:
		a.handleOperationDataFactsStore(w, r, user)
	case http.MethodGet:
		a.handleOperationDataFactsQuery(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleOperationDataFactsStore(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var payload operationalDataStoreRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	now := time.Now().UTC()
	// ── 数据存储安全策略 ──
	// 1. 每种数据类型存储在独立的表或独立 data_category 中，互不影响
	// 2. 使用 INSERT ... ON DUPLICATE KEY UPDATE / REPLACE INTO，仅更新相同业务唯一键的记录
	// 3. 全流程不执行任何 DELETE / TRUNCATE，已存储的其他类型数据不会被清除
	// 4. 不同日期、不同类型的记录拥有不同的唯一键，独立存储
	// 5. ID 使用 time.Now().UnixNano() 确保跨文件调用不碰撞
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to begin transaction", 50001)
		return
	}
	defer tx.Rollback()
	results := make([]map[string]interface{}, 0, len(payload.Items))
	totalStored := 0
	for _, item := range payload.Items {
		dt := strings.TrimSpace(item.DataType)
		if dt == "" {
			dt = detectOperationalDataType(item.FileName, item.Headers)
		}
		if dt == "" || len(item.Rows) == 0 {
			results = append(results, map[string]interface{}{"fileName": item.FileName, "dataType": dt, "stored": 0, "error": "无法识别数据类型或无数据行"})
			continue
		}
		var stored int
		var storeErr error
		switch dt {
		case "transaction_daily":
			stored, storeErr = a.storeShopOperationalDaily(tx, user.MerchantID, payload.ShopID, "", item.FileName, "transaction", item.Rows, now)
		case "product_daily":
			stored, storeErr = a.storeShopOperationalDaily(tx, user.MerchantID, payload.ShopID, "", item.FileName, "product", item.Rows, now)
		case "traffic_core_daily":
			stored, storeErr = a.storeShopOperationalDaily(tx, user.MerchantID, payload.ShopID, "", item.FileName, "traffic_core", item.Rows, now)
		case "traffic_channel_daily":
			stored, storeErr = a.storeChannelOperationalDaily(tx, user.MerchantID, payload.ShopID, "", item.FileName, item.Rows, now)
		case "traffic_channel_summary":
			stored, storeErr = a.storeChannelOperationalSummary(tx, user.MerchantID, payload.ShopID, "", item.FileName, item.Rows, now)
		case "product_spu":
			stored, storeErr = a.storeProductSPUSnapshot(tx, user.MerchantID, payload.ShopID, "", item.FileName, item.Rows, now)
		case "product_sku":
			stored, storeErr = a.storeProductSKUSnapshot(tx, user.MerchantID, payload.ShopID, "", item.FileName, item.Rows, now)
		case "search_keyword_ranking":
			stored, storeErr = a.storeSearchKeywordRanking(tx, user.MerchantID, payload.ShopID, "", item.FileName, item.Rows, now)
		default:
			results = append(results, map[string]interface{}{"fileName": item.FileName, "dataType": dt, "stored": 0, "error": "不支持的数据类型: " + dt})
			continue
		}
		if storeErr != nil {
			results = append(results, map[string]interface{}{"fileName": item.FileName, "dataType": dt, "stored": stored, "error": storeErr.Error()})
			continue
		}
		totalStored += stored
		results = append(results, map[string]interface{}{"fileName": item.FileName, "dataType": dt, "stored": stored})
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit: "+err.Error(), 50001)
		return
	}
	log.Printf("[operation-data] store success: merchantID=%s shopID=%s items=%d totalStored=%d (no DELETE executed, existing data preserved)",
		user.MerchantID, payload.ShopID, len(payload.Items), totalStored)

	// 二次分析：当有 search_keyword_ranking 或 product_sku 数据时，触发关键词汇总分析
	hasKeywordData := false
	for _, item := range payload.Items {
		if item.DataType == "search_keyword_ranking" || item.DataType == "product_sku" || item.DataType == "product_spu" {
			hasKeywordData = true
			break
		}
	}
	if hasKeywordData {
		if analysisErr := a.analyzeAndStoreKeywordSummary(user.MerchantID, payload.ShopID); analysisErr != nil {
			log.Printf("[operation-data] keyword analysis summary error: %v", analysisErr)
		}
	}

	// 采集入库成功 → 触发全量内容生成（2026-12-01 内容流水线唯一触发源，异步、失败不影响入库）
	a.maybeTriggerContentPipeline(user, payload.ShopID)

	writeSuccess(w, map[string]interface{}{"totalStored": totalStored, "items": results})
}

// ===== 商户每日原始数据整包入库（无限容错） =====
//
// 需求背景：商户数据的采集分为一日若干次的定时任务，每次采集上传到服务器后，
// 运营数据的数据库基础存储单元为「日」。同一日多次上传以最后一次为准（最后一次覆盖）。
// 上传内容零校验、零格式限制、零信息单元限制：整包 JSON 原样存储，不解析、不映射、不丢弃任何内容。

// merchantDailyRawRequest 每日原始数据整包上传请求。
type merchantDailyRawRequest struct {
	Date       string      `json:"date"`       // 数据日期 YYYY-MM-DD（缺省时尝试从 rawData.date 提取）
	SourceType string      `json:"sourceType"` // 数据来源类型，如 daily/overview/deal/kw/flow/product，缺省 daily
	ShopID     string      `json:"shopId"`     // 店铺 ID，缺省用主店铺
	RawData    interface{} `json:"rawData"`    // 整包原始数据，任意结构原样存储
	SourceRef  string      `json:"sourceRef"`  // 来源引用（如采集批次号/文件名），可选
}

// handleOperationDataDailyRaw 商户每日原始数据整包读写：
// POST = 整包入库（UPSERT，按日最后一次为准）；GET = 按 date+sourceType 读取当日数据。
func (a *app) handleOperationDataDailyRaw(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method == http.MethodGet {
		a.handleOperationDataDailyRawGet(w, r, user)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload merchantDailyRawRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopID := strings.TrimSpace(payload.ShopID)
	if shopID == "" {
		shopID = user.PrimaryShopID
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}

	// 日期：优先用请求 date，缺省尝试从 rawData 内嵌 date 字段提取
	factDate := strings.TrimSpace(payload.Date)
	if factDate == "" {
		if m, ok := payload.RawData.(map[string]interface{}); ok {
			if d, ok2 := m["date"]; ok2 {
				if ds, ok3 := d.(string); ok3 {
					factDate = strings.TrimSpace(ds)
				}
			}
		}
	}
	if factDate == "" {
		writeError(w, http.StatusBadRequest, "missing date", 40001)
		return
	}
	if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
		writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
		return
	} else {
		factDate = t.Format("2006-01-02")
	}

	sourceType := strings.TrimSpace(payload.SourceType)
	if sourceType == "" {
		sourceType = "daily"
	}
	if len(sourceType) > 64 {
		sourceType = sourceType[:64]
	}

	// 整包原样存储：零校验、零格式限制，序列化失败才报错
	rawJSON := mustJSONText(payload.RawData)
	if rawJSON == "" || rawJSON == "null" {
		rawJSON = "{}"
	}

	id, err := randomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create id", 50001)
		return
	}
	id = "mdd_" + id

	sourceRef := strings.TrimSpace(payload.SourceRef)
	if len(sourceRef) > 255 {
		sourceRef = sourceRef[:255]
	}

	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO merchant_daily_data (id, merchant_id, shop_id, fact_date, source_type, raw_json, source_ref, uploaded_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			raw_json = VALUES(raw_json),
			source_ref = VALUES(source_ref),
			uploaded_at = VALUES(uploaded_at),
			updated_at = VALUES(updated_at)`,
		id, user.MerchantID, shopID, factDate, sourceType, rawJSON, sourceRef, now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store daily data: "+err.Error(), 50001)
		return
	}
	log.Printf("[daily-raw] store success: merchant=%s shop=%s date=%s sourceType=%s bytes=%d", user.MerchantID, shopID, factDate, sourceType, len(rawJSON))

	// 采集整包入库成功 → 触发全量内容生成（异步；同一店铺有冷却窗口，多文件上传只会触发一次）
	a.maybeTriggerContentPipeline(user, shopID)

	writeSuccess(w, map[string]interface{}{
		"date":       factDate,
		"sourceType": sourceType,
		"shopId":     shopID,
		"stored":     true,
	})
}

// handleOperationDataDailyRawGet 读取 merchant_daily_data 当日整包数据（如采集流程组汇总报告 flow_daily）。
// GET /api/operation-data/daily-raw?date=YYYY-MM-DD&sourceType=flow_daily&shopId=xxx
// date 缺省时返回该 sourceType 最近一条；响应中 rawJson/summaryJson 为已解析的 JSON 对象。
func (a *app) handleOperationDataDailyRawGet(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if shopID == "" {
		shopID = user.PrimaryShopID
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 本地缓存旧口径（shops.id）直传时归一到绑定店铺口径（采集数据按绑定值归档）
	shopID = a.normalizeMerchantReadShopID(user, shopID)

	sourceType := strings.TrimSpace(r.URL.Query().Get("sourceType"))
	if sourceType == "" {
		sourceType = "flow_daily"
	}
	if len(sourceType) > 64 {
		sourceType = sourceType[:64]
	}

	factDate := strings.TrimSpace(r.URL.Query().Get("date"))
	var (
		row         *sql.Row
		dbFactDate  string
		dbSourceTyp string
		rawText     string
		sumText     string
		srcRef      string
		updAt       string
	)
	if factDate == "" {
		// 缺省读取该 sourceType 最近一条（按数据日期倒序）
		row = a.db.QueryRow(`SELECT fact_date, source_type, raw_json, summary_json, source_ref, updated_at
			FROM merchant_daily_data
			WHERE merchant_id = ? AND shop_id = ? AND source_type = ?
			ORDER BY fact_date DESC, updated_at DESC LIMIT 1`,
			user.MerchantID, shopID, sourceType)
	} else {
		if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
			writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
			return
		} else {
			factDate = t.Format("2006-01-02")
		}
		row = a.db.QueryRow(`SELECT fact_date, source_type, raw_json, summary_json, source_ref, updated_at
			FROM merchant_daily_data
			WHERE merchant_id = ? AND shop_id = ? AND fact_date = ? AND source_type = ?`,
			user.MerchantID, shopID, factDate, sourceType)
	}

	err := row.Scan(&dbFactDate, &dbSourceTyp, &rawText, &sumText, &srcRef, &updAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeSuccess(w, map[string]interface{}{
				"found":      false,
				"date":       factDate,
				"sourceType": sourceType,
				"shopId":     shopID,
			})
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to read daily data: "+err.Error(), 50001)
		return
	}

	rawParsed := map[string]interface{}{}
	if strings.TrimSpace(rawText) != "" {
		_ = json.Unmarshal([]byte(rawText), &rawParsed)
	}
	sumParsed := map[string]interface{}{}
	if strings.TrimSpace(sumText) != "" {
		_ = json.Unmarshal([]byte(sumText), &sumParsed)
	}

	// fact_date 列实际为 DATETIME，Go 扫描后形如 2026-08-25T00:00:00Z，统一标准化为 YYYY-MM-DD
	if len(dbFactDate) >= 10 {
		dbFactDate = dbFactDate[:10]
	}
	writeSuccess(w, map[string]interface{}{
		"found":       true,
		"date":        dbFactDate,
		"sourceType":  dbSourceTyp,
		"shopId":      shopID,
		"sourceRef":   srcRef,
		"updatedAt":   updAt,
		"rawJson":     rawParsed,
		"summaryJson": sumParsed,
	})
}

// handleOperationDataDailyRawDates 读取某 sourceType 已入库的日期列表（倒序）。
// GET /api/operation-data/daily-raw/dates?sourceType=flow_daily&limit=30&shopId=xxx
func (a *app) handleOperationDataDailyRawDates(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	// 空或 __default__（前端「未选店铺」缺省标识）统一按用户绑定店铺查询，
	// 避免本地缓存旧口径时永远查不到数据
	if shopID == "" || shopID == "__default__" {
		shopID = user.PrimaryShopID
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 本地缓存旧口径（shops.id）直传时归一到绑定店铺口径（采集数据按绑定值归档）
	shopID = a.normalizeMerchantReadShopID(user, shopID)

	sourceType := strings.TrimSpace(r.URL.Query().Get("sourceType"))
	if sourceType == "" {
		sourceType = "flow_daily"
	}
	if len(sourceType) > 64 {
		sourceType = sourceType[:64]
	}
	limit := 30
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 365 {
			limit = n
		}
	}

	rows, err := a.db.Query(`SELECT fact_date, updated_at FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND source_type = ?
		ORDER BY fact_date DESC, updated_at DESC LIMIT ?`,
		user.MerchantID, shopID, sourceType, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list daily data dates: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	dates := make([]map[string]interface{}, 0, limit)
	for rows.Next() {
		var d, u string
		if err := rows.Scan(&d, &u); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to scan daily data date: "+err.Error(), 50001)
			return
		}
		// fact_date 列实际为 DATETIME，Go 扫描后形如 2026-08-25T00:00:00Z；
		// 前端与单日读取接口均按 YYYY-MM-DD 使用，统一截取标准化，避免单日查询 time.Parse 失败。
		if len(d) >= 10 {
			d = d[:10]
		}
		dates = append(dates, map[string]interface{}{"date": d, "updatedAt": u})
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read daily data dates: "+err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"dates": dates})
}

// ===== Excel 解析上传 → AI 汇总总结 → 本日数据入库 =====
//
// 客户端把下载的 Excel 解析为通用「表头+行」JSON 上传，本端接收后：
// 1) 整包原样写入 merchant_daily_data（本日数据，UPSERT 按日最后一次为准）
// 2) 后台 goroutine 调 DeepSeek 对表格做分析总结，产出汇总 JSON
// 3) 汇总结果回写同一行 summary_json，作为「本日数据」的 AI 总结
//
// 异步任务化（与灵活 AI 入库一致）：AI 总结耗时较长，同步响应会被 Cloudflare
// 100s 回源超时掐断返回 524，故 POST 立即返回 taskId，前端轮询 status。

// excelSummaryTask 单次 Excel 解析上传→AI 汇总任务的运行时状态（内存存储，重启即失）。
type excelSummaryTask struct {
	TaskID     string                 `json:"taskId"`
	MerchantID string                 `json:"-"`
	ShopID     string                 `json:"-"`
	FileName   string                 `json:"fileName"`
	Date       string                 `json:"date"`
	SourceType string                 `json:"sourceType"`
	Status     string                 `json:"status"` // running | completed | failed
	Result     map[string]interface{} `json:"result,omitempty"`
	Error      string                 `json:"error,omitempty"`
	CreatedAt  time.Time              `json:"createdAt"`
	UpdatedAt  time.Time              `json:"updatedAt"`
}

// excelSummaryTaskStore 内存任务存储（mutex 保护）。
type excelSummaryTaskStore struct {
	mu    sync.Mutex
	tasks map[string]*excelSummaryTask
}

func newExcelSummaryTaskStore() *excelSummaryTaskStore {
	return &excelSummaryTaskStore{tasks: make(map[string]*excelSummaryTask)}
}

func (s *excelSummaryTaskStore) set(t *excelSummaryTask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t.UpdatedAt = time.Now().UTC()
	s.tasks[t.TaskID] = t
}

func (s *excelSummaryTaskStore) get(taskID string) (*excelSummaryTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[taskID]
	return t, ok
}

// excelSummaryMaxRows 单次送入 AI 汇总总结的行数封顶（控制 Token 与成本）。
const excelSummaryMaxRows = 200

// excelSummaryStoreRequest Excel 解析上传→AI 汇总请求。
type excelSummaryStoreRequest struct {
	Date          string                   `json:"date"`       // 数据日期 YYYY-MM-DD，缺省=本日
	SourceType    string                   `json:"sourceType"` // 数据来源类型，缺省 excel_analysis
	ShopID        string                   `json:"shopId"`
	FileName      string                   `json:"fileName"`
	Headers       []string                 `json:"headers"`
	Rows          []map[string]interface{} `json:"rows"`
	Truncated     bool                     `json:"truncated"`
	TotalRowCount int                      `json:"totalRowCount"`
	SourceRef     string                   `json:"sourceRef"`
}

// excelSummaryAIResponse AI 汇总总结输出结构。
type excelSummaryAIResponse struct {
	DataSubject     string                   `json:"data_subject"`
	TimeGranularity string                   `json:"time_granularity"`
	Summary         string                   `json:"summary"`
	KeyMetrics      []map[string]interface{} `json:"key_metrics"`
	Highlights      []string                 `json:"highlights"`
	Concerns        []string                 `json:"concerns"`
	Suggestions     []string                 `json:"suggestions"`
	Detail          string                   `json:"detail"`
}

const excelSummaryPrompt = `你是资深电商数据分析师。下方是商家某日导出的店铺数据表格（Markdown 格式）。
请识别其数据主题与时间粒度，并基于该数据做一份「本日数据汇总分析」。
仅输出如下 JSON，不要任何额外文字、不要用 markdown 代码块包裹：
{
  "data_subject": "数据主题",
  "time_granularity": "day|week|month|none",
  "summary": "一段话概括本日整体经营表现",
  "key_metrics": [{"label":"指标名","value":"指标值","note":"解读说明"}],
  "highlights": ["亮点1", "亮点2"],
  "concerns": ["关注点1", "关注点2"],
  "suggestions": ["可执行建议1", "可执行建议2"],
  "detail": "更详细的汇总分析正文（3-6 段）"
}`

// handleOperationDataExcelSummary 接收客户端解析后的 Excel 表格 JSON，
// 立即整包入库为「本日数据」，随后后台异步调 DeepSeek 汇总总结并回写。
func (a *app) handleOperationDataExcelSummary(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload excelSummaryStoreRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	shopID := strings.TrimSpace(payload.ShopID)
	if shopID == "" {
		shopID = user.PrimaryShopID
	}
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	if len(payload.Headers) == 0 || len(payload.Rows) == 0 {
		writeError(w, http.StatusBadRequest, "无有效表头或数据行", 40001)
		return
	}

	// 日期：请求 date 优先，缺省本日（东八区）
	factDate := strings.TrimSpace(payload.Date)
	if factDate == "" {
		factDate = cstNow().Format("2006-01-02")
	}
	if t, perr := time.Parse("2006-01-02", factDate); perr != nil {
		writeError(w, http.StatusBadRequest, "invalid date, expected YYYY-MM-DD", 40001)
		return
	} else {
		factDate = t.Format("2006-01-02")
	}

	sourceType := strings.TrimSpace(payload.SourceType)
	if sourceType == "" {
		sourceType = "excel_analysis"
	}
	if len(sourceType) > 64 {
		sourceType = sourceType[:64]
	}
	fileName := strings.TrimSpace(payload.FileName)
	if len(fileName) > 255 {
		fileName = fileName[:255]
	}
	sourceRef := strings.TrimSpace(payload.SourceRef)
	if sourceRef == "" {
		sourceRef = fileName
	}
	if len(sourceRef) > 255 {
		sourceRef = sourceRef[:255]
	}

	// 行数封顶，控制 Token 与成本
	rows := payload.Rows
	if excelSummaryMaxRows > 0 && len(rows) > excelSummaryMaxRows {
		rows = rows[:excelSummaryMaxRows]
	}

	// 整包原样写入 merchant_daily_data（本日数据，UPSERT 按日最后一次为准）
	rawJSON := mustJSONText(map[string]interface{}{
		"fileName":      fileName,
		"headers":       payload.Headers,
		"rows":          rows,
		"truncated":     payload.Truncated || len(payload.Rows) > len(rows),
		"totalRowCount": payload.TotalRowCount,
		"sourceRef":     sourceRef,
	})
	if rawJSON == "" || rawJSON == "null" {
		rawJSON = "{}"
	}
	id, err := randomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create id", 50001)
		return
	}
	id = "mdd_" + id
	now := time.Now().UTC()
	_, err = a.db.Exec(`INSERT INTO merchant_daily_data (id, merchant_id, shop_id, fact_date, source_type, raw_json, source_ref, uploaded_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			raw_json = VALUES(raw_json),
			source_ref = VALUES(source_ref),
			uploaded_at = VALUES(uploaded_at),
			updated_at = VALUES(updated_at)`,
		id, user.MerchantID, shopID, factDate, sourceType, rawJSON, sourceRef, now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store daily data: "+err.Error(), 50001)
		return
	}
	log.Printf("[excel-summary] raw stored: merchant=%s shop=%s date=%s sourceType=%s file=%s rows=%d", user.MerchantID, shopID, factDate, sourceType, fileName, len(rows))

	token, err := randomToken(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create request id", 50001)
		return
	}
	taskID := "excelsum_" + token
	task := &excelSummaryTask{
		TaskID:     taskID,
		MerchantID: user.MerchantID,
		ShopID:     shopID,
		FileName:   fileName,
		Date:       factDate,
		SourceType: sourceType,
		Status:     "running",
		CreatedAt:  time.Now().UTC(),
	}
	a.excelSummaryTasks.set(task)

	// 后台异步执行 AI 汇总总结（不占用 HTTP 请求，规避 CF 100s 回源超时）
	go a.runExcelSummaryTask(task, payload, rows, user)

	writeSuccess(w, map[string]interface{}{
		"taskId":     taskID,
		"date":       factDate,
		"sourceType": sourceType,
		"shopId":     shopID,
	})
}

// runExcelSummaryTask 后台执行：调 DeepSeek 汇总总结，结果回写 merchant_daily_data.summary_json。
func (a *app) runExcelSummaryTask(task *excelSummaryTask, payload excelSummaryStoreRequest, rows []map[string]interface{}, user *merchantUser) {
	requestID := task.TaskID
	// 套餐有效期闭环（2026-09-16）：无生效套餐时跳过 AI 汇总（原始数据已入库，
	// 上传主流程不受影响），任务置 skipped 提示续费后可重新上传。
	if planErr := a.ensureMerchantPlanActive(user); planErr != nil {
		log.Printf("[excel-summary] 套餐未生效，跳过 AI 汇总（merchant=%s，code=%d）", user.MerchantID, planErr.Code)
		task.Status = "skipped"
		task.Error = planErr.Message + "（原始数据已正常入库）"
		a.excelSummaryTasks.set(task)
		return
	}
	tableText := buildAIReadableTable(payload.Headers, rows, excelSummaryMaxRows)
	basePrompt := getPrompt("data_ingestion.excel-summary")
	if basePrompt == "" {
		basePrompt = excelSummaryPrompt
	}
	prompt := basePrompt + "\n\n文件名：" + payload.FileName + "\n\n表格数据如下：\n" + tableText

	outcome, execErr := a.executeMerchantAIPreset(context.Background(), user, aiExecuteInput{
		RequestID:       requestID,
		ClientType:      "web",
		ShopID:          payload.ShopID,
		BizModule:       "excel_data_summary",
		BizID:           requestID,
		ModelPreset:     "report_standard",
		Prompt:          prompt,
		ResponseFormat:  "json_object",
		ForceModelName:  flexibleFactsFastModel,
		DisableThinking: true,
		MaxTokens:       flexibleFactsMaxTokens,
	})
	if execErr != nil {
		log.Printf("[excel-summary] ai summary failed: merchant=%s shop=%s file=%s err=%v", user.MerchantID, task.ShopID, payload.FileName, execErr)
		task.Status = "failed"
		if apiErr, ok := execErr.(*aiExecutionError); ok {
			task.Error = "AI 汇总失败：" + apiErr.Message
		} else {
			task.Error = "AI 汇总失败：" + execErr.Error()
		}
		a.excelSummaryTasks.set(task)
		return
	}

	outputText := fallbackText(fmt.Sprint(outcome.OutputPayload["text"]), "")
	jsonText := extractJSONFromAIOutput(outputText)
	var aiResp excelSummaryAIResponse
	if err := json.Unmarshal([]byte(jsonText), &aiResp); err != nil {
		if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(jsonText)), &aiResp); err2 != nil {
			log.Printf("[excel-summary] ai output parse failed: merchant=%s file=%s err=%v raw=%.500s", user.MerchantID, payload.FileName, err2, outputText)
			task.Status = "failed"
			task.Error = "AI 返回结果无法解析为汇总数据"
			a.excelSummaryTasks.set(task)
			return
		}
	}
	aiResp.Summary = strings.TrimSpace(aiResp.Summary)
	if aiResp.Summary == "" {
		task.Status = "failed"
		task.Error = "AI 未能生成有效汇总结果"
		a.excelSummaryTasks.set(task)
		return
	}

	// 汇总结果回写本日数据行（按唯一键定位）
	summaryJSON := mustJSONText(aiResp)
	if summaryJSON == "" || summaryJSON == "null" {
		summaryJSON = "{}"
	}
	now := time.Now().UTC()
	_, err := a.db.Exec(`UPDATE merchant_daily_data SET summary_json = ?, updated_at = ?
		WHERE merchant_id = ? AND shop_id = ? AND fact_date = ? AND source_type = ?`,
		summaryJSON, now, user.MerchantID, task.ShopID, task.Date, task.SourceType)
	if err != nil {
		log.Printf("[excel-summary] update summary failed: merchant=%s shop=%s date=%s err=%v", user.MerchantID, task.ShopID, task.Date, err)
		task.Status = "failed"
		task.Error = "汇总结果入库失败：" + err.Error()
		a.excelSummaryTasks.set(task)
		return
	}
	log.Printf("[excel-summary] summary stored: merchant=%s shop=%s date=%s sourceType=%s file=%s", user.MerchantID, task.ShopID, task.Date, task.SourceType, payload.FileName)

	task.Status = "completed"
	task.Result = map[string]interface{}{
		"date":            task.Date,
		"sourceType":      task.SourceType,
		"dataSubject":     aiResp.DataSubject,
		"timeGranularity": aiResp.TimeGranularity,
		"summary":         aiResp.Summary,
		"keyMetrics":      aiResp.KeyMetrics,
		"highlights":      aiResp.Highlights,
		"concerns":        aiResp.Concerns,
		"suggestions":     aiResp.Suggestions,
		"detail":          aiResp.Detail,
	}
	a.excelSummaryTasks.set(task)
}

// handleOperationDataExcelSummaryStatus 查询 Excel 汇总任务状态（前端轮询）。
func (a *app) handleOperationDataExcelSummaryStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	taskID := r.URL.Query().Get("taskId")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "missing taskId", 40001)
		return
	}
	task, ok := a.excelSummaryTasks.get(taskID)
	if !ok {
		writeError(w, http.StatusNotFound, "task not found", 40004)
		return
	}
	if task.MerchantID != user.MerchantID {
		writeError(w, http.StatusForbidden, "forbidden", 40003)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"taskId":     task.TaskID,
		"fileName":   task.FileName,
		"date":       task.Date,
		"sourceType": task.SourceType,
		"status":     task.Status,
		"result":     task.Result,
		"error":      task.Error,
	})
}

// ===== 灵活 AI 入库（任意格式 Excel → AI 提取结构化事实）=====
//
// 异步任务化（2026-08-18）：AI 分批提取为长任务（可达 100-300s），若同步响应会被
// Cloudflare 100s 回源超时掐断返回 524。改为「提交任务 → 后台 goroutine 执行 →
// 前端轮询 status」：POST 立即返回 taskId，执行进度/结果通过 status 接口获取，
// 单个 HTTP 请求始终 <100s，彻底规避 524。

// flexibleFactsTask 单次灵活入库任务的运行时状态（内存存储，重启即失）。
type flexibleFactsTask struct {
	TaskID       string                 `json:"taskId"`
	MerchantID   string                 `json:"-"`
	ShopID       string                 `json:"-"`
	FileName     string                 `json:"fileName"`
	Status       string                 `json:"status"` // running | completed | failed
	DoneBatches  int                    `json:"doneBatches"`
	TotalBatches int                    `json:"totalBatches"`
	Result       map[string]interface{} `json:"result,omitempty"`
	Error        string                 `json:"error,omitempty"`
	CreatedAt    time.Time              `json:"createdAt"`
	UpdatedAt    time.Time              `json:"updatedAt"`
}

// flexibleFactsTaskStore 内存任务存储（mutex 保护）。
type flexibleFactsTaskStore struct {
	mu    sync.Mutex
	tasks map[string]*flexibleFactsTask
}

func newFlexibleFactsTaskStore() *flexibleFactsTaskStore {
	return &flexibleFactsTaskStore{tasks: make(map[string]*flexibleFactsTask)}
}

func (s *flexibleFactsTaskStore) set(t *flexibleFactsTask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t.UpdatedAt = time.Now().UTC()
	s.tasks[t.TaskID] = t
}

func (s *flexibleFactsTaskStore) get(taskID string) (*flexibleFactsTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[taskID]
	return t, ok
}

const flexibleFactsMaxRows = 150

// flexibleFactsBatchSize 每批送 AI 提取的行数。大文件一次性输出全部 records 会超出
// max_tokens 被截断成非法 JSON，故分批提取再合并。
const flexibleFactsBatchSize = 30

// flexibleFactsMaxTokens 灵活入库 AI 输出上限（高于 report_standard 预设的 8000，防正 JSON 截断）。
const flexibleFactsMaxTokens = 16000

// flexibleFactsFastModel 是灵活入库专用的快速模型。
// 使用 DeepSeek V4 Flash（非思考模式）代替默认的 deepseek-v4-pro，大幅降低结构化解析延迟。
const flexibleFactsFastModel = "deepseek-v4-flash"

const flexibleFactsExtractionPrompt = `你是电商数据结构化专家。下方是用户上传的表格数据（Markdown 格式）。
请识别其数据主题与时间粒度，并把每一行拆解为「维度字段(分类/文本)」与「指标字段(数值)」。
仅输出如下 JSON，不要任何额外文字、不要用 markdown 代码块包裹：
{
  "data_subject": "数据主题",
  "time_granularity": "day|week|month|none",
  "records": [
    { "fact_date": "YYYY-MM-DD 或空字符串", "dimensions": {"维度名":"值"}, "metrics": {"指标名":数值} }
  ],
  "summary": "一句话说明这批数据"
}`

type flexibleFactsStoreRequest struct {
	ShopID        string                   `json:"shopId"`
	FileName      string                   `json:"fileName"`
	Headers       []string                 `json:"headers"`
	Rows          []map[string]interface{} `json:"rows"`
	Truncated     bool                     `json:"truncated"`
	TotalRowCount int                      `json:"totalRowCount"`
}

type flexibleFactAIRecord struct {
	FactDate   string                 `json:"fact_date"`
	Dimensions map[string]interface{} `json:"dimensions"`
	Metrics    map[string]interface{} `json:"metrics"`
}

type flexibleFactAIResponse struct {
	DataSubject     string                 `json:"data_subject"`
	TimeGranularity string                 `json:"time_granularity"`
	Records         []flexibleFactAIRecord `json:"records"`
	Summary         string                 `json:"summary"`
}

// buildAIReadableTable 将通用表头+行转换为 Markdown 表格文本（AI 易读格式），行数封顶以控制 Token。
func buildAIReadableTable(headers []string, rows []map[string]interface{}, maxRows int) string {
	if len(headers) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("| " + strings.Join(headers, " | ") + " |\n")
	sb.WriteString("|" + strings.Repeat(" --- |", len(headers)) + "\n")
	limit := len(rows)
	if maxRows > 0 && limit > maxRows {
		limit = maxRows
	}
	for i := 0; i < limit; i++ {
		row := rows[i]
		cells := make([]string, 0, len(headers))
		for _, h := range headers {
			val := ""
			if v, ok := row[h]; ok {
				val = toStringLoose(v)
			}
			val = strings.ReplaceAll(strings.TrimSpace(val), "|", "/")
			val = strings.ReplaceAll(val, "\n", " ")
			cells = append(cells, val)
		}
		sb.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	if len(rows) > limit {
		sb.WriteString(fmt.Sprintf("\n（注：原始共 %d 行，此处仅展示前 %d 行）\n", len(rows), limit))
	}
	return sb.String()
}

// extractJSONFromAIOutput 从 AI 输出中提取 JSON 文本，兼容 markdown 代码块包裹与前后缀余文。
func extractJSONFromAIOutput(text string) string {
	text = strings.TrimSpace(text)
	if idx := strings.Index(text, "```"); idx >= 0 {
		rest := text[idx+3:]
		rest = strings.TrimPrefix(strings.TrimSpace(rest), "json")
		rest = strings.TrimPrefix(strings.TrimSpace(rest), "JSON")
		if end := strings.Index(rest, "```"); end >= 0 {
			text = rest[:end]
		} else {
			text = rest
		}
	}
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		text = text[start : end+1]
	}
	return text
}

func (a *app) handleOperationDataFlexibleFacts(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload flexibleFactsStoreRequest
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if err := a.validateMerchantShopAccess(user, payload.ShopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	if len(payload.Headers) == 0 || len(payload.Rows) == 0 {
		writeError(w, http.StatusBadRequest, "无有效表头或数据行", 40001)
		return
	}
	if payload.Truncated {
		log.Printf("[flexible-facts] 客户端已截断：merchant=%s shop=%s file=%s totalRows=%d sentRows=%d", user.MerchantID, payload.ShopID, payload.FileName, payload.TotalRowCount, len(payload.Rows))
	}

	// 行数封顶，控制总 Token 与处理成本
	rows := payload.Rows
	if flexibleFactsMaxRows > 0 && len(rows) > flexibleFactsMaxRows {
		rows = rows[:flexibleFactsMaxRows]
	}
	totalBatches := (len(rows) + flexibleFactsBatchSize - 1) / flexibleFactsBatchSize
	if totalBatches < 1 {
		totalBatches = 1
	}

	token, err := randomToken(10)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create request id", 50001)
		return
	}
	taskID := "flexfacts_" + token

	task := &flexibleFactsTask{
		TaskID:       taskID,
		MerchantID:   user.MerchantID,
		ShopID:       payload.ShopID,
		FileName:     payload.FileName,
		Status:       "running",
		TotalBatches: totalBatches,
		CreatedAt:    time.Now().UTC(),
	}
	a.flexTasks.set(task)

	// 后台异步执行（不占用 HTTP 请求，规避 CF 100s 回源超时）
	go a.runFlexibleFactsTask(task, payload, rows, user)

	// 立即返回任务 ID，前端轮询 status
	writeSuccess(w, map[string]interface{}{
		"taskId":       taskID,
		"totalBatches": totalBatches,
	})
}

// runFlexibleFactsTask 后台执行灵活入库：分批调用 AI 提取并写库，更新任务状态。
func (a *app) runFlexibleFactsTask(task *flexibleFactsTask, payload flexibleFactsStoreRequest, rows []map[string]interface{}, user *merchantUser) {
	requestID := task.TaskID
	// 套餐有效期闭环（2026-09-16）：无生效套餐时跳过 AI 识别（原始数据已入库，
	// 上传主流程不受影响），任务置 skipped 提示续费后可重新上传。
	if planErr := a.ensureMerchantPlanActive(user); planErr != nil {
		log.Printf("[flexible-facts] 套餐未生效，跳过 AI 识别（merchant=%s，code=%d）", user.MerchantID, planErr.Code)
		task.Status = "skipped"
		task.Error = planErr.Message + "（原始数据已正常入库）"
		a.flexTasks.set(task)
		return
	}

	// 分批调用 AI 提取：大文件一次性输出全部 records 会超出 max_tokens 被截断成非法 JSON，
	// 故按 flexibleFactsBatchSize 分批提取，再合并所有 records（主题/粒度/摘要取首个有效批次）。
	var aiResp flexibleFactAIResponse
	gotSubject := false
	for batchStart := 0; batchStart < len(rows); batchStart += flexibleFactsBatchSize {
		batchEnd := batchStart + flexibleFactsBatchSize
		if batchEnd > len(rows) {
			batchEnd = len(rows)
		}
		batchRows := rows[batchStart:batchEnd]
		tableText := buildAIReadableTable(payload.Headers, batchRows, flexibleFactsBatchSize)
		basePrompt := getPrompt("data_ingestion.flexible-facts")
		if basePrompt == "" {
			basePrompt = flexibleFactsExtractionPrompt
		}
		prompt := basePrompt + "\n\n文件名：" + payload.FileName + "\n\n表格数据如下：\n" + tableText

		outcome, execErr := a.executeMerchantAIPreset(context.Background(), user, aiExecuteInput{
			RequestID:       fmt.Sprintf("%s_b%d", requestID, batchStart),
			ClientType:      "web",
			ShopID:          payload.ShopID,
			BizModule:       "flexible_data_ingestion",
			BizID:           requestID,
			ModelPreset:     "report_standard",
			Prompt:          prompt,
			ResponseFormat:  "json_object",
			ForceModelName:  flexibleFactsFastModel,
			DisableThinking: true,
			MaxTokens:       flexibleFactsMaxTokens,
		})
		if execErr != nil {
			log.Printf("[flexible-facts] ai extraction failed: merchant=%s shop=%s file=%s batch=%d err=%v", user.MerchantID, payload.ShopID, payload.FileName, batchStart, execErr)
			task.Status = "failed"
			if apiErr, ok := execErr.(*aiExecutionError); ok {
				task.Error = "AI 识别失败：" + apiErr.Message
			} else {
				task.Error = "AI 识别失败：" + execErr.Error()
			}
			a.flexTasks.set(task)
			return
		}

		outputText := fallbackText(fmt.Sprint(outcome.OutputPayload["text"]), "")
		jsonText := extractJSONFromAIOutput(outputText)
		var batchResp flexibleFactAIResponse
		if err := json.Unmarshal([]byte(jsonText), &batchResp); err != nil {
			// AI 输出容错重试（裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
			if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(jsonText)), &batchResp); err2 != nil {
				log.Printf("[flexible-facts] ai output parse failed: merchant=%s file=%s batch=%d err=%v raw=%.500s", user.MerchantID, payload.FileName, batchStart, err2, outputText)
				task.Status = "failed"
				task.Error = "AI 返回结果无法解析为结构化数据"
				a.flexTasks.set(task)
				return
			}
		}
		aiResp.Records = append(aiResp.Records, batchResp.Records...)
		if !gotSubject {
			aiResp.DataSubject = batchResp.DataSubject
			aiResp.TimeGranularity = batchResp.TimeGranularity
			aiResp.Summary = batchResp.Summary
			gotSubject = true
		}

		// 更新批次进度
		task.DoneBatches = batchStart/flexibleFactsBatchSize + 1
		a.flexTasks.set(task)
	}
	if len(aiResp.Records) == 0 {
		task.Status = "failed"
		task.Error = "AI 未能从文件中提取到有效数据"
		a.flexTasks.set(task)
		return
	}

	now := time.Now().UTC()
	tx, err := a.db.Begin()
	if err != nil {
		task.Status = "failed"
		task.Error = "failed to begin transaction"
		a.flexTasks.set(task)
		return
	}
	defer tx.Rollback()
	stored := 0
	for idx, rec := range aiResp.Records {
		dimensionsJSON := mustJSONText(rec.Dimensions)
		if dimensionsJSON == "" || dimensionsJSON == "null" {
			dimensionsJSON = "{}"
		}
		metricsJSON := mustJSONText(rec.Metrics)
		if metricsJSON == "" || metricsJSON == "null" {
			metricsJSON = "{}"
		}
		var factDate interface{}
		if t, perr := flexibleParseDate(rec.FactDate); perr == nil {
			factDate = t.Format("2006-01-02")
		}
		id := fmt.Sprintf("mff-%d-%d", time.Now().UnixNano(), idx)
		sourceRef := fmt.Sprintf("%s#%s", payload.FileName, rec.FactDate)
		_, err := tx.Exec(`INSERT INTO merchant_flexible_facts (id, merchant_id, shop_id, data_subject, fact_date, time_granularity, dimensions_json, metrics_json, summary_text, source_file_name, source_ref, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, user.MerchantID, payload.ShopID, aiResp.DataSubject, factDate, aiResp.TimeGranularity,
			dimensionsJSON, metricsJSON, aiResp.Summary, payload.FileName, sourceRef, now)
		if err != nil {
			task.Status = "failed"
			task.Error = "failed to store flexible fact: " + err.Error()
			a.flexTasks.set(task)
			return
		}
		stored++
	}
	if err := tx.Commit(); err != nil {
		task.Status = "failed"
		task.Error = "failed to commit: " + err.Error()
		a.flexTasks.set(task)
		return
	}
	log.Printf("[flexible-facts] store success: merchant=%s shop=%s file=%s subject=%s stored=%d", user.MerchantID, payload.ShopID, payload.FileName, aiResp.DataSubject, stored)

	task.Status = "completed"
	task.Result = map[string]interface{}{
		"stored":          stored,
		"dataSubject":     aiResp.DataSubject,
		"timeGranularity": aiResp.TimeGranularity,
		"recordCount":     len(aiResp.Records),
		"summary":         aiResp.Summary,
	}
	a.flexTasks.set(task)

	// 灵活数据入库成功 → 触发全量内容生成（异步；有冷却窗口去重）
	a.maybeTriggerContentPipeline(user, payload.ShopID)
}

// handleOperationDataFlexibleFactsStatus 查询灵活入库任务状态（前端轮询）。
func (a *app) handleOperationDataFlexibleFactsStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	taskID := r.URL.Query().Get("taskId")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "missing taskId", 40001)
		return
	}
	task, ok := a.flexTasks.get(taskID)
	if !ok {
		writeError(w, http.StatusNotFound, "task not found", 40004)
		return
	}
	// 权限：仅任务归属用户可查
	if task.MerchantID != user.MerchantID {
		writeError(w, http.StatusForbidden, "forbidden", 40003)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"taskId":       task.TaskID,
		"fileName":     task.FileName,
		"status":       task.Status,
		"doneBatches":  task.DoneBatches,
		"totalBatches": task.TotalBatches,
		"result":       task.Result,
		"error":        task.Error,
	})
}

func (a *app) handleOperationDataFactsQuery(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 本地缓存旧口径（shops.id）直传时归一到绑定店铺口径（采集数据按绑定值归档）
	shopID = a.normalizeMerchantReadShopID(user, shopID)
	dt := strings.TrimSpace(r.URL.Query().Get("dataType"))
	startDate := strings.TrimSpace(r.URL.Query().Get("startDate"))
	endDate := strings.TrimSpace(r.URL.Query().Get("endDate"))
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	switch dt {
	case "transaction_daily", "product_daily", "traffic_core_daily":
		categoryMap := map[string]string{"transaction_daily": "transaction", "product_daily": "product", "traffic_core_daily": "traffic_core"}
		rows, err := a.queryShopOperationalDaily(user.MerchantID, shopID, categoryMap[dt], startDate, endDate, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	case "traffic_channel_daily":
		rows, err := a.queryChannelOperationalDaily(user.MerchantID, shopID, startDate, endDate, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	case "traffic_channel_summary":
		rows, err := a.queryChannelOperationalSummary(user.MerchantID, shopID, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	case "product_spu":
		rows, err := a.queryProductSPUSnapshots(user.MerchantID, shopID, startDate, endDate, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	case "product_sku":
		rows, err := a.queryProductSKUSnapshots(user.MerchantID, shopID, startDate, endDate, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	case "search_keyword_ranking":
		keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
		rows, err := a.querySearchKeywordRanking(user.MerchantID, shopID, startDate, endDate, keyword, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), 50001)
			return
		}
		writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
	default:
		writeError(w, http.StatusBadRequest, "不支持的dataType", 40001)
	}
}

// ==================== 数据清单与灵活事实查询 ====================

// flexibleSubjectInventory 描述某个灵活数据主题的元信息（字段集/行数/日期范围/粒度）。
type flexibleSubjectInventory struct {
	Subject         string   `json:"subject"`
	TimeGranularity string   `json:"timeGranularity"`
	RowCount        int      `json:"rowCount"`
	MinDate         string   `json:"minDate"`
	MaxDate         string   `json:"maxDate"`
	DimensionKeys   []string `json:"dimensionKeys"`
	MetricKeys      []string `json:"metricKeys"`
	Summary         string   `json:"summary"`
}

// handleOperationDataInventory 返回当前店铺的数据清单：灵活主题列表 + 已存在的固定数据类型。
// 供前端确定性自动布局与后端 AI 布局生成共用。
func (a *app) handleOperationDataInventory(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 本地缓存旧口径（shops.id）直传时归一到绑定店铺口径（采集数据按绑定值归档）
	shopID = a.normalizeMerchantReadShopID(user, shopID)
	subjects, err := a.queryFlexibleInventory(user.MerchantID, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	fixedTypes, err := a.queryFixedDataTypes(user.MerchantID, shopID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"flexibleSubjects": subjects,
		"fixedTypes":       fixedTypes,
	})
}

func (a *app) queryFlexibleInventory(merchantID, shopID string) ([]flexibleSubjectInventory, error) {
	rows, err := a.db.Query(`SELECT data_subject, time_granularity, COUNT(*) AS cnt, MIN(fact_date), MAX(fact_date), MAX(summary_text)
		FROM merchant_flexible_facts WHERE merchant_id = ? AND shop_id = ?
		GROUP BY data_subject, time_granularity ORDER BY data_subject ASC`, merchantID, shopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type subjectMeta struct {
		subject string
		grain   string
		count   int
		minDate string
		maxDate string
		summary string
	}
	var metas []subjectMeta
	for rows.Next() {
		var m subjectMeta
		var minD, maxD sql.NullTime
		var summary sql.NullString
		if err := rows.Scan(&m.subject, &m.grain, &m.count, &minD, &maxD, &summary); err != nil {
			return nil, err
		}
		if minD.Valid {
			m.minDate = minD.Time.Format("2006-01-02")
		}
		if maxD.Valid {
			m.maxDate = maxD.Time.Format("2006-01-02")
		}
		m.summary = summary.String
		metas = append(metas, m)
	}
	result := make([]flexibleSubjectInventory, 0, len(metas))
	for _, m := range metas {
		dimKeys, metKeys, err := a.collectFlexibleFieldKeys(merchantID, shopID, m.subject)
		if err != nil {
			return nil, err
		}
		result = append(result, flexibleSubjectInventory{
			Subject:         m.subject,
			TimeGranularity: m.grain,
			RowCount:        m.count,
			MinDate:         m.minDate,
			MaxDate:         m.maxDate,
			DimensionKeys:   dimKeys,
			MetricKeys:      metKeys,
			Summary:         m.summary,
		})
	}
	return result, nil
}

// collectFlexibleFieldKeys 抽样某主题下的记录，汇总维度字段集与指标字段集。
func (a *app) collectFlexibleFieldKeys(merchantID, shopID, subject string) ([]string, []string, error) {
	rows, err := a.db.Query(`SELECT dimensions_json, metrics_json FROM merchant_flexible_facts
		WHERE merchant_id = ? AND shop_id = ? AND data_subject = ? LIMIT 200`, merchantID, shopID, subject)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	dimSet := map[string]struct{}{}
	metSet := map[string]struct{}{}
	for rows.Next() {
		var dimJSON, metJSON string
		if err := rows.Scan(&dimJSON, &metJSON); err != nil {
			return nil, nil, err
		}
		var dims map[string]interface{}
		if json.Unmarshal([]byte(dimJSON), &dims) == nil {
			for k := range dims {
				dimSet[k] = struct{}{}
			}
		}
		var mets map[string]interface{}
		if json.Unmarshal([]byte(metJSON), &mets) == nil {
			for k := range mets {
				metSet[k] = struct{}{}
			}
		}
	}
	return sortedStringKeys(dimSet), sortedStringKeys(metSet), nil
}

func sortedStringKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// queryFixedDataTypes 探测当前店铺已存在哪些固定表数据类型。
func (a *app) queryFixedDataTypes(merchantID, shopID string) ([]string, error) {
	countQueries := []struct {
		dataType string
		query    string
	}{
		{"transaction_daily", `SELECT COUNT(*) FROM shop_operational_daily WHERE merchant_id = ? AND shop_id = ? AND data_category = 'transaction'`},
		{"product_daily", `SELECT COUNT(*) FROM shop_operational_daily WHERE merchant_id = ? AND shop_id = ? AND data_category = 'product'`},
		{"traffic_core_daily", `SELECT COUNT(*) FROM shop_operational_daily WHERE merchant_id = ? AND shop_id = ? AND data_category = 'traffic_core'`},
		{"traffic_channel_daily", `SELECT COUNT(*) FROM channel_operational_daily WHERE merchant_id = ? AND shop_id = ?`},
		{"traffic_channel_summary", `SELECT COUNT(*) FROM channel_operational_summary WHERE merchant_id = ? AND shop_id = ?`},
		{"product_spu", `SELECT COUNT(*) FROM product_spu_snapshot WHERE merchant_id = ? AND shop_id = ?`},
		{"product_sku", `SELECT COUNT(*) FROM product_sku_snapshot WHERE merchant_id = ? AND shop_id = ?`},
		{"search_keyword_ranking", `SELECT COUNT(*) FROM search_keyword_ranking WHERE merchant_id = ? AND shop_id = ?`},
	}
	types := make([]string, 0)
	for _, cq := range countQueries {
		var cnt int
		if err := a.db.QueryRow(cq.query, merchantID, shopID).Scan(&cnt); err != nil {
			continue
		}
		if cnt > 0 {
			types = append(types, cq.dataType)
		}
	}
	return types, nil
}

// handleOperationDataFlexibleFactsQuery 查询灵活事实表数据（按主题/日期过滤），供前端动态组件取数渲染。
func (a *app) handleOperationDataFlexibleFactsQuery(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	if err := a.validateMerchantShopAccess(user, shopID); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	// 本地缓存旧口径（shops.id）直传时归一到绑定店铺口径（采集数据按绑定值归档）
	shopID = a.normalizeMerchantReadShopID(user, shopID)
	subject := strings.TrimSpace(r.URL.Query().Get("subject"))
	startDate := strings.TrimSpace(r.URL.Query().Get("startDate"))
	endDate := strings.TrimSpace(r.URL.Query().Get("endDate"))
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows, err := a.queryFlexibleFacts(user.MerchantID, shopID, subject, startDate, endDate, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows, "total": len(rows)})
}

func (a *app) queryFlexibleFacts(merchantID, shopID, subject, startDate, endDate string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT id, data_subject, fact_date, time_granularity, dimensions_json, metrics_json, summary_text, source_file_name, created_at
		FROM merchant_flexible_facts WHERE merchant_id = ? AND shop_id = ?`
	args := []interface{}{merchantID, shopID}
	if subject != "" {
		query += ` AND data_subject = ?`
		args = append(args, subject)
	}
	if startDate != "" {
		query += ` AND fact_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND fact_date <= ?`
		args = append(args, endDate)
	}
	query += ` ORDER BY fact_date ASC, created_at ASC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id, dataSubject, grain, dimJSON, metJSON, summary, sourceFile string
		var factDate sql.NullTime
		var createdAt time.Time
		if err := rows.Scan(&id, &dataSubject, &factDate, &grain, &dimJSON, &metJSON, &summary, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{
			"id":              id,
			"dataSubject":     dataSubject,
			"factDate":        "",
			"timeGranularity": grain,
			"summary":         summary,
			"sourceFileName":  sourceFile,
			"createdAt":       createdAt.UTC().Format("2006-01-02 15:04:05"),
		}
		if factDate.Valid {
			item["factDate"] = factDate.Time.Format("2006-01-02")
		}
		var dims map[string]interface{}
		if json.Unmarshal([]byte(dimJSON), &dims) == nil {
			item["dimensions"] = dims
		}
		var mets map[string]interface{}
		if json.Unmarshal([]byte(metJSON), &mets) == nil {
			item["metrics"] = mets
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) queryShopOperationalDaily(merchantID, shopID, dataCategory, startDate, endDate string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT fact_date, metrics_json, source_file_name, created_at FROM shop_operational_daily WHERE merchant_id = ? AND shop_id = ? AND data_category = ?`
	args := []interface{}{merchantID, shopID, dataCategory}
	if startDate != "" {
		query += ` AND fact_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND fact_date <= ?`
		args = append(args, endDate)
	}
	query += ` ORDER BY fact_date DESC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var factDate time.Time
		var metricsJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&factDate, &metricsJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"factDate": factDate.Format("2006-01-02"), "dataCategory": dataCategory, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var metrics map[string]interface{}
		if json.Unmarshal([]byte(metricsJSON), &metrics) == nil {
			item["metrics"] = metrics
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) queryChannelOperationalDaily(merchantID, shopID, startDate, endDate string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT fact_date, channel_l1, metrics_json, source_file_name, created_at FROM channel_operational_daily WHERE merchant_id = ? AND shop_id = ?`
	args := []interface{}{merchantID, shopID}
	if startDate != "" {
		query += ` AND fact_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND fact_date <= ?`
		args = append(args, endDate)
	}
	query += ` ORDER BY fact_date DESC, channel_l1 ASC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var factDate time.Time
		var channelL1, metricsJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&factDate, &channelL1, &metricsJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"factDate": factDate.Format("2006-01-02"), "channelL1": channelL1, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var metrics map[string]interface{}
		if json.Unmarshal([]byte(metricsJSON), &metrics) == nil {
			item["metrics"] = metrics
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) queryChannelOperationalSummary(merchantID, shopID string, limit int) ([]map[string]interface{}, error) {
	rows, err := a.db.Query(`SELECT date_range, channel, metrics_json, source_file_name, created_at FROM channel_operational_summary WHERE merchant_id = ? AND shop_id = ? ORDER BY created_at DESC LIMIT ?`, merchantID, shopID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var dateRange, channel, metricsJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&dateRange, &channel, &metricsJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"dateRange": dateRange, "channel": channel, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var metrics map[string]interface{}
		if json.Unmarshal([]byte(metricsJSON), &metrics) == nil {
			item["metrics"] = metrics
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) queryProductSPUSnapshots(merchantID, shopID, startDate, endDate string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT spu_id, snapshot_date, product_name, item_no, category_l1, category_l2, category_l3, category_l4, brand, jd_price, total_stock, product_status, raw_data_json, source_file_name, created_at FROM product_spu_snapshot WHERE merchant_id = ? AND shop_id = ?`
	args := []interface{}{merchantID, shopID}
	if startDate != "" {
		query += ` AND snapshot_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND snapshot_date <= ?`
		args = append(args, endDate)
	}
	query += ` ORDER BY snapshot_date DESC, spu_id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var spuID, snapshotDate, productName, itemNo, cat1, cat2, cat3, cat4, brand, jdPrice, totalStock, productStatus, rawJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&spuID, &snapshotDate, &productName, &itemNo, &cat1, &cat2, &cat3, &cat4, &brand, &jdPrice, &totalStock, &productStatus, &rawJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"spuId": spuID, "snapshotDate": snapshotDate, "productName": productName, "itemNo": itemNo, "categoryL1": cat1, "categoryL2": cat2, "categoryL3": cat3, "categoryL4": cat4, "brand": brand, "jdPrice": jdPrice, "totalStock": totalStock, "productStatus": productStatus, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var raw map[string]interface{}
		if json.Unmarshal([]byte(rawJSON), &raw) == nil {
			item["rawData"] = raw
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) queryProductSKUSnapshots(merchantID, shopID, startDate, endDate string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT sku_id, spu_id, snapshot_date, product_name, merchant_sku, sales_attribute, item_no, category_l1, category_l2, category_l3, category_l4, shop_category, brand, jd_price, total_stock, available_stock, product_status, created_time, review_count, good_rate, product_link, is_reservation, short_title, raw_data_json, source_file_name, created_at FROM product_sku_snapshot WHERE merchant_id = ? AND shop_id = ?`
	args := []interface{}{merchantID, shopID}
	if startDate != "" {
		query += ` AND snapshot_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND snapshot_date <= ?`
		args = append(args, endDate)
	}
	query += ` ORDER BY snapshot_date DESC, sku_id ASC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var skuID, spuID, snapshotDate, productName, merchantSKU, salesAttr, itemNo, cat1, cat2, cat3, cat4, shopCat, brand, jdPrice, totalStock, availStock, productStatus, createdTime, reviewCount, goodRate, productLink, isReservation, shortTitle, rawJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&skuID, &spuID, &snapshotDate, &productName, &merchantSKU, &salesAttr, &itemNo, &cat1, &cat2, &cat3, &cat4, &shopCat, &brand, &jdPrice, &totalStock, &availStock, &productStatus, &createdTime, &reviewCount, &goodRate, &productLink, &isReservation, &shortTitle, &rawJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"skuId": skuID, "spuId": spuID, "snapshotDate": snapshotDate, "productName": productName, "merchantSku": merchantSKU, "salesAttribute": salesAttr, "itemNo": itemNo, "categoryL1": cat1, "categoryL2": cat2, "categoryL3": cat3, "categoryL4": cat4, "shopCategory": shopCat, "brand": brand, "jdPrice": jdPrice, "totalStock": totalStock, "availableStock": availStock, "productStatus": productStatus, "createdTime": createdTime, "reviewCount": reviewCount, "goodRate": goodRate, "productLink": productLink, "isReservation": isReservation, "shortTitle": shortTitle, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var raw map[string]interface{}
		if json.Unmarshal([]byte(rawJSON), &raw) == nil {
			item["rawData"] = raw
		}
		items = append(items, item)
	}
	return items, nil
}

func (a *app) querySearchKeywordRanking(merchantID, shopID, startDate, endDate, keyword string, limit int) ([]map[string]interface{}, error) {
	query := `SELECT fact_date, sku_id, product_name, keyword, metrics_json, source_file_name, created_at FROM search_keyword_ranking WHERE merchant_id = ? AND shop_id = ?`
	args := []interface{}{merchantID, shopID}
	if startDate != "" {
		query += ` AND fact_date >= ?`
		args = append(args, startDate)
	}
	if endDate != "" {
		query += ` AND fact_date <= ?`
		args = append(args, endDate)
	}
	if keyword != "" {
		query += ` AND keyword LIKE ?`
		args = append(args, "%"+keyword+"%")
	}
	query += ` ORDER BY fact_date DESC, keyword ASC LIMIT ?`
	args = append(args, limit)
	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var factDate time.Time
		var skuID, productName, kw, metricsJSON, sourceFile string
		var createdAt time.Time
		if err := rows.Scan(&factDate, &skuID, &productName, &kw, &metricsJSON, &sourceFile, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{"factDate": factDate.Format("2006-01-02"), "skuId": skuID, "productName": productName, "keyword": kw, "sourceFileName": sourceFile, "createdAt": createdAt.UTC().Format("2006-01-02 15:04:05")}
		var metrics map[string]interface{}
		if json.Unmarshal([]byte(metricsJSON), &metrics) == nil {
			item["metrics"] = metrics
		}
		items = append(items, item)
	}
	return items, nil
}

// ══════════════════════════════════════════════════════════════════════════════
// 运营数据清空 / 备份 / 恢复
// ══════════════════════════════════════════════════════════════════════════════

// operationDataBackupTableNames 是需要清空/备份的运营数据表列表
var operationDataBackupTableNames = []string{
	"shop_operational_daily",
	"channel_operational_daily",
	"channel_operational_summary",
	"product_spu_snapshot",
	"product_sku_snapshot",
	"search_keyword_ranking",
}

// handleOperationDataClear 清空当前商户的所有运营数据（先备份再删除）
func (a *app) handleOperationDataClear(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		ShopID string `json:"shopId"` // 可选，为空则清空该商户全部
	}
	if r.Body != nil && r.ContentLength > 0 {
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
	}

	merchantID := user.MerchantID
	shopID := strings.TrimSpace(payload.ShopID)
	if shopID != "" {
		if err := a.validateMerchantShopAccess(user, shopID); err != nil {
			writeError(w, http.StatusBadRequest, "shopId is invalid", 40003)
			return
		}
	}

	now := time.Now().UTC()

	// ── 1. 导出全部数据为 JSON ──
	backupData := map[string]interface{}{}
	tableCounts := map[string]int{}

	for _, table := range operationDataBackupTableNames {
		rows, err := a.exportOperationalTable(table, merchantID, shopID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to export %s: %v", table, err), 50001)
			return
		}
		tableCounts[table] = len(rows)
		backupData[table] = rows
	}

	// 如果没有任何数据，直接返回
	totalRows := 0
	for _, c := range tableCounts {
		totalRows += c
	}
	if totalRows == 0 {
		writeSuccess(w, map[string]interface{}{
			"message":     "当前没有运营数据可清空",
			"totalRows":   0,
			"backupId":    "",
			"tableCounts": tableCounts,
		})
		return
	}

	// ── 2. JSON 序列化 + gzip 压缩 + base64 编码 ──
	jsonBytes, err := json.Marshal(backupData)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to marshal backup data", 50001)
		return
	}

	var compressedBuf bytes.Buffer
	gzWriter := gzip.NewWriter(&compressedBuf)
	if _, err := gzWriter.Write(jsonBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compress backup data", 50001)
		return
	}
	if err := gzWriter.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to finalize compression", 50001)
		return
	}
	compressedBase64 := base64.StdEncoding.EncodeToString(compressedBuf.Bytes())

	// ── 3. 存储备份记录 ──
	backupID := fmt.Sprintf("backup-%d", now.UnixNano())
	backupName := fmt.Sprintf("清空备份 %s", now.Format("2006-01-02 15:04:05"))
	countsJSON, _ := json.Marshal(tableCounts)

	_, err = a.db.Exec(`INSERT INTO operation_data_backups (id, merchant_id, shop_id, backup_name, table_counts, compressed_data, data_size, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)`,
		backupID, merchantID, shopID, backupName, string(countsJSON), compressedBase64, compressedBuf.Len(), now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save backup record: "+err.Error(), 50001)
		return
	}

	// ── 4. 执行清空（事务） ──
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to begin transaction", 50001)
		return
	}
	defer tx.Rollback()

	for _, table := range operationDataBackupTableNames {
		query := fmt.Sprintf("DELETE FROM %s WHERE merchant_id = ?", table)
		args := []interface{}{merchantID}
		if shopID != "" {
			query += " AND shop_id = ?"
			args = append(args, shopID)
		}
		if _, err := tx.Exec(query, args...); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to clear %s: %v", table, err), 50001)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit clear: "+err.Error(), 50001)
		return
	}

	log.Printf("[operation-data] clear success: merchantID=%s shopID=%s backupId=%s totalRows=%d",
		merchantID, shopID, backupID, totalRows)

	writeSuccess(w, map[string]interface{}{
		"message":     "运营数据已清空，平台已自动创建压缩备份",
		"totalRows":   totalRows,
		"backupId":    backupID,
		"tableCounts": tableCounts,
	})
}

// handleOperationDataBackups 列出当前商户的备份记录
func (a *app) handleOperationDataBackups(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	rows, err := a.db.Query(`SELECT id, shop_id, backup_name, table_counts, data_size, status, created_at, restored_at
		FROM operation_data_backups WHERE merchant_id = ? ORDER BY created_at DESC`, user.MerchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query backups", 50001)
		return
	}
	defer rows.Close()

	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id, shopID, backupName, status string
		var countsJSON string
		var dataSize int64
		var createdAt time.Time
		var restoredAt sql.NullTime
		if err := rows.Scan(&id, &shopID, &backupName, &countsJSON, &dataSize, &status, &createdAt, &restoredAt); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to scan backup row", 50001)
			return
		}
		item := map[string]interface{}{
			"id":         id,
			"shopId":     shopID,
			"backupName": backupName,
			"dataSize":   dataSize,
			"status":     status,
			"createdAt":  createdAt.UTC().Format("2006-01-02 15:04:05"),
		}
		if restoredAt.Valid {
			item["restoredAt"] = restoredAt.Time.UTC().Format("2006-01-02 15:04:05")
		}
		var counts map[string]int
		if json.Unmarshal([]byte(countsJSON), &counts) == nil {
			item["tableCounts"] = counts
		}
		items = append(items, item)
	}

	writeSuccess(w, map[string]interface{}{
		"items": items,
		"total": len(items),
	})
}

// handleOperationDataBackupRoutes 处理 /api/operation-data/backups/ 下的子路由
func (a *app) handleOperationDataBackupRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	path := strings.TrimPrefix(r.URL.Path, "/api/operation-data/backups/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) < 2 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "missing backup id", 40001)
		return
	}
	backupID := parts[0]
	action := parts[1]

	switch action {
	case "restore":
		a.handleOperationDataRestore(w, r, user, backupID)
	case "delete":
		a.handleOperationDataBackupDelete(w, r, user, backupID)
	default:
		writeError(w, http.StatusBadRequest, "unknown action: "+action, 40001)
	}
}

// handleOperationDataRestore 从备份恢复运营数据
func (a *app) handleOperationDataRestore(w http.ResponseWriter, r *http.Request, user *merchantUser, backupID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	// ── 1. 读取备份记录 ──
	var merchantID, shopID, compressedBase64, status string
	var createdAt time.Time
	err := a.db.QueryRow(`SELECT merchant_id, shop_id, compressed_data, status, created_at
		FROM operation_data_backups WHERE id = ? AND merchant_id = ?`, backupID, user.MerchantID).Scan(
		&merchantID, &shopID, &compressedBase64, &status, &createdAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "backup not found", 40400)
		return
	}

	// ── 2. base64 解码 + gzip 解压 ──
	compressedBytes, err := base64.StdEncoding.DecodeString(compressedBase64)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decode backup data", 50001)
		return
	}

	gzReader, err := gzip.NewReader(bytes.NewReader(compressedBytes))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create gzip reader", 50001)
		return
	}
	defer gzReader.Close()

	jsonBytes, err := io.ReadAll(gzReader)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decompress backup data", 50001)
		return
	}

	var backupData map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &backupData); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to parse backup data", 50001)
		return
	}

	// ── 3. 恢复数据（事务） ──
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to begin transaction", 50001)
		return
	}
	defer tx.Rollback()

	restoredCounts := map[string]int{}
	for _, table := range operationDataBackupTableNames {
		rowsRaw, ok := backupData[table]
		if !ok {
			continue
		}
		rowsSlice, ok := rowsRaw.([]interface{})
		if !ok {
			continue
		}
		count := a.restoreOperationalTable(tx, table, rowsSlice)
		restoredCounts[table] = count
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit restore: "+err.Error(), 50001)
		return
	}

	// ── 4. 更新备份状态 ──
	now := time.Now().UTC()
	a.db.Exec(`UPDATE operation_data_backups SET status = 'restored', restored_at = ? WHERE id = ?`, now, backupID)

	totalRestored := 0
	for _, c := range restoredCounts {
		totalRestored += c
	}
	log.Printf("[operation-data] restore success: merchantID=%s backupId=%s totalRestored=%d", user.MerchantID, backupID, totalRestored)

	writeSuccess(w, map[string]interface{}{
		"message":        "数据恢复成功",
		"totalRestored":  totalRestored,
		"restoredCounts": restoredCounts,
	})
}

// handleOperationDataBackupDelete 删除一个备份记录
func (a *app) handleOperationDataBackupDelete(w http.ResponseWriter, r *http.Request, user *merchantUser, backupID string) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	result, err := a.db.Exec(`DELETE FROM operation_data_backups WHERE id = ? AND merchant_id = ?`, backupID, user.MerchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete backup", 50001)
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		writeError(w, http.StatusNotFound, "backup not found", 40400)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"message": "备份已删除",
	})
}

// exportOperationalTable 导出指定运营数据表的全部行（JSON 可序列化格式）
func (a *app) exportOperationalTable(tableName, merchantID, shopID string) ([]map[string]interface{}, error) {
	query := fmt.Sprintf("SELECT * FROM %s WHERE merchant_id = ?", tableName)
	args := []interface{}{merchantID}
	if shopID != "" {
		query += " AND shop_id = ?"
		args = append(args, shopID)
	}
	query += " ORDER BY created_at ASC"

	rows, err := a.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		values := make([]interface{}, len(cols))
		pointers := make([]interface{}, len(cols))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		item := map[string]interface{}{}
		for i, col := range cols {
			val := values[i]
			// 将 []byte 转为 string（MySQL JSON / TEXT 类型通过 driver 返回 []byte）
			if b, ok := val.([]byte); ok {
				item[col] = string(b)
			} else if t, ok := val.(time.Time); ok {
				item[col] = t.UTC().Format("2006-01-02 15:04:05")
			} else {
				item[col] = val
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// restoreOperationalTable 将备份的行数据恢复到指定表
func (a *app) restoreOperationalTable(tx *sql.Tx, tableName string, rowsSlice []interface{}) int {
	if len(rowsSlice) == 0 {
		return 0
	}

	// 获取列名（从第一行）
	firstRow, ok := rowsSlice[0].(map[string]interface{})
	if !ok {
		return 0
	}
	cols := make([]string, 0, len(firstRow))
	for col := range firstRow {
		cols = append(cols, col)
	}
	sort.Strings(cols) // 确定列顺序

	// 构建 INSERT 语句
	placeholders := make([]string, len(cols))
	for i := range cols {
		placeholders[i] = "?"
	}
	colList := strings.Join(cols, ", ")
	updateList := make([]string, 0, len(cols))
	for _, col := range cols {
		if col == "id" {
			continue
		}
		updateList = append(updateList, fmt.Sprintf("%s = VALUES(%s)", col, col))
	}
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON DUPLICATE KEY UPDATE %s",
		tableName, colList, strings.Join(placeholders, ", "), strings.Join(updateList, ", "))

	count := 0
	for _, rowRaw := range rowsSlice {
		row, ok := rowRaw.(map[string]interface{})
		if !ok {
			continue
		}
		args := make([]interface{}, len(cols))
		for i, col := range cols {
			args[i] = row[col]
		}
		if _, err := tx.Exec(query, args...); err != nil {
			log.Printf("[restore] failed to insert row into %s: %v", tableName, err)
			continue
		}
		count++
	}
	return count
}

// ==================== 上传数据日历 ====================

// calendarDayInfo 单日上传数据概况
type calendarDayInfo struct {
	Date            string   `json:"date"`
	Categories      []string `json:"categories"`
	SourceFileNames []string `json:"sourceFileNames"`
	CreatedAt       string   `json:"createdAt"`
	RowCount        int      `json:"rowCount"`
}

// queryShopOperationalCalendar 按月查询运营数据表，聚合每日数据类别覆盖情况。
// 以店铺数据库内实际存储的 fact_date（业务日期）为准：一次上传覆盖 1-10 号数据时，
// 10 个 fact_date 都会在日历中标记为"已上传"。
// 数据来源覆盖全部运营数据表：shop_operational_daily、channel_operational_daily、
// merchant_flexible_facts、product_spu_snapshot、product_sku_snapshot、search_keyword_ranking。
func (a *app) queryShopOperationalCalendar(merchantID, shopID, startDate, endDate string) (map[string]*calendarDayInfo, error) {
	result := make(map[string]*calendarDayInfo)
	categoryOrder := map[string]int{
		"transaction": 0, "product": 1, "traffic_core": 2, "traffic_channel": 3,
		"flexible": 4, "product_spu": 5, "product_sku": 6, "search_keyword": 7,
	}

	ensureInfo := func(dateStr string) *calendarDayInfo {
		info, exists := result[dateStr]
		if !exists {
			info = &calendarDayInfo{Date: dateStr, Categories: []string{}, SourceFileNames: []string{}}
			result[dateStr] = info
		}
		return info
	}
	addCategory := func(info *calendarDayInfo, cat string) {
		for _, c := range info.Categories {
			if c == cat {
				return
			}
		}
		info.Categories = append(info.Categories, cat)
	}
	addSourceFile := func(info *calendarDayInfo, file string) {
		if file == "" {
			return
		}
		for _, f := range info.SourceFileNames {
			if f == file {
				return
			}
		}
		info.SourceFileNames = append(info.SourceFileNames, file)
	}
	touchCreatedAt := func(info *calendarDayInfo, createdAt time.Time) {
		createdStr := createdAt.UTC().Format("2006-01-02 15:04:05")
		if info.CreatedAt == "" || createdStr > info.CreatedAt {
			info.CreatedAt = createdStr
		}
	}

	// 通用扫描器：查询指定表，将结果合并到日历
	scanTable := func(query string, args []interface{}, fixedCat string, hasCatCol bool) error {
		rows, err := a.db.Query(query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var factDate time.Time
			var sourceFile string
			var createdAt time.Time
			var dataCat string
			if hasCatCol {
				if err := rows.Scan(&factDate, &dataCat, &sourceFile, &createdAt); err != nil {
					return err
				}
				cat := dataCat
				if cat == "" {
					cat = fixedCat
				}
				dateStr := factDate.Format("2006-01-02")
				info := ensureInfo(dateStr)
				addCategory(info, cat)
				addSourceFile(info, sourceFile)
				touchCreatedAt(info, createdAt)
				info.RowCount++
			} else {
				if err := rows.Scan(&factDate, &sourceFile, &createdAt); err != nil {
					return err
				}
				dateStr := factDate.Format("2006-01-02")
				info := ensureInfo(dateStr)
				addCategory(info, fixedCat)
				addSourceFile(info, sourceFile)
				touchCreatedAt(info, createdAt)
				info.RowCount++
			}
		}
		return nil
	}

	// ── 1. shop_operational_daily：transaction / product / traffic_core ──
	if err := scanTable(
		`SELECT fact_date, data_category, source_file_name, created_at FROM shop_operational_daily
		 WHERE merchant_id = ? AND shop_id = ? AND fact_date >= ? AND fact_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "", true,
	); err != nil {
		return nil, err
	}

	// ── 2. channel_operational_daily：traffic_channel ──
	if err := scanTable(
		`SELECT fact_date, source_file_name, created_at FROM channel_operational_daily
		 WHERE merchant_id = ? AND shop_id = ? AND fact_date >= ? AND fact_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "traffic_channel", false,
	); err != nil {
		return nil, err
	}

	// ── 3. merchant_flexible_facts：flexible ──
	if err := scanTable(
		`SELECT fact_date, source_file_name, created_at FROM merchant_flexible_facts
		 WHERE merchant_id = ? AND shop_id = ? AND fact_date >= ? AND fact_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "flexible", false,
	); err != nil {
		return nil, err
	}

	// ── 4. product_spu_snapshot：product_spu ──
	if err := scanTable(
		`SELECT snapshot_date, source_file_name, created_at FROM product_spu_snapshot
		 WHERE merchant_id = ? AND shop_id = ? AND snapshot_date >= ? AND snapshot_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "product_spu", false,
	); err != nil {
		return nil, err
	}

	// ── 5. product_sku_snapshot：product_sku ──
	if err := scanTable(
		`SELECT snapshot_date, source_file_name, created_at FROM product_sku_snapshot
		 WHERE merchant_id = ? AND shop_id = ? AND snapshot_date >= ? AND snapshot_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "product_sku", false,
	); err != nil {
		return nil, err
	}

	// ── 6. search_keyword_ranking：search_keyword ──
	if err := scanTable(
		`SELECT fact_date, source_file_name, created_at FROM search_keyword_ranking
		 WHERE merchant_id = ? AND shop_id = ? AND fact_date >= ? AND fact_date <= ?`,
		[]interface{}{merchantID, shopID, startDate, endDate}, "search_keyword", false,
	); err != nil {
		return nil, err
	}

	// 按固定顺序排序类别
	for _, info := range result {
		sort.Slice(info.Categories, func(i, j int) bool {
			return categoryOrder[info.Categories[i]] < categoryOrder[info.Categories[j]]
		})
	}

	return result, nil
}

// handleOperationDataUploadCalendar GET /api/operation-data/upload-calendar
// 按月返回每日数据上传覆盖情况
// 以店铺数据库内实际存储的 fact_date（业务日期）为准，而非上传提交时间。
func (a *app) handleOperationDataUploadCalendar(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	// 使用 ensureOperationShopAccess 归一化 shopID：为空时回退到用户主店铺
	shopID, err := a.ensureOperationShopAccess(user, r.URL.Query().Get("shopId"))
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}

	now := time.Now()
	year, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("year")))
	month, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("month")))
	if year <= 0 {
		year = now.Year()
	}
	if month < 1 || month > 12 {
		month = int(now.Month())
	}

	// 计算月份起止日期
	startDate := fmt.Sprintf("%04d-%02d-01", year, month)
	daysInMonth := time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC).Day()
	endDate := fmt.Sprintf("%04d-%02d-%02d", year, month, daysInMonth)

	dates, err := a.queryShopOperationalCalendar(user.MerchantID, shopID, startDate, endDate)
	if err != nil {
		log.Printf("[upload_calendar] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	// 组装统计
	totalDaysWithData := len(dates)
	categoryCounts := map[string]int{
		"transaction": 0, "product": 0, "traffic_core": 0, "traffic_channel": 0,
		"flexible": 0, "product_spu": 0, "product_sku": 0, "search_keyword": 0,
	}
	for _, info := range dates {
		for _, c := range info.Categories {
			categoryCounts[c]++
		}
	}

	writeSuccess(w, map[string]interface{}{
		"year":      year,
		"month":     month,
		"shopId":    shopID,
		"startDate": startDate,
		"endDate":   endDate,
		"dates":     dates,
		"summary": map[string]interface{}{
			"totalDaysWithData": totalDaysWithData,
			"totalDaysInMonth":  daysInMonth,
			"categoryCounts":    categoryCounts,
		},
	})
}

// uploadCalendarMonthInfo 月份覆盖概况
type uploadCalendarMonthInfo struct {
	Year           int  `json:"year"`
	Month          int  `json:"month"`
	DaysWithData   int  `json:"daysWithData"`
	HasTransaction bool `json:"hasTransaction"`
	HasProduct     bool `json:"hasProduct"`
	HasTrafficCore bool `json:"hasTrafficCore"`
	HasChannel     bool `json:"hasChannel"`
	HasFlexible    bool `json:"hasFlexible"`
	HasProductSpu  bool `json:"hasProductSpu"`
	HasProductSku  bool `json:"hasProductSku"`
	HasKeyword     bool `json:"hasKeyword"`
}

// uploadCalendarOverview 全量数据覆盖概况
type uploadCalendarOverview struct {
	MinDate           string                    `json:"minDate"`
	MaxDate           string                    `json:"maxDate"`
	TotalDaysWithData int                       `json:"totalDaysWithData"`
	Months            []uploadCalendarMonthInfo `json:"months"`
	ShopID            string                    `json:"shopId"`
}

// queryShopOperationalCalendarOverview 扫描全量运营数据表，返回数据覆盖的完整日期范围与分月概况。
// 数据来源：shop_operational_daily + channel_operational_daily，以 fact_date 为准。
func (a *app) queryShopOperationalCalendarOverview(merchantID, shopID string) (*uploadCalendarOverview, error) {
	// 收集所有有数据的日期及其类别
	type dayCats struct {
		cats map[string]bool
	}
	allDays := make(map[string]*dayCats)

	// 通用扫描器：查询指定表的 distinct 日期，标记类别
	scanDistinct := func(query string, args []interface{}, fixedCat string, hasCatCol bool) error {
		rows, err := a.db.Query(query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var factDate time.Time
			var cat string
			if hasCatCol {
				if err := rows.Scan(&factDate, &cat); err != nil {
					return err
				}
				if cat == "" {
					cat = fixedCat
				}
			} else {
				if err := rows.Scan(&factDate); err != nil {
					return err
				}
				cat = fixedCat
			}
			dateStr := factDate.Format("2006-01-02")
			dc, exists := allDays[dateStr]
			if !exists {
				dc = &dayCats{cats: make(map[string]bool)}
				allDays[dateStr] = dc
			}
			dc.cats[cat] = true
		}
		return nil
	}

	// 1. shop_operational_daily (有 data_category 列)
	if err := scanDistinct(
		`SELECT DISTINCT fact_date, data_category FROM shop_operational_daily WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "", true,
	); err != nil {
		return nil, err
	}

	// 2. channel_operational_daily
	if err := scanDistinct(
		`SELECT DISTINCT fact_date FROM channel_operational_daily WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "traffic_channel", false,
	); err != nil {
		return nil, err
	}

	// 3. merchant_flexible_facts
	if err := scanDistinct(
		`SELECT DISTINCT fact_date FROM merchant_flexible_facts WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "flexible", false,
	); err != nil {
		return nil, err
	}

	// 4. product_spu_snapshot
	if err := scanDistinct(
		`SELECT DISTINCT snapshot_date FROM product_spu_snapshot WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "product_spu", false,
	); err != nil {
		return nil, err
	}

	// 5. product_sku_snapshot
	if err := scanDistinct(
		`SELECT DISTINCT snapshot_date FROM product_sku_snapshot WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "product_sku", false,
	); err != nil {
		return nil, err
	}

	// 6. search_keyword_ranking
	if err := scanDistinct(
		`SELECT DISTINCT fact_date FROM search_keyword_ranking WHERE merchant_id = ? AND shop_id = ?`,
		[]interface{}{merchantID, shopID}, "search_keyword", false,
	); err != nil {
		return nil, err
	}

	if len(allDays) == 0 {
		return &uploadCalendarOverview{
			MinDate:           "",
			MaxDate:           "",
			TotalDaysWithData: 0,
			Months:            []uploadCalendarMonthInfo{},
			ShopID:            shopID,
		}, nil
	}

	// 收集排序后的日期
	sortedDates := make([]string, 0, len(allDays))
	for d := range allDays {
		sortedDates = append(sortedDates, d)
	}
	sort.Strings(sortedDates)

	// 按月聚合
	monthMap := make(map[string]*uploadCalendarMonthInfo)
	for _, dateStr := range sortedDates {
		y, m := dateStr[:4], dateStr[5:7]
		yearInt, _ := strconv.Atoi(y)
		monthInt, _ := strconv.Atoi(m)
		key := fmt.Sprintf("%s-%s", y, m)
		mi, exists := monthMap[key]
		if !exists {
			mi = &uploadCalendarMonthInfo{Year: yearInt, Month: monthInt}
			monthMap[key] = mi
		}
		mi.DaysWithData++
		dc := allDays[dateStr]
		if dc.cats["transaction"] {
			mi.HasTransaction = true
		}
		if dc.cats["product"] {
			mi.HasProduct = true
		}
		if dc.cats["traffic_core"] {
			mi.HasTrafficCore = true
		}
		if dc.cats["traffic_channel"] {
			mi.HasChannel = true
		}
		if dc.cats["flexible"] {
			mi.HasFlexible = true
		}
		if dc.cats["product_spu"] {
			mi.HasProductSpu = true
		}
		if dc.cats["product_sku"] {
			mi.HasProductSku = true
		}
		if dc.cats["search_keyword"] {
			mi.HasKeyword = true
		}
	}

	// 转为有序切片
	months := make([]uploadCalendarMonthInfo, 0, len(monthMap))
	for _, dateStr := range sortedDates {
		y, m := dateStr[:4], dateStr[5:7]
		key := fmt.Sprintf("%s-%s", y, m)
		if mi, exists := monthMap[key]; exists {
			// 去重：只在第一次遇到该月时加入
			alreadyAdded := false
			for _, existing := range months {
				if existing.Year == mi.Year && existing.Month == mi.Month {
					alreadyAdded = true
					break
				}
			}
			if !alreadyAdded {
				months = append(months, *mi)
			}
		}
	}

	return &uploadCalendarOverview{
		MinDate:           sortedDates[0],
		MaxDate:           sortedDates[len(sortedDates)-1],
		TotalDaysWithData: len(sortedDates),
		Months:            months,
		ShopID:            shopID,
	}, nil
}

// handleOperationDataUploadCalendarOverview GET /api/operation-data/upload-calendar/overview
// 扫描全量运营数据，返回数据覆盖的完整日期范围与分月概况。
func (a *app) handleOperationDataUploadCalendarOverview(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	shopID, err := a.ensureOperationShopAccess(user, r.URL.Query().Get("shopId"))
	if err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}

	overview, err := a.queryShopOperationalCalendarOverview(user.MerchantID, shopID)
	if err != nil {
		log.Printf("[upload_calendar_overview] 查询失败：%v", err)
		writeError(w, http.StatusInternalServerError, "查询失败", 50001)
		return
	}

	writeSuccess(w, overview)
}
