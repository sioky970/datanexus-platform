# 数联千机 · 京东采集命令协议与Sidecar接口规范

> ⚠️ **历史参考（2026-06-22 更新）**：采集相关业务已经整体下线。本文档仅用于回溯旧版采集命令与 sidecar 协议，不再作为现行开发依据。后续不得继续新增或对外暴露采集命令、采集进度事件与采集 sidecar 接口。

---

## 1. 设计目标

- 统一主程序与 sidecar 之间的命令与接口协议。
- 避免 Tauri、前端页面、sidecar 各自维护不一致的命令名。
- 让采集、调试、下载、诊断、登录态恢复、任务进度与错误回传拥有一致的结构。
- 为后续从 `chromiumoxide` 迁移到 `Playwright sidecar` 提供稳定协议层。

---

## 2. 适用范围

本协议适用于：

- Windows 桌面端主程序
- Playwright sidecar
- 前端状态展示
- 任务调度层
- 调试与诊断工具

不直接适用于：

- Web 后端公共 API
- 用户移动端前端

---

## 3. 总体模型

```text
React 前端
    -> Tauri invoke / 事件
    -> Rust 主程序
    -> Playwright sidecar
    -> 京东页面自动化 / 网络抓取 / 下载
    -> 结果回传
    -> Rust 主程序落库 / 事件广播
    -> React 前端更新状态
```

---

## 4. 协议原则

- 命令名必须稳定、可读、可扩展。
- 命令协议优先面向“业务动作”而不是“底层浏览器细节”。
- 所有命令必须带 `request_id`。
- 所有异步任务必须带 `task_id`。
- 所有结果必须可追踪到商户、店铺、任务与页面。

---

## 5. 通用请求结构

### 5.1 基础字段

```json
{
  "request_id": "req_20260613_001",
  "task_id": "task_20260613_001",
  "merchant_id": 10001,
  "shop_id": 20001,
  "session_id": "session_jd_001",
  "command": "collect.shop_overview",
  "payload": {}
}
```

### 5.2 字段说明

- `request_id`
  - 单次命令请求唯一标识
- `task_id`
  - 业务任务标识
- `merchant_id`
  - 商户 ID
- `shop_id`
  - 店铺 ID
- `session_id`
  - 浏览器会话标识
- `command`
  - 执行命令
- `payload`
  - 命令业务参数

---

## 6. 通用响应结构

### 6.1 同步响应

```json
{
  "request_id": "req_20260613_001",
  "task_id": "task_20260613_001",
  "status": "accepted",
  "result": {
    "job_id": "job_001"
  },
  "error": null
}
```

### 6.2 字段说明

- `status`
  - `accepted`
  - `success`
  - `failed`
- `result`
  - 成功结果对象
- `error`
  - 错误对象

---

## 7. 通用错误结构

```json
{
  "code": "AUTH_SESSION_EXPIRED",
  "message": "京东登录态已失效",
  "detail": {
    "page_url": "https://...",
    "hint": "需要用户重新登录"
  }
}
```

---

## 8. 命令命名规范

建议使用：

```text
<domain>.<action>
```

例如：

- `system.health_check`
- `browser.launch`
- `auth.restore_session`
- `collect.shop_overview`
- `collect.product_analytics`
- `download.report`
- `trace.export`

---

## 9. 核心命令清单

### 9.1 系统类命令

- `system.health_check`
- `system.version`
- `system.shutdown`

### 9.2 浏览器类命令

- `browser.launch`
- `browser.close`
- `browser.reset_context`
- `browser.take_snapshot`

### 9.3 登录与会话类命令

- `auth.restore_session`
- `auth.save_session`
- `auth.check_login`
- `auth.clear_session`

### 9.4 采集类命令

- `collect.shop_overview`
- `collect.daily_sales`
- `collect.ads_performance`
- `collect.shop_reviews`
- `collect.search_traffic`
- `collect.competitor_monitor`
- `collect.product_analytics`
- `collect.full_sync`

### 9.5 下载类命令

- `download.prepare`
- `download.report`
- `download.wait_complete`
- `download.bind_file`

### 9.6 调试与诊断类命令

- `trace.start`
- `trace.stop`
- `trace.export`
- `debug.capture_html`
- `debug.capture_network`
- `debug.capture_screenshot`

---

## 10. 核心命令参数规范

### 10.1 `system.health_check`

请求：

```json
{
  "request_id": "req_health_001",
  "command": "system.health_check",
  "payload": {}
}
```

返回：

```json
{
  "request_id": "req_health_001",
  "status": "success",
  "result": {
    "service": "playwright-sidecar",
    "version": "0.1.0",
    "browser_ready": true
  },
  "error": null
}
```

### 10.2 `browser.launch`

用途：

- 启动浏览器实例
- 建立 context

关键参数：

- `headless`
- `session_id`
- `trace_enabled`

### 10.3 `auth.restore_session`

用途：

- 从 storageState 恢复登录态

关键参数：

- `session_id`
- `merchant_id`
- `shop_id`

### 10.4 `collect.shop_overview`

用途：

- 采集店铺概览核心数据

关键参数：

- `date_range`
- `force_refresh`
- `capture_trace`

### 10.5 `download.report`

用途：

- 触发页面导出
- 等待下载
- 回传文件路径与元数据

关键参数：

- `report_type`
- `download_dir`
- `timeout_ms`

---

## 11. 任务状态规范

