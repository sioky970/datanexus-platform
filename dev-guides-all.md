# AI模特图五项能力接入更新说明

# AI模特图五项能力接入更新说明

> 发布时间：2026-07-03
> 适用对象：甩手店长技术团队、第三方开放 API 对接方。
> 发布性质：向后兼容新增能力，不影响已有接口调用。

## 本次新增能力

本次在 API 文档中补齐 AI模特图相关五个功能分组：

| 能力 | 对接分组 | 外部路径前缀 | 主任务 |
| --- | --- | --- | --- |
| 穿戴百搭 | 穿戴百搭 | `/v1/wearable-set/**` | `AI_WEARABLE_SET` |
| 鞋靴试穿 | 鞋靴试穿 | `/v1/shoe-tryon/**` | `AI_SHOE_TRYON` |
| 首饰试戴 | 首饰试戴 | `/v1/jewelry-tryon/**` | `AI_JEWELRY_TRYON` |
| 种草图 | 种草图 | `/v1/grass-image/**` | `AI_GRASS_IMAGE` |
| 模特换姿势 | 模特换姿势 | `/v1/model-pose/**` | `AI_MODEL_POSE` |

## 页面查看入口

内部/甩手店长对接同学：

1. 登录图省事 API 平台。
2. 进入 `API 文档`。
3. 点击 `甩手店长 domestic` 卡片，或在左侧展开 `API 文档 / 甩手店长`。
4. 查看 `穿戴百搭`、`鞋靴试穿`、`首饰试戴`、`种草图`、`模特换姿势` 五个分组。

外部开放 API 对接方：

1. 进入 `图省事文档` 或 `图省事接口 open-api`。
2. 查看同名五个开放接口分组。
3. 外部路径统一使用 `/v1/**`，鉴权继续使用 `Authorization: Bearer {apiKey}`。

## AI 对接包导出

如果对接方使用 Claude Code、Codex 等 AI 开发工具，可点击本页右上角 `导出 AI 对接包`。

导出的 Markdown 可直接交给 AI，用于生成客户端封装、任务轮询、SSE 思考流接入和模块差异说明。

## 通用对接流程

五个能力都采用异步任务模型：

1. 读取配置：枚举、模式、场景、模特库等前置配置。
2. 创建任务：调用 `POST /v1/{group}/create`。
3. 查询任务：轮询 `GET /v1/{group}/task/{taskId}`。
4. 可选思考流：先取 `thinking-key`，再连接 `thinking-stream`。
5. 可选单张重绘：调用 `POST /v1/{group}/regenerate`。

## 各能力差异

### 穿戴百搭

- 路径前缀：`/v1/wearable-set`
- 支持场景列表、预设模特库、我的模特库。
- 支持 AI 生成模特：`POST /v1/wearable-set/model/generate`，查询 `GET /v1/wearable-set/model/generate/{jobId}`。
- 主流程：`scenes -> create -> task -> regenerate`。

### 鞋靴试穿

- 路径前缀：`/v1/shoe-tryon`
- 无模特库，模特通过 `modelGender/modelAge/modelEthnicity` 等参数描述。
- 支持款式、姿势、场景枚举，以及场景推荐。
- 主流程：`styles/poses/scenes -> scenes/recommend -> create -> task -> regenerate`。

### 首饰试戴

- 路径前缀：`/v1/jewelry-tryon`
- 新增首饰品类 `jewelryCategory`。
- 模特库复用穿戴百搭的 `/v1/wearable-set/models/*` 能力。
- 主流程：`categories/scenes -> scenes/recommend -> create -> task -> regenerate`。

### 种草图

- 路径前缀：`/v1/grass-image`
- 面向全品类商品种草图。
- 支持智能推荐和灵感参考两类创作模式。
- 主流程：`modes -> create -> task -> regenerate`。

### 模特换姿势

- 路径前缀：`/v1/model-pose`
- 上传 1 张模特素材图，只调整姿势，锁定模特身份、脸、发型、服装、鞋履、配饰。
- 支持智能推荐和文字指令两种模式。
- 主流程：`modes -> create -> task -> regenerate`。

## 对接注意事项

- 这是新增能力，不要求已有接口调用方修改旧接口。
- 创建任务接口返回 `taskId` 后，需要轮询任务详情获取结果图。
- SSE 思考流是可选增强能力，不接入也不影响最终结果查询。
- 鞋靴试穿不提供模特库接口；首饰试戴复用穿戴百搭模特库。
- 具体请求字段、示例和返回结构以对应接口详情页为准。

## 版本记录

- `api-v1.1.0`：新增穿戴百搭。
- `api-v1.2.0`：新增鞋靴试穿。
- `api-v1.3.0`：新增首饰试戴。
- `api-v1.5.0`：新增种草图。
- `api-v1.6.0`：新增模特换姿势。


---

# 商品套图对接流程

# 商品套图 API 对接指南

> 适用业务：**type=GENERATE（商品套图生成）**  
> 最后更新：2026-06-25

---

## 1. 概述

商品套图 API 是图省事开放平台的核心接口之一。你只需提供 1-3 张商品素材图的公网 URL，AI 即可自动分析商品品类特征，一次性生成一组适用于电商平台展示的套图，包含：**主图、卖点图、材质图、场景图、细节图、尺寸图、对比图** 等。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 两种交互模式

| 模式 | `enablePlanConfirm` | 说明 |
|------|---------------------|------|
| **常规模式（推荐）** | `false` | 提交后直接生成，轮询获取结果 |
| **方案确认模式** | `true` | 服务端先生成 Prompt 方案 → 你确认/调整 → 再正式生成 |

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

### 常规路径（enablePlanConfirm = false）

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/images/generate<br/>type=GENERATE 创建套图任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I[完成]
```

### 方案确认路径（enablePlanConfirm = true）

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度（stage=CREATE）"]
    D --> E["④ POST /v1/images/generate<br/>type=GENERATE + enablePlanConfirm=true"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=CONFIRMING| G[展示 promptPlanJson 方案]
    G --> H["⑥ POST /v1/images/generate/confirm<br/>确认方案并开始生成"]
    H --> I{"⑤ GET /v1/task/{taskId}<br/>继续轮询"}
    I -->|status=COMPLETED| J[从 images.url 获取结果图]
    I -->|status=FAILED| K[查看 error 字段排查]
    I -->|status=PROCESSING| I
    F -->|status=COMPLETED| J
    J --> L[完成]
```

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、清晰度、语言、渠道等配置。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | ✅ | 业务模块，套图为 `GENERATE` |
| `ecommercePlatform` | string | 可选 | 电商平台标识（如 `amazon`） |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro&bizModule=GENERATE" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "clarities": [
      { "value": "1k", "label": "1K 标清" },
      { "value": "2k", "label": "2K 高清" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "defaultClarity": "2k",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "imageTypeOptions": [
      { "type": "main_image", "label": "主图", "defaultCount": 1 }
    ],
    "defaultImageTypeMode": "smart",
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `clarities` | 支持的清晰度 | `generateImage` → `quality` |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `imageTypeOptions` | 支持的图片类型 | `generateImage` → `imageTypeConfig` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultClarity` | 默认清晰度 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 业务类型，固定为 `GENERATE` |
| `modelKey` | string | ✅ | 模型 Key |
| `generateCount` | int | ✅ | 生成张数 |
| `referenceCount` | int | ✅ | 参考图数量 |
| `channelMode` | string | ✅ | 渠道模式 |
| `enablePlanConfirm` | boolean | 可选 | 是否开启方案确认 |
| `stage` | string | 可选 | 方案确认模式下：`CREATE` / `CONFIRM` |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=GENERATE&modelKey=nano_banana_pro&generateCount=8&referenceCount=2&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 80,
    "remainingPoints": 920,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建套图生成任务 ★核心接口

> 创建套图生成任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `GENERATE` |
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，1-5 张 |
| `description` | string | ✅ | 商品描述或卖点文案 |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由"获取模型配置"获得） |
| `quality` | string | ✅ | 清晰度，如 `1k`、`2k`（由"获取模型配置"获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速模式）/ `OFFLINE`（离线模式）（由"获取模型配置"获得） |
| `generateCount` | int | ✅ | 生成数量，1-15 |
| `ecommercePlatform` | string | 推荐 | 电商平台标识，如 `amazon`、`shopify` |
| `productName` | string | 推荐 | 商品名称 |
| `supplementPrompt` | string | 可选 | 补充提示词，用于进一步约束生成效果 |
| `enablePlanConfirm` | boolean | 可选 | 是否开启方案确认，默认 `false` |
| `imageTypeMode` | string | 可选 | 图片类型模式：`smart`（智能分配）/ `custom`（自定义） |
| `imageTypeConfig` | object[] | 可选 | 自定义图片类型配置，仅 `imageTypeMode=custom` 时生效 |
| `sellingPointMode` | string | 可选 | 卖点填写方式：`RECOMMEND`（AI 推荐）/ `CUSTOM`（自定义） |
| `sellingPoints` | string[] | 可选 | 自定义卖点标签列表，仅 `sellingPointMode=CUSTOM` 时生效 |
| `showHuman` | boolean | 可选 | 是否在生成图中展示人物 |
| `showText` | boolean | 可选 | 是否在生成图中展示文字 |

**`imageTypeConfig` 子字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `type` | string | 图片类型，如 `main_image`、`selling_point`、`material`、`scene`、`detail`、`size_chart`、`comparison` |
| `enabled` | boolean | 是否生成该类型 |
| `count` | int | 该类型生成张数 |

#### 请求示例

```json
{
  "type": "GENERATE",
  "referenceUrls": [
    "https://your-cdn.example.com/product_01.jpg",
    "https://your-cdn.example.com/product_02.jpg"
  ],
  "productName": "夏季冰丝凉席三件套",
  "description": "天然冰丝面料，亲肤透气，凉而不冰，可折叠易收纳，多色可选",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "quality": "2k",
  "language": "zh-CN",
  "channelMode": "FAST",
  "ecommercePlatform": "amazon",
  "generateCount": 8,
  "enablePlanConfirm": false,
  "imageTypeMode": "smart",
  "sellingPointMode": "RECOMMEND"
}
```

> **关于 `referenceUrls`：** 请自行将商品图片上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。URL 不需要带有我们域名的前缀。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "GENERATE_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `GENERATE_` 开头，用于后续轮询和重绘 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/GENERATE_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "GENERATE_abc123def456",
        "type": "GENERATE",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 45,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "referenceUrls": ["https://your-cdn.example.com/product_01.jpg"],
        "description": "天然冰丝面料...",
        "productName": "夏季冰丝凉席三件套",
        "generateCount": 8
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "GENERATE_abc123def456",
        "type": "GENERATE",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "pointsCost": "80",
        "images": [
          {
            "subTaskId": "GEN_c001",
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/result_0.jpg",
            "title": "商品主图",
            "imageType": "main_image",
            "prompt": "A professional product photo..."
          },
          {
            "subTaskId": "GEN_c002",
            "index": 1,
            "status": "COMPLETED",
            "url": "https://img.example.com/result_1.jpg",
            "title": "卖点展示",
            "imageType": "selling_point",
            "prompt": "Showcase the cooling feature..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（方案确认中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "GENERATE_abc123def456",
        "status": "CONFIRMING",
        "statusText": "待确认方案",
        "promptPlanJson": {
          "plan": [
            { "index": 0, "title": "商品主图", "imageType": "main_image", "prompt": "..." },
            { "index": 1, "title": "卖点展示", "imageType": "selling_point", "prompt": "..." }
          ]
        }
      }
    ]
  }
}
```

> `promptPlanJson` 是方案对象，确认时需整体序列化为字符串传入 `confirmGenerate`。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 全部图片生成完毕 | 从 `images[].url` 获取结果图 / 重绘 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |
| `CONFIRMING` | 待确认方案 | 仅 `enablePlanConfirm=true` 时出现 | 调用确认接口 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个），套图任务含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型 |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 套图结果列表（ImageItem[]） |
| `pointsCost` | string | 实际消耗点数 |
| `promptPlanJson` | object | 方案确认模式下返回的方案 |
| `referenceUrls` | array | 输入参数快照 |
| `description` | string | 输入参数快照 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号 |
| `url` | string | 生成图的公网 URL，可直接访问或下载 |
| `title` | string | 图片标题（如"商品主图"） |
| `imageType` | string | 图片类型（如 `main_image`） |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt |
| `subTaskId` | string | 子任务 ID |

---

### 4.6 确认生成方案（可选）

> 仅当创建任务时 `enablePlanConfirm=true`，且任务轮询到 `status=CONFIRMING` 时调用。  
> 确认后即开始正式生成，消耗额度。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate/confirm` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID |
| `promptPlanJson` | string | ✅ | 方案 JSON 字符串（从 `queryTask` 的 `promptPlanJson` 原样序列化） |

**请求示例：**

```json
{
  "taskId": "GENERATE_abc123def456",
  "promptPlanJson": "{\"plan\":[{\"index\":0,\"title\":\"商品主图\",\"imageType\":\"main_image\",\"prompt\":\"...\"}]}"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "GENERATE_abc123def456"
  }
}
```

> 确认后继续用 `GET /v1/task/{taskId}` 轮询，直到 `COMPLETED` 或 `FAILED`。

---

### 4.7 单张重绘（可选）

> 对套图中不满意的某张图单独重新生成。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate/regenerate` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 原任务 ID（`GENERATE_` 开头） |
| `imageIndex` | int | ✅ | 要重绘的图片下标 |
| `title` | string | 可选 | 新标题 |
| `imageType` | string | 可选 | 图片类型 |
| `prompt` | string | 可选 | 自定义 Prompt |
| `redrawOneLineModify` | string | 推荐 | 一句话描述修改内容，如"把背景换成白色" |
| `channelMode` | string | 可选 | 渠道模式 |

