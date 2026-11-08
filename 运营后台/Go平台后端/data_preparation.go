package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// =====================================================================
// data_preparation.go 数据准备编排器
// ---------------------------------------------------------------------
// 打通「采集入库 → 大模型生成 → 前端渲染」链路：
//   触发点 A：ocr-summary 流程组采集（flow_daily）入库成功后（所有触发方式必经）
//   触发点 B：前端登录/进入应用时调用 POST /api/data-preparation/ensure（老用户补齐）
// 编排器按完备性检查结果缺什么补什么，顺序执行三个阶段：
//   ① industryData   当日行业数据 AI 生成（复用 generateIndustryDataAsync + 进度 hub）
//   ② dailySummary   日报总结（复用工作流 runtime + analysis_report_cache）
//   ③ overallReport  总体分析（同上）
// 全部非 skipped 阶段 done 后 Done=true，前端据此显示导航栏并刷新各页面。
// 状态存内存（prepTasks）；服务重启后 status 按 DB 真值计算，ensure 幂等重触发。
// =====================================================================

// 数据准备阶段 key（前端据此渲染阶段清单）
const (
	prepStageIndustryData  = "industryData"
	prepStageDailySummary  = "dailySummary"
	prepStageOverallReport = "overallReport"
)

// prepStageDef 阶段定义：报告类阶段带 entryCode（业务入口），行业阶段为空
type prepStageDef struct {
	Key       string
	EntryCode string
}

// prepStageDefs 顺序执行的阶段清单（本期自动生成 2 个报告维度，其余 6 个维度
// 仍由用户在报表页手动触发，避免单用户一次并发 8 个工作流打满模型额度）
var prepStageDefs = []prepStageDef{
	{Key: prepStageIndustryData},
	{Key: prepStageDailySummary, EntryCode: "daily-summary"},
	{Key: prepStageOverallReport, EntryCode: "overall-analysis"},
}

// prepStageState 单阶段状态
type prepStageState struct {
	Status   string `json:"status"`   // none|pending|running|done|failed|skipped
	Progress int    `json:"progress"` // 0-100
	Message  string `json:"message"`
}

// prepState 单用户编排状态（mu 保护，handler 与编排 goroutine 并发读写）
type prepState struct {
	mu             sync.Mutex
	UserID         string                    `json:"-"`
	ShopID         string                    `json:"-"`
	Stages         map[string]*prepStageState `json:"stages"`
	Overall        int                       `json:"overall"`
	Done           bool                      `json:"done"`
	Running        bool                      `json:"-"`
	WaitingData    bool                      `json:"waitingData"`
	LatestFlowDate string                    `json:"latestFlowDate"`
	UpdatedAt      time.Time                 `json:"-"`
}

// newPrepState 构造全部 pending 的初始状态
func newPrepState(userID, shopID string) *prepState {
	stages := make(map[string]*prepStageState, len(prepStageDefs))
	for _, def := range prepStageDefs {
		stages[def.Key] = &prepStageState{Status: "pending"}
	}
	return &prepState{UserID: userID, ShopID: shopID, Stages: stages, UpdatedAt: time.Now()}
}

// setStage 更新单阶段状态并重算总进度（copy 值避免外部持有指针竞态）
func (s *prepState) setStage(key, status string, progress int, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.Stages[key]; ok {
		st.Status = status
		st.Progress = progress
		if message != "" {
			st.Message = message
		}
	}
	s.recomputeOverallLocked()
}

// recomputeOverallLocked 总进度 = 非 skipped 阶段权重均摊（调用方需持锁）
func (s *prepState) recomputeOverallLocked() {
	total, sum := 0, 0
	for _, def := range prepStageDefs {
		st := s.Stages[def.Key]
		if st == nil || st.Status == "skipped" {
			continue
		}
		total++
		p := st.Progress
		if st.Status == "done" {
			p = 100
		} else if st.Status == "failed" {
			p = 0
		}
		sum += p
	}
	if total > 0 {
		s.Overall = sum / total
	}
	s.Done = total > 0 && s.allActiveDoneLocked()
}

