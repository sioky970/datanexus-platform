package main

import (
	"database/sql"
	"time"
)

type workflowVersionSeed struct {
	ID             string
	WorkflowID     string
	VersionNo      string
	Status         string
	DefinitionJSON string
	ChangeLog      string
	CreatedBy      string
	ReviewedBy     string
	PublishedBy    string
	PublishedAt    time.Time
	CreatedAt      time.Time
}

type workflowReviewSeed struct {
	ID                string
	WorkflowVersionID string
	ReviewerName      string
	ReviewStatus      string
	ReviewComment     string
	CreatedAt         time.Time
}

type workflowTestRunSeed struct {
	ID                string
	WorkflowVersionID string
	TestType          string
	TestStatus        string
	Summary           string
	OperatorName      string
	CreatedAt         time.Time
}

type aiModelConfigSeed struct {
	ID               string
	ProviderCode     string
	ModelName        string
	DisplayName      string
	InputUnitPrice   string
	OutputUnitPrice  string
	MaxContextTokens int
	SupportsStream   bool
	SupportsTools    bool
	IsActive         bool
}

type aiModelPresetSeed struct {
	ID                string
	PresetCode        string
	PresetName        string
	DefaultModelName  string
	Temperature       string
	MaxTokens         int
	TimeoutMS         int
	RetryLimit        int
	FallbackModelName string
	IsActive          bool
}

type aiQuotaRuleSeed struct {
	ID                string
	ScopeType         string
	ScopeID           string
	BizModule         string
	DailyRequestLimit int
	DailyTokenLimit   int
	MonthlyCostLimit  string
	IsActive          bool
}

type planDefinitionSeed struct {
	ID                    string
	PlanCode              string
	PlanName              string
	PlanLevel             string
	MonthlyRequestLimit   int
	MonthlyTokenLimit     int
	MonthlyCostLimit      string
	MaxShopCount          int
	AllowAdvancedWorkflow bool
	AllowPremiumModel     bool
	IsActive              bool
}

type merchantPlanSeed struct {
	ID         string
	MerchantID string
	PlanID     string
	Status     string
	StartedAt  time.Time
	ExpiredAt  *time.Time
	AutoRenew  bool
}

type merchantSeed struct {
	ID           string
	MerchantNo   string
	MerchantName string
	Status       string
	PlanType     string
	ContactName  string
	ContactPhone string
}

type merchantShopSeed struct {
	ID         string
	MerchantID string
	JDShopID   string
	ShopName   string
	ShopType   string
	Status     string
	BindStatus string
}

type aiBudgetRuleSeed struct {
	ID             string
	ScopeType      string
	ScopeID        string
	BudgetType     string
	BudgetAmount   string
	WarnThresholds []int
	IsActive       bool
}

type aiPresetAccessRuleSeed struct {
	ID          string
	SubjectType string
	SubjectCode string
	PresetCode  string
	Effect      string
}

type businessEntrySeed struct {
	ID                     string
	EntryCode              string
	RoutePath              string
	EntryName              string
	Description            string
	BizModule              string
	RequestType            string
	DefaultTitle           string
	BoundWorkflowID        string
	BoundWorkflowVersionID string
	Status                 string
	AllowUpload            bool
	SortNo                 int
}

func defaultUsers() []adminUser {
	return []adminUser{
		{
			ID:       "u-admin",
			Username: "admin",
			Password: "admin",
			Name:     "总管理员",
			Role:     "super_admin",
			Email:    "admin@datanexus.local",
			Phone:    "13800000000",
		},
		{
			ID:       "u-ai-engineer",
			Username: "ai_engineer",
			Password: "ai_engineer",
			Name:     "AI工程师",
			Role:     "ai_engineer",
			Email:    "ai-engineer@datanexus.local",
			Phone:    "13900000000",
		},
		{
			ID:       "u-finance",
			Username: "finance",
			Password: "finance",
			Name:     "财务",
			Role:     "finance",
			Email:    "finance@datanexus.local",
			Phone:    "13700000000",
		},
	}
}

func defaultMerchantUsers() []merchantUser {
	return []merchantUser{
		{
			ID:           "merchant-user-1",
			MerchantID:   "merchant-1",
			MerchantName: "京营家居旗舰店",
			Username:     "merchant_owner",
			Password:     "merchant_owner",
			DisplayName:  "京营家居店长",
			RoleCode:     "merchant_owner",
			Email:        "owner@merchant.local",
			Phone:        "13600000001",
			Status:       "active",
		},
		{
			ID:           "merchant-user-2",
			MerchantID:   "merchant-2",
			MerchantName: "优选美妆",
			Username:     "merchant_owner_b",
			Password:     "merchant_owner_b",
			DisplayName:  "优选美妆店长",
			RoleCode:     "merchant_owner",
			Email:        "owner-b@merchant.local",
			Phone:        "13600000003",
			Status:       "active",
		},
	}
}

func defaultMerchants() []merchantSeed {
	return []merchantSeed{
		{
			ID:           "merchant-1",
			MerchantNo:   "M-JINGYING001",
			MerchantName: "京营家居旗舰店",
			Status:       "active",
			PlanType:     "pro",
			ContactName:  "京营家居店长",
			ContactPhone: "13600000001",
		},
		{
			ID:           "merchant-2",
			MerchantNo:   "M-MEIZHUANG001",
			MerchantName: "优选美妆",
			Status:       "active",
			PlanType:     "basic",
			ContactName:  "优选美妆店长",
			ContactPhone: "13600000003",
		},
	}
}

func defaultMerchantShops() []merchantShopSeed {
	return []merchantShopSeed{
		{
			ID:         "shop-demo-001",
			MerchantID: "merchant-1",
			JDShopID:   "jd-shop-10001",
			ShopName:   "京营家居旗舰店",
			ShopType:   "flagship",
			Status:     "active",
			BindStatus: "bound",
		},
		{
			ID:         "shop-demo-002",
			MerchantID: "merchant-1",
			JDShopID:   "jd-shop-10002",
			ShopName:   "京营家居自营店",
			ShopType:   "self_operated",
			Status:     "active",
			BindStatus: "bound",
		},
		{
			ID:         "shop-demo-003",
			MerchantID: "merchant-2",
			JDShopID:   "jd-shop-20001",
			ShopName:   "优选美妆旗舰店",
			ShopType:   "flagship",
			Status:     "active",
			BindStatus: "bound",
		},
	}
}

