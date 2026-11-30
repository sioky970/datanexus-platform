package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const successCode = 20000

// 业务错误码（方案 A：仅协议层扩展，不动现有调用方）
const (
	codeFieldMissing       = 40010
	codeFieldTooLong       = 40011
	codeFieldTooShort      = 40012
	codeFieldFormatInvalid = 40013
	codeFieldOutOfRange    = 40014
	codePasswordTooWeak    = 40015
	codeUsernameReserved   = 40016
	codePermissionMissing  = 40301
	codeUsernameExists     = 40901
	codeRateLimited        = 42901

	codeInternalError      = 50001
	codeDBDuplicateKey     = 50011
	codeDBConstraint       = 50012
	codeDBDeadlock         = 50013
	codeDBTimeout          = 50014
	codeTxnBeginFailed     = 50020
	codeTxnCommitFailed    = 50021
	codePasswordHashFailed = 50030
	codeIDGenerateFailed   = 50031
	codeAuditLogFailed     = 50041
)

// appVersion 当前后端版本号，每次发布时更新
// 格式：V<大版本>-YYYYMMDD-XNNN（X=F 前端 / B 后端 / A 全栈，NNN=当日序号）
// 本次为后端发布（小程序 AI 助手：done 事件下发追问，模型漏输出时后端补全保证 3 条）
const appVersion = "V1-20261120-B010"

// cstZone 北京时区（UTC+8）。业务统一约定：
//  1. merchant_users.expires_at / merchant_plans.expired_at 的 DATETIME 字面量一律为北京时间
//     （管理端按北京时间设置，管理员所见即所存）；
//  2. AI 用量日切（ai_usage_daily_stats.stat_date）按北京时间自然日统计；
//  3. DSN parseTime=true&loc=UTC，DATETIME 读出的 time.Time 字面量被标为 UTC，
//     须用 dbTimeToCST 还原北京语义后再比较。
var cstZone = time.FixedZone("CST", 8*3600)

// beijingNow 当前北京时间
func beijingNow() time.Time { return time.Now().In(cstZone) }

// parseCSTTime 按北京时间解析到期/起始时间文本。兼容两种来源：
//  1. "YYYY-MM-DD HH:mm:ss" 原始字面量（管理端输入，字面量=北京时间）；
//  2. RFC3339（parseTime=true 下 DATETIME Scan 到 string 的形态，字面量被标 UTC，
//     同样按北京语义还原）。
func parseCSTTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, cstZone); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(cstZone), nil
	}
	return time.ParseInLocation("2006-01-02", s, cstZone)
}

// dbTimeToCST 把 parseTime=true&loc=UTC 下读出的 DATETIME（字面量=北京时间、被标 UTC）
// 还原为北京时区语义的绝对时刻，用于过期比较。
func dbTimeToCST(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), u.Hour(), u.Minute(), u.Second(), 0, cstZone)
}

// cstTimeString 把时间格式化为可写入 DATETIME 列的北京时间字面量
func cstTimeString(t time.Time) string { return t.In(cstZone).Format("2006-01-02 15:04:05") }

// clientAppVersion Windows 桌面端客户端最新版本号（F=前端/桌面端），每次发布时更新
const clientAppVersion = "V1-20261108-F001"

// clientAppDownloadURL 客户端 NSIS 安装包直链，供客户端「在线更新」流式下载
// 安装包由 tauri build（NSIS）产出后上传到服务器，由 nginx 静态托管于 /downloads/ 目录。
// 带版本查询参数：CF 对该大文件边缘缓存复验（304）会长期保留旧响应头，
// 换版本即换缓存键，确保 /downloads/ 的 CORS 头等新增响应头能随新请求生效
const clientAppDownloadURL = "https://www.datanexus-agent.com/downloads/datanexus-client-setup.exe?v=V1-20261108-F001"

// clientAppNotes 客户端本次更新说明（换行分隔，供客户端展示）
const clientAppNotes = "1. 采集页面访问超时自动重试：此前导航超时（page.goto: Timeout 45000ms exceeded）不重试、直接判整页失败（实测「商品排名定位」页导致 12/13 页）；现在超时也重试一次并把第二次超时放宽到 60 秒，两次都失败才计失败页\n2. 采集日志时间统一为本机时区：此前引擎日志用 UTC、sidecar 日志用本地时间，同一份日志时间来回跳 8 小时，排查采集失败时容易误判"

// clientAppReleaseDate 客户端本次发布日期（YYYY-MM-DD，与 clientAppVersion 中的日期一致）
const clientAppReleaseDate = "2026-11-08"

const accessTokenTTL = 2 * time.Hour
const refreshTokenTTL = 15 * 24 * time.Hour
const passwordResetTokenTTL = 30 * time.Minute

type apiResponse struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data,omitempty"`
}

// apiErrorPayload 携带结构化错误信息，序列化后挂在 apiResponse.Data 中。
// 方案 A 新增：仅协议层扩展，调用方可继续只传 4 参 writeError。
type apiErrorPayload struct {
	Field   string                 `json:"field,omitempty"`
	Rule    string                 `json:"rule,omitempty"`
	TraceID string                 `json:"traceId,omitempty"`
	Detail  map[string]interface{} `json:"detail,omitempty"`
}

// errorOption 用于以函数式选项方式给 writeError 附加结构化字段。
type errorOption func(*apiErrorPayload)

func withField(field string) errorOption {
	return func(p *apiErrorPayload) { p.Field = field }
}

func withRule(rule string) errorOption {
	return func(p *apiErrorPayload) { p.Rule = rule }
}

func withDetail(detail map[string]interface{}) errorOption {
	return func(p *apiErrorPayload) { p.Detail = detail }
}

// withTraceID 一般由 writeError 内部自动注入，仅在调用方已有 traceId 时使用。
func withTraceID(traceID string) errorOption {
	return func(p *apiErrorPayload) { p.TraceID = traceID }
}

func newTraceID() string {
	if token, err := randomToken(8); err == nil {
		return token
	}
	return fmt.Sprintf("tr-%d", time.Now().UnixNano())
}

type metricItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint"`
}

type dashboardMetricCard struct {
	Title   string `json:"title"`
	Value   string `json:"value"`
	Hint    string `json:"hint"`
	Percent int    `json:"percent"`
	Color   string `json:"color"`
}

type dashboardTodo struct {
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Priority string `json:"priority"`
	Action   string `json:"action"`
}

type riskItem struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Type    string `json:"type"`
}

type quickEntry struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type trendItem struct {
	Title   string `json:"title"`
	Value   string `json:"value"`
	Percent int    `json:"percent"`
	Hint    string `json:"hint"`
}

type dashboardOverview struct {
	ShopID       string                `json:"shopId,omitempty"`
	MetricCards  []dashboardMetricCard `json:"metricCards"`
	TodoRows     []dashboardTodo       `json:"todoRows"`
	Risks        []riskItem            `json:"risks"`
	QuickEntries []quickEntry          `json:"quickEntries"`
	Trends       []trendItem           `json:"trends"`
	Principles   []string              `json:"principles"`
}

type ticketListItem struct {
	ID           string `json:"id"`
	TicketNo     string `json:"ticketNo"`
	ShopID       string `json:"shopId"`
	Title        string `json:"title"`
	MerchantName string `json:"merchantName"`
	Priority     string `json:"priority"`
	Status       string `json:"status"`
	AssigneeName string `json:"assigneeName"`
}

type noteItem struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type ticketFilterOptions struct {
	Statuses   []string `json:"statuses"`
	Priorities []string `json:"priorities"`
	Assignees  []string `json:"assignees"`
}

type ticketListResponse struct {
	Metrics       []metricItem        `json:"metrics"`
	Rows          []ticketListItem    `json:"rows"`
	Risks         []riskItem          `json:"risks"`
	Notes         []noteItem          `json:"notes"`
	FilterOptions ticketFilterOptions `json:"filterOptions"`
}

type ticketTimelineItem struct {
	Label   string `json:"label"`
	Content string `json:"content"`
}

type ticketInternalNote struct {
	ID        string `json:"id"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
	Author    string `json:"author"`
}

type ticketMessage struct {
	ID              string            `json:"id"`
	SenderType      string            `json:"senderType"`
	SenderName      string            `json:"senderName"`
	MessageType     string            `json:"messageType"`
	Content         string            `json:"content"`
	Attachments     []string          `json:"attachments"`
	AttachmentFiles []fileAssetRecord `json:"attachmentFiles"`
	IsPublic        bool              `json:"isPublic"`
	CreatedAt       string            `json:"createdAt"`
}

type adminFileListItem struct {
	ID               string `json:"id"`
	FileCode         string `json:"fileCode"`
	MerchantID       string `json:"merchantId"`
	ShopID           string `json:"shopId"`
	BizModule        string `json:"bizModule"`
	BizType          string `json:"bizType"`
	BizID            string `json:"bizId"`
	OriginalFileName string `json:"originalFileName"`
	FileExt          string `json:"fileExt"`
	MimeType         string `json:"mimeType"`
	FileSize         int64  `json:"fileSize"`
	StorageProvider  string `json:"storageProvider"`
	Status           string `json:"status"`
	Visibility       string `json:"visibility"`
	UploaderName     string `json:"uploaderName"`
	CreatedAt        string `json:"createdAt"`
	DownloadURL      string `json:"downloadUrl,omitempty"`
	PreviewURL       string `json:"previewUrl,omitempty"`
}

type adminFileAccessLog struct {
	ID         string `json:"id"`
	UserID     string `json:"userId"`
	ActionType string `json:"actionType"`
	ClientType string `json:"clientType"`
	IP         string `json:"ip"`
	UserAgent  string `json:"userAgent"`
	CreatedAt  string `json:"createdAt"`
}

type adminFileLifecycleLog struct {
	ID         string `json:"id"`
	FileID     string `json:"fileId"`
	FromStatus string `json:"fromStatus"`
	ToStatus   string `json:"toStatus"`
	Reason     string `json:"reason"`
	Operator   string `json:"operator"`
	CreatedAt  string `json:"createdAt"`
}

type ticketAssignLog struct {
	ID           string `json:"id"`
	FromAssignee string `json:"fromAssignee"`
	ToAssignee   string `json:"toAssignee"`
	Operator     string `json:"operator"`
	Reason       string `json:"reason"`
	CreatedAt    string `json:"createdAt"`
}

type ticketStatusLog struct {
	ID         string `json:"id"`
	FromStatus string `json:"fromStatus"`
	ToStatus   string `json:"toStatus"`
	Operator   string `json:"operator"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"createdAt"`
}

type ticketSLA struct {
	FirstResponse       string `json:"firstResponse"`
	FirstResponseRemain string `json:"firstResponseRemain"`
	ResolveDeadline     string `json:"resolveDeadline"`
	CurrentRisk         string `json:"currentRisk"`
}

type ticketDetail struct {
	ID                string               `json:"id"`
	TicketNo          string               `json:"ticketNo"`
	ShopID            string               `json:"shopId"`
	Title             string               `json:"title"`
	MerchantName      string               `json:"merchantName"`
	Priority          string               `json:"priority"`
	Status            string               `json:"status"`
	AssigneeName      string               `json:"assigneeName"`
	Description       string               `json:"description"`
	Attachments       []string             `json:"attachments"`
	AttachmentFiles   []fileAssetRecord    `json:"attachmentFiles"`
	Timeline          []ticketTimelineItem `json:"timeline"`
	SLA               ticketSLA            `json:"sla"`
	InternalNoteDraft string               `json:"internalNoteDraft"`
	InternalNotes     []ticketInternalNote `json:"internalNotes"`
	PublicReplies     []ticketMessage      `json:"publicReplies"`
	AssignLogs        []ticketAssignLog    `json:"assignLogs"`
	StatusLogs        []ticketStatusLog    `json:"statusLogs"`
}

type merchantTicketDetail struct {
	ID              string               `json:"id"`
	TicketNo        string               `json:"ticketNo"`
	ShopID          string               `json:"shopId"`
	Title           string               `json:"title"`
	MerchantName    string               `json:"merchantName"`
	Priority        string               `json:"priority"`
	Status          string               `json:"status"`
	Description     string               `json:"description"`
	Attachments     []string             `json:"attachments"`
	AttachmentFiles []fileAssetRecord    `json:"attachmentFiles"`
	Timeline        []ticketTimelineItem `json:"timeline"`
	PublicReplies   []ticketMessage      `json:"publicReplies"`
	SLA             ticketSLA            `json:"sla"`
}

type workflowListItem struct {
	ID            string `json:"id"`
	WorkflowCode  string `json:"workflowCode,omitempty"`
	BizModule     string `json:"bizModule,omitempty"`
	RequestType   string `json:"requestType,omitempty"`
	WorkflowName  string `json:"workflowName"`
	Category      string `json:"category"`
	Version       string `json:"version"`
	Runtime       string `json:"runtime"`
	Status        string `json:"status"`
	MatchPriority int    `json:"matchPriority,omitempty"`
	APIKeyID      string `json:"apiKeyId,omitempty"`
	ProviderCode  string `json:"providerCode,omitempty"`
	APIKeyName    string `json:"apiKeyName,omitempty"`
	APIKeyMasked  string `json:"apiKeyMasked,omitempty"`
}

type governanceItem struct {
	Label   string `json:"label"`
	Content string `json:"content"`
}

type workflowListResponse struct {
	Metrics    []metricItem       `json:"metrics"`
	Rows       []workflowListItem `json:"rows"`
	Governance []governanceItem   `json:"governance"`
}

type workflowVersionItem struct {
	ID                  string `json:"id"`
	VersionNo           string `json:"versionNo"`
	Status              string `json:"status"`
	ChangeLog           string `json:"changeLog"`
	DefinitionJSON      string `json:"definitionJson,omitempty"`
	CreatedBy           string `json:"createdBy"`
	ReviewedBy          string `json:"reviewedBy"`
	PublishedBy         string `json:"publishedBy"`
	PublishedAt         string `json:"publishedAt"`
	CreatedAt           string `json:"createdAt"`
	CanDelete           bool   `json:"canDelete"`
	DeleteBlockedReason string `json:"deleteBlockedReason,omitempty"`
}

type workflowReviewItem struct {
	ID            string `json:"id"`
	ReviewerName  string `json:"reviewerName"`
	ReviewStatus  string `json:"reviewStatus"`
	ReviewComment string `json:"reviewComment"`
	CreatedAt     string `json:"createdAt"`
}

type workflowTestRunItem struct {
	ID               string `json:"id"`
	TestType         string `json:"testType"`
	TestStatus       string `json:"testStatus"`
	Summary          string `json:"summary"`
	Operator         string `json:"operator"`
	ExpectedText     string `json:"expectedText,omitempty"`
	ActualText       string `json:"actualText,omitempty"`
	AssertionStatus  string `json:"assertionStatus,omitempty"`
	AssertionSummary string `json:"assertionSummary,omitempty"`
	WorkflowRunID    string `json:"workflowRunId,omitempty"`
	CreatedAt        string `json:"createdAt"`
}

type workflowQualityStats struct {
	TotalRuns        int     `json:"totalRuns"`
	SuccessRuns      int     `json:"successRuns"`
	FailedRuns       int     `json:"failedRuns"`
	RunningRuns      int     `json:"runningRuns"`
	Recent7dRuns     int     `json:"recent7dRuns"`
	Recent7dFailures int     `json:"recent7dFailures"`
	FailureRate      float64 `json:"failureRate"`
	AvgDurationSec   float64 `json:"avgDurationSec"`
}

type workflowDetail struct {
	ID               string                `json:"id"`
	WorkflowCode     string                `json:"workflowCode"`
	BizModule        string                `json:"bizModule"`
	RequestType      string                `json:"requestType"`
	WorkflowName     string                `json:"workflowName"`
	Category         string                `json:"category"`
	MatchPriority    int                   `json:"matchPriority"`
	Version          string                `json:"version"`
	Runtime          string                `json:"runtime"`
	Status           string                `json:"status"`
	Description      string                `json:"description"`
	APIKeyID         string                `json:"apiKeyId,omitempty"`
	ProviderCode     string                `json:"providerCode,omitempty"`
	APIKeyName       string                `json:"apiKeyName,omitempty"`
	APIKeyMasked     string                `json:"apiKeyMasked,omitempty"`
	APIKeyAvailable  bool                  `json:"apiKeyAvailable"`
	AvailableAPIKeys []availableAPIKeyItem `json:"availableApiKeys,omitempty"`
	Versions         []workflowVersionItem `json:"versions"`
	Reviews          []workflowReviewItem  `json:"reviews"`
	RecentTests      []workflowTestRunItem `json:"recentTests"`
	QualityStats     workflowQualityStats  `json:"qualityStats"`
	AuditLogs        []adminAuditLogItem   `json:"auditLogs"`
	PublishedVersion string                `json:"publishedVersion"`
}

type availableAPIKeyItem struct {
	ID           string `json:"id"`
	ProviderCode string `json:"providerCode"`
	KeyName      string `json:"keyName"`
	MaskedKey    string `json:"maskedKey"`
	DefaultModel string `json:"defaultModel"`
	IsActive     bool   `json:"isActive"`
}

type ticketRecord struct {
	ID                string
	TicketNo          string
	ShopID            string
	Title             string
	MerchantName      string
	Priority          string
	Status            string
	AssigneeName      string
	Description       string
	Attachments       []string
	Timeline          []ticketTimelineItem
	SLA               ticketSLA
	InternalNoteDraft string
	InternalNotes     []ticketInternalNote
	PublicReplies     []ticketMessage
	AssignLogs        []ticketAssignLog
	StatusLogs        []ticketStatusLog
}

type workflowRecord struct {
	ID            string
	WorkflowCode  string
	BizModule     string
	RequestType   string
	WorkflowName  string
	Category      string
	Version       string
	Runtime       string
	Status        string
	MatchPriority int
}

type adminUser struct {
	ID       string
	Username string
	Password string
	Name     string
	Role     string
	Email    string
	Phone    string
}

type adminUserListItem struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Email       string   `json:"email"`
	Phone       string   `json:"phone"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

type adminSessionRecord struct {
	Token            string
	UserID           string
	ExpiresAt        time.Time
	RefreshExpiresAt time.Time
	RevokedAt        sql.NullTime
	CreatedAt        time.Time
}

type adminSessionItem struct {
	ID               string `json:"id"`
	Current          bool   `json:"current"`
	UserID           string `json:"userId"`
	Username         string `json:"username"`
	Role             string `json:"role"`
	CreatedAt        string `json:"createdAt"`
	ExpiresAt        string `json:"expiresAt"`
	RefreshExpiresAt string `json:"refreshExpiresAt"`
	RevokedAt        string `json:"revokedAt,omitempty"`
}

type adminAuditLogItem struct {
	ID            string                 `json:"id"`
	ActorUserID   string                 `json:"actorUserId"`
	ActorUsername string                 `json:"actorUsername"`
	ActorRole     string                 `json:"actorRole"`
	Action        string                 `json:"action"`
	TargetType    string                 `json:"targetType"`
	TargetID      string                 `json:"targetId"`
	Summary       string                 `json:"summary"`
	Detail        map[string]interface{} `json:"detail,omitempty"`
	IPAddress     string                 `json:"ipAddress"`
	UserAgent     string                 `json:"userAgent"`
	CreatedAt     string                 `json:"createdAt"`
}

type adminMenuMeta struct {
	Title      string   `json:"title"`
	Icon       string   `json:"icon,omitempty"`
	Permission string   `json:"permission,omitempty"`
	Roles      []string `json:"roles,omitempty"`
}

type adminMenuItem struct {
	Name      string          `json:"name"`
	Path      string          `json:"path"`
	Component string          `json:"component,omitempty"`
	Redirect  string          `json:"redirect,omitempty"`
	Meta      adminMenuMeta   `json:"meta"`
	Children  []adminMenuItem `json:"children,omitempty"`
}

type merchantUser struct {
	ID               string
	MerchantID       string
	MerchantNo       string
	MerchantName     string
	MerchantStatus   string
	ContactName      string
	ContactPhone     string
	PrimaryShopID    string
	PrimaryShopName  string
	Username         string
	Password         string
	DisplayName      string
	RoleCode         string
	HasAllCategories bool
	Email            string
	Phone            string
	Wechat           string
	Region           string
	Address          string
	Status           string
}

type session struct {
	Token     string
	UserID    string
	ExpiresAt time.Time
}

type app struct {
	db                   *sql.DB
	dashboard            dashboardOverview
	fileStore            fileStorage
	aiRelay              *aiRelayClient
	progressHub          *workflowProgressHub
	industryProgressHub  *industryProgressHub
	tushenshi            *tushenshiClient
	liveMarketStates     sync.Map                // key: "userID|industryCode" (string), value: *liveMarketState（按用户隔离）
	jdLiveStates         sync.Map                // key: "userID|industryCode" (string), value: *jdTrafficLiveState（按用户隔离）
	industryGenMarkers   sync.Map                // key: dataID (string), value: industryGenMarker（当前生成批次标记，供 SSE 重连补发 batch_start）
	industryGenLocks     sync.Map                // key: dataID (string), value: struct{}（生成并发保护：同一 dataID 同一时间仅允许一个生成 goroutine）
	industryGenStartedAt sync.Map                // key: dataID (string), value: time.Time（生成协程启动时间，供运行期僵尸巡检判定，避免误杀刚启动的任务）
	flexTasks            *flexibleFactsTaskStore // 灵活 AI 入库异步任务（内存存储）
	excelSummaryTasks    *excelSummaryTaskStore  // Excel 解析上传→AI 汇总总结异步任务（内存存储）
	analysisRuns         *analysisAsyncStore     // 分析入口异步执行任务（2026-11-06，避免长生成被上游超时切断）
	prepTasks            sync.Map                // 数据准备编排状态：key: userID (string), value: *prepState
	reportQueue          *reportGenerationQueue  // 全站报告生成统一任务队列（2026-11-10）
}

func main() {
	db, err := openDatabase()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := ensureSchema(db); err != nil {
		log.Fatal(err)
	}
	if err := ensureAnalysisDailyRuns(db); err != nil {
		log.Fatal(err)
	}
	if err := ensureReportGenerationSchema(db); err != nil {
		log.Fatal(err)
	}
	// 内容生成流水线（2026-12-01）：按星图页面分组的一次性全量生成
	if err := ensureContentPipelineSchema(db); err != nil {
		log.Fatal(err)
	}
	if err := ensureCollectFailures(db); err != nil {
		log.Fatal(err)
	}
	if err := ensureDefaultUserLevels(db); err != nil {
		log.Fatal(err)
	}
	if err := seedDatabase(db); err != nil {
		log.Fatal(err)
	}

	// 提示词库初始化：幂等写入种子提示词到 ai_prompts 表（保留人工修改内容）
	initPromptStore(db)

	// 执行方案：内置生成工作流 + 节日/大促/行业淡旺季日历种子（幂等）
	if err := ensureExecutionPlanWorkflow(db); err != nil {
		log.Printf("[plan] ensure execution plan workflow failed: %v", err)
	}
	if err := seedCalendarEvents(db); err != nil {
		log.Printf("[plan] seed calendar events failed: %v", err)
	}

	server, err := newApp(db)
	if err != nil {
		log.Fatal(err)
	}
	// 报告生成队列：恢复上次运行遗留的排队任务（running 置失败可重试）
	server.recoverReportGeneration()
	// 内容流水线：重启中断的作业统一置失败，由下一次采集入库重新触发
	server.recoverContentPipeline()
	addr := envOr("PORT", ":8080")
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}

	schedulerCtx, schedulerCancel := context.WithCancel(context.Background())
	defer schedulerCancel()
	server.startAIProviderAPIKeyBalanceScheduler(schedulerCtx)
	// 套餐有效期闭环（2026-09-16）：到期 active 套餐自动翻转 expired（启动即跑 + 每 30 分钟）
	server.startPlanExpiryScheduler(schedulerCtx)

	// 市场指数：定时调度器（每日 0AM CST 生成 + 启动补漏）+ 实时模拟器（5s 推进 / 60s 基准刷新）
	startMarketIndexScheduler(server)
	server.initLiveMarketSimulator()

	// 行业数据：清理上次运行遗留的 generating 僵尸状态（生成 goroutine 不跨重启存活，
	// 遗留的 generating 会让前端 SSE 永远等待「正在准备生成…」）
	server.cleanupStaleIndustryGenerating()
	// 行业数据：运行期僵尸巡检（启动清理之外的第二道保险，每分钟扫描一次）
	server.startIndustryZombieSweeper(schedulerCtx)
	// 采集：残留 running run 主动收口（每分钟扫描；与重复触发闸门共用
	// collectRunHeartbeatWindow 心跳窗口，客户端崩溃未调 /finish 也能自动置 failed）
	server.startCollectRunReaper(schedulerCtx)

	log.Printf("DataNexus Go platform backend listening on %s", addr)
	if err := http.ListenAndServe(addr, server.routes()); err != nil {
		log.Fatal(err)
	}
}