// allActiveDoneLocked 判断所有非 skipped 阶段是否均 done（调用方需持锁）
func (s *prepState) allActiveDoneLocked() bool {
	for _, def := range prepStageDefs {
		st := s.Stages[def.Key]
		if st == nil || st.Status == "skipped" {
			continue
		}
		if st.Status != "done" {
			return false
		}
	}
	return true
}

// snapshot 输出 API 快照（deep copy，避免 handler 读到中间态）
func (s *prepState) snapshot() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	stages := make([]map[string]interface{}, 0, len(prepStageDefs))
	for _, def := range prepStageDefs {
		st := s.Stages[def.Key]
		if st == nil {
			continue
		}
		stages = append(stages, map[string]interface{}{
			"key":      def.Key,
			"status":   st.Status,
			"progress": st.Progress,
			"message":  st.Message,
		})
	}
	return map[string]interface{}{
		"overall":        s.Overall,
		"done":           s.Done,
		"running":        s.Running,
		"waitingData":    s.WaitingData,
		"latestFlowDate": s.LatestFlowDate,
		"stages":         stages,
	}
}

// latestFlowDailyDate 查询该用户+店铺最新 flow_daily 的 fact_date（无记录返回空）。
// DSN parseTime=true 下 DATE 列 Scan 到 string 得 RFC3339（"2026-09-11T00:00:00Z"），
// 此处统一归一化为 "2006-01-02" 供日期字符串比较。
func (a *app) latestFlowDailyDate(merchantID, shopID string) (string, error) {
	var latest sql.NullString
	err := a.db.QueryRow(`SELECT MAX(fact_date) FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND source_type = 'flow_daily'`, merchantID, shopID).Scan(&latest)
	if err != nil {
		return "", err
	}
	return normalizeDate10(latest.String), nil
}

// latestFlowDailyUpdatedAt 查询该用户+店铺全部 flow_daily 记录的最新 updated_at（UTC）。
// 补采（Phase 2）会更新历史日期行的 updated_at：报告生成时刻早于该值即视为过期，
// 需重新生成以纳入补全后的数据。无记录返回空串。
func (a *app) latestFlowDailyUpdatedAt(merchantID, shopID string) (string, error) {
	var latest sql.NullString
	err := a.db.QueryRow(`SELECT MAX(updated_at) FROM merchant_daily_data
		WHERE merchant_id = ? AND shop_id = ? AND source_type = 'flow_daily'`, merchantID, shopID).Scan(&latest)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(latest.String), nil
}

// normalizeDate10 从时间字符串提取 "2006-01-02" 日期段。兼容 parseTime=true 下
// 驱动产出的 RFC3339（"2026-09-11T00:00:00Z"）与 MySQL 原生文本（DATE 列
// "2026-09-11"、DATETIME "2026-09-11 08:00:00"），统一取前 10 位日期；非法返回空。
func normalizeDate10(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) < 10 {
		return ""
	}
	d := raw[:10]
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return ""
	}
	return d
}

// cstToday 东八区「今天」日期 YYYY-MM-DD。
func cstToday() string {
	return time.Now().In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
}

