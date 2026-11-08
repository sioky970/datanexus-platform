# 数联千机 · Playwright桌面端Sidecar落地方案

> ✅ **现行有效（2026-09-27 更新）**：本文档技术选型结论已被 2026-09-27「采集引擎统一约定」正式采纳——Windows 桌面端采集引擎改用 **Node.js + Playwright sidecar**，采集逻辑真源统一到顶层 `采集引擎/`，服务器无头采集服务与客户端 sidecar 共用同一份引擎代码。原文中「采集相关业务已经整体下线 / 不得继续推进 Playwright sidecar 工程实现」的表述**作废**，不再适用。
>
> 落地约束以 `AGENTS.md` 的「采集引擎统一约定（2026-09-27）」为准；文档中「现阶段推荐策略」与「不追求单文件 exe」等结论仍然有效，但浏览器运行模式需按客户端实际场景调整（客户端需 `headless:false` 真窗口供用户扫码登录，而非无头）。

---

## 1. 目标

- 在不破坏现有 `Tauri + Rust` 桌面端主体结构的前提下，引入更强的浏览器自动化执行引擎。
- 使用 `Playwright sidecar` 承担京东商家后台的登录、导航、网络抓取、页面提取、下载管理与调试追踪。
- 让主程序只负责业务调度、状态展示、结果落库与服务端上传。
- 形成可打包、可安装、可调试、可维护的 Windows 桌面端交付方案。

---

## 2. 总体结论

推荐的桌面端实现形态为：

```text
Tauri 主程序
    -> 启动 Playwright sidecar
    -> 通过本地 IPC / HTTP / stdio 通信
    -> 下发采集任务
    -> sidecar 执行浏览器自动化
    -> 回传结构化结果 / 日志 / 进度 / 下载产物
    -> 主程序继续做入库、展示、上传
```

推荐技术选型：

- 主程序：`Tauri 2 + Rust + React`
- sidecar：`Node.js + Playwright`
- 打包：桌面安装包内分发 sidecar 与 Playwright 浏览器运行时

---

## 3. 为什么使用 sidecar 而不是直接全量嵌入

### 3.1 主程序职责保持稳定

主程序更适合负责：

- 用户界面
- 任务编排
- 状态与日志展示
- 本地数据库
- 服务端通信

### 3.2 自动化引擎独立演进

sidecar 更适合负责：

- 浏览器生命周期
- 登录态
- 页面交互
- 网络抓包
- 文件下载
- trace / screenshot / video

### 3.3 降低重构冲击

这样可以：

- 保留当前 Tauri 主体
- 逐步替换 `chromiumoxide`
- 不需要一次性重写所有 Rust 自动化逻辑

---

## 4. 目录结构建议

建议在桌面端模块下增加独立 sidecar 目录：

```text
用户端/Windows桌面端/
├── src/
├── src-tauri/
│   ├── src/
│   ├── sidecar/
│   │   ├── ocr-sidecar/
│   │   └── playwright-sidecar/
│   │       ├── package.json
│   │       ├── playwright.config.ts
│   │       ├── src/
│   │       │   ├── main.ts
│   │       │   ├── server.ts
│   │       │   ├── protocol/
│   │       │   ├── browser/
│   │       │   ├── collectors/
│   │       │   ├── download/
│   │       │   ├── auth/
│   │       │   ├── tracing/
│   │       │   └── utils/
│   │       ├── scripts/
│   │       ├── dist/
│   │       └── browsers/
│   └── binaries/
```

---

## 5. sidecar 模块划分

### 5.1 `main.ts`

- sidecar 进程入口
- 初始化配置
- 注册退出信号
- 启动本地服务

### 5.2 `server.ts`

- 暴露本地调用接口
- 接收主程序命令
- 返回执行结果

### 5.3 `protocol/`

- 请求与响应协议定义
- 错误码
- 状态码
- 日志消息结构

### 5.4 `browser/`

