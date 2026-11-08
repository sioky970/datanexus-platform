# 图省事接口 - API 对接文档

> 自动生成于 2026-07-10 05:41:01

## 公共基础接口

模型列表/选项、上传、卖点润色、额度预览、任务轮询、重绘、评价

### 获取AI模型列表

```http
GET /gateway/api/tushenshi/ai/models
```

获取可用AI模型列表，支持按业务模块筛选

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `bizModule` | string | 否 |  | 业务模块标识，如 scene_fission/multi_sku/product_detail |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `models` | array | 否 |  | 模型列表，每项含 value/label |
| `defaultModel` | string | 否 |  | 默认模型Key |

**请求示例**

```json
{"bizModule":"scene_fission"}
```

**响应示例**

```json
{"code":0,"data":{"models":[{"value":"sd-xl","label":"Stable Diffusion XL"}],"defaultModel":"nano-banana-pro-stable"}}
```

### 获取模型选项

```http
GET /gateway/api/tushenshi/ai/model-options
```

获取模型支持的尺寸/清晰度/语言/渠道等选项

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `modelKey` | string | 否 |  | 模型Key，不传使用默认模型 |
| `bizModule` | string | 否 |  | 业务模块标识 |
| `ecommercePlatform` | string | 否 |  | 电商平台 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `sizes` | array | 否 |  | 尺寸选项列表 [{value,label}] |
| `clarities` | array | 否 |  | 清晰度选项列表 |
| `languages` | array | 否 |  | 语言选项列表 |
| `defaultAspectRatio` | string | 否 |  | 默认比例 |
| `defaultClarity` | string | 否 |  | 默认清晰度 |
| `channelModes` | array | 否 |  | 渠道模式选项 NORMAL/FAST/OFFLINE |
| `imageTypeOptions` | array | 否 |  | 图片类型选项（套图专用），每项：{type,label,defaultCount,defaultEnabled} |
| `defaultImageTypeMode` | string | 否 |  | 默认图片类型模式：smart/custom |
| `defaultChannelMode` | string | 否 |  | 默认渠道模式 |
| `points.generatePerImage` | number | 否 |  | 套图普通版单价（点/张） |
| `points.replicatePerImage` | number | 否 |  | 复刻普通版单价（点/张） |
| `points.marketingPerImage` | number | 否 |  | 营销图普通版单价（点/张） |
| `points.detailPerImage` | number | 否 |  | 详情图普通版单价（点/张） |

**请求示例**

```json
{"modelKey":"nano-banana-pro-stable","bizModule":"product_detail"}
```

**响应示例**

```json
{"code":0,"data":{"modelKey":"nano-banana-pro-stable","sizes":[{"value":"1:1","label":"1:1 正方形"}],"clarities":[{"value":"1k","label":"1K"}],"languages":[{"value":"en-US","label":"英语"}],"defaultAspectRatio":"1:1","defaultClarity":"1k","channelModes":[{"value":"OFFLINE","label":"离线版"}]}}
```

### 获取电商平台列表

```http
GET /gateway/api/tushenshi/ai/ecommerce-platforms
```

获取支持的电商平台列表

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `[].value` | string | 否 |  | 平台标识 |
| `[].label` | string | 否 |  | 平台展示名称 |
| `[].domestic` | boolean | 否 |  | 是否国内平台 |
| `[].suggestedCountryCn` | string | 否 |  | 建议的国家/地区（中文名） |

**响应示例**

```json
{"code":0,"data":[{"value":"amazon","label":"Amazon","domestic":false,"suggestedCountryCn":"美国"}]}
```

### 上传图片

```http
POST /gateway/api/tushenshi/ai/upload/image
```

上传图片到服务端，返回URL供后续创建任务使用

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `file` | file | 是 |  | 图片文件（multipart/form-data，≤5MB） |
| `url` | string | 否 |  | 上传成功后返回的图片URL |

**请求示例**

```json
multipart/form-data: file=(binary)
```

**响应示例**

```json
{"code":0,"data":{"url":"https://oss.example.com/abc.jpg"}}
```

### 卖点润色（AI帮写）

```http
POST /gateway/api/tushenshi/ai/selling-points
```

根据参考图+商品名润色卖点文案

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `referenceUrls` | string[] | 是 |  | 参考图URL列表 |
| `productName` | string | 否 |  | 商品名称 |
| `sellingPoints` | string | 否 |  | 已有卖点文案（用于润色） |
| `content` | string | 否 |  | AI润色后的卖点文案 |

**请求示例**

```json
{"referenceUrls":["https://oss.example.com/product.jpg"],"productName":"陶瓷马克杯","sellingPoints":"保温效果好"}
```

**响应示例**

```json
{"code":0,"data":{"content":"采用优质陶瓷材质，长效保温...","requestId":"req_abc"}}
```

### 额度预览

```http
GET /gateway/api/tushenshi/ai/points/preview
```

创建任务前预估消耗额度

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 任务类型：GENERATE/REPLICATE/MARKETING/DETAIL... |
| `generateCount` | number | 否 |  | 生成数量 |
| `referenceCount` | number | 否 |  | 参考图数量 |
| `channelMode` | string | 否 |  | 渠道模式：NORMAL/PREMIUM/FAST/OFFLINE |
| `modelKey` | string | 否 |  | 模型Key |
| `enablePlanConfirm` | boolean | 否 |  | 是否开启方案确认（套图专用） |
| `stage` | string | 否 |  | 阶段：CREATE/CONFIRM（套图方案确认时传 CONFIRM） |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `deductPoints` | number | 否 |  | 预计消耗额度 |
| `remainingPoints` | number | 否 |  | 剩余额度 |
| `totalPoints` | number | 否 |  | 总额度 |
| `activityStatus` | string | 否 |  | 活动状态：NO_ACTIVITY/FREE/LAST_BATCH/QUOTA_LIMIT/EXHAUSTED |
| `activityName` | string | 否 |  | 活动名称 |
| `freeRemaining` | number | 否 |  | 免费剩余次数 |
| `activityTip` | string | 否 |  | 活动提示文案 |
| `showExhaustedUnpaidRechargeModal` | boolean | 否 |  | 是否展示免费额度用尽引导弹窗 |
| `perImageTip` | string | 否 |  | 单价提示文案 |

**请求示例**

```json
{"type":"GENERATE","generateCount":5,"channelMode":"OFFLINE","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"deductPoints":150,"remainingPoints":850,"totalPoints":1000,"activityStatus":"NO_ACTIVITY"}}
```

### 查询任务状态

```http
GET /gateway/api/tushenshi/ai/task/{taskId}
```

轮询任务状态直至完成/失败

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `status` | string | 否 |  | 任务状态：PENDING/ANALYZING/CONFIRMING/GENERATING/COMPLETED/FAILED |
| `images` | array | 否 |  | 子图状态列表 [{index,status,url,prompt}] |
| `list[0].statusText` | string | 否 |  | 状态说明文案，如"排队中，请耐心等待" |
| `list[0].images[].index` | number | 否 |  | 图片序号 |
| `list[0].images[].status` | string | 否 |  | 子图状态：PENDING/GENERATING/COMPLETED/FAILED |
| `list[0].images[].url` | string | 否 |  | 图片URL（生成完成时有值） |
| `list[0].images[].prompt` | string | 否 |  | 该图生成提示词 |
| `list[0].images[].imageType` | string | 否 |  | 图片类型（套图模块），如"主图"/"卖点图"/"场景图" |
| `list[0].images[].title` | string | 否 |  | 图片标题（套图模块） |
| `list[0].analysisProgressStep` | number | 否 |  | 分析子步骤进度（1-4，套图模块 ANALYZING 阶段） |
| `list[0].analysisProgressDetail` | string | 否 |  | 分析进度详情文案 |
| `list[0].autoConfirm` | boolean | 否 |  | 是否自动确认方案（true 时无需调 confirm） |
| `list[0].promptPlanJson` | string | 否 |  | 方案确认列表（套图 CONFIRMING 状态），每项含 imageIndex/type/prompt/title |

**请求示例**

```json
/v1/tasks/GENERATE_370
```

**响应示例**

```json
{"code":0,"data":{"list":[{"status":"COMPLETED","statusText":"生成完成","images":[{"index":0,"status":"COMPLETED","url":"https://oss.example.com/result.png","prompt":"将杯子放在厨房台面上","imageType":"主图","title":"主图-正面"}]}]}}
```

### 查询历史详情

```http
GET /gateway/api/tushenshi/ai/history/{taskId}
```

获取历史任务完整详情含创建参数快照

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 否 |  | 任务ID |
| `resultUrls` | string[] | 否 |  | 结果图URL列表 |
| `referenceUrls` | string[] | 否 |  | 素材图URL列表 |
| `createdAt` | string | 否 |  | 创建时间 |
| `pointsCost` | number | 否 |  | 消耗额度 |

**请求示例**

```json
/v1/history/GENERATE_370
```

**响应示例**

```json
{"code":0,"data":{"taskId":"GENERATE_370","status":"COMPLETED","resultUrls":["https://oss.example.com/r1.jpg"],"referenceUrls":["https://oss.example.com/p1.jpg"],"createdAt":"2026-06-01 10:00:00","pointsCost":180}}
```

### 单张重绘（通用）

```http
POST /gateway/api/tushenshi/ai/regenerate
```