func defaultTickets() []ticketRecord {
	return []ticketRecord{
		{
			ID:           "ticket-1",
			TicketNo:     "TK20260613001",
			ShopID:       "shop-demo-001",
			Title:        "京东登录态失效导致采集失败",
			MerchantName: "京营家居旗舰店",
			Priority:     "高",
			Status:       "处理中",
			AssigneeName: "客服专员-李敏",
			Description:  "采集任务运行到登录校验后自动退出，用户反馈从昨日开始所有京东店铺都无法拉取订单与商品数据，影响日报生成。",
			Attachments:  []string{"登录失败截图.png", "采集异常录像.mp4", "本地错误日志.txt"},
			Timeline: []ticketTimelineItem{
				{Label: "09:12", Content: "用户提交工单并上传截图，系统自动判定为高优先级。"},
				{Label: "09:18", Content: "客服主管接单并分派给京东采集排障专员。"},
				{Label: "09:36", Content: "客服专员联系用户确认是否近期更换登录环境。"},
				{Label: "10:05", Content: "初步判断为登录态失效，建议用户重新授权并补充桌面端版本号。"},
			},
			SLA: ticketSLA{
				FirstResponse:       "30 分钟",
				FirstResponseRemain: "已达标",
				ResolveDeadline:     "4 小时",
				CurrentRisk:         "距超时剩余 1 小时 15 分钟",
			},
			InternalNoteDraft: "建议先校验登录态与桌面端版本，再决定是否升级到 sidecar 排障。",
			InternalNotes: []ticketInternalNote{
				{
					ID:        "note-1",
					Content:   "优先检查京东登录态和最近桌面端版本变更。",
					CreatedAt: "2026-06-13 10:08",
					Author:    "客服主管-赵楠",
				},
			},
		},
		{
			ID:           "ticket-2",
			TicketNo:     "TK20260613007",
			ShopID:       "shop-demo-003",
			Title:        "AI 报告生成速度慢，超 10 分钟",
			MerchantName: "优选美妆",
			Priority:     "中",
			Status:       "处理中",
			AssigneeName: "客服专员-李敏",
			Description:  "用户反馈在高峰时段生成经营分析报告耗时过长，影响每日复盘节奏。",
			Attachments:  []string{"任务耗时统计.xlsx"},
			Timeline: []ticketTimelineItem{
				{Label: "11:10", Content: "客服接单并定位到高峰时段模型请求堆积。"},
				{Label: "11:25", Content: "建议先查看工作流执行日志与成本侧限流情况。"},
			},
			SLA: ticketSLA{
				FirstResponse:       "30 分钟",
				FirstResponseRemain: "已达标",
				ResolveDeadline:     "8 小时",
				CurrentRisk:         "整体可控，建议优先检查工作流重试次数。",
			},
			InternalNoteDraft: "先检查 AI 中转耗时与工作流节点重试。",
		},
		{
			ID:           "ticket-3",
			TicketNo:     "TK20260612018",
			ShopID:       "",
			Title:        "套餐额度扣减异常，需要核对日志",
			MerchantName: "测试商户",
			Priority:     "高",
			Status:       "待用户补充",
			AssigneeName: "客服专员-王辰",
			Description:  "用户怀疑昨日 AI 请求失败后仍被扣减额度，要求核对账单与请求日志。",
			Attachments:  []string{"账单截图.png"},
			Timeline: []ticketTimelineItem{
				{Label: "14:20", Content: "客服已要求用户补充具体请求时间段与截图。"},
			},
			SLA: ticketSLA{
				FirstResponse:       "30 分钟",
				FirstResponseRemain: "已达标",
				ResolveDeadline:     "24 小时",
				CurrentRisk:         "等待用户补充，建议 24 小时内自动提醒。",
			},
			InternalNoteDraft: "待补充具体请求时间与模型名称。",
		},
		{
			ID:           "ticket-4",
			TicketNo:     "TK20260612025",
			ShopID:       "",
			Title:        "工作流执行失败导致报表缺失",
			MerchantName: "京选食品",
			Priority:     "高",
			Status:       "待受理",
			AssigneeName: "未分派",
			Description:  "报表汇总链路连续失败，导致周报数据未按时生成。",
			Attachments:  []string{"失败节点截图.png"},
			Timeline: []ticketTimelineItem{
				{Label: "08:42", Content: "系统自动创建工单，来源为工作流失败告警。"},
			},
			SLA: ticketSLA{
				FirstResponse:       "30 分钟",
				FirstResponseRemain: "剩余 12 分钟",
				ResolveDeadline:     "4 小时",
				CurrentRisk:         "首响即将超时，建议客服主管立即受理。",
			},
			InternalNoteDraft: "先检查最近发布版本和失败节点日志。",
		},
	}
}

func defaultWorkflows() []workflowRecord {
	return []workflowRecord{
		{ID: "wf-1", WorkflowCode: "shop-analysis-default", BizModule: "shop_analysis", RequestType: "fixed_shop_analysis", WorkflowName: "京东商品分析链路", Category: "分析", Version: "v1.8.2", Runtime: "2 分钟前", Status: "已发布", MatchPriority: 100},
		{ID: "wf-2", WorkflowCode: "comment-insight-default", BizModule: "comment_insight", RequestType: "fixed_comment_insight", WorkflowName: "评论洞察链路", Category: "客服", Version: "v2.0.0-rc1", Runtime: "6 分钟前", Status: "测试中", MatchPriority: 100},
		{ID: "wf-3", WorkflowCode: "report-analysis-default", BizModule: "report_analysis", RequestType: "fixed_report_analysis", WorkflowName: "报表汇总链路", Category: "报表", Version: "v1.4.1", Runtime: "15 分钟前", Status: "失败告警", MatchPriority: 200},
		{ID: "wf-4", WorkflowCode: "industry-electronics-qa", BizModule: "industry_custom", RequestType: "electronics_qa", WorkflowName: "行业节点-家电问答", Category: "行业节点", Version: "v0.9.7", Runtime: "32 分钟前", Status: "待发布", MatchPriority: 50},
		{ID: "wf-5", WorkflowCode: "ad-analysis-default", BizModule: "ad_analysis", RequestType: "fixed_ad_analysis", WorkflowName: "广告分析链路", Category: "广告", Version: "v1.0.0", Runtime: "刚创建", Status: "已发布", MatchPriority: 200},
	}
}

func defaultDashboard() dashboardOverview {
	return dashboardOverview{
		MetricCards: []dashboardMetricCard{
			{Title: "活跃商户数", Value: "1,286", Hint: "含 824 个京东店铺，较昨日 +4.8%", Percent: 76, Color: "#165DFF"},
			{Title: "今日工单量", Value: "342", Hint: "待受理 26，SLA 超时 8", Percent: 58, Color: "#FF7D00"},
			{Title: "今日 AI 请求", Value: "83,420", Hint: "Token 1,240 万，异常请求 17", Percent: 84, Color: "#00B42A"},
			{Title: "工作流健康度", Value: "96.4%", Hint: "失败率 1.8%，重试成功率 87%", Percent: 96, Color: "#722ED1"},
		},
		TodoRows: []dashboardTodo{
			{Name: "待受理工单 26 条，重点商户 4 条需要优先接入", Owner: "客服主管", Priority: "高", Action: "进入工单中心"},
			{Name: "工作流“京东商品分析链路”待审查版本 2 个", Owner: "Agent技术部", Priority: "高", Action: "进入工作流中心"},
			{Name: "AI 成本异常商户 3 家，本日消耗接近套餐阈值", Owner: "财务运营", Priority: "中", Action: "进入计费中心"},
			{Name: "上传文件解析失败 9 个，涉及知识库批量入库", Owner: "数据运营", Priority: "中", Action: "进入数据治理"},
		},
		Risks: []riskItem{
			{Title: "高成本请求异常", Content: "商品评论洞察工作流在 10:00-11:00 出现单次请求成本激增。", Type: "warning"},
			{Title: "工单首响超时", Content: "售后登录问题工单平均首响时间超过 SLA 目标 18 分钟。", Type: "error"},
			{Title: "文件解析失败", Content: "2 份大文件因字段映射失败未完成精简入库，需要人工复核。", Type: "info"},
		},
		QuickEntries: []quickEntry{
			{Title: "客服角色首页", Content: "突出待受理工单、待回复工单、SLA 超时工单。"},
			{Title: "Agent 技术部首页", Content: "突出待审工作流、测试结果、发布记录、失败节点。"},
			{Title: "财务运营首页", Content: "突出 Token、成本、收入、利润和超额商户。"},
			{Title: "运营管理员首页", Content: "突出商户增长、套餐分布、活跃度和平台告警。"},
		},
		Trends: []trendItem{
			{Title: "AI 请求趋势", Value: "周同比 +12%", Percent: 72, Hint: "京东问答分析链路是主要增长来源。"},
			{Title: "成本趋势", Value: "日环比 +6%", Percent: 61, Hint: "增长主要来自高级模型调用占比提升。"},
			{Title: "工单处理效率", Value: "平均 2.4 小时", Percent: 83, Hint: "客服主管可继续缩短待用户补充停留时长。"},
		},
		Principles: []string{
			"导航按运营、客服、Agent 技术治理、数据治理、财务治理五条主线组织。",
			"高频页面采用“指标卡 + 筛选 + 列表/详情”的稳定结构。",
			"详情页以左主右辅布局呈现，右侧固定放置状态流转和关键操作。",
			"发布、回滚、关闭、删除等高风险操作必须保留二次确认与审计提示。",
		},
	}
}