**请求示例：**

```json
{
  "taskId": "GENERATE_abc123def456",
  "imageIndex": 2,
  "redrawOneLineModify": "把背景换成纯白色，去掉阴影"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "GENERATE_xyz789redraw"
  }
}
```

> 重绘会返回新的 `taskId`，继续用 `GET /v1/task/{taskId}` 轮询。

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `GENERATE` | 商品套图 |
| `REPLICATE` | 风格复刻 |
| `MARKETING` | 营销图 |
| `DETAIL` | 商品详情图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |
| `SCENE_FISSION` | 场景裂变 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`quality`（清晰度）：**

| 值 | 说明 |
|----|------|
| `1k` | 1K 标清 |
| `2k` | 2K 高清 |
| `4k` | 4K 超清 |

**`imageType`（图片类型，`imageTypeConfig` 使用）：**

| 值 | 说明 |
|----|------|
| `main_image` | 商品主图 |
| `selling_point` | 卖点图 |
| `material` | 材质图 |
| `scene` | 场景图 |
| `detail` | 细节图 |
| `size_chart` | 尺寸图 |
| `comparison` | 对比图 |

### 5.2 常见问题

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

**Q: 参考图数量有限制吗？**  
A: 建议 1-3 张，最多 5 张。

**Q: 生成数量有限制吗？**  
A: 当前限制 1-15 张。超过 15 张请分次提交。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 生成结果图怎么获取？**  
A: 任务完成后，`images[].url` 字段直接返回结果图的公网 URL，可直接访问或下载。

**Q: 方案确认模式（`enablePlanConfirm=true`）有什么好处？**  
A: 可以在正式消耗点数之前，先看到 AI 规划的每张图的 Prompt，确认或调整后再生成，避免浪费额度。


---

# 详情图对接流程

# 商品详情图 API 对接指南

> 适用业务：**type=DETAIL（商品详情图生成）**  
> 最后更新：2026-06-25

---

## 1. 概述

商品详情图 API 是图省事开放平台的核心接口之一。你只需提供商品素材图的公网 URL 和商品名称，AI 即可自动分析商品特征，一次性生成多张适用于电商平台详情页展示的图片，包括：多角度展示、卖点标注、场景展示、细节特写、尺寸规格等。

与套图（GENERATE）不同，详情图 **不经过方案确认环节**，提交后直接进入生成队列。你不需要了解内部的图片类型划分，后端会根据商品名称和产品信息自动规划。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>bizModule=product_detail"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/images/generate<br/>type=DETAIL 创建详情图任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I[完成]
    I --> J{对某张图不满意？}
    J -->|是| K[⑥ 重绘]
    J -->|否| L[结束]
    K --> F
```

> 与套图不同：详情图无方案确认（`CONFIRMING`）状态，无需调用确认接口。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING", "DETAIL"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、清晰度、语言、渠道等配置。详情图业务模块为 `product_detail`。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | ✅ | 业务模块，详情图为 `product_detail` |
| `ecommercePlatform` | string | 可选 | 电商平台标识（如 `amazon`） |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro&bizModule=product_detail" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "clarities": [
      { "value": "1k", "label": "1K 标清" },
      { "value": "2k", "label": "2K 高清" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "3:4",
    "defaultClarity": "2k",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "detailImageTypeOptions": [
      { "type": "NORMAL", "label": "普通A+ (3:2)" },
      { "type": "ADVANCED_WEB", "label": "高级A+ Web (21:9)" },
      { "type": "ADVANCED_MOBILE", "label": "高级A+ 移动 (4:3)" }
    ],
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `clarities` | 支持的清晰度 | `generateImage` → `quality` |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `detailImageTypeOptions` | **Amazon 专属**，A+ 预设类型 | `generateImage` → `detailImageTypes` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultClarity` | 默认清晰度 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 业务类型，固定为 `DETAIL` |
| `modelKey` | string | ✅ | 模型 Key |
| `generateCount` | int | ✅ | 生成张数 |
| `referenceCount` | int | ✅ | 参考图数量 |
| `channelMode` | string | ✅ | 渠道模式 |
| `detailImageTypes` | string | 可选 | Amazon A+ 预设类型（`NORMAL` / `ADVANCED_WEB` / `ADVANCED_MOBILE`），多值逗号分隔 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=DETAIL&modelKey=nano_banana_pro&generateCount=5&referenceCount=2&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 50,
    "remainingPoints": 950,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建详情图生成任务 ★核心接口

> 创建详情图生成任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `DETAIL` |
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，1-5 张 |
| `productName` | string | ✅ | 商品名称 |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `3:4`、`1:1`（由"获取模型配置"获得） |
| `quality` | string | ✅ | 清晰度，如 `1k`、`2k`（由"获取模型配置"获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速模式）/ `OFFLINE`（离线模式） |
| `generateCount` | int | ✅ | 生成数量，1-15，建议默认 `5` |
| `ecommercePlatform` | string | 推荐 | 电商平台标识，如 `amazon`、`shopify` |
| `productInfo` | string | 可选 | 产品信息或卖点描述 |
| `detailImageTypes` | string[] | 可选 | **仅 Amazon 平台使用**，A+ 预设类型（见下方说明） |
| `country` | string | 可选 | 国家/地区 |

> **与套图的关键区别：** 详情图用 `productName` + `productInfo` 代替套图的 `description`。不支持 `enablePlanConfirm`、`imageTypeMode`、`imageTypeConfig`、`sellingPointMode` 等套图专属参数。

#### Amazon A+ 预设说明

当 `ecommercePlatform = "amazon"` 时，可通过 `detailImageTypes` 参数选择 A+ 预设版式：

| `detailImageTypes` 值 | 说明 | 固定比例 |
|------------------------|------|----------|
| （不传） | 普通比例模式，按 `aspectRatio` 正常生成 | 由 `aspectRatio` 决定 |
| `["NORMAL"]` | 普通 A+ 预设 | 3:2 |
| `["ADVANCED_WEB"]` | 高级 A+ Web 端 | 21:9 |
| `["ADVANCED_MOBILE"]` | 高级 A+ 移动端 | 4:3 |
| `["ADVANCED_WEB", "ADVANCED_MOBILE"]` | 高级 A+ 双端（Web + 移动） | 各端按自身比例 |

> 选择 A+ 预设时，`aspectRatio` 传固定占位值 `"4:3"` 即可。双端模式下生成张数 = `generateCount × 2`，任务会返回两个子任务（各对应一端）。

#### 请求示例（普通模式）

```json
{
  "type": "DETAIL",
  "referenceUrls": [
    "https://your-cdn.example.com/product_01.jpg"
  ],
  "productName": "夏季冰丝凉席三件套",
  "productInfo": "天然冰丝面料，亲肤透气，凉而不冰，可折叠易收纳，多色可选",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "3:4",
  "quality": "2k",
  "language": "zh-CN",
  "channelMode": "FAST",
  "ecommercePlatform": "amazon",
  "generateCount": 5
}
```

#### 请求示例（Amazon 高级A+ 双端）

```json
{
  "type": "DETAIL",
  "referenceUrls": [
    "https://your-cdn.example.com/product_01.jpg"
  ],
  "productName": "夏季冰丝凉席三件套",
  "productInfo": "天然冰丝面料，亲肤透气，凉而不冰",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "4:3",
  "quality": "2k",
  "language": "en-US",
  "channelMode": "FAST",
  "ecommercePlatform": "amazon",
  "generateCount": 5,
  "detailImageTypes": ["ADVANCED_WEB", "ADVANCED_MOBILE"]
}
```

> **关于 `referenceUrls`：** 请自行将商品图片上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "DETAIL_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `DETAIL_` 开头，用于后续轮询和重绘 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/DETAIL_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "DETAIL_abc123def456",
        "type": "DETAIL",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 45,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "referenceUrls": ["https://your-cdn.example.com/product_01.jpg"],
        "productName": "夏季冰丝凉席三件套",
        "productInfo": "天然冰丝面料...",
        "generateCount": 5
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "DETAIL_abc123def456",
        "type": "DETAIL",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "pointsCost": "50",
        "images": [
          {
            "subTaskId": "DET_c001",
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/detail_0.jpg",
            "title": "详情图 1",
            "prompt": "A detailed product showcase..."
          },
          {
            "subTaskId": "DET_c002",
            "index": 1,
            "status": "COMPLETED",
            "url": "https://img.example.com/detail_1.jpg",
            "title": "详情图 2",
            "prompt": "Highlight the material quality..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### Amazon 双端响应说明

当使用 `detailImageTypes: ["ADVANCED_WEB", "ADVANCED_MOBILE"]` 时，`list` 中会返回两个任务条目，分别对应 Web 端和 Mobile 端，各自有独立的 `taskId` 和 `images` 列表：

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "DETAIL_6",
        "status": "COMPLETED",
        "detailImageTypeLabel": "高级A+ Web",
        "images": [ ... ]
      },
      {
        "taskId": "DETAIL_7",
        "status": "COMPLETED",
        "detailImageTypeLabel": "高级A+ 移动",
        "images": [ ... ]
      }
    ]
  }
}
```

> 双端模式下要记住两个 `taskId`，后续重绘时需要指定对应端。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 全部图片生成完毕 | 从 `images[].url` 获取结果图 / 重绘 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

> 详情图 **没有 `CONFIRMING` 状态**，提交后直接进入 `PROCESSING`。

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表，双端模式下含多个条目 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID，以 `DETAIL_` 开头 |
| `type` | string | 业务类型 |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 详情图结果列表（ImageItem[]） |
| `pointsCost` | string | 实际消耗点数 |
| `detailImageTypeLabel` | string | Amazon 双端时标注"高级A+ Web"或"高级A+ 移动" |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号 |
| `url` | string | 生成图的公网 URL，可直接访问或下载 |
| `title` | string | 图片标题 |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt |
| `subTaskId` | string | 子任务 ID |

---

### 4.6 单张重绘（单端）

> 对详情图中不满意的某张图单独重新生成。适用于普通模式和 Amazon 单端修改。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/regenerate` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 原任务 ID（`DETAIL_` 开头） |
| `imageIndex` | int | ✅ | 要重绘的图片下标 |
| `imageSubType` | string | ✅ | 固定为 `"DETAIL"` |
| `redrawOneLineModify` | string | 推荐 | 一句话描述修改内容，如"把背景换成浅灰色" |
| `prompt` | string | 可选 | 自定义 Prompt（通常不需传） |
| `channelMode` | string | 可选 | 渠道模式，沿用原任务配置 |

**请求示例：**

```json
{
  "taskId": "DETAIL_abc123def456",
  "imageIndex": 2,
  "imageSubType": "DETAIL",
  "redrawOneLineModify": "把背景换成浅灰色，增加产品阴影效果"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "DETAIL_xyz789redraw"
  }
}
```

> 重绘会返回新的 `taskId`，继续用 `GET /v1/task/{taskId}` 轮询。

---

### 4.7 双端串行重绘（Amazon 高级A+）

> 仅适用于 Amazon 高级A+ 双端模式。一次调用自动完成 Web 端 → Mobile 端串行重绘。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/regenerate/detail-dual` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `rootTaskId` | string | ✅ | **Web 端**的任务 ID |
| `webImageIndex` | int | ✅ | Web 端要重绘的图片下标 |
| `mobileImageIndex` | int | ✅ | Mobile 端要重绘的图片下标 |
| `redrawOneLineModify` | string | 推荐 | 一句话描述修改内容 |
| `prompt` | string | 可选 | 自定义 Prompt |
| `channelMode` | string | 可选 | 渠道模式，沿用原任务配置 |

**请求示例：**

```json
{
  "rootTaskId": "DETAIL_6",
  "webImageIndex": 0,
  "mobileImageIndex": 0,
  "redrawOneLineModify": "整体色调调亮，文字对比度增强"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "DETAIL_dual_redraw_001"
  }
}
```

> 后端自动串行执行：先重绘 Web 端 → 完成后再重绘 Mobile 端。只需轮询一次 `rootTaskId`，`queryTask` 会同时返回两端最新状态。

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `GENERATE` | 商品套图 |
| `DETAIL` | 商品详情图 |
| `REPLICATE` | 风格复刻 |
| `MARKETING` | 营销图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |
| `SCENE_FISSION` | 场景裂变 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`quality`（清晰度）：**

| 值 | 说明 |
|----|------|
| `1k` | 1K 标清 |
| `2k` | 2K 高清 |
| `4k` | 4K 超清 |

**`detailImageTypes`（Amazon A+ 预设）：**

| 值 | 说明 | 比例 |
|----|------|------|
| `NORMAL` | 普通 A+ | 3:2 |
| `ADVANCED_WEB` | 高级 A+ Web 端 | 21:9 |
| `ADVANCED_MOBILE` | 高级 A+ 移动端 | 4:3 |

### 5.2 常见问题

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

**Q: 参考图数量有限制吗？**  
A: 建议 1-3 张，最多 5 张。

**Q: 生成数量有限制吗？**  
A: 当前限制 1-15 张。未指定时建议使用默认值 5 张。

**Q: 详情图需要确认方案吗？**  
A: 不需要。与套图不同，详情图提交后直接进入生成，没有方案确认环节。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 生成结果图怎么获取？**  
A: 任务完成后，`images[].url` 字段直接返回结果图的公网 URL，可直接访问或下载。

**Q: Amazon A+ 预设怎么选？**  
A: 在 `model-options` 接口的 `detailImageTypeOptions` 中查看可用预设。选择后通过 `detailImageTypes` 参数传入。选 A+ 预设时 `aspectRatio` 传 `"4:3"` 占位即可。

**Q: Amazon 双端模式和单端有什么区别？**  
A: 双端模式（`["ADVANCED_WEB", "ADVANCED_MOBILE"]`）会生成两份图片分别适配 Web 和移动端，`generateCount=5` 实际产出 10 张。重绘时如需两端同步修改，使用 `regenerate-detail-dual` 接口。

**Q: 重绘时怎么区分单端和双端？**  
A: 只有一个 `taskId` → 使用 `POST /v1/images/regenerate`（单端重绘）。有 Web + Mobile 两个 `taskId` → 只改一端用单端重绘，两端同序号一起改用 `POST /v1/regenerate/detail-dual`（双端重绘）。


---

# 商品复刻对接流程

# 商品图复刻 API 对接指南

> 适用业务：**type=REPLICATE（商品图风格复刻）**  
> 最后更新：2026-06-25

---

## 1. 概述

商品图复刻 API 用于将一张竞品风格参考图的视觉风格，迁移到你的产品素材图上，生成一张风格统一的商品图。

你只需提供 **1 张产品素材图** + **1-9 张竞品风格参考图** 的公网 URL，AI 会逐一分析每张参考图的构图、色调、光影等风格特征，并将其应用到产品图上。**每张参考图对应 1 张结果图**——传 5 张参考图就产出 5 张。整个过程无需指定电商平台、无需选择图片类型。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 与其他业务类型的对比

| 维度 | REPLICATE（复刻） | GENERATE（套图） | DETAIL（详情图） |
|------|-------------------|-----------------|-----------------|
| 输入 | 1 产品图 + 1 参考图 | 1-3 张商品图 | 1-5 张商品图 |
| 输出 | 固定 1 张 | 1-15 张 | 1-15 张 |
| 方案确认 | 无 | 有 | 无 |
| 重绘 | 不支持 | 支持 | 支持 |
| 电商平台 | 不需要 | 需要 | 需要 |

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项"]
    C --> D["③ GET /v1/points/preview<br/>type=REPLICATE 预估消耗"]
    D --> E["④ POST /v1/images/generate<br/>type=REPLICATE 创建复刻任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I[完成]
```