根据imageIndex对单张图重新生成（套图除外）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `imageIndex` | number | 是 |  | 图片下标 |
| `prompt` | string | 否 |  | 自定义提示词 |
| `channelMode` | string | 否 |  | 渠道模式 |
| `redrawOneLineModify` | string | 否 |  | 一句话修改描述（视觉理解重绘） |
| `imageSubType` | string | 否 |  | 子类型（亚马逊一键出图专用）：SET/DETAIL |

**请求示例**

```json
{"taskId":"REPLICATE_456","imageIndex":0,"prompt":"背景换成白色","channelMode":"OFFLINE","redrawOneLineModify":"去掉水印"}
```

**响应示例**

```json
{"code":0}
```

### 任务评分

```http
POST /gateway/api/tushenshi/ai/task/rating
```

对已完成任务打分评价

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `rating` | number | 是 |  | 评分（1-5） |
| `comment` | string | 否 |  | 评价文字 |

**请求示例**

```json
{"taskId":"GENERATE_370","rating":5,"comment":"生成效果非常好"}
```

**响应示例**

```json
{"code":0}
```

### 查询额度余额

```http
GET /gateway/api/tushenshi/api/tool_api/user/getUserInfo
```

查询当前账户的额度余额与使用情况

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `balance` | integer | 否 |  | 当前剩余额度 |
| `used` | integer | 否 |  | 已使用额度 |

**响应示例**

```json
{"code":0,"data":{"balance":10000,"used":2500}}
```

### 查询额度消耗记录

```http
GET /gateway/api/tushenshi/ai/quota/log/page
```

分页查询额度消耗明细

**请求示例**

```json
{"page":1,"pageSize":20}
```

**响应示例**

```json
{"code":0,"data":{"list":[{"orderNo":"ORDER_001","amount":-30,"balance":9970,"type":"CONSUME"}],"total":50}}
```

### 额度充值

```http
POST /gateway/api/tushenshi/ai/quota/recharge
```

为用户充值额度

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `amount` | integer | 是 |  | 充值金额 |
| `orderNo` | string | 是 |  | 唯一订单号（幂等） |

**请求示例**

```json
{"amount":5000,"orderNo":"ORDER_20260610_001"}
```

**响应示例**

```json
{"code":0}
```

## 全品类商品套图

GENERATE 类型：创建→方案确认→套图重绘

### 创建套图任务

```http
POST /gateway/api/tushenshi/ai/generate
```

支持方案确认的电商全品类商品套图（GENERATE）。流程：上传→分析→确认→生成

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 GENERATE |
| `referenceUrls` | string[] | 是 |  | 商品素材图URL列表（1-5张） |
| `description` | string | 是 |  | 商品描述/卖点文案 |
| `supplementPrompt` | string | 否 |  | 补充提示词 |
| `aspectRatio` | string | 是 |  | 比例，如 1:1/3:4/16:9 |
| `quality` | string | 否 |  | 清晰度：1k/2k/4k |
| `language` | string | 是 |  | 语言：en-US/zh-CN/ja-JP |
| `generateCount` | number | 是 |  | 生成数量 |
| `ecommercePlatform` | string | 否 |  | 电商平台标识 |
| `enablePlanConfirm` | boolean | 否 |  | 是否开启方案确认 |
| `imageTypeMode` | string | 否 |  | 图片类型模式：smart/custom |
| `channelMode` | string | 否 |  | 渠道模式：NORMAL/PREMIUM |
| `modelKey` | string | 否 |  | 模型Key |
| `imageTypeConfig` | array | 否 |  | 自定义图片类型配置（imageTypeMode=custom），每项：{type,enabled,count} |
| `taskId` | string | 否 |  | 创建成功后返回任务ID（前缀 GENERATE_） |

**请求示例**

```json
{"type":"GENERATE","referenceUrls":["https://oss.example.com/product1.jpg"],"description":"高品质不锈钢保温杯","supplementPrompt":"产品置于明亮厨房场景中","aspectRatio":"1:1","quality":"1k","language":"en-US","generateCount":6,"enablePlanConfirm":true,"imageTypeMode":"smart","channelMode":"NORMAL","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"GENERATE_370"}}
```

### 方案确认

```http
POST /gateway/api/tushenshi/ai/generate/confirm
```

CONFIRMING状态时确认方案，确认后开始生成并扣费

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `promptPlanJson` | string | 是 |  | 方案JSON字符串（将任务状态中返回的 promptPlanJson 原样传回） |

**请求示例**

```json
{"taskId":"GENERATE_370","promptPlanJson":"[{"imageIndex":0,"type":"主图","prompt":"将杯子放在厨房台面上","title":"主图-正面"}]"}
```

**响应示例**

```json
{"code":0}
```

### 套图单张重绘

```http
POST /gateway/api/tushenshi/ai/generate/regenerate
```