func newApp(db *sql.DB) (*app, error) {
	store, err := newFileStorageFromEnv()
	if err != nil {
		return nil, err
	}
	server := &app{
		db:                  db,
		dashboard:           defaultDashboard(),
		fileStore:           store,
		aiRelay:             newAIRelayFromEnv(),
		progressHub:         newWorkflowProgressHub(),
		industryProgressHub: newIndustryProgressHub(),
		tushenshi:           newTushenshiClient(),
		flexTasks:           newFlexibleFactsTaskStore(),
		excelSummaryTasks:   newExcelSummaryTaskStore(),
		analysisRuns:        newAnalysisAsyncStore(),
	}
	server.reportQueue = newReportGenerationQueue(server)
	return server, nil
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.handleHealth)
	// /api/health：供 Web 前端（经 /api 反代）拉取后端版本号，免鉴权
	mux.HandleFunc("/api/health", a.handleHealth)
	// /api/app/client-version：供桌面端客户端「检查更新」拉取最新客户端版本清单，免鉴权
	mux.HandleFunc("/api/app/client-version", a.handleClientVersion)
	// 邀请注册（免鉴权公开接口：拉取法律文件 / 校验邀请链接 / 提交注册）
	mux.HandleFunc("/api/invite/agreements", a.handleInviteAgreements)
	mux.HandleFunc("/api/invite/register", a.handleInviteRegister)
	mux.HandleFunc("/api/invite/", a.handleInviteInfo)
	mux.HandleFunc("/api/user/login", a.handleLogin)
	mux.HandleFunc("/api/user/logout", a.withAuth(a.handleLogout))
	mux.HandleFunc("/api/user/info", a.withAuth(a.handleUserInfo))
	mux.HandleFunc("/api/user/menu", a.withAuth(a.handleUserMenu))
	mux.HandleFunc("/api/admin/auth/login", a.handleLogin)
	mux.HandleFunc("/api/admin/auth/logout", a.withAuth(a.handleLogout))
	mux.HandleFunc("/api/admin/auth/refresh", a.handleAdminRefresh)
	mux.HandleFunc("/api/admin/auth/profile", a.withAuth(a.handleAdminAuthProfile))
	mux.HandleFunc("/api/admin/auth/change-password", a.withAuth(a.handleAdminAuthChangePassword))
	mux.HandleFunc("/api/admin/auth/menu", a.withAuth(a.handleAdminAuthMenu))
	mux.HandleFunc("/api/admin/auth/sessions", a.withAuth(a.handleAdminAuthSessions))
	mux.HandleFunc("/api/admin/auth/sessions/", a.withAuth(a.handleAdminAuthSessionRoutes))
	mux.HandleFunc("/api/admin/auth/me", a.withAuth(a.handleAdminAuthMe))
	mux.HandleFunc("/api/admin/auth/permissions", a.withAuth(a.handleAdminAuthPermissions))
	mux.HandleFunc("/api/admin/audit-logs", a.withAdminPermission("audit.view", a.handleAdminAuditLogs))
	mux.HandleFunc("/api/admin/notifications", a.withAdminPermission("notification.view", a.handleAdminNotifications))
	mux.HandleFunc("/api/admin/notifications/read", a.withAdminPermission("notification.view", a.handleAdminNotificationRead))
	mux.HandleFunc("/api/admin/notification-templates", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "notification.view",
		http.MethodPost: "notification.manage",
	}, a.handleAdminNotificationTemplates))
	mux.HandleFunc("/api/admin/notification-templates/", a.withAdminPermission("notification.manage", a.handleAdminNotificationTemplateRoutes))
	mux.HandleFunc("/api/admin/knowledge-documents", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "analysis.view",
		http.MethodPost: "analysis.manage",
	}, a.handleAdminKnowledgeDocuments))
	mux.HandleFunc("/api/admin/knowledge-documents/", a.withAdminPermission("analysis.manage", a.handleAdminKnowledgeDocumentRoutes))
	mux.HandleFunc("/api/admin/training-samples", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "analysis.view",
		http.MethodPost: "analysis.manage",
	}, a.handleAdminTrainingSamples))
	mux.HandleFunc("/api/admin/training-samples/", a.withAdminPermission("analysis.manage", a.handleAdminTrainingSampleRoutes))
	mux.HandleFunc("/api/admin/evaluation-sets", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "analysis.view",
		http.MethodPost: "analysis.manage",
	}, a.handleAdminEvaluationSets))
	mux.HandleFunc("/api/admin/evaluation-runs", a.withAdminPermission("analysis.manage", a.handleAdminEvaluationRuns))
	mux.HandleFunc("/api/admin/evaluation-runs/", a.withAdminPermission("analysis.view", a.handleAdminEvaluationRunRoutes))
	mux.HandleFunc("/api/admin/users", a.withAuth(a.handleAdminUsers))
	mux.HandleFunc("/api/admin/users/", a.withAuth(a.handleAdminUserRoutes))
	mux.HandleFunc("/api/admin/merchants", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminMerchants))
	mux.HandleFunc("/api/admin/merchant-tags", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminMerchantTags))
	// 采集失败证据（客户端失败现场：截图 / 页面摘录）——运营排障分析用
	mux.HandleFunc("/api/admin/collect-failures", a.withAdminPermission("merchant.view", a.handleAdminCollectFailures))
	mux.HandleFunc("/api/admin/collect-failures/", a.withAdminPermission("merchant.view", a.handleAdminCollectFailureDetail))
	mux.HandleFunc("/api/admin/merchant-tags/", a.withAdminPermission("merchant.manage", a.handleAdminMerchantTagRoutes))
	// 邀请注册·法律文件管理（merchant.manage）
	mux.HandleFunc("/api/admin/invite-codes", a.withAdminPermission("merchant.manage", a.handleAdminInviteCodes))
	mux.HandleFunc("/api/admin/invite-codes/", a.withAdminPermission("merchant.manage", a.handleAdminInviteCodeRoutes))
	mux.HandleFunc("/api/admin/legal-documents", a.withAdminPermission("merchant.manage", a.handleAdminLegalDocuments))
	mux.HandleFunc("/api/admin/legal-documents/", a.withAdminPermission("merchant.manage", a.handleAdminLegalDocumentRoutes))
	mux.HandleFunc("/api/admin/merchants/token-usage", a.withAdminPermission("merchant.view", a.handleAdminMerchantTokenUsage))
	mux.HandleFunc("/api/admin/merchants/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:    "merchant.view",
		http.MethodPatch:  "merchant.manage",
		http.MethodDelete: "merchant.manage",
		http.MethodPost:   "merchant.manage",
	}, a.handleAdminMerchantRoutes))
	mux.HandleFunc("/api/admin/shops", a.withAdminPermission("merchant.view", a.handleAdminShops))
	mux.HandleFunc("/api/admin/shops/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:   "merchant.view",
		http.MethodPatch: "merchant.manage",
	}, a.handleAdminShopRoutes))
	// 采集流程组（管理后台维护页面 URL 列表，客户端访问各页提取昨日数据，取代采集脚本）
	mux.HandleFunc("/api/admin/collect-flows", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminCollectFlows))
	mux.HandleFunc("/api/admin/collect-flows/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:    "merchant.view",
		http.MethodPut:    "merchant.manage",
		http.MethodDelete: "merchant.manage",
		http.MethodPost:   "merchant.manage",
	}, a.handleAdminCollectFlowRoutes))
	mux.HandleFunc("/api/admin/collect-flow-runs", a.withAdminPermission("merchant.view", a.handleAdminCollectFlowRuns))
	mux.HandleFunc("/api/admin/collect-flow-runs/", a.withAdminPermission("merchant.view", a.handleAdminCollectFlowRunDetail))
	// 每账户长效上传密钥管理（管理后台）：GET 列表 / POST 创建轮换 / DELETE 吊销
	mux.HandleFunc("/api/admin/upload-keys", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminUploadKeysCollection))
	mux.HandleFunc("/api/admin/upload-keys/", a.withAdminMethodPermissions(map[string]string{
		http.MethodDelete: "merchant.manage",
	}, a.handleAdminDeleteUploadKey))
	// 上传密钥写库通道（X-Upload-Key 归属锁定）：采集服务器按账户长期稳定上报
	mux.HandleFunc("/api/uploads/flow/active", a.withUploadKeyAuth(a.handleCollectFlowActive))
	mux.HandleFunc("/api/uploads/flow-run/start", a.withUploadKeyAuth(a.handleCollectFlowRunStart))
	mux.HandleFunc("/api/uploads/flow-run/", a.withUploadKeyAuth(a.handleCollectFlowRunRoutes))
	// 页级补采：与商户通道同一套核心逻辑，归属由上传密钥锁定
	mux.HandleFunc("/api/uploads/flow/retry-pending", a.withUploadKeyAuth(a.handleCollectFlowRetryPending))
	mux.HandleFunc("/api/uploads/flow/daily-pages", a.withUploadKeyAuth(a.handleCollectFlowDailyPages))
	mux.HandleFunc("/api/uploads/ocr-analyze", a.withUploadKeyAuth(a.handleOCRAnalyze))
	mux.HandleFunc("/api/uploads/ocr-summary", a.withUploadKeyAuth(a.handleOCRSummary))
	// 用户自助：查询本人上传密钥状态 / 轮换
	mux.HandleFunc("/api/uploads/key", a.withMerchantAuth(a.handleMerchantOwnUploadKey))
	mux.HandleFunc("/api/uploads/key/rotate", a.withMerchantAuth(a.handleMerchantRotateUploadKey))
	// 客户端（Windows 桌面端）状态与日志同步：商户侧心跳/状态/日志上报，管理后台日志查询
	mux.HandleFunc("/api/admin/client-logs", a.withAdminPermission("merchant.view", a.handleAdminClientLogs))
	mux.HandleFunc("/api/collect-flow/active", a.withMerchantAuth(a.handleCollectFlowActive))
	mux.HandleFunc("/api/collect-flow-runs", a.withMerchantAuth(a.handleCollectFlowRunStart))
	mux.HandleFunc("/api/collect-schedule", a.withMerchantAuth(a.handleCollectSchedule))
	mux.HandleFunc("/api/collect-flow-runs/", a.withMerchantAuth(a.handleCollectFlowRunRoutes))
	// 页级补采（Windows 客户端）：归属由商户 token 解析，
	// 只返回/只允许操作本商户的数据（跨商户数据泄露防护）
	mux.HandleFunc("/api/collect-flow/retry-pending", a.withMerchantAuth(a.handleCollectFlowRetryPending))
	mux.HandleFunc("/api/collect-flow/daily-pages", a.withMerchantAuth(a.handleCollectFlowDailyPages))
	// 采集组管理（Windows 客户端采集流程编辑器）：商户通道直接管理平台采集流程组
	mux.HandleFunc("/api/collect-flow/groups", a.withMerchantAuth(a.handleCollectFlowGroups))
	mux.HandleFunc("/api/collect-flow/groups/", a.withMerchantAuth(a.handleCollectFlowGroupRoutes))
	// 客户端（Windows 桌面端）状态与日志：商户侧心跳/查状态/上报采集上传日志
	mux.HandleFunc("/api/client/heartbeat", a.withMerchantAuth(a.handleClientHeartbeat))
	mux.HandleFunc("/api/client/status", a.withMerchantAuth(a.handleClientStatus))
	mux.HandleFunc("/api/client/logs", a.withMerchantAuth(a.handleClientLogs))
	// 采集流程编辑器：大模型配置下发 + 总结结果入库（2026-10-10）
	mux.HandleFunc("/api/client/ai-provision", a.withMerchantAuth(a.handleClientAIProvision))
	mux.HandleFunc("/api/client/flow-summary", a.withMerchantAuth(a.handleClientFlowSummary))
	// 客户端开发模式密码：管理后台可配置多个（merchant.view / merchant.manage），所有用户通用；
	// 客户端开启开发模式时通过 POST /api/auth/dev-mode/verify 校验
	mux.HandleFunc("/api/admin/dev-mode/passwords", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminDevModePasswords))
	mux.HandleFunc("/api/admin/dev-mode/passwords/", a.withAdminMethodPermissions(map[string]string{
		http.MethodPatch:  "merchant.manage",
		http.MethodDelete: "merchant.manage",
	}, a.handleAdminDevModePasswordRoutes))
	mux.HandleFunc("/api/auth/dev-mode/verify", a.withMerchantAuth(a.handleDevModeVerify))
	mux.HandleFunc("/api/auth/login", a.handleMerchantLogin)
	mux.HandleFunc("/api/auth/logout", a.withMerchantAuth(a.handleMerchantLogout))
	mux.HandleFunc("/api/auth/refresh", a.handleMerchantRefresh)
	mux.HandleFunc("/api/auth/me", a.withMerchantAuth(a.handleMerchantMe))
	mux.HandleFunc("/api/auth/permissions", a.withMerchantAuth(a.handleMerchantPermissions))
	mux.HandleFunc("/api/auth/forgot-password", a.handleMerchantForgotPassword)
	mux.HandleFunc("/api/auth/reset-password", a.handleMerchantResetPassword)
	// 微信小程序登录与绑定（BFF 薄层，复用 merchant_sessions 会话体系，不新造令牌）
	mux.HandleFunc("/api/wx/auth/login", a.handleWxAuthLogin)
	mux.HandleFunc("/api/wx/auth/bind-phone", a.handleWxAuthBindPhone)
	mux.HandleFunc("/api/wx/auth/bind-account", a.handleWxAuthBindAccount)
	mux.HandleFunc("/api/wx/auth/review-login", a.handleWxAuthReviewLogin)
	mux.HandleFunc("/api/wx/auth/binding", a.withMerchantAuth(a.handleWxAuthBinding))
	mux.HandleFunc("/api/wx/auth/unbind", a.withMerchantAuth(a.handleWxAuthUnbind))
	// 小程序 AI 经营助手：上下文（店铺/行业/数据覆盖）+ SSE 对话
	mux.HandleFunc("/api/wx/assistant/context", a.withMerchantAuth(a.handleWXAssistantContext))
	mux.HandleFunc("/api/wx/assistant/chat", a.withPlanGuard(a.handleWXAssistantChat))
	mux.HandleFunc("/api/wx/assistant/topics", a.withMerchantAuth(a.handleWXAssistantTopics))
	mux.HandleFunc("/api/shops", a.withMerchantAuth(a.handleMerchantShopListCreate))
	mux.HandleFunc("/api/shops/", a.withMerchantAuth(a.handleMerchantShopRoutes))
	mux.HandleFunc("/api/settings/profile", a.withMerchantAuth(a.handleSettingsProfile))
	mux.HandleFunc("/api/settings/confirm-default-shop", a.withMerchantAuth(a.handleSettingsConfirmDefaultShop))
	mux.HandleFunc("/api/settings/change-password", a.withMerchantAuth(a.handleSettingsChangePassword))
	mux.HandleFunc("/api/settings/notifications", a.withMerchantAuth(a.handleSettingsNotifications))
	mux.HandleFunc("/api/plans/current", a.withMerchantAuth(a.handleMerchantPlanCurrent))
	mux.HandleFunc("/api/ai-quota/me", a.withMerchantAuth(a.handleMerchantAIQuotaMe))
	mux.HandleFunc("/api/ai-billing/summary", a.withMerchantAuth(a.handleMerchantAIBillingSummary))
	mux.HandleFunc("/api/ai-billing/details", a.withMerchantAuth(a.handleMerchantAIBillingDetails))
	mux.HandleFunc("/api/analysis/entries", a.withMerchantAuth(a.handleAnalysisEntries))
	mux.HandleFunc("/api/analysis/daily-run/status", a.withMerchantAuth(a.handleAnalysisDailyRunStatus))
	mux.HandleFunc("/api/analysis/daily-run/claim", a.withPlanGuard(a.handleAnalysisDailyRunClaim))
	mux.HandleFunc("/api/analysis/entries/latest-all", a.withMerchantAuth(a.handleAllLatestReports))
	// 正在生成中的分析维度（跨页面可见，来源 workflow_runs.status='running'）
	mux.HandleFunc("/api/analysis/running", a.withMerchantAuth(a.handleRunningEntries))
	// 异步分析任务状态轮询（2026-11-06）：POST /execute 返回 runId 后由此获取结果
	mux.HandleFunc("/api/analysis/runs/", a.withMerchantAuth(a.handleAnalysisRunStatus))
	mux.HandleFunc("/api/analysis/entries/", a.withMerchantAuth(a.handleAnalysisEntryRoutes))
	mux.HandleFunc("/api/analysis/report", a.withMerchantAuth(a.handleReportAnalysis))
	mux.HandleFunc("/api/analysis/report/upload", a.withMerchantAuth(a.handleReportAnalysisUpload))
	mux.HandleFunc("/api/analysis/ad", a.withMerchantAuth(a.handleAdAnalysis))
	mux.HandleFunc("/api/analysis/ad/upload", a.withMerchantAuth(a.handleAdAnalysisUpload))
	mux.HandleFunc("/api/analysis/ocr-analyze", a.withPlanGuard(a.handleOCRAnalyze))
	mux.HandleFunc("/api/analysis/ocr-summary", a.withPlanGuard(a.handleOCRSummary))
	mux.HandleFunc("/api/data-preparation/ensure", a.withMerchantAuth(a.handleDataPrepEnsure))
	mux.HandleFunc("/api/data-preparation/status", a.withMerchantAuth(a.handleDataPrepStatus))
	// 全站报告生成统一入口（2026-11-10）：一个接口 + 参数执行全量/板块/维度生成
	mux.HandleFunc("/api/report-generation/catalog", a.withMerchantAuth(a.handleReportGenerationCatalog))
	mux.HandleFunc("/api/report-generation/jobs", a.withMerchantAuth(a.handleReportGenerationJobs))
	mux.HandleFunc("/api/report-generation/jobs/", a.withMerchantAuth(a.handleReportGenerationJobRoutes))
	// 内容生成流水线（2026-12-01）：采集入库自动触发一次全量生成，前端只读进度
	mux.HandleFunc("/api/content-pipeline/jobs/latest", a.withMerchantAuth(a.handleContentPipelineLatest))
	mux.HandleFunc("/api/content-pipeline/jobs/", a.withMerchantAuth(a.handleContentPipelineJobRoutes))
	mux.HandleFunc("/api/content-pipeline/trigger", a.withMerchantAuth(a.handleContentPipelineTrigger))
	mux.HandleFunc("/api/ai/execute", a.withPlanGuard(a.handleAIExecute))
	mux.HandleFunc("/api/ai/process", a.withPlanGuard(a.handleAIProcess))
	mux.HandleFunc("/api/ai/requests/", a.withMerchantAuth(a.handleAIRequestRoutes))
	mux.HandleFunc("/api/ai/usage/me", a.withMerchantAuth(a.handleMerchantAIUsageMe))
	mux.HandleFunc("/api/ai/usage/merchant", a.withMerchantAuth(a.handleMerchantAIUsageMerchant))
	mux.HandleFunc("/api/workflows/execute", a.withMerchantAuth(a.handleWorkflowExecute))
	mux.HandleFunc("/api/workflows/runs/", a.withMerchantAuth(a.handleWorkflowRunRoutes))
	mux.HandleFunc("/api/operation-data/facts", a.withMerchantAuth(a.handleOperationDataFacts))
	mux.HandleFunc("/api/operation-data/flexible-facts", a.withMerchantAuth(a.handleOperationDataFlexibleFacts))
	mux.HandleFunc("/api/operation-data/flexible-facts/status", a.withMerchantAuth(a.handleOperationDataFlexibleFactsStatus))
	mux.HandleFunc("/api/operation-data/flexible-facts/query", a.withMerchantAuth(a.handleOperationDataFlexibleFactsQuery))
	mux.HandleFunc("/api/operation-data/inventory", a.withMerchantAuth(a.handleOperationDataInventory))
	mux.HandleFunc("/api/operation-data/upload-calendar", a.withMerchantAuth(a.handleOperationDataUploadCalendar))
	mux.HandleFunc("/api/operation-data/upload-calendar/overview", a.withMerchantAuth(a.handleOperationDataUploadCalendarOverview))
	mux.HandleFunc("/api/operation-data/daily-raw", a.withMerchantAuth(a.handleOperationDataDailyRaw))
	mux.HandleFunc("/api/operation-data/daily-raw/dates", a.withMerchantAuth(a.handleOperationDataDailyRawDates))
	mux.HandleFunc("/api/operation-data/excel-summary", a.withMerchantAuth(a.handleOperationDataExcelSummary))
	mux.HandleFunc("/api/operation-data/excel-summary/status", a.withMerchantAuth(a.handleOperationDataExcelSummaryStatus))
	mux.HandleFunc("/api/page-layouts", a.withMerchantAuth(a.handlePageLayouts))
	mux.HandleFunc("/api/page-layouts/generate", a.withPlanGuard(a.handlePageLayoutsGenerate))
	mux.HandleFunc("/api/operation-data/analyze-keywords", a.withMerchantAuth(a.handleOperationDataAnalyzeKeywords))
	mux.HandleFunc("/api/operation-data/clear", a.withMerchantAuth(a.handleOperationDataClear))
	mux.HandleFunc("/api/operation-data/backups", a.withMerchantAuth(a.handleOperationDataBackups))
	mux.HandleFunc("/api/operation-data/backups/", a.withMerchantAuth(a.handleOperationDataBackupRoutes))
	mux.HandleFunc("/api/reports/", a.withMerchantAuth(a.handleReportRoutes))
	// 执行方案（运营方案）：列表 / latest / versions / generate / detail / diff
	mux.HandleFunc("/api/operation-plans", a.withMerchantAuth(a.handleExecutionPlansRoot))
	mux.HandleFunc("/api/operation-plans/", a.withMerchantAuth(a.handleOperationPlanRoutes))
	mux.HandleFunc("/api/files/", a.withMerchantAuth(a.handleMerchantFileRoutes))
	mux.HandleFunc("/api/tickets", a.withMerchantAuth(a.handleMerchantTicketListCreate))
	mux.HandleFunc("/api/tickets/", a.withMerchantAuth(a.handleMerchantTicketRoutes))
	mux.HandleFunc("/api/costs/upload-json", a.withMerchantAuth(a.handleCostAnalysisUploadJSON))
	mux.HandleFunc("/api/costs/manual", a.withMerchantAuth(a.handleCostManualCreate))
	mux.HandleFunc("/api/costs/summary", a.withMerchantAuth(a.handleCostAnalysisSummary))
	mux.HandleFunc("/api/costs", a.withMerchantAuth(a.handleCostAnalysisList))
	mux.HandleFunc("/api/costs/", a.withMerchantAuth(a.handleCostRoutes))

	// ---- 数据源绑定（两步确认 + 签署《数据共享协议书》+ 自动绑定商家ID） ----
	// 服务器无头采集已下线：不再提供扫码登录/采集代理与类目枚举接口。
	mux.HandleFunc("/api/collect/binding/context", a.withMerchantAuth(a.handleCollectBindingContext))
	mux.HandleFunc("/api/collect/binding/confirm", a.withMerchantAuth(a.handleCollectBindingConfirm))
	// 客户端采集预检的实采店铺身份上报（只记录 + 回告一致性，不阻断采集；
	// 采集拦截仍由采集登记路径的店铺有效性闸门 SHOP_NOT_SET 兜底）
	mux.HandleFunc("/api/collect/shop-identity/probe", a.withMerchantAuth(a.handleCollectShopIdentityProbe))

	// ---- 行业数据（电商行业信息差赋能 · 同行业用户共享当日数据） ----
	// ── 市场指数（market-index，复刻自行业数据后端，独立实现）──
	mux.HandleFunc("/api/industry/market-index", a.withMerchantAuth(a.handleUserMarketIndex))
	mux.HandleFunc("/api/industry/market-index/live", a.withMerchantAuth(a.handleUserMarketIndexLive))
	mux.HandleFunc("/api/industry/market-index/regenerate", a.withPlanGuard(a.handleMarketIndexRegenerate))
	mux.HandleFunc("/api/admin/market-index/generate", a.withAuth(a.handleAdminMarketIndexGenerate))
	mux.HandleFunc("/api/admin/market-index/status", a.withAuth(a.handleAdminMarketIndexStatus))

	// ── 京东单日流量分布（jd-traffic，复刻自行业数据后端，行业感知版）──
	mux.HandleFunc("/api/jd-traffic", a.withMerchantAuth(a.handleUserJdTraffic))
	mux.HandleFunc("/api/jd-traffic/live", a.withMerchantAuth(a.handleUserJdTrafficLive))
	// 热搜词「机会点」列（AI 提示词批量生成，按采集日缓存）
	mux.HandleFunc("/api/jd-traffic/keyword-insights", a.withMerchantAuth(a.handleUserJdTrafficKeywordInsights))
	// 「关键词分析」页（行业数据分组）专用：采集的行业热搜词榜列表
	mux.HandleFunc("/api/jd-traffic/hot-keywords", a.withMerchantAuth(a.handleUserJdTrafficHotKeywords))
	// 顶栏「重新分析」按钮：触发 DeepSeek 重新生成当日流量分布（按行业+日期缓存）
	mux.HandleFunc("/api/jd-traffic/regenerate", a.withPlanGuard(a.handleUserJdTrafficRegenerate))

	// ── 关键词方向 AI 分析（搜索概览 / 关键词排名 两页共用，数据源=采集热搜词榜）──
	mux.HandleFunc("/api/keywords/direction", a.withMerchantAuth(a.handleUserKeywordDirection))
	mux.HandleFunc("/api/keywords/direction/regenerate", a.withPlanGuard(a.handleUserKeywordDirectionRegenerate))

	// ── 产品文本方案（product-copy，复刻自行业数据后端，行业感知版）──
	// 由数据引擎 AI 生成 SKU 标题/广告语/阵列布局/店铺营销/标题关键词，
	// 复用主平台 ai_provider_api_keys 密钥池调用 DeepSeek，不计量商户额度。
	mux.HandleFunc("/api/product-copy", a.withMerchantAuth(a.handleUserProductCopy))
	mux.HandleFunc("/api/product-copy/generate", a.withPlanGuard(a.handleUserProductCopyGenerate))
	mux.HandleFunc("/api/product-copy/config", a.withMerchantAuth(a.handleUserProductCopyConfig))
	mux.HandleFunc("/api/product-copy/region-keywords", a.withMerchantAuth(a.handleUserProductCopyRegionKeywords))

	mux.HandleFunc("/api/industry/catalog", a.withMerchantAuth(a.handleIndustryCatalog))
	mux.HandleFunc("/api/industry/bind", a.withMerchantAuth(a.handleIndustryBind))
	mux.HandleFunc("/api/industry/sub-industry", a.withMerchantAuth(a.handleIndustrySetSubIndustry))
	mux.HandleFunc("/api/industry/binding", a.withMerchantAuth(a.handleIndustryBinding))
	mux.HandleFunc("/api/industry/rank/latest", a.withMerchantAuth(a.handleIndustryRankLatest))
	mux.HandleFunc("/api/industry/data/generate", a.withPlanGuard(a.handleIndustryDataGenerate))
	mux.HandleFunc("/api/industry/data/regenerate-batch", a.withPlanGuard(a.handleIndustryRegenerateChapter))
	mux.HandleFunc("/api/industry/data/latest", a.withMerchantAuth(a.handleIndustryDataLatest))
	mux.HandleFunc("/api/industry/data/history", a.withMerchantAuth(a.handleIndustryDataHistory))
	// SSE 流式生成进度端点：必须放在 /api/industry/data/ 通配之前，优先精确匹配。
	// EventSource 无法设置 Header，鉴权走 ?token= 查询参数兜底。
	mux.HandleFunc("/api/industry/data/progress", a.withMerchantAuth(a.handleIndustryDataProgressSSE))
	mux.HandleFunc("/api/industry/data/", a.withMerchantAuth(a.handleIndustryRoutes))

	// ---- 细分行业分析（大盘×小盘 耦合分析） ----
	mux.HandleFunc("/api/industry/sub-analysis", a.withPlanGuard(a.handleSubIndustryAnalysis))
	mux.HandleFunc("/api/industry/sub-analysis/latest", a.withMerchantAuth(a.handleSubIndustryAnalysisLatest))
	mux.HandleFunc("/api/industry/sub-analysis/progress", a.withMerchantAuth(a.handleSubIndustryAnalysisProgressSSE))

	// ---- AI 生图（图省事代理） ----
	mux.HandleFunc("/api/ai-image/upload", a.withMerchantAuth(a.handleAIImageUpload))
	mux.HandleFunc("/api/ai-image/models", a.withMerchantAuth(a.handleAIImageModels))
	mux.HandleFunc("/api/ai-image/model-options", a.withMerchantAuth(a.handleAIImageModelOptions))
	mux.HandleFunc("/api/ai-image/platforms", a.withMerchantAuth(a.handleAIImagePlatforms))
	mux.HandleFunc("/api/ai-image/points-preview", a.withMerchantAuth(a.handleAIImagePointsPreview))
	mux.HandleFunc("/api/ai-image/task", a.withMerchantAuth(a.handleAIImageTaskCreate))
	mux.HandleFunc("/api/ai-image/task/", a.withMerchantAuth(a.handleAIImageTaskRoutes))
	mux.HandleFunc("/api/ai-image/regenerate", a.withMerchantAuth(a.handleAIImageRegenerate))
	mux.HandleFunc("/api/ai-image/scene-styles", a.withMerchantAuth(a.handleAIImageSceneStyles))
	mux.HandleFunc("/api/ai-image/selling-points", a.withMerchantAuth(a.handleAIImageSellingPoints))
	mux.HandleFunc("/api/ai-image/history", a.withMerchantAuth(a.handleAIImageHistory))
	mux.HandleFunc("/api/ai-image/history/", a.withMerchantAuth(a.handleAIImageHistoryRoutes))
	mux.HandleFunc("/api/ai-image/usage-stats", a.withMerchantAuth(a.handleAIImageUsageStats))

	mux.HandleFunc("/api/admin/dashboard/overview", a.withAdminPermission("dashboard.view", a.handleDashboardOverview))
	mux.HandleFunc("/api/admin/ai/requests", a.withAdminPermission("ai.view", a.handleAdminAIRequestList))
	mux.HandleFunc("/api/admin/ai/requests/detail", a.withAdminPermission("ai.view", a.handleAdminAIRequestDetail))
	mux.HandleFunc("/api/admin/ai/usage/user", a.withAdminPermission("ai.view", a.handleAdminAIUserUsage))
	mux.HandleFunc("/api/admin/ai/usage/statistics", a.withAdminPermission("quota.view", a.handleAdminAIUsageStatistics))
	mux.HandleFunc("/api/admin/ai/usage/clear", a.withAdminPermission("quota.manage", a.handleAdminAIClearUsageStatistics))
	mux.HandleFunc("/api/admin/ai/providers/runtime", a.withAdminPermission("ai.view", a.handleAdminAIProviderRuntime))
	mux.HandleFunc("/api/admin/ai/api-keys", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "ai.view",
		http.MethodPost: "ai.manage",
	}, a.handleAdminAIProviderAPIKeys))
	mux.HandleFunc("/api/admin/ai/api-keys/test", a.withAdminPermission("ai.manage", a.handleAdminAITestAPIKey))
	mux.HandleFunc("/api/admin/ai/api-keys/balance", a.withAdminPermission("ai.manage", a.handleAdminAICheckAPIKeyBalance))
	mux.HandleFunc("/api/admin/ai/api-keys/balance/refresh-all", a.withAdminPermission("ai.manage", a.handleAdminAIRefreshAllAPIKeyBalances))
	mux.HandleFunc("/api/admin/ai/api-keys/", a.withAdminPermission("ai.manage", a.handleAdminAIProviderAPIKeyRoutes))
	mux.HandleFunc("/api/admin/ai/risk-policy", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "quota.view",
		http.MethodPost: "quota.manage",
	}, a.handleAdminAIRiskPolicy))
	mux.HandleFunc("/api/admin/ai/risk-policy/history", a.withAdminPermission("audit.view", a.handleAdminAIRiskPolicyHistory))
	mux.HandleFunc("/api/admin/ai/models", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "ai.view",
		http.MethodPost: "ai.manage",
	}, a.handleAdminAIModels))
	mux.HandleFunc("/api/admin/ai/models/", a.withAdminPermission("ai.manage", a.handleAdminAIModelRoutes))
	mux.HandleFunc("/api/admin/ai/presets", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "ai.view",
		http.MethodPost: "ai.manage",
	}, a.handleAdminAIPresets))
	mux.HandleFunc("/api/admin/ai/presets/", a.withAdminPermission("ai.manage", a.handleAdminAIPresetRoutes))
	mux.HandleFunc("/api/admin/ai/quotas", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "quota.view",
		http.MethodPost: "ai.manage",
	}, a.handleAdminAIQuotas))
	mux.HandleFunc("/api/admin/ai/preset-access", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "ai.view",
		http.MethodPost: "ai.manage",
	}, a.handleAdminAIPresetAccess))
	mux.HandleFunc("/api/admin/plans", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "billing.view",
		http.MethodPost: "billing.manage",
	}, a.handleAdminPlans))
	mux.HandleFunc("/api/admin/plans/", a.withAdminPermission("billing.manage", a.handleAdminPlanRoutes))
	mux.HandleFunc("/api/admin/merchant-plans", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "billing.view",
		http.MethodPost: "billing.manage",
	}, a.handleAdminMerchantPlans))
	mux.HandleFunc("/api/admin/ai-quotas/adjust", a.withAdminPermission("quota.manage", a.handleAdminAIQuotaAdjust))
	mux.HandleFunc("/api/admin/ai-billing/statistics", a.withAdminPermission("billing.view", a.handleAdminAIBillingStatistics))
	mux.HandleFunc("/api/admin/ai-billing/clear", a.withAdminPermission("billing.manage", a.handleAdminAIClearBillingLedger))
	mux.HandleFunc("/api/admin/ai-budgets", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "billing.view",
		http.MethodPost: "billing.manage",
	}, a.handleAdminAIBudgets))
	mux.HandleFunc("/api/admin/ai-budgets/", a.withAdminPermission("billing.manage", a.handleAdminAIBudgetRoutes))
	mux.HandleFunc("/api/admin/ai-budget-alerts", a.withAdminPermission("billing.view", a.handleAdminAIBudgetAlerts))
	mux.HandleFunc("/api/admin/files", a.withAdminPermission("file.view", a.handleAdminFileList))
	mux.HandleFunc("/api/admin/files/status", a.withAdminPermission("file.manage", a.handleAdminFileBatchStatus))
	mux.HandleFunc("/api/admin/files/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "file.view",
		http.MethodPost: "file.manage",
	}, a.handleAdminFileRoutes))
	mux.HandleFunc("/api/admin/tickets", a.withAdminPermission("ticket.view", a.handleTicketList))
	mux.HandleFunc("/api/admin/tickets/statistics", a.withAdminPermission("ticket.view", a.handleTicketStatistics))
	mux.HandleFunc("/api/admin/tickets/sla", a.withAdminPermission("ticket.view", a.handleTicketSLA))
	mux.HandleFunc("/api/admin/tickets/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "ticket.view",
		http.MethodPost: "ticket.manage",
	}, a.handleTicketRoutes))
	mux.HandleFunc("/api/admin/workflows/runs", a.withAdminPermission("workflow.view", a.handleAdminWorkflowRuns))
	mux.HandleFunc("/api/admin/workflows/runs/", a.withAdminPermission("workflow.view", a.handleAdminWorkflowRuns))
	mux.HandleFunc("/api/admin/workflow-tests/runs", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "workflow.view",
		http.MethodPost: "workflow.manage",
	}, a.handleAdminWorkflowTestRuns))
	mux.HandleFunc("/api/admin/workflow-tests/runs/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "workflow.view",
		http.MethodPost: "workflow.manage",
	}, a.handleAdminWorkflowTestRunRoutes))
	mux.HandleFunc("/api/admin/workflows", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "workflow.view",
		http.MethodPost: "workflow.manage",
	}, a.handleWorkflowList))
	mux.HandleFunc("/api/admin/workflows/versions/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:    "workflow.view",
		http.MethodPatch:  "workflow.manage",
		http.MethodPost:   "workflow.manage",
		http.MethodDelete: "workflow.manage",
	}, a.handleWorkflowVersionRoutes))
	mux.HandleFunc("/api/admin/workflows/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:    "workflow.view",
		http.MethodPost:   "workflow.manage",
		http.MethodPatch:  "workflow.manage",
		http.MethodDelete: "workflow.manage",
	}, a.handleWorkflowRoutes))
	mux.HandleFunc("/api/admin/workflow-node-templates", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "workflow.view",
		http.MethodPost: "workflow.manage",
	}, a.handleAdminWorkflowNodeTemplates))
	mux.HandleFunc("/api/admin/workflow-node-templates/", a.withAdminPermission("workflow.manage", a.handleAdminWorkflowNodeTemplateRoutes))
	mux.HandleFunc("/api/admin/data-field-mappings", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "analysis.view",
		http.MethodPost: "analysis.manage",
	}, a.handleAdminDataFieldMappings))
	mux.HandleFunc("/api/admin/data-field-mappings/", a.withAdminPermission("analysis.manage", a.handleAdminDataFieldMappingRoutes))
	mux.HandleFunc("/api/admin/industry-bindings", a.withAdminPermission("merchant.manage", a.handleAdminIndustryBindings))
	mux.HandleFunc("/api/admin/industry-bindings/", a.withAdminPermission("merchant.manage", a.handleAdminIndustryBindingRoutes))
	mux.HandleFunc("/api/admin/merchant-brands/", a.withAdminPermission("merchant.manage", a.handleAdminMerchantBrands))
	mux.HandleFunc("/api/merchant/brands", a.withMerchantAuth(a.handleMerchantBrands))
	mux.HandleFunc("/api/admin/competitor-brands/", a.withAdminPermission("merchant.manage", a.handleAdminCompetitorBrands))
	mux.HandleFunc("/api/merchant/competitor-brands", a.withMerchantAuth(a.handleMerchantCompetitorBrands))
	mux.HandleFunc("/api/admin/page-permissions/catalog", a.withAdminPermission("merchant.view", a.handleAdminPagePermissionCatalog))
	mux.HandleFunc("/api/admin/page-permissions/user/", a.withAdminPermission("merchant.manage", a.handleAdminUserPagePermissionRoutes))
	mux.HandleFunc("/api/admin/page-permission-plans", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "merchant.view",
		http.MethodPost: "merchant.manage",
	}, a.handleAdminPagePermissionPlanList))
	mux.HandleFunc("/api/admin/page-permission-plans/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:    "merchant.view",
		http.MethodPatch:  "merchant.manage",
		http.MethodDelete: "merchant.manage",
	}, a.handleAdminPagePermissionPlanRoutes))
	mux.HandleFunc("/api/admin/page-permission-plans/user/", a.withAdminPermission("merchant.manage", a.handleAdminUserPagePermissionPlanRoutes))
	mux.HandleFunc("/api/admin/analysis/entry-options/workflows", a.withAdminPermission("workflow.view", a.handleAdminBusinessEntryOptions))
	mux.HandleFunc("/api/admin/analysis/entry-options/workflows/", a.withAdminPermission("workflow.view", a.handleAdminBusinessEntryOptionRoutes))
	mux.HandleFunc("/api/admin/analysis/entries", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:  "workflow.view",
		http.MethodPost: "workflow.manage",
	}, a.handleAdminBusinessEntries))
	mux.HandleFunc("/api/admin/analysis/entries/", a.withAdminMethodPermissions(map[string]string{
		http.MethodGet:   "workflow.view",
		http.MethodPatch: "workflow.manage",
		http.MethodPost:  "workflow.manage",
	}, a.handleAdminBusinessEntryRoutes))

	return a.withCORS(a.logRequest(mux))
}

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, map[string]string{
		"status":  "ok",
		"version": appVersion,
	})
}

