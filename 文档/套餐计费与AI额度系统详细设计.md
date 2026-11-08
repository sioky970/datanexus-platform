# 数联千机 · 套餐计费与AI额度系统详细设计

> 本文档定义平台围绕 AI 能力使用所需的套餐、配额、计费、账本、预算、成本汇总与超限控制体系。后续涉及 AI 用量扣减、商户套餐、额度管理、费用核算、运营收益分析时，均以本文档为准。

---

## 1. 设计目标

- 为平台的 AI 使用建立清晰的商业化与核算体系。
- 支持用户账、商户账、平台账三本账统一管理。
- 支持套餐额度、按量计费、超额控制、预算提醒与成本汇总。
- 与 AI 模型中转系统、工作流系统深度打通，实现按请求、按节点、按工作流核算成本。

---

## 2. 核心理念

AI 请求在平台中转与工作流执行时，不仅要返回结果，还要完成：

- Token 计量
- 成本估算
- 配额扣减
- 账本落账
- 商户月度统计
- 平台利润统计

---

## 3. 三本账体系

### 3.1 用户账

关注：

- 当前用户用了多少 Token
- 当前用户的当日 / 当月 AI 使用情况
- 个人是否触发额度限制

### 3.2 商户账

关注：

- 商户总 AI 消耗
- 商户按店铺、模块、工作流的成本分布
- 商户当前套餐余额与额度
- 商户月度 AI 成本汇总

### 3.3 平台账

关注：

- 平台总成本
- 模型供应商成本
- 商户收费收入
- 按模块 / 工作流 / 行业的利润率
- 高成本异常预警

---

## 4. 套餐模型设计

### 4.1 套餐维度

套餐应至少包含：

- 基础会员
- 标准会员
- 高级会员
- 企业专属版

### 4.2 套餐能力字段

- 最大可绑定店铺数
- 每月 AI 请求次数
- 每月 AI Token 总额度
- 每日请求上限
- 可用模型范围
- 是否允许行业专属工作流
- 是否允许高成本分析流程
- 工单优先级权益

---

## 5. 额度模型设计

### 5.1 额度类型

- 请求次数额度
- Token 额度
- 成本额度
- 高级工作流额度
- 高级模型额度

### 5.2 额度作用范围

- 用户级
- 商户级
- 店铺级
- 工作流级
- 节点级

### 5.3 额度扣减顺序建议

1. 工作流专项额度
2. 商户套餐额度
3. 附加购买额度包
4. 超额按量计费

---

## 6. 计费策略设计

### 6.1 计费模式

- 套餐内固定额度
- 超额按量付费
- 企业包年包量
- 特殊行业专属定价

### 6.2 核算维度

- 按模型
- 按 Token
- 按工作流
- 按报告类型
- 按行业模板
- 按节点

### 6.3 成本构成

- 模型调用成本
- 工作流执行成本
- 检索成本
- 附加处理成本

---

## 7. 扣减流程

```text
客户端发起 AI 请求
    -> AI模型中转系统统计预估成本
    -> 校验套餐与额度
    -> 工作流执行
    -> 获得实际 Token 与成本
    -> 扣减额度
    -> 写账本
    -> 更新商户统计
    -> 返回客户端
```

---

## 8. 超限控制

### 8.1 超限类型

- 请求数超限
- Token 超限
- 月度预算超限
- 工作流专属额度超限
- 高级模型无权限

### 8.2 超限策略

- 拒绝请求
- 降级低成本模型
- 降级基础工作流
- 进入排队
- 触发购买额度提示

---

## 9. 预算与告警

### 9.1 预算维度

- 商户月预算
- 店铺月预算
- 平台总预算
- 行业模板预算

### 9.2 告警阈值

- 50%
- 80%
- 100%
- 异常突增

### 9.3 告警动作

- 站内通知
- 邮件
- 短信
- 运营后台预警

---

## 10. 对账与汇总

### 10.1 对账维度

- 按用户
- 按商户
- 按店铺
- 按模型
- 按工作流
- 按行业
- 按时间

### 10.2 汇总用途

- 商户月账单
- 平台内部成本核算
- 套餐优化
- 行业利润分析

---

## 11. 与 AI 模型中转系统的关系

AI 模型中转系统负责：

