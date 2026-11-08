<template>
  <div class="workflow-detail-page">
    <PageHero
      title="工作流设计"
      subtitle="Workflow Designer"
      description="管理员可在这里维护工作流元信息，查看版本、审查与最近测试记录，并跳转到版本治理和测试中心。"
      primary-action="保存配置"
      :actions="['保存配置', '版本治理', '测试中心', '刷新']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="qualityMetrics" />

    <a-alert
      v-if="detail?.apiKeyId && !detail?.apiKeyAvailable"
      type="warning"
      class="section-gap"
      show-icon
    >
      当前工作流已绑定 API Key「{{ detail.apiKeyName || detail.apiKeyId }}」，
      但该 Key
      当前不可用（已停用或被删除）。节点执行将走兜底池轮换，请尽快修复或重新绑定。
    </a-alert>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" title="基础配置">
          <a-form :model="form" layout="vertical">
            <a-grid :cols="24" :col-gap="12">
              <a-grid-item :span="12">
                <a-form-item field="workflowName" label="工作流名称">
                  <a-input v-model="form.workflowName" />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="workflowCode" label="工作流编码">
                  <a-input v-model="form.workflowCode" />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="bizModule" label="业务模块">
                  <a-input v-model="form.bizModule" />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="requestType" label="请求类型">
                  <a-input v-model="form.requestType" />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="category" label="分类">
                  <a-input v-model="form.category" />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="matchPriority" label="匹配优先级">
                  <a-input-number
                    v-model="form.matchPriority"
                    :min="1"
                    :step="10"
                    style="width: 100%"
                  />
                </a-form-item>
              </a-grid-item>
            </a-grid>
          </a-form>
          <a-alert type="info" show-icon>
            当前版本定义编辑放在“版本治理”页完成；这里负责工作流元信息和入口匹配规则的维护。
          </a-alert>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="AI API Key 绑定">
          <a-space direction="vertical" fill :size="12">
            <div class="api-key-summary">
              <div class="api-key-row">
                <span class="api-key-label">当前绑定</span>
                <template v-if="detail?.apiKeyId">
                  <a-tag color="arcoblue" size="large">
                    {{ detail.apiKeyName || detail.apiKeyId }}
                  </a-tag>
                  <a-tag
                    :color="detail.apiKeyAvailable ? 'green' : 'red'"
                    size="small"
                  >
                    {{ detail.apiKeyAvailable ? '可用' : '已停用 / 已删除' }}
                  </a-tag>
                </template>
                <a-tag v-else color="gray">未绑定</a-tag>
              </div>
              <div v-if="detail?.apiKeyId" class="api-key-row">
                <span class="api-key-label">供应商</span>
                <span>{{ detail.providerCode || '-' }}</span>
              </div>
              <div v-if="detail?.apiKeyId" class="api-key-row">
                <span class="api-key-label">Key 摘要</span>
                <span class="api-key-masked">{{
                  detail.apiKeyMasked || '-'
                }}</span>
              </div>
              <div class="api-key-row api-key-actions">
                <a-button
                  type="primary"
                  :loading="bindingSubmitting"
                  @click="openBindModal"
                >
                  {{ detail?.apiKeyId ? '重新绑定 / 更换' : '绑定 API Key' }}
                </a-button>
                <a-button
                  v-if="detail?.apiKeyId"
                  status="danger"
                  :loading="unbindingSubmitting"
                  @click="handleUnbind"
                >
                  解绑
                </a-button>
              </div>
            </div>
            <a-alert type="info" show-icon>
              一旦绑定，本工作流所有 AI 节点将强制使用该 Key 执行，不会再走 AI
              中转池轮换。 请使用「Agent
              技术部」分配给该工作流的供应商账号，避免额度混乱与合规风险。
            </a-alert>
          </a-space>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="版本概览">
          <a-table
            :columns="versionColumns"
            :data="detail?.versions || []"
            row-key="id"
            :pagination="false"
          >
            <template #status="{ record }">
              <a-tag :color="getVersionStatusColor(record.status)">
                {{ record.status }}
              </a-tag>
            </template>
            <template #actions="{ record }">
              <a-link @click="goVersion(record.id)">查看并编辑</a-link>
            </template>
          </a-table>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="操作审计">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in detail?.auditLogs || []"
              :key="item.id"
              class="summary-item"
            >
              <div class="summary-title">
                {{ item.summary }}
              </div>
              <div class="summary-text">
                {{ item.actorUsername }} / {{ item.action }}
              </div>
              <div class="summary-meta">{{ item.createdAt }}</div>
            </div>
            <a-empty
              v-if="!(detail?.auditLogs || []).length"
              description="暂无操作审计记录"
            />
          </a-space>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="8">
        <a-card :bordered="false" title="治理摘要">
          <a-descriptions :column="1" layout="vertical">
            <a-descriptions-item label="当前状态">
              {{ detail?.status || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="当前展示版本">
              {{ detail?.version || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="已发布版本">
              {{ detail?.publishedVersion || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="最近运行态">
              {{ detail?.runtime || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="AI Key 绑定">
              {{
                detail?.apiKeyId
                  ? `${detail.apiKeyName || detail.apiKeyId} · ${
                      detail.providerCode || '-'
                    }`
                  : '未绑定'
              }}
            </a-descriptions-item>
          </a-descriptions>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="最近审查">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in detail?.reviews || []"
              :key="item.id"
              class="summary-item"
            >
              <div class="summary-title">
                {{ item.reviewerName }} / {{ item.reviewStatus }}
              </div>
              <div class="summary-text">{{ item.reviewComment }}</div>
              <div class="summary-meta">{{ item.createdAt }}</div>
            </div>
            <a-empty
              v-if="!(detail?.reviews || []).length"
              description="暂无审查记录"
            />
          </a-space>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="最近测试">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in detail?.recentTests || []"
              :key="item.id"
              class="summary-item"
            >
              <div class="summary-title">
                {{ item.testType }} / {{ item.testStatus }}
              </div>
              <div class="summary-text">{{ item.summary }}</div>
              <div v-if="item.assertionSummary" class="summary-text">
                断言：{{ item.assertionSummary }}
              </div>
              <div class="summary-meta">
                {{ item.operator }} · {{ item.createdAt }}
              </div>
            </div>
            <a-empty
              v-if="!(detail?.recentTests || []).length"
              description="暂无测试记录"
            />
          </a-space>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="危险操作">
          <a-button status="danger" long @click="handleDelete">
            删除当前工作流
          </a-button>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      v-model:visible="bindModalVisible"
      title="绑定 AI API Key"
      :ok-text="bindForm.apiKeyId ? '保存绑定' : '确认绑定'"
      :on-before-ok="handleBindSubmit"
    >
      <a-form :model="bindForm" layout="vertical">
        <a-form-item field="apiKeyId" label="选择 AI API Key">
          <a-select
            v-model="bindForm.apiKeyId"
            placeholder="请选择要绑定的 AI API Key"
            :loading="loadingApiKeys"
            allow-clear
            @popup-visible-change="handleBindApiKeyPopup"
            @change="handleBindApiKeyChange"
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
                  <a-tag
                    v-else-if="detail?.apiKeyId === item.id"
                    size="small"
                    color="arcoblue"
                    style="margin-left: 6px"
                  >
                    当前绑定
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
        </a-form-item>
        <a-alert type="info" show-icon>
          绑定后所有节点强制使用该 Key；当前供应商：<strong>{{
            bindForm.providerCode || '-'
          }}</strong>
        </a-alert>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message, Modal } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type {
    WorkflowAvailableAPIKey,
    WorkflowDetailResponse,
    WorkflowSavePayload,
  } from '@/api/admin';
  import {
    deleteWorkflow,
    getAdminAIProviderAPIKeys,
    getWorkflowDetail,
    updateWorkflow,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const route = useRoute();
  const router = useRouter();
  const workflowId = route.params.id as string;
  const detail = ref<WorkflowDetailResponse | null>(null);
  const form = reactive<WorkflowSavePayload>({
    workflowCode: '',
    bizModule: '',
    requestType: '',
    workflowName: '',
    category: '',
    matchPriority: 100,
    apiKeyId: '',
    providerCode: '',
  });
  const bindModalVisible = ref(false);
  const bindForm = reactive<WorkflowSavePayload>({
    workflowCode: '',
    bizModule: '',
    requestType: '',
    workflowName: '',
    category: '',
    matchPriority: 100,
    apiKeyId: '',
    providerCode: '',
  });
  const availableApiKeys = ref<WorkflowAvailableAPIKey[]>([]);
  const loadingApiKeys = ref(false);
  const bindingSubmitting = ref(false);
  const unbindingSubmitting = ref(false);

  const versionColumns: TableColumnData[] = [
    { title: '版本号', dataIndex: 'versionNo' },
    { title: '状态', dataIndex: 'status', slotName: 'status', width: 120 },
    { title: '变更说明', dataIndex: 'changeLog' },
    { title: '创建人', dataIndex: 'createdBy', width: 140 },
    { title: '创建时间', dataIndex: 'createdAt', width: 160 },
    { title: '操作', dataIndex: 'actions', slotName: 'actions', width: 120 },
  ];

  const qualityMetrics = computed(() => {
    const stats = detail.value?.qualityStats;
    return [
      {
        label: '累计运行',
        value: String(stats?.totalRuns ?? 0),
        hint: '该工作流的历史运行总次数',
      },
      {
        label: '失败率',
        value: `${stats?.failureRate ?? 0}%`,
        hint: `失败 ${stats?.failedRuns ?? 0} 次，运行中 ${
          stats?.runningRuns ?? 0
        } 次`,
      },
      {
        label: '近 7 天',
        value: String(stats?.recent7dRuns ?? 0),
        hint: `近 7 天失败 ${stats?.recent7dFailures ?? 0} 次`,
      },
      {
        label: '平均耗时',
        value: `${stats?.avgDurationSec ?? 0}s`,
        hint: '按已完成运行的平均执行时长计算',
      },
    ];
  });

  const loadDetail = async () => {
    try {
      const { data } = await getWorkflowDetail(workflowId);
      detail.value = data;
      form.workflowCode = data.workflowCode || '';
      form.bizModule = data.bizModule || '';
      form.requestType = data.requestType || '';
      form.workflowName = data.workflowName || '';
      form.category = data.category || '';
      form.matchPriority = data.matchPriority || 100;
      form.apiKeyId = data.apiKeyId || '';
      form.providerCode = data.providerCode || '';
    } catch (error) {
      Message.error('加载工作流详情失败');
    }
  };

  const loadAvailableApiKeys = async () => {
    if (loadingApiKeys.value) return;
    loadingApiKeys.value = true;
    try {
      const { data } = await getAdminAIProviderAPIKeys({ isActive: 'all' });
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

  const openBindModal = () => {
    bindForm.apiKeyId = detail.value?.apiKeyId || '';
    bindForm.providerCode = detail.value?.providerCode || '';
    bindModalVisible.value = true;
    loadAvailableApiKeys();
  };

  const handleBindApiKeyPopup = (visible: boolean) => {
    if (visible) {
      loadAvailableApiKeys();
    }
  };

  const handleBindApiKeyChange = (value: unknown) => {
    const keyId = typeof value === 'string' ? value : '';
    if (!keyId) {
      bindForm.providerCode = '';
      return;
    }
    const matched = availableApiKeys.value.find((item) => item.id === keyId);
    bindForm.providerCode = matched ? matched.providerCode : '';
  };

  const handleBindSubmit = async () => {
    if (!bindForm.apiKeyId) {
      Message.error('请选择一个 AI API Key');
      return false;
    }
    bindingSubmitting.value = true;
    try {
      await updateWorkflow(workflowId, {
        ...form,
        apiKeyId: bindForm.apiKeyId,
        providerCode: bindForm.providerCode,
      });
      Message.success('AI API Key 已绑定');
      bindModalVisible.value = false;
      await loadDetail();
      return true;
    } catch (error) {
      Message.error('绑定失败，请稍后再试');
      return false;
    } finally {
      bindingSubmitting.value = false;
    }
  };

  const handleUnbind = () => {
    Modal.confirm({
      title: '解绑 AI API Key',
      content: '解绑后本工作流的 AI 节点将走默认池轮换，确认继续吗？',
      okText: '确认解绑',
      cancelText: '取消',
      onOk: async () => {
        unbindingSubmitting.value = true;
        try {
          await updateWorkflow(workflowId, {
            ...form,
            apiKeyId: '',
            providerCode: '',
          });
          Message.success('AI API Key 已解绑');
          await loadDetail();
        } catch (error) {
          Message.error('解绑失败，请稍后再试');
        } finally {
          unbindingSubmitting.value = false;
        }
      },
    });
  };

  const handleSave = async () => {
    try {
      await updateWorkflow(workflowId, form);
      Message.success('工作流配置已保存');
      await loadDetail();
    } catch (error) {
      Message.error('保存工作流配置失败');
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '保存配置') {
      handleSave();
      return;
    }
    if (action === '版本治理') {
      router.push(`/workflow/${workflowId}/version`);
      return;
    }
    if (action === '测试中心') {
      router.push(`/workflow/${workflowId}/test`);
      return;
    }
    loadDetail();
  };

  const goVersion = (_versionId?: string) => {
    router.push(`/workflow/${workflowId}/version`);
  };

  const handleDelete = () => {
    Modal.confirm({
      title: '删除工作流',
      content: '删除后该工作流将从治理列表中隐藏，确认继续吗？',
      onOk: async () => {
        try {
          await deleteWorkflow(workflowId);
          Message.success('工作流已删除');
          router.push('/workflow/list');
        } catch (error) {
          Message.error('删除工作流失败');
        }
      },
    });
  };

  const getVersionStatusColor = (status: string) => {
    if (status === 'published') return 'green';
    if (status === 'approved') return 'arcoblue';
    if (status === 'testing') return 'orange';
    return 'gray';
  };

  onMounted(loadDetail);
</script>

<style scoped lang="less">
  .section-gap {
    margin-top: 16px;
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

  .summary-meta {
    margin-top: 6px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .api-key-summary {
    padding: 4px 0;
  }

  .api-key-row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 6px 0;
  }

  .api-key-row.api-key-actions {
    margin-top: 8px;
    padding-top: 12px;
    border-top: 1px dashed var(--color-border-2);
  }

  .api-key-label {
    width: 88px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .api-key-masked {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    color: var(--color-text-2);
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

  .api-key-empty {
    padding: 12px;
    color: var(--color-text-3);
    font-size: 12px;
    text-align: center;
  }
</style>
