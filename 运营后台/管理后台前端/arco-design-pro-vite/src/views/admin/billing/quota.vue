<template>
  <div class="page">
    <PageHero
      title="额度管理"
      subtitle="Quota Management"
      description="管理 AI 请求/Token/成本额度。额度规则定义各作用域限额，额度账户用于对用户/店铺做加减额度调整，预算规则与告警用于监控成本消耗。"
    />

    <a-card :bordered="false" class="section-card">
      <a-tabs v-model:active-key="activeTab">
        <!-- ==================== 额度规则 ==================== -->
        <a-tab-pane key="rules" title="额度规则">
          <div class="toolbar">
            <a-button type="primary" @click="openRuleEditor()">新增规则</a-button>
          </div>
          <a-table
            :bordered="false"
            :columns="ruleColumns"
            :data="rules"
            :loading="ruleLoading"
            row-key="id"
            :pagination="{ pageSize: 10, showTotal: true }"
          >
            <template #scope="{ record }">
              <div class="main-cell">{{ formatScopeType(record.scopeType) }}</div>
              <div class="sub-cell">{{ record.scopeId || '全部' }}</div>
            </template>
            <template #limits="{ record }">
              <div class="main-cell">{{ record.dailyRequestLimit ?? 0 }} 次/日</div>
              <div class="sub-cell">{{ record.dailyTokenLimit ?? 0 }} Tokens/日</div>
              <div class="sub-cell" v-if="record.monthlyCostLimit">成本 {{ record.monthlyCostLimit }}/月</div>
            </template>
            <template #module="{ record }">
              {{ record.bizModule || '全部模块' }}
            </template>
            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'gray'">
                {{ record.isActive ? '启用' : '停用' }}
              </a-tag>
            </template>
          </a-table>
        </a-tab-pane>

        <!-- ==================== 额度账户调整 ==================== -->
        <a-tab-pane key="adjust" title="额度账户调整">
          <a-row :gutter="16">
            <a-col :span="10">
              <a-card :bordered="false" class="inner-card" title="额度调整">
                <a-form :model="adjustForm" layout="vertical">
                  <a-row :gutter="12">
                    <a-col :span="12">
                      <a-form-item field="scopeType" label="作用域" required>
                        <a-select v-model="adjustForm.scopeType">
                          <a-option value="global">全局</a-option>
                          <a-option value="merchant">用户（商户）</a-option>
                          <a-option value="user">用户</a-option>
                          <a-option value="shop">店铺</a-option>
                        </a-select>
                      </a-form-item>
                    </a-col>
                    <a-col :span="12">
                      <a-form-item field="scopeId" label="作用域 ID" required>
                        <a-input v-model="adjustForm.scopeId" placeholder="对应主体 ID，全局可留空" />
                      </a-form-item>
                    </a-col>
                  </a-row>
                  <a-row :gutter="12">
                    <a-col :span="12">
                      <a-form-item field="quotaType" label="额度类型" required>
                        <a-select v-model="adjustForm.quotaType">
                          <a-option value="daily_request">每日请求数</a-option>
                          <a-option value="daily_token">每日 Tokens</a-option>
                          <a-option value="monthly_cost">月度成本</a-option>
                        </a-select>
                      </a-form-item>
                    </a-col>
                    <a-col :span="12">
                      <a-form-item field="transactionType" label="调整方式" required>
                        <a-select v-model="adjustForm.transactionType">
                          <a-option value="grant">增加</a-option>
                          <a-option value="deduct">扣减</a-option>
                          <a-option value="rollback">回滚</a-option>
                          <a-option value="reset">重置</a-option>
                        </a-select>
                      </a-form-item>
                    </a-col>
                  </a-row>
                  <a-form-item field="amount" label="调整金额" required>
                    <a-input-number
                      v-model="adjustForm.amount"
                      :min="0"
                      placeholder="正数；重置时可不填"
                      style="width: 100%"
                    />
                  </a-form-item>
                  <a-row :gutter="12">
                    <a-col :span="12">
                      <a-form-item field="periodType" label="周期类型" required>
                        <a-select v-model="adjustForm.periodType">
                          <a-option value="daily">按日</a-option>
                          <a-option value="monthly">按月</a-option>
                          <a-option value="yearly">按年</a-option>
                          <a-option value="custom">自定义</a-option>
                        </a-select>
                      </a-form-item>
                    </a-col>
                    <a-col :span="12" v-if="adjustForm.periodType === 'custom'">
                      <a-form-item label="周期范围">
                        <a-space>
                          <a-date-picker v-model="adjustForm.periodStart" />
                          <a-date-picker v-model="adjustForm.periodEnd" />
                        </a-space>
                      </a-form-item>
                    </a-col>
                  </a-row>
                </a-form>
                <div class="action-row">
                  <a-button type="primary" :loading="adjusting" @click="submitAdjust">
                    执行调整
                  </a-button>
                </div>
              </a-card>
            </a-col>
            <a-col :span="14">
              <a-card :bordered="false" class="inner-card" title="账户余额">
                <div v-if="account" class="account-box">
                  <div class="account-main">
                    <div class="account-label">剩余额度</div>
                    <div class="account-value">{{ account.remainingAmount ?? '-' }}</div>
                    <div class="account-hint">
                      总 {{ account.totalAmount ?? '-' }} · 已用 {{ account.usedAmount ?? '-' }}
                    </div>
                  </div>
                  <a-descriptions :column="1" bordered size="small" class="account-desc">
                    <a-descriptions-item label="作用域">
                      {{ formatScopeType(account.scopeType) }}（{{ account.scopeId || '全部' }}）
                    </a-descriptions-item>
                    <a-descriptions-item label="额度类型">
                      {{ formatQuotaType(account.quotaType) }}
                    </a-descriptions-item>
                    <a-descriptions-item label="周期">
                      {{ formatPeriodType(account.periodType) }}
                      <span v-if="account.periodStart">（{{ account.periodStart }} ~ {{ account.periodEnd }}）</span>
                    </a-descriptions-item>
                    <a-descriptions-item label="更新时间">
                      {{ formatDateText(account.updatedAt) }}
                    </a-descriptions-item>
                  </a-descriptions>
                </div>
                <a-empty v-else description="执行一次调整后展示账户余额" />
              </a-card>
            </a-col>
          </a-row>
        </a-tab-pane>

        <!-- ==================== 预算与告警 ==================== -->
        <a-tab-pane key="budget" title="预算与告警">
          <div class="toolbar">
            <a-button type="primary" @click="openBudgetEditor()">新增预算规则</a-button>
            <a-button @click="loadBudgets">刷新</a-button>
          </div>
          <a-table
            :bordered="false"
            :columns="budgetColumns"
            :data="budgets"
            :loading="budgetLoading"
            row-key="id"
            :pagination="{ pageSize: 10, showTotal: true }"
          >
            <template #scope="{ record }">
              <div class="main-cell">{{ formatScopeType(record.scopeType) }}</div>
              <div class="sub-cell">{{ record.scopeId || '全部' }}</div>
            </template>
            <template #amount="{ record }">
              <div class="main-cell">{{ record.budgetAmount || '-' }}</div>
              <div class="sub-cell">{{ record.budgetType || '月度预算' }}</div>
            </template>
            <template #usage="{ record }">
              <a-space direction="vertical" fill :size="4">
                <a-progress
                  :percent="Math.min(record.usagePercent ?? 0, 100)"
                  :status="record.alertLevel === 'critical' ? 'danger' : record.alertLevel === 'warning' ? 'warning' : 'normal'"
                />
                <div class="sub-cell">
                  已用 {{ record.currentSpent ?? '0' }}（{{ (record.usagePercent ?? 0).toFixed(1) }}%）
                </div>
              </a-space>
            </template>
            <template #thresholds="{ record }">
              <a-space size="small" wrap>
                <a-tag v-for="t in record.warnThresholds || []" :key="t" :color="t >= 100 ? 'red' : t >= 80 ? 'orange' : 'arcoblue'">
                  {{ t }}%
                </a-tag>
              </a-space>
            </template>
            <template #level="{ record }">
              <a-tag :color="getAlertColor(record.alertLevel)">
                {{ formatAlertLevel(record.alertLevel) }}
              </a-tag>
            </template>
            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'gray'">
                {{ record.isActive ? '启用' : '停用' }}
              </a-tag>
            </template>
            <template #action="{ record }">
              <a-button type="text" size="small" @click="openBudgetEditor(record)">
                编辑
              </a-button>
            </template>
          </a-table>

          <a-card :bordered="false" class="inner-card" title="告警记录">
            <a-table
              :bordered="false"
              :columns="alertColumns"
              :data="alerts"
              :loading="alertLoading"
              row-key="id"
              :pagination="{ pageSize: 8, showTotal: true }"
            >
              <template #scope="{ record }">
                <div class="main-cell">{{ formatScopeType(record.scopeType) }}</div>
                <div class="sub-cell">{{ record.scopeId || '全部' }}</div>
              </template>
              <template #level="{ record }">
                <a-tag :color="getAlertColor(record.alertLevel)">
                  {{ formatAlertLevel(record.alertLevel) }}
                </a-tag>
              </template>
              <template #message="{ record }">
                {{ record.message || '-' }}
              </template>
              <template #status="{ record }">
                <a-tag :color="record.status === 'unread' ? 'arcoblue' : 'gray'">
                  {{ record.status === 'unread' ? '未读' : '已处理' }}
                </a-tag>
              </template>
              <template #created="{ record }">
                {{ formatDateText(record.createdAt) }}
              </template>
            </a-table>
          </a-card>
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <!-- ==================== 额度规则编辑弹窗 ==================== -->
    <a-modal
      v-model:visible="ruleModalVisible"
      title="新增额度规则"
      :footer="false"
      width="560px"
    >
      <a-form :model="ruleForm" layout="vertical">
        <a-row :gutter="12">
          <a-col :span="12">
            <a-form-item field="scopeType" label="作用域" required>
              <a-select v-model="ruleForm.scopeType">
                <a-option value="global">全局</a-option>
                <a-option value="merchant">用户（商户）</a-option>
                <a-option value="user">用户</a-option>
                <a-option value="shop">店铺</a-option>
              </a-select>
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="scopeId" label="作用域 ID">
              <a-input v-model="ruleForm.scopeId" placeholder="全局可留空" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="bizModule" label="业务模块">
          <a-input v-model="ruleForm.bizModule" placeholder="留空表示全部模块" />
        </a-form-item>
        <a-row :gutter="12">
          <a-col :span="12">
            <a-form-item field="dailyRequestLimit" label="每日请求上限">
              <a-input-number v-model="ruleForm.dailyRequestLimit" :min="0" style="width: 100%" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="dailyTokenLimit" label="每日 Token 上限">
              <a-input-number v-model="ruleForm.dailyTokenLimit" :min="0" style="width: 100%" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="monthlyCostLimit" label="月度成本上限">
          <a-input v-model="ruleForm.monthlyCostLimit" placeholder="如 100" />
        </a-form-item>
        <a-form-item label="启用状态">
          <a-switch v-model="ruleForm.isActive" />
        </a-form-item>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="ruleModalVisible = false">取消</a-button>
          <a-button type="primary" :loading="ruleSaving" @click="saveRule">保存</a-button>
        </a-space>
      </div>
    </a-modal>

    <!-- ==================== 预算规则编辑弹窗 ==================== -->
    <a-modal
      v-model:visible="budgetModalVisible"
      :title="budgetForm.id ? '编辑预算规则' : '新增预算规则'"
      :footer="false"
      width="560px"
    >
      <a-form :model="budgetForm" layout="vertical">
        <a-row :gutter="12">
          <a-col :span="12">
            <a-form-item field="scopeType" label="作用域" required>
              <a-select v-model="budgetForm.scopeType">
                <a-option value="global">全局</a-option>
                <a-option value="merchant">用户（商户）</a-option>
                <a-option value="user">用户</a-option>
                <a-option value="shop">店铺</a-option>
              </a-select>
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="scopeId" label="作用域 ID">
              <a-input v-model="budgetForm.scopeId" placeholder="全局可留空" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-row :gutter="12">
          <a-col :span="12">
            <a-form-item field="budgetType" label="预算类型">
              <a-select v-model="budgetForm.budgetType">
                <a-option value="monthly_cost">月度成本预算</a-option>
                <a-option value="daily_request">每日请求预算</a-option>
                <a-option value="daily_token">每日 Token 预算</a-option>
              </a-select>
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="budgetAmount" label="预算金额" required>
              <a-input-number v-model="budgetForm.budgetAmount" :min="0" style="width: 100%" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="warnThresholdsText" label="告警阈值（逗号分隔，百分比）">
          <a-input v-model="budgetForm.warnThresholdsText" placeholder="如 50, 80, 100" />
        </a-form-item>
        <a-form-item label="启用状态">
          <a-switch v-model="budgetForm.isActive" />
        </a-form-item>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="budgetModalVisible = false">取消</a-button>
          <a-button type="primary" :loading="budgetSaving" @click="saveBudget">保存</a-button>
        </a-space>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type {
    AIBudgetAlertItem,
    AIBudgetRuleItem,
    AIQuotaRuleItem,
  } from '@/api/admin';
  import {
    adjustAdminAIQuota,
    createAdminAIBudget,
    createAdminAIQuotaRule,
    getAdminAIBudgetAlerts,
    getAdminAIBudgets,
    getAdminAIQuotaRules,
    updateAdminAIBudget,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const activeTab = ref('rules');

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  };

  const formatScopeType = (value?: string) => {
    if (value === 'global') return '全局';
    if (value === 'merchant') return '用户（商户）';
    if (value === 'user') return '用户';
    if (value === 'shop') return '店铺';
    return value || '-';
  };

  const formatQuotaType = (value?: string) => {
    if (value === 'daily_request') return '每日请求数';
    if (value === 'daily_token') return '每日 Tokens';
    if (value === 'monthly_cost') return '月度成本';
    return value || '-';
  };

  const formatPeriodType = (value?: string) => {
    if (value === 'daily') return '按日';
    if (value === 'monthly') return '按月';
    if (value === 'yearly') return '按年';
    if (value === 'custom') return '自定义';
    return value || '-';
  };

  const formatAlertLevel = (value?: string) => {
    if (value === 'critical') return '严重';
    if (value === 'warning') return '预警';
    if (value === 'notice') return '提示';
    return value === 'none' ? '正常' : value || '-';
  };

  const getAlertColor = (value?: string) => {
    if (value === 'critical') return 'red';
    if (value === 'warning') return 'orange';
    if (value === 'notice') return 'arcoblue';
    return 'gray';
  };

  // ---------------- 额度规则 ----------------
  const ruleLoading = ref(false);
  const ruleSaving = ref(false);
  const rules = ref<AIQuotaRuleItem[]>([]);
  const ruleModalVisible = ref(false);

  const ruleForm = reactive({
    scopeType: 'global',
    scopeId: '',
    bizModule: '',
    dailyRequestLimit: 0,
    dailyTokenLimit: 0,
    monthlyCostLimit: '',
    isActive: true,
  });

  const ruleColumns = [
    { title: '作用域', slotName: 'scope', width: 200 },
    { title: '每日限额', slotName: 'limits' },
    { title: '业务模块', slotName: 'module', width: 150 },
    { title: '状态', slotName: 'status', width: 90 },
  ];

  const loadRules = async () => {
    ruleLoading.value = true;
    try {
      const { data } = await getAdminAIQuotaRules();
      rules.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '额度规则加载失败');
    } finally {
      ruleLoading.value = false;
    }
  };

  const openRuleEditor = () => {
    Object.assign(ruleForm, {
      scopeType: 'global',
      scopeId: '',
      bizModule: '',
      dailyRequestLimit: 0,
      dailyTokenLimit: 0,
      monthlyCostLimit: '',
      isActive: true,
    });
    ruleModalVisible.value = true;
  };

  const saveRule = async () => {
    ruleSaving.value = true;
    try {
      await createAdminAIQuotaRule({
        scopeType: ruleForm.scopeType,
        scopeId: ruleForm.scopeId.trim(),
        bizModule: ruleForm.bizModule.trim(),
        dailyRequestLimit: Number(ruleForm.dailyRequestLimit) || 0,
        dailyTokenLimit: Number(ruleForm.dailyTokenLimit) || 0,
        monthlyCostLimit: ruleForm.monthlyCostLimit.trim(),
        isActive: ruleForm.isActive,
      });
      Message.success('额度规则已创建');
      ruleModalVisible.value = false;
      await loadRules();
    } catch (error) {
      Message.error((error as Error).message || '创建额度规则失败');
    } finally {
      ruleSaving.value = false;
    }
  };

  // ---------------- 额度账户调整 ----------------
  const adjusting = ref(false);
  const account = ref<any>(null);

  const adjustForm = reactive({
    scopeType: 'merchant',
    scopeId: '',
    quotaType: 'daily_request',
    transactionType: 'grant',
    amount: 0,
    periodType: 'monthly',
    periodStart: '',
    periodEnd: '',
  });

  const submitAdjust = async () => {
    if (adjustForm.scopeType !== 'global' && !adjustForm.scopeId.trim()) {
      Message.warning('请填写作用域 ID');
      return;
    }
    if (
      adjustForm.transactionType !== 'reset' &&
      (Number(adjustForm.amount) || 0) <= 0
    ) {
      Message.warning('请填写大于 0 的调整金额');
      return;
    }
    adjusting.value = true;
    try {
      const { data } = await adjustAdminAIQuota({
        scopeType: adjustForm.scopeType,
        scopeId: adjustForm.scopeId.trim(),
        quotaType: adjustForm.quotaType,
        transactionType: adjustForm.transactionType,
        amount: adjustForm.transactionType === 'reset' ? '' : String(adjustForm.amount),
        periodType: adjustForm.periodType,
        periodStart: adjustForm.periodStart || undefined,
        periodEnd: adjustForm.periodEnd || undefined,
      });
      account.value = data.account || null;
      Message.success('额度调整成功');
    } catch (error) {
      Message.error((error as Error).message || '额度调整失败');
    } finally {
      adjusting.value = false;
    }
  };

  // ---------------- 预算与告警 ----------------
  const budgetLoading = ref(false);
  const budgetSaving = ref(false);
  const budgets = ref<AIBudgetRuleItem[]>([]);
  const budgetModalVisible = ref(false);

  const budgetForm = reactive({
    id: '',
    scopeType: 'global',
    scopeId: '',
    budgetType: 'monthly_cost',
    budgetAmount: 0,
    warnThresholdsText: '50, 80, 100',
    isActive: true,
  });

  const budgetColumns = [
    { title: '作用域', slotName: 'scope', width: 200 },
    { title: '预算', slotName: 'amount', width: 160 },
    { title: '消耗进度', slotName: 'usage' },
    { title: '告警阈值', slotName: 'thresholds', width: 200 },
    { title: '当前级别', slotName: 'level', width: 100 },
    { title: '状态', slotName: 'status', width: 90 },
    { title: '操作', slotName: 'action', width: 80 },
  ];

  const loadBudgets = async () => {
    budgetLoading.value = true;
    try {
      const { data } = await getAdminAIBudgets();
      budgets.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '预算规则加载失败');
    } finally {
      budgetLoading.value = false;
    }
  };

  const openBudgetEditor = (record?: AIBudgetRuleItem) => {
    if (record) {
      Object.assign(budgetForm, {
        id: record.id,
        scopeType: record.scopeType,
        scopeId: record.scopeId || '',
        budgetType: record.budgetType || 'monthly_cost',
        budgetAmount: Number(record.budgetAmount) || 0,
        warnThresholdsText: (record.warnThresholds || [50, 80, 100]).join(', '),
        isActive: record.isActive,
      });
    } else {
      Object.assign(budgetForm, {
        id: '',
        scopeType: 'global',
        scopeId: '',
        budgetType: 'monthly_cost',
        budgetAmount: 0,
        warnThresholdsText: '50, 80, 100',
        isActive: true,
      });
    }
    budgetModalVisible.value = true;
  };

  const saveBudget = async () => {
    if (Number(budgetForm.budgetAmount) <= 0) {
      Message.warning('请填写大于 0 的预算金额');
      return;
    }
    const thresholds = (budgetForm.warnThresholdsText || '')
      .split(/[,，\s]+/)
      .map((s) => Number(s.trim()))
      .filter((n) => !Number.isNaN(n) && n > 0);
    budgetSaving.value = true;
    try {
      const payload = {
        scopeType: budgetForm.scopeType,
        scopeId: budgetForm.scopeId.trim(),
        budgetType: budgetForm.budgetType,
        budgetAmount: String(budgetForm.budgetAmount),
        warnThresholds: thresholds,
        isActive: budgetForm.isActive,
      };
      if (budgetForm.id) {
        await updateAdminAIBudget(budgetForm.id, payload);
        Message.success('预算规则已更新');
      } else {
        await createAdminAIBudget(payload);
        Message.success('预算规则已创建');
      }
      budgetModalVisible.value = false;
      await loadBudgets();
      await loadAlerts();
    } catch (error) {
      Message.error((error as Error).message || '保存预算规则失败');
    } finally {
      budgetSaving.value = false;
    }
  };

  // ---------------- 告警记录 ----------------
  const alertLoading = ref(false);
  const alerts = ref<AIBudgetAlertItem[]>([]);

  const alertColumns = [
    { title: '作用域', slotName: 'scope', width: 180 },
    { title: '级别', slotName: 'level', width: 100 },
    { title: '消息', slotName: 'message' },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '时间', slotName: 'created', width: 160 },
  ];

  const loadAlerts = async () => {
    alertLoading.value = true;
    try {
      const { data } = await getAdminAIBudgetAlerts();
      alerts.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '告警记录加载失败');
    } finally {
      alertLoading.value = false;
    }
  };

  onMounted(() => {
    loadRules();
    loadBudgets();
    loadAlerts();
  });
</script>

<style scoped lang="less">
  .page {
    padding: 16px;
    background: var(--color-fill-2);
  }

  .section-card {
    margin-top: 16px;
    border-radius: 12px;
  }

  .inner-card {
    border-radius: 12px;
    margin-top: 8px;
  }

  .toolbar {
    margin-bottom: 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }

  .main-cell {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .account-box {
    padding: 8px 0;
  }

  .account-main {
    margin-bottom: 16px;
    padding: 16px;
    border-radius: 12px;
    background: linear-gradient(135deg, rgba(22, 119, 255, 0.1), rgba(22, 119, 255, 0.03));
  }

  .account-label {
    color: var(--color-text-3);
    font-size: 13px;
  }

  .account-value {
    margin-top: 8px;
    font-size: 30px;
    font-weight: 700;
    color: rgb(var(--arcoblue-6));
  }

  .account-hint {
    margin-top: 6px;
    color: var(--color-text-2);
    font-size: 12px;
  }

  .action-row {
    margin-top: 8px;
    display: flex;
    justify-content: flex-end;
  }
</style>
