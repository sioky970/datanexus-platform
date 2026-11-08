# 数联千机 · Playwright采集任务状态机与错误恢复规范

> ⚠️ **历史参考（2026-06-22 更新）**：采集相关业务已经整体下线。本文档仅用于回溯旧版 Playwright 采集任务状态机，不再作为现行开发依据。后续不得继续新增采集状态、采集错误恢复、人工接管采集或采集诊断包能力。

---

## 1. 设计目标

- 为 Playwright 采集任务建立可执行的统一状态机。
- 将“错误提示”升级为“可恢复流程”。
- 明确哪些错误可以自动重试，哪些必须人工接管。
- 为前端状态展示、工单系统、诊断包、日志和追踪产物提供统一语义。

---

## 2. 状态机总览

建议采集任务统一采用以下状态：

- `pending`
- `starting`
- `auth_checking`
- `login_required`
- `captcha_required`
- `risk_control`
- `navigating`
- `collecting`
- `downloading`
- `parsing`
- `uploading`
- `retry_waiting`
- `partial_success`
- `success`
- `failed`
- `cancelled`
- `manual_intervention_required`

---

## 3. 状态说明

### 3.1 前置状态

- `pending`
  - 任务已创建，等待调度
- `starting`
  - sidecar 启动或浏览器 context 初始化中

### 3.2 认证相关状态

- `auth_checking`
  - 检查 storageState / 登录态
- `login_required`
  - 需要用户重新登录
- `captcha_required`
  - 触发验证码，等待人工处理
- `risk_control`
  - 触发风控页、二次验证或异常校验

### 3.3 执行状态

- `navigating`
  - 页面导航中
- `collecting`
  - 正在抓取接口 / DOM 数据
- `downloading`
  - 正在等待报表下载
- `parsing`
  - 正在解析下载文件或结构化输出
- `uploading`
  - 正在将结果传回主程序或服务端

### 3.4 结束状态

- `partial_success`
  - 部分步骤成功，部分失败
- `success`
  - 全部成功
- `failed`
  - 无法继续恢复
- `cancelled`
  - 用户主动取消
- `manual_intervention_required`
  - 需要人工处理后才能继续

---

## 4. 状态流转建议

```text
pending
  -> starting
  -> auth_checking
  -> navigating
  -> collecting
  -> downloading
  -> parsing
  -> uploading
  -> success
```

异常分支：

```text
auth_checking -> login_required
auth_checking -> captcha_required
auth_checking -> risk_control

navigating / collecting / downloading / parsing
  -> retry_waiting
  -> navigating / collecting / downloading / parsing

任何执行阶段
  -> partial_success
  -> failed
  -> manual_intervention_required
```

---

## 5. 错误分类

### 5.1 认证类错误

- 登录态失效
- Cookie / storageState 无效
- 需要重新登录

### 5.2 验证码类错误

- 图片验证码
- 滑块验证
- 二次校验页面

### 5.3 风控类错误

- 高频访问触发限制
- 可疑登录提醒
- 页面跳转到风险校验

### 5.4 页面类错误

- 页面加载超时
- frame 不可用
- 页面结构变更
- locator 丢失

### 5.5 数据类错误

- 接口为空
- DOM 数据缺失
- 关键字段丢失
- 解析失败

### 5.6 下载类错误

- 下载未触发
- 下载超时
- 文件损坏
- 文件与任务不匹配

### 5.7 系统类错误

- sidecar 异常退出
- 浏览器启动失败
- 本地磁盘空间不足
- 调试产物写入失败

---

## 6. 自动恢复策略

### 6.1 可自动重试

适用于：

- 页面超时
- 网络波动
- 单次导航失败
- 下载未完成
- 接口瞬时为空

建议：

- 默认重试 1~3 次
- 使用指数退避
- 每次重试都记录日志

### 6.2 不可自动重试

适用于：

- 登录态失效
- 验证码
- 风控页
- 明确页面结构变更

这类情况应：

- 进入 `manual_intervention_required`
- 给出可读错误提示
- 引导用户或运营介入