- Playwright 浏览器启动
- context 管理
- 页面池管理
- 登录态管理

### 5.5 `collectors/`

- 京东各页面采集逻辑
- 网络抓取逻辑
- DOM 提取逻辑
- 导出下载逻辑

### 5.6 `download/`

- 下载目录隔离
- 下载文件监听
- 完整性校验
- 文件与任务绑定

### 5.7 `auth/`

- 登录态恢复
- storageState 管理
- 风控检测
- 验证码状态上报

### 5.8 `tracing/`

- trace
- screenshot
- video
- HAR

---

## 6. 主程序与 sidecar 通信方式

推荐按阶段选择：

### 6.1 第一阶段推荐

- 本地 HTTP

优点：

- 调试简单
- 前后端工程师都易理解
- 结构清晰

典型方式：

- 主程序启动 sidecar
- sidecar 监听 `127.0.0.1` 上随机或固定本地端口
- 主程序通过 HTTP 调用

### 6.2 第二阶段可选

- stdio IPC
- 命名管道

适合：

- 想减少本地端口暴露
- 想做更紧耦合 sidecar 管理

### 6.3 当前建议

优先使用：

- `本地 HTTP + JSON 协议`

---

## 7. 协议设计建议

### 7.1 统一请求字段

- `request_id`
- `task_type`
- `merchant_id`
- `shop_id`
- `session_id`
- `payload`

### 7.2 统一响应字段

- `request_id`
- `status`
- `result`
- `error`
- `trace_path`
- `snapshot_path`

### 7.3 进度上报

建议 sidecar 支持：

- 主动回调主程序
- 或主程序轮询任务状态

任务状态建议：

- `pending`
- `starting`
- `auth_checking`
- `running`
- `downloading`
- `parsing`
- `success`
- `failed`

---

## 8. 浏览器运行模式

### 8.1 推荐模式

- 使用 Playwright 管理独立浏览器 context
- 每个任务可绑定单独 context 或单独 page

### 8.2 登录态策略

推荐优先使用：

- `storageState` 持久化

而不是自己散落管理 Cookie JSON。

### 8.3 会话隔离

建议：

- 不同商户或不同任务使用不同 session 标识
- 高风险任务可开启独立 context

---

## 9. 数据采集策略落地

### 9.1 网络优先

sidecar 应优先监听：

- XHR
- fetch
- GraphQL

并优先提取结构化 JSON 数据。

### 9.2 DOM 补充

当接口不可用或字段不足时：

- 再走 locator/selector 方式补充 DOM 提取

### 9.3 导出兜底

当页面只支持导出时：

- 触发下载
- 将文件与任务绑定
- 回传主程序进入精简入库流程

### 9.4 OCR 补充

对于图像化区域：

- 截图
- 交给现有 OCR sidecar 识别

---

## 10. 日志与调试设计

sidecar 应输出以下日志：

- 进程启动日志
- 浏览器启动日志
- 页面导航日志
- 接口抓取日志
- 下载日志
- 风控/验证码日志
- 失败堆栈

### 10.1 调试产物

建议保留：

- screenshot
- trace
- video
- HAR
- 页面 HTML 快照

### 10.2 日志目录

建议按任务隔离：

```text
logs/playwright/{date}/{task_id}/
```

---

## 11. 打包与分发方案

### 11.1 推荐交付方式

不是追求“单一 exe”，而是：

- 一个 Windows 安装包
- 内含主程序
- 内含 sidecar
- 内含 Playwright 浏览器依赖

### 11.2 sidecar 打包

如果采用 Node.js：

- 可将编译后的 JS 与 Node Runtime 一起分发
- 或使用 `pkg` / `nexe` 类工具做封装
- 但实际工程中“安装目录内分发运行时 + sidecar”更稳定

### 11.3 浏览器依赖分发

建议选择以下其一：

- 安装包内预置 Playwright 所需浏览器
- 首次安装时静默下载
- 企业离线安装包内完整附带