// checkDataPreparation 完备性检查：逐阶段判定 done/skipped，缺失保持 pending。
// 返回的 state 可直接用于编排（缺失阶段 = 待执行）。
func (a *app) checkDataPreparation(user *merchantUser) (*prepState, error) {
	shopID := user.PrimaryShopID
	state := newPrepState(user.ID, shopID)

	latestDate, err := a.latestFlowDailyDate(user.MerchantID, shopID)
	if err != nil {
		return nil, err
	}
	state.LatestFlowDate = latestDate
	if latestDate == "" {
		// 无采集数据：等待采集入库（极端时序兜底），全部阶段保持 pending
		state.WaitingData = true
		return state, nil
	}

	// ① 行业数据：未绑定 → skipped；已绑定按 effective 行业 + 当日记录判定
	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil {
		return nil, err
	}
	indStage := state.Stages[prepStageIndustryData]
	if binding == nil {
		indStage.Status = "skipped"
		indStage.Message = "未绑定行业，已跳过行业数据生成"
	} else {
		binding = a.effectiveIndustryBinding(binding)
		ind, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, cstToday())
		if err != nil {
			return nil, err
		}
		if ind != nil && ind.GenerateStatus == "succeeded" {
			indStage.Status = "done"
			indStage.Progress = 100
			indStage.Message = "行业数据已就绪"
		} else if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
			// 无行业榜单快照 → 无法生成行业数据，跳过该阶段，
			// 不阻塞经营日报/总体分析（行业数据页保留 needCollect 引导）
			indStage.Status = "skipped"
			indStage.Message = "暂无行业榜单采集数据，已跳过行业数据生成"
		}
		// 有快照但无记录 / failed / generating 中 → 保持 pending，由编排阶段执行或接管
	}

	// ②③ 报告类：analysis_report_cache 按 cacheID 主键查，生成时间既不早于最新采集日，
	// 也晚于全部 flow_daily 数据的最后更新时刻（补采改善：补采更新历史日期后，
	// 早于该时刻生成的旧报告视为过期，需重新生成以纳入补全数据）。
	latestDataUpdatedAt, err := a.latestFlowDailyUpdatedAt(user.MerchantID, shopID)
	if err != nil {
		return nil, err
	}
	for _, def := range prepStageDefs {
		if def.EntryCode == "" {
			continue
		}
		stage := state.Stages[def.Key]
		cacheID := fmt.Sprintf("arc_%s_%s", def.EntryCode, shopID)
		var generatedAt string
		err := a.db.QueryRow(`SELECT generated_at FROM analysis_report_cache WHERE id = ?`, cacheID).Scan(&generatedAt)
		if err == sql.ErrNoRows {
			continue // 无缓存 → pending
		}
		if err != nil {
			return nil, err
		}
		if prepCacheCoversDate(generatedAt, latestDate) && prepCacheAfterDataUpdate(generatedAt, latestDataUpdatedAt) {
			stage.Status = "done"
			stage.Progress = 100
			stage.Message = "报告已就绪"
		}
	}
	state.recomputeOverallLocked()
	state.Done = state.allActiveDoneLocked() && state.Overall >= 0 && !state.WaitingData
	return state, nil
}

// prepCacheCoversDate 判断报告缓存时间转 CST 后是否不早于指定采集日
// （即报告生成于该次采集数据之后）。
// generated_at 统一按 UTC 写入（saveAnalysisReportCache 用 time.Now().UTC()）；
// DSN parseTime=true 下 DATETIME 列 Scan 到 string 得 RFC3339
// （"2026-09-12T06:41:00Z"），手工/旧记录可能为 "2006-01-02 15:04:05" 裸格式。
// 两种格式均按 UTC 解析、转 CST 日期后与采集日比较；解析失败保守返回 false
// （交由编排重新生成，宁多跑一次不误判已就绪）。
func prepCacheCoversDate(generatedAtRaw, flowDate string) bool {
	raw := strings.TrimSpace(generatedAtRaw)
	if raw == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t, err = time.ParseInLocation("2006-01-02 15:04:05", raw, time.UTC)
	}
	if err != nil {
		return false
	}
	cstDate := t.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02")
	return cstDate >= flowDate
}