// handleClientVersion 返回平台最新客户端版本清单（桌面端「检查更新」用，免鉴权）
func (a *app) handleClientVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, map[string]string{
		"version":     clientAppVersion,
		"downloadUrl": clientAppDownloadURL,
		"notes":       clientAppNotes,
		"releaseDate": clientAppReleaseDate,
	})
}

func adminRolePermissions(role string) []string {
	role = normalizeAdminRole(role)
	permissionsByRole := map[string][]string{
		"super_admin": {
			"dashboard.view", "ticket.view", "ticket.manage", "workflow.view", "workflow.manage",
			"analysis.view", "analysis.manage", "file.view", "file.manage", "ai.view", "ai.manage",
			"auth.manage", "user.manage", "merchant.view", "merchant.manage", "billing.view", "billing.manage", "quota.view", "quota.manage", "audit.view",
			"notification.view", "notification.manage",
		},
		"ai_engineer": {
			"dashboard.view", "workflow.view", "workflow.manage", "analysis.view", "analysis.manage",
			"file.view", "ai.view", "ai.manage", "quota.view", "merchant.view", "notification.view", "notification.manage",
		},
		"finance": {
			"dashboard.view", "billing.view", "billing.manage", "quota.view", "quota.manage", "ai.view", "analysis.view", "file.view", "merchant.view", "notification.view",
		},
	}
	if items, ok := permissionsByRole[strings.TrimSpace(role)]; ok {
		return items
	}
	return []string{"dashboard.view"}
}