func defaultWorkflowVersions() []workflowVersionSeed {
	baseTime := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	return []workflowVersionSeed{
		{
			ID:             "wfv-1",
			WorkflowID:     "wf-1",
			VersionNo:      "v1.8.2",
			Status:         "published",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"load_shop_data","type":"load_shop_data"},{"code":"llm_summary","type":"llm_summary"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "优化京东商品分析提示词，压缩无效上下文。",
			CreatedBy:      "Agent技术部-周策",
			ReviewedBy:     "Agent技术部-林复核",
			PublishedBy:    "Agent技术部-周策",
			PublishedAt:    baseTime.Add(4 * time.Hour),
			CreatedAt:      baseTime,
		},
		{
			ID:             "wfv-2",
			WorkflowID:     "wf-1",
			VersionNo:      "v1.9.0-rc1",
			Status:         "approved",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"load_shop_data","type":"load_shop_data"},{"code":"validate_output","type":"validate_output"},{"code":"llm_summary","type":"llm_summary"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "新增输出校验节点，准备进入联调测试。",
			CreatedBy:      "Agent技术部-周策",
			ReviewedBy:     "Agent技术部-林复核",
			PublishedBy:    "",
			CreatedAt:      baseTime.Add(12 * time.Hour),
		},
		{
			ID:             "wfv-3",
			WorkflowID:     "wf-2",
			VersionNo:      "v2.0.0-rc1",
			Status:         "testing",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"load_ticket_context","type":"load_ticket_context"},{"code":"llm_reasoning","type":"llm_reasoning"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "评论洞察链路切换新版推理模型，正在回归测试。",
			CreatedBy:      "Agent技术部-徐测",
			ReviewedBy:     "Agent技术部-林复核",
			PublishedBy:    "",
			CreatedAt:      baseTime.Add(16 * time.Hour),
		},
		{
			ID:             "wfv-4",
			WorkflowID:     "wf-3",
			VersionNo:      "v1.4.1",
			Status:         "published",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"load_report_history","type":"load_report_history"},{"code":"generate_chart_payload","type":"generate_chart_payload"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "报表汇总链路稳定版本。",
			CreatedBy:      "Agent技术部-陈流",
			ReviewedBy:     "Agent技术部-林复核",
			PublishedBy:    "Agent技术部-陈流",
			PublishedAt:    baseTime.Add(6 * time.Hour),
			CreatedAt:      baseTime.Add(2 * time.Hour),
		},
		{
			ID:             "wfv-5",
			WorkflowID:     "wf-4",
			VersionNo:      "v0.9.7",
			Status:         "draft",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"electronics_competitor_compare","type":"industry_custom"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "家电行业节点初版草稿，待提交审查。",
			CreatedBy:      "Agent技术部-沈案",
			ReviewedBy:     "",
			PublishedBy:    "",
			CreatedAt:      baseTime.Add(18 * time.Hour),
		},
		{
			ID:             "wfv-6",
			WorkflowID:     "wf-5",
			VersionNo:      "v1.0.0",
			Status:         "published",
			DefinitionJSON: `{"nodes":[{"code":"start","type":"start"},{"code":"load_context","type":"load_context"},{"code":"generate_chart_payload","type":"generate_chart_payload"},{"code":"format_markdown","type":"format_markdown"},{"code":"end","type":"end"}]}`,
			ChangeLog:      "广告分析固定入口默认工作流。",
			CreatedBy:      "Agent技术部-陈流",
			ReviewedBy:     "Agent技术部-林复核",
			PublishedBy:    "Agent技术部-陈流",
			PublishedAt:    baseTime.Add(8 * time.Hour),
			CreatedAt:      baseTime.Add(3 * time.Hour),
		},
	}
}

