<template>
  <div class="page">
    <PageHero
      title="客户端采集日志"
      subtitle="Client Sync Logs"
      description="Windows 数据采集助手上报的采集/上传运行日志（异步同步到服务器）。可用于排查客户端采集失败、上传异常、商家后台登录等问题。"
      primary-action="刷新"
      :actions="['刷新', '导出']"
      @action-click="handleHeroAction"
    />

    <a-card :bordered="false" class="section-card section-gap">
      <a-space wrap size="large" class="filter-bar">
        <a-input
          v-model="filters.userId"
          placeholder="按用户 ID（商户账号）筛选"
          style="width: 200px"
          allow-clear
          @press-enter="loadLogs"
        />
        <a-select
          v-model="filters.level"
          allow-clear
          placeholder="按级别筛选"
          style="width: 130px"
        >
          <a-option value="info">info</a-option>
          <a-option value="warn">warn</a-option>
          <a-option value="error">error</a-option>
          <a-option value="success">success</a-option>
        </a-select>
        <a-select
          v-model="filters.channel"
          allow-clear
          placeholder="按来源筛选"
          style="width: 150px"
        >
          <a-option value="collect">collect</a-option>
          <a-option value="collect_flow">collect_flow</a-option>
          <a-option value="collect_script">collect_script</a-option>
        </a-select>
        <a-range-picker
          v-model="filters.dateRange"
          :placeholder="['开始日期', '结束日期']"
          style="width: 260px"
          :shortcuts="dateShortcuts"
          @change="onDateChange"
        />
        <a-button type="primary" :loading="loading" @click="loadLogs">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>

      <a-table
        class="data-table"
        :bordered="false"
        :columns="columns"
        :data="rows"
        row-key="id"
        :loading="loading"
        :pagination="pagination"
        :scroll="{ x: 1200 }"
        @page-change="onPageChange"
        @page-size-change="onPageSizeChange"
      >
        <template #time="{ record }">
          {{ formatTime(record.createdAt) }}
        </template>
        <template #account="{ record }">
          <div class="main-cell">{{ record.userId || '-' }}</div>
          <div class="sub-cell">商户 {{ record.merchantId || '-' }}</div>
        </template>
        <template #level="{ record }">
          <a-tag :color="levelColor(record.level)">
            {{ record.level || 'info' }}
          </a-tag>
        </template>
        <template #channel="{ record }">
          <a-tag color="gray">{{ record.channel || 'collect' }}</a-tag>
        </template>
        <template #message="{ record }">
          <span
            class="msg-cell"
            :title="record.message"
            @click="openDetail(record)"
          >
            {{ record.message }}
          </span>
        </template>
        <template #action="{ record }">
          <a-button size="mini" type="text" @click="openDetail(record)">
            查看
          </a-button>
        </template>
      </a-table>
    </a-card>

    <!-- 日志详情弹窗 -->
    <a-modal
      :width="720"
      title="日志详情"
      :visible="detailVisible"
      :footer="false"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="detailVisible = false"
    >
      <a-descriptions v-if="detail" :column="2" bordered size="small">
        <a-descriptions-item label="用户 / 商户 ID">
          {{ detail.userId || '-' }} / {{ detail.merchantId || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="级别">
          <a-tag :color="levelColor(detail.level)">{{ detail.level }}</a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="来源（channel）">
          {{ detail.channel || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="运行标识 runId">
          {{ detail.runId || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="客户端版本">
          {{ detail.clientVersion || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="上报时间">
          {{ formatTime(detail.createdAt) }}
        </a-descriptions-item>
        <a-descriptions-item label="日志内容" :span="2">
          <pre class="msg-pre">{{ detail.message }}</pre>
        </a-descriptions-item>
      </a-descriptions>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import { getAdminClientLogs, type ClientLogItem } from '@/api/admin';

  const loading = ref(false);
  const rows = ref<ClientLogItem[]>([]);
  const total = ref(0);
  const current = ref(1);
  const pageSize = ref(50);

  const filters = reactive<{
    userId?: string;
    level?: string;
    channel?: string;
    dateRange?: string[];
  }>({
    userId: '',
    level: undefined,
    channel: undefined,
    dateRange: undefined,
  });

  // a-range-picker 变更回调：值为 [start, end]，统一规范化为 YYYY-MM-DD 便于后端按天过滤
  const onDateChange = (value: unknown) => {
    const arr = Array.isArray(value) ? value : [];
    if (arr.length !== 2) {
      filters.dateRange = undefined;
      return;
    }
    filters.dateRange = arr.map((v) => dayjs(v as string).format('YYYY-MM-DD'));
  };

  const detailVisible = ref(false);
  const detail = ref<ClientLogItem | null>(null);

  // 供 a-date-picker 使用的快捷时间范围标签
  const dateShortcuts = [
    {
      label: '今天',
      value: () => [
        `${dayjs().format('YYYY-MM-DD')}`,
        `${dayjs().format('YYYY-MM-DD')}`,
      ],
    },
    {
      label: '近 7 天',
      value: () => [
        `${dayjs().subtract(6, 'day').format('YYYY-MM-DD')}`,
        `${dayjs().format('YYYY-MM-DD')}`,
      ],
    },
    {
      label: '近 30 天',
      value: () => [
        `${dayjs().subtract(29, 'day').format('YYYY-MM-DD')}`,
        `${dayjs().format('YYYY-MM-DD')}`,
      ],
    },
  ];

  const pagination = computed(() => ({
    showTotal: true,
    total: total.value,
    current: current.value,
    pageSize: pageSize.value,
    showPageSize: true,
    pageSizeOptions: [20, 50, 100],
  }));

  const columns: TableColumnData[] = [
    { title: '上报时间', slotName: 'time', width: 160 },
    { title: '用户 / 商户', slotName: 'account', width: 180 },
    { title: '级别', slotName: 'level', width: 90 },
    { title: '来源', slotName: 'channel', width: 130 },
    { title: '日志内容', slotName: 'message' },
    { title: '操作', slotName: 'action', width: 80, fixed: 'right' },
  ];

  function formatTime(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : value;
  }

  function levelColor(level?: string) {
    if (level === 'error' || level === 'failed') return 'red';
    if (level === 'warn') return 'orange';
    if (level === 'success') return 'green';
    return 'gray';
  }

  function buildParams() {
    const range = filters.dateRange || [];
    return {
      userId: filters.userId?.trim() || undefined,
      level: filters.level || undefined,
      channel: filters.channel || undefined,
      from: range[0] || undefined,
      to: range[1] || undefined,
      page: current.value,
      pageSize: pageSize.value,
    };
  }

  const loadLogs = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminClientLogs(buildParams());
      rows.value = data.list || [];
      total.value = data.total || 0;
    } catch (error) {
      Message.error((error as Error).message || '客户端日志加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.userId = '';
    filters.level = undefined;
    filters.channel = undefined;
    filters.dateRange = undefined;
    current.value = 1;
    loadLogs();
  };

  const onPageChange = (page: number) => {
    current.value = page;
    loadLogs();
  };

  const onPageSizeChange = (size: number) => {
    pageSize.value = size;
    current.value = 1;
    loadLogs();
  };

  const openDetail = (record: ClientLogItem) => {
    detail.value = record;
    detailVisible.value = true;
  };

  // 简单导出当前查询结果为 CSV，便于管理员离线分析
  const exportCsv = () => {
    const header = [
      '上报时间',
      '用户ID',
      '商户ID',
      '级别',
      '来源',
      'runId',
      '客户端版本',
      '日志内容',
    ];
    const lines = rows.value.map((r) =>
      [
        formatTime(r.createdAt),
        r.userId,
        r.merchantId,
        r.level,
        r.channel,
        r.runId,
        r.clientVersion,
        `"${String(r.message || '').replace(/"/g, '""')}"`,
      ].join(',')
    );
    const content = [header.join(','), ...lines].join('\r\n');
    const blob = new Blob([`\uFEFF${content}`], {
      type: 'text/csv;charset=utf-8;',
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `client-logs-${dayjs().format('YYYYMMDD-HHmmss')}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新') {
      loadLogs();
    } else if (action === '导出') {
      exportCsv();
    }
  };

  onMounted(() => {
    loadLogs();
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
    border-radius: 12px;
  }

  .filter-bar {
    margin-bottom: 16px;
  }

  .data-table {
    margin-top: 8px;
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

  .msg-cell {
    display: block;
    color: var(--color-text-2);
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 560px;
  }

  .msg-pre {
    margin: 0;
    padding: 10px;
    background: var(--color-fill-2);
    border-radius: 6px;
    font-size: 12px;
    overflow: auto;
    color: var(--color-text-2);
    white-space: pre-wrap;
    word-break: break-all;
    max-height: 320px;
  }
</style>