func normalizeAdminRole(role string) string {
	switch strings.TrimSpace(role) {
	case "admin":
		return "super_admin"
	case "ops_admin":
		return "super_admin"
	case "service":
		return "ai_engineer"
	case "ops_manager":
		return "ai_engineer"
	case "ops_auditor":
		return "finance"
	default:
		return strings.TrimSpace(role)
	}
}

func merchantRolePermissions(role string) []string {
	permissionsByRole := map[string][]string{
		"merchant_owner": {
			"dashboard.view", "report.view", "analysis.execute", "workflow.execute", "ai.execute",
			"ticket.create", "ticket.view", "file.upload", "data_ingestion.manage",
		},
	}
	if items, ok := permissionsByRole[strings.TrimSpace(role)]; ok {
		return items
	}
	return []string{"dashboard.view"}
}

func isValidAdminRole(role string) bool {
	switch normalizeAdminRole(role) {
	case "super_admin", "ai_engineer", "finance":
		return true
	default:
		return false
	}
}

func adminHasPermission(user *adminUser, permission string) bool {
	role := normalizeAdminRole(user.Role)
	for _, item := range adminRolePermissions(role) {
		if item == permission {
			return true
		}
	}
	return false
}

func requireAdminPermission(w http.ResponseWriter, user *adminUser, permission string) bool {
	if adminHasPermission(user, permission) {
		return true
	}
	writeError(w, http.StatusForbidden, "permission denied", 40003)
	return false
}