---

## 7. 重试策略建议

### 7.1 页面导航失败

- 最多重试 2 次
- 第二次重试前可重建 page

### 7.2 接口抓取为空

- 最多重试 2 次
- 应先判断是否因为筛选条件无数据

### 7.3 下载失败

- 最多重试 2 次
- 第二次前可重新打开下载页或重新点击导出

### 7.4 sidecar 内部异常

- 可由主程序尝试重启 sidecar 1 次
- 超过后转人工处理

---

## 8. 人工接管策略

以下场景应支持人工接管：

- 登录态失效
- 验证码
- 风控页
- 下载权限异常
- 页面重大改版

人工接管后，任务可：

- `resume`
- `cancel`
- `restart`

---

## 9. 前端提示规范

### 9.1 用户可读提示

每个错误都应提供：

- 简明原因
- 当前状态
- 建议动作

示例：

- `登录态已失效，请重新登录京东商家后台后重试`
- `当前触发验证码，请在浏览器中完成验证`
- `平台页面结构可能已更新，系统已生成诊断信息，请联系支持`

### 9.2 内部诊断提示

内部还应记录：

- 错误码
- 页面 URL
- selector / 接口信息
- trace 路径

---

## 10. 诊断产物要求

在以下异常时应强制保留调试产物：

- `captcha_required`
- `risk_control`
- `page_structure_changed`
- `download_timeout`
- `parse_failed`

建议保留：

- screenshot
- html snapshot
- trace
- HAR
- video

---

## 11. 与工单系统的联动

当采集异常需要人工支持时，应支持：

- 一键附带诊断包创建工单
- 自动附带：
  - 错误码
  - 当前状态
  - 任务 ID
  - 日志摘要
  - 截图与 trace 路径

---

## 12. 与协议文档的关系

本状态机文档与 [京东采集命令协议与Sidecar接口规范.md](file:///e:/项目/DataNexus/文档/京东采集命令协议与Sidecar接口规范.md) 的关系：

- 协议文档定义命令名、请求响应结构、进度回传格式
- 本文档定义这些状态和错误在业务流程中的含义与恢复动作

---

## 13. 与前端事件的关系

推荐前端重点监听：

- `collect_progress`
- `collect_error`
- `collect_result`
- `download_progress`
- `trace_ready`

前端状态展示应与本文档状态机保持一致，不自行发明新状态名称。

---

## 14. 状态到动作映射建议

### 14.1 `login_required`

- 提示用户重新登录
- 暂停当前任务
- 支持登录后恢复

### 14.2 `captcha_required`

- 提示用户在浏览器中完成验证
- 保持当前 context 不销毁
- 验证后继续

### 14.3 `risk_control`

- 提示用户当前触发风控
- 保存诊断产物
- 默认不自动重试

### 14.4 `page_structure_changed`

- 记录为高优先级技术问题
- 建议自动生成工单
- 不自动重复重试

### 14.5 `download_timeout`

- 可重试
- 重试失败后保留下载页面快照

---

## 15. 数据模型建议

如果后续入库状态明细，建议至少包含：

- `task_id`
- `request_id`
- `status`
- `error_code`
- `error_message`
- `retry_count`
- `manual_intervention_required`
- `trace_path`
- `snapshot_path`
- `updated_at`

---

## 16. MVP 范围

第一阶段：

- 状态机统一
- 错误分类统一
- 自动重试基础规则
- 登录 / 验证码 / 风控人工接管
- 诊断产物保留

第二阶段：

- 自动恢复策略增强
- 任务恢复与断点续跑
- 工单自动生成
- 智能错误归因

---

## 17. 开发使用说明

涉及以下场景时必须优先阅读本文：

- Playwright 采集任务状态设计
- 错误恢复与重试策略
- 验证码 / 风控 / 登录失效处理
- 前端采集状态展示
- 异常诊断包与工单联动

如与其他历史文档冲突，以 `AGENTS.md`、`文档/京东采集命令协议与Sidecar接口规范.md` 与本文档最新约定为准。