仅适用于GENERATE类型任务的重绘

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID（GENERATE_xxx） |
| `imageIndex` | number | 是 |  | 图片下标 |
| `title` | string | 否 |  | 图片标题 |
| `prompt` | string | 否 |  | 自定义提示词 |
| `imageType` | string | 否 |  | 图片类型 |
| `redrawOneLineModify` | string | 否 |  | 一句话修改描述 |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"taskId":"GENERATE_370","imageIndex":0,"prompt":"背景换成海滩","imageType":"主图","redrawOneLineModify":"把杯子颜色改成红色","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0}
```

## 商品图复刻

REPLICATE 类型：参考风格图+产品图生成新图

### 创建复刻任务

```http
POST /gateway/api/tushenshi/ai/generate
```

参照风格参考图+产品图生成新图（REPLICATE）。需传materialUrl

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 REPLICATE |
| `referenceUrls` | string[] | 是 |  | 参考风格图URL列表 |
| `materialUrl` | string | 是 |  | 产品图URL |
| `aspectRatio` | string | 是 |  | 比例 |
| `quality` | string | 否 |  | 清晰度：1k/2k |
| `language` | string | 是 |  | 语言 |
| `modelKey` | string | 是 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式：NORMAL/PREMIUM |
| `supplementPrompt` | string | 否 |  | 补充提示词 |
| `description` | string | 否 |  | 商品描述（传空串即可） |
| `taskId` | string | 否 |  | 返回任务ID |

**请求示例**

```json
{"type":"REPLICATE","referenceUrls":["https://oss.example.com/style1.jpg"],"materialUrl":"https://oss.example.com/product.jpg","aspectRatio":"1:1","quality":"1k","language":"en-US","modelKey":"nano-banana-pro-stable","channelMode":"PREMIUM","supplementPrompt":"保持原图构图"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"REPLICATE_456"}}
```

## 营销图

MARKETING 类型：卖点推荐/自定义营销文案

### 创建营销图任务

```http
POST /gateway/api/tushenshi/ai/generate
```

单张素材图+卖点/营销文案生成营销推广图（MARKETING）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 MARKETING |
| `referenceUrls` | string[] | 是 |  | 商品素材图URL（1张） |
| `language` | string | 是 |  | 语言 |
| `aspectRatio` | string | 是 |  | 比例 |
| `quality` | string | 否 |  | 清晰度 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式 |
| `sellingPointMode` | string | 否 |  | 填写方式：RECOMMEND（推荐）/CUSTOM（自定义） |
| `sellingPoints` | string[] | 否 |  | 卖点标签列表（RECOMMEND模式） |
| `marketingInfo` | string | 否 |  | 营销文案（CUSTOM模式） |
| `taskId` | string | 否 |  | 返回任务ID（前缀 MARKETING_） |

**请求示例**

```json
{"type":"MARKETING","referenceUrls":["https://oss.example.com/product.jpg"],"language":"en-US","aspectRatio":"1:1","quality":"1k","sellingPointMode":"RECOMMEND","sellingPoints":["高品质","新品首发","限时优惠"],"channelMode":"NORMAL"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"MARKETING_789"}}
```

## 详情图

DETAIL 类型：商品详情页图片批量生成+双端重绘

### 创建详情图任务

```http
POST /gateway/api/tushenshi/ai/generate
```

商品详情页图片批量生成（DETAIL）。支持Web+Mobile双端

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 DETAIL |
| `referenceUrls` | string[] | 是 |  | 商品素材图URL列表（1-5张） |
| `productName` | string | 是 |  | 商品名称 |
| `productInfo` | string | 否 |  | 产品信息&卖点 |
| `generateCount` | number | 否 |  | 生成数量（5-15，默认5） |
| `aspectRatio` | string | 是 |  | 比例 |
| `quality` | string | 否 |  | 清晰度 |
| `language` | string | 否 |  | 语言 |
| `ecommercePlatform` | string | 否 |  | 电商平台 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式：NORMAL/PREMIUM |
| `detailImageTypes` | string[] | 否 |  | 亚马逊指定尺寸类型：NORMAL/ADVANCED_WEB/ADVANCED_MOBILE |
| `taskId` | string | 否 |  | 返回任务ID（前缀 DETAIL_） |

**请求示例**

```json
{"type":"DETAIL","referenceUrls":["https://oss.example.com/product.jpg"],"productName":"不锈钢保温杯","productInfo":"304不锈钢/500ml容量/12小时保温","generateCount":8,"aspectRatio":"1:1","quality":"1k","language":"en-US","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"DETAIL_101"}}
```

### 详情图双端串行重绘

```http
POST /gateway/api/tushenshi/ai/regenerate/detail-dual
```

Web→Mobile串行重绘，后端自动完成

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `rootTaskId` | string | 是 |  | Web子任务ID |
| `webImageIndex` | number | 是 |  | Web端图片下标 |
| `mobileImageIndex` | number | 是 |  | Mobile端图片下标 |
| `prompt` | string | 否 |  | 自定义提示词 |
| `channelMode` | string | 否 |  | 渠道模式 |
| `redrawOneLineModify` | string | 否 |  | 一句话修改描述 |

**请求示例**

```json
{"rootTaskId":"DETAIL_101","webImageIndex":0,"mobileImageIndex":0,"prompt":"保持原图风格","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"DETAIL_101"}}
```

## 亚马逊一键出图

AMAZON_ONE_CLICK：套图+详情图并行生成

### 创建亚马逊一键出图任务

```http
POST /gateway/api/tushenshi/ai/generate
```

一次提交同时生成套图+详情图（AMAZON_ONE_CLICK）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 AMAZON_ONE_CLICK |
| `referenceUrls` | string[] | 是 |  | 商品素材图URL列表 |
| `productName` | string | 是 |  | 商品名称 |
| `productInfo` | string | 否 |  | 产品信息 |
| `setAspectRatio` | string | 是 |  | 套图比例 |
| `setResolution` | string | 是 |  | 套图清晰度 |
| `setGenerateCount` | number | 是 |  | 套图生成数量 |
| `detailAspectRatio` | string | 是 |  | 详情图比例 |
| `detailResolution` | string | 是 |  | 详情图清晰度 |
| `detailGenerateCount` | number | 是 |  | 详情图生成数量 |
| `language` | string | 否 |  | 语言 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式 |
| `ecommercePlatform` | string | 否 |  | 电商平台（默认 amazon） |
| `country` | string | 否 |  | 国家/地区 |
| `detailImageTypes` | string[] | 否 |  | 详情图指定尺寸类型 |
| `imageTypeMode` | string | 否 |  | 套图类型模式：smart/custom（默认 smart） |
| `imageTypeConfig` | array | 否 |  | 套图自定义类型配置 |
| `taskId` | string | 否 |  | 任务ID（前缀 AMAZON_ONE_CLICK_） |

**请求示例**

```json
{"type":"AMAZON_ONE_CLICK","referenceUrls":["https://oss.example.com/product.jpg"],"productName":"不锈钢保温杯","setAspectRatio":"1:1","setResolution":"1k","setGenerateCount":6,"detailAspectRatio":"3:4","detailResolution":"1k","detailGenerateCount":8,"language":"en-US","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AMAZON_ONE_CLICK_202"}}
```

### 亚马逊双端串行重绘

```http
POST /gateway/api/tushenshi/ai/regenerate/amazon-one-click-dual
```

亚马逊套图+详情图Web/Mobile双端同时重绘

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `webImageIndex` | number | 是 |  | Web端图片下标 |
| `mobileImageIndex` | number | 是 |  | Mobile端图片下标 |
| `prompt` | string | 否 |  | 自定义提示词 |
| `channelMode` | string | 否 |  | 渠道模式 |
| `modelKey` | string | 否 |  | 模型Key |
| `redrawOneLineModify` | string | 否 |  | 一句话修改描述 |

**请求示例**

```json
{"taskId":"AMAZON_ONE_CLICK_202","webImageIndex":0,"mobileImageIndex":0,"prompt":"背景换成纯白色","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AMAZON_ONE_CLICK_202"}}
```

## 场景裂变

SCENE_FISSION：风格推荐+场景图生成

### 场景风格推荐

```http
POST /gateway/api/tushenshi/ai/scene-fission/styles/recommend
```

根据商品图推荐场景风格列表

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `referenceUrls` | string[] | 是 |  | 商品素材图URL（1-5张，后端取首张视觉理解） |
| `productName` | string | 是 |  | 商品名称 |
| `sceneStyles` | array | 否 |  | 推荐风格列表 [{styleType,styleDescription}] |

**请求示例**

```json
{"referenceUrls":["https://oss.example.com/product.jpg"],"productName":"不锈钢保温杯"}
```

**响应示例**

```json
{"code":0,"data":{"sceneStyles":[{"styleType":"户外休闲","styleDescription":"公园/草地/阳光"}]}}
```

### 创建场景裂变任务

```http
POST /gateway/api/tushenshi/ai/generate
```

商品融入多场景生成（SCENE_FISSION）。支持人物/文字控制

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定值 SCENE_FISSION |
| `referenceUrls` | string[] | 是 |  | 商品素材图URL（1-5张） |
| `productName` | string | 是 |  | 商品名称 |
| `productInfo` | string | 否 |  | 产品信息&卖点 |
| `generateCount` | number | 否 |  | 生成数量（1-15，默认3） |
| `showHuman` | boolean | 否 |  | 是否展示人物 |
| `showText` | boolean | 否 |  | 是否展示文字 |
| `sceneFissionStyles` | array | 否 |  | 风格列表（最多4个）[{styleType,styleDescription}] |
| `aspectRatio` | string | 是 |  | 比例 |
| `quality` | string | 否 |  | 清晰度 |
| `language` | string | 否 |  | 语言 |
| `ecommercePlatform` | string | 否 |  | 电商平台 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式 |
| `taskId` | string | 否 |  | 任务ID（前缀 SCENE_FISSION_） |

**请求示例**

```json
{"type":"SCENE_FISSION","referenceUrls":["https://oss.example.com/product.jpg"],"productName":"不锈钢保温杯","generateCount":5,"showHuman":false,"showText":false,"aspectRatio":"1:1","quality":"1k","language":"en-US","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"SCENE_FISSION_303"}}
```

## 商品数量图

MULTI_SKU：多件套数量图

### 创建数量图任务

```http
POST /gateway/api/tushenshi/ai/multi-sku/create
```

多件套商品数量图（MULTI_SKU），独立接口不复用/generate

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `referenceUrls` | string[] | 是 |  | 商品素材图URL（1-5张） |
| `skuCount` | number | 是 |  | SKU数量（商品件数） |
| `generateCount` | number | 否 |  | 生成数量（1-5） |
| `language` | string | 否 |  | 语言 |
| `aspectRatio` | string | 否 |  | 比例 |
| `quality` | string | 否 |  | 清晰度 |
| `designatedCopy` | string | 否 |  | 指定文案（展示在图片画面中） |
| `country` | string | 否 |  | 国家/地区 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式 |
| `extraPrompt` | string | 否 |  | 补充提示词 |
| `taskId` | string | 否 |  | 任务ID（前缀 MULTI_SKU_） |

**请求示例**

```json
{"referenceUrls":["https://oss.example.com/product.jpg"],"skuCount":8,"generateCount":3,"language":"en-US","aspectRatio":"1:1","quality":"1k","designatedCopy":"8件套","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"MULTI_SKU_404"}}
```

### 数量图额度预览

```http
GET /gateway/api/tushenshi/ai/multi-sku/points-preview
```

商品数量图专用额度预览

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `generateCount` | number | 是 |  | 生成数量 |
| `modelKey` | string | 否 |  | 模型Key |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `deductPoints` | number | 否 |  | 预计消耗额度 |
| `remainingPoints` | number | 否 |  | 剩余额度 |

**请求示例**

```json
{"generateCount":3,"modelKey":"nano-banana-pro-stable","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"deductPoints":90,"remainingPoints":910,"totalPoints":1000}}
```

## 自由生图

对话式生图：会话管理+消息发送+批量轮询+下载

### 获取对话模型列表

```http
GET /gateway/api/tushenshi/ai/chat/models
```

自由生图可用模型

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `models` | array | 否 |  | 模型列表，每项：{value,label} |
| `defaultModel` | string | 否 |  | 默认模型Key |

**响应示例**

```json
{"code":0,"data":{"models":[{"value":"gpt-image-2","label":"GPT Image 2"}],"defaultModel":"gpt-image-2"}}
```

### 获取对话模型选项

```http
GET /gateway/api/tushenshi/ai/chat/model-options
```

对话模型支持的尺寸/清晰度选项

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `modelKey` | string | 否 |  | 模型Key |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `sizes` | array | 否 |  | 比例选项列表 [{value,label}] |
| `clarities` | array | 否 |  | 清晰度选项列表 [{value,label}] |
| `defaultAspectRatio` | string | 否 |  | 默认比例 |
| `defaultClarity` | string | 否 |  | 默认清晰度 |

**请求示例**

```json
{"modelKey":"gpt-image-2"}
```

**响应示例**

```json
{"code":0,"data":{"modelKey":"gpt-image-2","sizes":[{"value":"1:1","label":"1:1"}],"clarities":[{"value":"1k","label":"1K"}],"defaultAspectRatio":"1:1","defaultClarity":"1k"}}
```

### 获取会话列表

```http
GET /gateway/api/tushenshi/ai/chat/conversations
```

分页查询会话列表

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `page` | number | 否 |  | 页码（默认1） |
| `pageSize` | number | 否 |  | 每页数量（默认50） |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `list` | array | 否 |  | 会话列表 [{id,title,model,task_type,thumbnail}] |
| `list[].id` | string | 否 |  | 会话ID |
| `list[].title` | string | 否 |  | 会话标题 |
| `list[].model` | string | 否 |  | 使用的模型Key |
| `list[].task_type` | string | 否 |  | 任务类型：generation/understanding |
| `list[].aspect_ratio` | string | 否 |  | 比例 |
| `list[].thumbnail` | string | 否 |  | 缩略图URL |
| `list[].created_at` | string | 否 |  | 创建时间 |
| `total` | number | 否 |  | 总数 |

**请求示例**

```json
{"page":1,"pageSize":50}
```

**响应示例**

```json
{"code":0,"data":{"list":[{"id":"12345","title":"我的杯子设计","model":"gpt-image-2","task_type":"generation","aspect_ratio":"1:1","thumbnail":"https://oss.example.com/thumb.jpg","created_at":"2026-06-01 10:00:00"}],"total":10}}
```

### 创建会话

```http
POST /gateway/api/tushenshi/ai/chat/conversations
```

新建自由生图对话

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `title` | string | 是 |  | 会话标题 |
| `model` | string | 是 |  | 模型Key |
| `task_type` | string | 是 |  | 任务类型：generation/understanding |
| `aspect_ratio` | string | 否 |  | 比例（生图类型时使用） |
| `quality` | string | 否 |  | 清晰度 |
| `channel_mode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"title":"我的杯子设计","model":"gpt-image-2","task_type":"generation","aspect_ratio":"1:1","quality":"1k","channel_mode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"id":"12345","title":"我的杯子设计"}}
```

### 删除会话

```http
DELETE /gateway/api/tushenshi/ai/chat/conversations/{id}
```

删除指定会话

**响应示例**

```json
{"code":0}
```

### 获取会话消息

```http
GET /gateway/api/tushenshi/ai/chat/conversations/{id}/messages
```

分页查询指定会话的消息列表

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `id` | string | 是 |  | 会话ID |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `page` | number | 否 |  | 页码（默认1） |
| `pageSize` | number | 否 |  | 每页数量（默认200） |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `list[].id` | string | 否 |  | 消息ID（64位Long字符串） |
| `list[].role` | string | 否 |  | 角色：user/model |
| `list[].content` | string | 否 |  | 文本内容 |
| `list[].image_urls` | string[] | 否 |  | 图片URL列表 |
| `list[].status` | string | 否 |  | 消息状态：success/generating/failed |
| `total` | number | 否 |  | 总数 |

**请求示例**

```json
/v1/chat/conversations/12345/messages?page=1&pageSize=50
```

**响应示例**

```json
{"code":0,"data":{"list":[{"id":"67890","role":"user","content":"帮我生成一张海滩图","status":"success"},{"id":"67891","role":"model","content":"已为您生成","image_urls":["https://oss.example.com/result.jpg"],"status":"success"}],"total":25}}
```

### 发送消息（同步）

```http
POST /gateway/api/tushenshi/ai/chat/messages
```

同步发送消息等待AI回复（适合理解类任务）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `conversation_id` | string | 是 |  | 会话ID |
| `content` | string | 是 |  | 消息文本内容 |
| `image_urls` | string[] | 否 |  | 参考图URL列表 |
| `task_type` | string | 是 |  | 任务类型 |
| `aspect_ratio` | string | 否 |  | 比例 |
| `quality` | string | 否 |  | 清晰度 |
| `model` | string | 否 |  | 模型Key |

**请求示例**

```json
{"conversation_id":"12345","content":"帮我把杯子放在海滩上","task_type":"generation","aspect_ratio":"1:1","quality":"1k","model":"gpt-image-2"}
```

**响应示例**

```json
{"code":0,"data":{"id":"67891","role":"model","content":"已为您生成","image_urls":["https://oss.example.com/result.jpg"]}}
```

### 异步发送消息

```http
POST /gateway/api/tushenshi/ai/chat/messages/async
```

异步发送消息立即返回message_id，配合批量轮询使用（推荐）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `conversation_id` | string | 是 |  | 会话ID |
| `content` | string | 是 |  | 消息文本 |
| `image_urls` | string[] | 否 |  | 参考图URL列表 |
| `task_type` | string | 是 |  | 任务类型 |
| `message_id` | string | 否 |  | 返回AI回复消息ID（用于轮询） |
| `conversation_id` | string | 否 |  | 会话ID |
| `user_message_id` | string | 否 |  | 用户消息ID |
| `status` | string | 否 |  | 当前状态（初始为 generating） |
| `created_at` | string | 否 |  | 创建时间 |

**请求示例**

```json
{"conversation_id":"12345","content":"帮我生成一张场景图","task_type":"generation","aspect_ratio":"1:1","quality":"1k","model":"gpt-image-2"}
```

**响应示例**

```json
{"code":0,"data":{"conversation_id":"12345","user_message_id":"67890","message_id":"67891","status":"generating","created_at":"2026-06-01 10:00:00"}}
```

### 批量查询消息

```http
POST /gateway/api/tushenshi/ai/chat/messages/batch
```

批量轮询异步消息状态

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `(root)` | number[] | 是 |  | 消息ID数组 |
| `{id}.status` | string | 否 |  | 消息状态：success/generating/failed |
| `{id}.content` | string | 否 |  | 回复内容 |
| `{id}.image_urls` | string[] | 否 |  | 生成的图片URL列表 |

**请求示例**

```json
[67891, 67892]
```

**响应示例**

```json
{"code":0,"data":{"67891":{"id":"67891","status":"success","content":"已为您生成海滩场景图...","image_urls":["https://oss.example.com/result.jpg"]}}}
```

### AI帮写提示词

```http
POST /gateway/api/tushenshi/ai/free-generator/ai-write
```

上传参考图+图片类型，AI生成生图提示词

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `file` | file | 是 |  | 参考图文件（≤5MB，JPEG/PNG） |
| `imageType` | string | 是 |  | 图片类型：主图/卖点图/场景图 |
| `prompt` | string | 否 |  | AI生成的图生图提示词 |

**请求示例**

```json
multipart/form-data: file=(binary)&imageType=主图
```

**响应示例**

```json
{"code":0,"data":{"imageType":"主图","prompt":"将杯子放在明亮厨房台面上...","requestId":"req_ai_write"}}
```

### 下载对话生图

```http
GET /gateway/api/tushenshi/ai/freeMsg/download/file
```

按messageId下载自由生图结果（二进制）

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `messageId` | string | 是 |  | 消息ID（64位Long，字符串形式） |
| `format` | string | 否 |  | 格式：jpg（默认）/png |
| `sizePreset` | string | 否 |  | 尺寸：original/800/1000/1200/1500/1600/2000 |

**请求示例**

```json
/v1/free-msg/download/file?messageId=67891&format=png&sizePreset=original
```

**响应示例**

```json
(binary image file)
```

## 图片POD-印花提取

POD_EXTRACT：提取商品图印花图案/文字

### 创建印花提取任务

```http
POST /gateway/api/tushenshi/ai/generate
```

从商品图中提取印花图案/文字（POD_EXTRACT）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_EXTRACT |
| `referenceUrls` | string[] | 是 |  | 含印花的商品图URL |
| `extractMode` | string | 是 |  | 提取模式：pattern/text/pattern_text/full_design |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `modelKey` | string | 是 |  | 模型Key |
| `quality` | string | 否 |  | 清晰度 |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"type":"POD_EXTRACT","referenceUrls":["https://oss.example.com/product.jpg"],"extractMode":"pattern","aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_EXTRACT_501"}}
```

## 图片POD-素材粘合

POD_FITTING：将印花粘合到商品图

### 创建素材粘合任务

```http
POST /gateway/api/tushenshi/ai/generate
```

将印花图案/文字粘合到商品主图上（POD_FITTING）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_FITTING |
| `referenceUrls` | string[] | 是 |  | 商品主图URL |
| `productImageUrl` | string | 是 |  | 商品主图URL |
| `fittingMode` | string | 是 |  | 粘合模式：pattern/text/pattern_text |
| `patternImageUrl` | string | 否 |  | 印花图案URL |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `quality` | string | 是 |  | 清晰度 |
| `modelKey` | string | 是 |  | 模型Key |
| `fontImageUrl` | string | 否 |  | 字体图URL（fittingMode 含 text 时使用） |
| `customText` | string | 否 |  | 自定义文字内容 |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"type":"POD_FITTING","referenceUrls":["https://oss.example.com/product.jpg"],"productImageUrl":"https://oss.example.com/product.jpg","fittingMode":"pattern","patternImageUrl":"https://oss.example.com/pattern.jpg","aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_FITTING_601"}}
```

## 图片POD-商品主图

POD_MAIN_IMAGE：POD 商品主图

### 创建POD商品主图

```http
POST /gateway/api/tushenshi/ai/generate
```

为POD商品生成主图（POD_MAIN_IMAGE）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_MAIN_IMAGE |
| `podMainImageReferenceUrls` | string[] | 是 |  | 商品参考图URL |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `modelKey` | string | 是 |  | 模型Key |
| `podProductName` | string | 否 |  | 商品名称 |
| `podImageText` | string | 否 |  | 图片文字 |
| `quality` | string | 否 |  | 清晰度 |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"type":"POD_MAIN_IMAGE","podMainImageReferenceUrls":["https://oss.example.com/product.jpg"],"aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","podProductName":"T恤","podImageText":"Summer Collection"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_MAIN_IMAGE_701"}}
```

## 图片POD-商品尺寸图

POD_SIZE_CHART：带尺寸标注的商品图

### 创建尺寸标注图

```http
POST /gateway/api/tushenshi/ai/generate
```

带长宽高尺寸标注的商品图（POD_SIZE_CHART）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_SIZE_CHART |
| `podSizeChartReferenceUrls` | string[] | 是 |  | 商品参考图URL |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `modelKey` | string | 是 |  | 模型Key |
| `podLengthText` | string | 否 |  | 长度标注 |
| `podWidthText` | string | 否 |  | 宽度标注 |
| `podHeightText` | string | 否 |  | 高度标注 |
| `quality` | string | 否 |  | 清晰度 |
| `podProductName` | string | 否 |  | 商品名称 |
| `channelMode` | string | 否 |  | 渠道模式 |
| `podSizeChartLanguage` | string | 否 |  | 尺寸图语言 |

**请求示例**

```json
{"type":"POD_SIZE_CHART","podSizeChartReferenceUrls":["https://oss.example.com/product.jpg"],"aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","podLengthText":"25cm","podWidthText":"15cm","podHeightText":"10cm"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_SIZE_CHART_801"}}
```

## 图片POD-定向替换图

POD_DIRECTIONAL_REPLACE：定向区域替换

### 创建定向替换图

```http
POST /gateway/api/tushenshi/ai/generate
```

替换商品图中指定区域内容（POD_DIRECTIONAL_REPLACE）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_DIRECTIONAL_REPLACE |
| `podDirectionalReplaceReferenceUrls` | string[] | 是 |  | 商品参考图URL |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `modelKey` | string | 是 |  | 模型Key |
| `podImageText` | string | 否 |  | 替换内容描述 |
| `quality` | string | 否 |  | 清晰度 |
| `podProductName` | string | 否 |  | 商品名称 |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"type":"POD_DIRECTIONAL_REPLACE","podDirectionalReplaceReferenceUrls":["https://oss.example.com/product.jpg"],"aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","podImageText":"Winter Edition"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_DIRECTIONAL_REPLACE_901"}}
```

## 图片POD-场景图

POD_SCENE：POD 场景展示图

### 创建POD场景图

```http
POST /gateway/api/tushenshi/ai/generate
```

POD商品场景展示图（POD_SCENE），支持人物/文字控制

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_SCENE |
| `podSceneReferenceUrls` | string[] | 是 |  | 商品参考图URL |
| `aspectRatio` | string | 是 |  | 输出比例 |
| `modelKey` | string | 是 |  | 模型Key |
| `podSceneGenerateCount` | number | 否 |  | 生成数量（1-15，默认3） |
| `podProductName` | string | 否 |  | 商品名称 |
| `podSellingPoints` | string | 否 |  | 卖点描述 |
| `podSceneLanguage` | string | 否 |  | 语言 |
| `podSceneShowHuman` | boolean | 否 |  | 是否展示人物 |
| `quality` | string | 否 |  | 清晰度 |
| `channelMode` | string | 否 |  | 渠道模式 |
| `podSceneShowText` | boolean | 否 |  | 是否展示文字 |

**请求示例**

```json
{"type":"POD_SCENE","podSceneReferenceUrls":["https://oss.example.com/product.jpg"],"aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","podSceneGenerateCount":4,"podProductName":"T恤","podSellingPoints":"柔软亲肤面料","podSceneLanguage":"en-US","podSceneShowHuman":true,"podSceneShowText":false}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_SCENE_1001"}}
```

## 图片POD-商品套图

POD_PHOTO_SET：多类型图片组合生成

### 创建POD商品套图

```http
POST /gateway/api/tushenshi/ai/generate
```

一次勾选多类型图片组合生成（POD_PHOTO_SET）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | POD_PHOTO_SET |
| `aspectRatio` | string | 是 |  | 统一输出比例 |
| `quality` | string | 否 |  | 统一清晰度 |
| `modelKey` | string | 是 |  | 模型Key |
| `podPhotoSetItems` | array | 是 |  | 各图片类型配置 [{imageType,referenceUrls,...}] |
| `podPhotoSetItems[].imageType` | string | 否 |  | 图片类型：MAIN_IMAGE/SIZE_CHART/SCENE/DIRECTIONAL_REPLACE |
| `podPhotoSetItems[].referenceUrls` | string[] | 否 |  | 该类型参考图URL |
| `podPhotoSetItems[].productName` | string | 否 |  | 商品名称 |
| `podPhotoSetItems[].imageText` | string | 否 |  | 图片文字（主图/定向替换） |
| `podPhotoSetItems[].length` | string | 否 |  | 长度（尺寸图） |
| `podPhotoSetItems[].width` | string | 否 |  | 宽度（尺寸图） |
| `podPhotoSetItems[].height` | string | 否 |  | 高度（尺寸图） |
| `podPhotoSetItems[].language` | string | 否 |  | 语言 |
| `podPhotoSetItems[].sellingPoints` | string | 否 |  | 卖点（场景图） |
| `podPhotoSetItems[].generateCount` | number | 否 |  | 该类型生成数量（场景图） |
| `podPhotoSetItems[].showHuman` | boolean | 否 |  | 是否展示人物（场景图） |
| `podPhotoSetItems[].showText` | boolean | 否 |  | 是否展示文字（场景图） |
| `channelMode` | string | 否 |  | 渠道模式 |

**请求示例**

```json
{"type":"POD_PHOTO_SET","aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","podPhotoSetItems":[{"imageType":"MAIN_IMAGE","referenceUrls":["https://oss.example.com/p1.jpg"],"productName":"T恤","imageText":"Best Seller"},{"imageType":"SCENE","referenceUrls":["https://oss.example.com/p2.jpg"],"generateCount":4,"showHuman":true}]}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_PHOTO_SET_1101"}}
```

## 图片改字OCR

OCR 识别→改字预览→提交编辑

### OCR文字识别

```http
POST /gateway/api/tushenshi/ai/image-text-edit/ocr
```

识别图片中的文字区域，返回坐标和内容

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `imageUrl` | string | 是 |  | 要识别文字的图片URL |
| `sortOrder` | number | 否 |  | 图片排序下标 |
| `imageSubType` | string | 否 |  | 亚马逊一键出图专用：SET/DETAIL |
| `regions` | array | 否 |  | 识别到的文字区域 [{id,originalText,polygon}] |
| `regions[].id` | string | 否 |  | 区域唯一ID |
| `regions[].originalText` | string | 否 |  | 识别到的原始文字 |
| `regions[].polygon` | array | 否 |  | 多边形顶点坐标（像素） |
| `regions[].x` | number | 否 |  | 区域左上角X坐标 |
| `regions[].y` | number | 否 |  | 区域左上角Y坐标 |
| `regions[].width` | number | 否 |  | 区域宽度 |
| `regions[].height` | number | 否 |  | 区域高度 |
| `regions[].fontSizePx` | number | 否 |  | 字体大小（像素） |
| `imageWidth` | number | 否 |  | 图片宽度（像素） |
| `imageHeight` | number | 否 |  | 图片高度（像素） |

**请求示例**

```json
{"taskId":"GENERATE_370","imageUrl":"https://oss.example.com/result.jpg","sortOrder":0}
```

**响应示例**

```json
{"code":0,"data":{"regions":[{"id":"r1","originalText":"SUMMER SALE","x":100,"y":50,"width":200,"height":40,"fontSizePx":24}],"imageWidth":1024,"imageHeight":1024}}
```

### 改字额度预览

```http
GET /gateway/api/tushenshi/ai/image-text-edit/points-preview
```

预估改字消耗额度

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `modelKey` | string | 是 |  | 模型Key |
| `channelMode` | string | 是 |  | 渠道模式：FAST/OFFLINE/NORMAL/PREMIUM |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `deductPoints` | number | 否 |  | 预计消耗额度 |
| `remainingPoints` | number | 否 |  | 剩余额度 |
| `totalPoints` | number | 否 |  | 总额度 |
| `showExhaustedUnpaidRechargeModal` | boolean | 否 |  | 是否展示额度用尽弹窗 |

**请求示例**

```json
{"taskId":"GENERATE_370","modelKey":"nano-banana-pro-stable","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"deductPoints":30,"remainingPoints":970,"totalPoints":1000}}
```

### 提交改字

```http
POST /gateway/api/tushenshi/ai/image-text-edit/submit
```

提交修改后的文字内容生成新图

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `imageUrl` | string | 是 |  | 图片URL |
| `edits` | array | 是 |  | 改字列表 [{regionId,newText}] |
| `modelKey` | string | 是 |  | 模型Key |
| `channelMode` | string | 是 |  | 渠道模式 |
| `sortOrder` | number | 否 |  | 图片排序下标 |
| `imageSubType` | string | 否 |  | 亚马逊一键出图专用：SET/DETAIL |
| `imageIndex` | number | 否 |  | 图片下标（用于后续轮询判断该槽位是否完成） |
| `editId` | string | 否 |  | 改字任务ID |

**请求示例**

```json
{"taskId":"GENERATE_370","imageUrl":"https://oss.example.com/result.jpg","edits":[{"regionId":"r1","newText":"WINTER SALE"}],"modelKey":"nano-banana-pro-stable","channelMode":"OFFLINE"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"GENERATE_370","imageIndex":0,"editId":"789"}}
```

## 生图历史记录

分页查询历史任务列表

### 生图历史列表

```http
GET /gateway/api/tushenshi/ai/history
```

分页查询用户生图历史记录，支持按类型/时间筛选

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `page` | number | 是 |  | 页码（从1开始） |
| `pageSize` | number | 是 |  | 每页数量 |
| `type` | string | 否 |  | 筛选任务类型：GENERATE/REPLICATE/MARKETING/DETAIL... |
| `startTime` | string | 否 |  | 开始时间 |
| `endTime` | string | 否 |  | 结束时间 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `list` | array | 否 |  | 历史记录 [{taskId,type,imageCount,thumbnail,resultImages}] |
| `total` | number | 否 |  | 总数 |
| `list[].taskId` | string | 否 |  | 任务ID |
| `list[].type` | string | 否 |  | 任务类型 |
| `list[].imageCount` | number | 否 |  | 生成图片数量 |
| `list[].thumbnail` | string | 否 |  | 缩略图URL |
| `list[].pointsCost` | number | 否 |  | 消耗额度 |
| `list[].createdAt` | string | 否 |  | 创建时间 |
| `list[].aspectRatio` | string | 否 |  | 比例 |
| `list[].channelMode` | string | 否 |  | 渠道模式 |
| `list[].channelModeLabel` | string | 否 |  | 渠道模式展示名 |
| `list[].resultUrls` | string[] | 否 |  | 结果图URL列表 |

**请求示例**

```json
{"page":1,"pageSize":20,"type":"GENERATE"}
```

**响应示例**

```json
{"code":0,"data":{"list":[{"taskId":"GENERATE_370","type":"GENERATE","imageCount":6,"thumbnail":"https://oss.example.com/thumb.jpg","pointsCost":180,"createdAt":"2026-06-01 10:00:00","aspectRatio":"1:1","channelMode":"OFFLINE","channelModeLabel":"离线版"}],"total":150}}
```

## 历史图片下载

单张下载/批量ZIP打包

### 单张下载

```http
GET /gateway/api/tushenshi/ai/history/download/file
```

按taskId+imageIndex下载单张结果图（二进制流）

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `imageIndex` | number | 是 |  | 图片下标 |
| `format` | string | 否 |  | 格式：jpg（默认）/png |
| `sizePreset` | string | 否 |  | 尺寸：original/800/1000/1200/1500/1600/2000 |
| `imageSubType` | string | 否 |  | 亚马逊一键出图专用：SET/DETAIL |

**请求示例**

```json
{"taskId":"GENERATE_370","imageIndex":0,"format":"png","sizePreset":"original"}
```

**响应示例**

```json
(binary image file)
```

### 批量下载ZIP

```http
POST /gateway/api/tushenshi/ai/history/download/zip
```

打包多张结果图为ZIP下载

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务ID |
| `format` | string | 否 |  | 格式：jpg（默认）/png |
| `sizePreset` | string | 否 |  | 尺寸预设 |
| `imageIndexes` | number[] | 否 |  | 指定下载的图片下标列表（空=全部） |
| `imageSubType` | string | 否 |  | 亚马逊一键出图专用：SET/DETAIL |
| `subtypeSizePresets` | object | 否 |  | 亚马逊各子类型独立尺寸预设，如：{"SET":"1200","DETAIL":"original"} |

**请求示例**

```json
{"taskId":"GENERATE_370","format":"png","sizePreset":"original","imageIndexes":[0,1,2,3]}
```

**响应示例**

```json
(binary ZIP file)
```

## 素材库管理

文件夹 CRUD + 素材上传，供 POD 系列使用

### 素材库列表

```http
GET /gateway/api/tushenshi/ai/material/list
```

分页查询素材文件夹和文件

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `folderId` | number | 否 |  | 文件夹ID（不传则返回根目录） |
| `page` | number | 否 |  | 页码 |
| `pageSize` | number | 否 |  | 每页数量（默认30） |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `folders` | array | 否 |  | 子文件夹列表 |
| `files` | array | 否 |  | 文件列表 [{id,fileName,fileUrl}] |
| `currentFolderId` | number | 否 |  | 当前文件夹ID |
| `breadcrumb` | array | 否 |  | 面包屑路径 [{folderId,folderName}] |
| `files[].id` | number | 否 |  | 文件ID |
| `files[].fileName` | string | 否 |  | 文件名 |
| `files[].fileUrl` | string | 否 |  | 文件访问URL |
| `files[].fileType` | string | 否 |  | 文件类型 |
| `files[].width` | number | 否 |  | 图片宽度（像素） |
| `files[].height` | number | 否 |  | 图片高度（像素） |
| `files[].fileSize` | number | 否 |  | 文件大小（字节） |
| `files[].source` | string | 否 |  | 来源 |
| `files[].createTime` | string | 否 |  | 创建时间 |
| `folderTotal` | number | 否 |  | 文件夹总数 |
| `fileTotal` | number | 否 |  | 文件总数 |
| `hasMore` | boolean | 否 |  | 是否有更多 |

**请求示例**

```json
{"folderId":0,"page":1,"pageSize":30}
```

**响应示例**

```json
{"code":0,"data":{"currentFolderId":0,"folders":[{"id":10,"folderName":"印花素材"}],"files":[{"id":101,"fileName":"pattern-001.png","fileUrl":"https://oss.example.com/pattern-001.png","width":800,"height":800,"fileSize":102400}],"folderTotal":5,"fileTotal":30,"hasMore":false}}
```

### 素材选择器列表

```http
GET /gateway/api/tushenshi/ai/material/selector/list
```

素材选择器弹窗专用列表

**请求示例**

```json
{"folderId":0}
```

**响应示例**

```json
{"code":0,"data":{"folders":[],"files":[]}}
```

### 创建文件夹

```http
POST /gateway/api/tushenshi/ai/material/folder/create
```

在素材库中创建新文件夹

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `parentFolderId` | number | 否 |  | 父文件夹ID（0=根目录） |
| `folderName` | string | 是 |  | 文件夹名称 |

**请求示例**

```json
{"parentFolderId":0,"folderName":"印花素材"}
```

**响应示例**

```json
{"code":0}
```

### 重命名文件夹

```http
POST /gateway/api/tushenshi/ai/material/folder/rename
```

重命名素材文件夹

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `folderId` | number | 是 |  | 文件夹ID |
| `folderName` | string | 是 |  | 新名称 |

**请求示例**

```json
{"folderId":10,"folderName":"新文件夹名"}
```

**响应示例**

```json
{"code":0}
```

### 移动文件夹

```http
POST /gateway/api/tushenshi/ai/material/folder/move
```

移动文件夹到目标位置

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `folderIds` | number[] | 是 |  | 要移动的文件夹ID列表 |
| `targetFolderId` | number | 否 |  | 目标文件夹ID（0=根目录） |

**请求示例**

```json
{"folderIds":[10,11],"targetFolderId":0}
```

**响应示例**

```json
{"code":0}
```

### 删除文件夹

```http
POST /gateway/api/tushenshi/ai/material/folder/delete
```

删除素材文件夹

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `folderIds` | number[] | 是 |  | 要删除的文件夹ID列表 |

**请求示例**

```json
{"folderIds":[10,11]}
```

**响应示例**

```json
{"code":0}
```

### 上传素材文件

```http
POST /gateway/api/tushenshi/ai/material/file/upload
```

上传素材图片到素材库

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `file` | file | 是 |  | 素材图片文件（multipart/form-data） |

**请求示例**

```json
multipart/form-data: file=(binary)
```

**响应示例**

```json
{"code":0}
```

## 模特换姿势

AI_MODEL_POSE：上传模特素材图，智能推荐/文字指令换姿势；无方案确认，创建后异步分析→直接生图

### 调用步骤

1. **读取配置**（可选） - 有对应 GET 配置接口的模块使用。
   读取模式、品类、款式、场景或模特库等前置配置。
2. **创建任务**
   提交素材和创作参数，创建异步生图任务。
3. **查询进度**
   轮询任务状态；需要实时分析过程时可使用 thinking-key/thinking-stream。
4. **单张重绘**（可选） - 需要微调单张结果图时使用。
   对已生成结果图按下标和补充提示词重绘。

### 模特换姿势-创作模式列表

```http
GET /gateway/api/tushenshi/ai/model-pose/modes
```

获取模特换姿势创作模式。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":{"modes":[{"value":"SMART_RECOMMEND","label":"智能推荐"},{"value":"TEXT_INSTRUCTION","label":"文字指令"}],"defaultMode":"SMART_RECOMMEND"}}
```

### 创作模式列表

```http
GET /gateway/api/tushenshi/ai/model-pose/modes
```

获取 模特换姿势 创作模式枚举（智能推荐/文字指令）

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `modes` | array | 否 |  | 创作模式列表，每项含 value/label |
| `defaultMode` | string | 否 |  | 默认创作模式 |

**响应示例**

```json
{"code":0,"data":{"modes":[{"value":"SMART_RECOMMEND","label":"智能推荐"},{"value":"TEXT_INSTRUCTION","label":"文字指令"}],"defaultMode":"SMART_RECOMMEND"}}
```

### 模特换姿势-创建任务

```http
POST /gateway/api/tushenshi/ai/model-pose/create
```

创建 AI_MODEL_POSE 换姿势任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"referenceUrls":["https://oss.example.com/model.jpg"],"poseMode":"SMART_RECOMMEND","generateCount":4,"modelKey":"nano-banana-pro-stable","aspectRatio":"3:4","quality":"1k","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_MODEL_POSE_1001"}}
```

### 模特换姿势-查询任务

```http
GET /gateway/api/tushenshi/ai/model-pose/task/{taskId}
```

查询 AI_MODEL_POSE 任务状态和结果。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/model-pose/task/AI_MODEL_POSE_1001
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_MODEL_POSE_1001","status":"COMPLETED","images":[{"index":0,"url":"https://oss.example.com/model-pose-result.jpg"}]}}
```