func (a *app) withAdminPermission(permission string, next func(http.ResponseWriter, *http.Request, *adminUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.authorize(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error(), 50008)
			return
		}
		if !requireAdminPermission(w, user, permission) {
			return
		}
		next(w, r, user)
	}
}

func (a *app) withAdminMethodPermissions(methodPermissions map[string]string, next func(http.ResponseWriter, *http.Request, *adminUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.authorize(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error(), 50008)
			return
		}
		if permission := strings.TrimSpace(methodPermissions[r.Method]); permission != "" {
			if !requireAdminPermission(w, user, permission) {
				return
			}
		}
		next(w, r, user)
	}
}

func adminSessionExternalID(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

func adminRoleLabel(role string) string {
	switch normalizeAdminRole(role) {
	case "super_admin":
		return "总管理员"
	case "ai_engineer":
		return "AI工程师"
	case "finance":
		return "财务"
	default:
		return normalizeAdminRole(role)
	}
}

func buildAdminMenu(user *adminUser) []adminMenuItem {
	role := normalizeAdminRole(user.Role)
	has := func(permission string) bool {
		return adminHasPermission(user, permission)
	}
	menu := make([]adminMenuItem, 0, 8)
	if has("dashboard.view") {
		menu = append(menu, adminMenuItem{
			Name:      "Dashboard",
			Path:      "/dashboard",
			Component: "LAYOUT",
			Meta:      adminMenuMeta{Title: "总览", Icon: "dashboard", Permission: "dashboard.view", Roles: []string{role}},
		})
	}
	if has("workflow.view") {
		children := []adminMenuItem{
			{Name: "WorkflowList", Path: "workflows", Component: "workflow/list", Meta: adminMenuMeta{Title: "工作流列表", Permission: "workflow.view", Roles: []string{role}}},
			{Name: "WorkflowRuns", Path: "workflow-runs", Component: "workflow/runs", Meta: adminMenuMeta{Title: "运行记录", Permission: "workflow.view", Roles: []string{role}}},
		}
		if has("workflow.manage") {
			children = append(children, adminMenuItem{Name: "BusinessEntries", Path: "analysis-entries", Component: "workflow/analysis-entries", Meta: adminMenuMeta{Title: "业务入口治理", Permission: "workflow.manage", Roles: []string{role}}})
		}
		menu = append(menu, adminMenuItem{
			Name:      "Workflow",
			Path:      "/workflow",
			Component: "LAYOUT",
			Redirect:  "/workflow/workflows",
			Meta:      adminMenuMeta{Title: "工作流治理", Icon: "git-branch", Permission: "workflow.view", Roles: []string{role}},
			Children:  children,
		})
	}
	if has("ai.view") || has("quota.view") {
		children := make([]adminMenuItem, 0, 4)
		if has("ai.view") {
			children = append(children,
				adminMenuItem{Name: "AIRequests", Path: "requests", Component: "ai/requests", Meta: adminMenuMeta{Title: "AI请求记录", Permission: "ai.view", Roles: []string{role}}},
				adminMenuItem{Name: "AIModels", Path: "models", Component: "ai/models", Meta: adminMenuMeta{Title: "模型与预设", Permission: "ai.view", Roles: []string{role}}},
			)
		}
		if has("quota.view") {
			children = append(children, adminMenuItem{Name: "AIStatistics", Path: "statistics", Component: "ai/statistics", Meta: adminMenuMeta{Title: "额度与统计", Permission: "quota.view", Roles: []string{role}}})
		}
		menu = append(menu, adminMenuItem{
			Name:      "AI",
			Path:      "/ai",
			Component: "LAYOUT",
			Redirect: fallbackText(func() string {
				if len(children) > 0 {
					return "/ai/" + children[0].Path
				}
				return "/ai"
			}(), "/ai"),
			Meta:     adminMenuMeta{Title: "AI治理", Icon: "robot", Roles: []string{role}},
			Children: children,
		})
	}
	if has("billing.view") || has("quota.view") {
		children := make([]adminMenuItem, 0, 4)
		if has("billing.view") {
			children = append(children,
				adminMenuItem{Name: "PlanDefinitions", Path: "plans", Component: "billing/plans", Meta: adminMenuMeta{Title: "套餐管理", Permission: "billing.view", Roles: []string{role}}},
				adminMenuItem{Name: "MerchantPlans", Path: "merchant-plans", Component: "billing/merchant-plans", Meta: adminMenuMeta{Title: "商户套餐", Permission: "billing.view", Roles: []string{role}}},
				adminMenuItem{Name: "BillingStatistics", Path: "statistics", Component: "billing/statistics", Meta: adminMenuMeta{Title: "账单与成本", Permission: "billing.view", Roles: []string{role}}},
			)
		}
		if has("quota.view") {
			children = append(children, adminMenuItem{Name: "BudgetRules", Path: "budgets", Component: "billing/budgets", Meta: adminMenuMeta{Title: "预算与额度", Permission: "quota.view", Roles: []string{role}}})
		}
		menu = append(menu, adminMenuItem{
			Name:      "Billing",
			Path:      "/billing",
			Component: "LAYOUT",
			Redirect: fallbackText(func() string {
				if len(children) > 0 {
					return "/billing/" + children[0].Path
				}
				return "/billing"
			}(), "/billing"),
			Meta:     adminMenuMeta{Title: "计费治理", Icon: "wallet", Roles: []string{role}},
			Children: children,
		})
	}
	if has("ticket.view") {
		menu = append(menu, adminMenuItem{
			Name:      "Tickets",
			Path:      "/tickets",
			Component: "ticket/list",
			Meta:      adminMenuMeta{Title: "工单中心", Icon: "message", Permission: "ticket.view", Roles: []string{role}},
		})
	}
	if has("file.view") {
		menu = append(menu, adminMenuItem{
			Name:      "Files",
			Path:      "/files",
			Component: "file/list",
			Meta:      adminMenuMeta{Title: "文件中心", Icon: "file", Permission: "file.view", Roles: []string{role}},
		})
	}
	if has("merchant.view") {
		children := []adminMenuItem{
			{Name: "MerchantList", Path: "merchants", Component: "merchant/list", Meta: adminMenuMeta{Title: "商户列表", Permission: "merchant.view", Roles: []string{role}}},
			{Name: "ShopList", Path: "shops", Component: "merchant/shops", Meta: adminMenuMeta{Title: "店铺列表", Permission: "merchant.view", Roles: []string{role}}},
		}
		menu = append(menu, adminMenuItem{
			Name:      "MerchantCenter",
			Path:      "/merchant-center",
			Component: "LAYOUT",
			Redirect:  "/merchant-center/merchants",
			Meta:      adminMenuMeta{Title: "商户与店铺", Icon: "shop", Permission: "merchant.view", Roles: []string{role}},
			Children:  children,
		})
	}
	if has("user.manage") {
		menu = append(menu, adminMenuItem{
			Name:      "AdminUsers",
			Path:      "/admin-users",
			Component: "admin/users",
			Meta:      adminMenuMeta{Title: "管理员账号", Icon: "user", Permission: "user.manage", Roles: []string{role}},
		})
	}
	if has("audit.view") {
		menu = append(menu, adminMenuItem{
			Name:      "AuditLogs",
			Path:      "/audit-logs",
			Component: "admin/audit-logs",
			Meta:      adminMenuMeta{Title: "审计日志", Icon: "history", Permission: "audit.view", Roles: []string{role}},
		})
	}
	return menu
}

func auditDetailMap(pairs ...interface{}) map[string]interface{} {
	if len(pairs) == 0 {
		return nil
	}
	result := make(map[string]interface{}, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}
		result[key] = pairs[i+1]
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func (a *app) recordAdminAuditLog(r *http.Request, actor *adminUser, action, targetType, targetID, summary string, detail map[string]interface{}) {
	if actor == nil {
		return
	}
	logItem := adminAuditLogItem{
		ActorUserID:   actor.ID,
		ActorUsername: actor.Username,
		ActorRole:     normalizeAdminRole(actor.Role),
		Action:        strings.TrimSpace(action),
		TargetType:    strings.TrimSpace(targetType),
		TargetID:      strings.TrimSpace(targetID),
		Summary:       strings.TrimSpace(summary),
		Detail:        detail,
		IPAddress:     clientIP(r),
		UserAgent:     r.UserAgent(),
	}
	if err := a.createAdminAuditLog(logItem); err != nil {
		log.Printf("create admin audit log failed: %v", err)
	}
}

func buildAdminSessionPayload(user *adminUser, token string, expiresAt time.Time) map[string]interface{} {
	role := normalizeAdminRole(user.Role)
	return map[string]interface{}{
		"token":       token,
		"tokenType":   "Bearer",
		"expiresAt":   expiresAt.UTC().Format("2006-01-02 15:04:05"),
		"permissions": adminRolePermissions(role),
		"user": map[string]string{
			"id":       user.ID,
			"username": user.Username,
			"name":     user.Name,
			"role":     role,
			"email":    user.Email,
			"phone":    user.Phone,
		},
	}
}

func buildAdminLoginPayload(user *adminUser, token, refreshToken string, expiresAt, refreshExpiresAt time.Time) map[string]interface{} {
	payload := buildAdminSessionPayload(user, token, expiresAt)
	payload["refreshToken"] = refreshToken
	payload["refreshExpiresAt"] = refreshExpiresAt.UTC().Format("2006-01-02 15:04:05")
	return payload
}

func buildMerchantSessionPayload(user *merchantUser, pageIds []string, token string, expiresAt time.Time) map[string]interface{} {
	return map[string]interface{}{
		"token":       token,
		"tokenType":   "Bearer",
		"expiresAt":   expiresAt.UTC().Format("2006-01-02 15:04:05"),
		"permissions": merchantRolePermissions(user.RoleCode),
		"pageIds":     pageIds,
		"user": map[string]interface{}{
			"id":               user.ID,
			"userId":           user.ID,
			"merchantId":       user.MerchantID,
			"merchantNo":       user.MerchantNo,
			"merchantName":     user.MerchantName,
			"merchantStatus":   user.MerchantStatus,
			"contactName":      user.ContactName,
			"contactPhone":     user.ContactPhone,
			"primaryShopId":    user.PrimaryShopID,
			"primaryShopName":  user.PrimaryShopName,
			"username":         user.Username,
			"displayName":      user.DisplayName,
			"roleCode":         user.RoleCode,
			"hasAllCategories": user.HasAllCategories,
			"email":            user.Email,
			"phone":            user.Phone,
			"wechat":           user.Wechat,
			"region":           user.Region,
			"address":          user.Address,
		},
	}
}

func buildMerchantLoginPayload(user *merchantUser, pageIds []string, token, refreshToken string, expiresAt, refreshExpiresAt time.Time) map[string]interface{} {
	payload := buildMerchantSessionPayload(user, pageIds, token, expiresAt)
	payload["refreshToken"] = refreshToken
	payload["refreshExpiresAt"] = refreshExpiresAt.UTC().Format("2006-01-02 15:04:05")
	return payload
}

func (a *app) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Username = strings.TrimSpace(payload.Username)
	payload.Password = strings.TrimSpace(payload.Password)
	if payload.Username == "" || payload.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required", 40002)
		return
	}

	candidate, err := a.findUserByCredentials(payload.Username, payload.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed", 50001)
		return
	}
	if candidate != nil {
		token, err := randomToken(24)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
			return
		}
		refreshToken, err := randomToken(32)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
			return
		}
		expiresAt := time.Now().Add(accessTokenTTL)
		refreshExpiresAt := time.Now().Add(refreshTokenTTL)
		if err := a.createSession(token, refreshToken, candidate.ID, expiresAt, refreshExpiresAt); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist session", 50001)
			return
		}
		a.recordAdminAuditLog(r, candidate, "admin.auth.login", "admin_user", candidate.ID, "管理员登录成功", nil)
		writeSuccess(w, buildAdminLoginPayload(candidate, token, refreshToken, expiresAt, refreshExpiresAt))
		return
	}

	writeError(w, http.StatusUnauthorized, "用户名或密码错误", 40011)
}

func (a *app) handleLogout(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	token := bearerToken(r.Header.Get("Authorization"))
	if token != "" {
		if err := a.deleteSession(token); err != nil {
			writeError(w, http.StatusInternalServerError, "logout failed", 50001)
			return
		}
	}
	a.recordAdminAuditLog(r, user, "admin.auth.logout", "admin_user", user.ID, "管理员主动退出登录", nil)

	writeSuccess(w, map[string]string{"message": "logout success", "user": user.Name})
}

func (a *app) handleAdminRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.RefreshToken = strings.TrimSpace(payload.RefreshToken)
	if payload.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refreshToken is required", 40002)
		return
	}
	user, err := a.findUserByRefreshToken(payload.RefreshToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "admin refresh failed", 50001)
		return
	}
	if user == nil {
		writeError(w, http.StatusUnauthorized, "refresh token invalid", 40011)
		return
	}
	if err := a.deleteSessionByRefreshToken(payload.RefreshToken); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to rotate admin session", 50001)
		return
	}
	token, err := randomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
		return
	}
	refreshToken, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
		return
	}
	expiresAt := time.Now().Add(accessTokenTTL)
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	if err := a.createSession(token, refreshToken, user.ID, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist admin session", 50001)
		return
	}
	writeSuccess(w, buildAdminLoginPayload(user, token, refreshToken, expiresAt, refreshExpiresAt))
}

func (a *app) handleUserInfo(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	role := normalizeAdminRole(user.Role)

	writeSuccess(w, map[string]interface{}{
		"name":             user.Name,
		"avatar":           "",
		"job":              "平台运营",
		"organization":     "数联千机",
		"location":         "深圳",
		"email":            user.Email,
		"introduction":     "负责管理后台运营、客服与工作流治理。",
		"personalWebsite":  "",
		"jobName":          "平台管理员",
		"organizationName": "DataNexus",
		"locationName":     "中国",
		"phone":            user.Phone,
		"registrationDate": "2026-06-01",
		"accountId":        user.ID,
		"certification":    1,
		"role":             role,
	})
}

func (a *app) handleAdminAuthMe(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	role := normalizeAdminRole(user.Role)
	writeSuccess(w, map[string]interface{}{
		"id":          user.ID,
		"username":    user.Username,
		"name":        user.Name,
		"role":        role,
		"email":       user.Email,
		"phone":       user.Phone,
		"permissions": adminRolePermissions(role),
	})
}

func (a *app) handleAdminAuthPermissions(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	role := normalizeAdminRole(user.Role)
	writeSuccess(w, map[string]interface{}{
		"role":        role,
		"permissions": adminRolePermissions(role),
	})
}

func (a *app) handleAdminAuthMenu(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	menu := buildAdminMenu(user)
	writeSuccess(w, map[string]interface{}{
		"role":        normalizeAdminRole(user.Role),
		"permissions": adminRolePermissions(normalizeAdminRole(user.Role)),
		"routes":      menu,
	})
}

