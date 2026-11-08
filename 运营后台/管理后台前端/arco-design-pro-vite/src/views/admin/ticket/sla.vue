<template>
  <div class="page">
    <PageHero
      title="SLA 看板"
      subtitle="SLA Board"
      description="聚焦工单的首要风险与响应压力，帮助客服主管快速筛出高风险、高优先级和待关注工单。"
      primary-action="检索工单"
      :actions="['检索工单', '查看工单队列']"
      @action-click="handleHeroAction"
    />
    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选范围">
      <a-space wrap size="large">
        <a-input
          v-model="filters.shopId"
          placeholder="按店铺 ID 查看 SLA"
          style="width: 220px"
          @press-enter="loadSla"
        />
        <a-button type="primary" :loading="loading" @click="loadSla"
          >查询</a-button
        >
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="SLA 风险清单">
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 8 }"
            row-key="ticketNo"
            :loading="loading"
          >
            <template #priority="{ record }">
              <a-tag :color="getPriorityColor(record.priority)">{{
                record.priority
              }}</a-tag>
            </template>
            <template #status="{ record }">
              <a-tag :color="getStatusColor(record.status)">{{
                record.status
              }}</a-tag>
            </template>
            <template #risk="{ record }">
              <a-tag :color="getRiskColor(record.risk)">{{
                record.risk
              }}</a-tag>
            </template>
            <template #action="{ record }">
              <a-link @click="goToTicketQueue(record)">进入队列</a-link>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="监管提醒">
          <a-alert
            v-for="item in alerts"
            :key="item.title"
            :type="item.type"
            show-icon
            class="alert-item"
          >
            <template #title>{{ item.title }}</template>
            {{ item.content }}
          </a-alert>
        </a-card>
        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="处理建议"
        >
          <a-space direction="vertical" fill :size="12">
            <div v-for="item in notes" :key="item.title" class="note-item">
              <div class="note-title">{{ item.title }}</div>
              <div class="note-text">{{ item.content }}</div>
            </div>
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
  import type { MetricItem, TicketSlaItem } from '@/api/admin';
  import { getTicketSla } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';

  type AlertType = 'warning' | 'error' | 'info';

  interface NoteItem {
    title: string;
    content: string;
  }

  const router = useRouter();
  const loading = ref(false);
  const records = ref<TicketSlaItem[]>([]);
  const filters = reactive({
    shopId: '',
  });

  const columns = [
    { title: '工单号', dataIndex: 'ticketNo', width: 120 },
    { title: '标题', dataIndex: 'title' },
    { title: '店铺 ID', dataIndex: 'shopId', width: 130 },
    { title: '优先级', slotName: 'priority', width: 90 },
    { title: '状态', slotName: 'status', width: 110 },
    { title: '风险级别', slotName: 'risk', width: 110 },
    { title: '负责人', dataIndex: 'assignee', width: 120 },
    { title: '操作', slotName: 'action', width: 90 },
  ];

  const rows = computed(() => records.value);

  const metrics = computed<MetricItem[]>(() => {
    const total = records.value.length;
    const highRisk = records.value.filter(
      (item) => item.risk === '高风险'
    ).length;
    const watchCount = records.value.filter(
      (item) => item.risk === '需关注'
    ).length;
    const highPriorityOpen = records.value.filter(
      (item) =>
        item.priority === '高' &&
        item.status !== '已关闭' &&
        item.status !== '已解决'
    ).length;
    return [
      {
        label: 'SLA 工单数',
        value: String(total),
        hint: filters.shopId
          ? `当前店铺 ${filters.shopId}`
          : '当前展示全部店铺',
      },
      {
        label: '高风险工单',
        value: String(highRisk),
        hint: highRisk > 0 ? '建议优先人工介入' : '当前无高风险工单',
      },
      {
        label: '需关注工单',
        value: String(watchCount),
        hint:
          watchCount > 0 ? '包含待受理或待用户补充工单' : '当前无待关注工单',
      },
      {
        label: '高优未结案',
        value: String(highPriorityOpen),
        hint:
          highPriorityOpen > 0 ? '建议确认负责人排期' : '当前高优工单压力可控',
      },
    ];
  });

  const alerts = computed<
    Array<{ title: string; content: string; type: AlertType }>
  >(() => {
    const highRiskItem = records.value.find((item) => item.risk === '高风险');
    const unassignedCount = records.value.filter(
      (item) => !item.assignee || item.assignee === '未分派'
    ).length;
    return [
      {
        title: '高风险提醒',
        content: highRiskItem
          ? `工单 ${highRiskItem.ticketNo} 当前处于高风险状态，建议立即进入工单队列处理。`
          : '当前未发现高风险 SLA 工单。',
        type: highRiskItem ? 'error' : 'info',
      },
      {
        title: '分派完整性',
        content:
          unassignedCount > 0
            ? `当前有 ${unassignedCount} 条工单未分派负责人，可能进一步放大超时风险。`
            : '当前工单均已完成负责人分派。',
        type: unassignedCount > 0 ? 'warning' : 'info',
      },
    ];
  });

  const notes = computed<NoteItem[]>(() => [
    {
      title: '优先处理顺序',
      content: '先处理高风险且高优先级工单，再清理待受理和待用户补充积压工单。',
    },
    {
      title: '跨页联动',
      content:
        '如需继续细分，请进入工单队列使用状态、优先级和负责人筛选做进一步排查。',
    },
  ]);

  const loadSla = async () => {
    loading.value = true;
    try {
      const { data } = await getTicketSla({
        shopId: filters.shopId || undefined,
      });
      records.value = data.rows;
    } catch (error) {
      Message.error((error as Error).message || 'SLA 看板加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.shopId = '';
    loadSla();
  };

  const goToTicketQueue = (record: TicketSlaItem) => {
    router.push({
      name: 'TicketList',
      query: {
        keyword: record.ticketNo,
        status: record.status,
        priority: record.priority,
      },
    });
  };

  const handleHeroAction = (action: string) => {
    if (action === '检索工单') {
      loadSla();
      return;
    }
    if (action === '查看工单队列') {
      if (rows.value.length > 0) {
        goToTicketQueue(rows.value[0]);
        return;
      }
      router.push({ name: 'TicketList' });
    }
  };

  const getPriorityColor = (priority: string) => {
    if (priority === '高') return 'red';
    if (priority === '中') return 'gold';
    return 'gray';
  };

  const getStatusColor = (status: string) => {
    if (status === '待受理') return 'orange';
    if (status === '处理中') return 'arcoblue';
    if (status === '待用户补充') return 'purple';
    if (status === '已解决') return 'green';
    return 'gray';
  };

  const getRiskColor = (risk: string) => {
    if (risk === '高风险') return 'red';
    if (risk === '需关注') return 'orange';
    return 'green';
  };

  onMounted(() => {
    loadSla();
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

  .alert-item + .alert-item,
  .note-item + .note-item {
    margin-top: 12px;
  }

  .note-title {
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .note-text {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
  }
</style>