// prepCacheAfterDataUpdate 判断报告生成时刻是否晚于采集数据最后更新时刻（补采新鲜度）。
// 两侧均按 UTC 比较（analysis_report_cache.generated_at 与 merchant_daily_data.updated_at
// 统一由 time.Now().UTC() 写入；parseTime=true 下 Scan 得 RFC3339，旧记录可能为
// "2006-01-02 15:04:05" 裸格式）。数据更新时刻为空或解析失败时返回 true（跳过新鲜度
// 检查，保持按日期覆盖判定的既有行为）。
func prepCacheAfterDataUpdate(generatedAtRaw, dataUpdatedAtRaw string) bool {
	dataRaw := strings.TrimSpace(dataUpdatedAtRaw)
	if dataRaw == "" {
		return true
	}
	gen, err := parseUTCCompat(generatedAtRaw)
	if err != nil {
		return false // 报告时间非法：保守视为过期，交由编排重新生成
	}
	data, err := parseUTCCompat(dataRaw)
	if err != nil {
		return true
	}
	return !gen.Before(data)
}

// parseUTCCompat 兼容 RFC3339 与 "2006-01-02 15:04:05" 两种格式的 UTC 时间解析。
func parseUTCCompat(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02 15:04:05", raw, time.UTC)
}

// ensureDataPreparation 幂等入口：全就绪直接返回；有缺失且无进行中任务则启动编排。
// 同用户并发调用（双标签页/重复 ensure/采集回调竞态）经 LoadOrStore 去重。
func (a *app) ensureDataPreparation(user *merchantUser, trigger string) map[string]interface{} {
	state, err := a.checkDataPreparation(user)
	if err != nil {
		log.Printf("[data_prep] 完备性检查失败（user=%s trigger=%s）: %v", user.ID, trigger, err)
		fallback := newPrepState(user.ID, user.PrimaryShopID)
		fbSnap := fallback.snapshot()
		fbSnap["error"] = "数据检查失败，请稍后重试"
		return fbSnap
	}
	snap := state.snapshot()
	if state.Done {
		return snap // 全部就绪，无需编排
	}
	if state.WaitingData {
		return snap // 无采集数据，等待采集（前端继续轮询）
	}

	actual, loaded := a.prepTasks.LoadOrStore(user.ID, state)
	if loaded {
		existing := actual.(*prepState)
		existing.mu.Lock()
		running := existing.Running
		existing.mu.Unlock()
		if running {
			return existing.snapshot() // 已有编排任务在跑，直接返回当前快照
		}
		// 之前的任务已结束但仍未全 done（有阶段 failed）→ ensure 语义视为显式重试，
		// 按 DB 真值重建状态后重跑失败阶段（已完成阶段保持 done 不重复生成）。
		// 节流 10s：防止前端连点/多标签页高频触发反复调模型。
		existing.mu.Lock()
		idle := time.Since(existing.UpdatedAt) > 10*time.Second
		existing.mu.Unlock()
		if !idle {
			return existing.snapshot()
		}
		fresh, err := a.checkDataPreparation(user)
		if err != nil {
			log.Printf("[data_prep] 重试前完备性检查失败（user=%s trigger=%s）: %v", user.ID, trigger, err)
			return existing.snapshot()
		}
		if fresh.Done || fresh.WaitingData {
			a.prepTasks.Store(user.ID, fresh)
			return fresh.snapshot()
		}
		log.Printf("[data_prep] 显式重试：重启数据准备编排（user=%s shop=%s trigger=%s）", user.ID, fresh.ShopID, trigger)
		a.prepTasks.Store(user.ID, fresh)
		go a.runDataPreparation(user, fresh)
		return fresh.snapshot()
	}

	log.Printf("[data_prep] 启动数据准备编排（user=%s shop=%s trigger=%s）", user.ID, state.ShopID, trigger)
	go a.runDataPreparation(user, state)
	return state.snapshot()
}

