package main

// market_index.go · 主平台市场指数（market-index）模块
//
// 本文件从行业数据后端 `运营后台/行业数据后端/market_index.go` 复刻而来，
// 但与行业数据后端完全独立：不读写 `datanexus_industry` 库，不依赖行业数据后端
// 任何代码，所有逻辑、表查询、DeepSeek 调用均在本文件内自包含。
//
// 与行业数据后端的关键差异：
//   - 表名：指数表 `industry_market_index`（同名，主平台业务库尚无此表）；
//     设置表改为 `industry_market_settings`（避免与主平台可能的 `industry_settings` 冲突）。
//   - DeepSeek 密钥：复用主平台后端 `ai_provider_api_keys` 表密钥池
//     （`resolveProviderConfigs("deepseek")`，合并 DB 活跃 Key + env 兜底），
//     不走中转网关、不计量商户额度；不读行业后端的 `DEEPSEEK_API_KEY`。
//   - ID 生成：复用主平台 `randomToken(32)`，不定义 `newIndustryID`。
//   - app 字段：使用 `a.liveMarketStates`（sync.Map，key=industryCode，由主代理在 main.go 的 app struct 中添加）。
//   - 鉴权处理器签名：商户 `*merchantUser`、管理员 `*adminUser`（主平台中间件）。
//   - 日志前缀：`[platform:market_index]`。
//   - 路由注册与启动调用：本文件不注册路由、不写 main 调用，由主代理在 main.go 中接入。

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ─── DeepSeek 调用（复用主平台后端密钥池）─────────────────────────────────
//
// callDeepSeek 直连 DeepSeek chat/completions（非流式），密钥从主平台后端
// ai_provider_api_keys 表读取（provider_code = "deepseek"），与主平台 AI 模型
// 中转共用同一把密钥池（resolveProviderConfigs 合并 DB 活跃 Key + env 兜底），
// 但不走中转网关、不计量商户额度。temperature 0.3、response_format json_object、
// thinking disabled、300s 超时、复用 http.Client。

type deepSeekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type deepSeekRequest struct {
	Model          string            `json:"model"`
	Messages       []deepSeekMessage `json:"messages"`
	Temperature    float64           `json:"temperature"`
	MaxTokens      int               `json:"max_tokens"`
	Stream         bool              `json:"stream"`
	ResponseFormat *deepSeekRespFmt  `json:"response_format,omitempty"`
	Thinking       *deepSeekThinking `json:"thinking,omitempty"`
}

type deepSeekRespFmt struct {
	Type string `json:"type"`
}

type deepSeekThinking struct {
	Type string `json:"type"`
}

type deepSeekResponse struct {
	Choices []struct {
		Message deepSeekMessage `json:"message"`
	} `json:"choices"`
	Error *deepSeekAPIError `json:"error,omitempty"`
}

type deepSeekAPIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// deepSeekHTTPClient 复用 HTTP 连接池，超时 300s（月度批量生成可能需要较长思考时间）。
var deepSeekHTTPClient = &http.Client{
	Timeout: 300 * time.Second,
}

// callDeepSeek 调用 DeepSeek flash 模型（非流式），返回 choices[0].message.content。
// systemPrompt 为系统提示词，userPrompt 为用户提示词，maxTokens 限制输出长度。
// 密钥从主平台 ai_provider_api_keys 表读取（provider_code = "deepseek"），
// 复用 resolveProviderConfigs 的密钥池（含 DB 活跃 Key + env 兜底），但不走中转网关。
func (a *app) callDeepSeek(systemPrompt, userPrompt string, maxTokens int) (string, error) {
	configs, err := a.resolveProviderConfigs("deepseek")
	if err != nil {
		return "", fmt.Errorf("解析 DeepSeek 密钥失败: %w", err)
	}
	if len(configs) == 0 {
		return "", fmt.Errorf("DeepSeek 密钥未配置（ai_provider_api_keys 表无活跃 Key 且环境变量缺失）")
	}
	cfg := configs[0]
	model := strings.TrimSpace(cfg.DefaultModelName)
	if model == "" {
		model = "deepseek-v4-flash"
	}

	reqBody := deepSeekRequest{
		Model: model,
		Messages: []deepSeekMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:    0.3,
		MaxTokens:      maxTokens,
		Stream:         false,
		ResponseFormat: &deepSeekRespFmt{Type: "json_object"},
		Thinking:       &deepSeekThinking{Type: "disabled"},
	}

	raw, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	url := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := deepSeekHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("调用 DeepSeek 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("DeepSeek 返回 HTTP %d: %s", resp.StatusCode, string(body))
	}

	var dsResp deepSeekResponse
	if err := json.Unmarshal(body, &dsResp); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}

	if dsResp.Error != nil {
		return "", fmt.Errorf("DeepSeek API 错误: %s", dsResp.Error.Message)
	}

	if len(dsResp.Choices) == 0 {
		return "", fmt.Errorf("DeepSeek 返回空 choices")
	}

	content := strings.TrimSpace(dsResp.Choices[0].Message.Content)
	log.Printf("[platform:market_index] DeepSeek 调用成功 (model=%s, max_tokens=%d, key=%s)", model, maxTokens, cfg.KeyName)
	return content, nil
}

// ─── 时区 & 通用工具 ───────────────────────────────────────────────────

// cstLocation 主平台东八区时区（Asia/Shanghai，回退到 FixedZone CST+8）。
var cstLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// cstNow 返回当前东八区时间。
func cstNow() time.Time {
	return time.Now().In(cstLocation)
}

// round1 保留 1 位小数。
func round1(v float64) float64 {
	val, _ := strconv.ParseFloat(fmt.Sprintf("%.1f", v), 64)
	return val
}

