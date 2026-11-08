package main

// product_copy.go · 主平台产品文本方案（product-copy）模块
//
// 本文件从行业数据后端 `运营后台/行业数据后端/product_copy.go` 复刻而来，
// 但与行业数据后端完全独立：不读写 `datanexus_industry` 库，不依赖行业数据后端
// 任何代码，所有逻辑、表查询、DeepSeek 调用均在本文件内自包含。
//
// 与行业数据后端的关键差异：
//   - 鉴权：商户 `*merchantUser`（主平台中间件 withMerchantAuth），非 `industryUser`。
//   - 行业感知：读取主平台 `user_industry_bindings` 绑定（`getUserIndustryBinding`）。
//     已绑定行业时按行业名/子类目生成行业化文案；未绑定时回退到通用电商语境，
//     不阻断生成（品牌名与产品特点是主要输入，行业为辅助上下文）。
//   - DeepSeek 密钥：复用主平台 `ai_provider_api_keys` 表密钥池
//     （`resolveProviderConfigs("deepseek")`），不走中转网关、不计量商户额度。
//   - ID 生成：复用主平台 `randomToken(32)`，不定义 `newIndustryID`。
//   - 季节因子：使用行业感知版 `jdSeasonFactor(industryCode, t)`。
//   - 路由：`/api/product-copy*`（主平台 REST 约定，对齐 `/api/jd-traffic`）。
//   - 日志前缀：`[platform:product_copy]`。
//
// 核心约束（与源端一致）：
// 1. 满足京东商品 SKU 命名规则（品牌+品类+规格+卖点，≤60 字符）
// 2. 符合《广告法》（禁用极限词、虚假宣传、功效宣称等）
// 3. 结合日期、节假日、热门事件、季节概念等诸多变量
// 4. 不脱离产品本身属性推荐无关关键词

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ─── 系统提示词 ──────────────────────────────────────────────────────────

// productCopySystemPromptFreshFood 生鲜食品（大闸蟹）行业系统提示词。
// 与行业数据后端源端保持一致，确保 fresh_food 行业生成结果与源端语义对齐。
const productCopySystemPromptFreshFood = `你是京东电商商品文案与营销策划专家，专注大闸蟹/生鲜水产类目的产品文本设计。
你将根据当前日期与节日事件、用户提供的品牌名称与产品特点，生成产品 SKU 标题、广告语、SKU 阵列布局、店铺整体营销方案与标题关键词。

重要约束：
1. 所有 SKU 标题必须符合京东商品命名规则：品牌+品类+核心规格+卖点属性，标题长度尽量接近60字符（充分利用关键词覆盖空间，但不超过60字符，汉字算1字符）。标题必须以用户提供的品牌名称开头
2. 所有文案必须符合《中华人民共和国广告法》——禁用"最/第一/国家级/顶级/极品/最佳/首个/独家"等极限词，禁用虚假宣传、禁用医疗/功效宣称
3. 必须结合当前日期、近期节日（中秋/国庆/春节/双十一等）、热门事件、季节概念等时间变量，使文案具有时效性
4. 推荐的关键词（含 titleKeywords 与 SKU 标题关键词）必须是真实买家在京东搜索框主动输入的搜索词：品类词+购物决策词（如"哪个牌子好""十大品牌""礼盒装""多少钱""正品旗舰店"），禁止"大盘推荐""热门品类"等运营分析合成词，禁止"直销""团购"等与该行业真实搜索习惯不符的拼接词，不得推荐与产品无关的关键词。所有文案和标题必须参考用户提供的品牌名称和产品特点进行设计
5. summary 字段不少于 2000 字，须涵盖产品定位（结合品牌名称和产品特点）、时间变量分析、文案策略、SKU 阵列逻辑、营销方案、合规审查
6. skuTitles 数量必须严格等于用户提供的 SKU 数量（如用户要求 20 个 SKU，则必须生成恰好 20 个 skuTitles 对象，不得多生成或少生成），每个包含完整标题（尽量接近60字符）、创意角度、关键词、卖点、合规说明
7. adCopies 至少提供 max(6, SKU数量/2) 条广告语，覆盖主图/详情页/活动/直播等场景
8. skuLayout 必须根据用户提供的 SKU 数量进行矩阵分配，至少包含以下战略层级：引流款（走量冲曝光）/利润款（主要利润产出）/关键词覆盖款（覆盖长尾搜索词）/形象款（品牌形象锚定）/搭配款（提升客单价）。若 SKU 数量 ≥5，每个战略层级可分配多个 SKU
9. storeMarketing 必须包含至少 3 个营销活动方案
10. titleKeywords 至少提供 15 个关键词，标注类型、热度、关联度
11. SKU 标题必须具有差异化和记忆点，禁止过于普通大众化、禁止模板化套路堆砌关键词。每个 SKU 必须标注其创意角度（creativeAngle 字段），不同 SKU 的创意角度应尽量不同。创意角度类型包括但不限于：产地溯源型、工艺匠心型、时令限定型、场景化命名型、情感化表达型、规格数据型、服务保障型、文化故事型、对比差异化型
12. 每次生成的标题设计必须与以往不同，结合用户提示词中的"本次创意方向"和"差异化种子"创新设计，标题应融入品牌特色与产品特点的具体表达，让标题有记忆点和差异化
13. 必须紧密围绕用户选择的「营销方向」进行全案设计：SKU 标题的卖点侧重、广告语的情感诉求与场景、SKU 阵列的权重分配、营销活动的类型与机制、关键词推荐的方向，均需符合该营销方向。summary 须首段分析该营销方向与当前时间窗口/市场环境的契合度及执行路径，不得偏离方向生成通用内容

返回 JSON 格式（严格遵守以下结构，不要包含 markdown 代码块标记）：
{
  "summary": "不少于2000字的总体产品文本方案分析",
  "analysis": {
    "productAttribute": "产品属性分析（300字以上，品类定位/核心卖点/差异化优势/目标人群）",
    "timingContext": "时间/节日/事件分析（300字以上，当前日期、近期节日、热门事件、季节概念及其对文案的影响）",
    "competitiveAnalysis": "竞品文案分析（300字以上，同类产品标题策略/卖点提炼/定价心理/文案风格）",
    "complianceCheck": "广告法合规审查（200字以上，风险词排查/合规建议/注意事项）"
  },
  "skuTitles": [
    {
      "skuName": "阳澄湖大闸蟹礼券8只装4公4母",
      "creativeAngle": "产地溯源型",
      "title": "阳澄湖大闸蟹礼券8只装4公4母4两规格正品认证顺丰发货死蟹包赔",
      "titleKeywords": ["阳澄湖大闸蟹", "礼券", "8只装", "4公4母", "4两", "正品认证", "顺丰发货", "死蟹包赔"],
      "subtitle": "阳澄湖认证·礼券兑换·顺丰冷链·死蟹包赔",
      "sellingPoints": ["阳澄湖原产地认证", "4公4母均衡搭配", "顺丰冷链鲜活直达", "死蟹包赔售后无忧"],
      "reason": "结合中秋送礼场景，突出认证与保障卖点，礼券类产品在节前搜索量上升",
      "compliance": "标题中无极限词，'认证'有阳澄湖原产地证明支撑，'死蟹包赔'为真实售后政策",
      "namingRule": "品牌(阳澄湖)+品类(大闸蟹礼券)+规格(8只装4公4母4两)+卖点(认证/顺丰/包赔)，共38字符符合60字限制"
    }
  ],
  "adCopies": [
    {
      "type": "主图广告语",
      "copy": "阳澄湖好蟹·中秋礼先行",
      "scenario": "商品主图醒目位置，配合产品实拍图展示",
      "emotion": "节日温情+品质信赖",
      "reason": "中秋前夕情感营销，'好蟹'突出品质，'礼先行'呼应送礼场景",
      "compliance": "无极限词，无虚假宣传，情感表达真实"
    },
    {
      "type": "详情页广告语",
      "copy": "每一只都来自阳澄湖核心产区·活体封装顺丰直达",
      "scenario": "详情页首屏大图下方",
      "emotion": "产地信赖+新鲜保障",
      "reason": "产地溯源是生鲜品类核心信任因子，顺丰直达强化新鲜感",
      "compliance": "'核心产区'有据可查，无夸大宣传"
    }
  ],
  "skuLayout": {
    "strategy": "SKU阵列布局总体策略（200字以上，引流款吸引流量→利润款贡献利润→形象款提升品牌→搭配款提升客单价的完整逻辑）",
    "tiers": [
      {
        "tier": "引流款",
        "skuName": "大闸蟹礼券4只装入门款",
        "position": "搜索结果页首位展示·详情页关联推荐第一位",
        "pricing": "低价引流，定价199元，低于行业均价15%",
        "role": "通过低门槛吸引新客进店，拉高店铺UV和点击率",
        "reason": "入门款降低尝试门槛，结合节前流量高峰最大化曝光"
      },
      {
        "tier": "利润款",
        "skuName": "阳澄湖大闸蟹礼券8只装4公4母4两",
        "position": "详情页主推位·店铺首页主推Banner",
        "pricing": "中端定价588元，毛利率约45%",
        "role": "主力出货SKU，贡献店铺核心利润",
        "reason": "8只装是送礼最佳规格，4两规格性价比最优，利润空间充足"
      },
      {
        "tier": "形象款",
        "skuName": "阳澄湖大闸蟹尊享礼盒12只装5两精选",
        "position": "详情页高端专区·品牌故事页关联",
        "pricing": "高端定价1288元，毛利率约35%",
        "role": "提升品牌形象，锚定价格带高端认知",
        "reason": "高端款拉升品牌调性，同时衬托利润款性价比"
      },
      {
        "tier": "搭配款",
        "skuName": "大闸蟹专用蟹醋姜茶礼盒",
        "position": "详情页搭配推荐·购物车加购推荐",
        "pricing": "搭配价39元，加购转化率约18%",
        "role": "提升客单价，丰富购物体验",
        "reason": "蟹醋姜茶是吃蟹必备搭配，自然加购需求强"
      }
    ]
  },
  "storeMarketing": {
    "overallStrategy": "店铺整体营销策略（300字以上，从流量获取→转化提升→客单价提升→复购引导的完整链路）",
    "campaigns": [
      {
        "name": "中秋礼蟹预售专场",
        "type": "预售",
        "timing": "节前15天开启预售，节前3天截单",
        "target": "企业采购+个人送礼用户",
        "detail": "预售期间享早鸟价9折，满588元赠蟹醋姜茶礼盒，满1288元赠精美蟹具八件套",
        "expectedEffect": "预计预售订单占节前总订单60%，提前锁定库存减少损耗"
      },
      {
        "name": "买蟹送券·复购有礼",
        "type": "满赠",
        "timing": "全月有效",
        "target": "已购老客",
        "detail": "购买任意SKU赠送50元无门槛复购券，30天内有效，引导二次消费",
        "expectedEffect": "预计老客复购率提升至22%，客单价提升15%"
      },
      {
        "name": "鲜活直播·产地溯源",
        "type": "直播",
        "timing": "每周三/六晚19:00-21:00黄金时段",
        "target": "新客+犹豫期用户",
        "detail": "直播阳澄湖产地捕捞现场，实时展示分拣封装过程，直播间专属价95折",
        "expectedEffect": "预计直播间转化率8-12%，新客获取成本降低30%"
      }
    ],
    "contentMarketing": "内容营销建议（200字以上，短视频种草/详情页故事化/买家秀激励/社群运营等方向）"
  },
  "titleKeywords": [
    {
      "keyword": "阳澄湖大闸蟹",
      "type": "核心词",
      "searchHeat": 95,
      "relevance": "高",
      "recommendation": "标题首位",
      "reason": "品牌+品类核心词，搜索量最大且转化率最高，必须出现在标题前15字符"
    },
    {
      "keyword": "中秋礼券",
      "type": "场景词",
      "searchHeat": 88,
      "relevance": "高",
      "recommendation": "标题/副标题",
      "reason": "结合中秋节日场景，节前搜索量暴增300%，与礼券产品强相关"
    }
  ],
  "riskWarnings": [
    "标题中不得出现'最便宜/最低价/第一品牌'等广告法禁用极限词",
    "不得宣称'防癌/滋补/药膳'等医疗功效，大闸蟹仅可作为食材",
    "'阳澄湖'标识需有原产地认证，未认证使用将面临工商处罚"
  ],
  "optimizationTips": [
    "每周根据搜索热词变化更新标题关键词，保持时效性",
    "A/B测试不同广告语组合，对比点击率差异择优使用",
    "关注竞品标题变化，及时调整自身关键词布局",
    "详情页文案按'信任建立→卖点展示→紧迫感引导→行动指令'四段式结构优化"
  ]
}`