// runDataPreparation 编排主循环：顺序执行缺失阶段；单阶段失败不阻塞后续阶段。
func (a *app) runDataPreparation(user *merchantUser, state *prepState) {
	state.mu.Lock()
	state.Running = true
	waiting := state.WaitingData
	state.mu.Unlock()
	defer func() {
		state.mu.Lock()
		state.Running = false
		state.UpdatedAt = time.Now()
		state.mu.Unlock()
		if r := recover(); r != nil {
			log.Printf("[data_prep] 编排 panic（user=%s）: %v", user.ID, r)
		}
	}()

	// 极端时序兜底：采集回调先于 flow_daily 落库时，等待数据出现（30s × 3 次）
	if waiting {
		for i := 0; i < 3; i++ {
			time.Sleep(30 * time.Second)
			latest, err := a.latestFlowDailyDate(user.MerchantID, state.ShopID)
			if err == nil && latest != "" {
				state.mu.Lock()
				state.WaitingData = false
				state.LatestFlowDate = latest
				state.mu.Unlock()
				waiting = false
				break
			}
		}
		if waiting {
			log.Printf("[data_prep] 等待 flow_daily 超时（user=%s），编排退出", user.ID)
			return
		}
	}

	for _, def := range prepStageDefs {
		state.mu.Lock()
		stage := state.Stages[def.Key]
		skip := stage == nil || stage.Status == "skipped" || stage.Status == "done"
		state.mu.Unlock()
		if skip {
			continue
		}

		switch def.Key {
		case prepStageIndustryData:
			a.runPrepIndustryStage(user, state)
		default:
			a.runPrepReportStage(user, state, def.Key, def.EntryCode)
		}
	}

	state.mu.Lock()
	state.Done = state.allActiveDoneLocked()
	state.mu.Unlock()
	log.Printf("[data_prep] 编排结束（user=%s）done=%v", user.ID, state.Done)
}

// runPrepIndustryStage 行业数据阶段：无记录/failed → 触发生成并订阅进度；
// generating（他人触发）→ 直接订阅等待。失败重试 ≤2 次。
func (a *app) runPrepIndustryStage(user *merchantUser, state *prepState) {
	const maxAttempts = 3 // 首次 + 2 次重试
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		dataID, done := a.prepIndustryAttempt(user, state, attempt)
		if done {
			return
		}
		if dataID == "" {
			// 无法触发（如无榜单快照），不再重试
			return
		}
		if attempt < maxAttempts {
			time.Sleep(5 * time.Second)
		}
	}
}