> 流程比套图和详情图更简洁：无方案确认、固定 1 张输出、不支持重绘。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、语言、渠道等配置。复刻业务不需要 `bizModule` 和 `ecommercePlatform` 筛选。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |

> 复刻不需要传 `bizModule` 和 `ecommercePlatform`。

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "clarities": [
      { "value": "1k", "label": "1K 标清" },
      { "value": "2k", "label": "2K 高清" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "defaultClarity": "2k",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `clarities` | 支持的清晰度（可能为空） | `generateImage` → `quality`（空则跳过） |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultClarity` | 默认清晰度 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 复刻固定 1 张 = 此点数 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。复刻固定 1 张图、1 张参考图。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `REPLICATE` |
| `modelKey` | string | ✅ | 模型 Key |
| `channelMode` | string | ✅ | 渠道模式 |
| `referenceCount` | int | ✅ | 参考图数量，固定 `1` |

> 复刻不需要传 `generateCount`（固定 1 张）。

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=REPLICATE&modelKey=nano_banana_pro&channelMode=FAST&referenceCount=1" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 10,
    "remainingPoints": 990,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建复刻任务 ★核心接口

> 创建商品图复刻任务，返回 `taskId` 用于后续轮询。每张参考图对应 1 张结果图。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `REPLICATE` |
| `materialUrl` | string | ✅ | **产品素材图**的公网 URL |
| `referenceUrls` | string[] | ✅ | **竞品风格参考图**的公网 URL 列表，**仅限 1 张** |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由"获取模型配置"获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速模式）/ `OFFLINE`（离线模式） |
| `quality` | string | 可选 | 清晰度，如 `1k`、`2k`。仅模型支持清晰度选择时传入 |
| `description` | string | 可选 | 商品描述（可为空串） |
| `supplementPrompt` | string | 可选 | 补充提示词，如"304不锈钢"、"磨砂质感" |

> **与套图/详情图的关键区别：** 复刻不传 `ecommercePlatform`、`generateCount`、`enablePlanConfirm`、`imageTypeMode`、`productName`、`productInfo` 等参数。输出张数 = 参考图张数，无需电商平台。

#### 请求示例（最简模式）

```json
{
  "type": "REPLICATE",
  "materialUrl": "https://your-cdn.example.com/product.jpg",
  "referenceUrls": [
    "https://your-cdn.example.com/style_reference.jpg"
  ],
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "language": "zh-CN",
  "channelMode": "FAST"
}
```

#### 请求示例（完整模式）

```json
{
  "type": "REPLICATE",
  "materialUrl": "https://your-cdn.example.com/product.jpg",
  "referenceUrls": [
    "https://your-cdn.example.com/style_reference.jpg"
  ],
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "quality": "2k",
  "language": "zh-CN",
  "channelMode": "FAST",
  "description": "不锈钢保温杯",
  "supplementPrompt": "304不锈钢，磨砂质感，商务风格"
}
```

> **关于 URL：** `materialUrl` 是你要复刻的产品图，`referenceUrls[0]` 是你想模仿风格的竞品图。请自行将图片上传到 OSS/CDN 确保公网可访问。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "REPLICATE_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `REPLICATE_` 开头，用于后续轮询 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/REPLICATE_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "REPLICATE_abc123def456",
        "type": "REPLICATE",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 60,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 14:00:00",
        "materialUrl": "https://your-cdn.example.com/product.jpg",
        "referenceUrls": ["https://your-cdn.example.com/style_reference.jpg"]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "REPLICATE_abc123def456",
        "type": "REPLICATE",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 14:00:00",
        "pointsCost": "10",
        "images": [
          {
            "subTaskId": "REP_c001",
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/replica_result.jpg",
            "title": "复刻结果",
            "prompt": "Replicate the style from reference..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

> 复刻固定只有 1 张结果图，`images` 数组长度始终为 1，`index` 始终为 `0`。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在复刻 | 继续轮询 |
| `COMPLETED` | 已完成 | 复刻完成 | 遍历 `images` 获取所有结果图 url |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

> 复刻没有 `CONFIRMING` 状态，提交后直接进入 `PROCESSING`。

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（复刻始终 1 个） |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID，以 `REPLICATE_` 开头 |
| `type` | string | 业务类型 |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 复刻结果，长度 = 参考图张数（ImageItem[]） |
| `pointsCost` | string | 实际消耗点数 |
| `materialUrl` | string | 输入参数快照：产品素材图 |
| `referenceUrls` | array | 输入参数快照：风格参考图 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `url` | string | 复刻结果图的公网 URL，可直接访问或下载 |
| `index` | int | 图片序号，对应 `referenceUrls` 中的下标 |
| `title` | string | 图片标题 |
| `prompt` | string | 生成该图使用的 Prompt |
| `subTaskId` | string | 子任务 ID |

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `GENERATE` | 商品套图 |
| `DETAIL` | 商品详情图 |
| `REPLICATE` | 商品图风格复刻 |
| `MARKETING` | 营销图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |
| `SCENE_FISSION` | 场景裂变 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`quality`（清晰度）：**

| 值 | 说明 |
|----|------|
| `1k` | 1K 标清 |
| `2k` | 2K 高清 |
| `4k` | 4K 超清 |

### 5.2 常见问题

**Q: 图片怎么提供？**  
A: 你需要自行将产品素材图和风格参考图上传到 OSS、CDN 或任意图床，确保获得公网可访问的 HTTP/HTTPS URL。

**Q: 参考图可以传多少张？**  
A: 1-9 张。每张参考图都会独立产出一张复刻结果图。

**Q: 生成数量怎么控制？**  
A: 由 `referenceUrls` 的长度决定——传 5 张参考图就产出 5 张结果图。不需要传 `generateCount`。

**Q: 需要指定电商平台吗？**  
A: 不需要。复刻不绑定特定平台，不传 `ecommercePlatform`。

**Q: 支持重绘吗？**  
A: 不支持。如果对结果不满意，修改参数后重新创建任务即可。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、两张图内容不适合复刻、参数不合法、额度不足。

**Q: `quality` 参数什么时候可以不传？**  
A: 调用 `model-options` 接口后，如果返回的 `clarities` 为空数组，说明该模型不支持清晰度选择，此时 `generateImage` 不传 `quality`。

**Q: `description` 和 `supplementPrompt` 有什么区别？**  
A: `description` 是商品的基本描述（如"不锈钢保温杯"），`supplementPrompt` 是附加的风格/材质提示（如"磨砂质感"）。两者都是可选的，按需填写。


---

# 营销图 API 对接指南

# 营销图 API 对接指南

> 适用业务：**type=MARKETING（营销图生成）**  
> 最后更新：2026-07-02

---

## 1. 概述

营销图 API 是图省事开放平台的核心接口之一。你只需提供 **1 张**商品素材图的公网 URL 和**营销文案**，AI 即可自动分析商品特征并结合文案，生成一张带营销元素的促销海报图。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 限制说明

- 每次提交固定生成 **1 张**营销海报
- 参考图仅支持 1 张（多余将报错）
- 不支持方案确认模式（`enablePlanConfirm` 无效）

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项"]
    C --> D["③ GET /v1/points/preview<br/>type=MARKETING 预估消耗"]
    D --> E["④ POST /v1/images/generate<br/>type=MARKETING 创建营销图任务"]
    E --> F{"⑤ GET /v1/task/任务ID<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[获取生成的营销海报]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I{"对结果满意?"}
    I -->|不满意| J["⑥ POST /v1/images/regenerate<br/>单张重绘"]
    J --> F
    I -->|满意| K[完成]
```

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型，需包含 `MARKETING` |
| `data.defaultModel` | string | 推荐默认模型 |

> **注意：** 请确认所选模型的 `supportedModules` 包含 `MARKETING`。

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、清晰度、语言、渠道等配置。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | 可选 | 业务模块，可不传或传 `MARKETING` |
| `ecommercePlatform` | string | 可选 | 电商平台标识 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "clarities": [
      { "value": "1k", "label": "1K 标清" },
      { "value": "2k", "label": "2K 高清" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "defaultClarity": "2k",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `clarities` | 支持的清晰度 | `generateImage` → `quality` |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultClarity` | 默认清晰度 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 业务类型，固定为 `MARKETING` |
| `modelKey` | string | ✅ | 模型 Key |
| `generateCount` | int | ✅ | 生成张数，营销图固定为 `1` |
| `referenceCount` | int | ✅ | 参考图数量，固定为 `1` |
| `channelMode` | string | ✅ | 渠道模式 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=MARKETING&modelKey=nano_banana_pro&generateCount=1&referenceCount=1&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 10,
    "remainingPoints": 920,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建营销图任务 ★核心接口

> 创建营销图生成任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `MARKETING` |
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，**仅支持 1 张** |
| `marketingInfo` | string | ✅ | 营销文案/卖点描述（如"限时5折"、"新品首发"） |
| `modelKey` | string | ✅ | 模型 Key（由 4.1 获取模型列表获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由 4.2 获取模型配置获得） |
| `quality` | string | ✅ | 清晰度，如 `1k`、`2k`（由 4.2 获取模型配置获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由 4.2 获取模型配置获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速模式）/ `OFFLINE`（离线模式） |
| `supplementPrompt` | string | 可选 | 补充提示词，进一步约束生成效果（如"双11大促氛围"） |
| `productName` | string | 可选 | 商品名称 |
| `showHuman` | boolean | 可选 | 是否在生成图中展示人物 |
| `showText` | boolean | 可选 | 是否在生成图中展示文字 |

> **注意：** 以下参数在营销图场景中**无效 / 不需要传递**：
> - `generateCount` — 营销图固定生成 1 张，该参数无效
> - `description` — 营销图使用 `marketingInfo` 字段替代
> - `ecommercePlatform` — 营销图不需要指定电商平台
> - `enablePlanConfirm` — 营销图不支持方案确认模式
> - `imageTypeMode` / `imageTypeConfig` — 营销图无图片类型划分
> - `sellingPointMode` / `sellingPoints` — 营销文案统一走 `marketingInfo`

#### 请求示例

```json
{
  "type": "MARKETING",
  "referenceUrls": [
    "https://your-cdn.example.com/product.jpg"
  ],
  "marketingInfo": "夏季大促，全场5折起！冰丝凉席，凉而不冰，限时抢购",
  "productName": "夏季冰丝凉席三件套",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "quality": "2k",
  "language": "zh-CN",
  "channelMode": "FAST",
  "supplementPrompt": "双11大促，红色背景"
}
```

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "MARKETING_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，用于后续轮询和重绘 |

#### 服务端校验规则

| 规则 | 说明 |
|------|------|
| 参考图数量 | 必须恰好 **1 张**，多传或少传均返回 400 错误 |
| 语言必填 | `language` 字段必填，否则返回 400 错误 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/MARKETING_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "MARKETING_abc123def456",
        "type": "MARKETING",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 45,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-02 10:30:00",
        "referenceUrls": ["https://your-cdn.example.com/product.jpg"],
        "marketingInfo": "夏季大促，全场5折起..."
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "MARKETING_abc123def456",
        "type": "MARKETING",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-02 10:30:00",
        "pointsCost": "10",
        "images": [
          {
            "subTaskId": "MKT_c001",
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/marketing_result.jpg",
            "title": "营销海报",
            "prompt": "A promotional poster..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

> **注意：** 营销图不支持方案确认模式，不会出现 `CONFIRMING` 状态。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 图片生成完毕 | 从 `images[0].url` 获取结果图 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（营销图通常 1 个），含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型 |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 结果图列表（营销图固定 1 张） |
| `pointsCost` | string | 实际消耗点数 |
| `marketingInfo` | string | 输入参数快照 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号（固定为 0） |
| `url` | string | 生成图的公网 URL，可直接访问或下载 |
| `title` | string | 图片标题（如"营销海报"） |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt |
| `subTaskId` | string | 子任务 ID |

---

### 4.6 单张重绘

> 对营销图结果不满意时，重新生成。使用通用重绘接口。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/regenerate` |
| Content-Type | `application/json` |

> **注意：** 营销图使用 `/v1/images/regenerate`，**不是**套图重绘接口 `/v1/images/generate/regenerate`。

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 原任务 ID |
| `imageIndex` | int | ✅ | 要重绘的图片下标，营销图固定为 `0` |
| `redrawOneLineModify` | string | 推荐 | 一句话描述修改内容，如"把背景换成白色" |
| `prompt` | string | 可选 | 自定义完整 Prompt |
| `channelMode` | string | 可选 | 渠道模式（不传则沿用原任务） |

**请求示例：**

```json
{
  "taskId": "MARKETING_abc123def456",
  "imageIndex": 0,
  "redrawOneLineModify": "把背景换成深蓝色星空，文字改为金色"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "MARKETING_xyz789redraw"
  }
}
```

> 重绘会返回新的 `taskId`，继续用 `GET /v1/task/{taskId}` 轮询。

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `MARKETING` | 营销图（本文档） |
| `GENERATE` | 商品套图 |
| `REPLICATE` | 风格复刻 |
| `DETAIL` | 商品详情图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |
| `SCENE_FISSION` | 场景裂变 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`quality`（清晰度）：**

| 值 | 说明 |
|----|------|
| `1k` | 1K 标清 |
| `2k` | 2K 高清 |
| `4k` | 4K 超清 |

### 5.2 常见问题

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

**Q: 参考图数量有限制吗？**  
A: 营销图仅支持 **1 张**参考图，多传或少传都会返回 400 错误。

**Q: 一次能生成几张营销图？**  
A: 每次提交固定生成 **1 张**营销海报。如需多张不同设计，请多次提交不同文案。

**Q: 营销图支持方案确认模式吗？**  
A: 不支持。`enablePlanConfirm` 参数在营销图场景下无效。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 重绘应该用哪个接口？**  
A: 营销图使用 `POST /v1/images/regenerate`，不是套图的 `/v1/images/generate/regenerate`。

**Q: 生成结果图怎么获取？**  
A: 任务完成后，`images[0].url` 字段直接返回结果图的公网 URL，可直接访问或下载。

**Q: 营销文案有什么限制？**  
A: `marketingInfo` 字段建议控制在 200 字以内，过长可能影响生成效果。


---

# 场景裂变 API 对接指南

# 场景裂变 API 对接指南

> 适用业务：**type=SCENE_FISSION（场景裂变）**  
> 最后更新：2025-07-11

---

## 1. 概述

场景裂变 API 是图省事开放平台的核心接口之一。你只需提供 1-5 张商品素材图的公网 URL 和商品名称，AI 即可自动分析商品品类特征，**推荐适合该商品的场景风格**（如现代厨房台面、户外花园、家庭客厅等）。用户选择喜欢的风格后，系统一次性生成该商品在不同场景中的展示图。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 核心特性

| 特性 | 说明 |
|------|------|
| **风格推荐** | 独有的 `POST /v1/scene-fission/styles` 接口，AI 视觉理解模型实时分析商品特征，推荐 1-4 种场景风格 |
| **风格快照** | 用户选中的风格以整张卡片（styleType + styleDescription）原样回传，不依赖数据库表 |
| **双队列异步** | 分析阶段（GPT 视觉理解 + Prompt 规划）与生图阶段（AI 绘画引擎）隔离，互不阻塞 |
| **默认生成数量** | 3 张，范围 1-15 张 |

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>bizModule=scene_fission"]
    C --> D["③ POST /v1/scene-fission/styles<br/>推荐场景风格（可选）"]
    D --> E["④ GET /v1/points/preview<br/>type=SCENE_FISSION 预估消耗"]
    E --> F["⑤ POST /v1/images/generate<br/>type=SCENE_FISSION 创建任务"]
    F --> G{"⑥ GET /v1/task/{taskId}<br/>轮询任务状态"}
    G -->|status=COMPLETED| H[从 images.url 获取结果图]
    G -->|status=FAILED| I[查看 error 字段排查]
    G -->|status=PROCESSING| G
    H --> J[完成]
```

> 步骤 ③ 风格推荐为可选步骤。跳过时创建任务不传 `sceneFissionStyles` 即可。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING", "SCENE_FISSION"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、语言、渠道等配置。场景裂变的 `bizModule` 为 `scene_fission`。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | ✅ | 固定为 `scene_fission` |
| `ecommercePlatform` | string | 可选 | 电商平台标识（如 `amazon`） |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro&bizModule=scene_fission" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

> ⚠️ 场景裂变**不支持清晰度参数**（`quality`），模型配置中不会返回 `clarities` 字段。

---

### 4.3 推荐场景风格 ★独有接口

> 根据商品素材图和商品名称，AI 视觉理解模型实时分析商品特征，推荐适合的场景风格列表。用户选中后，将整张风格卡片原样回传到创建任务接口。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/scene-fission/styles` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `referenceUrls` | string[] | ✅ | 商品素材图的公网 URL 列表，1-5 张（仅首张参与视觉分析） |
| `productName` | string | ✅ | 商品名称 |
| `productInfo` | string | 可选 | 产品信息 & 卖点描述 |
| `ecommercePlatform` | string | 可选 | 电商平台标识（如 `amazon`），用于过滤不适配的风格 |
| `country` | string | 可选 | 目标国家/地区（locale 码） |
| `language` | string | 可选 | 语言（locale 码，如 `en-US`） |
| `showHuman` | boolean | 可选 | 是否允许出现人物，缺省 `false` |
| `showText` | boolean | 可选 | 是否允许出现文字，缺省 `false` |
| `generateCount` | int | 可选 | 目标生成数量（1-15），可影响推荐卡片数量 |

**请求示例：**

```json
{
  "referenceUrls": [
    "https://your-cdn.example.com/pan_01.jpg",
    "https://your-cdn.example.com/pan_02.jpg"
  ],
  "productName": "不粘煎锅",
  "productInfo": "麦饭石涂层，轻量化锅体",
  "ecommercePlatform": "amazon",
  "language": "en-US",
  "showHuman": true,
  "showText": false,
  "generateCount": 5
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "sceneStyles": [
      {
        "styleType": "现代厨房台面",
        "styleDescription": "明亮开放式厨房大理石台面，自然光，简洁现代风格"
      },
      {
        "styleType": "户外花园野餐",
        "styleDescription": "阳光草地木桌上，自然氛围，清新田园风格"
      },
      {
        "styleType": "家庭餐厅温馨",
        "styleDescription": "柔和暖光木桌上，居家温馨，家庭聚餐氛围"
      },
      {
        "styleType": "专业厨师灶台",
        "styleDescription": "不锈钢灶台明火烹饪，商业厨房质感，专业感"
      }
    ]
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.sceneStyles` | array | 推荐的场景风格列表，最多 4 项 |
| `sceneStyles[].styleType` | string | 风格类型名称（如"现代厨房台面"），前端展示主标题 |
| `sceneStyles[].styleDescription` | string | 风格描述，≤ 30 中文字，包含空间环境/光影/氛围。拼提示词时作为关键词 |

> 💡 **设计要点：** 
> - 风格推荐由 GPT 视觉理解模型实时生成，不依赖数据库表。
> - 失败或返回空时自动降级到内置预设，保证弹窗不空白。
> - 用户选中某几项后，将整张卡片（`styleType` + `styleDescription`）原样写入步骤 4.5 的 `sceneFissionStyles` 字段。
> - `styleType` 是同一性 key，前端/后端都按它去重。由于推荐结果是动态的，不要跨次缓存。

**错误场景处理：**

| 场景 | 结果 |
|------|------|
| `referenceUrls` 为空 | 返回错误 code=400 |
| `productName` 为空 | 返回错误 code=400 |
| AI 视觉模型调用失败 | 返回内置预设风格（兜底），不报错 |
| AI 视觉模型返回空 | 返回内置预设风格（兜底），不报错 |

---

### 4.4 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `SCENE_FISSION` |
| `modelKey` | string | ✅ | 模型 Key |
| `generateCount` | int | ✅ | 生成张数 |
| `referenceCount` | int | ✅ | 参考图数量 |
| `channelMode` | string | ✅ | 渠道模式（`FAST` / `OFFLINE`） |
| `enablePlanConfirm` | boolean | 可选 | 是否开启方案确认 |
| `stage` | string | 可选 | 方案确认模式下：`CREATE` / `CONFIRM` |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=SCENE_FISSION&modelKey=nano_banana_pro&generateCount=5&referenceCount=2&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 50,
    "remainingPoints": 950,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.5 创建场景裂变任务 ★核心接口

> 创建场景裂变任务，返回 `taskId` 用于后续轮询。任务提交后进入双队列异步处理：先分析后生图。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `SCENE_FISSION` |
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，1-5 张 |
| `productName` | string | ✅ | 商品名称 |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由"获取模型配置"获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST` / `OFFLINE`（由"获取模型配置"获得） |
| `generateCount` | int | ✅ | 生成数量，1-15 |
| `ecommercePlatform` | string | 推荐 | 电商平台标识，如 `amazon`、`shopify` |
| `productInfo` | string | 可选 | 产品信息 & 卖点描述（如"304不锈钢，结实耐用"） |
| `supplementPrompt` | string | 可选 | 补充提示词，用于进一步约束生成效果 |
| `sceneFissionStyles` | object[] | 可选 | 用户选中的场景风格卡片列表（来自风格推荐接口的选中项） |
| `showHuman` | boolean | 可选 | 是否在生成图中展示人物 |
| `showText` | boolean | 可选 | 是否在生成图中展示文字 |

**`sceneFissionStyles` 子字段：**

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `styleType` | string | ✅ | 风格类型名称，长度 ≤ 64 |
| `styleDescription` | string | 可选 | 风格描述，拼提示词时作为关键词 |

> ⚠️ **约束：** `sceneFissionStyles` 最多 4 项，`styleType` 不可重复。风格卡片来自 4.3 接口的返回结果，前端将选中的卡片整张原样回传。

> ⚠️ **注意：** 场景裂变**不支持** `quality`（清晰度）参数。

#### 请求示例

```json
{
  "type": "SCENE_FISSION",
  "referenceUrls": [
    "https://your-cdn.example.com/pan_01.jpg",
    "https://your-cdn.example.com/pan_02.jpg"
  ],
  "productName": "不粘煎锅",
  "productInfo": "麦饭石涂层，轻量化锅体，不粘不焦",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "language": "en-US",
  "channelMode": "FAST",
  "ecommercePlatform": "amazon",
  "generateCount": 5,
  "showHuman": true,
  "showText": false,
  "sceneFissionStyles": [
    {
      "styleType": "现代厨房台面",
      "styleDescription": "明亮开放式厨房大理石台面，自然光，简洁现代风格"
    },
    {
      "styleType": "户外花园野餐",
      "styleDescription": "阳光草地木桌上，自然氛围，清新田园风格"
    }
  ]
}
```

#### 参数校验规则

| 校验项 | 规则 |
|--------|------|
| `referenceUrls` | 必填，1-5 张 |
| `productName` | 必填，不为空 |
| `generateCount` | 1-15，不传默认 3 |
| `sceneFissionStyles` | 最多 4 项；每项 `styleType` 必填、≤ 64 字符；`styleType` 不可重复 |
| `ecommercePlatform` | 可选，传入时需为合法平台标识 |
| `aspectRatio` | 必填，不可为空 |

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "SCENE_FISSION_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `SCENE_FISSION_` 开头，用于后续轮询和重绘 |

---

### 4.6 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/SCENE_FISSION_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "SCENE_FISSION_abc123def456",
        "type": "SCENE_FISSION",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 40,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2025-07-11 14:30:00",
        "referenceUrls": ["https://your-cdn.example.com/pan_01.jpg"],
        "productName": "不粘煎锅",
        "generateCount": 5
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "SCENE_FISSION_abc123def456",
        "type": "SCENE_FISSION",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2025-07-11 14:30:00",
        "pointsCost": "50",
        "images": [
          {
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/scene_0.jpg",
            "title": "不粘煎锅 - 现代厨房台面",
            "imageType": "scene_fission",
            "subTaskId": "SF_img_001"
          },
          {
            "index": 1,
            "status": "COMPLETED",
            "url": "https://img.example.com/scene_1.jpg",
            "title": "不粘煎锅 - 户外花园野餐",
            "imageType": "scene_fission",
            "subTaskId": "SF_img_002"
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 全部图片生成完毕 | 从 `images[].url` 获取结果图 / 重绘 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个） |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型 |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 结果图列表（ImageItem[]） |
| `pointsCost` | string | 实际消耗点数 |
| `referenceUrls` | array | 输入快照 |
| `productName` | string | 输入快照 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号 |
| `url` | string | 生成图的公网 URL |
| `title` | string | 图片标题（如"不粘煎锅 - 现代厨房台面"） |
| `imageType` | string | 图片类型，固定为 `scene_fission` |
| `status` | string | 单张图片状态 |
| `subTaskId` | string | 子任务 ID |

---

### 4.7 单张重绘

> 对场景裂变任务中不满意的某张图单独重新生成。使用**通用重绘接口**。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/regenerate` |
| Content-Type | `application/json` |

**请求体参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 原任务 ID（`SCENE_FISSION_` 开头） |
| `imageIndex` | int | ✅ | 要重绘的图片下标 |
| `redrawOneLineModify` | string | 推荐 | 一句话描述修改内容，如"把背景换成白色" |
| `prompt` | string | 可选 | 自定义 Prompt |
| `channelMode` | string | 可选 | 渠道模式 |

**请求示例：**

```json
{
  "taskId": "SCENE_FISSION_abc123def456",
  "imageIndex": 2,
  "redrawOneLineModify": "把背景换成白色大理石台面，去掉人物"
}
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "SCENE_FISSION_xyz789retry"
  }
}
```

> 重绘会返回新的 `taskId`，继续用 `GET /v1/task/{taskId}` 轮询。

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `SCENE_FISSION` | 场景裂变 |
| `GENERATE` | 商品套图 |
| `REPLICATE` | 风格复刻 |
| `MARKETING` | 营销图 |
| `DETAIL` | 商品详情图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`status`（任务状态）：**

| 值 | 说明 |
|----|------|
| `PROCESSING` | 生成中 |
| `COMPLETED` | 已完成 |
| `FAILED` | 失败 |

### 5.2 架构全链路图

```mermaid
flowchart LR
    subgraph 调用方
        A[API 调用方]
    end

    subgraph API中台
        B["OpenApiV1Controller<br/>POST /v1/images/generate<br/>POST /v1/scene-fission/styles"]
    end

    subgraph 图省事服务
        C["UserApiController<br/>POST /ai/generate<br/>POST /ai/scene-fission/styles/recommend"]
        D["UserGenerateTaskBO<br/>参数校验 / 创建任务 / 入库 / 预扣点"]
        E["AiImageSceneFissionTaskConsumer<br/>分析队列 + 生图队列"]
        F["TaskExecuteBO<br/>executeSceneFissionAnalysis<br/>executeSceneFissionImage"]
    end

    subgraph AI引擎
        G["GPT 视觉理解<br/>场景分析 + Prompt 规划"]
        H["AI 绘画引擎<br/>DouBao / Gemini / OpenAI"]
    end

    A -->|HTTP| B
    B -->|FacadeProxyService| C
    C --> D
    D -->|MQ: 分析消息| E
    E -->|分析阶段| F
    F --> G
    F -->|MQ: 生图消息| E
    E -->|生图阶段| F
    F --> H
    H -->|结果图片 URL| F
```

**链路详解：**

| 阶段 | 说明 |
|------|------|
| **① API 中台** | 对外暴露统一接口，鉴权后通过 `FacadeProxyService` 转发到图省事服务 |
| **② 图省事** | `UserGenerateTaskBO` 负责参数校验、任务入库、点数预扣。创建完成后投递 MQ 消息 |
| **③ 分析阶段** | `AiImageSceneFissionTaskConsumer` 消费分析队列 → `TaskExecuteBO.executeSceneFissionAnalysis()` → 调用 GPT 视觉理解模型，分析商品特征并规划每张图的 Prompt |
| **④ 生图阶段** | 分析完成后逐张投递生图队列 → `TaskExecuteBO.executeSceneFissionImage()` → 调用 AI 绘画引擎生成单张图片 |
| **⑤ 双队列隔离** | 分析队列与生图队列完全独立，互不阻塞。分析失败可重试，单张生图失败可退费 |

### 5.3 常见问题

**Q: 场景裂变和套图（GENERATE）有什么区别？**  
A: 场景裂变聚焦于"商品 + 不同使用场景"的组合展示，只生成场景图。套图覆盖电商展示全类型（主图/卖点/材质/场景/细节/尺寸/对比）。此外，场景裂变有独有的风格推荐接口，且异步链路为分析→生图双队列。

**Q: 场景裂变支持清晰度参数吗？**  
A: 不支持。`quality` 字段不要传入。

**Q: 风格推荐失败怎么办？**  
A: 风格推荐失败或返回空时，后端自动降级到内置预设风格，不会报错。你也可以跳过风格推荐步骤，创建任务时不传 `sceneFissionStyles`。

**Q: `sceneFissionStyles` 的 styleType 可以自定义吗？**  
A: 建议使用风格推荐接口返回的原始卡片。如果必须自定义，需满足：`styleType` 必填、≤ 64 字符、不可重复，最多 4 项。

**Q: 参考图数量有限制吗？**  
A: 1-5 张。

**Q: 生成数量有限制吗？**  
A: 1-15 张。不传默认 3 张。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 重绘用哪个接口？**  
A: 使用通用重绘接口 `POST /v1/images/regenerate`，**不是** `POST /v1/images/generate/regenerate`（后者仅用于 GENERATE 套图）。


---

# 商品数量图 API 对接指南

# 商品数量图 API 对接指南

> 适用业务：**商品数量图（MULTI_SKU）**  
> 最后更新：2026-06-25

---

## 1. 概述

商品数量图 API 是图省事开放平台的核心接口之一。你只需提供 1-3 张商品素材图的公网 URL 和 SKU 数量（商品件数），AI 即可自动生成一张展示商品件数的数量图，图中会标注如"6pcs"、"8件套"等文案。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>bizModule=multi_sku 获取模型配置"]
    C --> D["③ GET /v1/multi-sku/points-preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/multi-sku/create<br/>创建数量图任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I[完成]
```

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING", "MULTI_SKU"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、清晰度、语言、渠道等配置。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | ✅ | 业务模块，数量图固定为 `multi_sku` |
| `ecommercePlatform` | string | 可选 | 电商平台标识 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro&bizModule=multi_sku" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "clarities": [
      { "value": "1k", "label": "1K 标清" },
      { "value": "2k", "label": "2K 高清" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "defaultClarity": "2k",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `multiSkuCreate` → `aspectRatio` |
| `clarities` | 支持的清晰度 | `multiSkuCreate` → `quality` |
| `languages` | 支持的语言 | `multiSkuCreate` → `language` |
| `channelModes` | 支持的渠道 | `multiSkuCreate` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultClarity` | 默认清晰度 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/multi-sku/points-preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | 可选 | 模型 Key，不传使用默认模型 |
| `channelMode` | string | 可选 | 渠道模式，不传使用默认渠道 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/multi-sku/points-preview?modelKey=nano_banana_pro&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 10,
    "remainingPoints": 920,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建数量图任务 ★核心接口

> 创建商品数量图生成任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/multi-sku/create` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，1-3 张 |
| `skuCount` | int | ✅ | SKU 数量（商品件数），1-99 |
| `modelKey` | string | 推荐 | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | 可选 | 宽高比，如 `1:1`、`3:4`，默认 `1:1`（由"获取模型配置"获得） |
| `quality` | string | 可选 | 清晰度，如 `1k`、`2k`，默认 `1k`（由"获取模型配置"获得） |
| `language` | string | 可选 | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | 可选 | 渠道模式：`NORMAL` / `FAST` / `OFFLINE` / `PREMIUM`（由"获取模型配置"获得） |
| `designatedCopy` | string | 可选 | 指定文案（最多 100 字），如 `8pcs`、`8件套`。不填时画面无文字；填写时严格按输入内容展示 |
| `extraPrompt` | string | 可选 | 补充提示词（最多 500 字），用于进一步约束生成效果 |
| `country` | string | 可选 | 目标语种（兼容字段，通常用 `language` 即可） |

#### 请求示例

```json
{
  "referenceUrls": [
    "https://your-cdn.example.com/product_01.jpg",
    "https://your-cdn.example.com/product_02.jpg"
  ],
  "skuCount": 6,
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "quality": "2k",
  "language": "zh-CN",
  "channelMode": "FAST",
  "designatedCopy": "6件套"
}
```

> **关于 `referenceUrls`：** 请自行将商品图片上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。URL 不需要带有我们域名的前缀。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "MULTI_SKU_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `MULTI_SKU_` 开头，用于后续轮询 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/MULTI_SKU_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "MULTI_SKU_abc123def456",
        "type": "MULTI_SKU",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 45,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "referenceUrls": ["https://your-cdn.example.com/product_01.jpg"],
        "skuCount": 6,
        "designatedCopy": "6件套",
        "generateCount": 1
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "MULTI_SKU_abc123def456",
        "type": "MULTI_SKU",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-06-25 10:30:00",
        "pointsCost": "10",
        "skuCount": 6,
        "referenceUrls": ["https://your-cdn.example.com/product_01.jpg"],
        "designatedCopy": "6件套",
        "language": "zh-CN",
        "aspectRatio": "1:1",
        "quality": "2k",
        "generateCount": 1,
        "images": [
          {
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/result_0.jpg",
            "prompt": "A product photo showing 6 items..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 图片生成完毕 | 从 `images[].url` 获取结果图 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个），数量图任务含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型，固定为 `MULTI_SKU` |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 结果图列表（ImageItem[]） |
| `pointsCost` | string | 实际消耗点数 |
| `referenceUrls` | array | 输入的参考图快照 |
| `skuCount` | int | SKU 数量 |
| `designatedCopy` | string | 指定的展示文案 |
| `language` | string | 语言 |
| `aspectRatio` | string | 宽高比 |
| `quality` | string | 清晰度 |
| `generateCount` | int | 生成张数（固定为 1） |
| `modelKey` | string | 使用的模型 |
| `channelMode` | string | 渠道模式 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号 |
| `url` | string | 生成图的公网 URL，可直接访问或下载 |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt |

---

## 5. 附录

### 5.1 枚举值速查

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `NORMAL` | 标准模式 |
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |
| `PREMIUM` | 升级模式 |

**`quality`（清晰度）：**

| 值 | 说明 |
|----|------|
| `1k` | 1K 标清 |
| `2k` | 2K 高清 |
| `4k` | 4K 超清 |

### 5.2 常见问题

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

**Q: 参考图数量有限制吗？**  
A: 1-3 张。少于 1 张或超过 3 张都会返回参数错误。

**Q: 可以一次生成多张吗？**  
A: 数量图固定生成 1 张。如需多张不同样式的数量图，请分次提交。

**Q: SKU 数量有范围限制吗？**  
A: 支持 1-99 件。超过此范围请分次提交或联系技术支持。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 生成结果图怎么获取？**  
A: 任务完成后，`images[].url` 字段直接返回结果图的公网 URL，可直接访问或下载。

**Q: 数量图支持重绘吗？**  
A: 当前版本不支持重绘。如需修改，请调整参数后重新创建任务。

**Q: `designatedCopy` 和 `extraPrompt` 有什么区别？**  
A: `designatedCopy` 是画面中直接展示的文案（如"6件套"），文字内容严格按输入输出，不翻译不修改。`extraPrompt` 是给 AI 的补充生成指令（如"背景用浅色"），不直接显示在画面上。


---

# 满印提取 API 对接指南

# 满印提取 API 对接指南

> 适用业务：**type=POD_FULL_PRINT_EXTRACT（满印提取）**  
> 最后更新：2025-07-21

---

## 1. 概述

满印提取 API 是图省事开放平台的 POD 类接口之一。你只需提供 1-5 张商品素材图的公网 URL，AI 即可自动分析商品图中的满印设计图案，将其分离为独立的满印素材图，结果可直接用于 POD 定制。

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 与印花提取的区别

满印提取（`POD_FULL_PRINT_EXTRACT`）和印花提取（`POD_EXTRACT`）是两个独立的业务：

| 维度 | POD_FULL_PRINT_EXTRACT（满印提取） | POD_EXTRACT（印花提取） |
|------|----------------------------------|------------------------|
| 提取行为 | **固定**：提取完整满印设计图案 | **可选**：图案 / 文字 / 图案+文字 / 满印 |
| 提取模式 | 无需 `extractMode` | 必须传 `extractMode` |
| 输入 | 1-5 张商品图 | 1-5 张商品图 |
| 输出 | N 张结果（每张参考图对应 1 张） | N 张结果（每张参考图对应 1 张） |
| 方案确认 | 不支持 | 不支持 |
| 重绘 | 不支持 | 支持单张重绘 |

### 核心特征

- **固定 N 入 N 出**：传入 N 张商品图，生成 N 张提取结果，一一对应
- **无需 `generateCount`**：生成数量由参考图数量决定
- **无方案确认模式**：提交后直接生成，轮询获取结果

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项<br/>bizModule=product_detail"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/images/generate<br/>type=POD_FULL_PRINT_EXTRACT 创建任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I["⑥ GET /v1/history/download/file<br/>下载结果图（可选）"]
    I --> J[完成]
```

> 与套图不同，满印提取流程更简洁：无方案确认模式、无重绘接口、无图片类型配置。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。满印提取推荐使用 `GPT-Image-2` 模型。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "gpt-image-2",
        "name": "GPT-Image-2",
        "description": "支持 POD 满印提取、印花提取等场景",
        "supportedModules": ["POD_FULL_PRINT_EXTRACT", "POD_EXTRACT", "POD_FITTING"]
      }
    ],
    "defaultModel": "gpt-image-2"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、渠道模式等配置。满印提取使用 `bizModule=product_detail`。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `gpt-image-2`） |
| `bizModule` | string | ✅ | 业务模块，满印提取为 `product_detail` |
| `ecommercePlatform` | string | 可选 | 电商平台标识（满印提取不依赖） |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=gpt-image-2&bizModule=product_detail" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "gpt-image-2",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "languages": [],
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultAspectRatio": "1:1",
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单张消耗 | 用于计算总消耗 |

> **注意：** 满印提取不支持语言和清晰度配置，`languages` 和 `clarities` 列表通常为空，无需传递 `language` 和 `quality` 参数。

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。满印提取按参考图数量计费。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `POD_FULL_PRINT_EXTRACT` |
| `modelKey` | string | ✅ | 模型 Key |
| `referenceCount` | int | ✅ | 参考图数量（1-5） |
| `channelMode` | string | ✅ | 渠道模式 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=POD_FULL_PRINT_EXTRACT&modelKey=gpt-image-2&referenceCount=3&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 30,
    "remainingPoints": 970,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数（= 参考图数量 × 单张单价） |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

> **计费公式：** 消耗点数 = 参考图张数 × 单张单价。例如 3 张参考图 × 10 点/张 = 30 点。

---

### 4.4 创建满印提取任务 ★核心接口

> 创建满印提取任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `POD_FULL_PRINT_EXTRACT` |
| `referenceUrls` | string[] | ✅ | 商品参考图的公网 URL 列表，**1-5 张** |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速模式）/ `OFFLINE`（离线模式） |

> 以上为满印提取适用的**全部参数**。其他参数（如 `generateCount`、`language`、`quality`、`enablePlanConfirm`、`extractMode` 等）无需传递，系统会自动忽略。

#### 请求示例

```json
{
  "type": "POD_FULL_PRINT_EXTRACT",
  "referenceUrls": [
    "https://your-cdn.example.com/product_full_print_01.jpg",
    "https://your-cdn.example.com/product_full_print_02.jpg",
    "https://your-cdn.example.com/product_full_print_03.jpg"
  ],
  "modelKey": "gpt-image-2",
  "aspectRatio": "1:1",
  "channelMode": "FAST"
}
```

> **关于 `referenceUrls`：** 请自行将商品图片上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。URL 不需要带有我们域名的前缀。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "POD_FULL_PRINT_EXTRACT_12345"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `POD_FULL_PRINT_EXTRACT_` 开头，用于后续轮询 |

> **任务提交后即开始扣费。** 系统会为每张参考图创建独立的提取子任务，并行处理。

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/POD_FULL_PRINT_EXTRACT_12345" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_FULL_PRINT_EXTRACT_12345",
        "type": "POD_FULL_PRINT_EXTRACT",
        "status": "GENERATING",
        "statusText": "生成中",
        "progress": 33,
        "modelKey": "gpt-image-2",
        "createdAt": "2025-07-21 10:30:00",
        "referenceUrls": [
          "https://your-cdn.example.com/product_full_print_01.jpg",
          "https://your-cdn.example.com/product_full_print_02.jpg",
          "https://your-cdn.example.com/product_full_print_03.jpg"
        ],
        "images": [
          {
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/result_0.png",
            "prompt": "帮我提取参考图中，附着在产品上的花纹，图案不允许变形。"
          },
          {
            "index": 1,
            "status": "GENERATING",
            "url": null
          },
          {
            "index": 2,
            "status": "PENDING",
            "url": null
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 1
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_FULL_PRINT_EXTRACT_12345",
        "type": "POD_FULL_PRINT_EXTRACT",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "gpt-image-2",
        "createdAt": "2025-07-21 10:30:00",
        "pointsCost": 30,
        "referenceUrls": [
          "https://your-cdn.example.com/product_full_print_01.jpg",
          "https://your-cdn.example.com/product_full_print_02.jpg",
          "https://your-cdn.example.com/product_full_print_03.jpg"
        ],
        "aspectRatio": "1:1",
        "channelMode": "FAST",
        "images": [
          {
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/pod_full_print_extract_12345_0.png",
            "prompt": "帮我提取参考图中，附着在产品上的花纹，图案不允许变形。"
          },
          {
            "index": 1,
            "status": "COMPLETED",
            "url": "https://img.example.com/pod_full_print_extract_12345_1.png",
            "prompt": "帮我提取参考图中，附着在产品上的花纹，图案不允许变形。"
          },
          {
            "index": 2,
            "status": "COMPLETED",
            "url": "https://img.example.com/pod_full_print_extract_12345_2.png",
            "prompt": "帮我提取参考图中，附着在产品上的花纹，图案不允许变形。"
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PENDING` | 排队中 | 子任务等待处理 | 继续轮询 |
| `GENERATING` | 生成中 | AI 正在提取满印图案 | 继续轮询 |
| `COMPLETED` | 已完成 | 全部图片提取完毕 | 从 `images[].url` 获取结果图 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |
| `PARTIAL_FAILED` | 部分失败 | 部分子任务失败 | 查看各子任务的 `status` |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个），满印提取任务含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型，固定为 `POD_FULL_PRINT_EXTRACT` |
| `status` | string | 任务整体状态 |
| `statusText` | string | 状态描述 |
| `progress` | int | 进度 0-100（= 已完成子任务数 / 总子任务数 × 100） |
| `error` | string | 失败时的错误信息 |
| `images` | array | 提取结果列表（ImageItem[]），按 `index` 与参考图一一对应 |
| `pointsCost` | number | 实际消耗点数 |
| `referenceUrls` | array | 输入参数快照 |
| `aspectRatio` | string | 输入参数快照 |
| `modelKey` | string | 使用的模型 |
| `channelMode` | string | 渠道模式 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号，与 `referenceUrls` 下标对应 |
| `url` | string | 提取结果的公网 URL，可直接访问或下载；未完成时为 `null` |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt（满印提取为固定模板） |

---

### 4.6 下载结果图（可选）

> 下载单张结果图到本地。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/history/download/file` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID |
| `imageIndex` | int | 可选 | 图片下标，默认 0 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/history/download/file?taskId=POD_FULL_PRINT_EXTRACT_12345&imageIndex=0" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -o result_0.png
```

> 返回图片二进制数据，建议用 `-o` 保存到本地文件。也可以通过 `images[].url` 直接下载。

---

## 5. 附录

### 5.1 枚举值速查

**`type`（业务类型，满印提取相关）：**

| 值 | 说明 |
|----|------|
| `POD_FULL_PRINT_EXTRACT` | 满印提取（本接口） |
| `POD_EXTRACT` | 印花提取 |
| `POD_FITTING` | 素材粘合 |
| `GENERATE` | 商品套图 |
| `REPLICATE` | 风格复刻 |
| `MARKETING` | 营销图 |
| `SCENE_FISSION` | 场景裂变 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**`bizModule`（业务模块，`getModelOptions` 使用）：**

| 值 | 适用业务 |
|----|---------|
| `product_detail` | `POD_FULL_PRINT_EXTRACT`（满印提取） |
| `GENERATE` | `GENERATE`（商品套图） |
| （不传） | `POD_EXTRACT`（印花提取）等其他业务 |

### 5.2 常见问题

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

**Q: 参考图数量有限制吗？**  
A: 1-5 张。超出 5 张会返回参数错误。

**Q: 生成数量怎么控制？**  
A: 满印提取固定 N 入 N 出，传入几张参考图就生成几张结果图。无需也不能通过 `generateCount` 指定。

**Q: 能指定提取模式吗（只要图案 / 只要文字）？**  
A: 满印提取固定提取完整满印设计，不支持选择提取模式。如需选择提取模式，请使用印花提取（`type=POD_EXTRACT`）。

**Q: 支持方案确认模式吗？**  
A: 不支持。满印提取提交后直接进入生成，无方案预览和确认环节。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、参数不合法、额度不足。

**Q: 生成结果图怎么获取？**  
A: 任务完成后，`images[].url` 字段直接返回结果图的公网 URL，可直接访问或下载。也可通过 `GET /v1/history/download/file` 接口下载。

**Q: 支持重绘吗？**  
A: 当前版本不支持满印提取的重绘。如需对结果不满意，可重新创建任务提交。


---

# 素材粘合 API 对接指南

# 素材粘合（POD_FITTING）API 对接指南

> 适用业务：**type=POD_FITTING（素材粘合 — 图案/文字贴合到商品底图）**  
> 最后更新：2026-07-01

---

## 1. 概述

素材粘合 API 是图省事开放平台的 POD 定制接口之一。你只需提供商品底图的公网 URL，以及要贴合的图案素材和/或文字内容，AI 即可自动将图案/文字贴合到商品上，生成一张定制化的商品效果图。

### 三种贴合模式

| 模式 | fittingMode 值 | 说明 | 需要的素材 |
|------|------|------|------|
| 图案贴合 | `pattern` | 将图案素材印到商品底图上 | 商品底图 + 图案素材图 |
| 文字贴合 | `text` | 将文字印到商品底图上 | 商品底图 + 字体参考图 + 文字内容 |
| 图案+文字贴合 | `pattern_text` | 图案和文字同时贴合 | 商品底图 + 图案素材图 + 字体参考图 + 文字内容 |

> **注意：** 本 API 不提供图片上传和下载接口。你需要自行准备商品图片的公网 URL，生成结果也通过接口返回的 `images[].url` 直接访问。

### 业务特征

| 特征 | 说明 |
|------|------|
| 生成数量 | 固定 1 张（`generateCount=1`） |
| 方案确认模式 | 不支持（`enablePlanConfirm=false`） |
| 电商平台 | 不涉及（无需传 `ecommercePlatform`） |
| 清晰度 | 不支持选择（由模型自动确定） |

---

## 2. 基础信息

### 2.1 通用配置

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置（bizModule=POD_FITTING）"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/images/generate<br/>type=POD_FITTING 创建粘合任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G[从 images.url 获取结果图]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PROCESSING| F
    G --> I[完成]
```

> **与商品套图的区别：** 素材粘合固定 1 张图、不需要电商平台、不支持方案确认，因此比商品套图少 2 个接口（`getEcommercePlatforms` 和 `confirmGenerate`），共 5 个核心接口。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "MARKETING", "POD_FITTING"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型，需包含 `POD_FITTING` |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、语言、渠道等配置。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |
| `bizModule` | string | ✅ | 业务模块，固定为 `POD_FITTING` |
| `ecommercePlatform` | string | 可选 | 素材粘合不传此参数 |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro&bizModule=POD_FITTING" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "languages": [
      { "value": "en-US", "label": "English" },
      { "value": "zh-CN", "label": "中文（简体）" }
    ],
    "defaultLanguage": "en-US",
    "defaultAspectRatio": "1:1",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST",
    "points": {
      "generatePoints": 10
    }
  }
}
```

> **注意：** 素材粘合不同于商品套图，响应中**不包含** `clarities`（清晰度选项）、`imageTypeOptions`（图片类型选项）、`defaultClarity`、`defaultImageTypeMode` 等字段。

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `languages` | 支持的语言 | `generateImage` → `language` |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `defaultLanguage` | 默认语言 | 建议直接使用 |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |
| `points.generatePoints` | 单次消耗点数 | 用于计算总消耗 |

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `POD_FITTING` |
| `modelKey` | string | ✅ | 模型 Key |
| `generateCount` | int | ✅ | 固定为 `1` |
| `referenceCount` | int | ✅ | 固定为 `1`（商品底图） |
| `channelMode` | string | ✅ | 渠道模式，如 `FAST` |

> 素材粘合不涉及 `enablePlanConfirm`、`stage`、`setGenerateCount`、`detailGenerateCount`、`detailImageTypes` 等参数。

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=POD_FITTING&modelKey=nano_banana_pro&generateCount=1&referenceCount=1&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 10,
    "remainingPoints": 920,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建素材粘合任务 ★核心接口

> 创建素材粘合任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 通用请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `POD_FITTING` |
| `referenceUrls` | string[] | ✅ | 商品底图的公网 URL，传 1 张即可 |
| `fittingMode` | string | ✅ | 贴合模式：`pattern` / `text` / `pattern_text` |
| `modelKey` | string | ✅ | 模型 Key（由"获取模型列表"获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由"获取模型配置"获得） |
| `language` | string | ✅ | 语言，如 `en-US`（由"获取模型配置"获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST` / `OFFLINE`（由"获取模型配置"获得） |
| `generateCount` | int | ✅ | 固定为 `1` |

#### 按模式的条件参数

| 参数 | pattern | text | pattern_text | 类型 | 说明 |
|------|:---:|:---:|:---:|------|------|
| `patternImageUrl` | ✅ | — | ✅ | string | 图案素材图的公网 URL |
| `fontImageUrl` | — | ✅ | ✅ | string | 字体参考图的公网 URL |
| `customText` | — | ✅ | ✅ | string | 要印在商品上的文字内容（必填） |

> **校验规则（服务端）：**
> - pattern 模式未传 `patternImageUrl` → 返回错误 "图案贴合模式 patternImageUrl 必填"
> - text 模式未传 `fontImageUrl` → 返回错误 "文字贴合模式 fontImageUrl 必填"
> - text 模式未传 `customText` → 返回错误 "文字贴合模式 customText 必填"
> - pattern_text 模式缺少 `patternImageUrl` 或 `fontImageUrl` → 返回错误 "图文共同贴合模式需 patternImageUrl 与 fontImageUrl"
> - pattern_text 模式未传 `customText` → 返回错误 "图文共同贴合模式 customText 必填"
> - 未传 `referenceUrls` 或其首张不可用 → 返回错误 "POD_FITTING 商品图必填"

#### 请求示例（pattern — 图案贴合）

```json
{
  "type": "POD_FITTING",
  "referenceUrls": [
    "https://your-cdn.example.com/t-shirt-white.jpg"
  ],
  "fittingMode": "pattern",
  "patternImageUrl": "https://your-cdn.example.com/my-logo.png",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "language": "en-US",
  "channelMode": "FAST",
  "generateCount": 1
}
```

#### 请求示例（text — 文字贴合）

```json
{
  "type": "POD_FITTING",
  "referenceUrls": [
    "https://your-cdn.example.com/t-shirt-white.jpg"
  ],
  "fittingMode": "text",
  "fontImageUrl": "https://your-cdn.example.com/font-style-reference.jpg",
  "customText": "SUMMER VIBES",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "language": "en-US",
  "channelMode": "FAST",
  "generateCount": 1
}
```

#### 请求示例（pattern_text — 图案+文字贴合）

```json
{
  "type": "POD_FITTING",
  "referenceUrls": [
    "https://your-cdn.example.com/t-shirt-white.jpg"
  ],
  "fittingMode": "pattern_text",
  "patternImageUrl": "https://your-cdn.example.com/my-logo.png",
  "fontImageUrl": "https://your-cdn.example.com/font-style-reference.jpg",
  "customText": "SUMMER VIBES",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "language": "en-US",
  "channelMode": "FAST",
  "generateCount": 1
}
```

> **关于 `referenceUrls`：** 请自行将商品底图上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。URL 不需要带有我们域名的前缀。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "POD_FITTING_abc123def456"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `POD_FITTING_` 开头，用于后续轮询和重绘 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/POD_FITTING_abc123def456" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_FITTING_abc123def456",
        "type": "POD_FITTING",
        "status": "PROCESSING",
        "statusText": "生成中",
        "progress": 45,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-01 10:30:00",
        "fittingMode": "pattern",
        "referenceUrls": ["https://your-cdn.example.com/t-shirt-white.jpg"],
        "generateCount": 1
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_FITTING_abc123def456",
        "type": "POD_FITTING",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-01 10:30:00",
        "fittingMode": "pattern",
        "referenceUrls": ["https://your-cdn.example.com/t-shirt-white.jpg"],
        "patternImageUrl": "https://your-cdn.example.com/my-logo.png",
        "generateCount": 1,
        "pointsCost": "10",
        "images": [
          {
            "subTaskId": "PF_c001",
            "index": 0,
            "status": "COMPLETED",
            "url": "https://img.example.com/result_0.jpg",
            "prompt": "Apply the pattern to the product..."
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

> **注意：** 素材粘合 `generateCount=1`，所以 `images` 数组始终只有 1 条记录。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PROCESSING` | 生成中 | AI 正在贴合生成 | 继续轮询 |
| `COMPLETED` | 已完成 | 贴合图片生成完毕 | 从 `images[0].url` 获取结果图 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个），含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID，以 `POD_FITTING_` 开头 |
| `type` | string | 业务类型，固定为 `POD_FITTING` |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `images` | array | 结果图列表（ImageItem[]），仅 1 条 |
| `fittingMode` | string | 贴合模式 |
| `referenceUrls` | array | 商品底图 URL |
| `patternImageUrl` | string | 图案素材 URL |
| `fontImageUrl` | string | 字体参考图 URL |
| `customText` | string | 印字内容 |
| `pointsCost` | string | 实际消耗点数 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号（始终为 0） |
| `url` | string | 生成图的公网 URL，可直接访问或下载 |
| `status` | string | 单张图片状态 |
| `prompt` | string | 生成该图使用的 Prompt |
| `subTaskId` | string | 子任务 ID |

---

## 5. 附录

### 5.1 参数组合矩阵

| 参数 | pattern | text | pattern_text | 说明 |
|------|:---:|:---:|:---:|------|
| `type` | ✅ | ✅ | ✅ | 固定 `POD_FITTING` |
| `referenceUrls` | ✅ | ✅ | ✅ | 商品底图 URL，1 张 |
| `fittingMode` | ✅ | ✅ | ✅ | `pattern` / `text` / `pattern_text` |
| `patternImageUrl` | ✅ | — | ✅ | 图案素材图的公网 URL |
| `fontImageUrl` | — | ✅ | ✅ | 字体参考图的公网 URL |
| `customText` | — | ✅ | ✅ | 印字内容（必填，空字符串不合法） |
| `modelKey` | ✅ | ✅ | ✅ | 模型 Key |
| `aspectRatio` | ✅ | ✅ | ✅ | 宽高比 |
| `language` | ✅ | ✅ | ✅ | 语言 |
| `channelMode` | ✅ | ✅ | ✅ | 渠道模式 |
| `generateCount` | 1 | 1 | 1 | 固定 1 张 |

### 5.2 枚举值速查

**`fittingMode`（贴合模式）：**

| 值 | 说明 |
|----|------|
| `pattern` | 图案贴合（仅贴图案） |
| `text` | 文字贴合（仅贴文字） |
| `pattern_text` | 图案+文字贴合（两者同时贴合） |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

**任务状态（`status`）：**

| 值 | 说明 |
|----|------|
| `PROCESSING` | 生成中 |
| `COMPLETED` | 已完成 |
| `FAILED` | 失败 |

### 5.3 常见问题

**Q: 商品图片怎么提供？**
A: 你需要自行将商品底图、图案素材、字体参考图上传到 OSS、CDN 或任意图床，确保获得公网可访问的 HTTP/HTTPS URL，然后分别填入 `referenceUrls`、`patternImageUrl`、`fontImageUrl`。

**Q: 三种贴合模式有什么区别？**
A: `pattern` 只贴图案（如 Logo），`text` 只贴文字（需同时提供字体参考图 + 文字内容），`pattern_text` 图案和文字同时贴合。选择哪种取决于你的业务需求。

**Q: 可以一次生成多张吗？**
A: 不能。素材粘合每次只生成 1 张效果图，`generateCount` 固定为 `1`。

**Q: 支持方案确认模式吗？**
A: 不支持。素材粘合不需要方案规划（不像套图需要规划每张图的 Prompt），因此 `enablePlanConfirm` 不适用。

**Q: 文字贴合模式下，`customText` 不传会怎样？**
A: 服务端会返回参数校验错误（400）："文字贴合模式 customText 必填"。

**Q: text 模式和 pattern_text 模式都必须传 `fontImageUrl` 吗？**
A: 是的。字体参考图用于 AI 学习你要印的文字的字体风格（字形、排版、颜色等），是必填项。不传会返回校验错误。

**Q: `fontImageUrl` 应该传什么样的图？**
A: 传一张包含你期望的字体风格的参考图，比如一张已有的印刷品图片、字体样本截图等。AI 会根据此图学习字体风格并应用到你的文字内容上。

**Q: 任务失败了怎么排查？**
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问（请确保是公网可访问的直链）、参数不合法（如模式与参数不匹配）、额度不足。

**Q: 生成结果图怎么获取？**
A: 任务完成后，`images[0].url` 字段直接返回结果图的公网 URL，可直接访问或下载。


---

# 印花提取 API 对接指南

# 印花提取 API 对接指南

> 适用业务：**type=POD_EXTRACT（印花提取）**  
> 最后更新：2026-07-03

---

## 1. 概述

印花提取 API 是图省事开放平台的核心接口之一。你只需提供 1-5 张商品素材图的公网 URL，AI 即可自动分析商品图中的设计元素（印花图案、文字内容或两者），将其分离为独立的、可用于 POD 定制的素材图。

**核心特性：N 入 N 出** —— 每张参考图独立提取，输入 N 张商品图 → 输出 N 张提取结果图，一一对应。

### 与商品套图（type=GENERATE）的关键差异

| 维度 | GENERATE（套图） | POD_EXTRACT（印花提取） |
|------|-----------------|------------------------|
| 输入 | 1-3 张参考图 | 1-5 张商品图 |
| 输出 | 1-15 张不同类型图 | N 张提取结果（每张参考图对应 1 张） |
| 电商平台 | 需要 `ecommercePlatform` | 不需要 |
| 生成数量 | `generateCount`（1-15） | 无需指定（N 入 N 出） |
| 方案确认 | 支持 `enablePlanConfirm` | 不支持 |
| 重绘 | 支持 | 不支持 |
| 批量下载 ZIP | 支持 | 不支持 |
| 提取模式 | 无 | 必填 `extractMode` |

### 三种提取模式

| extractMode | 含义 | 输出效果 |
|-------------|------|---------|
| `pattern` | 提取可复用印花/图案元素 | 纯图案，透明/白色背景 |
| `text` | 提取文字内容与风格 | 保留字体、颜色、排版的文字元素 |
| `pattern_text` | 同时提取图案与文字 | 图案 + 文字一起提取 |

---

## 2. 快速开始

### 2.1 基础信息

| 项目 | 值 |
|------|-----|
| Base URL | `https://apicommon.shuaishou.com/api/common` |
| 鉴权方式 | `Authorization: Bearer {apiKey}` |
| 请求格式 | `application/json` |
| 字符编码 | UTF-8 |

> **注意：** 你需要自行将商品图片上传到 OSS、CDN 或其他图床，确保获得公网可访问的 URL。生成结果图通过 `images[].url` 直接访问，或通过 4.6 下载接口获取。

### 2.2 通用响应格式

所有接口统一返回：

```json
{
  "code": 0,
  "msg": "ok",
  "data": { ... }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `code` | int | `0` = 成功，非 0 = 失败 |
| `msg` | string | 状态描述 |
| `data` | object | 具体业务数据 |

### 2.3 通用错误码

| code | 说明 |
|------|------|
| 20004 | API Key 无效 |
| 503 | 开放 API 已关闭 |
| 400 | 请求参数错误 |

---

## 3. 调用流程图

```mermaid
flowchart TD
    A[开始] --> B["① GET /v1/models<br/>获取可用模型"]
    B --> C["② GET /v1/model-options<br/>获取模型配置选项"]
    C --> D["③ GET /v1/points/preview<br/>预估消耗额度"]
    D --> E["④ POST /v1/images/generate<br/>type=POD_EXTRACT 创建印花提取任务"]
    E --> F{"⑤ GET /v1/task/{taskId}<br/>轮询任务状态"}
    F -->|status=COMPLETED| G["⑥ GET /v1/history/download/file<br/>按需下载结果图"]
    F -->|status=FAILED| H[查看 error 字段排查]
    F -->|status=PENDING / ANALYZING / GENERATING| F
    G --> I[完成]
```

### 任务内部处理流程

印花提取任务内部经历两个阶段：

1. **分析阶段（ANALYZING）**：AI 视觉模型分析商品图中的设计元素，按 `extractMode` 生成针对性的生图提示词（Prompt）
2. **生图阶段（GENERATING）**：AI 生图模型根据分析阶段生成的 Prompt，将设计元素从原图中分离并生成独立的素材图

每张参考图的这两个阶段独立执行，互不阻塞。

---

## 4. 接口详解

> 所有接口均需在请求头中携带 `Authorization: Bearer {apiKey}`。

---

### 4.1 获取模型列表

> 查询当前可用的 AI 模型列表。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/models` |

**无请求参数。**

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "models": [
      {
        "key": "nano_banana_pro",
        "name": "Nano Banana Pro",
        "description": "通用电商模型，支持多平台多语言",
        "supportedModules": ["GENERATE", "REPLICATE", "POD_EXTRACT"]
      }
    ],
    "defaultModel": "nano_banana_pro"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.models` | array | 模型列表 |
| `data.models[].key` | string | 模型 Key，后续接口的 `modelKey` 使用 |
| `data.models[].name` | string | 模型名称 |
| `data.models[].description` | string | 模型描述 |
| `data.models[].supportedModules` | array | 支持的业务类型，含 `POD_EXTRACT` 的模型可用 |
| `data.defaultModel` | string | 推荐默认模型 |

---

### 4.2 获取模型配置选项

> 查询指定模型支持的尺寸、渠道等配置。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/model-options` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `modelKey` | string | ✅ | 模型 Key（如 `nano_banana_pro`） |

> **注意：** POD_EXTRACT 查询模型配置时 **不需要** 传 `bizModule` 和 `ecommercePlatform` 参数（与 GENERATE 不同）。

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/model-options?modelKey=nano_banana_pro" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "modelKey": "nano_banana_pro",
    "sizes": [
      { "value": "1:1", "label": "1:1（正方形）" },
      { "value": "3:4", "label": "3:4" }
    ],
    "defaultAspectRatio": "1:1",
    "channelModes": [
      { "value": "FAST", "label": "快速模式" },
      { "value": "OFFLINE", "label": "离线模式" }
    ],
    "defaultChannelMode": "FAST"
  }
}
```

**关键字段说明：**

| 字段 | 说明 | 后续用于 |
|------|------|----------|
| `sizes` | 支持的宽高比 | `generateImage` → `aspectRatio` |
| `defaultAspectRatio` | 默认宽高比 | 建议直接使用 |
| `channelModes` | 支持的渠道 | `generateImage` → `channelMode` |
| `defaultChannelMode` | 默认渠道 | 建议直接使用 |

> **注意：** 印花提取的模型配置响应中 **不包含** `languages`（语言）、`clarities`（清晰度）、`imageTypeOptions`（图片类型）字段——这些是套图专属的，提取不需要。

---

### 4.3 预估消耗额度

> 创建任务前预估本次操作会消耗多少点数。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/points/preview` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 业务类型，固定为 `POD_EXTRACT` |
| `modelKey` | string | ✅ | 模型 Key |
| `referenceCount` | int | ✅ | 参考图数量（即要提取的图片张数） |
| `channelMode` | string | ✅ | 渠道模式 |

> **注意：** POD_EXTRACT 按参考图张数计费（N 张入 N 张出），不需要传 `generateCount`。

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/points/preview?type=POD_EXTRACT&modelKey=nano_banana_pro&referenceCount=3&channelMode=FAST" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

**响应示例：**

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "deductPoints": 30,
    "remainingPoints": 970,
    "totalPoints": 1000,
    "activityStatus": "NONE",
    "freeRemaining": 0
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.deductPoints` | number | 本次预计消耗点数 |
| `data.remainingPoints` | number | 账户剩余点数 |
| `data.totalPoints` | number | 账户总点数 |
| `data.freeRemaining` | int | 剩余免费次数（如有） |

---

### 4.4 创建印花提取任务 ★核心接口

> 创建印花提取任务，返回 `taskId` 用于后续轮询。

| 项目 | 值 |
|------|-----|
| 方法 | `POST` |
| 路径 | `/v1/images/generate` |
| Content-Type | `application/json` |

#### 请求体参数

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `type` | string | ✅ | 固定为 `POD_EXTRACT` |
| `referenceUrls` | string[] | ✅ | 商品图的公网 URL 列表，**1-5 张**。N 张入 N 张出，每张独立提取 |
| `extractMode` | string | ✅ | 提取模式：`pattern`（图案）/ `text`（文字）/ `pattern_text`（图案+文字） |
| `modelKey` | string | ✅ | 模型 Key（由 4.1 获得） |
| `aspectRatio` | string | ✅ | 宽高比，如 `1:1`、`3:4`（由 4.2 获得） |
| `channelMode` | string | ✅ | 渠道模式：`FAST`（快速）/ `OFFLINE`（离线）（由 4.2 获得） |

> **注意：** 以下参数虽然是 `POST /v1/images/generate` 接口的通用字段，但对 `POD_EXTRACT` **不生效、无需传递**：
> - `description` / `supplementPrompt` — 提取不需要商品描述
> - `language` / `quality` — 印花提取不支持语言和清晰度配置
> - `ecommercePlatform` — 不需要电商平台
> - `generateCount` — N 入 N 出，无需指定数量
> - `enablePlanConfirm` — 不支持方案确认模式
> - `imageTypeMode` / `imageTypeConfig` — 非套图，无图片类型划分
> - `sellingPointMode` / `sellingPoints` / `productName` / `productInfo` — 非营销类

#### 请求示例

```json
{
  "type": "POD_EXTRACT",
  "referenceUrls": [
    "https://your-cdn.example.com/t-shirt-design-01.jpg",
    "https://your-cdn.example.com/t-shirt-design-02.jpg",
    "https://your-cdn.example.com/t-shirt-design-03.jpg"
  ],
  "extractMode": "pattern",
  "modelKey": "nano_banana_pro",
  "aspectRatio": "1:1",
  "channelMode": "FAST"
}
```

> **关于 `referenceUrls`：** 请自行将商品图片上传到你的 OSS / CDN 或其他图床，确保 URL 公网可访问。URL 不需要带有我们域名的前缀。

#### 响应示例

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "taskId": "POD_EXTRACT_a1b2c3d4"
  }
}
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `data.taskId` | string | 任务 ID，以 `POD_EXTRACT_` 开头，用于后续轮询和下载 |

---

### 4.5 查询任务状态与结果

> 创建任务后，轮询此接口直到任务完成。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/task/{taskId}` |

**路径参数：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（由创建任务接口返回，以 `POD_EXTRACT_` 开头） |

**轮询建议：**

- 间隔：**每 2.5 秒**一次
- 终止条件：`status` 为 `COMPLETED` 或 `FAILED`
- 可通过 `progress` 字段展示进度

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/task/POD_EXTRACT_a1b2c3d4" \
  -H "Authorization: Bearer YOUR_API_KEY"
```

#### 响应示例（进行中）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_EXTRACT_a1b2c3d4",
        "type": "POD_EXTRACT",
        "status": "GENERATING",
        "statusText": "生成中",
        "progress": 33,
        "extractMode": "pattern",
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-03 10:30:00",
        "referenceUrls": [
          "https://your-cdn.example.com/t-shirt-design-01.jpg",
          "https://your-cdn.example.com/t-shirt-design-02.jpg",
          "https://your-cdn.example.com/t-shirt-design-03.jpg"
        ],
        "aspectRatio": "1:1",
        "images": [
          {
            "index": 0,
            "subTaskId": 1001,
            "status": "COMPLETED",
            "url": "https://img.example.com/extract_0.png",
            "prompt": "Extract the floral pattern from..."
          },
          {
            "index": 1,
            "subTaskId": 1002,
            "status": "GENERATING"
          },
          {
            "index": 2,
            "subTaskId": 1003,
            "status": "PENDING"
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 1
  }
}
```

#### 响应示例（完成）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_EXTRACT_a1b2c3d4",
        "type": "POD_EXTRACT",
        "status": "COMPLETED",
        "statusText": "已完成",
        "progress": 100,
        "extractMode": "pattern",
        "modelKey": "nano_banana_pro",
        "modelName": "Nano Banana Pro",
        "createdAt": "2026-07-03 10:30:00",
        "pointsCost": "30",
        "referenceUrls": [
          "https://your-cdn.example.com/t-shirt-design-01.jpg",
          "https://your-cdn.example.com/t-shirt-design-02.jpg",
          "https://your-cdn.example.com/t-shirt-design-03.jpg"
        ],
        "aspectRatio": "1:1",
        "images": [
          {
            "index": 0,
            "subTaskId": 1001,
            "status": "COMPLETED",
            "url": "https://img.example.com/extract_0.png",
            "title": "印花图案提取",
            "prompt": "Extract the floral pattern from the T-shirt...",
            "lastGenerateModel": "gemini-2.0-flash",
            "lastGenerateDurationMs": 3500,
            "regenerateCount": 0
          },
          {
            "index": 1,
            "subTaskId": 1002,
            "status": "COMPLETED",
            "url": "https://img.example.com/extract_1.png",
            "title": "印花图案提取",
            "prompt": "Extract the geometric design from...",
            "lastGenerateModel": "gemini-2.0-flash",
            "lastGenerateDurationMs": 4200,
            "regenerateCount": 0
          },
          {
            "index": 2,
            "subTaskId": 1003,
            "status": "COMPLETED",
            "url": "https://img.example.com/extract_2.png",
            "title": "印花图案提取",
            "prompt": "Extract the text logo from...",
            "lastGenerateModel": "gemini-2.0-flash",
            "lastGenerateDurationMs": 3800,
            "regenerateCount": 0
          }
        ]
      }
    ],
    "queueDepth": 0,
    "estimatedWaitMinutes": 0
  }
}
```

#### 响应示例（失败）

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "list": [
      {
        "taskId": "POD_EXTRACT_a1b2c3d4",
        "type": "POD_EXTRACT",
        "status": "FAILED",
        "statusText": "部分图片提取失败",
        "progress": 66,
        "error": "第 3 张图片提取失败：生图未返回图片",
        "images": [
          { "index": 0, "status": "COMPLETED", "url": "https://img.example.com/extract_0.png" },
          { "index": 1, "status": "COMPLETED", "url": "https://img.example.com/extract_1.png" },
          { "index": 2, "status": "FAILED", "statusText": "生图未返回图片" }
        ]
      }
    ]
  }
}
```

