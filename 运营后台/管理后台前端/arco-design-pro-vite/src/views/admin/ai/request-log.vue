<template>
  <div class="page">
    <PageHero
      title="请求记录"
      subtitle="AI Request Log"
      description="查看 AI 中转请求全量记录，可按客户端、状态、时间范围、模型、用户筛选并钻取到单条详情。"
      primary-action="查询"
      :actions="['查询', '重置', '仅失败', '工作流链路', '调用审计']"
      @action-click="handleHeroAction"
    />

    <a-card class="filter-card">
      <a-form :model="filters" layout="inline">
        <a-form-item field="keyword" label="关键字">
          <a-input
            v-model="filters.keyword"
            placeholder="Request ID / 业务 ID / 错误信息"
            allow-clear
            style="width: 220px"
          />
        </a-form-item>
        <a-form-item field="status" label="状态">
          <a-select v-model="filters.status" allow-clear style="width: 120px">
            <a-option value="succeeded">成功</a-option>
            <a-option value="failed">失败</a-option>
            <a-option value="started">进行中</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="client" label="客户端">
          <a-select
            v-model="filters.client"
            allow-clear
            style="width: 160px"
            placeholder="全部"
          >
            <a-option
              v-for="item in statistics.clientTypes"
              :key="item"
              :value="item"
            >
              {{ item }}
            </a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="modelName" label="模型">
          <a-select
            v-model="filters.modelName"
            allow-clear
            style="width: 200px"
            placeholder="全部"
          >
            <a-option
              v-for="item in statistics.modelNames"
              :key="item"
              :value="item"
            >
              {{ item }}
            </a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="bizModule" label="业务模块">
          <a-select
            v-model="filters.bizModule"
            allow-clear
            style="width: 160px"
            placeholder="全部"
          >
            <a-option
              v-for="item in statistics.bizModules"
              :key="item"
              :value="item"
            >
              {{ item }}
            </a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="userId" label="用户 ID">
          <a-input
            v-model="filters.userId"
            placeholder="精确匹配"
            allow-clear
            style="width: 180px"
          />
        </a-form-item>
        <a-form-item field="timeRange" label="时间范围">
          <a-radio-group
            v-model="filters.timePreset"
            type="button"
            size="small"
          >
            <a-radio value="1h">近 1h</a-radio>
            <a-radio value="24h">近 24h</a-radio>
            <a-radio value="7d">近 7 天</a-radio>
            <a-radio value="30d">近 30 天</a-radio>
            <a-radio value="all">全部</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item>
          <a-space>
            <a-button type="primary" :loading="loading" @click="onSearch">
              查询
            </a-button>
            <a-button @click="onReset">重置</a-button>
          </a-space>
        </a-form-item>
      </a-form>
    </a-card>

    <a-row :gutter="16" class="summary-row">
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">总请求</div>
          <div class="summary-value">{{ statistics.total }}</div>
          <div class="summary-sub">
            成功
            <span class="num-green">{{ statistics.successCount }}</span>
            · 失败
            <span class="num-red">{{ statistics.failedCount }}</span>
          </div>
        </a-card>
      </a-col>
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">失败率</div>
          <div
            class="summary-value"
            :style="{
              color: failureRate > 0.3 ? 'rgb(var(--red-6))' : undefined,
            }"
          >
            {{ (failureRate * 100).toFixed(1) }}%
          </div>
          <div class="summary-sub">
            {{ statistics.failedCount }} / {{ statistics.total }}
          </div>
        </a-card>
      </a-col>
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">平均延迟</div>
          <div class="summary-value">{{ statistics.avgLatencyMs }} ms</div>
          <div class="summary-sub">全量</div>
        </a-card>
      </a-col>
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">P95 延迟</div>
          <div class="summary-value">{{ statistics.p95LatencyMs }} ms</div>
          <div class="summary-sub">95% 请求优于该值</div>
        </a-card>
      </a-col>
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">总成本</div>
          <div class="summary-value"
            >¥{{ formatCost(statistics.totalCost) }}</div
          >
          <div class="summary-sub">基于 Platform 计费口径</div>
        </a-card>
      </a-col>
      <a-col :span="4">
        <a-card class="summary-card">
          <div class="summary-label">客户端</div>
          <div class="summary-value">{{ statistics.clientTypes.length }}</div>
          <div class="summary-sub">
            业务模块 {{ statistics.bizModules.length }} · 模型
            {{ statistics.modelNames.length }}
          </div>
        </a-card>
      </a-col>
    </a-row>

    <a-card>
      <a-table
        :columns="columns"
        :data="rows"
        :pagination="false"
        :loading="loading"
        row-key="requestId"
        stripe
        :row-class="() => 'clickable-row'"
        @row-click="handleRowClick"
      >
        <template #status="{ record }">
          <a-tag :color="statusColor(record.status)" size="small">
            {{ statusText(record.status) }}
          </a-tag>
        </template>
        <template #latency="{ record }">
          <span :class="latencyClass(record.latencyMs)">
            {{ record.latencyMs }} ms
          </span>
        </template>
        <template #tokens="{ record }">
          <span class="mono">
            {{ record.totalTokens || 0 }}
            <small class="muted">
              ({{ record.promptTokens || 0 }} +
              {{ record.completionTokens || 0 }})
            </small>
          </span>
        </template>
        <template #cost="{ record }">
          ¥{{ formatCost(record.estimatedCost) }}
        </template>
        <template #error="{ record }">
          <a-tooltip
            v-if="record.errorMessage"
            :content="record.errorMessage"
            position="tl"
          >
            <span class="err-text">{{
              record.errorPreview || record.errorMessage
            }}</span>
          </a-tooltip>
          <span v-else class="muted">—</span>
        </template>
        <template #createdAt="{ record }">
          {{ record.createdAt }}
        </template>
      </a-table>

      <div class="pager-row">
        <a-pagination
          :total="statistics.total"
          :current="filters.page"
          :page-size="filters.pageSize"
          :page-size-options="[10, 20, 50, 100]"
          show-total
          show-page-size
          @change="onPageChange"
          @page-size-change="onPageSizeChange"
        />
      </div>
    </a-card>

    <a-modal
      v-model:visible="detailDrawerVisible"
      title="请求详情"
      width="640px"
      :footer="false"
      :modal-style="{ borderRadius: '14px' }"
    >
      <a-spin :loading="detailLoading">
        <div v-if="detail" class="detail-wrap">
          <div class="detail-header">
            <a-space>
              <a-tag :color="statusColor(detail.status)" size="medium">
                {{ statusText(detail.status) }}
              </a-tag>
              <span class="muted">{{ detail.requestId }}</span>
              <a-button
                size="mini"
                @click="copyText(detail.requestId, 'Request ID')"
              >
                复制
              </a-button>
            </a-space>
          </div>

          <a-descriptions
            :column="2"
            bordered
            size="small"
            class="detail-table"
          >
            <a-descriptions-item label="客户端">{{
              detail.clientType
            }}</a-descriptions-item>
            <a-descriptions-item label="模型">{{
              detail.modelName || detail.modelPreset || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="Provider">{{
              detail.providerCode || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="是否流式">{{
              detail.stream ? '是' : '否'
            }}</a-descriptions-item>
            <a-descriptions-item label="用户 ID">{{
              detail.userId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="商户 ID">{{
              detail.merchantId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="店铺 ID">{{
              detail.shopId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="业务模块">{{
              detail.bizModule || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="业务 ID">{{
              detail.bizId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="工作流 Run">{{
              detail.workflowRunId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="节点">{{
              detail.nodeId || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="API Key">{{
              detail.apiKeyMasked || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="开始时间">{{
              detail.startedAt
            }}</a-descriptions-item>
            <a-descriptions-item label="结束时间">{{
              detail.finishedAt || '—'
            }}</a-descriptions-item>
            <a-descriptions-item label="延迟"
              >{{ detail.latencyMs }} ms</a-descriptions-item
            >
            <a-descriptions-item label="总 Tokens">{{
              detail.totalTokens
            }}</a-descriptions-item>
            <a-descriptions-item label="成本"
              >¥{{ formatCost(detail.estimatedCost) }}</a-descriptions-item
            >
          </a-descriptions>

          <div v-if="detail.errorMessage" class="detail-section">
            <div class="section-title">错误信息</div>
            <pre class="code-block error-block">{{ detail.errorMessage }}</pre>
          </div>

          <div class="detail-section">
            <div class="section-title">
              输出 payload
              <a-button
                size="mini"
                @click="
                  copyText(
                    detail.outputPayload
                      ? JSON.stringify(detail.outputPayload, null, 2)
                      : '',
                    '输出 payload'
                  )
                "
              >
                复制 JSON
              </a-button>
            </div>
            <pre class="code-block">{{
              detail.outputPayload
                ? JSON.stringify(detail.outputPayload, null, 2)
                : '(无输出 / 输出为空)'
            }}</pre>
          </div>
        </div>
      </a-spin>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    AdminAIRequestDetail,
    AdminAIRequestListItem,
    AdminAIRequestListResponse,
  } from '@/api/admin';
  import { getAdminAIRequestDetail, getAdminAIRequestList } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const router = useRouter();
  const loading = ref(false);
  const rows = ref<AdminAIRequestListItem[]>([]);
  const statistics = reactive<AdminAIRequestListResponse>({
    rows: [],
    total: 0,
    page: 1,
    pageSize: 20,
    totalPages: 0,
    successCount: 0,
    failedCount: 0,
    totalCost: '0',
    avgLatencyMs: 0,
    p95LatencyMs: 0,
    clientTypes: [],
    bizModules: [],
    modelNames: [],
  });

  const filters = reactive({
    keyword: '',
    status: '',
    client: '',
    modelName: '',
    bizModule: '',
    userId: '',
    timePreset: '24h' as '1h' | '24h' | '7d' | '30d' | 'all',
    page: 1,
    pageSize: 20,
  });

  const failureRate = computed(() => {
    if (!statistics.total) return 0;
    return statistics.failedCount / statistics.total;
  });

  const columns = [
    { title: 'Request ID', dataIndex: 'requestId', width: 200, ellipsis: true },
    {
      title: '客户端',
      dataIndex: 'clientType',
      width: 110,
    },
    { title: '用户', dataIndex: 'userId', width: 110, ellipsis: true },
    { title: '业务模块', dataIndex: 'bizModule', width: 130 },
    {
      title: '模型',
      dataIndex: 'modelName',
      width: 180,
      ellipsis: true,
    },
    {
      title: '状态',
      slotName: 'status',
      width: 80,
    },
    {
      title: '延迟',
      slotName: 'latency',
      width: 100,
    },
    {
      title: 'Tokens',
      slotName: 'tokens',
      width: 150,
    },
    {
      title: '成本',
      slotName: 'cost',
      width: 100,
    },
    {
      title: '错误',
      slotName: 'error',
      width: 240,
      ellipsis: true,
    },
    {
      title: '时间',
      slotName: 'createdAt',
      width: 160,
    },
  ];

  const detailDrawerVisible = ref(false);
  const detailLoading = ref(false);
  const detail = ref<AdminAIRequestDetail | null>(null);

  function resolveTimeRange(
    preset: string
  ): { from: string; to: string } | null {
    if (preset === 'all') return null;
    const now = Date.now();
    let fromMs = now;
    if (preset === '1h') fromMs = now - 60 * 60 * 1000;
    else if (preset === '24h') fromMs = now - 24 * 60 * 60 * 1000;
    else if (preset === '7d') fromMs = now - 7 * 24 * 60 * 60 * 1000;
    else if (preset === '30d') fromMs = now - 30 * 24 * 60 * 60 * 1000;
    else return null;
    return {
      from: new Date(fromMs).toISOString(),
      to: new Date(now).toISOString(),
    };
  }

  function buildListParams() {
    const params: Record<string, string | number> = {
      page: filters.page,
      pageSize: filters.pageSize,
    };
    if (filters.keyword.trim()) params.keyword = filters.keyword.trim();
    if (filters.status) params.status = filters.status;
    if (filters.client) params.client = filters.client;
    if (filters.modelName) params.modelName = filters.modelName;
    if (filters.bizModule) params.bizModule = filters.bizModule;
    if (filters.userId.trim()) params.userId = filters.userId.trim();
    const range = resolveTimeRange(filters.timePreset);
    if (range) {
      params.timeFrom = range.from;
      params.timeTo = range.to;
    }
    return params;
  }

  async function loadRequests() {
    loading.value = true;
    try {
      const { data } = await getAdminAIRequestList(buildListParams());
      rows.value = data.rows || [];
      statistics.rows = data.rows;
      statistics.total = data.total;
      statistics.page = data.page;
      statistics.pageSize = data.pageSize;
      statistics.totalPages = data.totalPages;
      statistics.successCount = data.successCount;
      statistics.failedCount = data.failedCount;
      statistics.totalCost = data.totalCost || '0';
      statistics.avgLatencyMs = data.avgLatencyMs;
      statistics.p95LatencyMs = data.p95LatencyMs;
      statistics.clientTypes = data.clientTypes || [];
      statistics.bizModules = data.bizModules || [];
      statistics.modelNames = data.modelNames || [];
    } catch (error) {
      Message.error((error as Error).message || '请求记录加载失败');
    } finally {
      loading.value = false;
    }
  }

  function onSearch() {
    filters.page = 1;
    loadRequests().catch(() => undefined);
  }

  function onReset() {
    filters.keyword = '';
    filters.status = '';
    filters.client = '';
    filters.modelName = '';
    filters.bizModule = '';
    filters.userId = '';
    filters.timePreset = '24h';
    filters.page = 1;
    loadRequests().catch(() => undefined);
  }

  function onPageChange(page: number) {
    filters.page = page;
    loadRequests().catch(() => undefined);
  }

  function onPageSizeChange(pageSize: number) {
    filters.pageSize = pageSize;
    filters.page = 1;
    loadRequests().catch(() => undefined);
  }

  function handleHeroAction(action: string) {
    if (action === '查询') {
      onSearch();
      return;
    }
    if (action === '重置') {
      onReset();
      return;
    }
    if (action === '仅失败') {
      filters.status = 'failed';
      onSearch();
      return;
    }
    if (action === '工作流链路') {
      router.push({ name: 'WorkflowRun' });
      return;
    }
    if (action === '调用审计') {
      router.push({ name: 'AiAudit' });
    }
  }

  async function handleRowClick(record: Record<string, unknown>) {
    const { requestId } = record as unknown as AdminAIRequestListItem;
    if (!requestId) return;
    detail.value = null;
    detailDrawerVisible.value = true;
    detailLoading.value = true;
    try {
      const { data } = await getAdminAIRequestDetail(requestId);
      detail.value = data;
    } catch (error) {
      Message.error((error as Error).message || '请求详情加载失败');
      detailDrawerVisible.value = false;
    } finally {
      detailLoading.value = false;
    }
  }

  function statusText(status: string): string {
    if (status === 'succeeded') return '成功';
    if (status === 'failed') return '失败';
    if (status === 'started') return '进行中';
    return status || '—';
  }

  function statusColor(status: string): string {
    if (status === 'succeeded') return 'green';
    if (status === 'failed') return 'red';
    if (status === 'started') return 'blue';
    return 'gray';
  }

  function latencyClass(ms: number): string {
    if (ms >= 8000) return 'num-red';
    if (ms >= 3000) return 'num-orange';
    return 'num-green';
  }

  function formatCost(raw?: string | number): string {
    if (raw === null || raw === undefined || raw === '') return '0.000000';
    const value = typeof raw === 'number' ? raw : parseFloat(String(raw));
    if (Number.isNaN(value)) return String(raw);
    if (value === 0) return '0.000000';
    if (value >= 1) return value.toFixed(4);
    return value.toFixed(6);
  }

  function copyText(text: string, label: string) {
    if (!text) {
      Message.warning(`${label}为空`);
      return;
    }
    if (navigator?.clipboard?.writeText) {
      navigator.clipboard
        .writeText(text)
        .then(() => Message.success(`${label}已复制`))
        .catch(() => Message.error('复制失败，请手动复制'));
    } else {
      Message.error('当前环境不支持自动复制');
    }
  }

  onMounted(() => {
    loadRequests().catch(() => undefined);
  });
</script>

<style scoped>
  .filter-card {
    margin-bottom: 16px;
  }
  .summary-row {
    margin-bottom: 16px;
  }
  .summary-card {
    height: 100%;
  }
  .summary-label {
    color: var(--color-text-3);
    font-size: 13px;
  }
  .summary-value {
    font-size: 26px;
    font-weight: 600;
    margin-top: 4px;
    font-family: 'JetBrains Mono', Consolas, monospace;
  }
  .summary-sub {
    color: var(--color-text-2);
    font-size: 12px;
    margin-top: 4px;
  }
  .mono {
    font-family: 'JetBrains Mono', Consolas, monospace;
  }
  .muted {
    color: var(--color-text-3);
  }
  .num-green {
    color: rgb(var(--green-6));
    font-weight: 600;
  }
  .num-red {
    color: rgb(var(--red-6));
    font-weight: 600;
  }
  .num-orange {
    color: rgb(var(--orange-6));
    font-weight: 600;
  }
  .err-text {
    color: rgb(var(--red-6));
  }
  .clickable-row {
    cursor: pointer;
  }
  .pager-row {
    display: flex;
    justify-content: flex-end;
    margin-top: 16px;
  }
  .detail-wrap {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .detail-header {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .detail-table {
    margin-top: 4px;
  }
  .detail-section {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .section-title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    color: var(--color-text-2);
    font-size: 13px;
    font-weight: 600;
  }
  .code-block {
    background: var(--color-fill-2);
    border-radius: 6px;
    padding: 10px 12px;
    font-family: 'JetBrains Mono', Consolas, monospace;
    font-size: 12px;
    line-height: 1.6;
    max-height: 320px;
    overflow: auto;
    white-space: pre-wrap;
    word-break: break-word;
    margin: 0;
  }
  .error-block {
    color: rgb(var(--red-6));
    background: rgb(var(--red-1));
  }
</style>
