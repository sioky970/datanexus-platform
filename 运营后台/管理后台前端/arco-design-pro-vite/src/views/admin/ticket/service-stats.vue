<template>
  <div class="page">
    <PageHero
      title="服务统计"
      subtitle="Service Statistics"
      description="从工单总量、状态分布、负责人负载和优先级压力四个维度观察当前客服处理效率，并支持跳转回工单队列继续钻取。"
      primary-action="刷新统计"
      :actions="['刷新统计', '查看工单队列', 'SLA 看板']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="统计范围">
      <a-space wrap size="large">
        <a-input
          v-model="shopId"
          placeholder="按店铺 ID 查看服务统计"
          style="width: 240px"
          @press-enter="loadStats"
        />
        <a-button type="primary" :loading="loading" @click="loadStats">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="12">
        <a-card :bordered="false" class="section-card" title="状态分布">
          <a-table
            :bordered="false"
            :columns="statusColumns"
            :data="statusRows"
            :pagination="false"
            row-key="status"
            :loading="loading"
          >
            <template #status="{ record }">
              <a-tag :color="getStatusColor(record.status)">
                {{ record.status }}
              </a-tag>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="12">
        <a-card :bordered="false" class="section-card" title="负责人负载">
          <a-table
            :bordered="false"
            :columns="assigneeColumns"
            :data="assigneeRows"
            :pagination="false"
            row-key="name"
            :loading="loading"
          >
            <template #action="{ record }">
              <a-link @click="goToQueueWithAssignee(record.name)"
                >查看工单</a-link
              >
            </template>
          </a-table>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="12">
        <a-card :bordered="false" class="section-card" title="优先级压力">
          <a-table
            :bordered="false"
            :columns="priorityColumns"
            :data="priorityRows"
            :pagination="false"
            row-key="priority"
            :loading="loading"
          >
            <template #priority="{ record }">
              <a-tag :color="getPriorityColor(record.priority)">
                {{ record.priority }}
              </a-tag>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="12">
        <a-card :bordered="false" class="section-card" title="运营观察">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in observations"
              :key="item.title"
              class="observation-item"
            >
              <div class="observation-title">{{ item.title }}</div>
              <div class="observation-text">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    MetricItem,
    TicketListItem,
    TicketStatisticsResponse,
  } from '@/api/admin';
  import { getTicketList, getTicketStatistics } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface StatusRow {
    status: string;
    count: number;
  }

  interface AssigneeRow {
    name: string;
    count: number;
    highPriority: number;
  }

  interface PriorityRow {
    priority: string;
    total: number;
    openCount: number;
  }

  interface ObservationItem {
    title: string;
    content: string;
  }

  const router = useRouter();
  const loading = ref(false);
  const shopId = ref('');
  const stats = ref<TicketStatisticsResponse | null>(null);
  const tickets = ref<TicketListItem[]>([]);

  const statusColumns = [
    { title: '状态', slotName: 'status', width: 140 },
    { title: '数量', dataIndex: 'count' },
  ];

  const assigneeColumns = [
    { title: '负责人', dataIndex: 'name' },
    { title: '工单数', dataIndex: 'count', width: 100 },
    { title: '高优未结案', dataIndex: 'highPriority', width: 120 },
    { title: '操作', slotName: 'action', width: 100 },
  ];

  const priorityColumns = [
    { title: '优先级', slotName: 'priority', width: 120 },
    { title: '工单数', dataIndex: 'total', width: 100 },
    { title: '未结案', dataIndex: 'openCount', width: 100 },
  ];

  const metrics = computed<MetricItem[]>(() => {
    const current = stats.value;
    if (!current) return [];
    const unresolved =
      current.total - (current.resolved || 0) - (current.closed || 0);
    return [
      {
        label: '工单总数',
        value: String(current.total || 0),
        hint: current.shopId
          ? `当前店铺 ${current.shopId}`
          : '当前为全量统计视角',
      },
      {
        label: '处理中',
        value: String(current.processing || 0),
        hint:
          unresolved > 0 ? `当前未结案 ${unresolved} 条` : '当前无未结案工单',
      },
      {
        label: '已解决',
        value: String(current.resolved || 0),
        hint: '表示已完成处理、等待最终收口的工单',
      },
      {
        label: '已关闭',
        value: String(current.closed || 0),
        hint: '已完成闭环并关闭的工单数量',
      },
    ];
  });

  const statusRows = computed<StatusRow[]>(() => {
    const byStatus = stats.value?.byStatus || {};
    return Object.entries(byStatus)
      .map(([status, count]) => ({
        status,
        count,
      }))
      .sort((left, right) => right.count - left.count);
  });

  const assigneeRows = computed<AssigneeRow[]>(() => {
    const summary = new Map<string, AssigneeRow>();
    tickets.value.forEach((item) => {
      const key = item.assigneeName || '未分派';
      const current = summary.get(key) || {
        name: key,
        count: 0,
        highPriority: 0,
      };
      current.count += 1;
      if (
        item.priority === '高' &&
        item.status !== '已解决' &&
        item.status !== '已关闭'
      ) {
        current.highPriority += 1;
      }
      summary.set(key, current);
    });
    return Array.from(summary.values()).sort(
      (left, right) => right.count - left.count
    );
  });

  const priorityRows = computed<PriorityRow[]>(() => {
    const keys = ['高', '中', '低'];
    return keys.map((priority) => {
      const matched = tickets.value.filter(
        (item) => item.priority === priority
      );
      return {
        priority,
        total: matched.length,
        openCount: matched.filter(
          (item) => item.status !== '已解决' && item.status !== '已关闭'
        ).length,
      };
    });
  });

  const observations = computed<ObservationItem[]>(() => {
    const topAssignee = assigneeRows.value[0];
    const topStatus = statusRows.value[0];
    const highPriorityOpen = priorityRows.value.find(
      (item) => item.priority === '高'
    );
    return [
      {
        title: '主压状态',
        content: topStatus
          ? `${topStatus.status} 当前共有 ${topStatus.count} 条，是当前最主要的服务压力来源。`
          : '当前暂无状态分布数据。',
      },
      {
        title: '负责人负载',
        content: topAssignee
          ? `${topAssignee.name} 当前承接 ${topAssignee.count} 条工单，其中高优未结案 ${topAssignee.highPriority} 条。`
          : '当前暂无负责人分布数据。',
      },
      {
        title: '高优先级工单',
        content:
          highPriorityOpen && highPriorityOpen.openCount > 0
            ? `当前有 ${highPriorityOpen.openCount} 条高优先级未结案工单，建议先回到工单队列逐条跟进。`
            : '当前高优先级未结案工单压力可控。',
      },
    ];
  });

  const getPriorityColor = (priority: string) => {
    if (priority === '高') return 'red';
    if (priority === '中') return 'gold';
    return 'gray';
  };

  const getStatusColor = (status: string) => {
    if (status === '待受理') return 'orange';
    if (status === '已受理' || status === '处理中') return 'arcoblue';
    if (status === '待用户补充' || status === '待第三方/内部协同') {
      return 'purple';
    }
    if (status === '已解决') return 'green';
    if (status === '已关闭') return 'gray';
    return 'gray';
  };

  const loadStats = async () => {
    loading.value = true;
    try {
      const [statsResult, listResult] = await Promise.all([
        getTicketStatistics({ shopId: shopId.value.trim() || undefined }),
        getTicketList({ shopId: shopId.value.trim() || undefined }),
      ]);
      stats.value = statsResult.data;
      tickets.value = listResult.data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '服务统计加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    shopId.value = '';
    loadStats();
  };

  const goToQueue = () => {
    router.push({
      name: 'TicketList',
      query: {
        shopId: shopId.value.trim() || undefined,
      },
    });
  };

  const goToQueueWithAssignee = (name: string) => {
    router.push({
      name: 'TicketList',
      query: {
        shopId: shopId.value.trim() || undefined,
        assignee: name === '未分派' ? undefined : name,
      },
    });
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新统计') {
      loadStats();
      return;
    }
    if (action === '查看工单队列') {
      goToQueue();
      return;
    }
    if (action === 'SLA 看板') {
      router.push({
        name: 'TicketSla',
        query: {
          shopId: shopId.value.trim() || undefined,
        },
      });
    }
  };

  onMounted(() => {
    loadStats();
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

  .observation-item + .observation-item {
    margin-top: 12px;
  }

  .observation-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .observation-text {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
  }
</style>