func (a *app) handleAdminAuthProfile(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Email = strings.TrimSpace(payload.Email)
	payload.Phone = strings.TrimSpace(payload.Phone)
	if payload.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required", 40002)
		return
	}
	updated, err := a.updateAdminUserProfile(user.ID, payload.Name, payload.Email, payload.Phone)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "admin user not found", 40004)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update admin profile", 50001)
		return
	}
	role := normalizeAdminRole(updated.Role)
	writeSuccess(w, map[string]interface{}{
		"id":          updated.ID,
		"username":    updated.Username,
		"name":        updated.Name,
		"role":        role,
		"email":       updated.Email,
		"phone":       updated.Phone,
		"permissions": adminRolePermissions(role),
	})
	a.recordAdminAuditLog(r, user, "admin.auth.profile.update", "admin_user", user.ID, "管理员更新个人资料", auditDetailMap("name", updated.Name, "email", updated.Email, "phone", updated.Phone))
}

func (a *app) handleAdminAuthChangePassword(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.CurrentPassword = strings.TrimSpace(payload.CurrentPassword)
	payload.NewPassword = strings.TrimSpace(payload.NewPassword)
	if payload.CurrentPassword == "" || payload.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "currentPassword and newPassword are required", 40002)
		return
	}
	if len(payload.NewPassword) < 6 {
		writeError(w, http.StatusBadRequest, "newPassword is too short", 40002)
		return
	}
	token := bearerToken(r.Header.Get("Authorization"))
	if err := a.changeAdminPassword(user.ID, payload.CurrentPassword, payload.NewPassword, token); err != nil {
		switch err.Error() {
		case "invalid current password":
			writeError(w, http.StatusBadRequest, err.Error(), 40011)
		default:
			writeError(w, http.StatusInternalServerError, "failed to change admin password", 50001)
		}
		return
	}
	a.recordAdminAuditLog(r, user, "admin.auth.password.change", "admin_user", user.ID, "管理员修改个人密码", nil)
	writeSuccess(w, map[string]string{"message": "password changed"})
}

func (a *app) handleAdminAuthSessions(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	records, err := a.listAdminSessionsByUserID(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list admin sessions", 50001)
		return
	}
	currentToken := bearerToken(r.Header.Get("Authorization"))
	items := make([]adminSessionItem, 0, len(records))
	for _, record := range records {
		item := adminSessionItem{
			ID:               adminSessionExternalID(record.Token),
			Current:          record.Token == currentToken,
			UserID:           user.ID,
			Username:         user.Username,
			Role:             normalizeAdminRole(user.Role),
			CreatedAt:        record.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
			ExpiresAt:        record.ExpiresAt.UTC().Format("2006-01-02 15:04:05"),
			RefreshExpiresAt: record.RefreshExpiresAt.UTC().Format("2006-01-02 15:04:05"),
		}
		if record.RevokedAt.Valid {
			item.RevokedAt = record.RevokedAt.Time.UTC().Format("2006-01-02 15:04:05")
		}
		items = append(items, item)
	}
	writeSuccess(w, map[string]interface{}{
		"rows":             items,
		"currentSessionId": adminSessionExternalID(currentToken),
	})
}

func (a *app) handleAdminAuthSessionRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	path := strings.TrimPrefix(r.URL.Path, "/api/admin/auth/sessions/")
	path = strings.Trim(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "revoke" {
		writeError(w, http.StatusNotFound, "session route not found", 40004)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	ok, err := a.revokeAdminSessionByExternalID(user.ID, parts[0])
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to revoke admin session", 50001)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "session not found", 40004)
		return
	}
	a.recordAdminAuditLog(r, user, "admin.auth.session.revoke", "admin_session", parts[0], "管理员吊销会话", nil)
	writeSuccess(w, map[string]string{"message": "session revoked", "sessionId": parts[0]})
}

func (a *app) handleAdminAuditLogs(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listAdminAuditLogs(strings.TrimSpace(r.URL.Query().Get("action")), strings.TrimSpace(r.URL.Query().Get("actorUserId")), strings.TrimSpace(r.URL.Query().Get("targetType")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load audit logs", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminUsers(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if !requireAdminPermission(w, user, "user.manage") {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, err := a.listAdminUsers()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list admin users", 50001)
			return
		}
		for i := range rows {
			rows[i].Role = normalizeAdminRole(rows[i].Role)
			rows[i].Permissions = adminRolePermissions(rows[i].Role)
		}
		writeSuccess(w, map[string]interface{}{"rows": rows})
	case http.MethodPost:
		var payload struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Name     string `json:"name"`
			Role     string `json:"role"`
			Email    string `json:"email"`
			Phone    string `json:"phone"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		payload.Username = strings.TrimSpace(payload.Username)
		payload.Password = strings.TrimSpace(payload.Password)
		payload.Name = strings.TrimSpace(payload.Name)
		payload.Role = normalizeAdminRole(payload.Role)
		payload.Email = strings.TrimSpace(payload.Email)
		payload.Phone = strings.TrimSpace(payload.Phone)
		if payload.Username == "" || payload.Password == "" || payload.Name == "" || payload.Role == "" {
			writeError(w, http.StatusBadRequest, "username, password, name and role are required", 40002)
			return
		}
		if len(payload.Password) < 6 {
			writeError(w, http.StatusBadRequest, "password is too short", 40002)
			return
		}
		if !isValidAdminRole(payload.Role) {
			writeError(w, http.StatusBadRequest, "invalid admin role", 40002)
			return
		}
		item, err := a.createAdminUserRecord(payload.Username, payload.Password, payload.Name, payload.Role, payload.Email, payload.Phone)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
				writeError(w, http.StatusBadRequest, "username already exists", 40002)
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to create admin user", 50001)
			return
		}
		item.Role = normalizeAdminRole(item.Role)
		item.Permissions = adminRolePermissions(item.Role)
		a.recordAdminAuditLog(r, user, "admin.user.create", "admin_user", item.ID, "创建后台管理员账号", auditDetailMap("username", item.Username, "role", item.Role))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleAdminUserRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if !requireAdminPermission(w, user, "user.manage") {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "admin user route not found", 40004)
		return
	}
	if r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Role = normalizeAdminRole(payload.Role)
	payload.Email = strings.TrimSpace(payload.Email)
	payload.Phone = strings.TrimSpace(payload.Phone)
	payload.Password = strings.TrimSpace(payload.Password)
	if payload.Name == "" || payload.Role == "" {
		writeError(w, http.StatusBadRequest, "name and role are required", 40002)
		return
	}
	if !isValidAdminRole(payload.Role) {
		writeError(w, http.StatusBadRequest, "invalid admin role", 40002)
		return
	}
	if payload.Password != "" && len(payload.Password) < 6 {
		writeError(w, http.StatusBadRequest, "password is too short", 40002)
		return
	}
	if normalizeAdminRole(user.Role) == "super_admin" && id == user.ID && payload.Role != "super_admin" {
		superAdminCount, err := a.countAdminUsersByRole("super_admin")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to verify super admin count", 50001)
			return
		}
		if superAdminCount <= 1 {
			writeError(w, http.StatusBadRequest, "at least one super admin must remain", 40002)
			return
		}
	}
	var passwordPtr *string
	if payload.Password != "" {
		passwordPtr = &payload.Password
	}
	item, err := a.updateAdminUserRecord(id, payload.Name, payload.Role, payload.Email, payload.Phone, passwordPtr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "admin user not found", 40004)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update admin user", 50001)
		return
	}
	item.Role = normalizeAdminRole(item.Role)
	item.Permissions = adminRolePermissions(item.Role)
	a.recordAdminAuditLog(r, user, "admin.user.update", "admin_user", item.ID, "更新后台管理员账号", auditDetailMap("role", item.Role, "email", item.Email, "phone", item.Phone, "passwordChanged", passwordPtr != nil))
	writeSuccess(w, item)
}

func (a *app) handleUserMenu(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, buildAdminMenu(user))
}

func (a *app) handleDashboardOverview(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	result, err := a.buildDashboardOverview(strings.TrimSpace(r.URL.Query().Get("shopId")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load dashboard overview", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleMerchantLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	var payload struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Username = strings.TrimSpace(payload.Username)
	payload.Password = strings.TrimSpace(payload.Password)
	if payload.Username == "" || payload.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password are required", 40002)
		return
	}

	user, err := a.findMerchantUserByCredentials(payload.Username, payload.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "merchant login failed", 50001)
		return
	}
	if user == nil {
		writeError(w, http.StatusUnauthorized, "用户名或密码错误", 40011)
		return
	}
	// 用户到期拦截（2026-09-16）：到期账号禁止登录用户后台（expires_at 为空 = 永久）
	if exp, ok, err := a.merchantUserExpiry(user.ID); err == nil && ok && !exp.After(time.Now()) {
		writeError(w, http.StatusForbidden, fmt.Sprintf("账号已于 %s 到期，请联系管理员续费后使用", exp.Format("2006-01-02 15:04")), 40312)
		return
	}

	token, err := randomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
		return
	}
	refreshToken, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
		return
	}
	expiresAt := time.Now().Add(accessTokenTTL)
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	if err := a.createMerchantSession(token, refreshToken, user.ID, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist merchant session", 50001)
		return
	}

	pageIds, err := a.merchantPageIDs(user.ID)
	if err != nil {
		log.Printf("[merchant_login] 读取页面权限失败：%v", err)
		pageIds = append([]string(nil), defaultUserPageIDs...)
	}

	writeSuccess(w, buildMerchantLoginPayload(user, pageIds, token, refreshToken, expiresAt, refreshExpiresAt))
}

func (a *app) handleMerchantLogout(w http.ResponseWriter, r *http.Request, _ *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	token := bearerToken(r.Header.Get("Authorization"))
	if token != "" {
		if err := a.deleteMerchantSession(token); err != nil {
			writeError(w, http.StatusInternalServerError, "merchant logout failed", 50001)
			return
		}
	}
	writeSuccess(w, map[string]string{"message": "logout success"})
}

func (a *app) handleMerchantRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.RefreshToken = strings.TrimSpace(payload.RefreshToken)
	if payload.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refreshToken is required", 40002)
		return
	}
	user, err := a.findMerchantUserByRefreshToken(payload.RefreshToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "merchant refresh failed", 50001)
		return
	}
	if user == nil {
		writeError(w, http.StatusUnauthorized, "refresh token invalid", 40011)
		return
	}
	// 用户到期拦截（2026-09-16）：到期账号禁止续签会话
	if exp, ok, err := a.merchantUserExpiry(user.ID); err == nil && ok && !exp.After(time.Now()) {
		writeError(w, http.StatusForbidden, fmt.Sprintf("账号已于 %s 到期，请联系管理员续费后使用", exp.Format("2006-01-02 15:04")), 40312)
		return
	}
	// 刷新轮换：只作废旧会话的 refresh token，**保留其 access token 到自身过期**。
	// ⚠️ 不可改为整行吊销（原实现）：采集过程中客户端会周期性刷新，整行吊销会让
	// sidecar/引擎手里仍在用的旧 access token 立刻失效，最后一步入库报 token expired。
	// 新会话继承旧会话的端标识（web / miniprogram），使刷新后仍可按端吊销。
	sessionClient, err := a.merchantSessionClientByRefreshToken(payload.RefreshToken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "merchant refresh failed", 50001)
		return
	}
	if sessionClient == "" {
		sessionClient = "web"
	}
	if err := a.invalidateMerchantRefreshToken(payload.RefreshToken); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to rotate merchant session", 50001)
		return
	}
	token, err := randomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create token", 50001)
		return
	}
	refreshToken, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create refresh token", 50001)
		return
	}
	expiresAt := time.Now().Add(accessTokenTTL)
	refreshExpiresAt := time.Now().Add(refreshTokenTTL)
	if err := a.createMerchantSessionWithClient(token, refreshToken, user.ID, sessionClient, expiresAt, refreshExpiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist merchant session", 50001)
		return
	}
	pageIds, err := a.merchantPageIDs(user.ID)
	if err != nil {
		log.Printf("[merchant_refresh] 读取页面权限失败：%v", err)
		pageIds = append([]string(nil), defaultUserPageIDs...)
	}
	result := buildMerchantLoginPayload(user, pageIds, token, refreshToken, expiresAt, refreshExpiresAt)
	result["client"] = sessionClient
	if sessionClient == wxClientMiniProgram {
		// 小程序侧时间格式与登录接口保持一致（RFC3339 + 时区），见 wx_auth.go 的 formatWxTime
		result["expiresAt"] = formatWxTime(expiresAt)
		result["refreshExpiresAt"] = formatWxTime(refreshExpiresAt)
	}
	writeSuccess(w, result)
}

func (a *app) handleMerchantMe(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	pageIds, err := a.merchantPageIDs(user.ID)
	if err != nil {
		log.Printf("[merchant_me] 读取页面权限失败：%v", err)
		pageIds = append([]string(nil), defaultUserPageIDs...)
	}
	// 绑定店铺的京东数字商家 ID（shops.jd_shop_id，管理后台店铺管理维护）。
	// primary_shop_id 可能是内部店铺标识（shop- 前缀），与登录识别出的京东数字
	// 商家 ID 非同一体系；前端采集前置核对须用 jd_shop_id 比对，避免体系错位误报。
	jdShopID := ""
	if item, err := a.getMerchantShopByID(user.MerchantID, user.PrimaryShopID); err == nil && item != nil {
		jdShopID = strings.TrimSpace(item.JDShopID)
	}
	writeSuccess(w, map[string]interface{}{
		"id":               user.ID,
		"userId":           user.ID,
		"merchantId":       user.MerchantID,
		"merchantNo":       user.MerchantNo,
		"merchantName":     user.MerchantName,
		"merchantStatus":   user.MerchantStatus,
		"contactName":      user.ContactName,
		"contactPhone":     user.ContactPhone,
		"primaryShopId":    user.PrimaryShopID,
		"primaryShopName":  user.PrimaryShopName,
		"jdShopId":         jdShopID,
		"username":         user.Username,
		"displayName":      user.DisplayName,
		"roleCode":         user.RoleCode,
		"hasAllCategories": user.HasAllCategories,
		"email":            user.Email,
		"phone":            user.Phone,
		"wechat":           user.Wechat,
		"region":           user.Region,
		"address":          user.Address,
		"pageIds":          pageIds,
		"permissions":      merchantRolePermissions(user.RoleCode),
	})
}

func (a *app) handleMerchantPermissions(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"userId":           user.ID,
		"merchantId":       user.MerchantID,
		"roleCode":         user.RoleCode,
		"permissions":      merchantRolePermissions(user.RoleCode),
		"hasAllCategories": user.HasAllCategories,
		"merchantName":     user.MerchantName,
		"merchantStatus":   user.MerchantStatus,
		"primaryShopId":    user.PrimaryShopID,
		"primaryShopName":  user.PrimaryShopName,
	})
}

func (a *app) handleMerchantForgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		Account string `json:"account"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.Account = strings.TrimSpace(payload.Account)
	if payload.Account == "" {
		writeError(w, http.StatusBadRequest, "account is required", 40002)
		return
	}
	user, err := a.findMerchantUserByAccount(payload.Account)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "forgot password failed", 50001)
		return
	}
	response := map[string]interface{}{
		"message": "if the account exists, a reset token has been issued",
	}
	if user == nil {
		writeSuccess(w, response)
		return
	}
	expiresAt := time.Now().Add(passwordResetTokenTTL)
	resetToken, err := a.createPasswordResetToken("merchant_user", user.ID, expiresAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create reset token", 50001)
		return
	}
	response["resetToken"] = resetToken
	response["expiresAt"] = expiresAt.UTC().Format("2006-01-02 15:04:05")
	writeSuccess(w, response)
}