### 模特换姿势-单张重绘

```http
POST /gateway/api/tushenshi/ai/model-pose/regenerate
```

对 AI_MODEL_POSE 结果图做单张重绘。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"taskId":"AI_MODEL_POSE_1001","imageIndex":0,"prompt":"换成叉腰站姿","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0}
```

### 模特换姿势-思考流Key

```http
GET /gateway/api/tushenshi/ai/model-pose/task/{taskId}/thinking-key
```

获取模特换姿势 SSE 思考流 key。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/model-pose/task/AI_MODEL_POSE_1001/thinking-key
```

**响应示例**

```json
{"code":0,"data":{"keyBase64":"eyJ0YXNrSWQiOiJBSV9NT0RFTF9QT1NFXzEwMDEifQ=="}}
```

### 模特换姿势-思考流SSE

```http
GET /gateway/api/tushenshi/ai/model-pose/task/{taskId}/thinking-stream
```

连接模特换姿势 SSE 思考流。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `key` | string | 是 |  | thinking-key 接口返回的 SSE 连接 key。 |

**请求示例**

```json
/v1/model-pose/task/AI_MODEL_POSE_1001/thinking-stream?key=xxx
```

**响应示例**

```json
data: {"step":"identity_lock","detail":"锁定模特身份与穿搭"}
```