// prepIndustryAttempt 单次行业生成尝试。返回 (dataID, 是否终态完成)。
func (a *app) prepIndustryAttempt(user *merchantUser, state *prepState, attempt int) (string, bool) {
	failStage := func(msg string) (string, bool) {
		state.setStage(prepStageIndustryData, "failed", 0, msg)
		log.Printf("[data_prep] 行业阶段失败（user=%s attempt=%d）: %s", user.ID, attempt, msg)
		return "", true // 无快照等硬失败不重试
	}

	binding, err := a.getUserIndustryBinding(user.ID)
	if err != nil || binding == nil {
		state.setStage(prepStageIndustryData, "skipped", 0, "未绑定行业，已跳过")
		return "", true
	}
	binding = a.effectiveIndustryBinding(binding)
	dataDate := cstToday()

	ind, err := a.getIndustryDailyData(user.ID, binding.IndustryCode, dataDate)
	if err != nil {
		return failStage("查询行业数据状态失败")
	}

	var dataID string
	switch {
	case ind != nil && ind.GenerateStatus == "succeeded":
		state.setStage(prepStageIndustryData, "done", 100, "行业数据已就绪")
		return "", true
	case ind != nil && ind.GenerateStatus == "generating":
		// 本人数据前置流程已触发、生成中 → 接管等待其进度流
		dataID = ind.ID
		state.setStage(prepStageIndustryData, "running", 5, "行业数据生成中…")
	default:
		// 无记录或 failed → 触发生成（failed 先复位为 generating）
		if !a.hasIndustryRankSnapshot(binding.MerchantID, binding.IndustryCode) {
			// 无行业榜单快照：无法生成行业数据。标记 skipped 终态而非 failed，
			// 让编排继续执行日报/总体报告阶段，避免过渡层被行业阶段永久阻塞
			// （行业数据页保留 needCollect 引导，采集到榜单后可正常生成）。
			state.setStage(prepStageIndustryData, "skipped", 0, "暂无行业榜单采集数据，已跳过行业数据生成")
			log.Printf("[data_prep] 行业阶段跳过（user=%s）: 行业 %s 无榜单快照", user.ID, binding.IndustryCode)
			return "", true
		}
		newID, err := industryID()
		if err != nil {
			return failStage("生成任务创建失败")
		}
		rec := industryDailyData{
			ID:                    newID,
			IndustryCode:          binding.IndustryCode,
			DataDate:              dataDate,
			GenerateStatus:        "generating",
			GeneratedByUserID:     user.ID,
			GeneratedByMerchantID: user.MerchantID,
			GeneratedAt:           time.Now().UTC().Format("2006-01-02 15:04:05"),
		}
		if err := a.upsertIndustryDailyData(rec); err != nil {
			return failStage("行业数据任务写入失败")
		}
		a.recordUserIndustryRequest(user, binding, dataDate, newID, true, 0, "0")
		go a.generateIndustryDataAsync(newID, binding, user, dataDate)
		dataID = newID
		state.setStage(prepStageIndustryData, "running", 5, "行业数据生成中…")
	}

	// 订阅进度 hub，等待 complete / error
	ch := a.industryProgressHub.subscribe(dataID)
	defer a.industryProgressHub.unsubscribe(dataID, ch)

	timeout := time.After(15 * time.Minute)
	batchTotal := len(industryBatches)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return dataID, false // channel 被关闭（ unsubscribe 竞态），重试
			}
			switch ev.Type {
			case "batch_done":
				p := (ev.BatchIndex + 1) * 100 / batchTotal
				if p > 95 {
					p = 95
				}
				state.setStage(prepStageIndustryData, "running", p,
					fmt.Sprintf("行业数据生成中（批次 %d/%d）", ev.BatchIndex+1, batchTotal))
			case "complete":
				state.setStage(prepStageIndustryData, "done", 100, "行业数据已就绪")
				return "", true
			case "error":
				state.setStage(prepStageIndustryData, "failed", 0, "行业数据生成失败："+ev.Message)
				return dataID, false // 允许重试
			}
		case <-timeout:
			state.setStage(prepStageIndustryData, "failed", 0, "行业数据生成超时，请稍后重试")
			return "", true
		}
	}
}

// runPrepReportStage 报告阶段：后台执行业务入口工作流并写报告缓存。
// 进度为平滑伪进度（工作流无细粒度进度契约，落库成功即 100%）。
func (a *app) runPrepReportStage(user *merchantUser, state *prepState, stageKey, entryCode string) {
	const maxAttempts = 2
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		done := a.prepReportAttempt(user, state, stageKey, entryCode)
		if done {
			return
		}
		if attempt < maxAttempts {
			time.Sleep(5 * time.Second)
		}
	}
}