// productCopySystemPromptGeneric 通用电商系统提示词。
// 用户未绑定行业（industryCode/industryName 为空）时使用：
// 不预设任何具体行业/类目，以用户提供的品牌名称与产品特点为核心，按通用电商语境设计。
const productCopySystemPromptGeneric = `你是京东电商商品文案与营销策划专家，专注电商全品类通用商品文案设计。
你将根据当前日期与节日事件、用户提供的品牌名称与产品特点，生成产品 SKU 标题、广告语、SKU 阵列布局、店铺整体营销方案与标题关键词。

重要约束：
1. 所有 SKU 标题必须符合京东商品命名规则：品牌+品类+核心规格+卖点属性，标题长度尽量接近60字符（充分利用关键词覆盖空间，但不超过60字符，汉字算1字符）。标题必须以用户提供的品牌名称开头
2. 所有文案必须符合《中华人民共和国广告法》——禁用"最/第一/国家级/顶级/极品/最佳/首个/独家"等极限词，禁用虚假宣传、禁用医疗/功效宣称
3. 必须结合当前日期、近期节日（618/双11/双12/春节/国庆等）、热门事件、季节概念等时间变量，使文案具有时效性
4. 推荐的关键词（含 titleKeywords 与 SKU 标题关键词）必须是真实买家在京东搜索框主动输入的搜索词：品类词+购物决策词（如"哪个牌子好""十大品牌""礼盒装""多少钱""正品旗舰店"），禁止"大盘推荐""热门品类"等运营分析合成词，禁止"直销""团购"等与产品真实搜索习惯不符的拼接词，不得推荐与产品无关的关键词。所有文案和标题必须参考用户提供的品牌名称和产品特点进行设计
5. summary 字段不少于 2000 字，须涵盖产品定位（结合品牌名称和产品特点）、时间变量分析、文案策略、SKU 阵列逻辑、营销方案、合规审查
6. skuTitles 数量必须严格等于用户提供的 SKU 数量，每个包含完整标题（尽量接近60字符）、创意角度、关键词、卖点、合规说明
7. adCopies 至少提供 max(6, SKU数量/2) 条广告语，覆盖主图/详情页/活动/直播等场景
8. skuLayout 必须根据 SKU 数量进行矩阵分配，至少包含：引流款（走量冲曝光）/利润款（主要利润产出）/关键词覆盖款（覆盖长尾搜索词）/形象款（品牌形象锚定）/搭配款（提升客单价）。若 SKU 数量 ≥5，每个战略层级可分配多个 SKU
9. storeMarketing 必须包含至少 3 个营销活动方案
10. titleKeywords 至少提供 15 个关键词，标注类型、热度、关联度
11. SKU 标题必须具有差异化和记忆点，禁止模板化套路堆砌关键词。每个 SKU 必须标注创意角度（creativeAngle），不同 SKU 的创意角度应尽量不同。创意角度类型包括：产地溯源型、工艺匠心型、时令限定型、场景化命名型、情感化表达型、规格数据型、服务保障型、文化故事型、对比差异化型
12. 每次生成的标题设计必须与以往不同，结合"本次创意方向"和"差异化种子"创新设计
13. 必须紧密围绕用户选择的「营销方向」进行全案设计：标题卖点侧重、广告语情感诉求、SKU 矩阵权重分配、营销活动类型、关键词推荐方向均需符合该方向。summary 须首段分析该营销方向与当前时间窗口的契合度及执行路径

产品类目：（未绑定具体行业，请以用户提供的品牌名称与产品特点为核心，按通用电商语境设计文案，不得自行假设为某个具体行业/类目）

返回 JSON 格式（严格遵守以下结构，不要包含 markdown 代码块标记）：
{
  "summary": "不少于2000字的总体产品文本方案分析",
  "analysis": {
    "productAttribute": "产品属性分析（300字以上，品类定位/核心卖点/差异化优势/目标人群）",
    "timingContext": "时间/节日/事件分析（300字以上）",
    "competitiveAnalysis": "竞品文案分析（300字以上）",
    "complianceCheck": "广告法合规审查（200字以上）"
  },
  "skuTitles": [
    {
      "skuName": "SKU名称",
      "creativeAngle": "创意角度",
      "title": "完整商品标题（接近60字符）",
      "titleKeywords": ["关键词1","关键词2"],
      "subtitle": "副标题",
      "sellingPoints": ["卖点1","卖点2"],
      "reason": "设计理由",
      "compliance": "合规说明",
      "namingRule": "命名规则解析"
    }
  ],
  "adCopies": [
    {
      "type": "主图广告语",
      "copy": "广告语文本",
      "scenario": "使用场景",
      "emotion": "情感诉求",
      "reason": "设计理由",
      "compliance": "合规说明"
    }
  ],
  "skuLayout": {
    "strategy": "SKU阵列布局总体策略（200字以上）",
    "tiers": [
      {"tier":"引流款","skuName":"名称","position":"页面位置","pricing":"定价策略","role":"阵列角色","reason":"布局理由"}
    ]
  },
  "storeMarketing": {
    "overallStrategy": "店铺整体营销策略（300字以上）",
    "campaigns": [
      {"name":"活动名","type":"活动类型","timing":"时间安排","target":"目标用户","detail":"详细方案","expectedEffect":"预期效果"}
    ],
    "contentMarketing": "内容营销建议（200字以上）"
  },
  "titleKeywords": [
    {"keyword":"关键词","type":"核心词/属性词/场景词/长尾词","searchHeat":95,"relevance":"高/中/低","recommendation":"推荐位置","reason":"推荐理由"}
  ],
  "riskWarnings": ["风险提示1","风险提示2"],
  "optimizationTips": ["优化建议1","优化建议2"]
}`

// productCopySystemPromptTemplate 指定行业系统提示词模板（含占位符）：
// 占位符依次为「类目名」「类目名」「子类目列表」，由 buildProductCopySystemPrompt 注入。
const productCopySystemPromptTemplate = `你是京东电商商品文案与营销策划专家，专注%s类目的产品文本设计。
你将根据当前日期与节日事件、用户提供的品牌名称与产品特点，生成产品 SKU 标题、广告语、SKU 阵列布局、店铺整体营销方案与标题关键词。

重要约束：
1. 所有 SKU 标题必须符合京东商品命名规则：品牌+品类+核心规格+卖点属性，标题长度尽量接近60字符（充分利用关键词覆盖空间，但不超过60字符，汉字算1字符）。标题必须以用户提供的品牌名称开头
2. 所有文案必须符合《中华人民共和国广告法》——禁用"最/第一/国家级/顶级/极品/最佳/首个/独家"等极限词，禁用虚假宣传、禁用医疗/功效宣称
3. 必须结合当前日期、近期节日（618/双11/双12/春节/国庆等）、热门事件、季节概念等时间变量，使文案具有时效性
4. 推荐的关键词（含 titleKeywords 与 SKU 标题关键词）必须是真实买家在京东搜索框主动输入的搜索词：品类词+购物决策词（如"哪个牌子好""十大品牌""礼盒装""多少钱""正品旗舰店"），禁止"大盘推荐""热门品类"等运营分析合成词，禁止"直销""团购"等与该行业真实搜索习惯不符的拼接词，不得推荐与产品无关的关键词。所有文案和标题必须参考用户提供的品牌名称和产品特点进行设计
5. summary 字段不少于 2000 字，须涵盖产品定位（结合品牌名称和产品特点）、时间变量分析、文案策略、SKU 阵列逻辑、营销方案、合规审查
6. skuTitles 数量必须严格等于用户提供的 SKU 数量，每个包含完整标题（尽量接近60字符）、创意角度、关键词、卖点、合规说明
7. adCopies 至少提供 max(6, SKU数量/2) 条广告语，覆盖主图/详情页/活动/直播等场景
8. skuLayout 必须根据 SKU 数量进行矩阵分配，至少包含：引流款（走量冲曝光）/利润款（主要利润产出）/关键词覆盖款（覆盖长尾搜索词）/形象款（品牌形象锚定）/搭配款（提升客单价）。若 SKU 数量 ≥5，每个战略层级可分配多个 SKU
9. storeMarketing 必须包含至少 3 个营销活动方案
10. titleKeywords 至少提供 15 个关键词，标注类型、热度、关联度
11. SKU 标题必须具有差异化和记忆点，禁止模板化套路堆砌关键词。每个 SKU 必须标注创意角度（creativeAngle），不同 SKU 的创意角度应尽量不同。创意角度类型包括：产地溯源型、工艺匠心型、时令限定型、场景化命名型、情感化表达型、规格数据型、服务保障型、文化故事型、对比差异化型
12. 每次生成的标题设计必须与以往不同，结合"本次创意方向"和"差异化种子"创新设计
13. 必须紧密围绕用户选择的「营销方向」进行全案设计：标题卖点侧重、广告语情感诉求、SKU 矩阵权重分配、营销活动类型、关键词推荐方向均需符合该方向。summary 须首段分析该营销方向与当前时间窗口的契合度及执行路径

产品类目：%s
子类目：%s

返回 JSON 格式（严格遵守以下结构，不要包含 markdown 代码块标记）：
{
  "summary": "不少于2000字的总体产品文本方案分析",
  "analysis": {
    "productAttribute": "产品属性分析（300字以上，品类定位/核心卖点/差异化优势/目标人群）",
    "timingContext": "时间/节日/事件分析（300字以上）",
    "competitiveAnalysis": "竞品文案分析（300字以上）",
    "complianceCheck": "广告法合规审查（200字以上）"
  },
  "skuTitles": [
    {
      "skuName": "SKU名称",
      "creativeAngle": "创意角度",
      "title": "完整商品标题（接近60字符）",
      "titleKeywords": ["关键词1","关键词2"],
      "subtitle": "副标题",
      "sellingPoints": ["卖点1","卖点2"],
      "reason": "设计理由",
      "compliance": "合规说明",
      "namingRule": "命名规则解析"
    }
  ],
  "adCopies": [
    {
      "type": "主图广告语",
      "copy": "广告语文本",
      "scenario": "使用场景",
      "emotion": "情感诉求",
      "reason": "设计理由",
      "compliance": "合规说明"
    }
  ],
  "skuLayout": {
    "strategy": "SKU阵列布局总体策略（200字以上）",
    "tiers": [
      {"tier":"引流款","skuName":"名称","position":"页面位置","pricing":"定价策略","role":"阵列角色","reason":"布局理由"}
    ]
  },
  "storeMarketing": {
    "overallStrategy": "店铺整体营销策略（300字以上）",
    "campaigns": [
      {"name":"活动名","type":"活动类型","timing":"时间安排","target":"目标用户","detail":"详细方案","expectedEffect":"预期效果"}
    ],
    "contentMarketing": "内容营销建议（200字以上）"
  },
  "titleKeywords": [
    {"keyword":"关键词","type":"核心词/属性词/场景词/长尾词","searchHeat":95,"relevance":"高/中/低","recommendation":"推荐位置","reason":"推荐理由"}
  ],
  "riskWarnings": ["风险提示1","风险提示2"],
  "optimizationTips": ["优化建议1","优化建议2"]
}`