## POD满印提取

POD_FULL_PRINT_EXTRACT：从商品图中提取满版花纹图案，支持多图批量独立提取。

### 创建POD满印提取任务

```http
POST /gateway/api/tushenshi/ai/generate
```

通过通用生图接口创建 POD_FULL_PRINT_EXTRACT 任务；extractMode 仅兼容旧参数，满印提取会忽略该字段。

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `type` | string | 是 |  | 固定任务类型：POD_FULL_PRINT_EXTRACT。 |
| `referenceUrls` | string[] | 是 |  | 商品图片地址，需传 1-5 张；每张图片都会创建独立的提取子任务。 |
| `extractMode` | string | 否 |  | 兼容 POD_EXTRACT 的旧字段；POD_FULL_PRINT_EXTRACT 会忽略该字段，不会因此校验失败。 |
| `aspectRatio` | string | 否 |  | 输出图片比例；不传时使用后端模型选项默认值。 |
| `quality` | string | 否 |  | 图片清晰度选项。 |
| `modelKey` | string | 否 |  | 模型标识。 |
| `channelMode` | string | 否 |  | 生成通道模式。 |

**请求示例**

```json
{"type":"POD_FULL_PRINT_EXTRACT","referenceUrls":["https://oss.example.com/product.jpg"],"extractMode":"pattern","aspectRatio":"1:1","quality":"1k","modelKey":"nano-banana-pro-stable","channelMode":"NORMAL"}
```

