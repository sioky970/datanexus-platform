<template>
  <div class="page">
    <PageHero
      title="成本分析"
      subtitle="AI Cost"
      description="观察 AI 请求成本、结算成本、模型成本结构与业务模块消耗，识别成本压力最高的调用来源。"
      primary-action="刷新统计"
      :actions="['刷新统计', '模型请求监控', '调用审计', '清空台账']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="统计范围">
      <a-space wrap size="large">
        <a-input
          v-model="shopId"
          placeholder="按店铺 ID 查看成本"
          style="width: 220px"
          @press-enter="loadStatistics"
        />
        <a-button type="primary" :loading="loading" @click="loadStatistics">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="按模型">
          <a-table
            :bordered="false"
            :columns="dimensionColumns"
            :data="statistics?.byModel || []"
            :pagination="false"
            row-key="dimension"
            :loading="loading"
          />
        </a-card>
      </a-grid-item>
      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="按业务模块">
          <a-table
            :bordered="false"
            :columns="dimensionColumns"
            :data="statistics?.byModule || []"
            :pagination="false"
            row-key="dimension"
            :loading="loading"
          />
        </a-card>
      </a-grid-item>
      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="按用户主体">
          <a-table
            :bordered="false"
            :columns="dimensionColumns"
            :data="statistics?.byMerchant || []"
            :pagination="false"
            row-key="dimension"
            :loading="loading"
          />
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="最近成本台账">
          <a-table
            :bordered="false"
            :columns="ledgerColumns"
            :data="statistics?.recentRows || []"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #request="{ record }">
              <div class="main-cell">{{ record.requestId || '-' }}</div>
              <div class="sub-cell">{{ record.bizModule || '-' }}</div>
            </template>
            <template #scope="{ record }">
              <div class="main-cell">店铺 {{ record.shopId || '-' }}</div>
              <div class="sub-cell">用户 {{ record.userId || '-' }}</div>
            </template>
            <template #cost="{ record }">
              <div class="main-cell"
                >预估 {{ record.estimatedCost || '0' }}</div
              >
              <div class="sub-cell"
                >结算 {{ record.settlementCost || '0' }}</div
              >
            </template>
            <template #tokens="{ record }">
              {{ record.totalTokens || 0 }}
            </template>
            <template #status="{ record }">
              <a-tag :color="getBillingStatusColor(record.billingStatus)">
                {{ formatBillingStatus(record.billingStatus) }}
              </a-tag>
            </template>
            <template #created="{ record }">
              {{ formatDateText(record.createdAt) }}
            </template>
          </a-table>
        </a-card>
      </a-grid-item>
      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="成本观察">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in observations"
              :key="item.title"
              class="summary-item"
            >
              <div class="summary-title">{{ item.title }}</div>
              <div class="summary-text">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      v-model:visible="clearDrawerVisible"
      title="清空成本台账"
      :footer="false"
      width="560px"
      :ok-loading="clearSaving"
    >
      <a-alert type="error" show-icon class="clear-alert">
        <template #title>高危操作：清空后无法恢复</template>
        即将删除 ai_billing_ledger 中的累计成本台账行， 影响「按模型 /
        按业务模块 / 按用户主体」的成本汇总，以及「最近成本台账」列表。 不影响
        ai_requests 原始请求日志。
      </a-alert>

      <a-form :model="clearForm" layout="vertical" class="clear-form">
        <a-form-item label="清空范围">
          <a-radio-group v-model="clearForm.scope">
            <a-radio value="all">全平台台账（所有店铺）</a-radio>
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
            @click="submitClearLedger"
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
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    AdminAIBillingStatisticsResponse,
    MetricItem,
  } from '@/api/admin';
  import {
    clearAdminAIBillingLedger,
    getAdminAIBillingStatistics,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  const router = useRouter();
  const loading = ref(false);
  const shopId = ref('');
  const statistics = ref<AdminAIBillingStatisticsResponse | null>(null);

  const clearDrawerVisible = ref(false);
  const clearSaving = ref(false);
  const clearForm = reactive({
    scope: 'all' as 'all' | 'shop',
    shopId: '',
    confirm: '',
  });

  const dimensionColumns = [
    { title: '维度', dataIndex: 'dimension' },
    { title: '请求数', dataIndex: 'requestCount', width: 90 },
    { title: 'Tokens', dataIndex: 'totalTokens', width: 100 },
    { title: '总成本', dataIndex: 'totalCost', width: 110 },
  ];

  const ledgerColumns = [
    { title: '请求', slotName: 'request' },
    { title: '范围', slotName: 'scope', width: 160 },
    { title: '模型', dataIndex: 'modelName', width: 160 },
    { title: '成本', slotName: 'cost', width: 160 },
    { title: 'Tokens', slotName: 'tokens', width: 100 },
    { title: '状态', slotName: 'status', width: 110 },
    { title: '时间', slotName: 'created', width: 160 },
  ];

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  };

  const formatBillingStatus = (value?: string) => {
    if (value === 'estimated') return '待结算';
    if (value === 'settled') return '已结算';
    if (value === 'waived') return '已减免';
    return value || '-';
  };

  const getBillingStatusColor = (value?: string) => {
    if (value === 'settled') return 'green';
    if (value === 'estimated') return 'arcoblue';
    if (value === 'waived') return 'gold';
    return 'gray';
  };

  const metrics = computed<MetricItem[]>(() => {
    const summary = statistics.value?.summary;
    if (!summary) return [];
    return [
      {
        label: '请求总数',
        value: String(summary.requestCount || 0),
        hint: summary.shopId
          ? `当前店铺 ${summary.shopId}`
          : '当前为全量成本视角',
      },
      {
        label: '累计 Tokens',
        value: String(summary.totalTokens || 0),
        hint: `覆盖 ${summary.merchantCount || 0} 个用户主体`,
      },
      {
        label: '预估成本',
        value: summary.totalCost || '0',
        hint: '按请求完成后的预估计费口径汇总',
      },
      {
        label: '结算成本',
        value: summary.settlementCost || '0',
        hint: '用于核对最终入账与预算消耗',
      },
    ];
  });

  const observations = computed<SummaryItem[]>(() => {
    const byModel = statistics.value?.byModel?.[0];
    const byModule = statistics.value?.byModule?.[0];
    const recent = statistics.value?.recentRows?.[0];
    return [
      {
        title: '成本最高模型',
        content: byModel
          ? `${byModel.dimension} 当前累计成本 ${byModel.totalCost}，共 ${byModel.requestCount} 次请求。`
          : '当前暂无模型成本数据。',
      },
      {
        title: '成本最高模块',
        content: byModule
          ? `${byModule.dimension} 当前累计成本 ${byModule.totalCost}，建议核对业务链路是否需要降级模型。`
          : '当前暂无业务模块成本数据。',
      },
      {
        title: '最近台账',
        content: recent
          ? `最近一次计费记录来自 ${
              recent.modelName || '-'
            }，结算状态为 ${formatBillingStatus(recent.billingStatus)}。`
          : '当前暂无最近台账数据。',
      },
    ];
  });

  const loadStatistics = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminAIBillingStatistics({
        shopId: shopId.value.trim() || undefined,
      });
      statistics.value = data;
    } catch (error) {
      Message.error((error as Error).message || '成本分析加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    shopId.value = '';
    loadStatistics();
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新统计') {
      loadStatistics();
      return;
    }
    if (action === '模型请求监控') {
      router.push({ name: 'AiRequestLog' });
      return;
    }
    if (action === '调用审计') {
      router.push({ name: 'AiAudit' });
      return;
    }
    if (action === '清空台账') {
      clearForm.scope = shopId.value.trim() ? 'shop' : 'all';
      clearForm.shopId = shopId.value.trim();
      clearForm.confirm = '';
      clearDrawerVisible.value = true;
    }
  };

  const submitClearLedger = async () => {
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
      const { data } = await clearAdminAIBillingLedger({
        shopId: shopID,
        confirm: 'CLEAR',
      });
      Message.success(`已清空 ${data.rowsDeleted} 行成本台账（${data.scope}）`);
      clearDrawerVisible.value = false;
      await loadStatistics();
    } catch (error) {
      Message.error((error as Error).message || '清空成本台账失败');
    } finally {
      clearSaving.value = false;
    }
  };

  onMounted(() => {
    loadStatistics();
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

  .main-cell {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .summary-item + .summary-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .summary-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .summary-text {
    margin-top: 6px;
    color: var(--color-text-2);
    line-height: 1.7;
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