> **注意：** 单张子任务失败不会导致整单退款——只有失败的那张会自动退款。已成功的图片仍可正常下载。

#### 任务状态枚举

| status | statusText | 说明 | 后续操作 |
|--------|------------|------|----------|
| `PENDING` | 排队中 | 任务已创建，等待执行 | 继续轮询 |
| `ANALYZING` | 分析中 | AI 正在分析商品图 | 继续轮询 |
| `GENERATING` | 生成中 | AI 正在提取印花 | 继续轮询 |
| `COMPLETED` | 已完成 | 全部图片提取完毕 | 从 `images[].url` 获取结果图 |
| `FAILED` | 失败 | 任务执行失败 | 查看 `error` 字段排查 |

#### 关键响应字段速查

**`data` 层：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `list` | array | 任务列表（通常 1 个），含 `images` 数组 |
| `queueDepth` | int | 当前排队深度 |
| `estimatedWaitMinutes` | int | 预估等待分钟 |

**`list[0]`（TaskData）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `taskId` | string | 任务 ID |
| `type` | string | 业务类型，固定 `POD_EXTRACT` |
| `status` | string | 任务状态 |
| `statusText` | string | 状态中文描述 |
| `progress` | int | 进度 0-100 |
| `error` | string | 失败时的错误信息 |
| `extractMode` | string | 提取模式（`pattern` / `text` / `pattern_text`） |
| `images` | array | 提取结果列表（ImageItem[]），按 `index` 排序 |
| `referenceUrls` | array | 输入参数快照：原始参考图 URL |
| `aspectRatio` | string | 输入参数快照：输出比例 |
| `pointsCost` | string | 实际消耗点数 |

