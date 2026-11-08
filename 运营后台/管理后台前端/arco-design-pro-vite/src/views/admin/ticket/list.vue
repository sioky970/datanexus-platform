<template>
  <div class="page">
    <PageHero
      title="工单队列"
      subtitle="Ticket Queue"
      description="集中查看后台工单积压、负责人分派和状态分布，支持按工单号、店铺、优先级与负责人快速检索并进入处理详情。"
      primary-action="刷新列表"
      :actions="['刷新列表', '服务统计', 'SLA 看板']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选条件">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="搜索工单号 / 标题 / 用户名称"
          style="width: 280px"
          @press-enter="loadTickets"
        />
        <a-select
          v-model="filters.status"
          allow-clear
          placeholder="工单状态"
          style="width: 180px"
        >
          <a-option
            v-for="item in filterOptions.statuses"
            :key="item"
            :value="item"
          >
            {{ item }}
          </a-option>
        </a-select>
        <a-select
          v-model="filters.priority"
          allow-clear
          placeholder="优先级"
          style="width: 150px"
        >
          <a-option
            v-for="item in filterOptions.priorities"
            :key="item"
            :value="item"
          >
            {{ item }}
          </a-option>
        </a-select>
        <a-select
          v-model="filters.assignee"
          allow-clear
          placeholder="负责人"
          style="width: 180px"
        >
          <a-option
            v-for="item in filterOptions.assignees"
            :key="item"
            :value="item"
          >
            {{ item }}
          </a-option>
        </a-select>
        <a-input
          v-model="filters.shopId"
          placeholder="店铺 ID"
          style="width: 180px"
          @press-enter="loadTickets"
        />
        <a-button type="primary" :loading="loading" @click="loadTickets">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="工单列表">
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 10 }"
            row-key="id"
            :loading="loading"
          >
            <template #ticket="{ record }">
              <div class="main-cell">{{ record.title }}</div>
              <div class="sub-cell">{{ record.ticketNo }}</div>
            </template>
            <template #merchant="{ record }">
              <div class="main-cell">{{ record.merchantName || '-' }}</div>
              <div class="sub-cell">店铺 {{ record.shopId || '-' }}</div>
            </template>
            <template #priority="{ record }">
              <a-tag :color="getPriorityColor(record.priority)">
                {{ record.priority || '-' }}
              </a-tag>
            </template>
            <template #status="{ record }">
              <a-tag :color="getStatusColor(record.status)">
                {{ record.status || '-' }}
              </a-tag>
            </template>
            <template #assignee="{ record }">
              {{ record.assigneeName || '未分派' }}
            </template>
            <template #action="{ record }">
              <a-space>
                <a-link @click="goToDetail(record.id)">查看详情</a-link>
                <a-link @click="quickFilterByTicket(record.ticketNo)">
                  仅看此单
                </a-link>
              </a-space>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="7">
        <a-card :bordered="false" class="section-card" title="风险提醒">
          <a-alert
            v-for="item in risks"
            :key="item.title"
            :type="normalizeAlertType(item.type)"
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
  import { onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type {
    MetricItem,
    NoteItem,
    RiskItem,
    TicketListItem,
    TicketListParams,
    TicketListResponse,
  } from '@/api/admin';
  import { getTicketList } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  type AlertType = 'warning' | 'error' | 'info';

  const router = useRouter();
  const route = useRoute();
  const loading = ref(false);
  const rows = ref<TicketListItem[]>([]);
  const metrics = ref<MetricItem[]>([]);
  const risks = ref<RiskItem[]>([]);
  const notes = ref<NoteItem[]>([]);
  const filterOptions = ref<TicketListResponse['filterOptions']>({
    statuses: [],
    priorities: [],
    assignees: [],
  });

  const filters = reactive<TicketListParams>({
    keyword: '',
    status: '',
    priority: '',
    assignee: '',
    shopId: '',
  });

  const columns = [
    { title: '工单', slotName: 'ticket' },
    { title: '用户 / 店铺', slotName: 'merchant', width: 180 },
    { title: '优先级', slotName: 'priority', width: 90 },
    { title: '状态', slotName: 'status', width: 120 },
    { title: '负责人', slotName: 'assignee', width: 120 },
    { title: '操作', slotName: 'action', width: 150 },
  ];

  const normalizeAlertType = (value?: string): AlertType => {
    if (value === 'error') return 'error';
    if (value === 'warning') return 'warning';
    return 'info';
  };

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

  const buildParams = (): TicketListParams => ({
    keyword: filters.keyword?.trim() || undefined,
    status: filters.status || undefined,
    priority: filters.priority || undefined,
    assignee: filters.assignee || undefined,
    shopId: filters.shopId?.trim() || undefined,
  });

  const syncFiltersFromRoute = () => {
    filters.keyword = String(route.query.keyword || '');
    filters.status = String(route.query.status || '');
    filters.priority = String(route.query.priority || '');
    filters.assignee = String(route.query.assignee || '');
    filters.shopId = String(route.query.shopId || '');
  };

  const loadTickets = async () => {
    loading.value = true;
    try {
      const { data } = await getTicketList(buildParams());
      rows.value = data.rows || [];
      metrics.value = data.metrics || [];
      risks.value = data.risks || [];
      notes.value = data.notes || [];
      filterOptions.value = data.filterOptions || {
        statuses: [],
        priorities: [],
        assignees: [],
      };
    } catch (error) {
      Message.error((error as Error).message || '工单队列加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.status = '';
    filters.priority = '';
    filters.assignee = '';
    filters.shopId = '';
    loadTickets();
  };

  const goToDetail = (id: string) => {
    router.push({
      name: 'TicketDetail',
      params: { id },
    });
  };

  const quickFilterByTicket = (ticketNo: string) => {
    filters.keyword = ticketNo;
    loadTickets();
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新列表') {
      loadTickets();
      return;
    }
    if (action === '服务统计') {
      router.push({ name: 'TicketServiceStats' });
      return;
    }
    if (action === 'SLA 看板') {
      router.push({ name: 'TicketSla' });
    }
  };

  onMounted(() => {
    syncFiltersFromRoute();
    loadTickets();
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

  .alert-item + .alert-item,
  .note-item + .note-item {
    margin-top: 12px;
  }

  .note-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .note-text {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
  }
</style>