**响应参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `data.taskId` | string | 是 |  | POD满印提取任务ID。 |

**响应示例**

```json
{"code":0,"data":{"taskId":"POD_FULL_PRINT_EXTRACT_3201"}}
```

## 穿戴百搭

AI模特图 · 穿戴百搭开放接口。

### 业务流程

GET /v1/wearable-set/scenes -> POST /v1/wearable-set/create -> GET /v1/wearable-set/task/{taskId} -> POST /v1/wearable-set/regenerate。

### 调用步骤

1. **读取配置**（可选） - 有对应 GET 配置接口的模块使用。
   读取模式、品类、款式、场景或模特库等前置配置。
2. **创建任务**
   提交素材和创作参数，创建异步生图任务。
3. **查询进度**
   轮询任务状态；需要实时分析过程时可使用 thinking-key/thinking-stream。
4. **单张重绘**（可选） - 需要微调单张结果图时使用。
   对已生成结果图按下标和补充提示词重绘。

### 穿戴百搭-创建任务

```http
POST /gateway/api/tushenshi/ai/wearable-set/create
```

创建 AI_WEARABLE_SET 穿戴套图任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"materialUrls":["https://oss.example.com/clothes.jpg"],"modelId":"preset_001","scenes":[{"sceneCode":"street","count":2}],"generateCount":2,"modelKey":"nano-banana-pro-stable","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_WEARABLE_SET_1001"}}
```

### 穿戴百搭-查询任务

```http
GET /gateway/api/tushenshi/ai/wearable-set/task/{taskId}
```

查询 AI_WEARABLE_SET 任务状态和结果。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/wearable-set/task/AI_WEARABLE_SET_1001
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_WEARABLE_SET_1001","status":"COMPLETED","images":[{"index":0,"url":"https://oss.example.com/wearable-0.jpg","status":"COMPLETED"}]}}
```