// ensureStr 确保字符串非空（用于 JSON 序列化兜底）。
func ensureStr(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// normalizeHotCategory 把模型返回的领涨类目归一化到 subCats 中的某个标准名称。
// 模型偶尔会返回 "礼券"/"礼包"/"蟹" 等简写，这里做模糊匹配兜底。
//
// fresh_food 行业（subCats == freshFoodSubCategories）保留原蟹类模糊匹配逻辑
// （向后兼容现存数据）；其他行业用通用包含匹配，无匹配时返回 subCats[0] 保证前端不空。
func normalizeHotCategory(s string, subCats []string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	cats := subCats
	if len(cats) == 0 {
		cats = freshFoodSubCategories
	}
	for len(cats) < 4 {
		cats = append(cats, cats[0])
	}

	// fresh_food 兼容：保留原蟹类简写模糊匹配（"蟹"→"大闸蟹生鲜类" 等）
	if isFreshFoodSubCats(subCats) {
		lower := strings.ToLower(s)
		switch {
		case strings.Contains(s, "生鲜") || strings.Contains(lower, "fresh"):
			return cats[0] // "生鲜水产"
		case strings.Contains(s, "礼券") || strings.Contains(lower, "voucher"):
			return cats[2] // "大闸蟹礼券"
		case strings.Contains(s, "礼包") || strings.Contains(lower, "package"):
			return cats[3] // "大闸蟹礼包"
		case strings.Contains(s, "蟹") || strings.Contains(lower, "crab"):
			return cats[1] // "大闸蟹生鲜类"
		}
	}

	// 通用：精确 / 包含匹配到 subCats 之一
	for _, c := range cats {
		if s == c || strings.Contains(s, c) || strings.Contains(c, s) {
			return c
		}
	}
	// 无匹配 → 返回第一个子类目（保证前端渲染不空）
	return cats[0]
}

// seededJitter 基于日期 + 盐生成确定性抖动（-1..1），让估算值呈现非整数真实感。
// 同一日期同一盐始终返回同一值（幂等），不同维度用不同盐使其互不相关。
func seededJitter(dateStr, salt string) float64 {
	s := dateStr + ":" + salt
	var h uint32 = 2166136261 // FNV offset
	for _, c := range s {
		h ^= uint32(c)
		h *= 16777619 // FNV prime
	}
	return (float64(h%2000) / 1000.0) - 1.0
}

// ─── 京东单日流量分布（24h）─────────────────────────────────────────────
//
// 实时模拟器依赖这套权重把「日全量」按时间进度分摊到「今日累计」：
// 60s 刷新时 cumBase = 日全量 × jdCumulativeWeight(now)；
// 5s 推进时 growth 增量 = 日全量 × 当前小时权重 × (5/3600) × 随机系数。

// jdHourWeights 京东平台 24 小时流量权重（电商典型日曲线）。
// 黄金时段 20-22 最高，凌晨 2-4 谷底。sum 略偏离 1，使用前归一化。
var jdHourWeights = [24]float64{
	0.012, 0.008, 0.006, 0.006, 0.008, 0.015, // 0-5 凌晨谷底
	0.025, 0.035, 0.045, 0.055,               // 6-9 早晨上升
	0.060, 0.058, 0.045,                      // 10-12 上午高峰
	0.040, 0.052,                             // 13-14 午后
	0.060, 0.062, 0.058,                      // 15-17 下午高峰
	0.060, 0.065, 0.075, 0.080,               // 18-21 晚间黄金
	0.055, 0.030,                             // 22-23 深夜回落
}

// jdNormalizedWeights 把 jdHourWeights 归一化为总和 1.0。
var jdNormalizedWeights = func() [24]float64 {
	var sum float64
	for _, w := range jdHourWeights {
		sum += w
	}
	var out [24]float64
	for i, w := range jdHourWeights {
		out[i] = w / sum
	}
	return out
}()

// jdCumulativeWeight 返回从 0 点到 t 时刻的累计权重（0..1）。
// 凌晨接近 0，午夜前接近 1；用于把日总量按时间进度分摊到「今日累计」卡片。
func jdCumulativeWeight(t time.Time) float64 {
	hour := t.Hour()
	min := t.Minute()
	sec := t.Second()
	var cum float64
	for i := 0; i < hour; i++ {
		cum += jdNormalizedWeights[i]
	}
	// 当前小时内的进度
	frac := float64(min*60+sec) / 3600.0
	cum += jdNormalizedWeights[hour] * frac
	return cum
}

// ─── 数据结构 ──────────────────────────────────────────────────────────

// dsDayIndex DeepSeek 返回的日指数条目。
type dsDayIndex struct {
	Date            string  `json:"date"`
	Overall         float64 `json:"overall"`
	Fresh           float64 `json:"fresh"`
	Crab            float64 `json:"crab"`
	Voucher         float64 `json:"voucher"`
	Package         float64 `json:"package"`
	Trend           string  `json:"trend"`
	Factors         string  `json:"factors"`
	Summary         string  `json:"summary"`
	TotalGmv        float64 `json:"totalGmv"`        // 全市场总成交额（万元）
	OrderCount      float64 `json:"orderCount"`      // 订单量（万单）
	AvgPrice        float64 `json:"avgPrice"`        // 平均客单价（元）
	ActiveMerchants int     `json:"activeMerchants"` // 活跃商家数
	ConversionRate  float64 `json:"conversionRate"`  // 转化率（%）
	HotCategory     string  `json:"hotCategory"`     // 领涨类目
}

type dsMonthResponse struct {
	Days []dsDayIndex `json:"days"`
}

// marketIndexRow 表示一日的市场电商趋势指数。
type marketIndexRow struct {
	ID              string  `json:"-"`
	UserID          string  `json:"-"` // 归属用户（数据按用户隔离，同一行业不同用户各有一套指数序列）
	IndexDate       string  `json:"date"`
	OverallIndex    float64 `json:"overall"`
	FreshAquaticIdx float64 `json:"fresh"`
	HairyCrabIdx    float64 `json:"crab"`
	GiftVoucherIdx  float64 `json:"voucher"`
	GiftPackageIdx  float64 `json:"package"`
	IsPredicted     bool    `json:"isPredicted"`
	TrendDirection  string  `json:"trend"`
	ChangeRate      float64 `json:"changeRate"`
	KeyFactors      string  `json:"factors,omitempty"`
	AnalysisSummary string  `json:"summary,omitempty"`
	TotalGmv        float64 `json:"-"`               // 全市场总成交额（万元）— 内部使用，不输出给前端
	OrderCount      float64 `json:"-"`               // 全市场订单量（万单）— 内部使用，不输出给前端
	AvgPrice        float64 `json:"avgPrice"`        // 平均客单价（元）
	ActiveMerchants int     `json:"activeMerchants"` // 活跃商家数
	ConversionRate  float64 `json:"conversionRate"`  // 转化率（%）
	HotCategory     string  `json:"hotCategory"`     // 领涨类目
}

// liveMarketState 实时模拟器状态。
//
// 指标分两类：
//   - 累计型（totalGmv / orderCount）：当日累计值，跨日归零、日内单调上扬。
//     live 值 = cumBase + growth + baseNoise，三者中 cumBase/baseNoise 固定、growth 单调递增 → 严格单调递增。
//   - 瞬时型（avgPrice / activeMerchants / conversionRate）：反映当前状态，跨日保留连续、日内可上可下。
//     live 值 = base + drift，drift 均值回归随机浮动。
//
// baseIsPlaceholder 标记「跨日后新数据尚未生成」的占位状态：此时累计型基准归零（新一天还没成交），
// 瞬时型基准沿用昨日值（连续过渡、不清空），等待 0AM 定时任务生成真实数据后升级为真实基准
// （升级时累计型用 max 保护防下降，瞬时型更新基准并保留漂移）。
type liveMarketState struct {
	base              marketIndexRow     // 基准数据（今日实际值 或 占位归零值），TotalGmv/OrderCount 为日全量
	cumBase           map[string]float64 // 累计型基准（日全量 × 当日时间进度，5s growth 叠加其上）
	growth            map[string]float64 // 累计增长（绝对量，单调上扬，累计型指标用）
	drift             map[string]float64 // 漂移量（均值回归的随机浮动，瞬时型指标用）
	baseNoise         map[string]float64 // 一次性噪声（加载基准时生成，累计型指标制造非整数真实感）
	r                 *rand.Rand         // 随机数生成器（在 mu 保护下使用）
	mu                sync.RWMutex       // 并发安全锁
	loaded            bool               // 是否已加载基准数据
	baseIsPlaceholder bool               // 基准是否为占位（跨日后新数据未生成时的归零状态）
}

// ─── ID 生成 ──────────────────────────────────────────────────────────

// newMarketIndexID 生成市场指数行 ID（复用主平台 randomToken，不引入 newIndustryID）。
func newMarketIndexID() string {
	id, err := randomToken(32)
	if err != nil {
		panic("newMarketIndexID: rand failed: " + err.Error())
	}
	return id
}

// ─── 提示词 ──────────────────────────────────────────────────────────

// marketIndexFreshFoodPrompt 是生鲜食品（大闸蟹）行业的系统提示词。
// 保留为独立常量，确保 fresh_food 行业（含历史蟹数据）生成结果与改前完全一致。
const marketIndexFreshFoodPrompt = `你是大闸蟹电商行业数据分析专家，专注生鲜水产、大闸蟹类目、大闸蟹礼券、大闸蟹礼包的电商趋势分析。
根据大闸蟹行业季节性规律生成每日电商趋势指数（0-100）及交易规模多维数据。

关键季节规律：
- 1-3月：深淡季，春节礼券兑换小高峰，指数 20-35
- 4-6月：淡季养殖期，指数 30-40
- 7-8月：预售准备期，礼券开始销售，指数 40-55
- 9月：旺季启动，中秋节驱动礼券/礼包暴增，指数 70-90
- 10月：巅峰期，国庆+鲜活销售高峰，指数 85-95
- 11月：旺季后半，双十一促销，指数 70-85
- 12月：收尾期，指数 50-65

2026年中秋节10月6日，国庆10月1-7日。周末指数比工作日高5-10%。
相邻日变化不超过±15%。

交易规模多维数据生成规则（与指数强相关，随季节波动）：
- totalGmv 全市场总成交额（万元）：淡季 500-2000，旺季 8000-25000，国庆/中秋峰值可达 30000；与 overall 指数正相关
- orderCount 全市场订单量（万单）：= totalGmv / avgPrice（保持量纲自洽），旺季 30-80 万单
- avgPrice 平均客单价（元）：礼券/礼包主导期较高 350-600，鲜活主导期 200-350
- activeMerchants 活跃商家数：淡季 200-400，旺季 800-1500
- conversionRate 转化率（%）：淡季 1.5-3%，旺季 5-9%，节日当天可达 10%
- hotCategory 领涨类目：从"生鲜水产/大闸蟹生鲜类/大闸蟹礼券/大闸蟹礼包"中选当日涨幅最大或最热的类目

严格返回JSON，不要其他文字。`

// freshFoodSubCategories 是 fresh_food 行业固定子类目（兼容现存蟹数据语义）。
var freshFoodSubCategories = []string{"生鲜水产", "大闸蟹生鲜类", "大闸蟹礼券", "大闸蟹礼包"}

// marketIndexSystemTemplate 指定行业市场指数系统提示词模板（含占位符）：
// 占位符依次为「行业名」「类目列表」「行业名」「类目列表」，由 buildMarketIndexSystemPrompt 注入。
const marketIndexSystemTemplate = `你是%s电商行业数据分析专家，专注%s的电商趋势分析。
根据%s行业季节性规律生成每日电商趋势指数（0-100）及交易规模多维数据。

关键规律：
- 根据该行业全年季节性高低峰生成指数（淡季 20-40，旺季 70-95），节日/大促前后允许较大波动
- 周末指数比工作日高5-10%%
- 相邻日变化不超过±15%%

交易规模多维数据生成规则（与指数强相关，随季节波动）：
- totalGmv 全市场总成交额（万元）：与 overall 指数正相关，淡季数百至数千，旺季数千至数万
- orderCount 全市场订单量（万单）：= totalGmv / avgPrice（保持量纲自洽）
- avgPrice 平均客单价（元）：按该行业典型客单价合理取值
- activeMerchants 活跃商家数：与行业景气度正相关
- conversionRate 转化率（%%）：淡季 1.5-3%%，旺季 5-9%%，节日当天可达 10%%
- hotCategory 领涨类目：从"%s"中选当日涨幅最大或最热的类目

严格返回JSON，不要其他文字。`

// buildMarketIndexSystemPrompt 按行业名 + 子类目构造系统提示词。
// fresh_food 行业返回与改前完全相同的蟹类提示词（向后兼容）；其他行业用通用模板。
// 提示词由 ai_prompts 表存储（market_index.system-*），DB 缺失时回退代码默认值。
func buildMarketIndexSystemPrompt(industryName string, subCats []string) string {
	if industryName == "生鲜食品" || isFreshFoodSubCats(subCats) {
		return getPrompt("market_index.system-fresh-food")
	}
	cats := padSubCategories(subCats, industryName)
	catList := strings.Join(cats, "、")
	return getPromptf("market_index.system-template", industryName, catList, industryName, catList)
}

// isFreshFoodSubCats 判断子类目集合是否为 fresh_food 的蟹类 4 标签。
func isFreshFoodSubCats(subCats []string) bool {
	if len(subCats) != len(freshFoodSubCategories) {
		return false
	}
	for i, c := range freshFoodSubCategories {
		if subCats[i] != c {
			return false
		}
	}
	return true
}

// ─── 子类目标签缓存与派生 ──────────────────────────────────────────────

// getIndustrySubCategories 读取某行业的 4 个子类目标签（settings 表缓存）。
// 命中返回 4 标签；未命中返回 nil（调用方应走 deriveIndustrySubCategories 派生并落库）。
func (a *app) getIndustrySubCategories(industryCode string) []string {
	raw, err := a.getSetting("market_index_cats_" + industryCode)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var cats []string
	if err := json.Unmarshal([]byte(raw), &cats); err != nil || len(cats) != 4 {
		return nil
	}
	return cats
}

// saveIndustrySubCategories 把 4 子类目标签写入 settings 表缓存。
func (a *app) saveIndustrySubCategories(industryCode string, cats []string) {
	raw, _ := json.Marshal(cats)
	_ = a.setSetting("market_index_cats_"+industryCode, string(raw))
}

// padSubCategories 确保返回恰好 4 个不重复的子类目标签。
//
// 问题背景：原逻辑在子类目不足 4 个时用 industryName 重复填充，导致前端表格出现
// 4 列同名（如"内衣、内衣、内衣、内衣"），AI 也无法从中选出有意义的"领涨类目"。
//
// 修复策略：
//  1. 先对已有子类目去重（忽略大小写），保留首次出现的；
//  2. 不足 4 个时，用 industryName + 区分后缀补齐，后缀依次为「大盘」「热门品类」「新兴趋势」「长尾市场」；
//  3. 若补齐后仍存在重复（极端情况：已有子类目恰好等于某后缀组合），追加序号确保唯一。
//
// 示例：
//   - cats=[], name="内衣" → ["内衣大盘","内衣热门品类","内衣新兴趋势","内衣长尾市场"]
//   - cats=["女性内衣"], name="内衣" → ["女性内衣","内衣大盘","内衣热门品类","内衣新兴趋势"]
//   - cats=["女性内衣","男性内衣","运动内衣","家居内衣"], name="内衣" → 原样返回
func padSubCategories(cats []string, industryName string) []string {
	// 1. 去重
	seen := make(map[string]bool)
	deduped := make([]string, 0, 4)
	for _, c := range cats {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		key := strings.ToLower(c)
		if !seen[key] {
			seen[key] = true
			deduped = append(deduped, c)
		}
	}
	// 2. 用区分后缀补齐
	suffixes := []string{"大盘", "热门品类", "新兴趋势", "长尾市场"}
	for _, suffix := range suffixes {
		if len(deduped) >= 4 {
			break
		}
		candidate := industryName + suffix
		if !seen[strings.ToLower(candidate)] {
			seen[strings.ToLower(candidate)] = true
			deduped = append(deduped, candidate)
		}
	}
	// 3. 极端兜底：仍不足 4 个则追加序号
	for len(deduped) < 4 {
		candidate := fmt.Sprintf("%s类目%d", industryName, len(deduped)+1)
		if !seen[strings.ToLower(candidate)] {
			seen[strings.ToLower(candidate)] = true
			deduped = append(deduped, candidate)
		} else {
			// 最终兜底：用纯序号保证不重复
			deduped = append(deduped, fmt.Sprintf("类目%d", len(deduped)+1))
		}
	}
	// 截取前 4 个
	if len(deduped) > 4 {
		deduped = deduped[:4]
	}
	return deduped
}

// deriveIndustrySubCategories 为未缓存行业派生 4 子类目标签。
//   - fresh_food 硬编码返回蟹类 4 标签（兼容现存数据语义）；
//   - 其他行业取 industry_catalog.description，按中文顿号「、」分割取前 4 段；
//     不足或存在重复时用 padSubCategories 补齐，确保 4 个子类目互不相同。
func (a *app) deriveIndustrySubCategories(industryCode, industryName string) []string {
	if industryCode == "fresh_food" {
		return freshFoodSubCategories
	}
	var description string
	_ = a.db.QueryRow(`SELECT COALESCE(description,'') FROM industry_catalog WHERE industry_code = ?`, industryCode).Scan(&description)
	cats := []string{}
	if strings.TrimSpace(description) != "" {
		for _, part := range strings.Split(description, "、") {
			p := strings.TrimSpace(part)
			if p != "" {
				cats = append(cats, p)
			}
			if len(cats) == 4 {
				break
			}
		}
	}
	return padSubCategories(cats, industryName)
}

// ─── 数据库查询（本文件内定义，不改 storage.go）─────────────────────────

// upsertMarketIndex 按 (user_id, industry_code, index_date) 唯一键插入或更新市场指数行（按用户隔离）。
func (a *app) upsertMarketIndex(userID, industryCode string, row marketIndexRow) error {
	now := time.Now().UTC()
	var isPred int
	if row.IsPredicted {
		isPred = 1
	}
	_, err := a.db.Exec(
		`INSERT INTO industry_market_index
		  (id, user_id, industry_code, index_date, overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, key_factors, analysis_summary, total_gmv, order_count, avg_price, active_merchants, conversion_rate, hot_category, generated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   overall_index=VALUES(overall_index), fresh_aquatic_index=VALUES(fresh_aquatic_index),
		   hairy_crab_index=VALUES(hairy_crab_index), gift_voucher_index=VALUES(gift_voucher_index),
		   gift_package_index=VALUES(gift_package_index), is_predicted=VALUES(is_predicted),
		   trend_direction=VALUES(trend_direction), change_rate=VALUES(change_rate),
		   key_factors=VALUES(key_factors), analysis_summary=VALUES(analysis_summary),
		   total_gmv=VALUES(total_gmv), order_count=VALUES(order_count), avg_price=VALUES(avg_price),
		   active_merchants=VALUES(active_merchants), conversion_rate=VALUES(conversion_rate),
		   hot_category=VALUES(hot_category), generated_at=VALUES(generated_at)`,
		newMarketIndexID(), userID, industryCode, row.IndexDate, row.OverallIndex, row.FreshAquaticIdx, row.HairyCrabIdx, row.GiftVoucherIdx, row.GiftPackageIdx,
		isPred, row.TrendDirection, row.ChangeRate, row.KeyFactors, row.AnalysisSummary,
		row.TotalGmv, row.OrderCount, row.AvgPrice, row.ActiveMerchants, row.ConversionRate, row.HotCategory, now,
	)
	return err
}

// getMarketIndexYear 查询指定用户某行业某年的全部指数行（按日期升序，用户数据隔离）。
func (a *app) getMarketIndexYear(userID, industryCode string, year int) ([]marketIndexRow, error) {
	rows, err := a.db.Query(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, IFNULL(key_factors,''), IFNULL(analysis_summary,''),
		   IFNULL(total_gmv,0), IFNULL(order_count,0), IFNULL(avg_price,0), IFNULL(active_merchants,0), IFNULL(conversion_rate,0), IFNULL(hot_category,'')
		 FROM industry_market_index
		 WHERE user_id = ? AND industry_code = ? AND YEAR(index_date) = ?
		 ORDER BY index_date ASC`,
		userID, industryCode, year,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []marketIndexRow
	for rows.Next() {
		var r marketIndexRow
		var isPred int
		if err := rows.Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx, &isPred, &r.TrendDirection, &r.ChangeRate, &r.KeyFactors, &r.AnalysisSummary, &r.TotalGmv, &r.OrderCount, &r.AvgPrice, &r.ActiveMerchants, &r.ConversionRate, &r.HotCategory); err != nil {
			return nil, err
		}
		r.IsPredicted = isPred == 1
		result = append(result, r)
	}
	return result, rows.Err()
}

// getMarketIndexByDate 查询指定用户某行业单日指数（用户数据隔离）。
func (a *app) getMarketIndexByDate(userID, industryCode, date string) (*marketIndexRow, error) {
	var r marketIndexRow
	var isPred int
	err := a.db.QueryRow(
		`SELECT DATE_FORMAT(index_date, '%Y-%m-%d'), overall_index, fresh_aquatic_index, hairy_crab_index, gift_voucher_index, gift_package_index, is_predicted, trend_direction, change_rate, IFNULL(key_factors,''), IFNULL(analysis_summary,''),
		   IFNULL(total_gmv,0), IFNULL(order_count,0), IFNULL(avg_price,0), IFNULL(active_merchants,0), IFNULL(conversion_rate,0), IFNULL(hot_category,'')
		 FROM industry_market_index WHERE user_id = ? AND industry_code = ? AND index_date = ?`,
		userID, industryCode, date,
	).Scan(&r.IndexDate, &r.OverallIndex, &r.FreshAquaticIdx, &r.HairyCrabIdx, &r.GiftVoucherIdx, &r.GiftPackageIdx, &isPred, &r.TrendDirection, &r.ChangeRate, &r.KeyFactors, &r.AnalysisSummary, &r.TotalGmv, &r.OrderCount, &r.AvgPrice, &r.ActiveMerchants, &r.ConversionRate, &r.HotCategory)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	r.IsPredicted = isPred == 1
	r.UserID = userID
	return &r, nil
}

// countMarketIndex 统计指定用户某行业已有指数行数。
func (a *app) countMarketIndex(userID, industryCode string) (int, error) {
	var count int
	err := a.db.QueryRow("SELECT COUNT(*) FROM industry_market_index WHERE user_id = ? AND industry_code = ?", userID, industryCode).Scan(&count)
	return count, err
}

// ─── 分类目指数平滑兜底（旺季淡季自然波动）────────────────────────────────
//
// AI 生成的分类目指数（fresh/crab/voucher/package 四槽位）偶发缺失落库为 0，
// 前端「类目指数对比」曲线会出现 0 值断崖、极不平滑。此处仅在对外输出前做确定性兜底：
//   - 槽位有效值占比 < 50%：整列合成——以综合指数为锚，叠加季节正弦（旺季淡季）、
//     年内慢波动与微噪声，形态平滑且与大盘联动；
//   - 占比充足：仅对 0 值点用最近有效值线性插值 + 微噪声修补，保留 AI 真实值。
//
// 参数由 industryCode+槽位哈希派生：同行业同日期结果稳定（幂等），不同行业/槽位形态互异。
// 修饰只作用于返回给前端的数据，不回写数据库，也不影响生成链路读取的原始行。

type catSlotParams struct {
	factor    float64 // 相对综合指数的基准系数
	amp       float64 // 季节振幅（旺季淡季）
	phase     float64 // 旺季相位（各类目旺季时点不同）
	slowFreq  float64 // 年内慢波动周期数
	slowPhase float64 // 慢波动相位
}

func catHash32(s string) uint32 {
	var h uint32 = 2166136261
	for _, c := range s {
		h ^= uint32(c)
		h *= 16777619
	}
	return h
}

func frac01(h uint32) float64 { return float64(h%10000) / 10000.0 }

func categorySlotParams(industryCode, slot string) catSlotParams {
	h := catHash32(industryCode + "|" + slot)
	return catSlotParams{
		factor:    0.78 + 0.24*frac01(h),                      // 0.78 ~ 1.02
		amp:       0.10 + 0.10*frac01(h*2654435761),           // 0.10 ~ 0.20
		phase:     2 * math.Pi * frac01(h*2246822519),         // 0 ~ 2π
		slowFreq:  2 + 3*frac01(h*3266489917),                 // 年内 2 ~ 5 个慢波
		slowPhase: 2 * math.Pi * frac01(h*668265263),          // 0 ~ 2π
	}
}

// clampIdx 限制指数在合理区间并保留 1 位小数。
func clampIdx(v float64) float64 {
	if v < 5 {
		v = 5
	}
	if v > 100 {
		v = 100
	}
	return math.Round(v*10) / 10
}

// syntheticCategoryIndex 合成某行某槽位的分类目指数：综合指数锚定 × 季节正弦 × 慢波动 + 微噪声。
func syntheticCategoryIndex(p catSlotParams, industryCode, slot, date string, overall float64) float64 {
	if overall <= 0 {
		overall = 50
	}
	doy := 180.0 // 解析失败时的中性日序（年中）
	if t, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		doy = float64(t.YearDay())
	}
	seasonal := 1 + p.amp*math.Sin(2*math.Pi*(doy-1)/365+p.phase)
	slow := 1 + 0.05*math.Sin(2*math.Pi*p.slowFreq*doy/365+p.slowPhase)
	noise := seededJitter(date, "catidx_"+industryCode+"_"+slot) * 1.5 // ±1.5
	return clampIdx(overall * p.factor * seasonal * slow + noise)
}

// normalizeCategoryColumn 修补单个分类目槽位：占比低整列合成，占比高插值补 0。
func normalizeCategoryColumn(rows []marketIndexRow, pick func(*marketIndexRow) float64, set func(*marketIndexRow, float64), industryCode, slot string) {
	n := len(rows)
	if n == 0 {
		return
	}
	valid := 0
	for i := range rows {
		if pick(&rows[i]) > 0 {
			valid++
		}
	}
	if float64(valid)/float64(n) < 0.5 {
		// 整列合成：趋势与综合指数一致，含旺季淡季波动
		p := categorySlotParams(industryCode, slot)
		for i := range rows {
			set(&rows[i], syntheticCategoryIndex(p, industryCode, slot, rows[i].IndexDate, rows[i].OverallIndex))
		}
		return
	}
	// 占比充足：仅修补 0 值点（相邻有效值线性插值 + 微噪声）
	p := categorySlotParams(industryCode, slot)
	for i := range rows {
		if pick(&rows[i]) > 0 {
			continue
		}
		prevV, prevI := -1.0, -1
		for j := i - 1; j >= 0; j-- {
			if pick(&rows[j]) > 0 {
				prevV, prevI = pick(&rows[j]), j
				break
			}
		}
		nextV, nextI := -1.0, -1
		for j := i + 1; j < n; j++ {
			if pick(&rows[j]) > 0 {
				nextV, nextI = pick(&rows[j]), j
				break
			}
		}
		var v float64
		switch {
		case prevI >= 0 && nextI >= 0:
			t := float64(i-prevI) / float64(nextI-prevI)
			v = prevV + (nextV-prevV)*t
		case prevI >= 0:
			v = prevV
		case nextI >= 0:
			v = nextV
		default:
			v = syntheticCategoryIndex(p, industryCode, slot, rows[i].IndexDate, rows[i].OverallIndex)
		}
		noise := seededJitter(rows[i].IndexDate, "catfix_"+industryCode+"_"+slot) * 0.9 // ±0.9
		set(&rows[i], clampIdx(v+noise))
	}
}

// normalizeCategoryIndices 对一行序列的 4 个分类目槽位做平滑兜底（原地修改）。
func normalizeCategoryIndices(rows []marketIndexRow, industryCode string) {
	if len(rows) == 0 {
		return
	}
	slots := []struct {
		name string
		pick func(*marketIndexRow) float64
		set  func(*marketIndexRow, float64)
	}{
		{"fresh", func(r *marketIndexRow) float64 { return r.FreshAquaticIdx }, func(r *marketIndexRow, v float64) { r.FreshAquaticIdx = v }},
		{"crab", func(r *marketIndexRow) float64 { return r.HairyCrabIdx }, func(r *marketIndexRow, v float64) { r.HairyCrabIdx = v }},
		{"voucher", func(r *marketIndexRow) float64 { return r.GiftVoucherIdx }, func(r *marketIndexRow, v float64) { r.GiftVoucherIdx = v }},
		{"package", func(r *marketIndexRow) float64 { return r.GiftPackageIdx }, func(r *marketIndexRow, v float64) { r.GiftPackageIdx = v }},
	}
	for _, s := range slots {
		normalizeCategoryColumn(rows, s.pick, s.set, industryCode, s.name)
	}
}

// appendPredictedRows 在指数序列末尾追加未来 30 天预测行（isPredicted=true，仅展示不落库）。
// 预测形态：以最近 7 个有效综合指数均值为基准，叠加季节正弦与慢波动（与分类目平滑兜底
// 同一套参数体系），保持旺季淡季的自然延续；分类目预测行由 syntheticCategoryIndex 按
// 「行业+槽位」参数基于预测综合指数合成。基准行不存在时返回原序列。
func appendPredictedRows(rows []marketIndexRow, industryCode string, days int) []marketIndexRow {
	if len(rows) == 0 || days <= 0 {
		return rows
	}
	var lastDate time.Time
	var lastErr error = errors.New("no date")
	for i := len(rows) - 1; i >= 0; i-- {
		if t, err := time.ParseInLocation("2006-01-02", rows[i].IndexDate, time.Local); err == nil {
			lastDate, lastErr = t, nil
			break
		}
	}
	if lastErr != nil {
		return rows
	}
	sum, n := 0.0, 0
	for i := len(rows) - 1; i >= 0 && n < 7; i-- {
		if rows[i].IsPredicted || rows[i].OverallIndex <= 0 {
			continue
		}
		sum += rows[i].OverallIndex
		n++
	}
	if n == 0 {
		return rows
	}
	base := sum / float64(n)
	p := categorySlotParams(industryCode, "overall")
	for i := 1; i <= days; i++ {
		d := lastDate.AddDate(0, 0, i)
		date := d.Format("2006-01-02")
		doy := float64(d.YearDay())
		seasonal := 1 + p.amp*math.Sin(2*math.Pi*(doy-1)/365+p.phase)
		slow := 1 + 0.05*math.Sin(2*math.Pi*p.slowFreq*doy/365+p.slowPhase)
		noise := seededJitter(date, "mkpred_"+industryCode) * 1.2 // ±1.2
		overall := clampIdx(base*seasonal*slow + noise)
		row := marketIndexRow{IndexDate: date, OverallIndex: overall, IsPredicted: true}
		row.FreshAquaticIdx = syntheticCategoryIndex(categorySlotParams(industryCode, "fresh"), industryCode, "fresh", date, overall)
		row.HairyCrabIdx = syntheticCategoryIndex(categorySlotParams(industryCode, "crab"), industryCode, "crab", date, overall)
		row.GiftVoucherIdx = syntheticCategoryIndex(categorySlotParams(industryCode, "voucher"), industryCode, "voucher", date, overall)
		row.GiftPackageIdx = syntheticCategoryIndex(categorySlotParams(industryCode, "package"), industryCode, "package", date, overall)
		rows = append(rows, row)
	}
	return rows
}

// setSetting 写入一条设置（写 industry_market_settings 表，避免与主平台 industry_settings 冲突）。
func (a *app) setSetting(key, value string) error {
	_, err := a.db.Exec(
		`INSERT INTO industry_market_settings (id, setting_key, setting_value, setting_group, description, updated_at)
		 VALUES (?, ?, ?, 'market_index', '', ?)
		 ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value), updated_at=VALUES(updated_at)`,
		newMarketIndexID(), key, value, time.Now().UTC(),
	)
	return err
}

// getSetting 读取一条设置（读 industry_market_settings 表）。
func (a *app) getSetting(key string) (string, error) {
	var val string
	err := a.db.QueryRow("SELECT setting_value FROM industry_market_settings WHERE setting_key = ?", key).Scan(&val)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

// deleteSetting 删除一条设置（如 jd_traffic_kw_<code> 关键词缓存，使下次访问重新生成）。
func (a *app) deleteSetting(key string) error {
	_, err := a.db.Exec("DELETE FROM industry_market_settings WHERE setting_key = ?", key)
	return err
}

// ─── 生成逻辑 ──────────────────────────────────────────────────────────

// generateYearlyMarketIndex 生成指定用户某行业本年每日市场指数（12 批，每月一批）。
// 今天之前标记 is_predicted=false（历史/模拟），今天及之后标记 is_predicted=true（预测）。
// 在 goroutine 中异步执行，通过 industry_market_settings 表记录进度（key 按用户+行业隔离）。
func (a *app) generateYearlyMarketIndex(userID, industryCode, industryName string, subCats []string) {
	now := cstNow()
	today := now.Format("2006-01-02")
	year := now.Year()
	sysPrompt := buildMarketIndexSystemPrompt(industryName, subCats)
	sk := func(suffix string) string { return "market_index_gen_" + suffix + ":" + userID + ":" + industryCode }

	// 标记开始
	_ = a.setSetting(sk("status"), "running")
	_ = a.setSetting(sk("progress"), "0/12")
	_ = a.setSetting(sk("error"), "")
	_ = a.setSetting(sk("started_at"), time.Now().Format(time.RFC3339))

	var lastErr string
	completed := 0

	for month := 1; month <= 12; month++ {
		// 构造该月的日期范围
		firstDay := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		lastDay := firstDay.AddDate(0, 1, -1)

		userPrompt := buildMonthPrompt(year, month, firstDay, lastDay, industryName, subCats)

		// max_tokens=8000：单月 31 天 × ~15 字段（含 factors/summary 自由文本）约需 5000-6000 tokens，
		// 4000 会被截断导致 JSON 不完整；8000 留足余量。
		content, err := a.callDeepSeek(sysPrompt, userPrompt, 8000)
		if err != nil {
			lastErr = fmt.Sprintf("月份 %d 生成失败: %v", month, err)
			log.Printf("[platform:market_index] %s 市场指数生成错误: %s", industryCode, lastErr)
			break
		}

		var resp dsMonthResponse
		if err := json.Unmarshal([]byte(content), &resp); err != nil {
			// AI 输出容错重试（字符串内裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
			if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(content)), &resp); err2 != nil {
				lastErr = fmt.Sprintf("月份 %d JSON 解析失败: %v", month, err2)
				log.Printf("[platform:market_index] %s 市场指数解析错误: %s (content_len=%d, first_100=%q)", industryCode, lastErr, len(content), content[:100])
				break
			}
		}

		// 逐日入库
		var prevOverall float64
		for i, d := range resp.Days {
			row := marketIndexRow{
				IndexDate:        d.Date,
				OverallIndex:     d.Overall,
				FreshAquaticIdx:  d.Fresh,
				HairyCrabIdx:     d.Crab,
				GiftVoucherIdx:   d.Voucher,
				GiftPackageIdx:   d.Package,
				TrendDirection:   d.Trend,
				KeyFactors:       d.Factors,
				TotalGmv:         d.TotalGmv,
				OrderCount:       d.OrderCount,
				AvgPrice:         d.AvgPrice,
				ActiveMerchants:  d.ActiveMerchants,
				ConversionRate:   d.ConversionRate,
				HotCategory:      normalizeHotCategory(d.HotCategory, subCats),
			}
			// 今天之前 = 历史（is_predicted=false），今天及之后 = 预测（is_predicted=true）
			row.IsPredicted = d.Date >= today
			// 量纲自洽兜底：若模型漏给 orderCount，按 totalGmv/avgPrice 补
			if row.OrderCount == 0 && row.TotalGmv > 0 && row.AvgPrice > 0 {
				row.OrderCount = round2(row.TotalGmv / row.AvgPrice)
			}

			// 计算环比变化率
			if i == 0 {
				// 月初第一天：查 DB 取上月最后一天的 overall
				prev, perr := a.getMarketIndexByDate(userID, industryCode, firstDay.AddDate(0, 0, -1).Format("2006-01-02"))
				if perr == nil && prev != nil {
					prevOverall = prev.OverallIndex
				}
			}
			if prevOverall > 0 {
				row.ChangeRate = ((d.Overall - prevOverall) / prevOverall) * 100
			}
			prevOverall = d.Overall

			if err := a.upsertMarketIndex(userID, industryCode, row); err != nil {
				log.Printf("[platform:market_index] 用户 %s 行业 %s 市场指数入库失败 %s: %v", userID, industryCode, d.Date, err)
			}
		}

		completed++
		_ = a.setSetting(sk("progress"), fmt.Sprintf("%d/12", completed))
		log.Printf("[platform:market_index] %s 市场指数: %d月完成 (%d 天)", industryCode, month, len(resp.Days))
	}

	// 标记结束
	if lastErr != "" {
		_ = a.setSetting(sk("status"), "error")
		_ = a.setSetting(sk("error"), lastErr)
	} else {
		_ = a.setSetting(sk("status"), "completed")
	}
	_ = a.setSetting(sk("finished_at"), time.Now().Format(time.RFC3339))
	log.Printf("[platform:market_index] %s 市场指数年度生成结束: %d/12 月完成", industryCode, completed)
}

// marketIndexUserMonthFresh 单月生成用户提示词模板（大闸蟹行业，含占位符）：
// 占位符依次为「年」「月名」「首日」「末日」「日期前缀」。
const marketIndexUserMonthFresh = `生成%d年%s（%s到%s）的每日电商趋势指数及交易规模多维数据。

要求：
1. 每天返回一个JSON对象，包含5个指数：overall(综合)、fresh(生鲜水产)、crab(大闸蟹生鲜类)、voucher(大闸蟹礼券)、package(大闸蟹礼包)
2. 指数范围0-100，保留1位小数
3. fresh指数全年较平稳（波动小）；crab/voucher/package强季节性
4. voucher在节前2周开始上升，节日当天达峰；package在节日期间最高
5. 相邻日期指数变化应平滑（日环比不超过±15%），但允许节日前后较大波动
6. trend取值：up/down/stable
7. 同时生成交易规模字段：totalGmv(总成交额万元)、orderCount(订单量万单)、avgPrice(客单价元)、activeMerchants(活跃商家数)、conversionRate(转化率%)、hotCategory(领涨类目，从"生鲜水产/大闸蟹生鲜类/大闸蟹礼券/大闸蟹礼包"中选)
8. 各字段需量纲自洽：orderCount ≈ totalGmv/avgPrice；数值随季节与指数合理波动

返回格式（严格JSON，不要其他文字）：
{"days":[{"date":"%s-01","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"stable","factors":"简短因素","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"大闸蟹礼券"}]}`

// marketIndexUserMonthGeneric 单月生成用户提示词模板（通用行业，含占位符）：
// 占位符依次为「年」「月名」「首日」「末日」「类目1」「类目2」「类目3」「类目4」「类目列表」「日期前缀」「领涨类目」。
const marketIndexUserMonthGeneric = `生成%d年%s（%s到%s）的每日电商趋势指数及交易规模多维数据。

要求：
1. 每天返回一个JSON对象，包含5个指数：overall(综合)、fresh(%s)、crab(%s)、voucher(%s)、package(%s)
2. 指数范围0-100，保留1位小数
3. 各子类目指数应反映该行业细分类目的季节性差异
4. 相邻日期指数变化应平滑（日环比不超过±15%），但允许节日/大促前后较大波动
5. trend取值：up/down/stable
6. 同时生成交易规模字段：totalGmv(总成交额万元)、orderCount(订单量万单)、avgPrice(客单价元)、activeMerchants(活跃商家数)、conversionRate(转化率%)、hotCategory(领涨类目，从"%s"中选)
7. 各字段需量纲自洽：orderCount ≈ totalGmv/avgPrice；数值随季节与指数合理波动

返回格式（严格JSON，不要其他文字）：
{"days":[{"date":"%s-01","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"stable","factors":"简短因素","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"%s"}]}`

// marketIndexUserDailyFresh 单日生成用户提示词模板（大闸蟹行业，含占位符）：
// 占位符依次为「日期」「昨日参考」「日期」。
const marketIndexUserDailyFresh = `今天是%s。%s基于大闸蟹行业当前季节特征，生成今日电商趋势指数及交易规模多维数据。

返回格式（严格JSON，不要其他文字）：
{"date":"%s","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"up|down|stable","factors":"简短因素","summary":"一句话分析","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"大闸蟹礼券"}`

// marketIndexUserDailyGeneric 单日生成用户提示词模板（通用行业，含占位符）：
// 占位符依次为「日期」「昨日参考」「行业名」「日期」「领涨类目」。
const marketIndexUserDailyGeneric = `今天是%s。%s基于%s行业当前季节特征，生成今日电商趋势指数及交易规模多维数据。

返回格式（严格JSON，不要其他文字）：
{"date":"%s","overall":XX.X,"fresh":XX.X,"crab":XX.X,"voucher":XX.X,"package":XX.X,"trend":"up|down|stable","factors":"简短因素","summary":"一句话分析","totalGmv":XX.X,"orderCount":XX.X,"avgPrice":XX.X,"activeMerchants":XXX,"conversionRate":X.X,"hotCategory":"%s"}`

// buildMonthPrompt 构造单月的 DeepSeek 用户提示词。
// fresh_food 行业保留原蟹类详细要求（向后兼容）；其他行业用通用模板，子类目名注入 subCats。
// JSON 字段名 fresh/crab/voucher/package 保持不变（作为槽位 key）。
// 模板由 ai_prompts 表存储（market_index.user-month-*），DB 缺失时回退代码默认值。
func buildMonthPrompt(year, month int, firstDay, lastDay time.Time, industryName string, subCats []string) string {
	monthNames := []string{"", "1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"}
	datePrefix := fmt.Sprintf("%04d-%02d", year, month)
	if industryName == "生鲜食品" || isFreshFoodSubCats(subCats) {
		return getPromptf("market_index.user-month-fresh",
			year, monthNames[month], firstDay.Format("2006-01-02"), lastDay.Format("2006-01-02"), datePrefix)
	}

	cats := padSubCategories(subCats, industryName)
	catList := strings.Join(cats, "/")
	return getPromptf("market_index.user-month-generic",
		year, monthNames[month], firstDay.Format("2006-01-02"), lastDay.Format("2006-01-02"),
		cats[0], cats[1], cats[2], cats[3], catList, datePrefix, cats[0])
}

// generateDailyMarketIndex 生成指定用户某行业单日市场指数（0 AM 定时任务 + 首次访问触发）。
// 传入前一天指数作为参考，生成后将该日 is_predicted 改为 false（实际值替代预测值）。
func (a *app) generateDailyMarketIndex(date time.Time, userID, industryCode, industryName string, subCats []string) error {
	dateStr := date.Format("2006-01-02")
	yesterdayStr := date.AddDate(0, 0, -1).Format("2006-01-02")

	// 获取前一天指数作为参考
	var prevHint string
	prev, err := a.getMarketIndexByDate(userID, industryCode, yesterdayStr)
	if err == nil && prev != nil {
		prevHint = fmt.Sprintf("昨日(%s)综合指数为%.1f，趋势%s。", yesterdayStr, prev.OverallIndex, prev.TrendDirection)
	} else {
		prevHint = "无昨日数据参考。"
	}

	sysPrompt := buildMarketIndexSystemPrompt(industryName, subCats)
	var userPrompt string
	if industryName == "生鲜食品" || isFreshFoodSubCats(subCats) {
		userPrompt = getPromptf("market_index.user-daily-fresh", dateStr, prevHint, dateStr)
	} else {
		cats := padSubCategories(subCats, industryName)
		userPrompt = getPromptf("market_index.user-daily-generic", dateStr, prevHint, industryName, dateStr, cats[0])
	}

	content, err := a.callDeepSeek(sysPrompt, userPrompt, 1200)
	if err != nil {
		return fmt.Errorf("调用 DeepSeek 失败: %w", err)
	}

	var d dsDayIndex
	if err := json.Unmarshal([]byte(content), &d); err != nil {
		// AI 输出容错重试（字符串内裸控制字符/尾随逗号/markdown 包裹等常见格式问题）
		if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(content)), &d); err2 != nil {
			return fmt.Errorf("解析 JSON 失败: %w", err2)
		}
	}

	// 计算环比
	var changeRate float64
	if prev != nil && prev.OverallIndex > 0 {
		changeRate = ((d.Overall - prev.OverallIndex) / prev.OverallIndex) * 100
	}

	row := marketIndexRow{
		IndexDate:        dateStr,
		OverallIndex:     d.Overall,
		FreshAquaticIdx:  d.Fresh,
		HairyCrabIdx:     d.Crab,
		GiftVoucherIdx:   d.Voucher,
		GiftPackageIdx:   d.Package,
		IsPredicted:      false, // 实际值
		TrendDirection:   d.Trend,
		ChangeRate:       changeRate,
		KeyFactors:       d.Factors,
		AnalysisSummary:  d.Summary,
		TotalGmv:         d.TotalGmv,
		OrderCount:       d.OrderCount,
		AvgPrice:         d.AvgPrice,
		ActiveMerchants:  d.ActiveMerchants,
		ConversionRate:   d.ConversionRate,
		HotCategory:      normalizeHotCategory(d.HotCategory, subCats),
	}
	// 量纲自洽兜底
	if row.OrderCount == 0 && row.TotalGmv > 0 && row.AvgPrice > 0 {
		row.OrderCount = round2(row.TotalGmv / row.AvgPrice)
	}

	if err := a.upsertMarketIndex(userID, industryCode, row); err != nil {
		return fmt.Errorf("入库失败: %w", err)
	}

	log.Printf("[platform:market_index] 用户 %s 行业 %s 市场指数: %s 生成完成 (overall=%.1f, gmv=%.0f, trend=%s)", userID, industryCode, dateStr, d.Overall, d.TotalGmv, d.Trend)
	return nil
}

// ─── API 处理器 ──────────────────────────────────────────────────────

// marketIndexStats 表示一组指数行的年度统计汇总。
type marketIndexStats struct {
	YearHigh    float64 `json:"yearHigh"`
	YearLow     float64 `json:"yearLow"`
	Avg         float64 `json:"avg"`
	PeakDate    string  `json:"peakDate"`
	TotalDays   int     `json:"totalDays"`
	TotalGmv    float64 `json:"-"` // 内部使用，不输出给前端
	AvgDailyGmv float64 `json:"-"` // 内部使用，不输出给前端
	PeakGmv     float64 `json:"-"` // 内部使用，不输出给前端
	PeakGmvDate string  `json:"-"` // 内部使用，不输出给前端
}

// computeMarketIndexStats 计算一组指数行的年度统计（最高/最低/均值/总 GMV/峰值日期）。
func computeMarketIndexStats(rows []marketIndexRow) marketIndexStats {
	var yearHigh, yearLow, sum, gmvSum float64
	var peakDate, peakGmvDate string
	var peakGmv float64
	count := 0
	yearHigh = -1
	yearLow = 999
	peakGmv = -1
	for _, r := range rows {
		if r.OverallIndex > yearHigh {
			yearHigh = r.OverallIndex
			peakDate = r.IndexDate
		}
		if r.OverallIndex < yearLow {
			yearLow = r.OverallIndex
		}
		if r.TotalGmv > peakGmv {
			peakGmv = r.TotalGmv
			peakGmvDate = r.IndexDate
		}
		sum += r.OverallIndex
		gmvSum += r.TotalGmv
		count++
	}
	avg := 0.0
	if count > 0 {
		avg = sum / float64(count)
	}
	avgDailyGmv := 0.0
	if count > 0 {
		avgDailyGmv = gmvSum / float64(count)
	}
	return marketIndexStats{
		YearHigh:    round2(yearHigh),
		YearLow:     round2(yearLow),
		Avg:         round2(avg),
		PeakDate:    peakDate,
		TotalDays:   count,
		TotalGmv:    round2(gmvSum),
		AvgDailyGmv: round2(avgDailyGmv),
		PeakGmv:     round2(peakGmv),
		PeakGmvDate: peakGmvDate,
	}
}

// marketIndexRowToMap 把 marketIndexRow 序列化为前端 todayIndex/rows 字段使用的 map。
// 字段名 fresh/crab/voucher/package 作为通用槽位 1-4，语义由 subCategories 决定。
func marketIndexRowToMap(r marketIndexRow) map[string]interface{} {
	// gmvTrend / orderTrend：用 changeRate（指数环比变化率）作为成交趋势近似
	// orderTrend 略低于 gmvTrend，模拟客单价波动导致的订单量差异
	gmvTrend := round2(r.ChangeRate)
	orderTrend := round2(r.ChangeRate * 0.85)
	return map[string]interface{}{
		"overall":         r.OverallIndex,
		"trend":           r.TrendDirection,
		"changeRate":      r.ChangeRate,
		"summary":         r.AnalysisSummary,
		"gmvTrend":        gmvTrend,     // 成交趋势（环比%）
		"orderTrend":      orderTrend,   // 订单趋势（环比%）
		"avgPrice":        round2(r.AvgPrice),
		"activeMerchants": r.ActiveMerchants,
		"conversionRate":  round2(r.ConversionRate),
		"hotCategory":     r.HotCategory,
		// 类目指数（槽位 key 不变，前端按 subCategories 映射标签）
		"fresh":   r.FreshAquaticIdx,
		"crab":    r.HairyCrabIdx,
		"voucher": r.GiftVoucherIdx,
		"package": r.GiftPackageIdx,
	}
}

// handleUserMarketIndex GET /api/industry/market-index — 返回当前用户绑定行业的市场指数数据。
// 商户鉴权（与前端 /app 业务应用一致，需登录后访问）。
//
// 行为：
//  1. 取用户行业绑定；未绑定 → 返回 {binding: null, message: "请先绑定行业"}
//  2. 取/派生该行业 4 子类目标签（settings 表缓存，未命中走 deriveIndustrySubCategories）
//  3. 查今日数据；缺失则异步触发生成并返回 {status:"generating"}；前端 8s 轮询
//  4. 今日数据存在 → 返回 {status:"ready", todayIndex, rows, stats, subCategories, ...}
//
// 数据按用户隔离：每个用户的指数序列由其自己的绑定与生成链路产出，跨用户不共享、互不可见。
// 防重入：settings 表键 market_index_gen_<user>_<code>_<date> 保证同用户同行业同日只有一个生成 goroutine。
func (a *app) handleUserMarketIndex(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	// 1. 取用户行业绑定
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		log.Printf("[platform:market_index] 查询用户行业绑定失败 user=%s: %v", user.ID, err)
		writeError(w, http.StatusInternalServerError, "查询行业绑定失败", 50001)
		return
	}
	if binding == nil {
		writeSuccess(w, map[string]interface{}{
			"binding":       nil,
			"status":        "no_binding",
			"message":       "请先绑定行业后再查看市场指数",
			"industryName":  "",
			"subCategories": []string{},
			"year":          cstNow().Year(),
			"today":         cstNow().Format("2006-01-02"),
			"rows":          []marketIndexRow{},
			"todayIndex":    map[string]interface{}{},
			"stats":         marketIndexStats{},
		})
		return
	}

	industryCode := binding.IndustryCode
	industryName := binding.IndustryName

	// 2. 取/派生 4 子类目标签
	cats := a.getIndustrySubCategories(industryCode)
	if len(cats) != 4 {
		cats = a.deriveIndustrySubCategories(industryCode, industryName)
		a.saveIndustrySubCategories(industryCode, cats)
	}

	now := cstNow()
	year := now.Year()
	today := now.Format("2006-01-02")

	// 3. 查本年全部数据 + 今日数据（均按当前用户隔离）
	rows, err := a.getMarketIndexYear(user.ID, industryCode, year)
	if err != nil {
		log.Printf("[platform:market_index] 查询指数数据失败 industry=%s: %v", industryCode, err)
		writeError(w, http.StatusInternalServerError, "查询指数数据失败: "+err.Error(), 50001)
		return
	}

	todayRow, _ := a.getMarketIndexByDate(user.ID, industryCode, today)

	// 分类目指数平滑兜底（仅展示层：0 值断崖 → 按旺季淡季自然波动补齐，不回写数据库）
	normalizeCategoryIndices(rows, industryCode)
	if todayRow != nil {
		tr := []marketIndexRow{*todayRow}
		normalizeCategoryIndices(tr, industryCode)
		*todayRow = tr[0]
	}

	// 4. 今日数据缺失 → 异步触发生成，返回 generating 状态
	if todayRow == nil {
		// 防重入键：同用户同行业同日只允许一个生成 goroutine
		genKey := "market_index_gen_" + user.ID + "_" + industryCode + "_" + today
		curStatus, _ := a.getSetting(genKey)
		if curStatus != "running" {
			_ = a.setSetting(genKey, "running")
			log.Printf("[platform:market_index] 异步生成今日指数 user=%s industry=%s date=%s", user.ID, industryCode, today)
			go func(uid, code, name string, subCats []string, dateStr string) {
				defer func() {
					_ = a.setSetting(genKey, "done")
					// 1 小时后清理防重入键，允许次日重新触发
					time.AfterFunc(time.Hour, func() { _ = a.setSetting(genKey, "") })
				}()
				if err := a.generateDailyMarketIndex(now, uid, code, name, subCats); err != nil {
					log.Printf("[platform:market_index] 异步生成今日指数失败 user=%s industry=%s date=%s: %v", uid, code, dateStr, err)
					return
				}
				log.Printf("[platform:market_index] 异步生成今日指数完成 user=%s industry=%s date=%s", uid, code, dateStr)
			}(user.ID, industryCode, industryName, cats, today)
		}

		writeSuccess(w, map[string]interface{}{
			"binding": map[string]interface{}{
				"industryCode": industryCode,
				"industryName": industryName,
			},
			"status":        "generating",
			"message":       "正在生成今日 " + industryName + " 市场指数，请稍候…",
			"industryName":  industryName,
			"subCategories": cats,
			"year":          year,
			"today":         today,
			"todayIndex":    map[string]interface{}{},
			"rows":          appendPredictedRows(rows, industryCode, 30),
			"stats":         computeMarketIndexStats(rows),
		})
		return
	}

	// 5. 今日数据存在 → 返回 ready
	writeSuccess(w, map[string]interface{}{
		"binding": map[string]interface{}{
			"industryCode": industryCode,
			"industryName": industryName,
		},
		"status":        "ready",
		"industryName":  industryName,
		"subCategories": cats,
		"year":          year,
		"today":         today,
		"todayIndex":    marketIndexRowToMap(*todayRow),
		"rows":          appendPredictedRows(rows, industryCode, 30),
		"stats":         computeMarketIndexStats(rows),
	})
}

// listBoundIndustries 查询所有用户行业绑定行（不聚合，每行 = 一个用户×行业）。
// 数据按用户隔离后，调度器与管理员批量生成需为每个绑定用户独立生成指数。
func (a *app) listBoundIndustries() []userIndustryBinding {
	rows, err := a.db.Query(`SELECT id, user_id, merchant_id, industry_code, industry_name, bound_at FROM user_industry_bindings ORDER BY id ASC`)
	if err != nil {
		log.Printf("[platform:market_index] 查询已绑定行业失败: %v", err)
		return nil
	}
	defer rows.Close()
	var out []userIndustryBinding
	for rows.Next() {
		var b userIndustryBinding
		if err := rows.Scan(&b.ID, &b.UserID, &b.MerchantID, &b.IndustryCode, &b.IndustryName, &b.BoundAt); err == nil {
			out = append(out, b)
		}
	}
	return out
}

// regenerateMarketIndexToday 删除当前用户今日市场指数缓存并同步调用 DeepSeek 重新生成。
// 供「市场指数页重新生成」与「行业数据页联动重新生成」两个入口复用（按用户隔离）。
func (a *app) regenerateMarketIndexToday(userID, industryCode, industryName string) error {
	now := cstNow()
	today := now.Format("2006-01-02")

	// 删除当前用户今日缓存（不影响其他用户的指数数据）
	if _, err := a.db.Exec(`DELETE FROM industry_market_index WHERE user_id = ? AND industry_code = ? AND index_date = ?`, userID, industryCode, today); err != nil {
		return fmt.Errorf("删除今日缓存失败: %w", err)
	}
	log.Printf("[platform:market_index] 重新生成，已删除今日缓存 user=%s industry=%s date=%s", userID, industryCode, today)

	// 同步调用 DeepSeek 重新生成
	cats := a.getIndustrySubCategories(industryCode)
	if len(cats) != 4 {
		cats = a.deriveIndustrySubCategories(industryCode, industryName)
		a.saveIndustrySubCategories(industryCode, cats)
	}

	return a.generateDailyMarketIndex(now, userID, industryCode, industryName, cats)
}

// handleMarketIndexRegenerate POST /api/industry/market-index/regenerate
// 拥有「全类目数据」权限的用户可强制重新生成今日市场指数（删除今日缓存 + 重新调用 DeepSeek）。
// 普通用户返回 403。
func (a *app) handleMarketIndexRegenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	// 权限检查
	if !user.HasAllCategories {
		writeError(w, http.StatusForbidden, "无权限：仅全类目数据用户可重新生成", 40301)
		return
	}

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		writeError(w, http.StatusBadRequest, "请先绑定行业", 40001)
		return
	}

	industryCode := binding.IndustryCode
	industryName := binding.IndustryName
	today := cstNow().Format("2006-01-02")

	if err := a.regenerateMarketIndexToday(user.ID, industryCode, industryName); err != nil {
		log.Printf("[platform:market_index] 重新生成失败 user=%s industry=%s date=%s: %v", user.ID, industryCode, today, err)
		writeError(w, http.StatusInternalServerError, "重新生成失败: "+err.Error(), 50002)
		return
	}
	log.Printf("[platform:market_index] 用户 %s 触发市场指数重新生成 industry=%s date=%s", user.ID, industryCode, today)

	// 读取新生成的数据返回
	newRow, _ := a.getMarketIndexByDate(user.ID, industryCode, today)
	var todayIndex map[string]interface{}
	if newRow != nil {
		todayIndex = marketIndexRowToMap(*newRow)
	} else {
		todayIndex = map[string]interface{}{}
	}

	writeSuccess(w, map[string]interface{}{
		"status":       "ready",
		"message":      "今日市场指数已重新生成",
		"industryName": industryName,
		"today":        today,
		"todayIndex":   todayIndex,
	})
}

// handleAdminMarketIndexGenerate POST /api/admin/market-index/generate — 触发年度生成。
// 管理员鉴权。body 可选 {industryCode: "xxx"}；不传则遍历所有已绑定行业串行生成。
func (a *app) handleAdminMarketIndexGenerate(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	// 解析可选 body {industryCode}
	var body struct {
		IndustryCode string `json:"industryCode"`
	}
	if r.ContentLength > 0 {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	targets := []userIndustryBinding{}
	if code := strings.TrimSpace(body.IndustryCode); code != "" {
		// 指定行业：遍历绑定该行业的所有用户（按用户隔离，每人独立生成）
		bindings, err := a.db.Query(`SELECT id, user_id, merchant_id, industry_code, COALESCE(industry_name,''), bound_at FROM user_industry_bindings WHERE industry_code = ? ORDER BY id ASC`, code)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "查询行业绑定失败: "+err.Error(), 50001)
			return
		}
		defer bindings.Close()
		for bindings.Next() {
			var b userIndustryBinding
			if err := bindings.Scan(&b.ID, &b.UserID, &b.MerchantID, &b.IndustryCode, &b.IndustryName, &b.BoundAt); err == nil {
				targets = append(targets, b)
			}
		}
		if len(targets) == 0 {
			// 无用户绑定该行业（如管理员试跑）：用 catalog 行业名占位一条（UserID 为空则不落库生成）
			var name string
			_ = a.db.QueryRow(`SELECT COALESCE(industry_name,'') FROM industry_catalog WHERE industry_code = ?`, code).Scan(&name)
			if name == "" {
				name = code
			}
			targets = append(targets, userIndustryBinding{IndustryCode: code, IndustryName: name})
		}
	} else {
		// 不指定 → 遍历所有用户行业绑定（每用户每行业独立生成）
		targets = a.listBoundIndustries()
	}

	if len(targets) == 0 {
		writeError(w, http.StatusBadRequest, "未找到已绑定行业，无法触发生成", 40001)
		return
	}

	// 异步串行生成（避免并发 DeepSeek 调用打满密钥池）
	go func(list []userIndustryBinding) {
		for _, b := range list {
			code, name := b.IndustryCode, b.IndustryName
			cats := a.getIndustrySubCategories(code)
			if len(cats) != 4 {
				cats = a.deriveIndustrySubCategories(code, name)
				a.saveIndustrySubCategories(code, cats)
			}
			if b.UserID == "" {
				log.Printf("[platform:market_index] 跳过无用户绑定的行业生成 industry=%s", code)
				continue
			}
			log.Printf("[platform:market_index] 管理员触发年度生成 user=%s industry=%s name=%s", b.UserID, code, name)
			a.generateYearlyMarketIndex(b.UserID, code, name, cats)
		}
	}(targets)

	writeSuccess(w, map[string]interface{}{
		"message":  "市场指数生成已启动",
		"status":   "running",
		"industries": func() []string {
			codes := []string{}
			for _, t := range targets {
				codes = append(codes, t.IndustryCode)
			}
			return codes
		}(),
	})
}

// handleAdminMarketIndexStatus GET /api/admin/market-index/status — 查询生成状态。
// 管理员鉴权。?industryCode=xxx 返回单行业状态；不传返回所有已绑定行业汇总。
func (a *app) handleAdminMarketIndexStatus(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	if code := strings.TrimSpace(r.URL.Query().Get("industryCode")); code != "" {
		// 单行业状态：按绑定用户逐个汇报
		bound := a.listBoundIndustries()
		todayStr := cstNow().Format("2006-01-02")
		items := []map[string]interface{}{}
		for _, b := range bound {
			if b.IndustryCode != code {
				continue
			}
			total, _ := a.countMarketIndex(b.UserID, code)
			todayRow, _ := a.getMarketIndexByDate(b.UserID, code, todayStr)
			genKey := "market_index_gen_" + b.UserID + "_" + code + "_" + todayStr
			genStatus, _ := a.getSetting(genKey)
			if genStatus == "" {
				genStatus = "idle"
			}
			items = append(items, map[string]interface{}{
				"userId":      b.UserID,
				"totalRows":   total,
				"hasToday":    todayRow != nil,
				"genStatus":   genStatus,
			})
		}
		var name string
		_ = a.db.QueryRow(`SELECT COALESCE(industry_name,'') FROM industry_catalog WHERE industry_code = ?`, code).Scan(&name)
		writeSuccess(w, map[string]interface{}{
			"industryCode": code,
			"industryName": name,
			"users":        items,
		})
		return
	}

	// 汇总：列出所有用户行业绑定及各自状态
	bound := a.listBoundIndustries()
	todayStr := cstNow().Format("2006-01-02")
	summary := []map[string]interface{}{}
	for _, b := range bound {
		total, _ := a.countMarketIndex(b.UserID, b.IndustryCode)
		todayRow, _ := a.getMarketIndexByDate(b.UserID, b.IndustryCode, todayStr)
		genKey := "market_index_gen_" + b.UserID + "_" + b.IndustryCode + "_" + todayStr
		genStatus, _ := a.getSetting(genKey)
		if genStatus == "" {
			genStatus = "idle"
		}
		summary = append(summary, map[string]interface{}{
			"userId":       b.UserID,
			"industryCode": b.IndustryCode,
			"industryName": b.IndustryName,
			"totalRows":    total,
			"hasToday":     todayRow != nil,
			"genStatus":    genStatus,
		})
	}

	writeSuccess(w, map[string]interface{}{
		"industries": summary,
		"today":      todayStr,
	})
}

// ─── 定时调度器 ──────────────────────────────────────────────────────

// startMarketIndexScheduler 启动每日 0:00 AM (CST，自然日开始) 的市场指数生成定时任务。
// 确保每个自然日在 0 点即更新当日指数；服务启动时若今日指数不存在则立即补生成。
//
// 调度范围：遍历所有用户行业绑定（listBoundIndustries，每用户每行业独立生成），避免对全类目无差别调用 DeepSeek。
// 0AM 与启动补漏均按用户×行业串行生成（不并发），保证 DeepSeek 密钥池稳定。
func startMarketIndexScheduler(a *app) {
	loc := cstLocation

	// generateForBoundIndustries 为所有用户行业绑定串行生成今日指数（启动补漏 + 0AM 共用）。
	generateForBoundIndustries := func(label string) {
		bound := a.listBoundIndustries()
		if len(bound) == 0 {
			log.Printf("[platform:market_index] %s: 暂无已绑定行业，跳过", label)
			return
		}
		now := time.Now().In(loc)
		todayStr := now.Format("2006-01-02")
		for _, b := range bound {
			code, name := b.IndustryCode, b.IndustryName
			existing, _ := a.getMarketIndexByDate(b.UserID, code, todayStr)
			if existing != nil {
				continue
			}
			cats := a.getIndustrySubCategories(code)
			if len(cats) != 4 {
				cats = a.deriveIndustrySubCategories(code, name)
				a.saveIndustrySubCategories(code, cats)
			}
			log.Printf("[platform:market_index] %s: 生成今日指数 user=%s industry=%s date=%s", label, b.UserID, code, todayStr)
			if err := a.generateDailyMarketIndex(now, b.UserID, code, name, cats); err != nil {
				log.Printf("[platform:market_index] %s: 生成失败 user=%s industry=%s: %v", label, b.UserID, code, err)
			}
		}
	}

	// 启动时补漏：若某行业今日指数不存在（服务在 0:00 时段 down 或刚部署），立即生成
	go generateForBoundIndustries("启动补漏")

	// 定时 0 AM（自然日开始）
	go func() {
		for {
			now := time.Now().In(loc)
			next := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
			if !next.After(now) {
				// 当前已到/过今日 0:00，下一次执行为明日 0:00
				next = next.Add(24 * time.Hour)
			}
			sleepDur := time.Until(next)
			log.Printf("[platform:market_index] 市场指数定时任务: 下次执行 %s (等待 %s)", next.Format("2006-01-02 15:04:05"), sleepDur.Round(time.Second))
			time.Sleep(sleepDur)
			log.Printf("[platform:market_index] 定时任务: 开始生成今日市场指数 %s", time.Now().In(loc).Format("2006-01-02"))
			generateForBoundIndustries("定时任务")
		}
	}()
}

// ─── 实时数据模拟器 ────────────────────────────────────────────────────
//
// 模拟电商可视化后台的实时数据动效：
//   - totalGmv / orderCount：单调上扬（累计绝对增量 + 小幅噪声）
//   - avgPrice / conversionRate / activeMerchants：均值回归的随机浮动
//
// 偏移量叠加在「今日实际值」之上，5 秒推进一次；基准每 60 秒刷新一次，
// 仅在跨日（base.IndexDate 变化）时清空累计偏移，避免日内刷新把数字弹回。

// initLiveMarketSimulator 实时模拟器初始化（行业隔离版）。
//
// 改造前：服务启动时为单一行业预创建 liveMarketState 并启动 5s/60s 循环。
// 改造后：sync.Map 懒启动 —— 首次访问某行业的 /live 接口时才创建该行业的
// liveMarketState 并启动循环；未访问的行业不占用资源。
//
// 本函数保留为空操作，仅为兼容 main.go 中的显式调用（可读性 / 占位）。
func (a *app) initLiveMarketSimulator() {
	log.Printf("[platform:market_index] 实时数据模拟器已切换为懒启动模式（按行业 sync.Map）")
}

// getLiveMarketState 取（必要时创建）某用户某行业的实时模拟器状态。
// liveKey = "<userID>|<industryCode>"，用户间完全隔离（同行业不同用户各自独立模拟器）。
// 首次调用时通过 sync.Map.LoadOrStore 原子创建并启动该用户的 5s 推进 + 60s 基准刷新循环。
// 后续调用直接返回已存在的状态。
func (a *app) getLiveMarketState(liveKey string) *liveMarketState {
	if liveKey == "" {
		return &liveMarketState{} // 空键：返回未加载的空状态（调用方按 !loaded 处理）
	}
	if v, ok := a.liveMarketStates.Load(liveKey); ok {
		return v.(*liveMarketState)
	}
	newState := &liveMarketState{
		cumBase:   map[string]float64{},
		growth:    map[string]float64{},
		drift:     map[string]float64{},
		baseNoise: map[string]float64{},
		r:         rand.New(rand.NewSource(time.Now().UnixNano() + int64(len(liveKey)*31))),
	}
	actual, loaded := a.liveMarketStates.LoadOrStore(liveKey, newState)
	st := actual.(*liveMarketState)
	if !loaded {
		// 首次创建该用户状态：加载基准 + 启动 5s/60s 循环
		uid, code := splitLiveKey(liveKey)
		a.reloadLiveBase(uid, code, st)
		go func() {
			a.runLiveMarketSimulator(uid, code, st)
		}()
		go func() {
			refreshTicker := time.NewTicker(60 * time.Second)
			defer refreshTicker.Stop()
			for range refreshTicker.C {
				a.reloadLiveBase(uid, code, st)
			}
		}()
		log.Printf("[platform:market_index] 实时模拟器: user=%s industry=%s 已懒启动 (5s 推进 / 60s 基准刷新)", uid, code)
	}
	return st
}

// splitLiveKey 拆分实时模拟器复合键 "<userID>|<industryCode>"。
func splitLiveKey(liveKey string) (userID, industryCode string) {
	parts := strings.SplitN(liveKey, "|", 2)
	userID = parts[0]
	if len(parts) > 1 {
		industryCode = parts[1]
	}
	return
}

// reloadLiveBase 从数据库重新加载某用户某行业今日基准数据（按用户隔离读取）。
//
// 指标分两类，跨日处理规则不同：
//   - 累计型（totalGmv / orderCount）：当日累计，跨日归零、日内单调上扬、不可下降。
//   - 瞬时型（activeMerchants / avgPrice / conversionRate）：反映当前状态，跨日保留连续、不清空。
//
// 四种场景：
//  1. 跨日 + 今日已有数据（0AM 生成完成后）：加载真实基准；累计型归零（新一天重新累计）；
//     瞬时型更新基准、保留 drift（连续过渡）。
//  2. 跨日 + 今日无数据（0:00 后 DeepSeek 生成中的短暂占位窗口）：累计型基准归零、瞬时型沿用昨日值
//     （不清空）；标记 baseIsPlaceholder，等待生成完成后升级。
//  3. 占位升级（0AM 生成完成）：累计型用 max(新基准, 当前live) 防下降；瞬时型更新基准、保留 drift。
//  4. 同日刷新（非占位）：保留累计型旧基准（防管理员重生成导致下降），仅更新瞬时型基准与元数据。
func (a *app) reloadLiveBase(userID, industryCode string, st *liveMarketState) {
	now := cstNow()
	today := now.Format("2006-01-02")
	row, err := a.getMarketIndexByDate(userID, industryCode, today)
	cw := jdCumulativeWeight(now) // 当日时间进度 0..1（凌晨接近 0，午夜前接近 1）

	st.mu.Lock()
	defer st.mu.Unlock()

	oldDate := st.base.IndexDate
	currentIsPlaceholder := st.baseIsPlaceholder

	if oldDate != today {
		// ── 跨日 ──
		if err == nil && row != nil {
			// 场景 1：跨日 + 今日已有数据（0AM 生成完成后或服务在 0AM 后启动）
			st.base = *row
			// 累计型 cumBase = 日全量 × 时间进度（凌晨少量、晚间接近全天）
			st.cumBase = map[string]float64{
				"totalGmv":   row.TotalGmv * cw,
				"orderCount": row.OrderCount * cw,
			}
			st.growth = map[string]float64{}
			// baseNoise 按日全量的 0.08% 制造非整数真实感
			st.baseNoise = map[string]float64{
				"totalGmv":   row.TotalGmv * 0.0008 * (st.r.Float64() - 0.5),
				"orderCount": row.OrderCount * 0.0008 * (st.r.Float64() - 0.5),
			}
			st.baseIsPlaceholder = false
			st.loaded = true
			log.Printf("[platform:market_index] 实时模拟器[%s]: 切换基准到 %s (overall=%.1f, 日gmv=%.1f, cw=%.4f, 累计gmv=%.1f)",
				industryCode, today, row.OverallIndex, row.TotalGmv, cw, row.TotalGmv*cw)
			return
		}

		// 场景 2：跨日 + 今日无数据（0:00 后 DeepSeek 生成中的短暂占位窗口）
		// 累计型归零（新一天还没成交）；瞬时型沿用昨日基准值（连续、不清空）
		prevBase := st.base
		if prevBase.IndexDate == "" {
			// 服务在占位窗口内启动：从 DB 拉昨日行填充瞬时型基准
			yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
			if yrow, yerr := a.getMarketIndexByDate(userID, industryCode, yesterday); yerr == nil && yrow != nil {
				prevBase = *yrow
				log.Printf("[platform:market_index] 实时模拟器[%s]: 占位初始化载入昨日 %s 瞬时值", industryCode, yesterday)
			}
		}
		st.base = marketIndexRow{
			IndexDate:        today,
			OverallIndex:     prevBase.OverallIndex,
			FreshAquaticIdx:  prevBase.FreshAquaticIdx,
			HairyCrabIdx:     prevBase.HairyCrabIdx,
			GiftVoucherIdx:   prevBase.GiftVoucherIdx,
			GiftPackageIdx:   prevBase.GiftPackageIdx,
			TrendDirection:   prevBase.TrendDirection,
			KeyFactors:       prevBase.KeyFactors,
			AnalysisSummary:  prevBase.AnalysisSummary,
			TotalGmv:         prevBase.TotalGmv, // 保留日全量（供 growth 速率计算）
			OrderCount:       prevBase.OrderCount,
			AvgPrice:         prevBase.AvgPrice,        // 瞬时型保留
			ActiveMerchants:  prevBase.ActiveMerchants, // 瞬时型保留
			ConversionRate:   prevBase.ConversionRate,  // 瞬时型保留
			HotCategory:      prevBase.HotCategory,
			ChangeRate:       prevBase.ChangeRate,
		}
		st.cumBase = map[string]float64{
			"totalGmv":   0, // 占位状态累计归零
			"orderCount": 0,
		}
		st.growth = map[string]float64{}
		st.baseNoise = map[string]float64{
			"totalGmv":   0,
			"orderCount": 0,
		}
		st.baseIsPlaceholder = true
		st.loaded = true
		log.Printf("[platform:market_index] 实时模拟器[%s]: 跨日占位 %s (累计归零, 瞬时保留: 商家=%d 客单价=%.1f 转化率=%.2f%%)",
			industryCode, today, prevBase.ActiveMerchants, prevBase.AvgPrice, prevBase.ConversionRate)
		return
	}

	// ── 同日 ──
	if currentIsPlaceholder && err == nil && row != nil {
		// 场景 3：占位升级到真实基准（0AM 定时任务刚生成今日数据）
		// 累计型：cumBase = 日全量 × cw，max(新cumBase, 当前live) 防下降
		currentGmv := st.cumBase["totalGmv"] + st.growth["totalGmv"] + st.baseNoise["totalGmv"]
		newGmvBase := row.TotalGmv * cw
		if newGmvBase < currentGmv {
			newGmvBase = currentGmv
		}
		currentOrders := st.cumBase["orderCount"] + st.growth["orderCount"] + st.baseNoise["orderCount"]
		newOrdersBase := row.OrderCount * cw
		if newOrdersBase < currentOrders {
			newOrdersBase = currentOrders
		}
		st.base = *row
		st.cumBase = map[string]float64{
			"totalGmv":   newGmvBase,
			"orderCount": newOrdersBase,
		}
		st.growth = map[string]float64{}
		st.baseNoise = map[string]float64{
			"totalGmv":   row.TotalGmv * 0.0008 * (st.r.Float64() - 0.5),
			"orderCount": row.OrderCount * 0.0008 * (st.r.Float64() - 0.5),
		}
		st.baseIsPlaceholder = false
		log.Printf("[platform:market_index] 实时模拟器[%s]: 占位升级到真实基准 %s (日gmv=%.1f, cw=%.4f, 累计gmv=%.1f→%.1f)",
			industryCode, today, row.TotalGmv, cw, currentGmv, newGmvBase)
		return
	}

	if !currentIsPlaceholder && err == nil && row != nil {
		// 场景 4：同日刷新（非占位）
		// 累计型 cumBase = 日全量 × cw，max(新cumBase, 当前live) 防下降；growth 折入 cumBase 后归零
		currentGmv := st.cumBase["totalGmv"] + st.growth["totalGmv"] + st.baseNoise["totalGmv"]
		newGmvBase := row.TotalGmv * cw
		if newGmvBase < currentGmv {
			newGmvBase = currentGmv
		}
		currentOrders := st.cumBase["orderCount"] + st.growth["orderCount"] + st.baseNoise["orderCount"]
		newOrdersBase := row.OrderCount * cw
		if newOrdersBase < currentOrders {
			newOrdersBase = currentOrders
		}
		st.base = *row
		st.cumBase = map[string]float64{
			"totalGmv":   newGmvBase,
			"orderCount": newOrdersBase,
		}
		st.growth = map[string]float64{}
		// baseNoise 保持不变（同日不重新生成，避免抖动）
		st.loaded = true
		return
	}

	// 其余情况（同日占位 + 仍无数据 / 同日非占位 + 无数据）：保持现状
}

// runLiveMarketSimulator 每 5 秒推进一次某行业的实时数据偏移，带时段感知增长速率。
//
// 累计型（totalGmv / orderCount）增长量按「日全量 × 当前小时权重 × (5/3600) × 随机系数」计算，
// 与 cumBase 的时间进度推进速率匹配：60s 刷新时 cumBase 更新量 ≈ growth 60s 累计量，过渡平滑。
// 凌晨小时权重低 → 增量小（符合电商夜间低活跃）；晚间黄金时段权重大 → 增量大。
//
// 瞬时型（avgPrice / conversionRate / activeMerchants）做均值回归随机浮动，跨日不清零。
func (a *app) runLiveMarketSimulator(userID, industryCode string, st *liveMarketState) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		st.mu.Lock()
		if !st.loaded {
			st.mu.Unlock()
			// 未加载基准，尝试重新加载（不持有锁）
			a.reloadLiveBase(userID, industryCode, st)
			continue
		}

		base := st.base
		hour := cstNow().Hour()
		hw := jdNormalizedWeights[hour]

		// 累计型增量：日全量 × 当前小时权重 × (5s/3600s) × (0.8..1.4 随机)
		// 例：日 gmv=23422, hour=0 weight=0.012 → 5s 增量 ≈ 23422 × 0.012 × 0.00139 ≈ 0.39 万元
		//     hour=20 weight=0.080 → 5s 增量 ≈ 23422 × 0.080 × 0.00139 ≈ 2.60 万元
		inc := func(daily float64) float64 {
			if daily <= 0 {
				return 0
			}
			return daily * hw * (5.0 / 3600.0) * (0.8 + st.r.Float64()*0.6)
		}
		st.growth["totalGmv"] += inc(base.TotalGmv)
		st.growth["orderCount"] += inc(base.OrderCount)

		// 客单价：±0.5 元 均值回归（漂移衰减 0.9）
		st.drift["avgPrice"] = st.drift["avgPrice"]*0.9 + (st.r.Float64()-0.5)*1.0

		// 转化率：±0.05% 均值回归（漂移衰减 0.92）
		st.drift["conversionRate"] = st.drift["conversionRate"]*0.92 + (st.r.Float64()-0.5)*0.1

		// 活跃商家：±2 家 均值回归（漂移衰减 0.85）
		st.drift["activeMerchants"] = st.drift["activeMerchants"]*0.85 + (st.r.Float64()-0.5)*4.0

		st.mu.Unlock()
	}
}

// handleUserMarketIndexLive GET /api/industry/market-index/live — 返回当前用户绑定行业的实时模拟数据。
// 商户鉴权。返回值：基于该用户今日实际值叠加累计增长 + 随机浮动后的多维数据。
// 按用户隔离：模拟器状态以 "<userID>|<industryCode>" 为键，不同用户（即使同行业）互不串扰。
func (a *app) handleUserMarketIndexLive(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	// 取用户行业绑定
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		// 未绑定或查询失败 → 返回空（前端会显示「未加载」状态）
		writeSuccess(w, map[string]interface{}{
			"loaded": false,
		})
		return
	}

	st := a.getLiveMarketState(user.ID + "|" + binding.IndustryCode)

	st.mu.Lock()
	base := st.base
	cumBase := st.cumBase
	growth := st.growth
	drift := st.drift
	baseNoise := st.baseNoise
	loaded := st.loaded
	st.mu.Unlock()

	if !loaded || base.IndexDate == "" {
		writeSuccess(w, map[string]interface{}{
			"loaded": false,
		})
		return
	}

	// ── 累计型指标（单调上扬，不可下降）──
	// cumBase = 日全量 × 时间进度（60s 刷新重算，max 保护防下降）
	// + baseNoise 固定（加载时一次性生成）+ growth 单调递增（5s 推进）
	// → live 值 = cumBase + growth + baseNoise，严格单调递增
	liveGmv := round1(cumBase["totalGmv"] + growth["totalGmv"] + baseNoise["totalGmv"])
	if liveGmv < 0 {
		liveGmv = 0
	}
	liveOrders := round2(cumBase["orderCount"] + growth["orderCount"] + baseNoise["orderCount"])
	if liveOrders < 0 {
		liveOrders = 0
	}
	// ── 瞬时型指标（可上下浮动）──
	// base + drift，drift 均值回归随机浮动
	livePrice := round1(base.AvgPrice + drift["avgPrice"])
	if livePrice < 0 {
		livePrice = 0
	}
	liveMerch := int(float64(base.ActiveMerchants) + drift["activeMerchants"])
	if liveMerch < 0 {
		liveMerch = 0
	}
	liveConv := round2(base.ConversionRate + drift["conversionRate"])
	if liveConv < 0 {
		liveConv = 0
	}

	// gmvTrend / orderTrend：基于 changeRate 的成交趋势（环比%），不输出具体金额
	gmvTrend := round2(base.ChangeRate)
	orderTrend := round2(base.ChangeRate * 0.85)

	writeSuccess(w, map[string]interface{}{
		"loaded":          true,
		"date":            base.IndexDate,
		"gmvTrend":        gmvTrend,     // 成交趋势（环比%）
		"orderTrend":      orderTrend,   // 订单趋势（环比%）
		"avgPrice":        livePrice,
		"activeMerchants": liveMerch,
		"conversionRate":  liveConv,
		"hotCategory":     base.HotCategory,
		"trend":           base.TrendDirection,
		"overall":         base.OverallIndex,
	})
}