func (a *app) handleMerchantResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		ResetToken  string `json:"resetToken"`
		NewPassword string `json:"newPassword"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	payload.ResetToken = strings.TrimSpace(payload.ResetToken)
	payload.NewPassword = strings.TrimSpace(payload.NewPassword)
	if payload.ResetToken == "" || payload.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "resetToken and newPassword are required", 40002)
		return
	}
	if len(payload.NewPassword) < 6 {
		writeError(w, http.StatusBadRequest, "newPassword is too short", 40002)
		return
	}
	if err := a.resetMerchantPasswordByToken(payload.ResetToken, payload.NewPassword); err != nil {
		switch err.Error() {
		case "invalid reset token", "reset token already used", "reset token expired":
			writeError(w, http.StatusBadRequest, err.Error(), 40011)
		default:
			writeError(w, http.StatusInternalServerError, "reset password failed", 50001)
		}
		return
	}
	writeSuccess(w, map[string]string{"message": "password reset success"})
}

func (a *app) handleMerchantFileRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/files/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleMerchantFileDetail(w, r, id, user)
	case r.Method == http.MethodGet && action == "preview":
		a.handleMerchantFilePreview(w, r, id, user)
	case r.Method == http.MethodGet && action == "download":
		a.handleMerchantFileDownload(w, r, id, user)
	case r.Method == http.MethodPost && action == "bind":
		a.handleMerchantFileBind(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleAdminFileRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/files/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleAdminFileDetail(w, r, id, user)
	case r.Method == http.MethodGet && action == "logs":
		a.handleAdminFileLogs(w, r, id, user)
	case r.Method == http.MethodGet && action == "lifecycle-logs":
		a.handleAdminFileLifecycleLogs(w, r, id, user)
	case r.Method == http.MethodGet && action == "preview":
		a.handleAdminFilePreview(w, r, id, user)
	case r.Method == http.MethodGet && action == "download":
		a.handleAdminFileDownload(w, r, id, user)
	case r.Method == http.MethodPost && action == "status":
		a.handleAdminFileStatus(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleAdminFileList(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	merchantID := strings.TrimSpace(r.URL.Query().Get("merchantId"))
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	bizModule := strings.TrimSpace(r.URL.Query().Get("bizModule"))
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
	rows, err := a.listAdminFiles(status, merchantID, shopID, bizModule, keyword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load files", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleMerchantFileDetail(w http.ResponseWriter, _ *http.Request, id string, user *merchantUser) {
	item, err := a.getMerchantFileAsset(id, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	writeSuccess(w, item)
}

func (a *app) handleAdminFileDetail(w http.ResponseWriter, _ *http.Request, id string, _ *adminUser) {
	item, err := a.getAdminFileAsset(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	writeSuccess(w, item)
}

func (a *app) handleAdminFileLogs(w http.ResponseWriter, r *http.Request, id string, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listAdminFileAccessLogs(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file logs", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleAdminFileStatus(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	status := strings.TrimSpace(payload.Status)
	if status == "" {
		writeError(w, http.StatusBadRequest, "status is required", 40002)
		return
	}
	result, err := a.updateAdminFileStatus(id, status, strings.TrimSpace(payload.Reason), user.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleAdminFileBatchStatus(w http.ResponseWriter, r *http.Request, user *adminUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	var payload struct {
		IDs    []string `json:"ids"`
		Status string   `json:"status"`
		Reason string   `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if len(payload.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids are required", 40002)
		return
	}
	result, err := a.updateAdminFilesStatus(payload.IDs, strings.TrimSpace(payload.Status), strings.TrimSpace(payload.Reason), user.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleAdminFileLifecycleLogs(w http.ResponseWriter, r *http.Request, id string, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}
	rows, err := a.listAdminFileLifecycleLogs(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file lifecycle logs", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": rows})
}

func (a *app) handleMerchantFileBind(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		ShopID       string `json:"shopId"`
		BizModule    string `json:"bizModule"`
		BizType      string `json:"bizType"`
		BizID        string `json:"bizId"`
		RelationRole string `json:"relationRole"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to bind file", 50001)
		return
	}
	defer tx.Rollback()
	if err := a.validateMerchantShopAccess(user, strings.TrimSpace(payload.ShopID)); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	if err := a.bindFileAssetsTx(tx, []string{id}, user.MerchantID, user.ID, strings.TrimSpace(payload.ShopID), fallbackText(strings.TrimSpace(payload.BizModule), "ticket"), fallbackText(strings.TrimSpace(payload.BizType), "ticket"), strings.TrimSpace(payload.BizID), fallbackText(strings.TrimSpace(payload.RelationRole), "uploaded_file")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to bind file", 50001)
		return
	}
	writeSuccess(w, map[string]string{"id": id, "shopId": strings.TrimSpace(payload.ShopID), "bizId": strings.TrimSpace(payload.BizID), "status": "bound"})
}

func (a *app) handleMerchantFileDownload(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	item, err := a.getMerchantFileAsset(id, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	if err := a.recordFileAccess(item.ID, user.ID, "download", "merchant", clientIP(r), r.UserAgent()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to audit file access", 50001)
		return
	}
	a.serveStoredFile(w, r, item, false)
}

func (a *app) handleMerchantFilePreview(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	item, err := a.getMerchantFileAsset(id, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	if !isPreviewableFile(item) {
		writeError(w, http.StatusBadRequest, "preview not supported", 40003)
		return
	}
	if err := a.recordFileAccess(item.ID, user.ID, "preview", "merchant", clientIP(r), r.UserAgent()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to audit file access", 50001)
		return
	}
	a.serveStoredFile(w, r, item, true)
}

func (a *app) handleAdminFileDownload(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	item, err := a.getAdminFileAsset(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	if err := a.recordFileAccess(item.ID, user.ID, "download", "admin", clientIP(r), r.UserAgent()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to audit file access", 50001)
		return
	}
	a.serveStoredFile(w, r, item, false)
}

func (a *app) handleAdminFilePreview(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	item, err := a.getAdminFileAsset(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load file", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "file not found", 40404)
		return
	}
	if !isPreviewableFile(item) {
		writeError(w, http.StatusBadRequest, "preview not supported", 40003)
		return
	}
	if err := a.recordFileAccess(item.ID, user.ID, "preview", "admin", clientIP(r), r.UserAgent()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to audit file access", 50001)
		return
	}
	a.serveStoredFile(w, r, item, true)
}

func (a *app) handleMerchantTicketListCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		a.handleMerchantTicketList(w, r, user)
	case http.MethodPost:
		a.handleMerchantTicketCreate(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleMerchantTicketList(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	shopID := strings.TrimSpace(r.URL.Query().Get("shopId"))
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
	rows, err := a.listMerchantTickets(user, status, shopID, keyword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tickets", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{
		"rows":         rows,
		"displayName":  user.DisplayName,
		"merchantId":   user.MerchantID,
		"merchantName": user.MerchantName,
	})
}

func (a *app) handleMerchantTicketCreate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var payload struct {
		Title             string   `json:"title"`
		ShopID            string   `json:"shopId"`
		TicketType        string   `json:"ticketType"`
		Description       string   `json:"description"`
		MerchantName      string   `json:"merchantName"`
		Priority          string   `json:"priority"`
		ContactPhone      string   `json:"contactPhone"`
		SourceClient      string   `json:"sourceClient"`
		IsBusinessBlocked bool     `json:"isBusinessBlocked"`
		Attachments       []string `json:"attachments"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.Title) == "" || strings.TrimSpace(payload.TicketType) == "" || strings.TrimSpace(payload.Description) == "" {
		writeError(w, http.StatusBadRequest, "title, ticketType and description are required", 40002)
		return
	}
	if err := a.validateMerchantShopAccess(user, strings.TrimSpace(payload.ShopID)); err != nil {
		if apiErr, ok := err.(*aiExecutionError); ok {
			writeError(w, apiErr.Status, apiErr.Message, apiErr.Code)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}

	ticket, err := a.createMerchantTicket(merchantTicketCreateInput{
		Title:             strings.TrimSpace(payload.Title),
		ShopID:            strings.TrimSpace(payload.ShopID),
		TicketType:        strings.TrimSpace(payload.TicketType),
		Description:       strings.TrimSpace(payload.Description),
		MerchantID:        user.MerchantID,
		MerchantName:      fallbackText(payload.MerchantName, user.MerchantName),
		Priority:          fallbackText(payload.Priority, "中"),
		ContactPhone:      strings.TrimSpace(payload.ContactPhone),
		SourceClient:      fallbackText(payload.SourceClient, "merchant_h5"),
		IsBusinessBlocked: payload.IsBusinessBlocked,
		Attachments:       payload.Attachments,
		CreatorUserID:     user.ID,
		CreatorName:       user.DisplayName,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create ticket", 50001)
		return
	}
	writeSuccess(w, ticket)
}

func (a *app) handleMerchantTicketRoutes(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/tickets/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "ticket not found", 40404)
		return
	}

	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleMerchantTicketDetail(w, r, id, user)
	case r.Method == http.MethodPost && action == "draft":
		a.handleMerchantTicketDraft(w, r, id, user)
	case r.Method == http.MethodPost && action == "messages":
		a.handleMerchantTicketMessage(w, r, id, user)
	case r.Method == http.MethodPost && action == "confirm":
		a.handleMerchantTicketConfirm(w, r, id, user)
	case r.Method == http.MethodPost && action == "reopen":
		a.handleMerchantTicketReopen(w, r, id, user)
	case r.Method == http.MethodPost && action == "urge":
		a.handleMerchantTicketUrge(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleMerchantTicketDetail(w http.ResponseWriter, _ *http.Request, id string, user *merchantUser) {
	ticket, err := a.getMerchantTicket(id, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket", 50001)
		return
	}
	if ticket == nil {
		writeError(w, http.StatusNotFound, "ticket not found", 40404)
		return
	}
	attachmentFiles, err := a.loadMerchantTicketAttachmentFiles(ticket.Attachments, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket attachments", 50001)
		return
	}
	for i := range ticket.PublicReplies {
		files, err := a.loadMerchantTicketAttachmentFiles(ticket.PublicReplies[i].Attachments, user)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load message attachments", 50001)
			return
		}
		ticket.PublicReplies[i].AttachmentFiles = files
	}
	writeSuccess(w, merchantTicketDetail{
		ID:              ticket.ID,
		TicketNo:        ticket.TicketNo,
		ShopID:          ticket.ShopID,
		Title:           ticket.Title,
		MerchantName:    ticket.MerchantName,
		Priority:        ticket.Priority,
		Status:          ticket.Status,
		Description:     ticket.Description,
		Attachments:     ticket.Attachments,
		AttachmentFiles: attachmentFiles,
		Timeline:        ticket.Timeline,
		PublicReplies:   ticket.PublicReplies,
		SLA:             ticket.SLA,
	})
}

func (a *app) handleMerchantTicketDraft(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.saveMerchantTicketDraft(id, user, strings.TrimSpace(payload.Title), strings.TrimSpace(payload.Description))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save draft", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleMerchantTicketMessage(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		Content     string   `json:"content"`
		Attachments []string `json:"attachments"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.Content) == "" && len(payload.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, "content or attachments is required", 40002)
		return
	}
	message, err := a.addMerchantTicketMessage(id, user, strings.TrimSpace(payload.Content), payload.Attachments)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to append message", 50001)
		return
	}
	files, err := a.loadMerchantTicketAttachmentFiles(message.Attachments, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load message attachments", 50001)
		return
	}
	message.AttachmentFiles = files
	writeSuccess(w, map[string]interface{}{"message": message})
}

func (a *app) handleMerchantTicketConfirm(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.confirmMerchantTicket(id, user, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleMerchantTicketReopen(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.reopenMerchantTicket(id, user, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleMerchantTicketUrge(w http.ResponseWriter, r *http.Request, id string, user *merchantUser) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	result, err := a.urgeMerchantTicket(id, user, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40003)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleTicketList(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	result, err := a.buildAdminTicketListResponse(adminTicketListFilter{
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		Priority: strings.TrimSpace(r.URL.Query().Get("priority")),
		Assignee: strings.TrimSpace(r.URL.Query().Get("assignee")),
		ShopID:   strings.TrimSpace(r.URL.Query().Get("shopId")),
		Keyword:  strings.TrimSpace(r.URL.Query().Get("keyword")),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load tickets", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleTicketStatistics(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	stats, err := a.getTicketStatistics(strings.TrimSpace(r.URL.Query().Get("shopId")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket statistics", 50001)
		return
	}
	writeSuccess(w, stats)
}

func (a *app) handleTicketSLA(w http.ResponseWriter, r *http.Request, _ *adminUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
		return
	}

	records, err := a.getTicketSLARecords(strings.TrimSpace(r.URL.Query().Get("shopId")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket sla", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": records})
}

func (a *app) handleTicketRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/tickets/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "ticket not found", 40404)
		return
	}

	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleTicketDetail(w, r, id)
	case r.Method == http.MethodPost && action == "accept":
		a.handleTicketAccept(w, r, id, user)
	case r.Method == http.MethodPost && action == "assign":
		a.handleTicketAssign(w, r, id, user)
	case r.Method == http.MethodPost && action == "reply":
		a.handleTicketReply(w, r, id, user)
	case r.Method == http.MethodPost && action == "status":
		a.handleTicketStatus(w, r, id, user)
	case r.Method == http.MethodPost && action == "close":
		a.handleTicketClose(w, r, id, user)
	case r.Method == http.MethodPost && action == "internal-note":
		a.handleTicketInternalNote(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleTicketDetail(w http.ResponseWriter, _ *http.Request, id string) {
	ticket, err := a.getTicket(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket", 50001)
		return
	}
	if ticket == nil {
		writeError(w, http.StatusNotFound, "ticket not found", 40404)
		return
	}
	attachmentFiles, err := a.loadAdminTicketAttachmentFiles(ticket.Attachments)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load ticket attachments", 50001)
		return
	}

	writeSuccess(w, ticketDetail{
		ID:                ticket.ID,
		TicketNo:          ticket.TicketNo,
		ShopID:            ticket.ShopID,
		Title:             ticket.Title,
		MerchantName:      ticket.MerchantName,
		Priority:          ticket.Priority,
		Status:            ticket.Status,
		AssigneeName:      ticket.AssigneeName,
		Description:       ticket.Description,
		Attachments:       ticket.Attachments,
		AttachmentFiles:   attachmentFiles,
		Timeline:          ticket.Timeline,
		SLA:               ticket.SLA,
		InternalNoteDraft: ticket.InternalNoteDraft,
		InternalNotes:     ticket.InternalNotes,
		PublicReplies:     ticket.PublicReplies,
		AssignLogs:        ticket.AssignLogs,
		StatusLogs:        ticket.StatusLogs,
	})
}

func (a *app) handleTicketAccept(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	result, err := a.acceptTicket(id, user.Name, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		if errors.Is(err, errInvalidTicketTransition) {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to accept ticket", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleTicketAssign(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		AssigneeName string `json:"assigneeName"`
		Reason       string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.AssigneeName) == "" {
		writeError(w, http.StatusBadRequest, "assigneeName is required", 40002)
		return
	}

	result, err := a.assignTicket(id, strings.TrimSpace(payload.AssigneeName), user.Name, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to assign ticket", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleTicketReply(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Content     string   `json:"content"`
		Attachments []string `json:"attachments"`
		IsPublic    *bool    `json:"isPublic"`
		MessageType string   `json:"messageType"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	content := strings.TrimSpace(payload.Content)
	if content == "" && len(payload.Attachments) == 0 {
		writeError(w, http.StatusBadRequest, "content or attachments is required", 40002)
		return
	}

	isPublic := true
	if payload.IsPublic != nil {
		isPublic = *payload.IsPublic
	}
	messageType := strings.TrimSpace(payload.MessageType)
	if messageType == "" {
		messageType = "agent_reply"
	}

	message, err := a.addTicketReply(id, content, payload.Attachments, isPublic, messageType, user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		if errors.Is(err, errInvalidTicketTransition) {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to reply ticket", 50001)
		return
	}
	files, err := a.loadAdminTicketAttachmentFiles(message.Attachments)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load message attachments", 50001)
		return
	}
	message.AttachmentFiles = files
	writeSuccess(w, map[string]interface{}{"message": message})
}

func (a *app) handleTicketStatus(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.Status) == "" {
		writeError(w, http.StatusBadRequest, "status is required", 40002)
		return
	}

	if err := a.updateTicketStatus(id, strings.TrimSpace(payload.Status), user.Name, strings.TrimSpace(payload.Reason)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		if errors.Is(err, errInvalidTicketTransition) {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update ticket", 50001)
		return
	}

	writeSuccess(w, map[string]string{"status": strings.TrimSpace(payload.Status)})
}

func (a *app) handleTicketClose(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	result, err := a.closeTicket(id, user.Name, strings.TrimSpace(payload.Reason))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		if errors.Is(err, errInvalidTicketTransition) {
			writeError(w, http.StatusBadRequest, err.Error(), 40003)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to close ticket", 50001)
		return
	}
	writeSuccess(w, result)
}

func (a *app) handleTicketInternalNote(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	content := strings.TrimSpace(payload.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, "content is required", 40002)
		return
	}

	note, err := a.addTicketInternalNote(id, content, user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "ticket not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to save note", 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"note": note,
	})
}