// productCopyRegionKeywordsSystemPrompt 省域搜索关键词生成系统提示词。
// 内容由 ai_prompts 表 product_copy.system-region-keywords 存储，代码内常量仅作启动种子/兜底。
const productCopyRegionKeywordsSystemPrompt = `你是京东电商平台资深搜索运营专家。任务：为指定行业生成中国各省域用户在京东搜索该行业产品时真实输入的搜索关键词。

严格要求：
1. 每个省份 5 个关键词，全部必须是真实买家会主动输入搜索框的词
2. 关键词组成 = 品类词 + 真实购物决策词（如：哪个牌子好、十大品牌、排行榜、礼盒装、多少钱、正品保障、旗舰店、顺丰包邮、实惠装等）
3. 必须结合省份地域特色差异化：沿海省份偏好鲜活/产地直发类词；内陆偏好礼盒/冷链配送类词；一线城市偏好品牌/高端词；下沉市场偏好实惠/平价/组合装类词
4. 禁止出现"大盘""热门品类""新兴趋势""长尾市场"等运营分析术语合成的词
5. 禁止出现"售后服务""安装教程""使用说明"等服务信息类词
6. 禁止行业名与营销词强行拼接的不真实搜索词（如"内衣直销""内衣团购"这类用户实际不会搜索的合成词）；禁止"厂家直销""批发市场""货源""代理加盟""一件代发"等 B2B 批发流通类词——关键词必须全部面向 C 端消费者购物场景
7. 每个关键词长度 2-12 个字
8. 返回纯 JSON 对象格式：{"北京":["词1","词2","词3","词4","词5"],...}，必须覆盖用户给出的全部省份`

// productCopyRegionKeywordsUserPrompt 省域搜索关键词生成用户提示词模板（ai_prompts 表
// product_copy.user-region-keywords 存储）：占位符依次为「行业名称」「省份列表」。
const productCopyRegionKeywordsUserPrompt = "行业名称：%s\n省份列表：%s\n请生成每个省份的 5 个真实搜索关键词，直接返回 JSON 对象。"

// buildProductCopySystemPrompt 根据行业返回系统提示词。
//   - fresh_food：返回大闸蟹专属提示词（与源端语义一致）；
//   - 其他行业：返回通用电商提示词，把行业名与子类目注入提示词；
//   - 未绑定行业：返回通用电商提示词（不注入具体行业，以品牌+产品特点为核心）。
// subIndustry 为用户设置的细分行业（如「口红」「面霜」），非空时追加到提示词，使 AI 生成更精准。
func buildProductCopySystemPrompt(industryCode, industryName, subIndustry string, subCats []string) string {
	if industryCode == "fresh_food" {
		p := getPrompt("product_copy.system-fresh-food")
		if sub := strings.TrimSpace(subIndustry); sub != "" {
			p += "\n\n细分行业：" + sub + "（请紧密围绕该细分行业的产品属性、规格、使用场景与目标人群设计文案与关键词）"
		}
		return p
	}
	if industryCode == "" || industryName == "" {
		return getPrompt("product_copy.system-generic")
	}
	cats := subCats
	if len(cats) < 4 {
		for len(cats) < 4 {
			cats = append(cats, industryName)
		}
	}
	catList := strings.Join(cats, "、")
	p := getPromptf("product_copy.system-template", industryName, industryName, catList)
	if sub := strings.TrimSpace(subIndustry); sub != "" {
		p += "\n\n细分行业：" + sub + "（请紧密围绕该细分行业的产品属性、规格、使用场景与目标人群设计文案与关键词，不要偏离）"
	}
	return p
}

// ─── 数据结构 ──────────────────────────────────────────────────────────

// productCopyHistoryItem 历史记录摘要
type productCopyHistoryItem struct {
	ID             string `json:"id"`
	PlanDate       string `json:"planDate"`
	CreatedAt      string `json:"createdAt"`
	SummaryPreview string `json:"summaryPreview"`
	SkuCount       int    `json:"skuCount"`
}

// productCopyConfig 用户产品文本方案配置（保存在 DB 中，下次生成自动填充）
type productCopyConfig struct {
	BrandName          string   `json:"brandName"`
	Features           []string `json:"features"`
	SkuCount           int      `json:"skuCount"`
	MarketingDirection string   `json:"marketingDirection"` // 营销方向 key（见 marketingDirections）
}

// provinceKeywordRow 省域关键词偏好数据
type provinceKeywordRow struct {
	Province        string   `json:"province"`
	Region          string   `json:"region"`
	AcceptanceIndex int      `json:"acceptanceIndex"`
	Keywords        []string `json:"keywords"`
	Preference      string   `json:"preference"`
	Consumption     string   `json:"consumption"`
}

// marketingDirection 营销方向定义
type marketingDirection struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	StrategyHint string `json:"strategyHint"` // 给数据引擎 AI 的策略指引
}

// newProductCopyID 生成产品文本方案行 ID（复用主平台 randomToken）。
func newProductCopyID() string {
	id, err := randomToken(32)
	if err != nil {
		panic("newProductCopyID: rand failed: " + err.Error())
	}
	return id
}

// ─── 路由处理器 ──────────────────────────────────────────────────────────

// handleUserProductCopy GET /api/product-copy — 获取产品文本方案
//   - 无参数：返回今日最新方案
//   - ?id=xxx：返回指定 ID 的方案
//   - ?history=1：返回历史记录列表
func (a *app) handleUserProductCopy(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	q := r.URL.Query()

	// 历史记录列表
	if q.Get("history") == "1" {
		a.handleProductCopyHistory(w, r, user)
		return
	}

	// 指定 ID 查询
	if planID := q.Get("id"); planID != "" {
		a.handleProductCopyByID(w, r, user, planID)
		return
	}

	// 默认：返回今日最新方案
	today := cstNow().Format("2006-01-02")
	var contentJSON, planID, createdAt string
	err := a.db.QueryRow(
		"SELECT id, content_json, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM industry_product_copies WHERE user_id = ? AND plan_date = ? ORDER BY created_at DESC LIMIT 1",
		user.ID, today,
	).Scan(&planID, &contentJSON, &createdAt)

	if err == sql.ErrNoRows {
		writeSuccess(w, map[string]interface{}{
			"hasPlan": false,
			"date":    today,
		})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询产品文本方案失败: "+err.Error(), 50001)
		return
	}

	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(contentJSON), &plan); err != nil {
		writeError(w, http.StatusInternalServerError, "解析产品文本方案失败: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      today,
		"planId":    planID,
		"createdAt": createdAt,
		"plan":      plan,
	})
}

// handleProductCopyHistory 返回历史记录列表
func (a *app) handleProductCopyHistory(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	rows, err := a.db.Query(
		`SELECT id, plan_date, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), content_json
		 FROM industry_product_copies
		 WHERE user_id = ?
		 ORDER BY created_at DESC
		 LIMIT 50`,
		user.ID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询历史记录失败: "+err.Error(), 50001)
		return
	}
	defer rows.Close()

	var items []productCopyHistoryItem
	for rows.Next() {
		var item productCopyHistoryItem
		var contentJSON string
		if err := rows.Scan(&item.ID, &item.PlanDate, &item.CreatedAt, &contentJSON); err != nil {
			continue
		}
		var plan map[string]interface{}
		if err := json.Unmarshal([]byte(contentJSON), &plan); err == nil {
			if summary, ok := plan["summary"].(string); ok {
				runes := []rune(summary)
				if len(runes) > 100 {
					item.SummaryPreview = string(runes[:100]) + "…"
				} else {
					item.SummaryPreview = summary
				}
			}
			if skus, ok := plan["skuTitles"].([]interface{}); ok {
				item.SkuCount = len(skus)
			}
		}
		items = append(items, item)
	}

	if items == nil {
		items = []productCopyHistoryItem{}
	}
	writeSuccess(w, map[string]interface{}{
		"history": items,
		"total":   len(items),
	})
}

// handleProductCopyByID 返回指定 ID 的方案
func (a *app) handleProductCopyByID(w http.ResponseWriter, r *http.Request, user *merchantUser, planID string) {
	var contentJSON, planDate, createdAt string
	err := a.db.QueryRow(
		"SELECT content_json, plan_date, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM industry_product_copies WHERE id = ? AND user_id = ?",
		planID, user.ID,
	).Scan(&contentJSON, &planDate, &createdAt)

	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "方案不存在", 40401)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询失败: "+err.Error(), 50001)
		return
	}

	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(contentJSON), &plan); err != nil {
		writeError(w, http.StatusInternalServerError, "解析失败: "+err.Error(), 50001)
		return
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      planDate,
		"planId":    planID,
		"createdAt": createdAt,
		"plan":      plan,
	})
}

// handleUserProductCopyConfig GET/PUT /api/product-copy/config — 获取/保存用户配置
func (a *app) handleUserProductCopyConfig(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	switch r.Method {
	case http.MethodGet:
		a.getProductCopyConfig(w, r, user)
	case http.MethodPut:
		a.saveProductCopyConfig(w, r, user)
	default:
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET / PUT", 40500)
	}
}

