<template>
  <div class="page">
    <PageHero
      title="平台利润看板"
      subtitle="Profit Overview"
      description="从平台视角汇总 AI 调用用量与成本账，按用户主体、模型、业务模块排行，并展示最近计费台账。当前展示平台成本/用量账。"
      primary-action="刷新"
      :actions="['刷新']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="按用户主体消费排行">
          <a-table
            :bordered="false"
            :columns="merchantColumns"
            :data="statistics?.byMerchant || []"
            :loading="loading"
            row-key="dimension"
            :pagination="{ pageSize: 10, showTotal: true }"
          >
            <template #dimension="{ record }">
              <div class="main-cell">{{ record.dimension || '-' }}</div>
            </template>
            <template #rank="{ index }">
              <a-tag :color="index < 3 ? 'arcoblue' : 'gray'">#{{ index + 1 }}</a-tag>
            </template>
            <template #cost="{ record }">
              <div class="main-cell">{{ record.totalCost || '0' }}</div>
              <div class="sub-cell">{{ record.totalTokens || 0 }} Tokens</div>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>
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
    </a-grid>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="12">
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
      <a-grid-item :span="12">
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

    <a-card :bordered="false" class="section-card" title="最近计费台账">
      <a-table
        :bordered="false"
        :columns="ledgerColumns"
        :data="statistics?.recentRows || []"
        :pagination="{ pageSize: 8, showTotal: true }"
        row-key="id"
        :loading="loading"
      >
        <template #request="{ record }">
          <div class="main-cell">{{ record.requestId || '-' }}</div>
          <div class="sub-cell">{{ record.bizModule || '-' }} · {{ record.modelName || '-' }}</div>
        </template>
        <template #scope="{ record }">
          <div class="main-cell">店铺 {{ record.shopId || '-' }}</div>
          <div class="sub-cell">用户 {{ record.userId || '-' }}</div>
        </template>
        <template #cost="{ record }">
          <div class="main-cell">待结算 {{ record.estimatedCost || '0' }}</div>
          <div class="sub-cell">已结算 {{ record.settlementCost || '0' }}</div>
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
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type {
    AdminAIBillingStatisticsResponse,
    MetricItem,
  } from '@/api/admin';
  import { getAdminAIBillingStatistics } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  const loading = ref(false);
  const statistics = ref<AdminAIBillingStatisticsResponse | null>(null);

  const dimensionColumns = [
    { title: '维度', dataIndex: 'dimension' },
    { title: '请求数', dataIndex: 'requestCount', width: 90 },
    { title: 'Tokens', dataIndex: 'totalTokens', width: 100 },
    { title: '总成本', dataIndex: 'totalCost', width: 110 },
  ];

  const merchantColumns = [
    { title: '排名', slotName: 'rank', width: 70 },
    { title: '用户主体', slotName: 'dimension' },
    { title: '请求数', dataIndex: 'requestCount', width: 90 },
    { title: '成本', slotName: 'cost', width: 140 },
  ];

  const ledgerColumns = [
    { title: '请求', slotName: 'request' },
    { title: '范围', slotName: 'scope', width: 160 },
    { title: '成本', slotName: 'cost', width: 170 },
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
        label: '用户主体数',
        value: String(summary.merchantCount || 0),
        hint: '产生过 AI 调用计费的用户（商户）数',
      },
      {
        label: '请求总数',
        value: String(summary.requestCount || 0),
        hint: summary.shopId ? `当前店铺 ${summary.shopId}` : '当前为全平台用量视角',
      },
      {
        label: '累计 Tokens',
        value: String(summary.totalTokens || 0),
        hint: '全平台累计消耗的模型 Token 数',
      },
      {
        label: '请求成本',
        value: summary.totalCost || '0',
        hint: '按请求完成后的计费口径汇总',
      },
      {
        label: '结算成本',
        value: summary.settlementCost || '0',
        hint: '用于核对最终入账与预算消耗',
      },
    ];
  });

  const observations = computed<SummaryItem[]>(() => {
    const byMerchant = statistics.value?.byMerchant?.[0];
    const byModule = statistics.value?.byModule?.[0];
    const recent = statistics.value?.recentRows?.[0];
    return [
      {
        title: '成本最高的用户主体',
        content: byMerchant
          ? `${byMerchant.dimension} 累计成本 ${byMerchant.totalCost}，共 ${byMerchant.requestCount} 次请求，建议关注其消耗趋势。`
          : '当前暂无用户主体成本数据。',
      },
      {
        title: '成本最高的业务模块',
        content: byModule
          ? `${byModule.dimension} 累计成本 ${byModule.totalCost}，建议核对业务链路是否需要降级模型。`
          : '当前暂无业务模块成本数据。',
      },
      {
        title: '最近计费台账',
        content: recent
          ? `最近一次计费记录来自 ${recent.modelName || '-'}，状态为 ${formatBillingStatus(
              recent.billingStatus
            )}。`
          : '当前暂无计费台账数据。',
      },
    ];
  });

  const loadStatistics = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminAIBillingStatistics({});
      statistics.value = data;
    } catch (error) {
      Message.error((error as Error).message || '利润看板加载失败');
    } finally {
      loading.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新') {
      loadStatistics();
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
</style>
