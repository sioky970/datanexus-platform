<template>
  <div class="page">
    <PageHero
      title="Token 用量"
      subtitle="Token Usage"
      description="统一查看 Token 请求量、成本占用、额度规则、预算设置和临时调额动作，支持后台直接补充额度。"
      primary-action="刷新全部"
      :actions="['刷新全部', '新增额度规则', '临时调额', '清空用量']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="统计范围">
      <a-space wrap size="large">
        <a-input
          v-model="shopId"
          placeholder="按店铺 ID 查看 Token 用量"
          style="width: 240px"
          @press-enter="loadAll"
        />
        <a-button type="primary" :loading="loading" @click="loadAll">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="用量概览卡">
          <a-grid :cols="2" :col-gap="16" :row-gap="16">
            <a-grid-item v-for="item in usageCards" :key="item.key">
              <div class="overview-card">
                <div class="overview-title">{{ item.title }}</div>
                <div class="overview-value">{{ item.value }}</div>
                <div class="overview-hint">{{ item.hint }}</div>
              </div>
            </a-grid-item>
          </a-grid>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="额度规则"
        >
          <a-table
            :bordered="false"
            :columns="quotaColumns"
            :data="quotaRules"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #scope="{ record }">
              <div class="main-cell">{{ formatScope(record.scopeType) }}</div>
              <div class="sub-cell">{{ record.scopeId || '-' }}</div>
            </template>
            <template #limits="{ record }">
              <div class="main-cell">日请求 {{ record.dailyRequestLimit }}</div>
              <div class="sub-cell">
                日 Token {{ record.dailyTokenLimit }} / 月成本
                {{ record.monthlyCostLimit }}
              </div>
            </template>
            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'gray'">
                {{ record.isActive ? '启用' : '停用' }}
              </a-tag>
            </template>
          </a-table>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="预算规则"
        >
          <a-table
            :bordered="false"
            :columns="budgetColumns"
            :data="budgetRules"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #scope="{ record }">
              <div class="main-cell">{{ formatScope(record.scopeType) }}</div>
              <div class="sub-cell">{{ record.scopeId || '-' }}</div>
            </template>
            <template #usage="{ record }">
              <div class="main-cell">预算 {{ record.budgetAmount }}</div>
              <div class="sub-cell">
                已使用 {{ record.currentSpent || '0' }} /
                {{ formatPercent(record.usagePercent) }}
              </div>
            </template>
            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'gray'">
                {{ record.isActive ? '启用' : '停用' }}
              </a-tag>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="用量风险">
          <a-alert :type="riskAlertType" show-icon>
            <template #title>{{ riskTitle }}</template>
            {{ riskMessage }}
          </a-alert>

          <a-space direction="vertical" fill :size="12" class="section-gap">
            <div
              v-for="item in providerRuntime"
              :key="item.providerCode"
              class="runtime-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.providerCode }}</span>
                <a-tag :color="item.ready ? 'green' : 'red'">
                  {{ item.ready ? '就绪' : '未就绪' }}
                </a-tag>
              </div>
              <div class="record-body">
                模型 {{ item.activeModelCount }} 个，{{
                  item.message || '运行正常'
                }}
              </div>
            </div>
          </a-space>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="预算预警"
        >
          <a-space direction="vertical" fill :size="12">
            <a-empty v-if="!budgetAlerts.length" description="暂无预算预警" />
            <div
              v-for="item in budgetAlerts"
              :key="item.id"
              class="runtime-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.scopeId || '-' }}</span>
                <a-tag :color="getAlertColor(item.alertLevel)">{{
                  item.alertLevel
                }}</a-tag>
              </div>
              <div class="record-body">{{ item.message }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      v-model:visible="quotaDrawerVisible"
      :title="editingQuota ? '编辑额度规则' : '新增额度规则'"
      :footer="false"
      width="640px"
    >
      <a-form :model="quotaForm" layout="vertical">
        <a-form-item field="scopeType" label="范围类型">
          <a-select v-model="quotaForm.scopeType">
            <a-option value="global">平台</a-option>
            <a-option value="merchant">用户</a-option>
            <a-option value="shop">店铺</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="scopeId" label="范围 ID">
          <a-input
            v-model="quotaForm.scopeId"
            placeholder="例如 user-001 / shop-001"
          />
        </a-form-item>
        <a-form-item field="bizModule" label="业务模块">
          <a-input
            v-model="quotaForm.bizModule"
            placeholder="例如 report / workflow"
          />
        </a-form-item>
        <a-form-item field="dailyRequestLimit" label="日请求上限">
          <a-input-number
            v-model="quotaForm.dailyRequestLimit"
            :min="0"
            :step="10"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item field="dailyTokenLimit" label="日 Token 上限">
          <a-input-number
            v-model="quotaForm.dailyTokenLimit"
            :min="0"
            :step="1000"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item field="monthlyCostLimit" label="月成本上限">
          <a-input
            v-model="quotaForm.monthlyCostLimit"
            placeholder="例如 500.00"
          />
        </a-form-item>
        <a-form-item field="isActive" label="启用状态">
          <a-switch v-model="quotaForm.isActive" />
        </a-form-item>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="quotaDrawerVisible = false">取消</a-button>
          <a-button
            type="primary"
            :loading="quotaSaving"
            @click="saveQuotaRule"
          >
            保存
          </a-button>
        </a-space>
      </div>
    </a-modal>

    <a-modal
      v-model:visible="adjustDrawerVisible"
      title="临时调额"
      :footer="false"
      width="560px"
    >
      <a-form :model="adjustForm" layout="vertical">
        <a-form-item field="scopeType" label="范围类型">
          <a-select v-model="adjustForm.scopeType">
            <a-option value="merchant">用户</a-option>
            <a-option value="shop">店铺</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="scopeId" label="范围 ID">
          <a-input
            v-model="adjustForm.scopeId"
            placeholder="请输入用户 ID 或店铺 ID"
          />
        </a-form-item>
        <a-form-item field="quotaType" label="额度类型">
          <a-select v-model="adjustForm.quotaType">
            <a-option value="token">Token</a-option>
            <a-option value="cost">成本</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="transactionType" label="调整方向">
          <a-select v-model="adjustForm.transactionType">
            <a-option value="grant">补充</a-option>
            <a-option value="consume">扣减</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="amount" label="调整数量">
          <a-input v-model="adjustForm.amount" placeholder="请输入调整数量" />
        </a-form-item>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="adjustDrawerVisible = false">取消</a-button>
          <a-button
            type="primary"
            :loading="adjustSaving"
            @click="submitAdjustQuota"
          >
            提交
          </a-button>
        </a-space>
      </div>
    </a-modal>

    <a-modal
      v-model:visible="clearDrawerVisible"
      title="清空用量统计"
      :footer="false"
      width="560px"
      :ok-loading="clearSaving"
    >
      <a-alert type="error" show-icon class="clear-alert">
        <template #title>高危操作：清空后无法恢复</template>
        即将删除 ai_usage_daily_stats 中的累计用量统计行，
        仅影响「今日/本月请求量、Tokens、成本」等汇总卡片，不影响 ai_requests
        原始请求日志。
      </a-alert>

      <a-form :model="clearForm" layout="vertical" class="clear-form">
        <a-form-item label="清空范围">
          <a-radio-group v-model="clearForm.scope">
            <a-radio value="all">全平台用量（所有店铺）</a-radio>
            <a-radio value="shop">仅当前查询中的店铺</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item
          v-if="clearForm.scope === 'shop'"
          field="shopId"
          label="店铺 ID"
        >
          <a-input
            v-model="clearForm.shopId"
            :placeholder="shopId || '请输入店铺 ID'"
          />
        </a-form-item>
        <a-form-item field="confirm" label="二次确认">
          <a-input
            v-model="clearForm.confirm"
            placeholder="请输入 CLEAR 以确认（区分大小写）"
            allow-clear
          />
        </a-form-item>
      </a-form>

      <div class="action-row">
        <a-space>
          <a-button @click="clearDrawerVisible = false">取消</a-button>
          <a-button
            type="primary"
            status="danger"
            :loading="clearSaving"
            :disabled="clearForm.confirm !== 'CLEAR'"
            @click="submitClearUsage"
          >
            确认清空
          </a-button>
        </a-space>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type {
    AIBudgetAlertItem,
    AIBudgetRuleItem,
    AIProviderRuntimeStatusItem,
    AIQuotaRuleItem,
    AdminAIUsageStatisticsResponse,
    MetricItem,
  } from '@/api/admin';
  import {
    adjustAdminAIQuota,
    clearAdminAIUsageStatistics,
    createAdminAIQuotaRule,
    getAdminAIBudgetAlerts,
    getAdminAIBudgets,
    getAdminAIQuotaRules,
    getAdminAIUsageStatistics,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  type AlertType = 'info' | 'warning' | 'error' | 'success';

  const loading = ref(false);
  const quotaSaving = ref(false);
  const adjustSaving = ref(false);
  const shopId = ref('');
  const usage = ref<AdminAIUsageStatisticsResponse | null>(null);
  const quotaRules = ref<AIQuotaRuleItem[]>([]);
  const budgetRules = ref<AIBudgetRuleItem[]>([]);
  const budgetAlerts = ref<AIBudgetAlertItem[]>([]);
  const providerRuntime = ref<AIProviderRuntimeStatusItem[]>([]);
  const quotaDrawerVisible = ref(false);
  const adjustDrawerVisible = ref(false);
  const editingQuota = ref<AIQuotaRuleItem | null>(null);

  const quotaForm = reactive({
    scopeType: 'merchant',
    scopeId: '',
    bizModule: '',
    dailyRequestLimit: 100,
    dailyTokenLimit: 100000,
    monthlyCostLimit: '500.00',
    isActive: true,
  });

  const adjustForm = reactive({
    scopeType: 'merchant',
    scopeId: '',
    quotaType: 'token',
    transactionType: 'grant',
    amount: '',
  });

  const clearDrawerVisible = ref(false);
  const clearSaving = ref(false);
  const clearForm = reactive({
    scope: 'all' as 'all' | 'shop',
    shopId: '',
    confirm: '',
  });

  const quotaColumns = [
    { title: '范围', slotName: 'scope', width: 160 },
    { title: '业务模块', dataIndex: 'bizModule', width: 120 },
    { title: '限制', slotName: 'limits' },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '创建时间', dataIndex: 'createdAt', width: 180 },
  ];

  const budgetColumns = [
    { title: '范围', slotName: 'scope', width: 160 },
    { title: '预算类型', dataIndex: 'budgetType', width: 120 },
    { title: '预算 / 使用', slotName: 'usage' },
    { title: '预警阈值', dataIndex: 'warnThresholds', width: 140 },
    { title: '状态', slotName: 'status', width: 100 },
  ];

  const metrics = computed<MetricItem[]>(() => {
    const current = usage.value;
    if (!current) return [];
    return [
      {
        label: '今日请求',
        value: String(current.todayRequestCount || 0),
        hint: `今日 Tokens ${current.todayTokens || 0}`,
      },
      {
        label: '本月请求',
        value: String(current.monthlyRequestCount || 0),
        hint: `本月 Tokens ${current.monthlyTokens || 0}`,
      },
      {
        label: '本月成本',
        value: current.monthlyCost || '0',
        hint: current.shopId
          ? `当前店铺 ${current.shopId}`
          : '当前为全量额度视角',
      },
      {
        label: '服务商就绪数',
        value: String(current.runtimeSummary?.readyProviders || 0),
        hint: `共 ${current.runtimeSummary?.totalProviders || 0} 个提供方`,
      },
    ];
  });

  const usageCards = computed(() => usage.value?.overviewCards || []);

  const riskAlertType = computed<AlertType>(() => {
    const level = usage.value?.riskDecision?.level;
    if (level === 'critical' || level === 'high') return 'error';
    if (level === 'warning' || level === 'medium') return 'warning';
    if (level === 'low') return 'info';
    return 'success';
  });

  const riskTitle = computed(() => {
    const level = usage.value?.riskDecision?.level;
    if (!level) return '当前未触发额度风险';
    return `当前风险等级：${level}`;
  });

  const riskMessage = computed(
    () =>
      usage.value?.riskDecision?.message ||
      '当前 Token 和成本使用均在安全范围内。'
  );

  const formatScope = (value?: string) => {
    if (value === 'global') return '平台';
    if (value === 'merchant') return '用户';
    if (value === 'shop') return '店铺';
    return value || '-';
  };

  const formatPercent = (value?: number) => {
    if (value === undefined || value === null) return '-';
    return `${value.toFixed(1)}%`;
  };

  const getAlertColor = (level?: string) => {
    if (level === 'critical') return 'red';
    if (level === 'warning') return 'orange';
    if (level === 'notice') return 'gold';
    return 'gray';
  };

  const resetQuotaForm = () => {
    quotaForm.scopeType = 'merchant';
    quotaForm.scopeId = '';
    quotaForm.bizModule = '';
    quotaForm.dailyRequestLimit = 100;
    quotaForm.dailyTokenLimit = 100000;
    quotaForm.monthlyCostLimit = '500.00';
    quotaForm.isActive = true;
    editingQuota.value = null;
  };

  const loadAll = async () => {
    loading.value = true;
    try {
      const [usageResult, quotaResult, budgetResult, alertResult] =
        await Promise.all([
          getAdminAIUsageStatistics({
            shopId: shopId.value.trim() || undefined,
          }),
          getAdminAIQuotaRules(),
          getAdminAIBudgets({ shopId: shopId.value.trim() || undefined }),
          getAdminAIBudgetAlerts({ shopId: shopId.value.trim() || undefined }),
        ]);
      usage.value = usageResult.data;
      quotaRules.value = quotaResult.data.rows || [];
      budgetRules.value = budgetResult.data.rows || [];
      budgetAlerts.value = alertResult.data.rows || [];
      providerRuntime.value = usageResult.data.providerRuntime || [];
    } catch (error) {
      Message.error((error as Error).message || 'Token 用量加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    shopId.value = '';
    loadAll();
  };

  const saveQuotaRule = async () => {
    if (!quotaForm.scopeId.trim()) {
      Message.warning('请填写范围 ID');
      return;
    }
    quotaSaving.value = true;
    try {
      await createAdminAIQuotaRule({
        scopeType: quotaForm.scopeType,
        scopeId: quotaForm.scopeId.trim(),
        bizModule: quotaForm.bizModule.trim(),
        dailyRequestLimit: Number(quotaForm.dailyRequestLimit || 0),
        dailyTokenLimit: Number(quotaForm.dailyTokenLimit || 0),
        monthlyCostLimit: quotaForm.monthlyCostLimit.trim(),
        isActive: quotaForm.isActive,
      });
      Message.success('额度规则已创建');
      quotaDrawerVisible.value = false;
      resetQuotaForm();
      await loadAll();
    } catch (error) {
      Message.error((error as Error).message || '额度规则保存失败');
    } finally {
      quotaSaving.value = false;
    }
  };

  const submitAdjustQuota = async () => {
    if (!adjustForm.scopeId.trim()) {
      Message.warning('请填写范围 ID');
      return;
    }
    if (!adjustForm.amount.trim()) {
      Message.warning('请填写调整数量');
      return;
    }
    adjustSaving.value = true;
    try {
      await adjustAdminAIQuota({
        scopeType: adjustForm.scopeType,
        scopeId: adjustForm.scopeId.trim(),
        quotaType: adjustForm.quotaType,
        transactionType: adjustForm.transactionType,
        amount: adjustForm.amount.trim(),
        periodType: 'monthly',
      });
      Message.success('临时调额已提交');
      adjustDrawerVisible.value = false;
      adjustForm.scopeId = '';
      adjustForm.amount = '';
      await loadAll();
    } catch (error) {
      Message.error((error as Error).message || '临时调额失败');
    } finally {
      adjustSaving.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新全部') {
      loadAll();
      return;
    }
    if (action === '新增额度规则') {
      resetQuotaForm();
      quotaDrawerVisible.value = true;
      return;
    }
    if (action === '临时调额') {
      adjustDrawerVisible.value = true;
      return;
    }
    if (action === '清空用量') {
      clearForm.scope = shopId.value.trim() ? 'shop' : 'all';
      clearForm.shopId = shopId.value.trim();
      clearForm.confirm = '';
      clearDrawerVisible.value = true;
    }
  };

  const submitClearUsage = async () => {
    if (clearForm.confirm !== 'CLEAR') {
      Message.warning('请输入 CLEAR 以确认清空');
      return;
    }
    const shopID =
      clearForm.scope === 'shop'
        ? (clearForm.shopId || shopId.value).trim()
        : '';
    if (clearForm.scope === 'shop' && !shopID) {
      Message.warning('请填写店铺 ID');
      return;
    }
    clearSaving.value = true;
    try {
      const { data } = await clearAdminAIUsageStatistics({
        shopId: shopID,
        confirm: 'CLEAR',
      });
      Message.success(`已清空 ${data.rowsDeleted} 行用量统计（${data.scope}）`);
      clearDrawerVisible.value = false;
      await loadAll();
    } catch (error) {
      Message.error((error as Error).message || '清空用量失败');
    } finally {
      clearSaving.value = false;
    }
  };

  onMounted(() => {
    loadAll();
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

  .overview-card {
    padding: 16px;
    border-radius: 12px;
    background: var(--color-fill-1);
  }

  .overview-title {
    color: var(--color-text-3);
    font-size: 12px;
  }

  .overview-value {
    margin-top: 8px;
    color: rgb(var(--gray-10));
    font-size: 20px;
    font-weight: 600;
  }

  .overview-hint {
    margin-top: 6px;
    color: var(--color-text-2);
    line-height: 1.6;
  }

  .main-cell,
  .record-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .sub-cell,
  .record-body {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.6;
  }

  .runtime-item + .runtime-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .record-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .action-row {
    margin-top: 16px;
    display: flex;
    justify-content: flex-end;
  }

  .clear-alert {
    margin-bottom: 16px;
  }

  .clear-form {
    margin-top: 4px;
  }
</style>
