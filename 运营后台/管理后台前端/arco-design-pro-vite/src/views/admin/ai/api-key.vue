<template>
  <div class="page">
    <PageHero
      title="API Key 管理"
      subtitle="API Key Management"
      description="统一管理 DeepSeek、MiniMax 等大模型 Provider 的多把 API Key，支持主备顺序、失败降级和备用 Key 自动接力，降低因余额耗尽或单 key 失效导致的 AI 请求失败。"
      primary-action="刷新列表"
      :actions="['刷新列表', '新增 Key', '调用审计', '开发模式']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选条件">
      <a-space wrap size="large">
        <a-select
          v-model="filters.providerCode"
          allow-search
          allow-clear
          placeholder="选择 Provider"
          style="width: 220px"
        >
          <a-option v-for="item in providerOptions" :key="item" :value="item">
            {{ item }}
          </a-option>
        </a-select>
        <a-select
          v-model="filters.isActive"
          allow-clear
          placeholder="启用状态"
          style="width: 160px"
        >
          <a-option value="true">启用</a-option>
          <a-option value="false">停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadKeys">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
        <a-button
          type="outline"
          :loading="refreshingAll"
          @click="handleRefreshAllBalances"
        >
          全部刷新余额
        </a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="Provider Key 池">
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 10 }"
            row-key="id"
            :loading="loading"
          >
            <template #provider="{ record }">
              <div class="main-cell">
                {{ record.providerCode }}
                <a-tooltip
                  v-if="record.defaultModelName"
                  :content="`默认模型：${record.defaultModelName}`"
                >
                  <a-tag size="small" color="arcoblue">
                    {{ record.defaultModelName }}
                  </a-tag>
                </a-tooltip>
                <a-tag v-else size="small" color="gray">未绑定模型</a-tag>
              </div>
              <div class="sub-cell">{{
                record.baseUrl || '使用默认 Base URL'
              }}</div>
            </template>
            <template #key="{ record }">
              <div class="main-cell">{{ record.keyName }}</div>
              <div class="sub-cell">{{ record.maskedKey || '未脱敏' }}</div>
            </template>
            <template #role="{ record }">
              <a-tag :color="record.isBackup ? 'gold' : 'arcoblue'">
                {{ record.isBackup ? '备用 Key' : '主用 Key' }}
              </a-tag>
            </template>
            <template #status="{ record }">
              <a-space>
                <a-tag :color="record.isActive ? 'green' : 'gray'">
                  {{ record.isActive ? '启用' : '停用' }}
                </a-tag>
                <a-tag v-if="record.consecutiveFailures > 0" color="orange">
                  连续失败 {{ record.consecutiveFailures }}
                </a-tag>
              </a-space>
            </template>
            <template #balance="{ record }">
              <div class="main-cell">
                <a-space size="mini" :wrap="true">
                  <span class="balance-amount">{{
                    formatBalanceAmount(record.lastBalanceTotal)
                  }}</span>
                  <a-tag
                    v-if="record.lastBalanceCurrency"
                    size="small"
                    color="gray"
                  >
                    {{ record.lastBalanceCurrency }}
                  </a-tag>
                  <a-tag :color="balanceTagColor(record)" size="small">
                    {{ balanceStatusText(record) }}
                  </a-tag>
                </a-space>
              </div>
              <div class="sub-cell">
                阈值
                {{ formatBalanceAmount(record.lowBalanceThreshold || 0) }}
                · 最近刷新
                {{ formatDateText(record.lastBalanceAt) }}
              </div>
              <div
                v-if="record.lastBalanceError"
                class="sub-cell balance-error"
              >
                {{ record.lastBalanceError }}
              </div>
            </template>
            <template #usage="{ record }">
              <div class="main-cell"
                >最后使用 {{ formatDateText(record.lastUsedAt) }}</div
              >
              <div class="sub-cell"
                >最近失败 {{ formatDateText(record.lastFailedAt) }}</div
              >
            </template>
            <template #error="{ record }">
              <div class="main-cell">累计失败 {{ record.totalFailures }}</div>
              <div class="sub-cell">{{
                record.lastError || '暂无最近错误'
              }}</div>
            </template>
            <template #action="{ record }">
              <a-space size="mini">
                <a-link
                  :loading="testingRowId === record.id"
                  @click="openRowTestModal(record)"
                >
                  测试
                </a-link>
                <a-link
                  :loading="checkingBalanceRowId === record.id"
                  @click="handleCheckBalanceByRow(record)"
                >
                  余额
                </a-link>
                <a-link @click="openEditDrawer(record)">编辑</a-link>
              </a-space>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="7">
        <a-card :bordered="false" class="section-card" title="运行说明">
          <a-space direction="vertical" fill :size="12">
            <div class="summary-item">
              <div class="summary-title">主备切换</div>
              <div class="summary-text">
                同一 Provider 下支持多把
                Key。系统会优先使用失败次数更少、优先级更高的
                Key；若命中余额不足、限流或鉴权错误，会自动切到下一把可用 Key。
              </div>
            </div>
            <div class="summary-item">
              <div class="summary-title">整点余额巡检</div>
              <div class="summary-text">
                系统会在每小时整点自动拉取所有启用主用 Key
                的余额；低于阈值时显示橙色 / 红色警示。也可点击
                「全部刷新余额」立即触发一次全量刷新。
              </div>
            </div>
            <div class="summary-item">
              <div class="summary-title">明文保护</div>
              <div class="summary-text">
                列表仅返回脱敏值；编辑时若不重新填写 API
                Key，将保留原值不变，不会把明文回显到前端。
              </div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      :visible="drawerVisible"
      :width="640"
      :title="editingId ? '编辑 API Key' : '新增 API Key'"
      unmount-on-close
      :modal-style="{ borderRadius: '14px' }"
      @cancel="drawerVisible = false"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item field="providerCode" label="Provider">
          <a-select
            v-model="form.providerCode"
            allow-search
            allow-create
            placeholder="例如 deepseek / minimax / siliconflow"
          >
            <a-option v-for="item in providerOptions" :key="item" :value="item">
              {{ item }}
            </a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="keyName" label="Key 名称">
          <a-input
            v-model="form.keyName"
            placeholder="例如 deepseek-main / deepseek-backup-01"
          />
        </a-form-item>
        <a-form-item field="apiKey" label="API Key">
          <a-input-password
            v-model="form.apiKey"
            :placeholder="
              editingId ? '留空表示保持原 API Key 不变' : '请输入新的 API Key'
            "
            allow-clear
          />
        </a-form-item>
        <a-form-item field="baseUrl" label="Base URL">
          <a-input
            v-model="form.baseUrl"
            placeholder="留空使用该 Provider 默认 Base URL"
          />
        </a-form-item>
        <a-form-item field="defaultModelName" label="默认模型版本">
          <a-select
            v-model="form.defaultModelName"
            :options="modelOptions"
            :loading="modelsLoading"
            allow-search
            allow-clear
            placeholder="选择一个默认模型（与 Provider 一致）"
          >
            <template #option="{ data }">
              <div class="model-option">
                <div class="model-option-line1">
                  <span class="model-name">{{ data?.label }}</span>
                  <a-tag
                    v-if="data?.meta?.supportsTools"
                    size="small"
                    color="green"
                  >
                    Tool
                  </a-tag>
                  <a-tag v-else size="small" color="gray"> Chat </a-tag>
                </div>
                <div class="model-option-line2">
                  <span class="model-name-raw">{{ data?.value }}</span>
                  <span class="model-price">
                    in {{ formatUnitPrice(data?.meta?.inputUnitPrice) }} · out
                    {{ formatUnitPrice(data?.meta?.outputUnitPrice) }}
                  </span>
                </div>
              </div>
            </template>
          </a-select>
          <div class="form-hint">
            当前 Provider 共
            {{ modelOptions.length }} 个可用模型版本。选择后，此 Key
            在被系统调用时会优先使用该模型；测试时也会按此模型探测。
          </div>
        </a-form-item>
        <a-form-item label="本次测试模型版本">
          <a-select
            v-model="formTestModelName"
            :options="modelOptions"
            :loading="modelsLoading"
            allow-search
            allow-clear
            allow-create
            placeholder="为空时使用默认模型版本；也可临时输入模型名测试"
          >
            <template #option="{ data }">
              <div class="model-option">
                <div class="model-option-line1">
                  <span class="model-name">{{ data?.label }}</span>
                  <a-tag
                    v-if="data?.meta?.supportsTools"
                    size="small"
                    color="green"
                  >
                    Tool
                  </a-tag>
                  <a-tag v-else size="small" color="gray"> Chat </a-tag>
                </div>
                <div class="model-option-line2">
                  <span class="model-name-raw">{{ data?.value }}</span>
                  <span class="model-price">
                    in {{ formatUnitPrice(data?.meta?.inputUnitPrice) }} · out
                    {{ formatUnitPrice(data?.meta?.outputUnitPrice) }}
                  </span>
                </div>
              </div>
            </template>
          </a-select>
          <div class="form-hint">
            该字段只用于本次连通性测试，不会保存；适合对同一把 Key
            分别测试不同模型版本。
          </div>
        </a-form-item>
        <a-grid :cols="2" :col-gap="16">
          <a-grid-item>
            <a-form-item field="priority" label="优先级">
              <a-input-number
                v-model="form.priority"
                :min="1"
                :step="1"
                style="width: 100%"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item>
            <a-form-item field="notes" label="备注">
              <a-input
                v-model="form.notes"
                placeholder="例如 余额低于 100 元前使用"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item>
            <a-form-item field="lowBalanceThreshold" label="低余额阈值">
              <a-input-number
                v-model="form.lowBalanceThreshold"
                :min="0"
                :step="1"
                :precision="2"
                style="width: 100%"
                placeholder="例如 10（低于此值会显示橙色/红色警示）"
              />
            </a-form-item>
          </a-grid-item>
        </a-grid>
        <a-grid :cols="2" :col-gap="16">
          <a-grid-item>
            <a-form-item field="isBackup" label="备用 Key">
              <a-switch v-model="form.isBackup" />
            </a-form-item>
          </a-grid-item>
          <a-grid-item>
            <a-form-item field="isActive" label="启用状态">
              <a-switch v-model="form.isActive" />
            </a-form-item>
          </a-grid-item>
        </a-grid>
      </a-form>

      <template #footer>
        <a-space>
          <a-button @click="drawerVisible = false">取消</a-button>
          <a-button
            v-if="devMode"
            :loading="checkingBalance"
            :disabled="!form.providerCode"
            @click="handleCheckBalanceByForm"
          >
            查询余额
          </a-button>
          <a-button
            :loading="testingForm"
            :disabled="!form.providerCode"
            @click="handleTestByForm"
          >
            测试当前 Key
          </a-button>
          <a-button type="primary" :loading="saving" @click="saveKey">
            保存
          </a-button>
        </a-space>
      </template>
    </a-modal>

    <a-modal
      v-model:visible="rowTestVisible"
      title="选择模型版本后测试"
      :ok-text="'开始测试'"
      :cancel-text="'取消'"
      :confirm-loading="testingRowId === rowTestRecord?.id"
      :width="560"
      @ok="handleConfirmRowTest"
      @cancel="rowTestVisible = false"
    >
      <div v-if="rowTestRecord" class="row-test-panel">
        <a-descriptions :column="1" size="small">
          <a-descriptions-item label="Provider">
            {{ rowTestRecord.providerCode }}
          </a-descriptions-item>
          <a-descriptions-item label="Key">
            {{ rowTestRecord.keyName }}
          </a-descriptions-item>
          <a-descriptions-item label="默认模型">
            {{ rowTestRecord.defaultModelName || '未设置' }}
          </a-descriptions-item>
        </a-descriptions>
        <a-form
          :model="{ modelName: rowTestModelName }"
          layout="vertical"
          class="section-gap-sm"
        >
          <a-form-item label="本次测试模型版本">
            <a-select
              v-model="rowTestModelName"
              :options="rowTestModelOptions"
              :loading="rowTestModelsLoading"
              allow-search
              allow-clear
              allow-create
              placeholder="选择或输入模型名；为空时使用该 Key 的默认模型"
            >
              <template #option="{ data }">
                <div class="model-option">
                  <div class="model-option-line1">
                    <span class="model-name">{{ data?.label }}</span>
                    <a-tag
                      v-if="data?.meta?.supportsTools"
                      size="small"
                      color="green"
                    >
                      Tool
                    </a-tag>
                    <a-tag v-else size="small" color="gray"> Chat </a-tag>
                  </div>
                  <div class="model-option-line2">
                    <span class="model-name-raw">{{ data?.value }}</span>
                    <span class="model-price">
                      in {{ formatUnitPrice(data?.meta?.inputUnitPrice) }} · out
                      {{ formatUnitPrice(data?.meta?.outputUnitPrice) }}
                    </span>
                  </div>
                </div>
              </template>
            </a-select>
            <div class="form-hint">
              不修改 Key 配置；仅用所选模型发起一次最小 chat/completions
              请求。
            </div>
          </a-form-item>
        </a-form>
      </div>
    </a-modal>

    <a-modal
      v-model:visible="testResultVisible"
      title="API Key 连通性测试结果"
      :ok-text="'关闭'"
      :cancel-text="'复制错误'"
      :hide-cancel="!!testResult && testResult.success"
      :width="560"
      @ok="testResultVisible = false"
      @cancel="copyTestError"
    >
      <div v-if="testResult" class="test-result">
        <a-alert
          :type="testResult.success ? 'success' : 'error'"
          :title="testResult.success ? 'API Key 可用' : 'API Key 不可用'"
          :show-icon="true"
        />
        <a-descriptions
          :column="1"
          size="small"
          :label-style="{ width: '120px' }"
          style="margin-top: 16px"
        >
          <a-descriptions-item label="Provider">
            {{ testResult.providerCode }}
          </a-descriptions-item>
          <a-descriptions-item label="Model">
            {{ testResult.modelName }}
          </a-descriptions-item>
          <a-descriptions-item label="Base URL">
            {{ testResult.baseUrl }}
          </a-descriptions-item>
          <a-descriptions-item label="HTTP 状态">
            {{ testResult.statusCode || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="耗时">
            {{ testResult.latencyMs }} ms
          </a-descriptions-item>
          <a-descriptions-item v-if="testResult.outputText" label="模型输出">
            <span class="mono">{{ testResult.outputText }}</span>
          </a-descriptions-item>
          <a-descriptions-item v-if="testResult.errorMessage" label="错误信息">
            <span class="mono error">{{ testResult.errorMessage }}</span>
          </a-descriptions-item>
        </a-descriptions>
        <div class="test-result-hint">
          <a-typography-text type="secondary">
            测试不会写入数据库，也不会修改 lastUsed /
            lastFailed；仅触发一次最小的 chat/completions 请求。
          </a-typography-text>
        </div>
      </div>
    </a-modal>

    <a-modal
      v-model:visible="balanceResultVisible"
      title="API Key 余额查询结果"
      :ok-text="'关闭'"
      :cancel-text="'复制原始响应'"
      :hide-cancel="!balanceResult || balanceResult.success"
      :width="640"
      @ok="balanceResultVisible = false"
      @cancel="copyBalanceRawResponse"
    >
      <div v-if="balanceResult" class="balance-result">
        <a-alert
          v-if="balanceResult.supportedByData && balanceResult.success"
          type="success"
          title="余额查询成功"
          :show-icon="true"
        />
        <a-alert
          v-else-if="balanceResult.supportedByData && !balanceResult.success"
          type="error"
          title="余额查询失败"
          :show-icon="true"
        />
        <a-alert
          v-else
          type="warning"
          title="该 Provider 当前未登记余额查询端点"
          :show-icon="true"
        />
        <a-descriptions
          :column="1"
          size="small"
          :label-style="{ width: '140px' }"
          style="margin-top: 16px"
        >
          <a-descriptions-item label="Provider">
            {{ balanceResult.providerCode }}
          </a-descriptions-item>
          <a-descriptions-item label="Base URL">
            <span class="mono">{{ balanceResult.baseUrl }}</span>
          </a-descriptions-item>
          <a-descriptions-item v-if="balanceResult.endpoint" label="查询端点">
            {{ balanceResult.endpoint }}
          </a-descriptions-item>
          <a-descriptions-item label="HTTP 状态">
            {{ balanceResult.statusCode || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="耗时">
            {{ balanceResult.latencyMs }} ms
          </a-descriptions-item>
          <a-descriptions-item
            v-if="balanceResult.isAvailable"
            label="账户可用"
          >
            <a-tag color="green">是</a-tag>
          </a-descriptions-item>
          <a-descriptions-item
            v-if="balanceResult.balances.length > 0"
            label="余额详情"
          >
            <a-table
              :columns="balanceColumns"
              :data="balanceResult.balances"
              :pagination="false"
              size="small"
            />
          </a-descriptions-item>
          <a-descriptions-item
            v-if="balanceResult.errorMessage"
            label="错误信息"
          >
            <span class="mono error">{{ balanceResult.errorMessage }}</span>
          </a-descriptions-item>
          <a-descriptions-item v-if="balanceResult.supportNote" label="说明">
            {{ balanceResult.supportNote }}
          </a-descriptions-item>
        </a-descriptions>
        <div class="test-result-hint">
          <a-typography-text type="secondary">
            查询不会修改 lastUsed / lastFailed；只读取该 Provider
            的余额端点。所有查询都会写入 admin_audit_logs。
          </a-typography-text>
        </div>
      </div>
    </a-modal>

    <a-modal
      v-model:visible="devModeVisible"
      title="开发模式"
      :width="420"
      unmount-on-close
      @cancel="devModePassword = ''"
    >
      <template v-if="devMode">
        <a-alert type="success" title="开发模式已开启" :show-icon="true">
          当前已显示余额与余额查询功能。
        </a-alert>
      </template>
      <template v-else>
        <a-input-password
          v-model="devModePassword"
          placeholder="请输入开发模式密码"
          allow-clear
          @press-enter="checkDevModePassword"
        />
        <div class="form-hint" style="margin-top: 8px">
          输入正确的开发模式密码后可显示余额与余额查询功能。
        </div>
      </template>
      <template #footer>
        <a-button @click="devModeVisible = false">取消</a-button>
        <a-button
          v-if="!devMode"
          type="primary"
          @click="checkDevModePassword"
        >
          开启开发模式
        </a-button>
        <a-button v-else type="primary" status="danger" @click="disableDevMode">
          关闭开发模式
        </a-button>
      </template>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import type {
    AIProviderAPIKeyItem,
    AIProviderAPIKeyPayload,
    AIProviderAPIKeyTestResult,
    AIProviderAPIKeyBalanceResult,
    AIModelConfigItem,
    MetricItem,
  } from '@/api/admin';
  import {
    checkAdminAIProviderAPIKeyBalance,
    createAdminAIProviderAPIKey,
    getAdminAIProviderAPIKeys,
    listAdminAIModels,
    refreshAllAdminAIProviderAPIKeyBalances,
    testAdminAIProviderAPIKey,
    updateAdminAIProviderAPIKey,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const router = useRouter();
  const loading = ref(false);
  const saving = ref(false);
  const refreshingAll = ref(false);
  const drawerVisible = ref(false);
  const editingId = ref('');
  const rows = ref<AIProviderAPIKeyItem[]>([]);
  const providerOptions = ref<string[]>([]);
  const envFallbackNotes = ref('');
  const activeCount = ref(0);
  const backupCount = ref(0);
  const providerCount = ref(0);
  const failureKeyCount = ref(0);
  const testingRowId = ref('');
  const testingForm = ref(false);
  const testResultVisible = ref(false);
  const testResult = ref<AIProviderAPIKeyTestResult | null>(null);
  const rowTestVisible = ref(false);
  const rowTestRecord = ref<AIProviderAPIKeyItem | null>(null);
  const rowTestModelName = ref('');
  const rowTestModelsLoading = ref(false);
  const checkingBalance = ref(false);
  const checkingBalanceRowId = ref('');
  const balanceResultVisible = ref(false);
  const balanceResult = ref<AIProviderAPIKeyBalanceResult | null>(null);
  const modelsLoading = ref(false);
  const formTestModelName = ref('');
  const modelOptions = ref<
    { label: string; value: string; meta: AIModelConfigItem }[]
  >([]);
  const rowTestModelOptions = ref<
    { label: string; value: string; meta: AIModelConfigItem }[]
  >([]);

  const devMode = ref(false);
  const devModeVisible = ref(false);
  const devModePassword = ref('');

  const checkDevModePassword = () => {
    if (devModePassword.value === '710217') {
      devMode.value = true;
      devModePassword.value = '';
      devModeVisible.value = false;
      Message.success('开发模式已开启，余额与余额查询功能已显示');
    } else {
      Message.error('开发模式密码错误');
    }
  };

  const disableDevMode = () => {
    devMode.value = false;
    devModePassword.value = '';
    devModeVisible.value = false;
    Message.info('开发模式已关闭');
  };

  const balanceColumns = [
    { title: '币种', dataIndex: 'currency', width: 80 },
    { title: '总余额', dataIndex: 'totalBalance', width: 120 },
    { title: '赠送', dataIndex: 'grantedBalance', width: 120 },
    { title: '充值', dataIndex: 'topUpBalance', width: 120 },
  ];

  const filters = reactive({
    providerCode: '',
    isActive: '',
  });

  const form = reactive<AIProviderAPIKeyPayload>({
    providerCode: 'deepseek',
    keyName: '',
    apiKey: '',
    baseUrl: '',
    defaultModelName: '',
    priority: 100,
    isBackup: false,
    isActive: true,
    notes: '',
    lowBalanceThreshold: 10,
  });

  const columns = [
    { title: 'Provider / 模型', slotName: 'provider' },
    { title: 'Key', slotName: 'key', width: 200 },
    { title: '角色', slotName: 'role', width: 110 },
    { title: '状态', slotName: 'status', width: 180 },
    { title: '余额', slotName: 'balance', width: 200 },
    { title: '最近使用', slotName: 'usage', width: 180 },
    { title: '错误 / 失败', slotName: 'error' },
    { title: '操作', slotName: 'action', width: 100 },
  ];

  const metrics = computed<MetricItem[]>(() => [
    {
      label: 'Key 总数',
      value: String(rows.value.length),
      hint: `覆盖 ${providerCount.value} 个 Provider`,
    },
    {
      label: '启用 Key',
      value: String(activeCount.value),
      hint:
        backupCount.value > 0
          ? `其中备用 Key ${backupCount.value} 把`
          : '当前未配置备用 Key',
    },
    {
      label: '异常 Key',
      value: String(failureKeyCount.value),
      hint:
        failureKeyCount.value > 0
          ? '建议优先处理最近错误和余额异常'
          : '当前 Key 池整体健康',
    },
    {
      label: '默认排序',
      value: '优先级 + 健康度',
      hint: '连续失败的 Key 会自动排到健康 Key 后方',
    },
  ]);

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  };

  const resetForm = () => {
    editingId.value = '';
    form.providerCode = providerOptions.value[0] || 'deepseek';
    form.keyName = '';
    form.apiKey = '';
    form.baseUrl = '';
    form.defaultModelName = '';
    formTestModelName.value = '';
    form.priority = 100;
    form.isBackup = false;
    form.isActive = true;
    form.notes = '';
    form.lowBalanceThreshold = 10;
  };

  const buildPayload = (): AIProviderAPIKeyPayload => ({
    providerCode: form.providerCode.trim(),
    keyName: form.keyName.trim(),
    apiKey: form.apiKey.trim(),
    baseUrl: form.baseUrl.trim(),
    defaultModelName: (form.defaultModelName || '').trim(),
    priority: Number(form.priority || 100),
    isBackup: form.isBackup,
    isActive: form.isActive,
    notes: form.notes.trim(),
    lowBalanceThreshold: Number(form.lowBalanceThreshold ?? 10),
  });

  const formatUnitPrice = (raw?: string) => {
    if (!raw) return '-';
    const value = parseFloat(raw);
    if (Number.isNaN(value)) return raw;
    if (value < 0.0001) {
      return `¥${(value * 1000000).toFixed(2)}/M tokens`;
    }
    return `¥${(value * 1000).toFixed(4)}/1k tokens`;
  };

  const formatBalanceAmount = (raw: number | string | null | undefined) => {
    if (raw === null || raw === undefined || raw === '') return '-';
    const value = typeof raw === 'number' ? raw : parseFloat(String(raw));
    if (Number.isNaN(value)) return String(raw);
    if (value === 0) return '¥0.00';
    if (Math.abs(value) >= 1) return `¥${value.toFixed(2)}`;
    return `¥${value.toFixed(4)}`;
  };

  const balanceStatusText = (record: AIProviderAPIKeyItem) => {
    if (!record.lastBalanceAt) return '未查询';
    switch (record.lastBalanceStatus) {
      case 'ok':
        return '正常';
      case 'low':
        return '低余额';
      case 'exhausted':
        return '已耗尽';
      case 'error':
        return '查询失败';
      case 'unsupported':
        return '暂不支持';
      default:
        return record.lastBalanceStatus || '未查询';
    }
  };

  const balanceTagColor = (record: AIProviderAPIKeyItem) => {
    if (!record.lastBalanceAt) return 'gray';
    switch (record.lastBalanceStatus) {
      case 'ok':
        return 'green';
      case 'low':
        return 'orange';
      case 'exhausted':
      case 'error':
        return 'red';
      case 'unsupported':
        return 'gray';
      default:
        return 'gray';
    }
  };

  const loadModelsForProvider = async (providerCode: string) => {
    const target = (providerCode || '').trim();
    modelsLoading.value = true;
    try {
      if (!target) {
        modelOptions.value = [];
        return;
      }
      const { data } = await listAdminAIModels({ providerCode: target });
      const modelRows = ((data.rows || []) as AIModelConfigItem[]).filter(
        (row) => row.isActive
      );
      modelOptions.value = modelRows.map((row) => ({
        label: row.displayName,
        value: row.modelName,
        meta: row,
      }));
    } catch (error) {
      modelOptions.value = [];
      Message.warning(
        `模型清单加载失败：${(error as Error).message || '未知错误'}`
      );
    } finally {
      modelsLoading.value = false;
    }
  };

  const loadRowTestModelsForProvider = async (providerCode: string) => {
    const target = (providerCode || '').trim();
    rowTestModelsLoading.value = true;
    try {
      if (!target) {
        rowTestModelOptions.value = [];
        return;
      }
      const { data } = await listAdminAIModels({ providerCode: target });
      const modelRows = ((data.rows || []) as AIModelConfigItem[]).filter(
        (row) => row.isActive
      );
      rowTestModelOptions.value = modelRows.map((row) => ({
        label: row.displayName,
        value: row.modelName,
        meta: row,
      }));
    } catch (error) {
      rowTestModelOptions.value = [];
      Message.warning(
        `模型清单加载失败：${(error as Error).message || '未知错误'}`
      );
    } finally {
      rowTestModelsLoading.value = false;
    }
  };

  const loadKeys = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminAIProviderAPIKeys({
        providerCode: filters.providerCode || undefined,
        isActive: filters.isActive || undefined,
      });
      rows.value = data.rows || [];
      providerOptions.value = data.providerOptions || [];
      activeCount.value = data.activeCount || 0;
      backupCount.value = data.backupCount || 0;
      providerCount.value = data.providerCount || 0;
      failureKeyCount.value = data.failureKeyCount || 0;
      envFallbackNotes.value = data.envFallbackNotes || '';
      if (!form.providerCode && providerOptions.value.length) {
        const [firstProvider] = providerOptions.value;
        form.providerCode = firstProvider;
      }
    } catch (error) {
      Message.error((error as Error).message || 'API Key 列表加载失败');
    } finally {
      loading.value = false;
    }
  };

  const handleRefreshAllBalances = async () => {
    if (refreshingAll.value) return;
    refreshingAll.value = true;
    try {
      const { data } = await refreshAllAdminAIProviderAPIKeyBalances();
      Message.success(data?.note || '已启动全量余额刷新');
      setTimeout(() => {
        if (!refreshingAll.value) return;
        loadKeys().catch(() => undefined);
      }, 3000);
      setTimeout(() => {
        loadKeys()
          .catch(() => undefined)
          .finally(() => {
            refreshingAll.value = false;
          });
      }, 8000);
    } catch (error) {
      refreshingAll.value = false;
      Message.error((error as Error).message || '全部刷新失败');
    }
  };

  const resetFilters = () => {
    filters.providerCode = '';
    filters.isActive = '';
    loadKeys().catch(() => undefined);
  };

  const openCreateDrawer = async () => {
    resetForm();
    await loadModelsForProvider(form.providerCode);
    drawerVisible.value = true;
  };

  const openEditDrawer = async (record: AIProviderAPIKeyItem) => {
    editingId.value = record.id;
    form.providerCode = record.providerCode;
    form.keyName = record.keyName;
    form.apiKey = '';
    form.baseUrl = record.baseUrl || '';
    form.defaultModelName = record.defaultModelName || '';
    formTestModelName.value = record.defaultModelName || '';
    form.priority = record.priority || 100;
    form.isBackup = record.isBackup;
    form.isActive = record.isActive;
    form.notes = record.notes || '';
    form.lowBalanceThreshold = record.lowBalanceThreshold ?? 10;
    drawerVisible.value = true;
    await loadModelsForProvider(record.providerCode);
  };

  const saveKey = async () => {
    const payload = buildPayload();
    if (!payload.providerCode) {
      Message.warning('请填写 Provider');
      return;
    }
    if (!payload.keyName) {
      Message.warning('请填写 Key 名称');
      return;
    }
    if (!editingId.value && !payload.apiKey) {
      Message.warning('请填写 API Key');
      return;
    }
    saving.value = true;
    try {
      if (editingId.value) {
        await updateAdminAIProviderAPIKey(editingId.value, payload);
        Message.success('API Key 已更新');
      } else {
        await createAdminAIProviderAPIKey(payload);
        Message.success('API Key 已创建');
      }
      drawerVisible.value = false;
      await loadKeys();
    } catch (error) {
      Message.error((error as Error).message || 'API Key 保存失败');
    } finally {
      saving.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新列表') {
      loadKeys();
      return;
    }
    if (action === '新增 Key') {
      openCreateDrawer();
      return;
    }
    if (action === '调用审计') {
      router.push({ name: 'AiAudit' });
      return;
    }
    if (action === '开发模式') {
      if (devMode.value) {
        Message.info('开发模式已开启');
      } else {
        devModeVisible.value = true;
      }
    }
  };

  const showTestResult = (result: AIProviderAPIKeyTestResult) => {
    testResult.value = result;
    testResultVisible.value = true;
  };

  const openRowTestModal = async (record: AIProviderAPIKeyItem) => {
    rowTestRecord.value = record;
    rowTestModelName.value = record.defaultModelName || '';
    rowTestVisible.value = true;
    await loadRowTestModelsForProvider(record.providerCode);
  };

  const handleConfirmRowTest = async () => {
    const record = rowTestRecord.value;
    if (!record) return;
    if (testingRowId.value) return;
    testingRowId.value = record.id;
    try {
      const { data } = await testAdminAIProviderAPIKey({
        keyId: record.id,
        modelName: rowTestModelName.value.trim() || undefined,
      });
      showTestResult(data);
      rowTestVisible.value = false;
      if (data.success) {
        Message.success(`API Key ${record.keyName} 连通正常`);
      } else {
        Message.error(
          `API Key ${record.keyName} 连通失败：${
            data.errorMessage || '未知错误'
          }`
        );
      }
    } catch (error) {
      const message = (error as Error).message || 'API Key 测试失败';
      Message.error(message);
    } finally {
      testingRowId.value = '';
    }
  };

  const handleTestByForm = async () => {
    if (testingForm.value) return;
    if (!form.providerCode) {
      Message.warning('请先选择 Provider');
      return;
    }
    testingForm.value = true;
    try {
      const { data } = await testAdminAIProviderAPIKey({
        keyId: editingId.value || undefined,
        providerCode: form.providerCode.trim(),
        apiKey: form.apiKey.trim() || undefined,
        baseUrl: form.baseUrl.trim() || undefined,
        modelName:
          formTestModelName.value.trim() ||
          form.defaultModelName?.trim() ||
          undefined,
      });
      showTestResult(data);
      if (data.success) {
        Message.success('当前配置连通正常');
      } else {
        Message.error(`当前配置连通失败：${data.errorMessage || '未知错误'}`);
      }
    } catch (error) {
      const message = (error as Error).message || 'API Key 测试失败';
      Message.error(message);
    } finally {
      testingForm.value = false;
    }
  };

  const copyTestError = async () => {
    if (!testResult.value?.errorMessage) return;
    try {
      await navigator.clipboard.writeText(testResult.value.errorMessage);
      Message.success('错误信息已复制');
    } catch {
      Message.warning('复制失败，请手动复制');
    }
  };

  const showBalanceResult = (result: AIProviderAPIKeyBalanceResult) => {
    balanceResult.value = result;
    balanceResultVisible.value = true;
  };

  const handleCheckBalanceByRow = async (record: AIProviderAPIKeyItem) => {
    if (checkingBalanceRowId.value) return;
    checkingBalanceRowId.value = record.id;
    try {
      const { data } = await checkAdminAIProviderAPIKeyBalance({
        keyId: record.id,
      });
      showBalanceResult(data);
      if (data.success && data.balances.length > 0) {
        const total = data.balances
          .map((b) => `${b.totalBalance || '-'}${b.currency || ''}`)
          .join(' / ');
        Message.success(`余额：${total}`);
      } else if (data.supportedByData) {
        Message.warning(`余额查询失败：${data.errorMessage || '未知错误'}`);
      } else {
        Message.info('该 Provider 暂未登记余额端点');
      }
    } catch (error) {
      const message = (error as Error).message || '余额查询失败';
      Message.error(message);
    } finally {
      checkingBalanceRowId.value = '';
    }
  };

  const handleCheckBalanceByForm = async () => {
    if (checkingBalance.value) return;
    if (!form.providerCode) {
      Message.warning('请先选择 Provider');
      return;
    }
    checkingBalance.value = true;
    try {
      const { data } = await checkAdminAIProviderAPIKeyBalance({
        keyId: editingId.value || undefined,
        providerCode: form.providerCode.trim(),
        apiKey: form.apiKey.trim() || undefined,
        baseUrl: form.baseUrl.trim() || undefined,
      });
      showBalanceResult(data);
      if (data.success && data.balances.length > 0) {
        const total = data.balances
          .map((b) => `${b.totalBalance || '-'}${b.currency || ''}`)
          .join(' / ');
        Message.success(`余额：${total}`);
      } else if (data.supportedByData) {
        Message.warning(`余额查询失败：${data.errorMessage || '未知错误'}`);
      } else {
        Message.info('该 Provider 暂未登记余额端点');
      }
    } catch (error) {
      const message = (error as Error).message || '余额查询失败';
      Message.error(message);
    } finally {
      checkingBalance.value = false;
    }
  };

  const copyBalanceRawResponse = async () => {
    if (!balanceResult.value?.rawResponse) return;
    try {
      await navigator.clipboard.writeText(balanceResult.value.rawResponse);
      Message.success('原始响应已复制');
    } catch {
      Message.warning('复制失败，请手动复制');
    }
  };

  watch(
    () => form.providerCode,
    (next, previous) => {
      if (!next || next === previous) return;
      if (drawerVisible.value) {
        loadModelsForProvider(next);
      }
    }
  );

  onMounted(() => {
    loadKeys();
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
    line-height: 1.6;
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

  .test-result-hint {
    margin-top: 12px;
    font-size: 12px;
  }

  .mono {
    font-family: 'JetBrains Mono', Consolas, 'Courier New', monospace;
    font-size: 12px;
    color: rgb(var(--gray-10));
    word-break: break-all;
  }

  .mono.error {
    color: rgb(var(--red-6));
  }

  .form-hint {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.6;
  }

  .model-option {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 2px 0;
  }

  .model-option-line1 {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .model-option-line2 {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .model-name {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .model-name-raw {
    font-family: 'JetBrains Mono', Consolas, monospace;
    color: rgb(var(--gray-8));
  }

  .model-price {
    color: var(--color-text-3);
  }

  .balance-amount {
    color: rgb(var(--gray-10));
    font-weight: 600;
    font-family: 'JetBrains Mono', Consolas, monospace;
  }

  .balance-error {
    color: rgb(var(--red-6));
  }
</style>
