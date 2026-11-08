<template>
  <div class="workflow-run-log-page">
    <PageHero
      title="工作流运行日志"
      subtitle="Workflow Run Log"
      description="查看工作流运行结果、节点级执行链路、失败原因与最终输出，便于 Agent 技术部做发布后监控和问题排查。"
      :actions="['刷新']"
      @action-click="loadData"
    />

    <MetricGrid :items="metrics" class="section-gap" />

    <a-card :bordered="false" class="section-gap" title="运行筛选">
      <a-space wrap size="large">
        <a-select
          v-model="filters.workflowId"
          allow-clear
          placeholder="按工作流筛选"
          style="width: 260px"
        >
          <a-option v-for="item in workflowOptions" :key="item.id" :value="item.id">
            {{ item.workflowName }}
          </a-option>
        </a-select>
        <a-select
          v-model="filters.status"
          allow-clear
          placeholder="按状态筛选"
          style="width: 180px"
        >
          <a-option value="succeeded">succeeded</a-option>
          <a-option value="failed">failed</a-option>
          <a-option value="running">running</a-option>
        </a-select>
        <a-input
          v-model="filters.shopId"
          placeholder="按店铺 ID 筛选"
          style="width: 220px"
          @press-enter="loadRunList"
        />
        <a-button type="primary" :loading="loading" @click="loadRunList">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-card :bordered="false" class="section-gap" title="运行列表">
      <a-table
        :loading="loading"
        :columns="columns"
        :data="rows"
        row-key="id"
        :pagination="{ pageSize: 10 }"
      >
        <template #workflow="{ record }">
          <div class="main-cell">{{ record.workflowName }}</div>
          <div class="sub-cell">
            {{ record.versionNo || '-' }} / {{ record.workflowId || '-' }}
          </div>
        </template>
        <template #business="{ record }">
          <div class="main-cell">{{ record.bizModule || '-' }}</div>
          <div class="sub-cell">
            {{ record.businessEntryCode || '-' }} / {{ record.bizId || '-' }}
          </div>
        </template>
        <template #scope="{ record }">
          <div class="main-cell">商户 {{ record.merchantId || '-' }}</div>
          <div class="sub-cell">店铺 {{ record.shopId || '-' }}</div>
        </template>
        <template #status="{ record }">
          <a-tag :color="getStatusColor(record.status)">
            {{ record.status }}
          </a-tag>
        </template>
        <template #time="{ record }">
          <div class="main-cell">{{ record.startedAt || '-' }}</div>
          <div class="sub-cell">{{ record.finishedAt || '进行中' }}</div>
        </template>
        <template #actions="{ record }">
          <a-link @click="openDetail(record.id)">查看详情</a-link>
        </template>
      </a-table>
    </a-card>

    <a-modal
      :visible="detailVisible"
      :width="880"
      title="运行详情"
      unmount-on-close
      :modal-style="{ borderRadius: '14px' }"
      @cancel="closeDetail"
    >
      <div v-if="detailLoading" class="drawer-state">
        <a-spin />
      </div>
      <a-empty
        v-else-if="!selectedRun"
        class="drawer-state"
        description="未找到运行详情"
      />
      <template v-else>
        <a-descriptions :column="2" layout="inline-horizontal" bordered>
          <a-descriptions-item label="运行 ID">
            {{ selectedRun.id }}
          </a-descriptions-item>
          <a-descriptions-item label="请求 ID">
            {{ selectedRun.requestId || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="工作流">
            {{ selectedRun.workflowName }} / {{ selectedRun.versionNo }}
          </a-descriptions-item>
          <a-descriptions-item label="状态">
            <a-tag :color="getStatusColor(selectedRun.status)">
              {{ selectedRun.status }}
            </a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="业务入口">
            {{ selectedRun.businessEntryCode || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="业务模块">
            {{ selectedRun.bizModule || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="商户 / 店铺">
            {{ selectedRun.merchantId || '-' }} / {{ selectedRun.shopId || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="Token / 成本">
            {{ selectedRun.totalTokens || 0 }} / {{ selectedRun.totalCost || '0' }}
          </a-descriptions-item>
          <a-descriptions-item label="开始时间">
            {{ selectedRun.startedAt || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="结束时间">
            {{ selectedRun.finishedAt || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :span="2" label="错误信息">
            {{ selectedRun.errorMessage || '无' }}
          </a-descriptions-item>
        </a-descriptions>

        <a-card :bordered="false" class="section-gap-sm" title="节点执行链路">
          <a-table
            :columns="nodeColumns"
            :data="selectedRun.nodes || []"
            row-key="id"
            :pagination="false"
            size="small"
          >
            <template #node="{ record }">
              <div class="main-cell">{{ record.nodeCode }}</div>
              <div class="sub-cell">{{ record.nodeType }}</div>
            </template>
            <template #nodeStatus="{ record }">
              <a-tag :color="getStatusColor(record.status)">
                {{ record.status }}
              </a-tag>
            </template>
            <template #latency="{ record }">
              {{ formatLatency(record.latencyMs) }}
            </template>
            <template #nodeCost="{ record }">
              {{ record.costAmount || '0' }}
            </template>
          </a-table>
        </a-card>

        <a-grid :cols="24" :col-gap="16" class="section-gap-sm">
          <a-grid-item :span="12">
            <a-card :bordered="false" title="运行输入">
              <pre class="json-block">{{ formatJson(selectedRun.inputJson) }}</pre>
            </a-card>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-card :bordered="false" title="运行输出">
              <pre class="json-block">{{ formatJson(selectedRun.outputJson) }}</pre>
            </a-card>
          </a-grid-item>
        </a-grid>
      </template>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import type {
    WorkflowListItem,
    WorkflowRunDetailResponse,
    WorkflowRunListItem,
  } from '@/api/admin';
  import {
    getWorkflowDetail,
    getWorkflowList,
    getWorkflowRunDetail,
    getWorkflowRunList,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const loading = ref(false);
  const detailLoading = ref(false);
  const detailVisible = ref(false);
  const rows = ref<WorkflowRunListItem[]>([]);
  const selectedRun = ref<WorkflowRunDetailResponse | null>(null);
  const workflowOptions = ref<WorkflowListItem[]>([]);
  const filters = reactive({
    workflowId: '',
    status: '',
    shopId: '',
  });

  const columns = computed<TableColumnData[]>(() => [
    { title: '工作流', dataIndex: 'workflow', slotName: 'workflow' },
    { title: '业务信息', dataIndex: 'business', slotName: 'business' },
    { title: '作用域', dataIndex: 'scope', slotName: 'scope', width: 220 },
    { title: '状态', dataIndex: 'status', slotName: 'status', width: 120 },
    { title: '执行时间', dataIndex: 'time', slotName: 'time', width: 220 },
    { title: '操作', dataIndex: 'actions', slotName: 'actions', width: 100 },
  ]);

  const nodeColumns: TableColumnData[] = [
    { title: '步骤', dataIndex: 'stepNo', width: 72 },
    { title: '节点', dataIndex: 'node', slotName: 'node' },
    { title: '状态', dataIndex: 'status', slotName: 'nodeStatus', width: 120 },
    { title: '耗时', dataIndex: 'latency', slotName: 'latency', width: 120 },
    { title: '成本', dataIndex: 'nodeCost', slotName: 'nodeCost', width: 120 },
    { title: '错误', dataIndex: 'errorMessage', ellipsis: true, tooltip: true },
  ];

  const metrics = computed(() => {
    const total = rows.value.length;
    const succeeded = rows.value.filter((item) => item.status === 'succeeded').length;
    const failed = rows.value.filter((item) => item.status === 'failed').length;
    const running = rows.value.filter((item) => item.status === 'running').length;
    return [
      {
        label: '运行总数',
        value: String(total),
        hint: '当前筛选结果中的运行记录数',
      },
      {
        label: '成功运行',
        value: String(succeeded),
        hint: '状态为 succeeded 的运行实例',
      },
      {
        label: '失败运行',
        value: String(failed),
        hint: '可继续进入详情查看失败节点和错误信息',
      },
      {
        label: '运行中',
        value: String(running),
        hint: '仍在执行的工作流运行实例',
      },
    ];
  });

  const getStatusColor = (status: string) => {
    if (status === 'succeeded') return 'green';
    if (status === 'failed') return 'red';
    if (status === 'running') return 'arcoblue';
    return 'gray';
  };

  const formatLatency = (value?: number) => {
    if (!value) return '0 ms';
    if (value < 1000) return `${value} ms`;
    return `${(value / 1000).toFixed(2)} s`;
  };

  const formatJson = (value: Record<string, unknown> | undefined) =>
    JSON.stringify(value || {}, null, 2);

  const loadWorkflowOptions = async () => {
    const { data } = await getWorkflowList();
    workflowOptions.value = data.rows || [];
  };

  const loadRunList = async () => {
    loading.value = true;
    try {
      const { data } = await getWorkflowRunList(filters);
      rows.value = data.rows || [];
    } catch (error) {
      Message.error('加载工作流运行日志失败');
    } finally {
      loading.value = false;
    }
  };

  const loadData = async () => {
    try {
      await Promise.all([loadWorkflowOptions(), loadRunList()]);
    } catch (error) {
      Message.error('刷新工作流运行日志失败');
    }
  };

  const resetFilters = () => {
    filters.workflowId = '';
    filters.status = '';
    filters.shopId = '';
    loadRunList();
  };

  const openDetail = async (id: string) => {
    detailVisible.value = true;
    detailLoading.value = true;
    selectedRun.value = null;
    try {
      const { data } = await getWorkflowRunDetail(id);
      selectedRun.value = data;
      if (data.workflowId) {
        const matched = workflowOptions.value.find((item) => item.id === data.workflowId);
        if (!matched) {
          const workflowDetail = await getWorkflowDetail(data.workflowId);
          workflowOptions.value = [
            ...workflowOptions.value,
            {
              id: workflowDetail.data.id,
              workflowCode: workflowDetail.data.workflowCode,
              bizModule: workflowDetail.data.bizModule,
              requestType: workflowDetail.data.requestType,
              workflowName: workflowDetail.data.workflowName,
              category: workflowDetail.data.category,
              version: workflowDetail.data.version,
              runtime: workflowDetail.data.runtime,
              status: workflowDetail.data.status,
              matchPriority: workflowDetail.data.matchPriority,
            },
          ];
        }
      }
    } catch (error) {
      detailVisible.value = false;
      Message.error('加载运行详情失败');
    } finally {
      detailLoading.value = false;
    }
  };

  const closeDetail = () => {
    detailVisible.value = false;
    selectedRun.value = null;
  };

  onMounted(loadData);
</script>

<style scoped lang="less">
  .section-gap {
    margin-top: 16px;
  }

  .section-gap-sm {
    margin-top: 12px;
  }

  .main-cell {
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .drawer-state {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 260px;
  }

  .json-block {
    margin: 0;
    overflow: auto;
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-2);
    color: var(--color-text-2);
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-all;
  }
</style>