func (a *app) handleWorkflowList(w http.ResponseWriter, r *http.Request, user *adminUser) {
	switch r.Method {
	case http.MethodGet:
		result, err := a.buildAdminWorkflowListResponse(adminWorkflowListFilter{
			Keyword: strings.TrimSpace(r.URL.Query().Get("keyword")),
			Status:  strings.TrimSpace(r.URL.Query().Get("status")),
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load workflows", 50001)
			return
		}
		writeSuccess(w, result)
	case http.MethodPost:
		var payload struct {
			WorkflowCode  string `json:"workflowCode"`
			BizModule     string `json:"bizModule"`
			RequestType   string `json:"requestType"`
			WorkflowName  string `json:"workflowName"`
			Category      string `json:"category"`
			MatchPriority int    `json:"matchPriority"`
			APIKeyID      string `json:"apiKeyId"`
			ProviderCode  string `json:"providerCode"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40001)
			return
		}
		item, err := a.createWorkflow(strings.TrimSpace(payload.WorkflowCode), strings.TrimSpace(payload.BizModule), strings.TrimSpace(payload.RequestType), strings.TrimSpace(payload.WorkflowName), strings.TrimSpace(payload.Category), payload.MatchPriority, strings.TrimSpace(payload.APIKeyID), strings.TrimSpace(payload.ProviderCode))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), 40002)
			return
		}
		a.recordAdminAuditLog(r, user, "workflow.create", "workflow", item.ID, "创建工作流", auditDetailMap(
			"workflowCode", item.WorkflowCode,
			"workflowName", item.WorkflowName,
			"bizModule", item.BizModule,
			"requestType", item.RequestType,
			"apiKeyId", item.APIKeyID,
			"providerCode", item.ProviderCode,
		))
		writeSuccess(w, item)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", 40005)
	}
}

func (a *app) handleWorkflowRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/workflows/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "workflow not found", 40404)
		return
	}

	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleWorkflowDetail(w, r, id)
	case r.Method == http.MethodPatch && action == "":
		a.handleWorkflowUpdate(w, r, id, user)
	case r.Method == http.MethodDelete && action == "":
		a.handleWorkflowDelete(w, r, id, user)
	case r.Method == http.MethodGet && action == "versions":
		a.handleWorkflowVersions(w, r, id)
	case r.Method == http.MethodPost && action == "versions":
		a.handleWorkflowCreateVersion(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleWorkflowVersionRoutes(w http.ResponseWriter, r *http.Request, user *adminUser) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/admin/workflows/versions/")
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "workflow version not found", 40404)
		return
	}

	parts := strings.Split(trimmed, "/")
	id := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case r.Method == http.MethodGet && action == "":
		a.handleWorkflowVersionDetail(w, r, id)
	case r.Method == http.MethodPatch && action == "":
		a.handleWorkflowVersionUpdate(w, r, id, user)
	case r.Method == http.MethodDelete && action == "":
		a.handleWorkflowVersionDelete(w, r, id, user)
	case r.Method == http.MethodPost && action == "review":
		a.handleWorkflowReview(w, r, id, user)
	case r.Method == http.MethodPost && action == "test":
		a.handleWorkflowTest(w, r, id, user)
	case r.Method == http.MethodPost && action == "publish":
		a.handleWorkflowPublish(w, r, id, user)
	case r.Method == http.MethodPost && action == "rollback":
		a.handleWorkflowRollback(w, r, id, user)
	default:
		writeError(w, http.StatusNotFound, "route not found", 40404)
	}
}

func (a *app) handleWorkflowDetail(w http.ResponseWriter, _ *http.Request, id string) {
	detail, err := a.getWorkflowDetail(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow", 50001)
		return
	}
	if detail == nil {
		writeError(w, http.StatusNotFound, "workflow not found", 40404)
		return
	}
	writeSuccess(w, detail)
}

func (a *app) handleWorkflowVersions(w http.ResponseWriter, _ *http.Request, id string) {
	versions, err := a.listWorkflowVersions(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow versions", 50001)
		return
	}
	writeSuccess(w, map[string]interface{}{"rows": versions})
}

func (a *app) handleWorkflowUpdate(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	var payload struct {
		WorkflowCode  string `json:"workflowCode"`
		BizModule     string `json:"bizModule"`
		RequestType   string `json:"requestType"`
		WorkflowName  string `json:"workflowName"`
		Category      string `json:"category"`
		MatchPriority int    `json:"matchPriority"`
		APIKeyID      string `json:"apiKeyId"`
		ProviderCode  string `json:"providerCode"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateWorkflow(id, strings.TrimSpace(payload.WorkflowCode), strings.TrimSpace(payload.BizModule), strings.TrimSpace(payload.RequestType), strings.TrimSpace(payload.WorkflowName), strings.TrimSpace(payload.Category), payload.MatchPriority, strings.TrimSpace(payload.APIKeyID), strings.TrimSpace(payload.ProviderCode))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "workflow.update", "workflow", item.ID, "更新工作流基础配置", auditDetailMap(
		"workflowCode", item.WorkflowCode,
		"workflowName", item.WorkflowName,
		"bizModule", item.BizModule,
		"requestType", item.RequestType,
		"matchPriority", item.MatchPriority,
		"apiKeyId", item.APIKeyID,
		"providerCode", item.ProviderCode,
	))
	writeSuccess(w, item)
}

func (a *app) handleWorkflowDelete(w http.ResponseWriter, r *http.Request, id string, user *adminUser) {
	if err := a.deleteWorkflow(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "workflow.delete", "workflow", id, "删除工作流", nil)
	writeSuccess(w, map[string]any{"id": id, "deleted": true})
}

func (a *app) handleWorkflowCreateVersion(w http.ResponseWriter, r *http.Request, workflowID string, user *adminUser) {
	var payload struct {
		VersionNo      string `json:"versionNo"`
		DefinitionJSON string `json:"definitionJson"`
		ChangeLog      string `json:"changeLog"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.VersionNo) == "" {
		writeError(w, http.StatusBadRequest, "versionNo is required", 40002)
		return
	}

	version, err := a.createWorkflowVersion(workflowID, strings.TrimSpace(payload.VersionNo), strings.TrimSpace(payload.DefinitionJSON), strings.TrimSpace(payload.ChangeLog), user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create workflow version", 50001)
		return
	}
	a.recordAdminAuditLog(r, user, "workflow.version.create", "workflow", workflowID, "创建工作流版本草稿", auditDetailMap(
		"versionId", version.ID,
		"versionNo", version.VersionNo,
	))
	writeSuccess(w, version)
}

func (a *app) handleWorkflowVersionDetail(w http.ResponseWriter, _ *http.Request, versionID string) {
	item, err := a.getWorkflowVersionByID(versionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workflow version", 50001)
		return
	}
	if item == nil {
		writeError(w, http.StatusNotFound, "workflow version not found", 40404)
		return
	}
	writeSuccess(w, item)
}

func (a *app) handleWorkflowVersionUpdate(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	var payload struct {
		VersionNo      string `json:"versionNo"`
		DefinitionJSON string `json:"definitionJson"`
		ChangeLog      string `json:"changeLog"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	item, err := a.updateWorkflowVersion(versionID, strings.TrimSpace(payload.VersionNo), strings.TrimSpace(payload.DefinitionJSON), strings.TrimSpace(payload.ChangeLog), user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	target, targetErr := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if targetErr == nil {
		a.recordAdminAuditLog(r, user, "workflow.version.update", "workflow", target.WorkflowID, "更新工作流版本定义", auditDetailMap(
			"versionId", versionID,
			"versionNo", item.VersionNo,
			"status", item.Status,
		))
	}
	writeSuccess(w, item)
}

func (a *app) handleWorkflowVersionDelete(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	if err := a.deleteWorkflowVersion(versionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), 40002)
		return
	}
	a.recordAdminAuditLog(r, user, "workflow.version.delete", "workflow_version", versionID, "删除工作流版本", nil)
	writeSuccess(w, map[string]any{"id": versionID, "deleted": true})
}

func (a *app) handleWorkflowReview(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	var payload struct {
		ReviewStatus  string `json:"reviewStatus"`
		ReviewComment string `json:"reviewComment"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.ReviewStatus) == "" {
		writeError(w, http.StatusBadRequest, "reviewStatus is required", 40002)
		return
	}

	result, err := a.reviewWorkflowVersion(versionID, strings.TrimSpace(payload.ReviewStatus), strings.TrimSpace(payload.ReviewComment), user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to review workflow version", 50001)
		return
	}
	target, targetErr := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if targetErr == nil {
		a.recordAdminAuditLog(r, user, "workflow.version.review", "workflow", target.WorkflowID, "执行工作流版本审查", auditDetailMap(
			"versionId", versionID,
			"reviewStatus", payload.ReviewStatus,
			"reviewComment", payload.ReviewComment,
		))
	}
	writeSuccess(w, result)
}

func (a *app) handleWorkflowTest(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	var payload struct {
		TestType     string                 `json:"testType"`
		Summary      string                 `json:"summary"`
		Title        string                 `json:"title"`
		Prompt       string                 `json:"prompt"`
		BizID        string                 `json:"bizId"`
		ExpectedText string                 `json:"expectedText"`
		Input        map[string]interface{} `json:"input"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.TestType) == "" {
		payload.TestType = "全链路测试"
	}
	if strings.TrimSpace(payload.Summary) == "" {
		payload.Summary = "测试通过，允许继续发布流程。"
	}

	result, err := a.testWorkflowVersion(versionID, strings.TrimSpace(payload.TestType), strings.TrimSpace(payload.Summary), strings.TrimSpace(payload.Title), strings.TrimSpace(payload.Prompt), strings.TrimSpace(payload.BizID), strings.TrimSpace(payload.ExpectedText), payload.Input, user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to test workflow version", 50001)
		return
	}
	target, targetErr := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if targetErr == nil {
		a.recordAdminAuditLog(r, user, "workflow.version.test", "workflow", target.WorkflowID, "执行工作流版本测试", auditDetailMap(
			"versionId", versionID,
			"testStatus", result["testStatus"],
			"workflowRunId", result["workflowRunId"],
			"assertionStatus", result["assertionStatus"],
		))
	}
	writeSuccess(w, result)
}

func (a *app) handleWorkflowPublish(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	var payload struct {
		ChangeLog string `json:"changeLog"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}

	result, err := a.publishWorkflowVersion(versionID, strings.TrimSpace(payload.ChangeLog), user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to publish workflow version", 50001)
		return
	}
	target, targetErr := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if targetErr == nil {
		a.recordAdminAuditLog(r, user, "workflow.version.publish", "workflow", target.WorkflowID, "发布工作流版本", auditDetailMap(
			"versionId", versionID,
			"versionNo", result["versionNo"],
		))
	}
	writeSuccess(w, result)
}

func (a *app) handleWorkflowRollback(w http.ResponseWriter, r *http.Request, versionID string, user *adminUser) {
	var payload struct {
		TargetVersionID string `json:"targetVersionId"`
		Reason          string `json:"reason"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), 40001)
		return
	}
	if strings.TrimSpace(payload.TargetVersionID) == "" {
		writeError(w, http.StatusBadRequest, "targetVersionId is required", 40002)
		return
	}

	result, err := a.rollbackWorkflowVersion(versionID, strings.TrimSpace(payload.TargetVersionID), strings.TrimSpace(payload.Reason), user.Name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "workflow version not found", 40404)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to rollback workflow version", 50001)
		return
	}
	target, targetErr := a.getWorkflowVersionRuntimeTargetByID(versionID, true)
	if targetErr == nil {
		a.recordAdminAuditLog(r, user, "workflow.version.rollback", "workflow", target.WorkflowID, "回滚工作流版本", auditDetailMap(
			"versionId", versionID,
			"targetVersionId", payload.TargetVersionID,
			"reason", payload.Reason,
		))
	}
	writeSuccess(w, result)
}

func (a *app) withAuth(next func(http.ResponseWriter, *http.Request, *adminUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.authorize(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error(), 50008)
			return
		}
		next(w, r, user)
	}
}

func (a *app) withMerchantAuth(next func(http.ResponseWriter, *http.Request, *merchantUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.authorizeMerchant(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error(), 50008)
			return
		}
		next(w, r, user)
	}
}

// withPlanGuard 商户套餐生效性守卫（2026-09-16 套餐有效期闭环）：仅用于
// 「用户主动发起的 AI 生成类」路由，无生效套餐（40310）或套餐已到期（40311）
// 时拒绝。展示类、后台编排、采集服务器（withUploadKeyAuth）路由不得使用。
func (a *app) withPlanGuard(next func(http.ResponseWriter, *http.Request, *merchantUser)) http.HandlerFunc {
	return a.withMerchantAuth(func(w http.ResponseWriter, r *http.Request, user *merchantUser) {
		if err := a.ensureMerchantPlanActive(user); err != nil {
			writeError(w, err.Status, err.Message, err.Code)
			return
		}
		next(w, r, user)
	})
}

func (a *app) authorize(r *http.Request) (*adminUser, error) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token")) // SSE fallback
	}
	if token == "" {
		return nil, errors.New("missing token")
	}

	user, err := a.findUserByToken(token)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("token expired")
	}
	return user, nil
}

func (a *app) authorizeMerchant(r *http.Request) (*merchantUser, error) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("token")) // SSE fallback
	}
	if token == "" {
		return nil, errors.New("missing token")
	}

	user, err := a.findMerchantUserByToken(token)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("token expired")
	}
	return user, nil
}

func (a *app) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (a *app) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func writeSuccess(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, apiResponse{
		Code: successCode,
		Msg:  "ok",
		Data: data,
	})
}

// writeError 保持 4 参签名不变以兼容现有大量调用方。
// 5xx 响应会自动注入 traceId，便于前端透出给用户做反馈。
func writeError(w http.ResponseWriter, status int, msg string, code int) {
	writeErrorDetail(w, status, msg, code)
}

// writeErrorDetail 是方案 A 新增的协议层入口，调用方可选择性附加 field/rule/detail。
func writeErrorDetail(w http.ResponseWriter, status int, msg string, code int, opts ...errorOption) {
	payload := &apiErrorPayload{}
	for _, opt := range opts {
		if opt != nil {
			opt(payload)
		}
	}
	if code >= 50000 && payload.TraceID == "" {
		payload.TraceID = newTraceID()
	}
	writeJSON(w, status, apiResponse{
		Code: code,
		Msg:  msg,
		Data: payload,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload apiResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json failed: %v", err)
	}
}

func isPreviewableFile(item *fileAssetRecord) bool {
	ext := strings.ToLower(item.FileExt)
	if strings.HasPrefix(strings.ToLower(item.MimeType), "image/") {
		return true
	}
	switch ext {
	case ".pdf", ".txt", ".log", ".csv", ".md", ".json":
		return true
	default:
		return false
	}
}

func (a *app) serveStoredFile(w http.ResponseWriter, r *http.Request, item *fileAssetRecord, inline bool) {
	store := a.fileStore
	if item.StorageProvider == "local_fs" {
		store = &localFileStorage{}
	}
	object, err := store.OpenObject(r.Context(), item.StoragePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "file content missing", 40404)
		return
	}
	defer object.Reader.Close()

	contentType := item.MimeType
	if contentType == "" {
		contentType = object.ContentType
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=\"%s\"", disposition, sanitizeDownloadName(item.OriginalFileName)))
	if object.Size > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", object.Size))
	}
	if !object.LastModified.IsZero() {
		w.Header().Set("Last-Modified", object.LastModified.UTC().Format(http.TimeFormat))
	}
	if _, err := io.Copy(w, object.Reader); err != nil {
		log.Printf("stream file %s failed: %v", item.ID, err)
	}
}

func sanitizeDownloadName(name string) string {
	name = strings.ReplaceAll(name, "\"", "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	if strings.TrimSpace(name) == "" {
		return "download.bin"
	}
	return name
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	return r.RemoteAddr
}

func decodeJSON(r *http.Request, target interface{}) error {
	defer r.Body.Close()
	bodyBytes, readErr := io.ReadAll(r.Body)
	if readErr != nil {
		return fmt.Errorf("read body error: %w", readErr)
	}
	decoder := json.NewDecoder(bytes.NewReader(bodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("json decode error: %w (body=%q)", err, string(bodyBytes))
	}
	return nil
}

func bearerToken(header string) string {
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}

func randomToken(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

// envIntOr 读取正整数环境变量，缺失/非法/<=0 时回退默认值。
func envIntOr(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func sortedKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for item := range values {
		result = append(result, item)
	}
	sort.Strings(result)
	return result
}

func containsAny(fields ...string) bool {
	if len(fields) < 2 {
		return false
	}
	keyword := strings.ToLower(fields[len(fields)-1])
	for _, field := range fields[:len(fields)-1] {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}