异步任务统一使用以下状态：

- `pending`
- `starting`
- `auth_checking`
- `navigating`
- `collecting`
- `downloading`
- `parsing`
- `uploading`
- `success`
- `partial_success`
- `failed`
- `cancelled`

---

## 12. 前端与主程序事件主题

建议 Tauri 事件主题统一如下：

- `collect_progress`
- `collect_log`
- `collect_result`
- `collect_error`
- `guard_ready`
- `download_progress`
- `download_complete`
- `trace_ready`

这样可以保证：

- sidecar -> Rust
- Rust -> 前端

事件名保持一致语义。

---

## 13. 进度回传结构

```json
{
  "task_id": "task_001",
  "request_id": "req_001",
  "stage": "collecting",
  "step": "shop_overview",
  "progress": 45,
  "message": "正在抓取店铺概览数据"
}
```

字段说明：

- `stage`
  - 当前阶段
- `step`
  - 当前步骤
- `progress`
  - 百分比
- `message`
  - 可展示给用户的文本

---

## 14. 日志回传结构

```json
{
  "task_id": "task_001",
  "request_id": "req_001",
  "level": "info",
  "module": "collector.shop_overview",
  "message": "页面加载完成，开始抓取接口响应",
  "timestamp": "2026-06-13T10:00:00Z"
}
```

日志级别建议：

- `debug`
- `info`
- `warn`
- `error`

---

## 15. 错误码规范

### 15.1 认证类

- `AUTH_SESSION_EXPIRED`
- `AUTH_LOGIN_REQUIRED`
- `AUTH_CAPTCHA_REQUIRED`
- `AUTH_RISK_CONTROL`

### 15.2 页面类

- `PAGE_NAVIGATION_FAILED`
- `PAGE_TIMEOUT`
- `PAGE_STRUCTURE_CHANGED`
- `PAGE_FRAME_UNAVAILABLE`

### 15.3 数据类

- `DATA_EMPTY`
- `DATA_PARSE_FAILED`
- `DATA_INCOMPLETE`

### 15.4 下载类

- `DOWNLOAD_NOT_STARTED`
- `DOWNLOAD_TIMEOUT`
- `DOWNLOAD_FILE_INVALID`

### 15.5 系统类

- `SYSTEM_SIDECAR_UNAVAILABLE`
- `SYSTEM_BROWSER_LAUNCH_FAILED`
- `SYSTEM_INTERNAL_ERROR`

---

## 16. 下载任务绑定规范

### 16.1 原则

- 所有下载文件必须绑定 `task_id`
- 所有下载文件必须绑定 `request_id`
- 所有下载文件必须写入独立目录

### 16.2 目录规范

```text
downloads/{date}/{task_id}/{request_id}/
```

### 16.3 下载完成回传

```json
{
  "task_id": "task_001",
  "request_id": "req_001",
  "file_name": "report.xlsx",
  "file_size": 123456,
  "storage_path": "downloads/2026-06-13/task_001/req_001/report.xlsx",
  "mime_type": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
}
```

---

## 17. 调试产物规范

### 17.1 可产出内容

- 页面截图
- HTML 快照
- Playwright trace
- HAR
- 视频

### 17.2 路径建议

```text
debug/{date}/{task_id}/{request_id}/
```

### 17.3 产物回传字段

- `trace_path`
- `screenshot_path`
- `html_snapshot_path`
- `har_path`
- `video_path`

---

## 18. 主程序适配建议

Rust 主程序建议提供统一包装层：

- `invoke_sidecar(command, payload)`
- `poll_sidecar_task(task_id)`
- `emit_frontend_event(topic, payload)`

主程序职责：

- 命令转发
- 结果归一化
- 错误码转换
- 前端事件广播
- 本地数据库写入

---

## 19. 向前兼容与迁移

### 19.1 兼容原则

- 旧 `browser_manager.rs` 命令可暂时保留
- 新协议应优先围绕 sidecar 建设
- 前端层尽量不直接感知 sidecar 实现细节

### 19.2 迁移策略

建议阶段：

1. 新增 sidecar 协议层
2. Rust 增加统一封装
3. 前端切换到统一业务命令
4. 老 `chromiumoxide` 命令降级为兼容层

---

## 20. 与其他文档关系

- `京东数据采集系统详细设计.md`
  - 定义采集任务与业务边界
- `浏览器自动化与数据采集引擎重构建议.md`
  - 定义技术选型与重构方向
- `Playwright桌面端Sidecar落地方案.md`
  - 定义工程实现与打包交付
- 本文档
  - 定义命令协议与接口层规范

---

## 21. MVP 范围

第一阶段需要先定下：

- 命令命名
- 请求响应结构
- 任务状态
- 日志回传
- 错误码
- 下载绑定

第二阶段再补：

- WebSocket 实时推送
- 命名管道通信
- 批量任务协议
- 优先级队列协议

---

## 22. 开发使用说明

涉及以下场景时必须优先阅读本文：

- 定义主程序与 sidecar 命令名
- 设计本地 HTTP / IPC 协议
- 定义进度与日志回传
- 设计下载绑定与调试产物回传
- 从旧自动化命令迁移到 Playwright sidecar

如与其他历史文档冲突，以 `AGENTS.md`、`文档/浏览器自动化与数据采集引擎重构建议.md`、`文档/Playwright桌面端Sidecar落地方案.md` 与本文档最新约定为准。