// prepReportAttempt 单次报告生成尝试，返回是否终态完成。
func (a *app) prepReportAttempt(user *merchantUser, state *prepState, stageKey, entryCode string) bool {
	failStage := func(msg string) bool {
		state.setStage(stageKey, "failed", 0, msg)
		log.Printf("[data_prep] 报告阶段失败（user=%s entry=%s）: %s", user.ID, entryCode, msg)
		return true // 报告失败两轮后即终态
	}

	entry, err := a.getBusinessEntryByCode(entryCode)
	if err != nil || entry == nil || entry.Status != "enabled" {
		state.setStage(stageKey, "skipped", 0, "分析入口未启用，已跳过")
		return true
	}

	if err := a.validateMerchantShopAccess(user, state.ShopID); err != nil {
		return failStage("店铺校验失败："+err.Error())
	}

	payload := fixedAnalysisRequest{
		ShopID: state.ShopID,
		Title:  entry.DefaultTitle,
		// 工作流内 load_shop_operation_data 节点自动注入店铺全部 flow_daily 数据，
		// prompt 仅作触发指令，不携带数据本身
		Prompt: "请基于本店铺最新的经营采集数据自动完成本维度的分析报告",
	}
	if err := normalizeFixedAnalysisRequest(&payload, entry.DefaultTitle); err != nil {
		return failStage("请求构造失败")
	}
	req := a.buildWorkflowExecuteFromEntry(entry, payload)
	target, err := a.resolveWorkflowRuntimeTarget(req)
	if err != nil {
		return failStage("工作流解析失败："+err.Error())
	}

	state.setStage(stageKey, "running", 15, "AI 分析生成中…")

	// 平滑伪进度：每 5s +3，封顶 90（真实完成以工作流落库为准）
	stopProgress := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		p := 15
		for {
			select {
			case <-stopProgress:
				return
			case <-ticker.C:
				p += 3
				if p > 90 {
					p = 90
				}
				state.setStage(stageKey, "running", p, "AI 分析生成中…")
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	run, err := a.executeWorkflowRunWithTarget(ctx, user, req, target)
	cancel()
	close(stopProgress)
	wg.Wait()

	if err != nil {
		state.setStage(stageKey, "failed", 0, "AI 分析执行失败："+err.Error())
		return false // 允许重试一次
	}
	if run == nil || run.Status != "succeeded" {
		msg := "AI 分析未完成"
		if run != nil && run.ErrorMessage != "" {
			msg += "：" + run.ErrorMessage
		}
		state.setStage(stageKey, "failed", 0, msg)
		return false
	}

	// 成功 → 写报告缓存（Reports 页经 latest 接口自动可见）
	a.saveAnalysisReportCache(user, state.ShopID, entryCode, run)
	state.setStage(stageKey, "done", 100, "报告已就绪")
	return true
}

// ---- HTTP handlers ----

// handleDataPrepEnsure POST /api/data-preparation/ensure — 幂等触发数据准备编排。
func (a *app) handleDataPrepEnsure(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}
	writeSuccess(w, a.ensureDataPreparation(user, "frontend"))
}

// handleDataPrepStatus GET /api/data-preparation/status — 查询编排进度。
// 内存无任务时按 DB 实时计算（服务重启后仍返回真值）。
func (a *app) handleDataPrepStatus(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}
	if v, ok := a.prepTasks.Load(user.ID); ok {
		state := v.(*prepState)
		state.mu.Lock()
		running := state.Running
		state.mu.Unlock()
		if running {
			writeSuccess(w, state.snapshot())
			return
		}
		// 任务已结束：以 DB 复核（报告可能在编排结束后又被其他路径生成）
		fresh, err := a.checkDataPreparation(user)
		if err == nil {
			// 保留上一轮编排的失败态：fresh 复核只能看到「DB 无成功记录」，会把
			// 执行失败误判为未执行（pending），导致前端丢失失败提示与重试入口
			state.mu.Lock()
			for _, def := range prepStageDefs {
				fs := fresh.Stages[def.Key]
				es := state.Stages[def.Key]
				if fs != nil && es != nil && fs.Status != "done" && fs.Status != "skipped" && es.Status == "failed" {
					fs.Status = "failed"
					fs.Progress = 0
					fs.Message = es.Message
				}
			}
			state.mu.Unlock()
			fresh.mu.Lock()
			fresh.recomputeOverallLocked()
			fresh.mu.Unlock()
			writeSuccess(w, fresh.snapshot())
			return
		}
		writeSuccess(w, state.snapshot())
		return
	}
	fresh, err := a.checkDataPreparation(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "数据检查失败："+err.Error(), 50001)
		return
	}
	writeSuccess(w, fresh.snapshot())
}

// maybeStartDataPreparation 采集入库后的静默触发入口（触发点 A）：
// flow_daily 落库成功后异步启动编排，失败仅记日志不影响采集主流程。
func (a *app) maybeStartDataPreparation(user *merchantUser) {
	if user == nil || user.ID == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[data_prep] 采集触发编排 panic: %v", r)
			}
		}()
		a.ensureDataPreparation(user, "collect_flow_daily")
	}()
}