### 穿戴百搭-单张重绘

```http
POST /gateway/api/tushenshi/ai/wearable-set/regenerate
```

对 AI_WEARABLE_SET 结果图做单张重绘。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"taskId":"AI_WEARABLE_SET_1001","imageIndex":0,"prompt":"背景换成通勤街拍","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0}
```

### 穿戴百搭-场景列表

```http
GET /gateway/api/tushenshi/ai/wearable-set/scenes
```

获取穿戴套图可选场景。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"sceneCode":"street","sceneName":"街拍通勤","defaultCount":2}]}
```

### 穿戴百搭-预设模特库

```http
GET /gateway/api/tushenshi/ai/wearable-set/models/preset
```

获取系统预设模特列表。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"id":"preset_001","name":"亚洲女模特","previewUrl":"https://oss.example.com/model.jpg"}]}
```

### 穿戴百搭-我的模特列表

```http
GET /gateway/api/tushenshi/ai/wearable-set/models/mine
```

获取当前用户自定义模特列表。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `page` | integer | 否 | 1 | 页码。 |
| `pageSize` | integer | 否 | 20 | 每页条数。 |

**请求示例**

```json
/v1/wearable-set/models/mine?page=1&pageSize=20
```

**响应示例**

```json
{"code":0,"data":{"list":[{"id":100,"name":"我的模特","previewUrl":"https://oss.example.com/mine.jpg"}],"total":1}}
```

### 穿戴百搭-保存我的模特

```http
POST /gateway/api/tushenshi/ai/wearable-set/models/mine
```

保存用户自定义模特。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"name":"我的模特","imageUrl":"https://oss.example.com/model.jpg"}
```

**响应示例**

```json
{"code":0,"data":{"id":100}}
```

### 穿戴百搭-删除我的模特

```http
DELETE /gateway/api/tushenshi/ai/wearable-set/models/mine/{id}
```

删除用户自定义模特。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `id` | long | 是 |  | 我的模特记录 ID。 |

**请求示例**

```json
/v1/wearable-set/models/mine/100
```

**响应示例**

```json
{"code":0}
```

### 穿戴百搭-生成模特

```http
POST /gateway/api/tushenshi/ai/wearable-set/model/generate
```

按文本参数生成模特。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"gender":"female","age":"young","ethnicity":"asian","style":"fashion","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"jobId":"MODEL_GEN_1001"}}
```

### 穿戴百搭-查询生成模特任务

```http
GET /gateway/api/tushenshi/ai/wearable-set/model/generate/{jobId}
```

查询生成模特任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `jobId` | string | 是 |  | 生成模特任务 ID。 |

**请求示例**

```json
/v1/wearable-set/model/generate/MODEL_GEN_1001
```

**响应示例**

```json
{"code":0,"data":{"jobId":"MODEL_GEN_1001","status":"COMPLETED","imageUrl":"https://oss.example.com/generated-model.jpg"}}
```

### 穿戴百搭-思考流Key

```http
GET /gateway/api/tushenshi/ai/wearable-set/task/{taskId}/thinking-key
```

获取穿戴套图 SSE 思考流 key。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/wearable-set/task/AI_WEARABLE_SET_1001/thinking-key
```

**响应示例**

```json
{"code":0,"data":{"keyBase64":"eyJ0YXNrSWQiOiJBSV9XR...=="}}
```

### 穿戴百搭-思考流SSE

```http
GET /gateway/api/tushenshi/ai/wearable-set/task/{taskId}/thinking-stream
```

连接穿戴套图 SSE 思考流。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `key` | string | 是 |  | thinking-key 接口返回的 SSE 连接 key。 |

**请求示例**

```json
/v1/wearable-set/task/AI_WEARABLE_SET_1001/thinking-stream?key=xxx
```

**响应示例**

```json
data: {"step":"model_lock","detail":"锁定模特身份与穿搭"}
```

## 鞋靴试穿

AI模特图 · 鞋靴试穿开放接口。

### 业务流程

GET /v1/shoe-tryon/styles|poses|scenes -> POST /v1/shoe-tryon/create -> GET /v1/shoe-tryon/task/{taskId}。

### 调用步骤

1. **读取配置**（可选） - 有对应 GET 配置接口的模块使用。
   读取模式、品类、款式、场景或模特库等前置配置。
2. **创建任务**
   提交素材和创作参数，创建异步生图任务。
3. **查询进度**
   轮询任务状态；需要实时分析过程时可使用 thinking-key/thinking-stream。
4. **单张重绘**（可选） - 需要微调单张结果图时使用。
   对已生成结果图按下标和补充提示词重绘。

### 鞋靴试穿-款式列表

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/styles
```

获取鞋靴款式枚举。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"code":"sneaker","name":"运动鞋"}]}
```

### 鞋靴试穿-姿势列表

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/poses
```

获取鞋靴试穿姿势枚举。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"poseCode":"standing","poseName":"站姿"}]}
```

### 鞋靴试穿-场景列表

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/scenes
```

获取鞋靴试穿场景枚举。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"sceneCode":"street","sceneName":"街头"}]}
```

### 鞋靴试穿-场景推荐

```http
POST /gateway/api/tushenshi/ai/shoe-tryon/scenes/recommend
```

智能推荐鞋靴试穿场景。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"shoeImageUrls":["https://oss.example.com/shoe.jpg"],"shoeStyle":"sneaker"}
```

**响应示例**

```json
{"code":0,"data":{"combos":[{"poseCode":"standing","sceneCode":"street","count":2}]}}
```

### 鞋靴试穿-创建任务

```http
POST /gateway/api/tushenshi/ai/shoe-tryon/create
```

创建 AI_SHOE_TRYON 任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"shoeImageUrls":["https://oss.example.com/shoe.jpg"],"shoeStyle":"sneaker","modelGender":"female","modelAge":"young","modelEthnicity":"asian","combos":[{"poseCode":"standing","sceneCode":"street","count":2}],"modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_SHOE_TRYON_1001"}}
```