**`images[]`（ImageItem）核心字段：**

| 字段 | 类型 | 说明 |
|------|------|------|
| `index` | int | 图片序号（0 起始），与 `referenceUrls` 索引一一对应 |
| `subTaskId` | long | 子任务 ID |
| `status` | string | 单张图片状态 |
| `url` | string | 提取结果的公网 URL，可直接访问或下载 |
| `prompt` | string | AI 生成的提取提示词 |
| `title` | string | 图片标题（如"印花图案提取"） |
| `lastGenerateModel` | string | 实际使用的生图模型 |
| `lastGenerateDurationMs` | long | 生图耗时（毫秒） |
| `regenerateCount` | int | 重绘次数（POD_EXTRACT 始终为 0） |

---

### 4.6 下载单张结果图

> 任务完成后，按需下载指定索引的结果图。

| 项目 | 值 |
|------|-----|
| 方法 | `GET` |
| 路径 | `/v1/history/download/file` |

**请求参数（Query String）：**

| 参数名 | 类型 | 必填 | 说明 |
|--------|------|------|------|
| `taskId` | string | ✅ | 任务 ID（以 `POD_EXTRACT_` 开头） |
| `imageIndex` | int | ✅ | 图片下标，从 0 开始，对应 `images[].index` |

**请求示例：**