- 实际 Token 采集
- 单次调用成本估算
- 模型维度成本记录

套餐计费系统负责：

- 额度校验
- 额度扣减
- 套餐规则判断
- 账本汇总
- 账单输出

---

## 12. 与工作流系统的关系

工作流系统应提供：

- 工作流总成本
- 节点级成本
- 版本级成本对比
- 行业专属流程成本差异

套餐计费系统应支持：

- 高成本工作流额外额度
- 行业专属工作流单独计费
- 测试环境与正式环境分账

---

## 13. 数据模型设计

### 13.1 `plan_definitions`

- `id`
- `plan_code`
- `plan_name`
- `plan_level`
- `monthly_request_limit`
- `monthly_token_limit`
- `monthly_cost_limit`
- `max_shop_count`
- `allow_advanced_workflow`
- `allow_premium_model`
- `is_active`
- `created_at`

### 13.2 `merchant_plans`

- `id`
- `merchant_id`
- `plan_id`
- `status`
- `started_at`
- `expired_at`
- `auto_renew`
- `created_at`

### 13.3 `ai_quota_accounts`

- `id`
- `scope_type`
- `scope_id`
- `quota_type`
- `total_amount`
- `used_amount`
- `remaining_amount`
- `period_type`
- `period_start`
- `period_end`
- `updated_at`

### 13.4 `ai_quota_transactions`

- `id`
- `scope_type`
- `scope_id`
- `request_id`
- `workflow_run_id`
- `transaction_type`
- `quota_type`
- `amount`
- `before_amount`
- `after_amount`
- `created_at`

### 13.5 `ai_billing_ledger`

- `id`
- `merchant_id`
- `shop_id`
- `user_id`
- `request_id`
- `workflow_run_id`
- `biz_module`
- `model_name`
- `total_tokens`
- `estimated_cost`
- `settlement_cost`
- `billing_status`
- `created_at`

### 13.6 `ai_budget_rules`

- `id`
- `scope_type`
- `scope_id`
- `budget_type`
- `budget_amount`
- `warn_threshold_json`
- `is_active`
- `created_at`

### 13.7 `ai_budget_alerts`

- `id`
- `scope_type`
- `scope_id`
- `budget_rule_id`
- `alert_level`
- `message`
- `status`
- `created_at`

---

## 14. 管理后台能力

后台应具备：

- 套餐管理
- 商户套餐开通 / 变更
- AI 用量统计
- 额度管理
- 额度包发放
- 商户账单查看
- 成本与利润分析
- 预算预警管理

`Agent技术部` 应可查看：

- 工作流节点成本
- 不同工作流版本成本对比
- 行业专属工作流成本结构

运营管理部门应可查看：

- 商户使用排行
- 成本排行
- 利润率排行
- 高消耗异常排行

---

## 15. 接口设计

### 15.1 商家侧

- `GET /api/plans/current`
- `GET /api/ai-quota/me`
- `GET /api/ai-billing/summary`
- `GET /api/ai-billing/details`

### 15.2 管理后台

- `GET /api/admin/plans`
- `POST /api/admin/plans`
- `PATCH /api/admin/plans/:id`
- `GET /api/admin/merchant-plans`
- `POST /api/admin/merchant-plans`
- `GET /api/admin/ai-quotas`
- `POST /api/admin/ai-quotas/adjust`
- `GET /api/admin/ai-billing/statistics`
- `GET /api/admin/ai-budgets`

---

## 16. 与其他系统关系

- `AI模型中转系统`
  - 提供请求级 Token 与成本
- `工作流系统`
  - 提供工作流与节点级成本
- `通知消息系统`
  - 推送额度不足与预算告警
- `认证与账号系统`
  - 控制商户与用户可见账本范围

---

## 17. MVP 范围

第一阶段：

- 套餐定义
- 商户套餐绑定
- Token / 请求数额度
- 请求级落账
- 商户月度汇总
- 超限限制

第二阶段：

- 预算告警
- 额度包购买
- 行业专属定价
- 工作流版本成本对比

---

## 18. 开发使用说明

涉及以下场景时必须优先阅读本文：

- 套餐设计
- AI 额度扣减
- Token 成本核算
- 商户账单开发
- 预算预警与超限控制

如与历史规划文档冲突，以 `AGENTS.md` 与本文档最新约定为准。
