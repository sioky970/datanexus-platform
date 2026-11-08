<template>
  <div class="page">
    <PageHero
      title="待办中心"
      subtitle="Task Inbox"
      description="统一汇聚来自工单、工作流、预算和数据治理链路的核心待办，让不同角色可以从一个页面直接进入处理动作。"
      primary-action="刷新待办"
      :actions="['刷新待办', '进入处理页']"
      @action-click="handleHeroAction"
    />
    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选范围">
      <a-space wrap size="large">
        <a-input
          v-model="filters.shopId"
          placeholder="按店铺 ID 查看待办"
          style="width: 220px"
          @press-enter="loadInbox"
        />
        <a-button type="primary" :loading="loading" @click="loadInbox"
          >查询</a-button
        >
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="15">
        <a-card :bordered="false" class="section-card" title="核心待办">
          <a-table
            :bordered="false"
            :columns="todoColumns"
            :data="todoRows"
            :pagination="false"
            row-key="name"
            :loading="loading"
          >
            <template #priority="{ record }">
              <a-tag :color="getPriorityColor(record.priority)">{{
                record.priority
              }}</a-tag>
            </template>
            <template #action="{ record }">
              <a-link @click="openTodo(record)">去处理</a-link>
            </template>
          </a-table>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="风险告警"
        >
          <a-alert
            v-for="item in risks"
            :key="item.title"
            :type="item.type"
            show-icon
            class="alert-item"
          >
            <template #title>{{ item.title }}</template>
            {{ item.content }}
          </a-alert>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="9">
        <a-card :bordered="false" class="section-card" title="角色入口">
          <div class="quick-grid">
            <div
              v-for="entry in quickEntries"
              :key="entry.title"
              class="quick-item"
            >
              <div class="quick-title">{{ entry.title }}</div>
              <div class="quick-text">{{ entry.content }}</div>
            </div>
          </div>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="趋势与原则"
        >
          <a-space direction="vertical" fill :size="16">
            <div v-for="trend in trends" :key="trend.title" class="trend-row">
              <div class="trend-head">
                <span>{{ trend.title }}</span>
                <span>{{ trend.value }}</span>
              </div>
              <a-progress :percent="trend.percent" :show-text="false" />
              <div class="trend-hint">{{ trend.hint }}</div>
            </div>
            <a-list :bordered="false" :data="principles">
              <template #item="{ item }">
                <a-list-item>
                  <div class="principle-item">{{ item }}</div>
                </a-list-item>
              </template>
            </a-list>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    DashboardMetricCard,
    DashboardTodo,
    QuickEntry,
    RiskItem,
    TrendItem,
    MetricItem,
  } from '@/api/admin';
  import { getDashboardOverview } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';

  const router = useRouter();
  const loading = ref(false);
  const overviewCards = ref<DashboardMetricCard[]>([]);
  const todoRows = ref<DashboardTodo[]>([]);
  const risks = ref<RiskItem[]>([]);
  const quickEntries = ref<QuickEntry[]>([]);
  const trends = ref<TrendItem[]>([]);
  const principles = ref<string[]>([]);
  const filters = reactive({
    shopId: '',
  });

  const todoColumns = [
    { title: '待办事项', dataIndex: 'name' },
    { title: '责任角色', dataIndex: 'owner', width: 130 },
    { title: '优先级', slotName: 'priority', width: 100 },
    { title: '建议动作', dataIndex: 'action', width: 180 },
    { title: '操作', slotName: 'action', width: 90 },
  ];

  const metrics = computed<MetricItem[]>(() => {
    const urgent = todoRows.value.filter(
      (item) => item.priority === '高'
    ).length;
    const riskCount = risks.value.length;
    return [
      {
        label: '待办数量',
        value: String(todoRows.value.length),
        hint: filters.shopId
          ? `当前店铺 ${filters.shopId}`
          : '当前为全局待办口径',
      },
      {
        label: '高优待办',
        value: String(urgent),
        hint: urgent > 0 ? '建议优先处理高优事项' : '当前无高优待办',
      },
      {
        label: '风险告警',
        value: String(riskCount),
        hint: riskCount > 0 ? '待办需结合风险同步处理' : '当前无明显风险告警',
      },
      {
        label: '趋势指标',
        value: String(trends.value.length),
        hint: overviewCards.value[0]?.hint || '持续关注近 7 天趋势变化',
      },
    ];
  });

  const loadInbox = async () => {
    loading.value = true;
    try {
      const { data } = await getDashboardOverview({
        shopId: filters.shopId || undefined,
      });
      overviewCards.value = data.metricCards;
      todoRows.value = data.todoRows;
      risks.value = data.risks;
      quickEntries.value = data.quickEntries;
      trends.value = data.trends;
      principles.value = data.principles;
    } catch (error) {
      Message.error((error as Error).message || '待办中心加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.shopId = '';
    loadInbox();
  };

  const openTodo = (record: DashboardTodo) => {
    const name = `${record.name} ${record.action} ${record.owner}`;
    if (name.includes('工单')) {
      router.push({ name: 'TicketList' });
      return;
    }
    if (name.includes('工作流')) {
      router.push({ name: 'WorkflowList' });
      return;
    }
    if (name.includes('预算') || name.includes('额度')) {
      router.push({ name: 'BillingQuota' });
      return;
    }
    if (name.includes('入库') || name.includes('上传')) {
      router.push({ name: 'DataUpload' });
      return;
    }
    router.push({ name: 'DashboardOverview' });
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新待办') {
      loadInbox();
      return;
    }
    if (action === '进入处理页') {
      if (todoRows.value.length > 0) {
        openTodo(todoRows.value[0]);
        return;
      }
      router.push({ name: 'DashboardOverview' });
    }
  };

  const getPriorityColor = (priority: string) => {
    if (priority === '高') return 'red';
    if (priority === '中') return 'gold';
    return 'gray';
  };

  onMounted(() => {
    loadInbox();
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

  .alert-item + .alert-item {
    margin-top: 12px;
  }

  .quick-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }

  .quick-item,
  .principle-item {
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-2);
  }

  .quick-title {
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .quick-text,
  .trend-hint {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
    font-size: 12px;
  }

  .trend-head {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-weight: 600;
    color: rgb(var(--gray-10));
  }
</style>