```bash
curl "https://apicommon.shuaishou.com/api/common/v1/history/download/file?taskId=POD_EXTRACT_a1b2c3d4&imageIndex=0" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -o extracted_pattern.png
```

> **注意：** 结果图的 `url` 本身就是公网可访问的，你也可以直接从 `images[].url` 下载。此接口适用于需要通过 API 鉴权下载的场景。

> **注意：** POD_EXTRACT **不支持**批量打包下载 ZIP（`POST /v1/history/download/zip`），请按 `imageIndex` 逐张下载。

---

## 5. 附录

### 5.1 枚举值速查

**`extractMode`（提取模式）：**

| 值 | 说明 |
|----|------|
| `pattern` | 图案提取 — 提取可复用的印花/图案元素 |
| `text` | 文字提取 — 提取文字内容与风格 |
| `pattern_text` | 图案+文字 — 同时提取图案与文字 |

**`type`（业务类型）：**

| 值 | 说明 |
|----|------|
| `GENERATE` | 商品套图 |
| `REPLICATE` | 风格复刻 |
| `MARKETING` | 营销图 |
| `DETAIL` | 商品详情图 |
| `AMAZON_ONE_CLICK` | 亚马逊一键出图 |
| `SCENE_FISSION` | 场景裂变 |
| `POD_EXTRACT` | **印花提取（本文档）** |
| `POD_FULL_PRINT_EXTRACT` | 满印提取 |
| `POD_FITTING` | 素材粘合 |
| `POD_MAIN_IMAGE` | POD 主图 |
| `POD_SIZE_CHART` | POD 尺寸图 |
| `POD_DIRECTIONAL_REPLACE` | POD 定向替换 |
| `POD_SCENE` | POD 场景图 |
| `POD_PHOTO_SET` | POD 套图 |