### 11.4 推荐策略

对桌面端正式产品建议：

- 安装包内直接附带受控浏览器运行时

这样可避免：

- 首次联网安装失败
- 版本不一致
- 浏览器路径异常

---

## 12. Windows exe 可行性说明

### 12.1 结论

可以作为 Windows 桌面端交付的一部分发布。

### 12.2 正确理解

应理解为：

- Windows 桌面端产品可以内置 Playwright sidecar
- sidecar 可以是 exe，也可以是安装目录内的受控运行时程序

### 12.3 不建议执着纯单文件

因为 Playwright 通常还涉及：

- 浏览器内核
- 依赖运行时
- 额外资源文件

所以更现实的交付方式是：

- 安装包级集成

而不是极端追求：

- 单文件零依赖 exe

---

## 13. 安全与权限

### 13.1 本地端口安全

如果使用本地 HTTP：

- 仅监听 `127.0.0.1`
- 增加 token 校验
- 端口由主程序控制

### 13.2 登录态安全

- storageState 存储在应用专属目录
- 应考虑加密存储
- 不应继续沿用固定明文 Cookie 路径

### 13.3 下载目录安全

- 每任务独立目录
- 及时清理临时文件
- 与文件上传系统打通

---

## 14. 与现有仓库关系

### 14.1 现有可保留部分

- Tauri 主程序
- 任务模型
- 进度 UI
- 本地数据库
- OCR sidecar
- 服务端上传链路

### 14.2 现有需逐步替换部分

- `browser_manager.rs` 中的核心浏览器自动化执行逻辑
- Cookie 固定路径方案
- 弱选择器与粗粒度文本抓取
- 下载目录轮询式兜底逻辑

---

## 15. 迁移步骤

### 15.1 第一步

- 新建 `playwright-sidecar`
- 打通最小通信链路
- 让主程序能启动 sidecar 并获取健康检查结果

### 15.2 第二步

- 实现登录态恢复
- 实现单页面采集
- 实现网络抓取

### 15.3 第三步

- 实现下载管理
- 实现 trace / screenshot / video
- 接入工单与诊断包

### 15.4 第四步

- 逐步把高价值采集流程迁移到 sidecar
- 老 `chromiumoxide` 逻辑降级为兼容层

### 15.5 第五步

- 新采集任务默认走 Playwright
- 老逻辑仅保留临时兜底

---

## 16. 建议命令接口

说明：

- 命令命名以 `文档/京东采集命令协议与Sidecar接口规范.md` 为准
- 统一采用 `<domain>.<action>` 风格
- 不再使用下划线风格命令作为正式协议命名

主程序与 sidecar 之间建议先实现以下命令：

- `system.health_check`
- `browser.launch`
- `auth.restore_session`
- `collect.shop_overview`
- `collect.product_analytics`
- `collect.shop_reviews`
- `download.report`
- `browser.take_snapshot`
- `trace.export`
- `system.shutdown`

---

## 17. MVP 范围

第一阶段 MVP：

- sidecar 启动与健康检查
- Playwright 浏览器启动
- storageState 持久化
- 单页面采集
- 网络抓取
- 下载文件接收

第二阶段：

- 多页面采集
- 风控状态机
- trace / video / HAR
- OCR 联动
- 任务池与并发管理

---

## 18. 开发使用说明

涉及以下场景时必须优先阅读本文：

- Playwright sidecar 工程落地
- Tauri 与 sidecar 通信
- Windows 桌面端安装包集成
- Playwright 浏览器依赖分发
- 从 `chromiumoxide` 向 Playwright 迁移

如需进入命令协议、请求响应结构、错误码、日志回传与下载绑定设计，还应继续阅读 `文档/京东采集命令协议与Sidecar接口规范.md`。

如与其他历史文档冲突，以 `AGENTS.md`、`文档/浏览器自动化与数据采集引擎重构建议.md` 与本文档最新约定为准。