func defaultAIModelConfigs() []aiModelConfigSeed {
	return []aiModelConfigSeed{
		// ===== DeepSeek =====
		{
			ID:               "ai-model-deepseek-v4-pro",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-v4-pro",
			DisplayName:      "DeepSeek V4 Pro",
			InputUnitPrice:   "0.00000055",
			OutputUnitPrice:  "0.00000219",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-deepseek-v4-flash",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-v4-flash",
			DisplayName:      "DeepSeek V4 Flash",
			InputUnitPrice:   "0.00000027",
			OutputUnitPrice:  "0.0000011",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-deepseek-chat",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-chat",
			DisplayName:      "DeepSeek Chat (V1 默认)",
			InputUnitPrice:   "0.000001",
			OutputUnitPrice:  "0.000002",
			MaxContextTokens: 64000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-reasoner",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-reasoner",
			DisplayName:      "DeepSeek Reasoner (R1 推理)",
			InputUnitPrice:   "0.000004",
			OutputUnitPrice:  "0.000016",
			MaxContextTokens: 64000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-v2-chat",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-chat-v2",
			DisplayName:      "DeepSeek Chat V2 (MoE 236B)",
			InputUnitPrice:   "0.000001",
			OutputUnitPrice:  "0.000002",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-v2-lite-chat",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-chat-v2-lite",
			DisplayName:      "DeepSeek Chat V2 Lite (MoE 16B)",
			InputUnitPrice:   "0.0000001",
			OutputUnitPrice:  "0.0000002",
			MaxContextTokens: 32000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-coder",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-coder",
			DisplayName:      "DeepSeek Coder (代码模型)",
			InputUnitPrice:   "0.000001",
			OutputUnitPrice:  "0.000002",
			MaxContextTokens: 64000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-v3",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-v3",
			DisplayName:      "DeepSeek V3 (MoE 671B)",
			InputUnitPrice:   "0.00000027",
			OutputUnitPrice:  "0.0000011",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-v3-chat",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-v3-chat",
			DisplayName:      "DeepSeek V3 Chat (对话默认)",
			InputUnitPrice:   "0.00000027",
			OutputUnitPrice:  "0.0000011",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         false,
		},
		{
			ID:               "ai-model-deepseek-v3-reasoner",
			ProviderCode:     "deepseek",
			ModelName:        "deepseek-v3-reasoner",
			DisplayName:      "DeepSeek V3 Reasoner (推理增强)",
			InputUnitPrice:   "0.00000055",
			OutputUnitPrice:  "0.00000219",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         false,
		},
		// ===== OpenAI =====
		{
			ID:               "ai-model-gpt-4o-mini",
			ProviderCode:     "openai",
			ModelName:        "gpt-4o-mini",
			DisplayName:      "OpenAI GPT-4o mini (轻量)",
			InputUnitPrice:   "0.000150",
			OutputUnitPrice:  "0.000600",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-gpt-4o",
			ProviderCode:     "openai",
			ModelName:        "gpt-4o",
			DisplayName:      "OpenAI GPT-4o",
			InputUnitPrice:   "0.002500",
			OutputUnitPrice:  "0.010000",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-gpt-4-turbo",
			ProviderCode:     "openai",
			ModelName:        "gpt-4-turbo",
			DisplayName:      "OpenAI GPT-4 Turbo",
			InputUnitPrice:   "0.010000",
			OutputUnitPrice:  "0.030000",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-o1-mini",
			ProviderCode:     "openai",
			ModelName:        "o1-mini",
			DisplayName:      "OpenAI o1-mini (推理)",
			InputUnitPrice:   "0.003000",
			OutputUnitPrice:  "0.012000",
			MaxContextTokens: 128000,
			SupportsStream:   false,
			SupportsTools:    false,
			IsActive:         true,
		},
		{
			ID:               "ai-model-o3-mini",
			ProviderCode:     "openai",
			ModelName:        "o3-mini",
			DisplayName:      "OpenAI o3-mini (推理)",
			InputUnitPrice:   "0.001100",
			OutputUnitPrice:  "0.004400",
			MaxContextTokens: 200000,
			SupportsStream:   false,
			SupportsTools:    false,
			IsActive:         true,
		},
		// ===== Anthropic Claude =====
		{
			ID:               "ai-model-claude-3-5-haiku",
			ProviderCode:     "anthropic",
			ModelName:        "claude-3-5-haiku-latest",
			DisplayName:      "Anthropic Claude 3.5 Haiku",
			InputUnitPrice:   "0.000800",
			OutputUnitPrice:  "0.004000",
			MaxContextTokens: 200000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-claude-3-5-sonnet",
			ProviderCode:     "anthropic",
			ModelName:        "claude-3-5-sonnet-latest",
			DisplayName:      "Anthropic Claude 3.5 Sonnet",
			InputUnitPrice:   "0.003000",
			OutputUnitPrice:  "0.015000",
			MaxContextTokens: 200000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-claude-3-opus",
			ProviderCode:     "anthropic",
			ModelName:        "claude-3-opus-latest",
			DisplayName:      "Anthropic Claude 3 Opus",
			InputUnitPrice:   "0.015000",
			OutputUnitPrice:  "0.075000",
			MaxContextTokens: 200000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		// ===== SiliconFlow =====
		{
			ID:               "ai-model-siliconflow-qwen-72b",
			ProviderCode:     "siliconflow",
			ModelName:        "Qwen/Qwen2.5-72B-Instruct",
			DisplayName:      "SiliconFlow Qwen 2.5 72B",
			InputUnitPrice:   "0.000700",
			OutputUnitPrice:  "0.000700",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         true,
		},
		{
			ID:               "ai-model-siliconflow-deepseek-v3",
			ProviderCode:     "siliconflow",
			ModelName:        "deepseek-ai/DeepSeek-V3",
			DisplayName:      "SiliconFlow DeepSeek V3",
			InputUnitPrice:   "0.000700",
			OutputUnitPrice:  "0.000700",
			MaxContextTokens: 64000,
			SupportsStream:   true,
			SupportsTools:    false,
			IsActive:         true,
		},
		// ===== Moonshot Kimi =====
		{
			ID:               "ai-model-moonshot-v1-8k",
			ProviderCode:     "moonshot",
			ModelName:        "moonshot-v1-8k",
			DisplayName:      "Moonshot Kimi v1 (8k)",
			InputUnitPrice:   "0.000012",
			OutputUnitPrice:  "0.000012",
			MaxContextTokens: 8000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-moonshot-v1-32k",
			ProviderCode:     "moonshot",
			ModelName:        "moonshot-v1-32k",
			DisplayName:      "Moonshot Kimi v1 (32k)",
			InputUnitPrice:   "0.000024",
			OutputUnitPrice:  "0.000024",
			MaxContextTokens: 32000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-moonshot-v1-128k",
			ProviderCode:     "moonshot",
			ModelName:        "moonshot-v1-128k",
			DisplayName:      "Moonshot Kimi v1 (128k)",
			InputUnitPrice:   "0.000060",
			OutputUnitPrice:  "0.000060",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		// ===== 智谱 GLM =====
		{
			ID:               "ai-model-glm-4-flash",
			ProviderCode:     "zhipu",
			ModelName:        "glm-4-flash",
			DisplayName:      "智谱 GLM-4 Flash",
			InputUnitPrice:   "0.0000001",
			OutputUnitPrice:  "0.0000001",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-glm-4-plus",
			ProviderCode:     "zhipu",
			ModelName:        "glm-4-plus",
			DisplayName:      "智谱 GLM-4 Plus",
			InputUnitPrice:   "0.000050",
			OutputUnitPrice:  "0.000050",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		// ===== 阿里通义千问 =====
		{
			ID:               "ai-model-qwen-turbo",
			ProviderCode:     "qwen",
			ModelName:        "qwen-turbo",
			DisplayName:      "通义千问 Turbo",
			InputUnitPrice:   "0.000003",
			OutputUnitPrice:  "0.000003",
			MaxContextTokens: 128000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-qwen-max",
			ProviderCode:     "qwen",
			ModelName:        "qwen-max",
			DisplayName:      "通义千问 Max",
			InputUnitPrice:   "0.000040",
			OutputUnitPrice:  "0.000120",
			MaxContextTokens: 32000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		// ===== 字节豆包 =====
		{
			ID:               "ai-model-doubao-lite-32k",
			ProviderCode:     "doubao",
			ModelName:        "doubao-lite-32k",
			DisplayName:      "豆包 Lite 32k",
			InputUnitPrice:   "0.0000003",
			OutputUnitPrice:  "0.0000006",
			MaxContextTokens: 32000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
		{
			ID:               "ai-model-doubao-pro-32k",
			ProviderCode:     "doubao",
			ModelName:        "doubao-pro-32k",
			DisplayName:      "豆包 Pro 32k",
			InputUnitPrice:   "0.0000008",
			OutputUnitPrice:  "0.000002",
			MaxContextTokens: 32000,
			SupportsStream:   true,
			SupportsTools:    true,
			IsActive:         true,
		},
	}
}

func defaultAIModelPresets() []aiModelPresetSeed {
	return []aiModelPresetSeed{
		{
			ID:                "ai-preset-1",
			PresetCode:        "chat_fast",
			PresetName:        "聊天快速模式",
			DefaultModelName:  "deepseek-v4-flash",
			Temperature:       "0.30",
			MaxTokens:         1200,
			TimeoutMS:         45000,
			RetryLimit:        1,
			FallbackModelName: "gpt-4o-mini",
			IsActive:          true,
		},
		{
			ID:                "ai-preset-2",
			PresetCode:        "report_standard",
			PresetName:        "报告标准模式",
			DefaultModelName:  "deepseek-v4-pro",
			Temperature:       "0.20",
			MaxTokens:         8000,
			TimeoutMS:         180000,
			RetryLimit:        1,
			FallbackModelName: "Qwen/Qwen2.5-72B-Instruct",
			IsActive:          true,
		},
		{
			ID:                "ai-preset-3",
			PresetCode:        "workflow_reasoning",
			PresetName:        "工作流推理模式",
			DefaultModelName:  "deepseek-v4-pro",
			Temperature:       "0.10",
			MaxTokens:         3200,
			TimeoutMS:         120000,
			RetryLimit:        1,
			FallbackModelName: "deepseek-v4-flash",
			IsActive:          true,
		},
	}
}

func defaultAIQuotaRules() []aiQuotaRuleSeed {
	return []aiQuotaRuleSeed{
		{
			ID:                "ai-quota-1",
			ScopeType:         "global",
			ScopeID:           "*",
			BizModule:         "",
			DailyRequestLimit: 1000,
			DailyTokenLimit:   1000000,
			MonthlyCostLimit:  "10000.000000",
			IsActive:          true,
		},
		{
			ID:                "ai-quota-2",
			ScopeType:         "merchant",
			ScopeID:           "merchant-1",
			BizModule:         "",
			DailyRequestLimit: 300,
			DailyTokenLimit:   300000,
			MonthlyCostLimit:  "2000.000000",
			IsActive:          true,
		},
	}
}

func defaultPlanDefinitions() []planDefinitionSeed {
	return []planDefinitionSeed{
		{
			ID:                    "plan-pro",
			PlanCode:              "pro",
			PlanName:              "Pro版",
			PlanLevel:             "pro",
			MonthlyRequestLimit:   3000,
			MonthlyTokenLimit:     3000000,
			MonthlyCostLimit:      "300.000000",
			MaxShopCount:          1,
			AllowAdvancedWorkflow: false,
			AllowPremiumModel:     false,
			IsActive:              true,
		},
		{
			ID:                    "plan-max",
			PlanCode:              "max",
			PlanName:              "Max版",
			PlanLevel:             "max",
			MonthlyRequestLimit:   12000,
			MonthlyTokenLimit:     12000000,
			MonthlyCostLimit:      "1200.000000",
			MaxShopCount:          3,
			AllowAdvancedWorkflow: true,
			AllowPremiumModel:     false,
			IsActive:              true,
		},
		{
			ID:                    "plan-ultra",
			PlanCode:              "ultra",
			PlanName:              "Ultra版",
			PlanLevel:             "ultra",
			MonthlyRequestLimit:   100000,
			MonthlyTokenLimit:     100000000,
			MonthlyCostLimit:      "15000.000000",
			MaxShopCount:          20,
			AllowAdvancedWorkflow: true,
			AllowPremiumModel:     true,
			IsActive:              true,
		},
	}
}

func defaultMerchantPlans() []merchantPlanSeed {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)
	return []merchantPlanSeed{
		{
			ID:         "merchant-plan-seed-1",
			MerchantID: "merchant-1",
			PlanID:     "plan-max",
			Status:     "active",
			StartedAt:  start,
			ExpiredAt:  &end,
			AutoRenew:  true,
		},
		{
			ID:         "merchant-plan-seed-2",
			MerchantID: "merchant-2",
			PlanID:     "plan-pro",
			Status:     "active",
			StartedAt:  start,
			ExpiredAt:  &end,
			AutoRenew:  false,
		},
	}
}

func defaultAIBudgetRules() []aiBudgetRuleSeed {
	return []aiBudgetRuleSeed{
		{
			ID:             "ai-budget-1",
			ScopeType:      "global",
			ScopeID:        "*",
			BudgetType:     "monthly_cost",
			BudgetAmount:   "30000.000000",
			WarnThresholds: []int{50, 80, 100},
			IsActive:       true,
		},
		{
			ID:             "ai-budget-2",
			ScopeType:      "merchant",
			ScopeID:        "merchant-1",
			BudgetType:     "monthly_cost",
			BudgetAmount:   "1500.000000",
			WarnThresholds: []int{50, 80, 100},
			IsActive:       true,
		},
	}
}

func defaultBusinessEntries() []businessEntrySeed {
	return []businessEntrySeed{
		{
			ID:              "entry-1",
			EntryCode:       "report-analysis",
			RoutePath:       "report",
			EntryName:       "报表分析",
			Description:     "商家上传报表数据后，平台自动匹配报表分析工作流并返回结果。",
			BizModule:       "report_analysis",
			RequestType:     "fixed_report_analysis",
			DefaultTitle:    "报表分析任务",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     true,
			SortNo:          100,
		},
		{
			ID:              "entry-2",
			EntryCode:       "ad-analysis",
			RoutePath:       "ad",
			EntryName:       "广告分析",
			Description:     "商家上传广告数据后，平台自动匹配广告分析工作流并返回结果。",
			BizModule:       "ad_analysis",
			RequestType:     "fixed_ad_analysis",
			DefaultTitle:    "广告分析任务",
			BoundWorkflowID: "wf-5",
			Status:          "enabled",
			AllowUpload:     true,
			SortNo:          200,
		},
		// ---- 8 维度分析入口（复用 report-analysis 工作流 wf-3）----
		{
			ID:              "entry-overall",
			EntryCode:       "overall-analysis",
			RoutePath:       "overall",
			EntryName:       "总体分析",
			Description:     "店铺经营全局概览：销售额、流量、转化、商品、口碑等多维度综合诊断。",
			BizModule:       "report_analysis",
			RequestType:     "overall_analysis",
			DefaultTitle:    "总体分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          300,
		},
		{
			ID:              "entry-product",
			EntryCode:       "product-analysis",
			RoutePath:       "product",
			EntryName:       "商品分析",
			Description:     "商品结构、爆款与滞销品、SKU 贡献度、价格带分布等商品维度深度分析。",
			BizModule:       "report_analysis",
			RequestType:     "product_analysis",
			DefaultTitle:    "商品分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          310,
		},
		{
			ID:              "entry-traffic",
			EntryCode:       "traffic-analysis",
			RoutePath:       "traffic",
			EntryName:       "流量分析",
			Description:     "流量渠道结构、来源质量、搜索漏斗、推荐与外部引流等流量维度分析。",
			BizModule:       "report_analysis",
			RequestType:     "traffic_analysis",
			DefaultTitle:    "流量分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          320,
		},
		{
			ID:              "entry-keyword",
			EntryCode:       "keyword-analysis",
			RoutePath:       "keyword",
			EntryName:       "关键词分析",
			Description:     "搜索关键词排名、曝光、点击、转化效率及投放建议等关键词维度分析。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_analysis",
			DefaultTitle:    "关键词分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          330,
		},
		{
			// 「行业数据」分组下的关键词分析页（用户端 ?page=industry-keyword-analysis）：
			// 以商家后台采集的「行业热搜词榜」为唯一分析底料，
			// 由 workflow_runtime 按 entryCode 注入【行业热搜词榜】事实文本。
			ID:              "entry-industry-keyword",
			EntryCode:       "industry-keyword-analysis",
			RoutePath:       "industry-keyword",
			EntryName:       "关键词分析",
			Description:     "基于采集的店铺数据·行业热搜词榜，做热度分层、点击承接效率诊断与机会词分级及投放建议。",
			BizModule:       "report_analysis",
			RequestType:     "industry_keyword_analysis",
			DefaultTitle:    "行业关键词分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          335,
		},
		{
			ID:              "entry-planning",
			EntryCode:       "operation-planning",
			RoutePath:       "planning",
			EntryName:       "未来运营规划",
			Description:     "基于当前经营数据生成未来运营行动计划，包含商品调整、广告优化、活动参与等。",
			BizModule:       "report_analysis",
			RequestType:     "operation_planning",
			DefaultTitle:    "未来运营规划",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          340,
		},
		{
			ID:              "entry-daily",
			EntryCode:       "daily-summary",
			RoutePath:       "daily",
			EntryName:       "日报总结",
			Description:     "当日经营数据汇总与 AI 诊断，快速识别当日异常与机会。",
			BizModule:       "report_analysis",
			RequestType:     "daily_summary",
			DefaultTitle:    "日报总结",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          350,
		},
		{
			ID:              "entry-weekly",
			EntryCode:       "weekly-summary",
			RoutePath:       "weekly",
			EntryName:       "周报总结",
			Description:     "本周经营数据趋势分析与环比诊断，输出本周重点问题与下周建议。",
			BizModule:       "report_analysis",
			RequestType:     "weekly_summary",
			DefaultTitle:    "周报总结",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          360,
		},
		{
			ID:              "entry-monthly",
			EntryCode:       "monthly-summary",
			RoutePath:       "monthly",
			EntryName:       "月报总结",
			Description:     "本月经营数据全量复盘，月度趋势、同比环比、月度待办清单与下月规划建议。",
			BizModule:       "report_analysis",
			RequestType:     "monthly_summary",
			DefaultTitle:    "月报总结",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          370,
		},

		// ---- 客户分析 ----
		{
			ID:              "entry-customer",
			EntryCode:       "customer-analysis",
			RoutePath:       "customer",
			EntryName:       "客户分析",
			Description:     "客户分层、RFM模型、复购分析、客户生命周期价值与满意度分析。",
			BizModule:       "report_analysis",
			RequestType:     "customer_analysis",
			DefaultTitle:    "客户分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          380,
		},

		// ---- 销售分析（5个维度）----
		{
			ID:              "entry-sales-trend",
			EntryCode:       "sales-trend-diagnosis",
			RoutePath:       "sales-trend",
			EntryName:       "销售趋势诊断",
			Description:     "日/周/月销售趋势、增长率、环比同比、季节性模式识别。",
			BizModule:       "report_analysis",
			RequestType:     "sales_trend_diagnosis",
			DefaultTitle:    "销售趋势诊断报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          400,
		},
		{
			ID:              "entry-peak-valley",
			EntryCode:       "peak-valley-analysis",
			RoutePath:       "peak-valley",
			EntryName:       "峰谷分析",
			Description:     "销售高峰/低谷时段、高峰驱动因素、品类与高峰关联。",
			BizModule:       "report_analysis",
			RequestType:     "peak_valley_analysis",
			DefaultTitle:    "峰谷分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          410,
		},
		{
			ID:              "entry-anomaly",
			EntryCode:       "anomaly-detection",
			RoutePath:       "anomaly",
			EntryName:       "异常波动检测",
			Description:     "异常波动识别、根因分析、对整体影响评估、恢复建议。",
			BizModule:       "report_analysis",
			RequestType:     "anomaly_detection",
			DefaultTitle:    "异常波动检测报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          420,
		},
		{
			ID:              "entry-promotion",
			EntryCode:       "promotion-effectiveness",
			RoutePath:       "promotion",
			EntryName:       "促销效果评估",
			Description:     "促销前后对比、增量贡献、品类响应差异、ROI 评估。",
			BizModule:       "report_analysis",
			RequestType:     "promotion_effectiveness",
			DefaultTitle:    "促销效果评估报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          430,
		},
		{
			ID:              "entry-sales-forecast",
			EntryCode:       "sales-forecast",
			RoutePath:       "forecast",
			EntryName:       "销售预测",
			Description:     "短期预测、置信区间、关键假设、风险提示。",
			BizModule:       "report_analysis",
			RequestType:     "sales_forecast",
			DefaultTitle:    "销售预测报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          440,
		},

		// ---- 营销分析（5个维度）----
		{
			ID:              "entry-campaign",
			EntryCode:       "campaign-analysis",
			RoutePath:       "campaign",
			EntryName:       "活动效果分析",
			Description:     "活动 GMV 分析、ROI 评估、参与率分析和历次活动横评。",
			BizModule:       "report_analysis",
			RequestType:     "campaign_analysis",
			DefaultTitle:    "活动效果分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          500,
		},
		{
			ID:              "entry-ad-spend",
			EntryCode:       "ad-spend-analysis",
			RoutePath:       "ad-spend",
			EntryName:       "广告花费分析",
			Description:     "渠道花费分析、CPC/CPM 优化、预算分配和投放时段优化。",
			BizModule:       "report_analysis",
			RequestType:     "ad_spend_analysis",
			DefaultTitle:    "广告花费分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          501,
		},
		{
			ID:              "entry-coupon",
			EntryCode:       "coupon-analysis",
			RoutePath:       "coupon",
			EntryName:       "优惠券分析",
			Description:     "优惠券发放/核销分析、券种对比、最优面额计算和滥用风险识别。",
			BizModule:       "report_analysis",
			RequestType:     "coupon_analysis",
			DefaultTitle:    "优惠券分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          502,
		},
		{
			ID:              "entry-marketing-roi",
			EntryCode:       "marketing-roi",
			RoutePath:       "marketing-roi",
			EntryName:       "营销ROI分析",
			Description:     "各营销渠道 ROI 横评、边际效益分析和预算重分配建议。",
			BizModule:       "report_analysis",
			RequestType:     "marketing_roi",
			DefaultTitle:    "营销ROI分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          503,
		},
		{
			ID:              "entry-brand-promotion",
			EntryCode:       "brand-promotion",
			RoutePath:       "brand-promotion",
			EntryName:       "品牌推广效果",
			Description:     "推广渠道效果评估、品牌曝光分析和内容营销 ROI 计算。",
			BizModule:       "report_analysis",
			RequestType:     "brand_promotion",
			DefaultTitle:    "品牌推广效果报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          504,
		},

		// ---- 交易分析（3个维度）----
		{
			ID:              "entry-revenue-composition",
			EntryCode:       "revenue-composition",
			RoutePath:       "revenue-composition",
			EntryName:       "收入构成分析",
			Description:     "收入结构、品类收入占比、单品收入贡献度与集中度分析。",
			BizModule:       "report_analysis",
			RequestType:     "revenue_composition",
			DefaultTitle:    "收入构成分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          600,
		},
		{
			ID:              "entry-revenue-forecast",
			EntryCode:       "revenue-forecast",
			RoutePath:       "revenue-forecast",
			EntryName:       "收入趋势预测",
			Description:     "收入趋势外推、情景分析与增长驱动因素拆解。",
			BizModule:       "report_analysis",
			RequestType:     "revenue_forecast",
			DefaultTitle:    "收入趋势预测报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          601,
		},
		{
			ID:              "entry-profit-analysis",
			EntryCode:       "profit-analysis",
			RoutePath:       "profit-analysis",
			EntryName:       "利润分析",
			Description:     "利润率分析、成本收入比、品类利润贡献度与优化方向。",
			BizModule:       "report_analysis",
			RequestType:     "profit_analysis",
			DefaultTitle:    "利润分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          602,
		},

		// ---- 订单分析（3个维度）----
		{
			ID:              "entry-order-trends",
			EntryCode:       "order-trends",
			RoutePath:       "order-trends",
			EntryName:       "订单趋势分析",
			Description:     "订单量趋势、时段分布、波动归因与短期预测。",
			BizModule:       "report_analysis",
			RequestType:     "order_trends",
			DefaultTitle:    "订单趋势分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          610,
		},
		{
			ID:              "entry-avg-order-value",
			EntryCode:       "avg-order-value",
			RoutePath:       "avg-order-value",
			EntryName:       "客单价分析",
			Description:     "客单价分布、驱动因素拆解与提升策略设计。",
			BizModule:       "report_analysis",
			RequestType:     "avg_order_value",
			DefaultTitle:    "客单价分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          611,
		},
		{
			ID:              "entry-return-analysis",
			EntryCode:       "return-analysis",
			RoutePath:       "return-analysis",
			EntryName:       "退货分析",
			Description:     "退货率分析、退货原因诊断与退货改善策略。",
			BizModule:       "report_analysis",
			RequestType:     "return_analysis",
			DefaultTitle:    "退货分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          612,
		},

		// ---- 渠道分析（6个维度）----
		{
			ID:              "entry-traffic-quality-score",
			EntryCode:       "traffic-quality-score",
			RoutePath:       "traffic-quality-score",
			EntryName:       "流量质量评分",
			Description:     "流量真实性评估、有效流量识别与流量质量评分。",
			BizModule:       "report_analysis",
			RequestType:     "traffic_quality_score",
			DefaultTitle:    "流量质量评分报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          700,
		},
		{
			ID:              "entry-traffic-efficiency",
			EntryCode:       "traffic-efficiency",
			RoutePath:       "traffic-efficiency",
			EntryName:       "流量效率分析",
			Description:     "各渠道 CTR、转化率、UV 价值对比分析。",
			BizModule:       "report_analysis",
			RequestType:     "traffic_efficiency",
			DefaultTitle:    "流量效率分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          701,
		},
		{
			ID:              "entry-traffic-cost",
			EntryCode:       "traffic-cost",
			RoutePath:       "traffic-cost",
			EntryName:       "流量成本分析",
			Description:     "各渠道获客成本、CPC/CPM 与投入产出比分析。",
			BizModule:       "report_analysis",
			RequestType:     "traffic_cost",
			DefaultTitle:    "流量成本分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          702,
		},
		{
			ID:              "entry-channel-efficiency",
			EntryCode:       "channel-efficiency",
			RoutePath:       "channel-efficiency",
			EntryName:       "渠道效率横评",
			Description:     "多渠道横评、效率排名与趋势对比。",
			BizModule:       "report_analysis",
			RequestType:     "channel_efficiency",
			DefaultTitle:    "渠道效率横评报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          703,
		},
		{
			ID:              "entry-channel-roi",
			EntryCode:       "channel-roi",
			RoutePath:       "channel-roi",
			EntryName:       "渠道ROI分析",
			Description:     "多渠道 ROI 横评、边际效益与预算分配分析。",
			BizModule:       "report_analysis",
			RequestType:     "channel_roi",
			DefaultTitle:    "渠道ROI分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          704,
		},
		{
			ID:              "entry-channel-strategy",
			EntryCode:       "channel-strategy",
			RoutePath:       "channel-strategy",
			EntryName:       "渠道策略优化",
			Description:     "渠道组合优化、渠道拓展与低效渠道诊断。",
			BizModule:       "report_analysis",
			RequestType:     "channel_strategy",
			DefaultTitle:    "渠道策略优化报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          705,
		},
		{
			ID:              "entry-channel-analysis",
			EntryCode:       "channel-analysis",
			RoutePath:       "channel-analysis",
			EntryName:       "渠道分析",
			Description:     "渠道流量结构、效率横评、机会诊断与优化行动清单。",
			BizModule:       "report_analysis",
			RequestType:     "channel_analysis",
			DefaultTitle:    "渠道分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          706,
		},

		// ---- 转化分析（3个维度）----
		{
			ID:              "entry-funnel-diagnosis",
			EntryCode:       "funnel-diagnosis",
			RoutePath:       "funnel-diagnosis",
			EntryName:       "转化漏斗诊断",
			Description:     "漏斗各环节转化率分析、漏斗健康度评估与对标分析。",
			BizModule:       "report_analysis",
			RequestType:     "funnel_diagnosis",
			DefaultTitle:    "转化漏斗诊断报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          800,
		},
		{
			ID:              "entry-conversion-bottleneck",
			EntryCode:       "conversion-bottleneck",
			RoutePath:       "conversion-bottleneck",
			EntryName:       "转化率瓶颈分析",
			Description:     "瓶颈识别、流失环节定位与根因分析。",
			BizModule:       "report_analysis",
			RequestType:     "conversion_bottleneck",
			DefaultTitle:    "转化率瓶颈分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          801,
		},
		{
			ID:              "entry-conversion-optimization",
			EntryCode:       "conversion-optimization",
			RoutePath:       "conversion-optimization",
			EntryName:       "转化优化策略",
			Description:     "转化率提升策略、A/B 测试设计与优化方案落地。",
			BizModule:       "report_analysis",
			RequestType:     "conversion_optimization",
			DefaultTitle:    "转化优化策略报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          802,
		},

		// ---- 用户行为（3个维度）----
		{
			ID:              "entry-user-path",
			EntryCode:       "user-path",
			RoutePath:       "user-path",
			EntryName:       "用户路径分析",
			Description:     "用户浏览路径、页面流转与入口出口分析。",
			BizModule:       "report_analysis",
			RequestType:     "user_path",
			DefaultTitle:    "用户路径分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          810,
		},
		{
			ID:              "entry-page-dwell",
			EntryCode:       "page-dwell",
			RoutePath:       "page-dwell",
			EntryName:       "页面停留分析",
			Description:     "停留时长分析、跳出率评估与页面体验优化。",
			BizModule:       "report_analysis",
			RequestType:     "page_dwell",
			DefaultTitle:    "页面停留分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          811,
		},
		{
			ID:              "entry-behavior-pattern",
			EntryCode:       "behavior-pattern",
			RoutePath:       "behavior-pattern",
			EntryName:       "行为模式识别",
			Description:     "行为分类、高价值行为识别与个性化运营策略。",
			BizModule:       "report_analysis",
			RequestType:     "behavior_pattern",
			DefaultTitle:    "行为模式识别报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          812,
		},

		// ---- 搜索流量分析（3个维度）----
		{
			ID:              "entry-search-trend-diagnosis",
			EntryCode:       "search-trend-diagnosis",
			RoutePath:       "search-trend-diagnosis",
			EntryName:       "搜索流量趋势诊断",
			Description:     "搜索曝光量变化趋势、周期性规律与流量健康度评估。",
			BizModule:       "report_analysis",
			RequestType:     "search_trend_diagnosis",
			DefaultTitle:    "搜索流量趋势诊断报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          900,
		},
		{
			ID:              "entry-search-traffic-composition",
			EntryCode:       "search-traffic-composition",
			RoutePath:       "search-traffic-composition",
			EntryName:       "搜索流量构成",
			Description:     "关键词流量贡献度、品牌词与通用词占比与流量结构多样性。",
			BizModule:       "report_analysis",
			RequestType:     "search_traffic_composition",
			DefaultTitle:    "搜索流量构成报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          901,
		},
		{
			ID:              "entry-search-traffic-forecast",
			EntryCode:       "search-traffic-forecast",
			RoutePath:       "search-traffic-forecast",
			EntryName:       "搜索流量预测",
			Description:     "趋势外推、旺季流量预估与流量波动风险预警。",
			BizModule:       "report_analysis",
			RequestType:     "search_traffic_forecast",
			DefaultTitle:    "搜索流量预测报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          902,
		},
		{
			ID:              "entry-search-conversion-analysis",
			EntryCode:       "search-conversion-analysis",
			RoutePath:       "search-conversion-analysis",
			EntryName:       "搜索转化分析",
			Description:     "搜索流量整体转化率、各关键词转化效率差异与提升策略。",
			BizModule:       "report_analysis",
			RequestType:     "search_conversion_analysis",
			DefaultTitle:    "搜索转化分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          903,
		},
		{
			ID:              "entry-search-bounce-analysis",
			EntryCode:       "search-bounce-analysis",
			RoutePath:       "search-bounce-analysis",
			EntryName:       "搜索跳出分析",
			Description:     "搜索流量跳出率、高跳出关键词识别与跳出原因诊断。",
			BizModule:       "report_analysis",
			RequestType:     "search_bounce_analysis",
			DefaultTitle:    "搜索跳出分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          904,
		},
		{
			ID:              "entry-search-intent-matching",
			EntryCode:       "search-intent-matching",
			RoutePath:       "search-intent-matching",
			EntryName:       "搜索意图匹配",
			Description:     "用户搜索意图分类、关键词与商品匹配度与意图偏差识别。",
			BizModule:       "report_analysis",
			RequestType:     "search_intent_matching",
			DefaultTitle:    "搜索意图匹配报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          905,
		},

		// ---- 关键词价值/策略分析（6个维度）----
		{
			ID:              "entry-keyword-roi-analysis",
			EntryCode:       "keyword-roi-analysis",
			RoutePath:       "keyword-roi-analysis",
			EntryName:       "关键词ROI分析",
			Description:     "各关键词投入产出比评估、高ROI关键词识别与低效关键词淘汰建议。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_roi_analysis",
			DefaultTitle:    "关键词ROI分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          910,
		},
		{
			ID:              "entry-keyword-competition",
			EntryCode:       "keyword-competition",
			RoutePath:       "keyword-competition",
			EntryName:       "关键词竞争度分析",
			Description:     "关键词竞争激烈度评估、竞争优势关键词识别与竞争突围机会分析。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_competition",
			DefaultTitle:    "关键词竞争度分析报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          911,
		},
		{
			ID:              "entry-long-tail-keywords",
			EntryCode:       "long-tail-keywords",
			RoutePath:       "long-tail-keywords",
			EntryName:       "长尾关键词挖掘",
			Description:     "长尾关键词现状分析、潜力挖掘与低竞争高转化词识别。",
			BizModule:       "report_analysis",
			RequestType:     "long_tail_keywords",
			DefaultTitle:    "长尾关键词挖掘报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          912,
		},
		{
			ID:              "entry-keyword-product-suggestion",
			EntryCode:       "keyword-product-suggestion",
			RoutePath:       "keyword-product-suggestion",
			EntryName:       "关键词选品建议",
			Description:     "关键词与商品匹配度评估、高潜力商品关键词配对与覆盖优化。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_product_suggestion",
			DefaultTitle:    "关键词选品建议报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          913,
		},
		{
			ID:              "entry-keyword-bidding-strategy",
			EntryCode:       "keyword-bidding-strategy",
			RoutePath:       "keyword-bidding-strategy",
			EntryName:       "关键词出价策略",
			Description:     "出价合理性评估、预算分配优化与分时出价策略建议。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_bidding_strategy",
			DefaultTitle:    "关键词出价策略报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          914,
		},
		{
			ID:              "entry-keyword-combo-optimization",
			EntryCode:       "keyword-combo-optimization",
			RoutePath:       "keyword-combo-optimization",
			EntryName:       "关键词组合优化",
			Description:     "关键词组合效果评估、核心词与拓展词搭配策略与矩阵优化。",
			BizModule:       "report_analysis",
			RequestType:     "keyword_combo_optimization",
			DefaultTitle:    "关键词组合优化报告",
			BoundWorkflowID: "wf-3",
			Status:          "enabled",
			AllowUpload:     false,
			SortNo:          915,
		},
	}
}

func defaultAIPresetAccessRules() []aiPresetAccessRuleSeed {
	return []aiPresetAccessRuleSeed{
		{ID: "ai-access-1", SubjectType: "merchant_role", SubjectCode: "merchant_owner", PresetCode: "chat_fast", Effect: "allow"},
		{ID: "ai-access-2", SubjectType: "merchant_role", SubjectCode: "merchant_owner", PresetCode: "report_standard", Effect: "allow"},
		{ID: "ai-access-3", SubjectType: "merchant_role", SubjectCode: "merchant_owner", PresetCode: "workflow_reasoning", Effect: "allow"},
		{ID: "ai-access-ai-engineer-chat-fast", SubjectType: "merchant_role", SubjectCode: "ai_engineer", PresetCode: "chat_fast", Effect: "allow"},
		{ID: "ai-access-ai-engineer-report-standard", SubjectType: "merchant_role", SubjectCode: "ai_engineer", PresetCode: "report_standard", Effect: "allow"},
		{ID: "ai-access-ai-engineer-workflow-reasoning", SubjectType: "merchant_role", SubjectCode: "ai_engineer", PresetCode: "workflow_reasoning", Effect: "allow"},
	}
}

func defaultWorkflowReviews() []workflowReviewSeed {
	baseTime := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	return []workflowReviewSeed{
		{
			ID:                "wfr-1",
			WorkflowVersionID: "wfv-1",
			ReviewerName:      "Agent技术部-林复核",
			ReviewStatus:      "approved",
			ReviewComment:     "节点依赖清晰，可上线。",
			CreatedAt:         baseTime,
		},
		{
			ID:                "wfr-2",
			WorkflowVersionID: "wfv-2",
			ReviewerName:      "Agent技术部-林复核",
			ReviewStatus:      "approved",
			ReviewComment:     "允许进入测试阶段，关注成本上涨风险。",
			CreatedAt:         baseTime.Add(4 * time.Hour),
		},
	}
}

func defaultWorkflowTestRuns() []workflowTestRunSeed {
	baseTime := time.Date(2026, 6, 13, 15, 0, 0, 0, time.UTC)
	return []workflowTestRunSeed{
		{
			ID:                "wft-1",
			WorkflowVersionID: "wfv-2",
			TestType:          "全链路测试",
			TestStatus:        "passed",
			Summary:           "标准样本和异常样本都通过，平均耗时下降 8%。",
			OperatorName:      "Agent技术部-徐测",
			CreatedAt:         baseTime,
		},
		{
			ID:                "wft-2",
			WorkflowVersionID: "wfv-3",
			TestType:          "样本对比测试",
			TestStatus:        "running",
			Summary:           "正在对比旧版评论洞察结果一致性。",
			OperatorName:      "Agent技术部-徐测",
			CreatedAt:         baseTime.Add(2 * time.Hour),
		},
	}
}

// ===== 行业类目种子数据（与京东平台一级类目保持一致） =====
//
// 平台预设 28 个一级行业类目，对齐京东（JD.com）平台公开的一级类目划分，
// 用于「电商行业数据」功能的行业绑定与数据隔离。
// 字段说明：
//   - ID：固定 ind-001 ~ ind-028，便于跨环境一致引用
//   - IndustryCode：英文 slug，作为业务主键用于行业数据隔离
//   - IndustryName：京东一级类目中文名
//   - IndustryNameEn：英文展示名
//   - SortOrder：与京东类目展示顺序大致对齐
//   - Description：覆盖范围说明，供前端绑定页展示
func defaultIndustryCatalog() []industryCatalogItem {
	return []industryCatalogItem{
		{ID: "ind-001", IndustryCode: "mobile_comm", IndustryName: "手机通讯", IndustryNameEn: "Mobile Communications", SortOrder: 1, IsActive: 1, Description: "智能手机、手机配件、运营商服务"},
		{ID: "ind-002", IndustryCode: "computer_office", IndustryName: "电脑办公", IndustryNameEn: "Computer & Office", SortOrder: 2, IsActive: 1, Description: "笔记本、台式机、打印机、耗材、办公设备"},
		{ID: "ind-003", IndustryCode: "home_appliance", IndustryName: "家用电器", IndustryNameEn: "Home Appliances", SortOrder: 3, IsActive: 1, Description: "大家电、厨房电器、生活电器、个护健康电器"},
		{ID: "ind-004", IndustryCode: "clothing_underwear", IndustryName: "服饰内衣", IndustryNameEn: "Clothing & Underwear", SortOrder: 4, IsActive: 1, Description: "男装、女装、内衣、童装、服饰配件"},
		{ID: "ind-005", IndustryCode: "beauty_skincare", IndustryName: "美妆护肤", IndustryNameEn: "Beauty & Skincare", SortOrder: 5, IsActive: 1, Description: "面部护肤、彩妆、香水、美容工具"},
		{ID: "ind-006", IndustryCode: "personal_care_cleaning", IndustryName: "个护清洁", IndustryNameEn: "Personal Care & Cleaning", SortOrder: 6, IsActive: 1, Description: "口腔护理、洗发沐浴、纸品清洁、卫生用品"},
		{ID: "ind-007", IndustryCode: "shoes_bags", IndustryName: "鞋靴箱包", IndustryNameEn: "Shoes & Bags", SortOrder: 7, IsActive: 1, Description: "男鞋、女鞋、运动鞋、箱包、钱包配件"},
		{ID: "ind-008", IndustryCode: "watches_accessories", IndustryName: "钟表配饰", IndustryNameEn: "Watches & Accessories", SortOrder: 8, IsActive: 1, Description: "手表、眼镜、珠宝配饰、流行饰品"},
		{ID: "ind-009", IndustryCode: "maternity_toys", IndustryName: "母婴玩具", IndustryNameEn: "Maternity & Toys", SortOrder: 9, IsActive: 1, Description: "奶粉辅食、尿裤洗护、孕产用品、童车童床、玩具"},
		{ID: "ind-010", IndustryCode: "sports_health", IndustryName: "运动健康", IndustryNameEn: "Sports & Health", SortOrder: 10, IsActive: 1, Description: "运动服饰、健身器材、户外装备、保健按摩"},
		{ID: "ind-011", IndustryCode: "home_textiles", IndustryName: "家纺家饰", IndustryNameEn: "Home Textiles & Decor", SortOrder: 11, IsActive: 1, Description: "床品套件、被枕、窗帘、家居饰品"},
		{ID: "ind-012", IndustryCode: "furniture_building", IndustryName: "家具建材", IndustryNameEn: "Furniture & Building Materials", SortOrder: 12, IsActive: 1, Description: "卧室家具、客厅家具、卫浴五金、灯饰照明"},
		{ID: "ind-013", IndustryCode: "auto_supplies", IndustryName: "汽车用品", IndustryNameEn: "Auto Supplies", SortOrder: 13, IsActive: 1, Description: "车载电器、维修保养、美容清洗、行车记录仪"},
		{ID: "ind-014", IndustryCode: "digital_accessories", IndustryName: "数码配件", IndustryNameEn: "Digital Accessories", SortOrder: 14, IsActive: 1, Description: "存储设备、键鼠外设、影音配件、智能设备"},
		{ID: "ind-015", IndustryCode: "food_beverage", IndustryName: "食品饮料", IndustryNameEn: "Food & Beverage", SortOrder: 15, IsActive: 1, Description: "休闲食品、粮油调味、茶饮酒水、进口食品"},
		{ID: "ind-016", IndustryCode: "fresh_food", IndustryName: "生鲜食品", IndustryNameEn: "Fresh Food", SortOrder: 16, IsActive: 1, Description: "水果蔬菜、肉禽蛋奶、海鲜水产、冷冻食品"},
		{ID: "ind-017", IndustryCode: "gifts_flowers", IndustryName: "礼品鲜花", IndustryNameEn: "Gifts & Flowers", SortOrder: 17, IsActive: 1, Description: "礼品礼盒、鲜花速递、创意礼品"},
		{ID: "ind-018", IndustryCode: "pets_garden", IndustryName: "宠物园艺", IndustryNameEn: "Pets & Garden", SortOrder: 18, IsActive: 1, Description: "宠物主粮用品、园艺工具、花盆绿植"},
		{ID: "ind-019", IndustryCode: "books_entertainment", IndustryName: "图书文娱", IndustryNameEn: "Books & Entertainment", SortOrder: 19, IsActive: 1, Description: "图书、音像制品、电子书、文娱周边"},
		{ID: "ind-020", IndustryCode: "stationery_instruments", IndustryName: "文具乐器", IndustryNameEn: "Stationery & Instruments", SortOrder: 20, IsActive: 1, Description: "办公文具、学生文具、乐器及配件"},
		{ID: "ind-021", IndustryCode: "healthcare", IndustryName: "医疗保健", IndustryNameEn: "Healthcare", SortOrder: 21, IsActive: 1, Description: "营养保健、滋补养生、家用医疗器械、成人用品"},
		{ID: "ind-022", IndustryCode: "industrial_supplies", IndustryName: "工业品", IndustryNameEn: "Industrial Supplies", SortOrder: 22, IsActive: 1, Description: "五金工具、劳保用品、工控元器件、清洁设备"},
		{ID: "ind-023", IndustryCode: "renovation_materials", IndustryName: "装修建材", IndustryNameEn: "Renovation Materials", SortOrder: 23, IsActive: 1, Description: "瓷砖地板、涂料防水、门窗楼梯、水电材料"},
		{ID: "ind-024", IndustryCode: "agriculture_garden", IndustryName: "农资园艺", IndustryNameEn: "Agriculture & Garden", SortOrder: 24, IsActive: 1, Description: "种子农资、农机具、园艺种植、饲料"},
		{ID: "ind-025", IndustryCode: "virtual_recharge", IndustryName: "虚拟商品充值", IndustryNameEn: "Virtual Goods & Recharge", SortOrder: 25, IsActive: 1, Description: "话费充值、游戏点卡、影视会员、虚拟服务"},
		{ID: "ind-026", IndustryCode: "cross_border", IndustryName: "京东国际", IndustryNameEn: "JD International", SortOrder: 26, IsActive: 1, Description: "跨境进口商品、海外直采、保税仓发货"},
		{ID: "ind-027", IndustryCode: "used_goods", IndustryName: "二手商品", IndustryNameEn: "Used Goods", SortOrder: 27, IsActive: 1, Description: "二手手机、二手数码、二手奢侈品、回收置换"},
		{ID: "ind-028", IndustryCode: "jd_luxury", IndustryName: "京东奢品", IndustryNameEn: "JD Luxury", SortOrder: 28, IsActive: 1, Description: "奢侈品箱包、高端腕表、珠宝钻石、设计师品牌"},
	}
}

// ensureIndustryCatalogSeedsTx 幂等写入行业类目种子数据。
// 使用 INSERT ... ON DUPLICATE KEY UPDATE 保证重复执行不报错、不丢数据；
// 已被运营手动禁用（is_active=0）的类目不会被重新激活，避免覆盖运营操作。
func ensureIndustryCatalogSeedsTx(tx *sql.Tx, now time.Time) error {
	for _, item := range defaultIndustryCatalog() {
		if _, err := tx.Exec(`INSERT INTO industry_catalog
			(id, industry_code, industry_name, industry_name_en, parent_code, sort_order, is_active, description, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				industry_name = VALUES(industry_name),
				industry_name_en = VALUES(industry_name_en),
				sort_order = VALUES(sort_order),
				description = VALUES(description)`,
			item.ID, item.IndustryCode, item.IndustryName, item.IndustryNameEn, item.ParentCode,
			item.SortOrder, item.IsActive, item.Description, now); err != nil {
			return err
		}
	}
	return nil
}
