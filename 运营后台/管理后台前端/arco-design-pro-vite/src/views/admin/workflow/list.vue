<template>
  <div class="workflow-list-page">
    <PageHero
      title="工作流中心"
      subtitle="Workflow Center"
      description="管理员可在这里统一完成工作流定义、查询、跳转设计、版本治理和测试入口管理。"
      primary-action="新建工作流"
      :actions="['新建工作流', '运行日志', '节点模板', '刷新']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" class="section-gap" />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="18">
        <a-card :bordered="false" title="工作流列表">
          <a-space wrap size="large" class="section-gap-sm">
            <a-input
              v-model="filters.keyword"
              placeholder="搜索工作流名称 / 分类 / 版本"
              style="width: 280px"
              @press-enter="loadData"
            />
            <a-select
              v-model="filters.status"
              allow-clear
              placeholder="按状态筛选"
              style="width: 180px"
            >
              <a-option value="已发布">已发布</a-option>
              <a-option value="待发布">待发布</a-option>
              <a-option value="测试中">测试中</a-option>
              <a-option value="失败告警">失败告警</a-option>
            </a-select>
            <a-button type="primary" :loading="loading" @click="loadData">
              查询
            </a-button>
            <a-button @click="resetFilters">重置</a-button>
          </a-space>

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
                {{ record.workflowCode || '-' }} / {{ record.category || '-' }}
              </div>
            </template>
            <template #match="{ record }">
              <div class="main-cell">
                {{ record.bizModule || '-' }} / {{ record.requestType || '-' }}
              </div>
              <div class="sub-cell"
                >优先级 {{ record.matchPriority || 100 }}</div
              >
            </template>
            <template #status="{ record }">
              <a-tag :color="getStatusColor(record.status)">
                {{ record.status }}
              </a-tag>
            </template>
            <template #runtime="{ record }">
              <div class="main-cell">{{ record.version || '-' }}</div>
              <div class="sub-cell">{{ record.runtime || '-' }}</div>
            </template>
            <template #apiKey="{ record }">
              <template v-if="record.apiKeyId">
                <div class="main-cell">{{
                  record.apiKeyName || record.apiKeyId
                }}</div>
                <div class="sub-cell">
                  {{ record.providerCode || '-' }} ·
                  {{ record.apiKeyMasked || '-' }}
                </div>
              </template>
              <span v-else class="sub-cell">未绑定</span>
            </template>
            <template #actions="{ record }">
              <a-space>
                <a-link @click="goDetail(record.id)">设计</a-link>
                <a-link @click="goVersion(record.id)">版本</a-link>
                <a-link @click="goTest(record.id)">测试</a-link>
                <a-link status="danger" @click="handleDelete(record)">
                  删除
                </a-link>
              </a-space>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="6">
        <a-card :bordered="false" title="治理提醒">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in governance"
              :key="item.label"
              class="summary-item"
            >
              <div class="summary-title">{{ item.label }}</div>
              <div class="summary-text">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      v-model:visible="createVisible"
      title="新建工作流"
      :on-before-ok="handleCreateWorkflow"
    >
      <a-form :model="createForm" layout="vertical">
        <a-form-item field="workflowName" label="工作流名称">
          <a-input v-model="createForm.workflowName" />
        </a-form-item>
        <a-form-item field="workflowCode" label="工作流编码">
          <a-input v-model="createForm.workflowCode" />
        </a-form-item>
        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-form-item field="bizModule" label="业务模块">
              <a-input v-model="createForm.bizModule" placeholder="analysis" />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="requestType" label="请求类型">
              <a-input
                v-model="createForm.requestType"
                placeholder="shop_operation_report"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="category" label="分类">
              <a-input v-model="createForm.category" placeholder="analysis" />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="matchPriority" label="匹配优先级">
              <a-input-number
                v-model="createForm.matchPriority"
                :min="1"
                :step="10"
                style="width: 100%"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="24">
            <a-form-item
              field="apiKeyId"
              label="绑定 AI API Key（可选）"
              extra="绑定后，本工作流所有节点将强制使用该 Key 执行，不再走池轮换"
            >
              <a-select
                v-model="createForm.apiKeyId"
                allow-clear
                placeholder="暂不绑定，按默认池轮换"
                :loading="loadingApiKeys"
                @popup-visible-change="handleCreateApiKeyPopup"
                @change="handleCreateApiKeyChange"
              >
                <a-option
                  v-for="item in availableApiKeys"
                  :key="item.id"
                  :value="item.id"
                  :disabled="!item.isActive"
                >
                  <div class="api-key-option">
                    <div class="api-key-name">
                      {{ item.keyName || item.id }}
                      <a-tag
                        v-if="!item.isActive"
                        size="small"
                        color="red"
                        style="margin-left: 6px"
                      >
                        已停用
                      </a-tag>
                    </div>
                    <div class="api-key-meta">
                      {{ item.providerCode }} · {{ item.maskedKey }}
                      <span v-if="item.defaultModel">
                        · {{ item.defaultModel }}</span
                      >
                    </div>
                  </div>
                </a-option>
                <template #empty>
                  <div class="api-key-empty">
                    暂无 API Key，请前往 AI 中转 → API Key 治理 创建
                  </div>
                </template>
              </a-select>
              <div v-if="createForm.apiKeyId" class="api-key-hint">
                当前绑定供应商：<strong>{{
                  createForm.providerCode || '-'
                }}</strong>
              </div>
            </a-form-item>
          </a-grid-item>
        </a-grid>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message, Modal } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type { TableColumnData } from '@arco-design/web-vue';
  import type { WorkflowListItem, WorkflowAvailableAPIKey } from '@/api/admin';
  import {
    createWorkflow,
    deleteWorkflow,
    getAdminAIProviderAPIKeys,
    getWorkflowList,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const router = useRouter();
  const loading = ref(false);
  const loadingApiKeys = ref(false);
  const createVisible = ref(false);
  const metrics = ref<{ label: string; value: string; hint: string }[]>([]);
  const rows = ref<WorkflowListItem[]>([]);
  const governance = ref<{ label: string; content: string }[]>([]);
  const availableApiKeys = ref<WorkflowAvailableAPIKey[]>([]);
  const filters = reactive({
    keyword: '',
    status: '',
  });
  const createForm = reactive({
    workflowCode: '',
    bizModule: 'analysis',
    requestType: '',
    workflowName: '',
    category: 'analysis',
    matchPriority: 100,
    apiKeyId: '',
    providerCode: '',
  });

  const loadAvailableApiKeys = async () => {
    if (loadingApiKeys.value) return;
    loadingApiKeys.value = true;
    try {
      const { data } = await getAdminAIProviderAPIKeys({
        isActive: 'all',
      });
      availableApiKeys.value = (data.rows || []).map((row) => ({
        id: row.id,
        providerCode: row.providerCode,
        keyName: row.keyName,
        maskedKey: row.maskedKey,
        defaultModel: row.defaultModelName || '',
        isActive: row.isActive,
      }));
    } catch (error) {
      availableApiKeys.value = [];
    } finally {
      loadingApiKeys.value = false;
    }
  };

  const handleCreateApiKeyPopup = (visible: boolean) => {
    if (visible) {
      loadAvailableApiKeys();
    }
  };

  const handleCreateApiKeyChange = (value: unknown) => {
    const keyId = typeof value === 'string' ? value : '';
    if (!keyId) {
      createForm.providerCode = '';
      return;
    }
    const matched = availableApiKeys.value.find((item) => item.id === keyId);
    createForm.providerCode = matched ? matched.providerCode : '';
  };

  const columns = computed<TableColumnData[]>(() => [
    { title: '工作流', dataIndex: 'workflow', slotName: 'workflow' },
    { title: '匹配规则', dataIndex: 'match', slotName: 'match' },
    { title: '状态', dataIndex: 'status', slotName: 'status', width: 120 },
    { title: '版本 / 运行态', dataIndex: 'runtime', slotName: 'runtime' },
    {
      title: '绑定 API Key',
      dataIndex: 'apiKey',
      slotName: 'apiKey',
      width: 220,
    },
    { title: '操作', dataIndex: 'actions', slotName: 'actions', width: 220 },
  ]);

  const loadData = async () => {
    loading.value = true;
    try {
      const { data } = await getWorkflowList(filters);
      metrics.value = data.metrics || [];
      rows.value = data.rows || [];
      governance.value = data.governance || [];
    } catch (error) {
      Message.error('加载工作流列表失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.status = '';
    loadData();
  };

  const resetCreateForm = () => {
    createForm.workflowCode = '';
    createForm.bizModule = 'analysis';
    createForm.requestType = '';
    createForm.workflowName = '';
    createForm.category = 'analysis';
    createForm.matchPriority = 100;
    createForm.apiKeyId = '';
    createForm.providerCode = '';
  };

  const handleCreateWorkflow = async () => {
    try {
      await createWorkflow(createForm);
      Message.success('工作流已创建');
      createVisible.value = false;
      resetCreateForm();
      await loadData();
      return true;
    } catch (error) {
      Message.error('创建工作流失败');
      return false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '新建工作流') {
      createVisible.value = true;
      return;
    }
    if (action === '运行日志') {
      router.push('/workflow/run-log');
      return;
    }
    if (action === '节点模板') {
      router.push('/workflow/node-template');
      return;
    }
    loadData();
  };

  const goDetail = (id: string) => {
    router.push(`/workflow/${id}`);
  };

  const goVersion = (id: string) => {
    router.push(`/workflow/${id}/version`);
  };

  const goTest = (id: string) => {
    router.push(`/workflow/${id}/test`);
  };

  const handleDelete = (record: WorkflowListItem) => {
    Modal.confirm({
      title: '删除工作流',
      content: `确认删除工作流「${record.workflowName}」吗？删除后将从治理列表中隐藏。`,
      onOk: async () => {
        try {
          await deleteWorkflow(record.id);
          Message.success('工作流已删除');
          await loadData();
        } catch (error) {
          Message.error('删除工作流失败');
        }
      },
    });
  };

  const getStatusColor = (status: string) => {
    if (status === '已发布') return 'green';
    if (status === '测试中') return 'arcoblue';
    if (status === '失败告警') return 'red';
    return 'orange';
  };

  onMounted(loadData);
</script>

<style scoped lang="less">
  .section-gap {
    margin-top: 16px;
  }

  .section-gap-sm {
    margin-bottom: 16px;
  }

  .main-cell {
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .summary-item + .summary-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-border-2);
  }

  .summary-title {
    font-weight: 600;
  }

  .summary-text {
    margin-top: 6px;
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .api-key-option {
    padding: 4px 0;
    line-height: 1.4;
  }

  .api-key-name {
    font-weight: 600;
    color: var(--color-text-1);
  }

  .api-key-meta {
    margin-top: 2px;
    font-size: 12px;
    color: var(--color-text-3);
  }

  .api-key-hint {
    margin-top: 8px;
    font-size: 12px;
    color: var(--color-text-2);
  }

  .api-key-empty {
    padding: 12px;
    color: var(--color-text-3);
    font-size: 12px;
    text-align: center;
  }
</style>