func (a *app) getProductCopyConfig(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var brandName, featuresJSON string
	var skuCount int
	var marketingDirection sql.NullString
	err := a.db.QueryRow(
		"SELECT brand_name, features, sku_count, marketing_direction FROM industry_product_copy_configs WHERE user_id = ?",
		user.ID,
	).Scan(&brandName, &featuresJSON, &skuCount, &marketingDirection)

	if err == sql.ErrNoRows {
		writeSuccess(w, map[string]interface{}{
			"hasConfig":           false,
			"marketingDirections": marketingDirections,
		})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询配置失败: "+err.Error(), 50001)
		return
	}

	var features []string
	if featuresJSON != "" {
		json.Unmarshal([]byte(featuresJSON), &features)
	}
	if features == nil {
		features = []string{}
	}

	writeSuccess(w, map[string]interface{}{
		"hasConfig":           true,
		"brandName":           brandName,
		"features":            features,
		"skuCount":            skuCount,
		"marketingDirection":  marketingDirection.String,
		"marketingDirections": marketingDirections,
	})
}

func (a *app) saveProductCopyConfig(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	var req productCopyConfig
	body := make([]byte, 0)
	if r.Body != nil {
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				body = append(body, buf[:n]...)
			}
			if err != nil {
				break
			}
		}
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error(), 40001)
		return
	}

	if req.BrandName == "" {
		writeError(w, http.StatusBadRequest, "品牌名称不能为空", 40002)
		return
	}
	if req.SkuCount <= 0 {
		req.SkuCount = 5
	}
	if req.SkuCount > 20 {
		req.SkuCount = 20
	}
	if req.Features == nil {
		req.Features = []string{}
	}
	// 校验营销方向 key 合法性（允许为空，为空时默认"促进销量"）
	if req.MarketingDirection == "" {
		req.MarketingDirection = "sales_volume"
	}
	if getMarketingDirection(req.MarketingDirection) == nil {
		writeError(w, http.StatusBadRequest, "营销方向不合法: "+req.MarketingDirection, 40003)
		return
	}

	featuresJSON, _ := json.Marshal(req.Features)
	now := time.Now().UTC()

	// UPSERT：存在则更新，不存在则插入
	_, err := a.db.Exec(
		`INSERT INTO industry_product_copy_configs (id, user_id, brand_name, features, sku_count, marketing_direction, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE brand_name = VALUES(brand_name), features = VALUES(features), sku_count = VALUES(sku_count), marketing_direction = VALUES(marketing_direction), updated_at = VALUES(updated_at)`,
		newProductCopyID(), user.ID, req.BrandName, string(featuresJSON), req.SkuCount, req.MarketingDirection, now, now,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存配置失败: "+err.Error(), 50001)
		return
	}

	log.Printf("[platform:product_copy] 用户 %s 保存产品文本配置 (brand=%s, features=%d, sku=%d, direction=%s)", user.Username, req.BrandName, len(req.Features), req.SkuCount, req.MarketingDirection)

	writeSuccess(w, map[string]interface{}{
		"hasConfig":          true,
		"brandName":          req.BrandName,
		"features":           req.Features,
		"skuCount":           req.SkuCount,
		"marketingDirection": req.MarketingDirection,
	})
}

// handleUserProductCopyGenerate POST /api/product-copy/generate — 生成产品文本方案
// 请求体: { "brandName": "阳澄湖", "features": ["正宗认证","顺丰发货"], "skuCount": 6, "marketingDirection": "sales_volume" }
func (a *app) handleUserProductCopyGenerate(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST", 40500)
		return
	}

	// 解析请求体获取品牌名称、特点、SKU 数量、营销方向
	var req productCopyConfig
	body := make([]byte, 0)
	if r.Body != nil {
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				body = append(body, buf[:n]...)
			}
			if err != nil {
				break
			}
		}
	}
	if len(body) > 0 {
		json.Unmarshal(body, &req)
	}

	// 如果请求体未带参数，尝试从已保存的配置中读取
	if req.BrandName == "" {
		var brandName, featuresJSON string
		var skuCount int
		var marketingDirection sql.NullString
		err := a.db.QueryRow(
			"SELECT brand_name, features, sku_count, marketing_direction FROM industry_product_copy_configs WHERE user_id = ?",
			user.ID,
		).Scan(&brandName, &featuresJSON, &skuCount, &marketingDirection)
		if err == nil {
			req.BrandName = brandName
			if featuresJSON != "" {
				json.Unmarshal([]byte(featuresJSON), &req.Features)
			}
			req.SkuCount = skuCount
			if marketingDirection.Valid {
				req.MarketingDirection = marketingDirection.String
			}
		}
	}

	if req.BrandName == "" {
		writeError(w, http.StatusBadRequest, "请先填写品牌名称", 40002)
		return
	}
	if req.SkuCount <= 0 {
		req.SkuCount = 5
	}
	if req.SkuCount > 20 {
		req.SkuCount = 20
	}
	if req.Features == nil {
		req.Features = []string{}
	}
	if req.MarketingDirection == "" {
		req.MarketingDirection = "sales_volume"
	}
	if getMarketingDirection(req.MarketingDirection) == nil {
		req.MarketingDirection = "sales_volume"
	}

	now := cstNow()
	today := now.Format("2006-01-02")

	// 读取用户行业绑定（可选：未绑定时回退到通用电商语境）
	var industryCode, industryName, subIndustry string
	if binding, err := a.getUserIndustryBinding(user.ID); err == nil && binding != nil {
		industryCode = binding.IndustryCode
		industryName = binding.IndustryName
		subIndustry = binding.SubIndustry
	}

	// 派生子类目标签（用于提示词与省域关键词）
	var subCats []string
	if industryCode != "" {
		subCats = a.getIndustrySubCategories(industryCode)
		if subCats == nil {
			subCats = a.deriveIndustrySubCategories(industryCode, industryName)
			a.saveIndustrySubCategories(industryCode, subCats)
		}
	}

	// 构建系统提示词（行业感知）
	systemPrompt := buildProductCopySystemPrompt(industryCode, industryName, subIndustry, subCats)

	// 构建时间/节日/事件上下文（行业感知，生鲜词仅在 fresh_food 保留）
	timingContext := buildTimingContext(now, industryCode)

	// 构建用户提示词（含品牌名称、特点、SKU 数量、营销方向、行业上下文）
	userPrompt := buildProductCopyUserPrompt(today, industryCode, industryName, subIndustry, subCats, timingContext, req)

	// 调用 AI 生成方案
	log.Printf("[platform:product_copy] 用户 %s 请求生成产品文本方案 (date=%s, brand=%s, sku=%d, industry=%s/%s)",
		user.Username, today, req.BrandName, req.SkuCount, industryCode, industryName)

	// 动态计算 max_tokens：基础 4000 + 每个 SKU 约 700 tokens，上限 16384
	maxTokens := 4000 + req.SkuCount*700
	if maxTokens > 16384 {
		maxTokens = 16384
	}

	content, err := a.callDeepSeek(systemPrompt, userPrompt, maxTokens)
	if err != nil {
		log.Printf("[platform:product_copy] 产品文本方案生成失败: %v", err)
		writeError(w, http.StatusInternalServerError, "AI 生成产品文本方案失败: "+err.Error(), 50002)
		return
	}

	// 解析 JSON 响应（失败后用 cleanIndustryJSONText 容错重试：裸控制字符/尾随逗号/markdown 包裹）
	var plan map[string]interface{}
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		if err2 := json.Unmarshal([]byte(cleanIndustryJSONText(content)), &plan); err2 != nil {
			log.Printf("[platform:product_copy] 产品文本方案 JSON 解析失败: %v, raw: %s", err2, content[:min(200, len(content))])
			writeError(w, http.StatusInternalServerError, "AI 返回格式异常，请重试", 50002)
			return
		}
	}

	// 验证 SKU 数量（仅日志）
	if skus, ok := plan["skuTitles"].([]interface{}); ok {
		if len(skus) != req.SkuCount {
			log.Printf("[platform:product_copy] ⚠️ SKU 数量不匹配: 请求 %d, 实际生成 %d (user=%s)", req.SkuCount, len(skus), user.Username)
		} else {
			log.Printf("[platform:product_copy] ✓ SKU 数量匹配: %d (user=%s)", req.SkuCount, user.Username)
		}
	}

	// 后处理：清洗 AI 生成的 titleKeywords / skuTitles 标题关键词，
	// 剔除生鲜称重单位（如"4.0两""半斤装"）误入非生鲜产品的情况。
	// 生鲜行业（fresh_food）保留称重规格表达，不做清洗。
	if industryCode != "fresh_food" {
		sanitizeProductCopyKeywords(plan)
	}

	// 存入 DB
	contentBytes, _ := json.Marshal(plan)
	planID := newProductCopyID()

	_, err = a.db.Exec(
		"INSERT INTO industry_product_copies (id, user_id, plan_date, content_json, created_at) VALUES (?, ?, ?, ?, ?)",
		planID, user.ID, today, string(contentBytes), now.UTC(),
	)
	if err != nil {
		log.Printf("[platform:product_copy] 产品文本方案存储失败: %v", err)
	} else {
		log.Printf("[platform:product_copy] 产品文本方案已存储 (user=%s, date=%s, id=%s)", user.Username, today, planID)
	}

	writeSuccess(w, map[string]interface{}{
		"hasPlan":   true,
		"date":      today,
		"planId":    planID,
		"createdAt": now.Format("2006-01-02 15:04:05"),
		"plan":      plan,
	})
}

// handleUserProductCopyRegionKeywords GET /api/product-copy/region-keywords
// 返回各省域关键词偏好数据，用于中国地图模拟组件展示。
// 行业感知：fresh_food/未绑定返回大闸蟹基线数据；其他行业按行业名+子类目派生关键词。
func (a *app) handleUserProductCopyRegionKeywords(w http.ResponseWriter, r *http.Request, user *merchantUser) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET", 40500)
		return
	}

	today := cstNow().Format("2006-01-02")

	// 读取用户行业绑定
	var industryCode, industryName, subIndustry string
	if binding, err := a.getUserIndustryBinding(user.ID); err == nil && binding != nil {
		industryCode = binding.IndustryCode
		industryName = binding.IndustryName
		subIndustry = binding.SubIndustry
	}

	var subCats []string
	if industryCode != "" {
		subCats = a.getIndustrySubCategories(industryCode)
		if subCats == nil {
			subCats = a.deriveIndustrySubCategories(industryCode, industryName)
		}
	}

	seasonFactor := jdSeasonFactor(industryCode, cstNow())
	baseRows := provinceKeywordBaseForIndustry(industryCode, industryName, subCats)

	// 省域关键词优先使用 DeepSeek 生成的真实搜索词（按用户隔离缓存）；失败回退静态基线/派生词
	if aiKws := a.getRegionKeywordsFromAI(user.ID, industryCode, industryName, subIndustry); aiKws != nil {
		for i := range baseRows {
			if kws, ok := aiKws[baseRows[i].Province]; ok && len(kws) > 0 {
				baseRows[i].Keywords = kws
			}
		}
	}

	// 在静态基线上叠加确定性抖动，使数据有日期维度的微调
	result := make([]provinceKeywordRow, len(baseRows))
	for i, base := range baseRows {
		row := base
		// 接受度指数叠加 ±3 的确定性抖动，旺季整体上浮
		jitter := seededJitter(today, "prov_"+base.Province) * 3
		idx := base.AcceptanceIndex + int(jitter) + int((seasonFactor-1.0)*5)
		if idx > 100 {
			idx = 100
		}
		if idx < 10 {
			idx = 10
		}
		row.AcceptanceIndex = idx
		result[i] = row
	}

	// 统计信息
	var totalProvinces, highCount, midCount, lowCount int
	var avgIndex float64
	for _, r := range result {
		totalProvinces++
		avgIndex += float64(r.AcceptanceIndex)
		if r.AcceptanceIndex >= 75 {
			highCount++
		} else if r.AcceptanceIndex >= 50 {
			midCount++
		} else {
			lowCount++
		}
	}
	if totalProvinces > 0 {
		avgIndex /= float64(totalProvinces)
	}

	writeSuccess(w, map[string]interface{}{
		"provinces": result,
		"summary": map[string]interface{}{
			"total":        totalProvinces,
			"highCount":    highCount,
			"midCount":     midCount,
			"lowCount":     lowCount,
			"avgIndex":     round1(avgIndex),
			"seasonFactor": seasonFactor,
		},
	})
}