### 鞋靴试穿-查询任务

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/task/{taskId}
```

查询 AI_SHOE_TRYON 任务状态和结果。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/shoe-tryon/task/AI_SHOE_TRYON_1001
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_SHOE_TRYON_1001","status":"COMPLETED","images":[{"index":0,"url":"https://oss.example.com/shoe-result.jpg"}]}}
```

### 鞋靴试穿-单张重绘

```http
POST /gateway/api/tushenshi/ai/shoe-tryon/regenerate
```

对 AI_SHOE_TRYON 结果图做单张重绘。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"taskId":"AI_SHOE_TRYON_1001","imageIndex":0,"prompt":"换成室内陈列场景","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0}
```

### 鞋靴试穿-思考流Key

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/task/{taskId}/thinking-key
```

获取鞋靴试穿 SSE 思考流 key。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/shoe-tryon/task/AI_SHOE_TRYON_1001/thinking-key
```

**响应示例**

```json
{"code":0,"data":{"keyBase64":"eyJ0YXNrSWQiOiJBSV9T...=="}}
```

### 鞋靴试穿-思考流SSE

```http
GET /gateway/api/tushenshi/ai/shoe-tryon/task/{taskId}/thinking-stream
```

连接鞋靴试穿 SSE 思考流。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `key` | string | 是 |  | thinking-key 接口返回的 SSE 连接 key。 |

**请求示例**

```json
/v1/shoe-tryon/task/AI_SHOE_TRYON_1001/thinking-stream?key=xxx
```

**响应示例**

```json
data: {"step":"shoe_parse","detail":"分析鞋靴款式"}
```

## 首饰试戴

AI模特图 · 首饰穿戴开放接口。

### 业务流程

GET /v1/jewelry-tryon/categories|scenes -> POST /v1/jewelry-tryon/create -> GET /v1/jewelry-tryon/task/{taskId}。

### 调用步骤

1. **读取配置**（可选） - 有对应 GET 配置接口的模块使用。
   读取模式、品类、款式、场景或模特库等前置配置。
2. **创建任务**
   提交素材和创作参数，创建异步生图任务。
3. **查询进度**
   轮询任务状态；需要实时分析过程时可使用 thinking-key/thinking-stream。
4. **单张重绘**（可选） - 需要微调单张结果图时使用。
   对已生成结果图按下标和补充提示词重绘。

### 首饰试戴-品类列表

```http
GET /gateway/api/tushenshi/ai/jewelry-tryon/categories
```

获取首饰品类枚举。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"code":"NECKLACE","name":"项链"}]}
```

### 首饰试戴-场景列表

```http
GET /gateway/api/tushenshi/ai/jewelry-tryon/scenes
```

获取首饰试戴场景枚举。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":[{"sceneCode":"portrait","sceneName":"半身肖像"}]}
```

### 首饰试戴-场景推荐

```http
POST /gateway/api/tushenshi/ai/jewelry-tryon/scenes/recommend
```

智能推荐首饰试戴场景。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"jewelryImageUrls":["https://oss.example.com/necklace.jpg"],"jewelryCategory":"NECKLACE"}
```

**响应示例**

```json
{"code":0,"data":{"scenes":[{"sceneCode":"portrait","count":2}]}}
```

### 首饰试戴-创建任务

```http
POST /gateway/api/tushenshi/ai/jewelry-tryon/create
```

创建 AI_JEWELRY_TRYON 任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"jewelryImageUrls":["https://oss.example.com/necklace.jpg"],"jewelryCategory":"NECKLACE","modelId":"preset_001","scenes":[{"sceneCode":"portrait","count":2}],"modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_JEWELRY_TRYON_1001"}}
```

### 首饰试戴-查询任务

```http
GET /gateway/api/tushenshi/ai/jewelry-tryon/task/{taskId}
```

查询 AI_JEWELRY_TRYON 任务状态和结果。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/jewelry-tryon/task/AI_JEWELRY_TRYON_1001
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_JEWELRY_TRYON_1001","status":"COMPLETED","images":[{"index":0,"url":"https://oss.example.com/jewelry-result.jpg"}]}}
```

### 首饰试戴-单张重绘

```http
POST /gateway/api/tushenshi/ai/jewelry-tryon/regenerate
```

对 AI_JEWELRY_TRYON 结果图做单张重绘。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"taskId":"AI_JEWELRY_TRYON_1001","imageIndex":0,"prompt":"改成高级珠宝广告光影","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0}
```

### 首饰试戴-思考流Key

```http
GET /gateway/api/tushenshi/ai/jewelry-tryon/task/{taskId}/thinking-key
```

获取首饰试戴 SSE 思考流 key。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/jewelry-tryon/task/AI_JEWELRY_TRYON_1001/thinking-key
```

**响应示例**

```json
{"code":0,"data":{"keyBase64":"eyJ0YXNrSWQiOiJBSV9K...=="}}
```

### 首饰试戴-思考流SSE

```http
GET /gateway/api/tushenshi/ai/jewelry-tryon/task/{taskId}/thinking-stream
```

连接首饰试戴 SSE 思考流。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `key` | string | 是 |  | thinking-key 接口返回的 SSE 连接 key。 |

**请求示例**

```json
/v1/jewelry-tryon/task/AI_JEWELRY_TRYON_1001/thinking-stream?key=xxx
```

**响应示例**

```json
data: {"step":"jewelry_parse","detail":"分析首饰品类和佩戴位置"}
```

## 种草图

AI模特图 · 种草图开放接口。

### 业务流程

GET /v1/grass-image/modes -> POST /v1/grass-image/create -> GET /v1/grass-image/task/{taskId}。

### 调用步骤

1. **读取配置**（可选） - 有对应 GET 配置接口的模块使用。
   读取模式、品类、款式、场景或模特库等前置配置。
2. **创建任务**
   提交素材和创作参数，创建异步生图任务。
3. **查询进度**
   轮询任务状态；需要实时分析过程时可使用 thinking-key/thinking-stream。
4. **单张重绘**（可选） - 需要微调单张结果图时使用。
   对已生成结果图按下标和补充提示词重绘。

### 种草图-模式列表

```http
GET /gateway/api/tushenshi/ai/grass-image/modes
```

获取种草图创作模式。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**响应示例**

```json
{"code":0,"data":{"modes":[{"code":"SMART_RECOMMEND","name":"智能推荐"},{"code":"REFERENCE","name":"灵感参考"}],"grassTypes":[{"code":"MODEL_SHOWCASE","name":"模特展示图"},{"code":"SCENE_DISPLAY","name":"场景陈列图"}]}}
```

### 种草图-创建任务

```http
POST /gateway/api/tushenshi/ai/grass-image/create
```

创建 AI_GRASS_IMAGE 种草图任务。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"productImageUrls":["https://oss.example.com/product.jpg"],"creationMode":"SMART_RECOMMEND","grassTypeConfig":[{"type":"MODEL_SHOWCASE","count":2},{"type":"SCENE_DISPLAY","count":2}],"extraDesc":"夏季新品","modelKey":"nano-banana-pro-stable"}
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_GRASS_IMAGE_1001"}}
```

### 种草图-查询任务

```http
GET /gateway/api/tushenshi/ai/grass-image/task/{taskId}
```

查询 AI_GRASS_IMAGE 任务状态和结果。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/grass-image/task/AI_GRASS_IMAGE_1001
```

**响应示例**

```json
{"code":0,"data":{"taskId":"AI_GRASS_IMAGE_1001","status":"COMPLETED","images":[{"index":0,"url":"https://oss.example.com/grass-result.jpg"}]}}
```

### 种草图-单张重绘

```http
POST /gateway/api/tushenshi/ai/grass-image/regenerate
```

对 AI_GRASS_IMAGE 结果图做单张重绘。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**请求体参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `requestBody` | object | 是 |  | 请求 JSON，字段以对应模块接口文档示例为准。 |

**请求示例**

```json
{"taskId":"AI_GRASS_IMAGE_1001","imageIndex":0,"prompt":"改成小红书风格室内种草图","channelMode":"FAST"}
```

**响应示例**

```json
{"code":0}
```

### 种草图-思考流Key

```http
GET /gateway/api/tushenshi/ai/grass-image/task/{taskId}/thinking-key
```

获取种草图 SSE 思考流 key。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**请求示例**

```json
/v1/grass-image/task/AI_GRASS_IMAGE_1001/thinking-key
```

**响应示例**

```json
{"code":0,"data":{"keyBase64":"eyJ0YXNrSWQiOiJBSV9H...=="}}
```

### 种草图-思考流SSE

```http
GET /gateway/api/tushenshi/ai/grass-image/task/{taskId}/thinking-stream
```

连接种草图 SSE 思考流。

**请求头**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `Authorization` | string | 是 |  | 开放平台 API Key，格式 Bearer {apiKey}。 |

**路径参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `taskId` | string | 是 |  | 任务 ID。 |

**Query 参数**

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `key` | string | 是 |  | thinking-key 接口返回的 SSE 连接 key。 |

**请求示例**

```json
/v1/grass-image/task/AI_GRASS_IMAGE_1001/thinking-stream?key=xxx
```

**响应示例**

```json
data: {"step":"grass_plan","detail":"规划种草图内容"}
```