**`channelMode`（渠道模式）：**

| 值 | 说明 |
|----|------|
| `FAST` | 快速模式 |
| `OFFLINE` | 离线模式 |

### 5.2 常见问题

**Q: 印花提取支持什么类型的商品图？**  
A: 支持 T 恤、卫衣、杯子、手机壳等 POD 定制商品的图片。AI 会自动识别商品上的设计元素并提取。

**Q: 一次可以提交几张图？**  
A: 1-5 张。每张图独立提取，输入 N 张输出 N 张。

**Q: 能同时提取图案和文字吗？**  
A: 可以。设置 `extractMode` 为 `pattern_text`，AI 会同时提取图案和文字元素。

**Q: 提取的结果图背景是什么？**  
A: 图案提取（`pattern`）的结果为透明或白色背景的独立素材；文字提取（`text`）保留原文字的字体和风格。

**Q: 印花提取支持重绘吗？**  
A: 不支持。如果对结果不满意，可以修改 `extractMode` 或 `aspectRatio` 后重新提交新任务。

**Q: 轮询频率有要求吗？**  
A: 建议 2-3 秒一次。过于频繁可能触发限流。

**Q: 任务失败了怎么排查？**  
A: 检查响应的 `error` 字段。常见原因：图片 URL 无法访问、`extractMode` 不合法、额度不足。

**Q: 某张子任务失败了，成功的图片还能用吗？**  
A: 可以。每张参考图独立提取，单张失败不影响其他已成功的图片。失败的那张会自动退款。

**Q: 提取结果图怎么获取？**  
A: 任务完成后，`images[].url` 字段直接返回结果图的公网 URL，可直接访问或通过下载接口下载。

**Q: 支持方案确认模式吗？**  
A: 不支持。印花提取 N 入 N 出，直接生成，无需预确认 Prompt。

**Q: 支持批量下载 ZIP 吗？**  
A: 不支持。POD_EXTRACT 不支持批量打包下载，请通过下载接口按 `imageIndex` 逐张获取，或直接从 `images[].url` 下载。

**Q: 商品图片怎么提供？**  
A: 你需要自行将图片上传到 OSS、CDN 或任意图床，确保获得一个公网可访问的 HTTP/HTTPS URL，然后将其填入 `referenceUrls` 数组即可。