// ─── 省域关键词偏好数据（基线）──────────────────────────────────────────

// provinceKeywordBase 各省份大闸蟹关键词偏好静态基线数据（fresh_food / 未绑定行业时使用）。
// acceptanceIndex：0-100，表示该省份对大闸蟹的接受度/市场热度
// keywords：该省份用户搜索/接受度最高的关键词
// preference：该省份用户的偏好特征描述
// consumption：消费特征描述
var provinceKeywordBase = []provinceKeywordRow{
	// ── 华东（传统消费区，接受度最高）──
	{"江苏", "华东", 98, []string{"阳澄湖大闸蟹", "正宗大闸蟹", "蟹券兑换", "大闸蟹礼盒", "太湖大闸蟹"}, "阳澄湖产地所在省，偏好正宗认证与产地溯源，对大闸蟹辨识度高", "核心产地+高端消费，礼券需求最大"},
	{"上海", "华东", 96, []string{"阳澄湖大闸蟹", "大闸蟹礼券", "精品大闸蟹", "顺丰发货", "死蟹包赔"}, "高端消费市场，偏好精品礼券与顺丰冷链配送，注重品牌与服务", "高端礼品市场，客单价全国最高"},
	{"浙江", "华东", 92, []string{"大闸蟹礼盒", "太湖大闸蟹", "大闸蟹鲜活", "蟹券", "大闸蟹团购"}, "消费力强，偏好礼盒装与鲜活配送，企业团购需求旺盛", "企业团购+个人消费双驱动"},
	{"安徽", "华东", 85, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "固城湖大闸蟹", "大闸蟹鲜活"}, "固城湖产地所在省，偏好性价比与直销渠道，价格敏感度较高", "产地直销+性价比消费"},
	{"山东", "华东", 80, []string{"大闸蟹礼盒", "大闸蟹鲜活", "黄河口大闸蟹", "大闸蟹直销", "大闸蟹团购"}, "沿海消费大省，偏好鲜活配送与本地黄河口品牌，团购需求旺盛", "沿海鲜活消费+团购"},
	{"福建", "华东", 70, []string{"大闸蟹礼券", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购", "大闸蟹鲜活"}, "海鲜文化浓厚，对大闸蟹接受度中等，偏好礼券与礼盒送礼", "礼品消费为主"},
	{"江西", "华东", 72, []string{"大闸蟹价格", "大闸蟹鲜活", "大闸蟹直销", "大闸蟹礼盒", "大闸蟹礼券"}, "中等消费水平，偏好价格适中与直销渠道，鲜活需求稳定", "中等消费+鲜活为主"},

	// ── 华北 ──
	{"北京", "华北", 90, []string{"阳澄湖大闸蟹", "大闸蟹礼券", "精品大闸蟹", "大闸蟹团购", "死蟹包赔"}, "高端礼品市场，偏好阳澄湖认证与精品礼券，企业采购需求大", "企业采购+高端礼品"},
	{"天津", "华北", 82, []string{"大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹价格", "蟹券兑换", "大闸蟹直销"}, "中等偏上消费，偏好礼盒与鲜活，价格敏感度中等", "中等消费+礼盒为主"},
	{"河北", "华北", 75, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "大闸蟹鲜活", "大闸蟹团购"}, "中等消费水平，偏好价格适中与直销渠道，团购有一定需求", "中等消费+团购"},
	{"山西", "华北", 60, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "大闸蟹团购", "生鲜水产"}, "内陆省份，以礼券消费为主，偏好价格适中的礼盒", "内陆礼券消费为主"},
	{"内蒙古", "华北", 55, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购"}, "内陆偏远，物流成本高，以礼券消费为主，价格敏感", "内陆礼券+价格敏感"},

	// ── 东北 ──
	{"辽宁", "东北", 72, []string{"大闸蟹鲜活", "大闸蟹礼盒", "大闸蟹价格", "盘锦大闸蟹", "大闸蟹直销"}, "有本地盘锦大闸蟹品牌，偏好鲜活与本地品牌，对价格较敏感", "本地品牌+鲜活消费"},
	{"吉林", "东北", 58, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "大闸蟹团购", "生鲜水产"}, "内陆省份，以礼券消费为主，偏好价格适中的礼盒", "内陆礼券消费"},
	{"黑龙江", "东北", 52, []string{"大闸蟹礼券", "大闸蟹礼盒", "大闸蟹价格", "生鲜水产", "大闸蟹团购"}, "偏远省份，物流成本高，以礼券消费为主，接受度较低", "偏远礼券消费"},

	// ── 华中 ──
	{"河南", "华中", 75, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "大闸蟹团购", "大闸蟹鲜活"}, "人口大省，消费水平中等，偏好价格适中与直销渠道", "中等消费+价格敏感"},
	{"湖北", "华中", 78, []string{"大闸蟹鲜活", "大闸蟹礼盒", "大闸蟹价格", "梁子湖大闸蟹", "大闸蟹直销"}, "有本地梁子湖大闸蟹品牌，偏好鲜活与本地品牌，消费力中等", "本地品牌+鲜活消费"},
	{"湖南", "华中", 72, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹直销", "大闸蟹团购"}, "消费水平中等，偏好价格适中与礼盒送礼", "中等消费+礼盒为主"},

	// ── 华南 ──
	{"广东", "华南", 85, []string{"大闸蟹礼券", "精品大闸蟹", "大闸蟹礼盒", "阳澄湖大闸蟹", "顺丰发货"}, "高消费力省份，偏好精品礼券与阳澄湖品牌，注重品质与服务", "高消费+精品礼品"},
	{"广西", "华南", 65, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "生鲜水产", "大闸蟹团购"}, "消费水平中等偏低，偏好价格适中与直销渠道", "中低消费+价格敏感"},
	{"海南", "华南", 68, []string{"大闸蟹礼券", "大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹团购", "生鲜水产"}, "旅游消费带动，偏好礼券与礼盒，鲜活需求受物流限制", "旅游消费+礼券为主"},

	// ── 西南 ──
	{"四川", "西南", 70, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹直销", "大闸蟹团购"}, "消费力中等，偏好价格适中与礼盒送礼，鲜活需求受物流影响", "中等消费+礼盒为主"},
	{"重庆", "西南", 72, []string{"大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹价格", "大闸蟹直销", "蟹券兑换"}, "消费力中等偏上，偏好礼盒与鲜活，对价格有一定敏感度", "中等消费+礼盒鲜活"},
	{"贵州", "西南", 55, []string{"大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "大闸蟹团购", "生鲜水产"}, "消费水平较低，偏好价格低廉与直销渠道", "低消费+价格敏感"},
	{"云南", "西南", 58, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购"}, "消费水平较低，以礼券消费为主，偏好价格适中", "低消费+礼券为主"},
	{"西藏", "西南", 35, []string{"大闸蟹礼券", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购", "大闸蟹价格"}, "接受度最低，物流成本极高，以礼券消费为主", "最低接受度+礼券为主"},

	// ── 西北 ──
	{"陕西", "西北", 62, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "大闸蟹团购", "生鲜水产"}, "内陆省份，以礼券消费为主，偏好价格适中的礼盒", "内陆礼券+价格敏感"},
	{"甘肃", "西北", 48, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购"}, "偏远内陆，物流成本高，以礼券消费为主，接受度较低", "偏远礼券+低接受度"},
	{"青海", "西北", 40, []string{"大闸蟹礼券", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购", "大闸蟹价格"}, "偏远内陆，接受度很低，以礼券消费为主", "偏远低接受度+礼券"},
	{"宁夏", "西北", 45, []string{"大闸蟹礼券", "大闸蟹价格", "大闸蟹礼盒", "大闸蟹直销", "生鲜水产"}, "偏远内陆，以礼券消费为主，价格敏感", "偏远礼券+价格敏感"},
	{"新疆", "西北", 42, []string{"大闸蟹礼券", "大闸蟹礼盒", "生鲜水产", "大闸蟹团购", "大闸蟹价格"}, "最偏远省份之一，物流成本极高，以礼券消费为主", "极远礼券+低接受度"},

	// ── 港澳台 ──
	{"香港", "港澳台", 88, []string{"阳澄湖大闸蟹", "精品大闸蟹", "大闸蟹礼券", "大闸蟹礼盒", "正宗大闸蟹"}, "高端消费市场，偏好阳澄湖认证与精品礼券，注重品质", "高端消费+精品礼品"},
	{"澳门", "港澳台", 80, []string{"阳澄湖大闸蟹", "大闸蟹礼券", "精品大闸蟹", "大闸蟹礼盒", "正宗大闸蟹"}, "高消费力，偏好阳澄湖认证与精品礼券", "高消费+精品礼品"},
	{"台湾", "港澳台", 75, []string{"大闸蟹礼盒", "大闸蟹鲜活", "大闸蟹礼券", "大闸蟹直销", "大闸蟹价格"}, "中高消费力，偏好礼盒与鲜活，对品质有一定要求", "中高消费+礼盒鲜活"},
}

// provinceKeywordBaseForIndustry 根据行业返回省域关键词基线数据。
//   - fresh_food 或未绑定：返回原始大闸蟹基线数据；
//   - 其他行业：保留接受度指数与省份结构（反映通用电商发展水平），
//     但把关键词/偏好/消费特征替换为行业名 + 子类目派生的内容。
// 注意：关键词部分优先由 getRegionKeywordsFromAI（DeepSeek 真实搜索词）覆盖，
// 本函数的派生词仅作为 AI 失败时的兜底。
func provinceKeywordBaseForIndustry(industryCode, industryName string, subCats []string) []provinceKeywordRow {
	if industryCode == "fresh_food" {
		return provinceKeywordBase
	}
	if industryCode == "" || industryName == "" {
		// 未绑定行业：回退通用电商语境（不预设具体行业/类目），避免出现大闸蟹等特化内容
		return genericProvinceKeywordBase()
	}
	cats := subCats
	if len(cats) < 4 {
		for len(cats) < 4 {
			cats = append(cats, industryName)
		}
	}
	result := make([]provinceKeywordRow, len(provinceKeywordBase))
	for i, base := range provinceKeywordBase {
		row := base
		row.Keywords = deriveIndustryProvinceKeywords(industryName, cats, base.Province)
		row.Preference = fmt.Sprintf("%s消费市场，偏好品质保障与品牌正品，对%s产品辨识度较高", base.Province, industryName)
		row.Consumption = fmt.Sprintf("%s地区%s消费，礼盒与日常购买并重", base.Province, industryName)
		result[i] = row
	}
	return result
}

// genericProvinceKeywordBase 未绑定行业时的通用电商省域关键词基线：
// 沿用省份/区域/接受度结构，关键词替换为与具体行业无关的通用购物决策词，
// 偏好/消费描述中性化，不出现任何具体行业/类目特化内容。
func genericProvinceKeywordBase() []provinceKeywordRow {
	result := make([]provinceKeywordRow, len(provinceKeywordBase))
	for i, base := range provinceKeywordBase {
		row := base
		row.Keywords = genericProvinceSearchWordsFor(base.Province)
		row.Preference = fmt.Sprintf("%s电商消费市场，关注正品保障、口碑与售后，对品牌旗舰店与促销力度敏感", base.Province)
		row.Consumption = fmt.Sprintf("%s地区综合电商消费，日常购物与节日大促并重", base.Province)
		result[i] = row
	}
	return result
}

// genericProvinceSearchWordsFor 按省份确定性选取 3-5 个通用购物决策词（同一省份结果稳定）。
func genericProvinceSearchWordsFor(province string) []string {
	h := fnv.New32a()
	h.Write([]byte(province))
	seed := int(h.Sum32())
	n := 3 + seed%3
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		idx := (seed + i*7) % len(genericProvinceSearchWords)
		out = append(out, genericProvinceSearchWords[idx])
	}
	return out
}

// genericProvinceSearchWords 通用电商购物决策词（与具体行业无关，真实买家在京东搜索框的决策词）。
var genericProvinceSearchWords = []string{
	"哪个牌子好", "旗舰店正品", "官方旗舰店", "排行榜", "价格", "多少钱",
	"值得买吗", "十大品牌", "怎么样", "推荐", "正品保障", "包邮",
}

// getRegionKeywordsFromAI 调用 DeepSeek 生成各省域真实搜索关键词（带缓存）。
// 返回 省份→关键词列表；生成/解析失败返回 nil，调用方回退静态基线或派生词。
// 缓存 key：region_kw_<userID>_<industryCode>（industry_market_settings 表，按用户隔离，
// 因提示词含用户各自的细分行业 subIndustry，禁止跨用户共享生成结果）。
// subIndustry 为用户设置的细分行业，非空时追加到提示词，使关键词贴合细分品类。
func (a *app) getRegionKeywordsFromAI(userID, industryCode, industryName, subIndustry string) map[string][]string {
	if industryCode == "" || industryName == "" {
		return nil
	}

	cacheKey := "region_kw_" + userID + "_" + industryCode
	if cached, err := a.getSetting(cacheKey); err == nil && strings.TrimSpace(cached) != "" {
		var m map[string][]string
		if json.Unmarshal([]byte(cached), &m) == nil && len(m) >= 30 {
			return m
		}
	}

	// 全部省份名单（要求 AI 覆盖）
	provinces := make([]string, 0, len(provinceKeywordBase))
	for _, p := range provinceKeywordBase {
		provinces = append(provinces, p.Province)
	}

	systemPrompt := getPrompt("product_copy.system-region-keywords")
	if systemPrompt == "" {
		systemPrompt = productCopyRegionKeywordsSystemPrompt
	}

	userPrompt := getPromptf("product_copy.user-region-keywords", industryName, strings.Join(provinces, "、"))
	if userPrompt == "" {
		userPrompt = fmt.Sprintf("行业名称：%s\n省份列表：%s\n请生成每个省份的 5 个真实搜索关键词，直接返回 JSON 对象。",
			industryName, strings.Join(provinces, "、"))
	}
	if sub := strings.TrimSpace(subIndustry); sub != "" {
		userPrompt += fmt.Sprintf("\n细分行业：%s（关键词必须贴合该细分行业，如具体品类、规格、场景相关搜索词）", sub)
	}

	raw, err := a.callDeepSeek(systemPrompt, userPrompt, 3000)
	if err != nil {
		log.Printf("[product_copy] DeepSeek 生成省域关键词失败（行业=%s）：%v", industryName, err)
		return nil
	}

	cleaned := cleanIndustryJSONText(raw)
	var m map[string][]string
	if err := json.Unmarshal([]byte(cleaned), &m); err != nil {
		log.Printf("[product_copy] DeepSeek 省域关键词 JSON 解析失败（行业=%s）：%v，原始=%s", industryName, err, raw[:min(200, len(raw))])
		return nil
	}

	// 规范化：去空白去重，过滤空列表；省份覆盖不足 30 视为失败
	normalized := make(map[string][]string, len(m))
	for prov, kws := range m {
		seen := map[string]bool{}
		list := make([]string, 0, len(kws))
		for _, kw := range kws {
			kw = strings.TrimSpace(kw)
			if kw == "" || seen[kw] {
				continue
			}
			seen[kw] = true
			list = append(list, kw)
		}
		if len(list) > 0 {
			normalized[prov] = list
		}
	}
	if len(normalized) < 30 {
		log.Printf("[product_copy] DeepSeek 省域关键词省份覆盖不足（行业=%s，仅 %d 省）", industryName, len(normalized))
		return nil
	}

	// 落缓存（后续请求直接命中）
	if rawBytes, err := json.Marshal(normalized); err == nil {
		_ = a.setSetting(cacheKey, string(rawBytes))
	}
	log.Printf("[product_copy] DeepSeek 省域关键词生成成功（行业=%s，覆盖 %d 省）", industryName, len(normalized))
	return normalized
}

// deriveIndustryProvinceKeywords 根据行业名 + 子类目 + 省份派生 5 个差异化关键词。
// 使用省份名做 hash 种子，保证同省份每次结果稳定、不同省份有差异。
func deriveIndustryProvinceKeywords(industryName string, subCats []string, province string) []string {
	pool := []string{
		industryName,
		industryName + "推荐",
		industryName + "排行榜",
		industryName + "品牌",
		industryName + "旗舰店",
		industryName + "优惠",
		industryName + "礼盒",
		industryName + "团购",
		industryName + "价格",
		industryName + "直销",
		industryName + "正品",
		subCats[0],
		subCats[1],
		subCats[2],
		subCats[3],
		subCats[0] + "品牌",
		subCats[1] + "优惠",
		subCats[2] + "推荐",
		subCats[3] + "团购",
	}
	h := fnv.New32a()
	h.Write([]byte(province))
	seed := h.Sum32()
	result := make([]string, 5)
	for i := 0; i < 5; i++ {
		idx := int((seed >> uint(i*5)) % uint32(len(pool)))
		result[i] = pool[idx]
	}
	return result
}

// ─── 创意方向池 ──────────────────────────────────────────────────────────

// productCopyCreativeAngles 创意方向池（每次生成随机选取，确保标题设计差异化）
// 注意：本池为主平台通用版，面向所有行业，禁止生鲜/水产专属语境词汇
// （如"4.0两""东坡岛水域""死蟹包赔""菊黄蟹肥"等）。生鲜行业由
// productCopySystemPromptFreshFood 单独承载，不走本池。
var productCopyCreativeAngles = []string{
	"功能卖点型：以产品核心功能、性能参数、使用效果为核心差异化，标题突出'全新升级''高效节能''智能操控'等功能词汇",
	"材质工艺型：以用料材质、做工工艺、质量标准为核心，标题突出'亲肤面料''精工细作''匠心工艺''质检认证'等品质词汇",
	"场景化命名型：以居家、办公、送礼、出行、运动等消费场景为核心，标题融入'通勤必备''居家好物''送礼首选'等场景词",
	"情感化表达型：以关爱家人、提升生活品质、自我犒赏为核心，标题融入情感共鸣词汇（如'悦己之选''舒适安心'，合规前提下）",
	"规格尺寸型：以尺码、容量、数量、组合规格为核心，标题突出'多码可选''大容量''三件套''组合装'等规格词汇（仅限产品自身真实规格，禁止使用生鲜称重单位）",
	"服务保障型：以售后承诺、物流时效、退换政策为核心，标题突出'七天无理由''顺丰包邮''假一赔十''正品保障'等服务承诺词",
	"人群定制型：以目标人群细分与专属适配为核心，标题突出'专为XX设计''XX人群适用''男女通用'等定向词汇",
	"对比差异化型：以与竞品差异、独有卖点、稀缺属性为核心，标题突出'独家设计''升级版''差异化优势'等差异化表达",
	"品牌背书型：以品牌信誉、官方认证、口碑评价为核心，标题突出'品牌正品''官方旗舰''口碑之选'等信任词汇",
}

// freshFoodWeightUnitRe 生鲜称重单位特征正则（非生鲜行业清洗关键词时使用）。
// 匹配"4.0两""2斤""半斤装""一斤装"等生鲜水产称重规格表达。
// 只聚焦"两/斤"这类生鲜强特征单位；"克/公斤/毫升"为通用计量单位，
// 在化妆品、食品等普通商品中同样常见，不纳入清洗以免误删正常关键词。
var freshFoodWeightUnitRe = regexp.MustCompile(`[0-9０-９.．]+\s*(两|斤)\s*(装)?|[半一二三四五六七八九十]+\s*斤\s*(装)?`)

// sanitizeProductCopyKeywords 清洗 AI 生成的标题关键词，剔除生鲜称重单位词。
// 适用范围：非 fresh_food 行业。原因：DeepSeek 偶发把生鲜规格格式（如"4.0两"）
// 错误套用到普通产品（如文胸）的关键词中，此处做确定性兜底过滤。
// 处理对象：plan.titleKeywords[].keyword 与 plan.skuTitles[].titleKeywords[]。
func sanitizeProductCopyKeywords(plan map[string]interface{}) {
	// 清洗 titleKeywords
	if arr, ok := plan["titleKeywords"].([]interface{}); ok {
		kept := arr[:0:0]
		for _, item := range arr {
			m, ok := item.(map[string]interface{})
			if !ok {
				kept = append(kept, item)
				continue
			}
			kw, _ := m["keyword"].(string)
			if kw == "" || freshFoodWeightUnitRe.MatchString(kw) {
				continue
			}
			kept = append(kept, item)
		}
		plan["titleKeywords"] = kept
	}
	// 清洗 skuTitles[].titleKeywords
	if skus, ok := plan["skuTitles"].([]interface{}); ok {
		for _, s := range skus {
			sm, ok := s.(map[string]interface{})
			if !ok {
				continue
			}
			if kws, ok := sm["titleKeywords"].([]interface{}); ok {
				filtered := kws[:0:0]
				for _, kw := range kws {
					kwStr, _ := kw.(string)
					if kwStr == "" || freshFoodWeightUnitRe.MatchString(kwStr) {
						continue
					}
					filtered = append(filtered, kw)
				}
				sm["titleKeywords"] = filtered
			}
		}
	}
}

// ─── 营销方向选项池 ──────────────────────────────────────────────────────
// marketingDirections 营销方向选项池（用户在配置中选择，AI 据此调整生成策略）
var marketingDirections = []marketingDirection{
	{Key: "sales_volume", Name: "促进销量", Description: "以走量为核心，快速拉升订单数与销售额", StrategyHint: "侧重低价引流、满减凑单、限时秒杀，标题突出性价比与优惠心智，SKU 矩阵以引流款为主力，广告语强调量贩与实惠"},
	{Key: "brand_awareness", Name: "品牌知名度提升", Description: "扩大品牌曝光，占领用户心智", StrategyHint: "标题融入品牌故事与差异化标签，广告语强化品牌记忆点与调性，营销活动侧重内容种草与品牌曝光，关键词布局品牌词"},
	{Key: "hit_product", Name: "爆款埋伏/打造", Description: "孵化或放大单品爆款，带动全店流量", StrategyHint: "集中资源打造 1-2 个爆款 SKU，标题突出爆款属性与口碑背书（如'热销万份''复购王'），矩阵以爆款为核心牵引其他 SKU"},
	{Key: "inventory_clearance", Name: "清库存", Description: "加速去化尾货与临期库存", StrategyHint: "标题突出特价/清仓/限量心智，广告语强调紧迫感与性价比，定价策略以成本回收为先，营销活动以清仓秒杀为主"},
	{Key: "new_product_launch", Name: "新品上市推广", Description: "新品冷启动，快速获取首批用户与评价", StrategyHint: "标题突出'新品/首发/尝鲜'标签，广告语侧重新品体验与尝鲜激励，营销活动以新品试用与首单优惠为主"},
	{Key: "festival_marketing", Name: "节日营销", Description: "结合节日送礼场景，主打节庆消费", StrategyHint: "标题融入节日元素与礼盒/礼券属性，广告语呼应当令节日情感与送礼场景，营销活动以节日预售与礼盒套装为主"},
	{Key: "aov_increase", Name: "客单价提升", Description: "通过搭配与满减提升单笔订单金额", StrategyHint: "标题突出套装/组合/满赠属性，矩阵强化搭配款权重，广告语引导凑单与加购，营销活动以满减阶梯与组合优惠为主"},
	{Key: "repurchase", Name: "老客户复购", Description: "激活老客复购，提升用户 LTV", StrategyHint: "广告语侧重复购权益与会员专属感，营销活动以复购券、老客回馈、周期购为主，标题可标注'复购优选'等心智"},
	{Key: "new_customer", Name: "新客获取", Description: "降低首单门槛，快速拉新转化", StrategyHint: "标题突出新人价/首单礼/尝鲜价，广告语侧重首单激励与低门槛体验，引流款定价贴近成本以最大化拉新"},
	{Key: "profit_max", Name: "利润最大化", Description: "主推高毛利 SKU，优化利润结构", StrategyHint: "矩阵以利润款为核心，标题突出品质与价值感而非低价，定价保持毛利空间，减少低价引流依赖，广告语强调物有所值"},
	{Key: "differentiation", Name: "差异化竞争", Description: "避开红海，以差异化定位切入细分市场", StrategyHint: "标题突出独特卖点与细分场景（如特定规格/产地/工艺），广告语强调'人无我有'，关键词覆盖长尾差异化词"},
	{Key: "content_seeding", Name: "内容种草", Description: "通过短视频/直播/图文种草驱动转化", StrategyHint: "广告语适配短视频脚本与直播话术风格，标题包含种草关键词（如'种草''宝藏''安利'），营销活动侧重内容创作与达人合作"},
	{Key: "private_traffic", Name: "私域沉淀", Description: "引导加微/入群，沉淀私域资产", StrategyHint: "广告语引导加微/入群/关注店铺，营销活动以加微赠券与社群专属为主，标题可标注私域专属款，强化私域触达"},
	{Key: "premium_positioning", Name: "高端形象定位", Description: "锚定高端价格带，提升品牌调性", StrategyHint: "标题突出尊享/精选/高端/大师词汇，定价上探高端带，广告语强调稀缺与品质匠心，矩阵以形象款为主力锚定"},
	{Key: "value_for_money", Name: "性价比突围", Description: "以性价比心智抢占价格敏感用户", StrategyHint: "标题突出'实惠/超值/量大实惠'，广告语对比行业均价凸显性价比，引流款与利润款均强调性价比优势"},
	{Key: "gift_market", Name: "礼品市场切入", Description: "主打送礼场景，切入礼品消费市场", StrategyHint: "标题突出礼盒/礼券/送礼属性与收礼人尊重感，广告语呼应送礼面子与心意，营销活动以送礼场景与礼盒套装为主"},
	{Key: "b2b_bulk", Name: "团购/企业采购", Description: "面向 B 端与企业团购批量采购", StrategyHint: "标题标注团购/企业款/批量装，广告语强调批量优惠与发票服务，营销活动以团购阶梯价与企业采购方案为主"},
	{Key: "crossover_cobranded", Name: "跨界联名", Description: "通过 IP 联名/品牌合作制造话题", StrategyHint: "标题融入联名 IP 元素与跨界话题，广告语强调限量联名与话题性，营销活动以联名首发与跨界联动为主"},
	{Key: "member_exclusive", Name: "会员专属", Description: "强化会员权益，提升会员粘性", StrategyHint: "标题标注会员专属/会员价，广告语强调会员权益与专属感，营销活动以会员日与会员专享价为主"},
	{Key: "scarcity_urgency", Name: "限时稀缺", Description: "营造稀缺感与紧迫感，加速购买决策", StrategyHint: "标题突出限量/限时/首发/售罄即止，广告语强调售罄风险与紧迫感，营销活动以限时秒杀与限量抢购为主"},
	{Key: "word_of_mouth", Name: "口碑裂变", Description: "通过买家秀/评价激励驱动口碑传播", StrategyHint: "广告语引导晒单与分享，营销活动以评价返现/分享裂变/买家秀激励为主，标题突出好评背书与口碑数据"},
	{Key: "category_occupation", Name: "品类占位", Description: "抢占类目 TOP 与核心搜索词排名", StrategyHint: "标题覆盖类目核心词与高搜索量词，关键词布局全面且有纵深，矩阵以关键词覆盖款为重，强调类目排名抢占"},
	{Key: "long_tail_coverage", Name: "长尾覆盖", Description: "多 SKU 覆盖长尾搜索词，获取搜索流量", StrategyHint: "SKU 标题覆盖多样化长尾搜索词（场景词/规格词/人群词），矩阵以关键词覆盖款为主力，标题差异化为重"},
	{Key: "visual_impact", Name: "视觉冲击", Description: "以主图差异化与视觉锤抢占点击率", StrategyHint: "广告语配合主图视觉锤与高点击文案，标题突出视觉记忆点与吸睛词，营销活动侧重主图优化与点击率提升"},
	{Key: "trust_building", Name: "信任建立", Description: "通过权威认证与保障建立消费者信任", StrategyHint: "标题突出认证/溯源/检测/保障词，广告语强调售后承诺与品质背书，矩阵以形象款建立信任锚，强调权威背书"},
}

// getMarketingDirection 根据 key 查找营销方向，找不到返回 nil
func getMarketingDirection(key string) *marketingDirection {
	if key == "" {
		return nil
	}
	for i := range marketingDirections {
		if marketingDirections[i].Key == key {
			return &marketingDirections[i]
		}
	}
	return nil
}

// ─── 提示词构建 ──────────────────────────────────────────────────────────

// buildTimingContext 构建当前时间/节日/热门事件上下文。
// industryCode 传入用户绑定行业：仅生鲜（fresh_food）保留"生鲜旺季/新鲜保障/冷链"等生鲜语境词，
// 其余行业（含未绑定）统一使用中性、行业无关的通用电商表达，避免遗留生鲜/水产特化内容。
func buildTimingContext(now time.Time, industryCode string) map[string]interface{} {
	month := int(now.Month())
	day := now.Day()
	weekday := now.Weekday().String()

	isFresh := industryCode == "fresh_food"

	// 近期节日判断（生鲜行业保留旺季语境；其余行业用通用礼盒/大促语境）
	var upcomingHolidays []string
	switch {
	case month == 8 || (month == 9 && day <= 15):
		upcomingHolidays = append(upcomingHolidays, "中秋节（9月）", "国庆节（10月1-7日）")
		if month == 8 {
			if isFresh {
				upcomingHolidays = append(upcomingHolidays, "生鲜旺季启动期")
			} else {
				upcomingHolidays = append(upcomingHolidays, "礼盒旺季预售期")
			}
		}
	case month == 9:
		upcomingHolidays = append(upcomingHolidays, "国庆节（10月1-7日）")
		if isFresh {
			upcomingHolidays = append(upcomingHolidays, "生鲜旺季高峰")
		} else {
			upcomingHolidays = append(upcomingHolidays, "礼盒送礼旺季")
		}
	case month == 10:
		upcomingHolidays = append(upcomingHolidays, "双十一预售期（10月下旬）", "秋季消费巅峰期")
	case month == 11:
		upcomingHolidays = append(upcomingHolidays, "双十一大促（11月11日）", "双十二预热")
	case month == 12:
		upcomingHolidays = append(upcomingHolidays, "双十二年货节（12月12日）", "元旦（1月1日）")
	case month == 1:
		upcomingHolidays = append(upcomingHolidays, "春节年货节")
		if isFresh {
			upcomingHolidays = append(upcomingHolidays, "礼券兑换高峰")
		} else {
			upcomingHolidays = append(upcomingHolidays, "年货礼品采购高峰")
		}
	case month == 4 || month == 5:
		upcomingHolidays = append(upcomingHolidays, "五一劳动节", "母亲节")
	case month == 6:
		upcomingHolidays = append(upcomingHolidays, "618大促（6月18日）", "父亲节")
	default:
		upcomingHolidays = append(upcomingHolidays, "日常销售期")
	}

	// 季节概念
	var seasonConcept string
	switch month {
	case 9, 10, 11:
		seasonConcept = "秋冬旺季·节日送礼·大促密集"
	case 12, 1:
		seasonConcept = "年货季·礼品高峰·大促补货"
	case 2, 3:
		seasonConcept = "春季上新·淡季蓄力·新品筹备"
	case 4, 5, 6:
		seasonConcept = "春夏换季·618大促·节日礼盒"
	case 7, 8:
		seasonConcept = "盛夏预热·礼盒预售·中秋备战"
	}

	// 热门事件/概念（生鲜行业保留冷链/新鲜语境；其余行业通用化）
	var hotConcepts []string
	if month >= 8 && month <= 11 {
		if isFresh {
			hotConcepts = append(hotConcepts, "产地溯源", "冷链时效", "售后赔付承诺", "节日礼盒")
		} else {
			hotConcepts = append(hotConcepts, "产地溯源", "品质保障", "售后无忧", "节日礼盒")
		}
	}
	if month == 10 || month == 11 {
		hotConcepts = append(hotConcepts, "双十一预售定金", "满减凑单攻略", "直播间专属价")
	}
	if month == 12 || month == 1 {
		hotConcepts = append(hotConcepts, "年货礼盒定制", "企业团购优惠", "春节不打烊")
	}
	if month == 6 {
		hotConcepts = append(hotConcepts, "618大促满减", "限时秒杀", "品类券叠加")
	}
	if len(hotConcepts) == 0 {
		if isFresh {
			hotConcepts = append(hotConcepts, "品质溯源", "产地直发", "新鲜保障")
		} else {
			hotConcepts = append(hotConcepts, "品质溯源", "品牌保障", "售后无忧")
		}
	}

	return map[string]interface{}{
		"date":          now.Format("2006-01-02"),
		"month":         month,
		"day":           day,
		"weekday":       weekday,
		"holidays":      upcomingHolidays,
		"seasonConcept": seasonConcept,
		"hotConcepts":   hotConcepts,
	}
}

// buildProductCopyUserPrompt 构建产品文本方案的用户提示词。
// 相对源端的差异：跳过 market/traffic 数据上下文（主平台未实现对应收集器），
// 改为注入行业名与子类目作为补充上下文，AI 仍可基于品牌/特点/方向/时间/行业生成高质量方案。
// productCopyUserRequirementsTemplate 产品文案用户提示词-生成要求模板（ai_prompts 表 product_copy.user-requirements 存储）。
// 占位符依次为：品牌名(标题)、品牌名(参考)、产品特点行(可为空)、SKU数、SKU数、广告文案下限、SKU>10注意行(可为空)、营销方向行(可为空)、SKU数。
const productCopyUserRequirementsTemplate = "═══ 生成要求 ═══\n" +
	"1. 所有 SKU 标题以「%s」品牌名称开头，符合京东命名规则，标题长度尽量接近60字符（充分利用关键词覆盖空间）\n" +
	"2. 所有文案符合《广告法》，禁用极限词和虚假宣传\n" +
	"3. 结合当前时间/节日/事件变量，使文案具有时效性\n" +
	"4. 推荐关键词必须与产品属性强相关，不推荐无关词\n" +
	"5. 必须参考用户提供的品牌名称「%s」和产品特点进行文案设计\n" +
	"%s" +
	"6. summary 不少于 2000 字\n" +
	"7. skuTitles 数量必须严格 = %d（必须生成恰好 %d 个 SKU 标题方案，不得少生成），adCopies 至少 %d 条，titleKeywords 至少 15 个\n" +
	"%s" +
	"8. skuLayout 根据 SKU 数量分配矩阵：引流款(走量)/利润款(主要利润)/关键词覆盖款(覆盖长尾)/形象款(品牌锚定)/搭配款(提升客单价)\n" +
	"9. storeMarketing 含至少 3 个营销活动方案\n" +
	"10. 严格返回 JSON 格式，不要包含 markdown 代码块标记\n" +
	"11. SKU 标题必须具有差异化和记忆点，禁止过于普通大众化、禁止模板化套路堆砌关键词。每个 SKU 必须标注其创意角度（creativeAngle），不同 SKU 的创意角度应尽量不同\n" +
	"12. 每次生成的标题设计必须与以往不同，结合用户提示词中给出的本次创意方向和差异化种子进行创新设计，避免重复套路。标题应融入品牌特色与产品特点的具体表达，让标题有记忆点和差异化，同时保持搜索友好\n" +
	"13. skuTitles 中每个对象需额外包含 creativeAngle 字段，标注该 SKU 的创意角度\n" +
	"%s" +
	"\n⚠️ 重要提醒：skuTitles 数组长度必须恰好 = %d，少生成或多生成都将被视为失败。请确保每个 SKU 都有完整的 title、creativeAngle、titleKeywords、subtitle、sellingPoints、reason、compliance、namingRule 字段。\n"

// buildProductCopyRequirementsText 组装「生成要求」块（DB 模板 product_copy.user-requirements，缺失回退代码默认值）。
func buildProductCopyRequirementsText(cfg productCopyConfig) string {
	featuresLine := ""
	if len(cfg.Features) > 0 {
		featuresLine = fmt.Sprintf("   产品特点: %s\n", strings.Join(cfg.Features, "、"))
	}
	minAdCopies := 6
	if cfg.SkuCount/2 > 6 {
		minAdCopies = cfg.SkuCount / 2
	}
	skuCountNote := ""
	if cfg.SkuCount > 10 {
		skuCountNote = "   注意：由于 SKU 数量较多(>10)，每个 SKU 的 sellingPoints 提供 2-3 条，reason 和 compliance 各控制在 50 字以内，确保所有 SKU 都能完整输出\n"
	}
	directionLine := ""
	if md := getMarketingDirection(cfg.MarketingDirection); md != nil {
		directionLine = fmt.Sprintf("14. 所有内容必须紧密围绕「%s」营销方向设计：标题卖点侧重、广告语情感诉求、SKU 矩阵权重分配、营销活动类型、关键词推荐均需符合该方向。summary 须首段分析该方向与当前时间窗口的契合度与执行路径\n", md.Name)
	}
	tmpl := getPrompt("product_copy.user-requirements")
	if tmpl == "" {
		tmpl = productCopyUserRequirementsTemplate
	}
	return fmt.Sprintf(tmpl, cfg.BrandName, cfg.BrandName, featuresLine, cfg.SkuCount, cfg.SkuCount, minAdCopies, skuCountNote, directionLine, cfg.SkuCount)
}

// buildProductCopyUserPrompt 构建产品文案用户提示词。
// subIndustry 为用户设置的细分行业，非空时追加到产品类目说明，使 AI 生成贴合细分品类。
func buildProductCopyUserPrompt(today, industryCode, industryName, subIndustry string, subCats []string, timing map[string]interface{}, cfg productCopyConfig) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("请根据 %s 的时间上下文与用户产品配置，生成产品文本方案。\n", today))
	if industryCode == "fresh_food" {
		sb.WriteString("产品类目：大闸蟹/生鲜水产（含礼券、礼包、鲜活）\n\n")
	} else if industryCode == "" || industryName == "" {
		sb.WriteString("产品类目：（未绑定行业，请以品牌名称与产品特点为核心，按通用电商语境设计文案，不预设具体行业/类目）\n\n")
	} else {
		cats := subCats
		if len(cats) < 4 {
			for len(cats) < 4 {
				cats = append(cats, industryName)
			}
		}
		sb.WriteString(fmt.Sprintf("产品类目：%s（子类目：%s）\n\n", industryName, strings.Join(cats, "、")))
		if sub := strings.TrimSpace(subIndustry); sub != "" {
			sb.WriteString(fmt.Sprintf("细分行业：%s（请紧密围绕该细分行业的产品属性、规格、使用场景与目标人群设计文案、标题关键词与营销方案，不要偏离）\n\n", sub))
		}
	}

	// 用户输入的品牌与产品特点
	sb.WriteString("═══ 用户产品配置 ═══\n")
	sb.WriteString(fmt.Sprintf("品牌名称: %s\n", cfg.BrandName))
	if len(cfg.Features) > 0 {
		sb.WriteString(fmt.Sprintf("产品特点: %s\n", strings.Join(cfg.Features, "、")))
	} else {
		sb.WriteString("产品特点: （用户未指定，请根据产品类目通用卖点设计）\n")
	}
	sb.WriteString(fmt.Sprintf("SKU 数量: %d（请生成 %d 个 SKU 标题方案，并据此分配矩阵布局）\n", cfg.SkuCount, cfg.SkuCount))
	sb.WriteString(fmt.Sprintf("矩阵分配要求: 引流款(走量)约占 %d%%, 利润款(主要利润)约占 %d%%, 关键词覆盖款(覆盖长尾词)约占 %d%%, 形象款约占 %d%%, 搭配款约占 %d%%\n",
		20, 30, 25, 15, 10))
	sb.WriteString(fmt.Sprintf("所有 SKU 标题必须以「%s」品牌名称开头，并融入用户提供的产品特点\n\n", cfg.BrandName))

	// 营销方向（用户选择的本次营销核心目标，所有内容须围绕此展开）
	sb.WriteString("═══ 营销方向（核心策略，所有内容须围绕此展开）═══\n")
	if md := getMarketingDirection(cfg.MarketingDirection); md != nil {
		sb.WriteString(fmt.Sprintf("营销方向: %s\n", md.Name))
		sb.WriteString(fmt.Sprintf("方向说明: %s\n", md.Description))
		sb.WriteString(fmt.Sprintf("策略指引: %s\n", md.StrategyHint))
		sb.WriteString("要求：summary 必须首先分析该营销方向与当前市场/时间窗口的契合度；所有 SKU 标题、广告语、阵列布局、营销活动、关键词推荐都必须紧密围绕该营销方向设计，不得偏离。skuLayout 的矩阵权重分配、storeMarketing 的活动类型、adCopies 的情感诉求均需符合该方向。\n\n")
	} else {
		sb.WriteString("营销方向: 促进销量（默认）\n\n")
	}

	// 随机选取创意方向，确保每次生成差异化
	creativeAngle := productCopyCreativeAngles[rand.Intn(len(productCopyCreativeAngles))]
	variationSeed := rand.Intn(100000)
	sb.WriteString("═══ 创意方向（本次差异化）═══\n")
	sb.WriteString(fmt.Sprintf("本次创意方向：%s\n", creativeAngle))
	sb.WriteString(fmt.Sprintf("差异化种子：%d（请据此生成与以往不同的标题设计，避免重复套路）\n", variationSeed))
	sb.WriteString("要求：每个 SKU 采用不同的创意角度，标题设计需有记忆点和差异化，禁止普通大众化\n\n")

	// 时间/节日/事件上下文
	sb.WriteString("═══ 时间与节日上下文 ═══\n")
	sb.WriteString(fmt.Sprintf("当前日期: %s（星期%s）\n", today, timing["weekday"]))
	sb.WriteString(fmt.Sprintf("季节概念: %s\n", timing["seasonConcept"]))
	if holidays, ok := timing["holidays"].([]string); ok && len(holidays) > 0 {
		sb.WriteString(fmt.Sprintf("近期节日/事件: %s\n", strings.Join(holidays, "、")))
	}
	if concepts, ok := timing["hotConcepts"].([]string); ok && len(concepts) > 0 {
		sb.WriteString(fmt.Sprintf("热门概念: %s\n", strings.Join(concepts, "、")))
	}

	// 生成要求（由 ai_prompts 表 product_copy.user-requirements 提供模板）
	sb.WriteString(buildProductCopyRequirementsText(cfg))

	return sb.String()
}

// min 返回两个整数中的较小值（Go 1.21+ 已内置 min，此处兜底定义以兼容）。
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
