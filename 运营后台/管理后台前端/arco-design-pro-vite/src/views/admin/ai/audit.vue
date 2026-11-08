<template>
  <div class="page">
    <PageHero
      title="调用审计"
      subtitle="AI Audit"
      description="统一查看最近 AI 调用记录、风险策略、模型提供方运行态、预算预警和策略变更记录。"
      primary-action="刷新审计"
      :actions="heroActions"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="最近调用记录">
      <a-table
        :bordered="false"
        :columns="requestColumns"
        :data="requestRows"
        :pagination="false"
        row-key="requestId"
        :loading="requestLoading"
      >
        <template #request="{ record }">
          <div class="main-cell">{{ record.requestId }}</div>
          <div class="sub-cell">
            {{ record.bizModule || '-' }} / {{ record.bizId || '-' }}
          </div>
        </template>
        <template #model="{ record }">
          <div class="main-cell">{{ record.modelName || '-' }}</div>
          <div class="sub-cell">{{ record.modelPreset || '-' }}</div>
        </template>
        <template #status="{ record }">
          <a-tag :color="getStatusColor(record.status)">
            {{ formatStatus(record.status) }}
          </a-tag>
        </template>
        <template #cost="{ record }">
          <div class="main-cell">{{ record.totalTokens || 0 }} Tokens</div>
          <div class="sub-cell">预估 {{ record.estimatedCost || '0' }}</div>
        </template>
        <template #created="{ record }">
          {{ formatDateText(record.createdAt) }}
        </template>
        <template #empty>
          <a-empty description="暂无调用记录" />
        </template>
      </a-table>
      <div class="action-row">
        <a-button type="text" @click="router.push({ name: 'AiRequestLog' })">
          查看全部请求
        </a-button>
      </div>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="14">
        <a-card :bordered="false" class="section-card" title="风险策略">
          <a-alert v-if="!canManageRiskPolicy" class="section-note" type="info">
            当前账号只有查看权限，不能直接修改风控策略。
          </a-alert>
          <a-form :model="policyForm" layout="vertical">
            <a-grid :cols="2" :col-gap="16">
              <a-grid-item>
                <a-form-item field="policyName" label="策略名称">
                  <a-input
                    v-model="policyForm.policyName"
                    :disabled="!canManageRiskPolicy"
                    placeholder="请输入策略名称"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="policyCode" label="策略编码">
                  <a-input
                    v-model="policyForm.policyCode"
                    :disabled="!canManageRiskPolicy"
                    placeholder="请输入策略编码"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="tokenSoftLimit" label="Token 软阈值">
                  <a-input-number
                    v-model="policyForm.tokenSoftLimit"
                    :disabled="!canManageRiskPolicy"
                    :min="0"
                    :step="1000"
                    style="width: 100%"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="tokenCriticalLimit" label="Token 硬阈值">
                  <a-input-number
                    v-model="policyForm.tokenCriticalLimit"
                    :disabled="!canManageRiskPolicy"
                    :min="0"
                    :step="1000"
                    style="width: 100%"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="monthlyCostSoftLimit" label="月成本软阈值">
                  <a-input
                    v-model="policyForm.monthlyCostSoftLimit"
                    :disabled="!canManageRiskPolicy"
                    placeholder="例如 500.00"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item
                  field="monthlyCostCriticalLimit"
                  label="月成本硬阈值"
                >
                  <a-input
                    v-model="policyForm.monthlyCostCriticalLimit"
                    :disabled="!canManageRiskPolicy"
                    placeholder="例如 1000.00"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="riskDelayMs" label="高风险延迟阈值">
                  <a-input-number
                    v-model="policyForm.riskDelayMs"
                    :disabled="!canManageRiskPolicy"
                    :min="0"
                    :step="100"
                    style="width: 100%"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item>
                <a-form-item field="lowCostModelName" label="低成本兜底模型">
                  <a-select
                    v-model="policyForm.lowCostModelName"
                    :disabled="!canManageRiskPolicy"
                    allow-search
                    allow-clear
                  >
                    <a-option
                      v-for="item in availableModels"
                      :key="item.modelName"
                      :value="item.modelName"
                    >
                      {{ item.displayName }} / {{ item.providerCode }}
                    </a-option>
                  </a-select>
                </a-form-item>
              </a-grid-item>
            </a-grid>
            <a-form-item field="isActive" label="启用状态">
              <a-switch
                v-model="policyForm.isActive"
                :disabled="!canManageRiskPolicy"
              />
            </a-form-item>
          </a-form>
          <div v-if="canManageRiskPolicy" class="action-row">
            <a-space>
              <a-button @click="resetPolicyForm">重置表单</a-button>
              <a-button type="primary" :loading="saving" @click="savePolicy">
                保存策略
              </a-button>
            </a-space>
          </div>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="策略变更预览"
        >
          <a-space direction="vertical" fill :size="12">
            <a-empty
              v-if="!historyPreview.length"
              description="暂无策略变更记录"
            />
            <div
              v-for="item in historyPreview"
              :key="item.id"
              class="history-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.summary }}</span>
                <span class="record-meta">{{
                  formatDateText(item.createdAt)
                }}</span>
              </div>
              <div class="record-body">
                {{ item.actorUsername || item.actorUserId }} / {{ item.action }}
              </div>
              <div v-if="item.changes?.length" class="change-list">
                <div
                  v-for="change in item.changes"
                  :key="`${item.id}-${change.field}`"
                  class="change-item"
                >
                  {{ change.label }}：{{ change.before || '-' }} ->
                  {{ change.after || '-' }}
                </div>
              </div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="10">
        <a-card :bordered="false" class="section-card" title="当前决策">
          <a-alert :type="decisionAlertType" show-icon>
            <template #title>{{ decisionTitle }}</template>
            {{ decisionMessage }}
          </a-alert>
          <div class="stats-inline">
            <div class="inline-item">
              <div class="inline-label">今日请求</div>
              <div class="inline-value">{{
                usageSnapshot.todayRequestCount || 0
              }}</div>
            </div>
            <div class="inline-item">
              <div class="inline-label">今日 Tokens</div>
              <div class="inline-value">{{
                usageSnapshot.todayTokens || 0
              }}</div>
            </div>
            <div class="inline-item">
              <div class="inline-label">本月成本</div>
              <div class="inline-value">{{
                usageSnapshot.monthlyCost || '0'
              }}</div>
            </div>
          </div>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="提供方运行态"
        >
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in runtimeRows"
              :key="item.providerCode"
              class="history-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.providerCode }}</span>
                <a-tag :color="item.ready ? 'green' : 'red'">
                  {{ item.ready ? '就绪' : '异常' }}
                </a-tag>
              </div>
              <div class="record-body">
                {{ item.message || '运行正常' }}，模型
                {{ item.activeModelCount }} 个
              </div>
              <div class="record-body">
                API Key {{ item.apiKeyConfigured ? '已配置' : '未配置' }} / Base
                URL
                {{ item.baseUrl || '-' }}
              </div>
            </div>
          </a-space>
        </a-card>

        <a-card
          v-if="canViewBudget"
          :bordered="false"
          class="section-card section-gap"
          title="预算预警"
        >
          <a-space direction="vertical" fill :size="12">
            <a-empty v-if="!budgetAlerts.length" description="暂无预算预警" />
            <div
              v-for="item in budgetAlerts"
              :key="item.id"
              class="history-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.scopeId || '-' }}</span>
                <a-tag :color="getAlertColor(item.alertLevel)">{{
                  item.alertLevel
                }}</a-tag>
              </div>
              <div class="record-body">{{ item.message }}</div>
              <div class="record-meta">{{
                formatDateText(item.createdAt)
              }}</div>
            </div>
          </a-space>
        </a-card>
        <a-card
          v-else
          :bordered="false"
          class="section-card section-gap"
          title="预算预警"
        >
          <a-empty description="当前账号无预算预警查看权限" />
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    AIBudgetAlertItem,
    AdminAIRequestListItem,
    AIRiskPolicyAvailableModelItem,
    AIRiskPolicyHistoryItem,
    AIRiskPolicyItem,
    AIUsageRiskDecision,
    MetricItem,
    AIProviderRuntimeStatusItem,
  } from '@/api/admin';
  import {
    getAdminAIBudgetAlerts,
    getAdminAIRequestList,
    getAdminAIProviderRuntime,
    getAdminAIRiskPolicy,
    updateAdminAIRiskPolicy,
  } from '@/api/admin';
  import { useUserStore } from '@/store';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  type AlertType = 'info' | 'warning' | 'error' | 'success';

  const router = useRouter();
  const userStore = useUserStore();
  const loading = ref(false);
  const saving = ref(false);
  const requestLoading = ref(false);
  const requestRows = ref<AdminAIRequestListItem[]>([]);
  const availableModels = ref<AIRiskPolicyAvailableModelItem[]>([]);
  const historyPreview = ref<AIRiskPolicyHistoryItem[]>([]);
  const runtimeRows = ref<AIProviderRuntimeStatusItem[]>([]);
  const budgetAlerts = ref<AIBudgetAlertItem[]>([]);
  const currentDecision = ref<AIUsageRiskDecision>({});
  const usageSnapshot = reactive({
    todayRequestCount: 0,
    todayTokens: 0,
    todayCost: '0',
    monthlyRequestCount: 0,
    monthlyTokens: 0,
    monthlyCost: '0',
  });

  const policyForm = reactive<AIRiskPolicyItem>({
    id: '',
    policyCode: '',
    policyName: '',
    tokenSoftLimit: 0,
    tokenCriticalLimit: 0,
    monthlyCostSoftLimit: '0',
    monthlyCostCriticalLimit: '0',
    riskDelayMs: 0,
    lowCostModelName: '',
    isActive: true,
    source: '',
    createdAt: '',
    updatedAt: '',
  });

  const roleValue = computed(() => String(userStore.role || ''));
  const canViewBudget = computed(
    () => roleValue.value === 'super_admin' || roleValue.value === 'finance'
  );
  const canManageRiskPolicy = computed(
    () => roleValue.value === 'super_admin' || roleValue.value === 'finance'
  );
  const heroActions = computed(() => {
    const actions = ['刷新审计', '查看全部请求'];
    if (canManageRiskPolicy.value) {
      actions.splice(1, 0, '保存策略');
    }
    return actions;
  });
  const requestColumns = [
    { title: '请求', slotName: 'request' },
    { title: '模型 / 预设', slotName: 'model', width: 180 },
    { title: '状态', slotName: 'status', width: 110 },
    { title: '用量 / 成本', slotName: 'cost', width: 150 },
    { title: '发起时间', slotName: 'created', width: 160 },
  ];
  const budgetMetricHint = computed(() => {
    if (!canViewBudget.value) {
      return '当前账号无预算权限';
    }
    if (budgetAlerts.value.length > 0) {
      return '存在预算风险需关注';
    }
    return '当前暂无预算预警';
  });

  const metrics = computed<MetricItem[]>(() => [
    {
      label: '最近请求数',
      value: String(requestRows.value.length),
      hint:
        requestRows.value.length > 0
          ? '已接入真实调用记录'
          : '当前暂无调用记录',
    },
    {
      label: '预算预警',
      value: canViewBudget.value ? String(budgetAlerts.value.length) : '-',
      hint: budgetMetricHint.value,
    },
    {
      label: 'Token 软阈值',
      value: String(policyForm.tokenSoftLimit || 0),
      hint: `硬阈值 ${policyForm.tokenCriticalLimit || 0}`,
    },
    {
      label: '提供方总数',
      value: String(runtimeRows.value.length),
      hint: `当前就绪 ${
        runtimeRows.value.filter((item) => item.ready).length
      } 个`,
    },
  ]);

  const decisionAlertType = computed<AlertType>(() => {
    const { level } = currentDecision.value;
    if (level === 'critical' || level === 'high') return 'error';
    if (level === 'warning' || level === 'medium') return 'warning';
    if (level === 'low') return 'info';
    return 'success';
  });

  const decisionTitle = computed(() => {
    const { level } = currentDecision.value;
    return level ? `当前决策等级：${level}` : '当前未触发风险决策';
  });

  const decisionMessage = computed(
    () => currentDecision.value.message || '当前调用量和成本未触发风险决策。'
  );

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  };

  const getAlertColor = (level?: string) => {
    if (level === 'critical') return 'red';
    if (level === 'warning') return 'orange';
    if (level === 'notice') return 'gold';
    return 'gray';
  };

  const formatStatus = (status?: string) => {
    if (status === 'success') return '成功';
    if (status === 'failed') return '失败';
    if (status === 'processing') return '处理中';
    if (status === 'queued') return '排队中';
    return status || '-';
  };

  const getStatusColor = (status?: string) => {
    if (status === 'success') return 'green';
    if (status === 'failed') return 'red';
    if (status === 'processing') return 'arcoblue';
    if (status === 'queued') return 'orange';
    return 'gray';
  };

  const fillPolicyForm = (value: AIRiskPolicyItem) => {
    policyForm.id = value.id;
    policyForm.policyCode = value.policyCode;
    policyForm.policyName = value.policyName;
    policyForm.tokenSoftLimit = value.tokenSoftLimit;
    policyForm.tokenCriticalLimit = value.tokenCriticalLimit;
    policyForm.monthlyCostSoftLimit = value.monthlyCostSoftLimit;
    policyForm.monthlyCostCriticalLimit = value.monthlyCostCriticalLimit;
    policyForm.riskDelayMs = value.riskDelayMs;
    policyForm.lowCostModelName = value.lowCostModelName;
    policyForm.isActive = value.isActive;
    policyForm.source = value.source;
    policyForm.createdAt = value.createdAt;
    policyForm.updatedAt = value.updatedAt;
  };

  const loadRecentRequests = async () => {
    requestLoading.value = true;
    try {
      const { data } = await getAdminAIRequestList();
      requestRows.value = (data.rows || []).slice(0, 6);
    } catch (error) {
      requestRows.value = [];
      Message.error((error as Error).message || '最近调用记录加载失败');
    } finally {
      requestLoading.value = false;
    }
  };

  const loadAuditData = async () => {
    loading.value = true;
    try {
      const tasks = [
        getAdminAIRiskPolicy(),
        getAdminAIProviderRuntime(),
        canViewBudget.value
          ? getAdminAIBudgetAlerts()
          : Promise.resolve({ data: { rows: [] as AIBudgetAlertItem[] } }),
      ] as const;
      const [policyResult, runtimeResult, alertResult] =
        await Promise.allSettled(tasks);

      let hasError = false;

      if (policyResult.status === 'fulfilled') {
        fillPolicyForm(policyResult.value.data.policy);
        availableModels.value = policyResult.value.data.availableModels || [];
        historyPreview.value = policyResult.value.data.historyPreview || [];
        currentDecision.value = policyResult.value.data.currentDecision || {};
        usageSnapshot.todayRequestCount =
          policyResult.value.data.usageSnapshot.todayRequestCount || 0;
        usageSnapshot.todayTokens =
          policyResult.value.data.usageSnapshot.todayTokens || 0;
        usageSnapshot.todayCost =
          policyResult.value.data.usageSnapshot.todayCost || '0';
        usageSnapshot.monthlyRequestCount =
          policyResult.value.data.usageSnapshot.monthlyRequestCount || 0;
        usageSnapshot.monthlyTokens =
          policyResult.value.data.usageSnapshot.monthlyTokens || 0;
        usageSnapshot.monthlyCost =
          policyResult.value.data.usageSnapshot.monthlyCost || '0';
      } else {
        hasError = true;
      }

      if (runtimeResult.status === 'fulfilled') {
        runtimeRows.value = runtimeResult.value.data.rows || [];
      } else {
        runtimeRows.value = [];
        hasError = true;
      }

      if (alertResult.status === 'fulfilled') {
        budgetAlerts.value = alertResult.value.data.rows || [];
      } else {
        budgetAlerts.value = [];
        hasError = true;
      }

      if (hasError) {
        Message.warning('调用审计部分数据加载失败，已展示当前可用内容');
      }
    } catch {
      Message.error('调用审计加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetPolicyForm = async () => {
    await loadAuditData();
  };

  const savePolicy = async () => {
    if (!canManageRiskPolicy.value) {
      Message.warning('当前账号没有修改风控策略的权限');
      return;
    }
    if (!policyForm.policyName.trim()) {
      Message.warning('请填写策略名称');
      return;
    }
    if (!policyForm.policyCode.trim()) {
      Message.warning('请填写策略编码');
      return;
    }
    saving.value = true;
    try {
      await updateAdminAIRiskPolicy({
        ...policyForm,
        policyName: policyForm.policyName.trim(),
        policyCode: policyForm.policyCode.trim(),
        monthlyCostSoftLimit: policyForm.monthlyCostSoftLimit.trim(),
        monthlyCostCriticalLimit: policyForm.monthlyCostCriticalLimit.trim(),
      });
      Message.success('风险策略已更新');
      await loadAuditData();
    } catch (error) {
      Message.error((error as Error).message || '风险策略更新失败');
    } finally {
      saving.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新审计') {
      loadRecentRequests();
      loadAuditData();
      return;
    }
    if (action === '保存策略') {
      savePolicy();
      return;
    }
    if (action === '查看全部请求') {
      router.push({ name: 'AiRequestLog' });
    }
  };

  onMounted(() => {
    loadRecentRequests();
    loadAuditData();
  });
</script>

<style scoped lang="less">
  .page {
    padding: 16px;
    background: var(--color-fill-2);
  }

  .section-gap {
    margin-top: 16px;
  }

  .section-card {
    margin-top: 16px;
    border-radius: 12px;
  }

  .section-note {
    margin-bottom: 16px;
  }

  .action-row {
    margin-top: 16px;
    display: flex;
    justify-content: flex-end;
  }

  .main-cell {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
  }

  .stats-inline {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
    margin-top: 16px;
  }

  .inline-item {
    padding: 12px;
    border-radius: 12px;
    background: var(--color-fill-1);
  }

  .inline-label {
    color: var(--color-text-3);
    font-size: 12px;
  }

  .inline-value {
    margin-top: 6px;
    color: rgb(var(--gray-10));
    font-size: 18px;
    font-weight: 600;
  }

  .history-item + .history-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .record-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }

  .record-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .record-body,
  .record-meta,
  .change-item {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
  }

  .change-list {
    margin-top: 8px;
  }
</style>
