<template>
  <div class="workflow-node-template-page">
    <PageHero
      title="节点模板库"
      subtitle="Workflow Node Templates"
      description="统一维护工作流节点模板、默认配置、输入输出契约和适用范围，供 Agent 技术部在设计工作流时复用。"
      primary-action="新建模板"
      :actions="['新建模板', '刷新']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" class="section-gap" />

    <a-card :bordered="false" class="section-gap" title="模板筛选">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="搜索模板编码 / 名称 / 描述"
          style="width: 280px"
          @press-enter="loadFirstPage"
        />
        <a-input
          v-model="filters.category"
          placeholder="按分类筛选"
          style="width: 180px"
          @press-enter="loadFirstPage"
        />
        <a-select
          v-model="filters.nodeType"
          allow-clear
          placeholder="按节点类型筛选"
          style="width: 240px"
        >
          <a-option
            v-for="item in nodeTypeOptions"
            :key="item.value"
            :value="item.value"
          >
            {{ item.value }}
          </a-option>
        </a-select>
        <a-select
          v-model="filters.riskLevel"
          allow-clear
          placeholder="按风险等级筛选"
          style="width: 160px"
        >
          <a-option value="low">low</a-option>
          <a-option value="medium">medium</a-option>
          <a-option value="high">high</a-option>
        </a-select>
        <a-select
          v-model="filters.isActive"
          allow-clear
          placeholder="按启用状态筛选"
          style="width: 160px"
        >
          <a-option value="true">启用</a-option>
          <a-option value="false">停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadFirstPage">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-card :bordered="false" class="section-gap" title="模板列表">
      <a-table
        :loading="loading"
        :columns="columns"
        :data="rows"
        row-key="id"
        :pagination="pagination"
        @page-change="handlePageChange"
        @page-size-change="handlePageSizeChange"
      >
        <template #template="{ record }">
          <div class="main-cell">{{ record.templateName }}</div>
          <div class="sub-cell">{{ record.templateCode }}</div>
        </template>
        <template #type="{ record }">
          <div class="main-cell">{{ record.nodeType }}</div>
          <div class="sub-cell">{{ record.category }}</div>
        </template>
        <template #scope="{ record }">
          <div class="tag-list">
            <a-tag v-for="item in record.applicableScopes || []" :key="item">
              {{ item }}
            </a-tag>
          </div>
          <div v-if="record.industryCodes?.length" class="sub-cell">
            行业：{{ record.industryCodes.join(' / ') }}
          </div>
        </template>
        <template #risk="{ record }">
          <div class="tag-list">
            <a-tag :color="getRiskColor(record.riskLevel)">
              {{ record.riskLevel }}
            </a-tag>
            <a-tag color="arcoblue">{{ record.costLevel }}</a-tag>
          </div>
        </template>
        <template #status="{ record }">
          <div class="tag-list">
            <a-tag :color="record.isActive ? 'green' : 'gray'">
              {{ record.isActive ? '启用' : '停用' }}
            </a-tag>
            <a-tag :color="record.isBuiltIn ? 'purple' : 'gold'">
              {{ record.isBuiltIn ? '内置' : '自定义' }}
            </a-tag>
          </div>
        </template>
        <template #updated="{ record }">
          <div class="main-cell">{{ record.updatedAt || '-' }}</div>
          <div class="sub-cell">{{ record.updatedBy || '-' }}</div>
        </template>
        <template #actions="{ record }">
          <a-space size="small">
            <a-link @click="openEdit(record)">编辑</a-link>
            <a-popconfirm
              v-if="!record.isBuiltIn"
              content="删除后不可恢复，确定删除该节点模板吗？"
              @ok="handleDelete(record)"
            >
              <a-link status="danger">删除</a-link>
            </a-popconfirm>
            <span v-else class="disabled-action">内置不可删</span>
          </a-space>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:visible="modalVisible"
      :title="editingId ? '编辑节点模板' : '新建节点模板'"
      width="880px"
      :on-before-ok="handleSubmit"
    >
      <a-form :model="form" layout="vertical">
        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-form-item field="templateName" label="模板名称">
              <a-input
                v-model="form.templateName"
                placeholder="例如：LLM 总结节点"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="templateCode" label="模板编码">
              <a-input
                v-model="form.templateCode"
                placeholder="例如：llm_summary_builtin"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="nodeType" label="节点类型">
              <a-select
                v-model="form.nodeType"
                placeholder="请选择节点类型"
                @change="handleNodeTypeChange"
              >
                <a-option
                  v-for="item in nodeTypeOptions"
                  :key="item.value"
                  :value="item.value"
                >
                  {{ item.label }}
                </a-option>
              </a-select>
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="category" label="模板分类">
              <a-input
                v-model="form.category"
                placeholder="例如：AI 生成 / 数据加载"
              />
            </a-form-item>
          </a-grid-item>
        </a-grid>

        <a-form-item field="description" label="模板说明">
          <a-textarea
            v-model="form.description"
            :auto-size="{ minRows: 2, maxRows: 4 }"
            placeholder="说明节点用途、约束和典型适用场景"
          />
        </a-form-item>

        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-form-item field="riskLevel" label="风险等级">
              <a-select v-model="form.riskLevel">
                <a-option value="low">low</a-option>
                <a-option value="medium">medium</a-option>
                <a-option value="high">high</a-option>
              </a-select>
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="costLevel" label="成本等级">
              <a-select v-model="form.costLevel">
                <a-option value="low">low</a-option>
                <a-option value="medium">medium</a-option>
                <a-option value="high">high</a-option>
              </a-select>
            </a-form-item>
          </a-grid-item>
        </a-grid>

        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-form-item field="applicableScopesText" label="适用范围">
              <a-input
                v-model="form.applicableScopesText"
                placeholder="多个值用英文逗号分隔，例如：platform,merchant"
              />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="industryCodesText" label="适用行业">
              <a-input
                v-model="form.industryCodesText"
                placeholder="多个值用英文逗号分隔，例如：electronics,beauty"
              />
            </a-form-item>
          </a-grid-item>
        </a-grid>

        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-form-item field="isBuiltIn" label="内置模板">
              <a-switch v-model="form.isBuiltIn" />
            </a-form-item>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-form-item field="isActive" label="启用模板">
              <a-switch v-model="form.isActive" />
            </a-form-item>
          </a-grid-item>
        </a-grid>

        <div class="template-detail-layout">
          <div class="node-config-panel">
            <div class="config-block-title">默认参数</div>
            <div
              v-if="getNodeConfigFields(form.nodeType).length"
              class="node-config-grid"
            >
              <div
                v-for="field in getNodeConfigFields(form.nodeType)"
                :key="field.key"
                :class="[
                  'node-config-item',
                  getNodeConfigFieldLayoutClass(field),
                ]"
              >
                <a-form-item :label="field.label" class="node-config-form-item">
                  <a-textarea
                    v-if="field.component === 'textarea'"
                    :model-value="String(getTemplateConfigFieldValue(field))"
                    :auto-size="{ minRows: 3, maxRows: 8 }"
                    :placeholder="field.placeholder"
                    @change="updateTemplateConfigField(field, $event)"
                  />
                  <a-input-number
                    v-else-if="field.component === 'number'"
                    mode="button"
                    :min="field.min"
                    :max="field.max"
                    :model-value="getTemplateNumberConfigFieldValue(field)"
                    :placeholder="field.placeholder"
                    @change="updateTemplateConfigField(field, $event)"
                  />
                  <a-select
                    v-else-if="field.component === 'select'"
                    :model-value="String(getTemplateConfigFieldValue(field))"
                    :placeholder="field.placeholder"
                    allow-clear
                    @change="updateTemplateConfigField(field, $event)"
                  >
                    <a-option
                      v-for="option in field.options || []"
                      :key="String(option.value)"
                      :value="option.value"
                    >
                      {{ option.label }}
                    </a-option>
                  </a-select>
                  <a-input
                    v-else
                    :model-value="String(getTemplateConfigFieldValue(field))"
                    :placeholder="field.placeholder"
                    @change="updateTemplateConfigField(field, $event)"
                  />
                  <div v-if="field.help" class="config-help">{{
                    field.help
                  }}</div>
                </a-form-item>
              </div>
            </div>
            <a-empty
              v-else
              description="当前节点类型没有专属默认参数，保持默认即可。"
            />
          </div>

          <div class="template-help-panel">
            <div class="config-block-title">节点帮助</div>
            <div class="template-help-summary">
              {{ getNodeHelpInfo(form.nodeType).summary }}
            </div>
            <div class="template-help-block">
              <div class="template-help-subtitle">后端主要输出</div>
              <div
                v-if="getNodeHelpInfo(form.nodeType).outputs.length"
                class="tag-list"
              >
                <a-tag
                  v-for="item in getNodeHelpInfo(form.nodeType).outputs"
                  :key="item"
                  color="arcoblue"
                >
                  {{ item }}
                </a-tag>
              </div>
              <div v-else class="config-help">当前没有专属输出字段</div>
            </div>
            <div class="template-help-block">
              <div class="template-help-subtitle">生效配置键</div>
              <div
                v-if="getNodeHelpInfo(form.nodeType).configKeys.length"
                class="tag-list"
              >
                <a-tag
                  v-for="item in getNodeHelpInfo(form.nodeType).configKeys"
                  :key="item"
                  color="green"
                >
                  {{ item }}
                </a-tag>
              </div>
              <div v-else class="config-help">当前节点通常不读取 config</div>
            </div>
            <div
              v-if="getNodeHelpInfo(form.nodeType).notes.length"
              class="template-help-block"
            >
              <div class="template-help-subtitle">使用提示</div>
              <div
                v-for="item in getNodeHelpInfo(form.nodeType).notes"
                :key="item"
                class="config-help"
              >
                {{ item }}
              </div>
            </div>
          </div>
        </div>

        <a-form-item field="defaultConfigJson" label="默认配置 JSON">
          <a-textarea
            v-model="form.defaultConfigJson"
            :auto-size="{ minRows: 4, maxRows: 8 }"
            placeholder='例如：{"temperature":0.3}'
          />
        </a-form-item>
        <a-form-item field="inputSchemaJson" label="输入 Schema JSON">
          <a-textarea
            v-model="form.inputSchemaJson"
            :auto-size="{ minRows: 4, maxRows: 8 }"
            placeholder='例如：{"type":"object","properties":{"prompt":{"type":"string"}}}'
          />
        </a-form-item>
        <a-form-item field="outputSchemaJson" label="输出 Schema JSON">
          <a-textarea
            v-model="form.outputSchemaJson"
            :auto-size="{ minRows: 4, maxRows: 8 }"
            placeholder='例如：{"type":"object","properties":{"text":{"type":"string"}}}'
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import type {
    WorkflowNodeTemplateItem,
    WorkflowNodeTemplatePayload,
  } from '@/api/admin';
  import {
    createAdminWorkflowNodeTemplate,
    deleteAdminWorkflowNodeTemplate,
    getAdminWorkflowNodeTemplates,
    updateAdminWorkflowNodeTemplate,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface NodeConfigFieldOption {
    label: string;
    value: string | number;
  }

  interface NodeConfigField {
    key: string;
    label: string;
    component: 'input' | 'textarea' | 'number' | 'select';
    placeholder?: string;
    help?: string;
    min?: number;
    max?: number;
    span?: number;
    layout?: 'full' | 'half' | 'third';
    defaultValue?: string | number;
    options?: NodeConfigFieldOption[];
  }

  interface NodeHelpInfo {
    summary: string;
    outputs: string[];
    configKeys: string[];
    notes: string[];
  }

  const nodeTypeOptions = [
    { value: 'start', label: '开始 / start' },
    { value: 'end', label: '结束 / end' },
    { value: 'load_context', label: '请求上下文装载 / load_context' },
    { value: 'load_shop_data', label: '店铺数据装载 / load_shop_data' },
    {
      value: 'load_ticket_context',
      label: '工单上下文装载 / load_ticket_context',
    },
    {
      value: 'load_report_history',
      label: '历史报告装载 / load_report_history',
    },
    { value: 'load_curated_facts', label: '精简事实装载 / load_curated_facts' },
    { value: 'load_collect_task', label: '采集任务装载 / load_collect_task' },
    { value: 'parse_document', label: '文档解析 / parse_document' },
    {
      value: 'generate_chart_payload',
      label: '图表载荷生成 / generate_chart_payload',
    },
    { value: 'format_markdown', label: 'Markdown 输出整理 / format_markdown' },
    { value: 'validate_output', label: '输出校验 / validate_output' },
    { value: 'validate_input', label: '输入校验 / validate_input' },
    { value: 'condition', label: '条件分支 / condition' },
    { value: 'merge', label: '汇合 / merge' },
    { value: 'delay', label: '延迟 / delay' },
    { value: 'calculate_metrics', label: '指标计算 / calculate_metrics' },
    { value: 'llm_generate', label: 'AI 生成 / llm_generate' },
    { value: 'llm_summary', label: 'AI 总结 / llm_summary' },
    { value: 'llm_extract', label: 'AI 抽取 / llm_extract' },
    { value: 'llm_classify', label: 'AI 分类 / llm_classify' },
    { value: 'llm_reasoning', label: 'AI 推理 / llm_reasoning' },
    { value: 'industry_custom', label: '行业专属 / industry_custom' },
    { value: 'skill_data_curator', label: '数据整理技能 / skill_data_curator' },
    { value: 'skill_trend_scorer', label: '趋势评分技能 / skill_trend_scorer' },
    {
      value: 'skill_calendar_reasoner',
      label: '日历推理技能 / skill_calendar_reasoner',
    },
    { value: 'skill_ad_planner', label: '广告计划技能 / skill_ad_planner' },
    {
      value: 'skill_goods_optimizer',
      label: '商品优化技能 / skill_goods_optimizer',
    },
    {
      value: 'skill_visualization_planner',
      label: '看板规划技能 / skill_visualization_planner',
    },
    {
      value: 'skill_monthly_plan_synthesizer',
      label: '月度计划汇总技能 / skill_monthly_plan_synthesizer',
    },
  ];
  const llmNodeTypes = new Set([
    'llm_generate',
    'llm_summary',
    'llm_extract',
    'llm_classify',
    'llm_reasoning',
    'industry_custom',
  ]);
  const planDaysNodeTypes = new Set([
    'validate_input',
    'skill_data_curator',
    'skill_calendar_reasoner',
    'skill_ad_planner',
    'skill_monthly_plan_synthesizer',
  ]);
  const llmNodeConfigFields: NodeConfigField[] = [
    {
      key: 'modelPreset',
      label: '模型预设',
      component: 'input',
      placeholder: '例如 report_standard / workflow_reasoning',
      help: '为空时按节点类型使用后端默认模型预设。',
      span: 12,
    },
    {
      key: 'systemPrompt',
      label: '系统提示词',
      component: 'textarea',
      placeholder: '定义该 AI 节点的系统角色和输出要求',
      help: '为空时由后端按节点类型自动补默认提示词。',
      span: 24,
    },
    {
      key: 'instruction',
      label: '节点指令',
      component: 'textarea',
      placeholder: '补充该模板的专属执行要求',
      help: '会作为额外上下文追加到该节点的 AI 调用中。',
      span: 24,
    },
  ];
  const planDaysConfigFields: NodeConfigField[] = [
    {
      key: 'planDays',
      label: '规划天数',
      component: 'number',
      placeholder: '默认 30',
      help: '为空时默认按 30 天处理，最大 90 天。',
      min: 1,
      max: 90,
      span: 12,
      defaultValue: 30,
    },
  ];
  const nodeConfigFieldMap: Record<string, NodeConfigField[]> = {
    load_curated_facts: [
      {
        key: 'factType',
        label: '事实类型',
        component: 'select',
        placeholder: '按业务模块自动推断',
        help: '为空时后端会根据业务模块自动选择默认事实类型。',
        span: 12,
        options: [
          { label: '店铺日报事实 / shop_daily_fact', value: 'shop_daily_fact' },
          { label: '广告日报事实 / ad_daily_fact', value: 'ad_daily_fact' },
          {
            label: '关键词日报事实 / keyword_daily_fact',
            value: 'keyword_daily_fact',
          },
          { label: '商品日报事实 / sku_daily_fact', value: 'sku_daily_fact' },
          {
            label: '评价日报事实 / review_daily_fact',
            value: 'review_daily_fact',
          },
        ],
      },
      {
        key: 'shopId',
        label: '店铺 ID',
        component: 'input',
        placeholder: '为空时使用当前请求 shopId',
        span: 12,
      },
      {
        key: 'limit',
        label: '最多装载条数',
        component: 'number',
        placeholder: '默认 20',
        min: 1,
        max: 100,
        span: 8,
        defaultValue: 20,
      },
      {
        key: 'days',
        label: '回溯天数',
        component: 'number',
        placeholder: '默认 30',
        min: 1,
        max: 365,
        span: 8,
        defaultValue: 30,
      },
      {
        key: 'minQualityScore',
        label: '最低质量分',
        component: 'number',
        placeholder: '默认 0',
        min: 0,
        max: 100,
        span: 8,
        defaultValue: 0,
      },
      {
        key: 'dateFrom',
        label: '开始日期',
        component: 'input',
        placeholder: 'YYYY-MM-DD，可留空',
        span: 12,
      },
      {
        key: 'dateTo',
        label: '结束日期',
        component: 'input',
        placeholder: 'YYYY-MM-DD，可留空',
        span: 12,
      },
    ],
    load_collect_task: [
      {
        key: 'jobId',
        label: '采集任务 ID',
        component: 'input',
        placeholder: '指定任务 ID，可留空',
        help: '为空时自动查当前店铺和业务模块下最近一条采集任务。',
        span: 12,
      },
      {
        key: 'shopId',
        label: '店铺 ID',
        component: 'input',
        placeholder: '为空时使用当前请求 shopId',
        span: 12,
      },
      {
        key: 'sourceType',
        label: '采集来源类型',
        component: 'select',
        placeholder: '按业务模块自动推断',
        span: 12,
        options: [
          { label: '报表分析 / report_analysis', value: 'report_analysis' },
          { label: '广告分析 / ad_analysis', value: 'ad_analysis' },
          { label: '关键词分析 / keyword_analysis', value: 'keyword_analysis' },
          { label: '商品分析 / sku_analysis', value: 'sku_analysis' },
          { label: '评价分析 / review_analysis', value: 'review_analysis' },
        ],
      },
    ],
    delay: [
      {
        key: 'delayMs',
        label: '延迟毫秒数',
        component: 'number',
        placeholder: '默认 500',
        help: '后端最大只会实际等待 2000 毫秒。',
        min: 0,
        max: 2000,
        span: 12,
        defaultValue: 500,
      },
    ],
    skill_trend_scorer: [
      {
        key: 'trendWindowDays',
        label: '趋势窗口天数',
        component: 'number',
        placeholder: '默认 7',
        help: '用于趋势对比窗口，建议 7 或 14 天。',
        min: 1,
        max: 60,
        span: 12,
        defaultValue: 7,
      },
    ],
  };
  const nodeHelpInfoMap: Record<string, NodeHelpInfo> = {
    start: {
      summary: '工作流起点节点，用来声明流程开始，本身不负责业务处理。',
      outputs: ['note'],
      configKeys: [],
      notes: ['通常只保留一个开始节点，并作为第一条链路起点。'],
    },
    end: {
      summary:
        '工作流终点节点，会把当前 lastOutput 收敛为 finalOutput 作为流程最终结果。',
      outputs: ['finalOutput'],
      configKeys: [],
      notes: ['建议保证只有一个明确终点，便于结果收敛和运行日志查看。'],
    },
    load_context: {
      summary:
        '装载本次请求自带的上下文，包括标题、提示词、补充文本、文件和输入参数。',
      outputs: ['request', 'summary'],
      configKeys: [],
      notes: [
        '当前版本基本不读取 config，主要把请求上下文标准化给后续节点使用。',
      ],
    },
    load_shop_data: {
      summary:
        '从数据库装载商户或店铺范围内的运行概况，如工作流运行次数、AI 加工次数和工单数量。',
      outputs: ['shopData', 'shopSummary'],
      configKeys: [],
      notes: ['作用域会根据当前是否带 shopId 自动切换为店铺或商户。'],
    },
    load_ticket_context: {
      summary: '按当前 bizId 读取工单详情、最近公开消息和状态流转记录。',
      outputs: ['ticketContext', 'ticketSummary'],
      configKeys: [],
      notes: ['当前主要依赖请求里的 bizId，不建议额外在 config 里补字段。'],
    },
    load_report_history: {
      summary:
        '读取当前范围内最近成功的工作流运行结果和 AI 加工历史，供后续节点参考。',
      outputs: ['reportHistory', 'reportHistoryCount', 'historyText'],
      configKeys: [],
      notes: ['适合放在 LLM 节点前，提供历史结果摘要作为参考上下文。'],
    },
    load_curated_facts: {
      summary:
        '从精简事实库读取经营事实数据，是月度经营计划类流程的重要事实底座。',
      outputs: ['curatedFacts', 'factType', 'dateRange', 'summary'],
      configKeys: [
        'factType',
        'shopId',
        'limit',
        'days',
        'minQualityScore',
        'dateFrom',
        'dateTo',
      ],
      notes: [
        '未填 factType 时会按业务模块自动推断；日期范围和回溯天数会共同影响查询结果。',
      ],
    },
    load_collect_task: {
      summary:
        '读取采集任务详情与绑定事实，适合把最近一次数据采集结果引入工作流。',
      outputs: [
        'collectTask',
        'collectTaskFacts',
        'collectTaskStats',
        'summary',
      ],
      configKeys: ['jobId', 'shopId', 'sourceType'],
      notes: ['jobId 为空时会按店铺和 sourceType 自动找最近一条采集任务。'],
    },
    parse_document: {
      summary:
        '把请求里的文本与文件内容做统一整理，供后续结构化分析或 AI 处理使用。',
      outputs: ['text', 'contentBlocks', 'fileCount'],
      configKeys: [],
      notes: ['适合放在上传文档后的前置节点，为后续节点提供统一文本输入。'],
    },
    generate_chart_payload: {
      summary: '把当前上下文整理成平台内置图表载荷，供看板或报表节点直接消费。',
      outputs: ['chartPayload', 'text'],
      configKeys: [],
      notes: ['当前为内置图表载荷生成逻辑，不需要额外配置参数。'],
    },
    format_markdown: {
      summary: '把最近节点文本整理为 Markdown 输出，适合收尾阶段统一格式。',
      outputs: ['text'],
      configKeys: [],
      notes: ['通常放在最终输出前，把文本包装成标准 Markdown。'],
    },
    validate_output: {
      summary: '校验当前 lastText 是否存在，给流程一个简单的输出可用性判断。',
      outputs: ['valid', 'message'],
      configKeys: [],
      notes: ['当前校验规则比较轻量，主要判断是否已有可用文本结果。'],
    },
    validate_input: {
      summary:
        '校验月度经营计划流程的关键输入，如 shopId、planDays 和源数据是否齐备。',
      outputs: ['valid', 'planDays', 'missingRequired', 'warnings', 'summary'],
      configKeys: ['planDays'],
      notes: ['适合放在月度规划类流程前段，提前拦截缺少源数据的请求。'],
    },
    condition: {
      summary:
        '条件分支节点，用于表达式选路，真正的分支判断通常由连线条件负责。',
      outputs: ['note'],
      configKeys: [],
      notes: ['建议把判断写在 edge.conditionExpr，而不是依赖节点 config。'],
    },
    merge: {
      summary:
        '汇合节点，用于合并上游链路结果并把当前 lastOutput 继续向下传递。',
      outputs: ['merged', 'finalOutput'],
      configKeys: [],
      notes: ['适合多分支流程在统一出口处使用。'],
    },
    delay: {
      summary: '延迟节点，用于短暂等待再继续执行，常用于串联需要缓冲的步骤。',
      outputs: ['delayMs', 'message'],
      configKeys: ['delayMs'],
      notes: ['后端最大实际等待 2000ms，超出会被截断。'],
    },
    calculate_metrics: {
      summary:
        '根据当前上下文做指标聚合和计算，输出可直接供后续决策节点使用的指标结果。',
      outputs: ['metrics', 'summary'],
      configKeys: [],
      notes: ['通常依赖前序装载节点提供的事实或任务结果。'],
    },
    skill_data_curator: {
      summary: '把多个来源事实统一整理为月度经营工作计划可消费的标准事实集合。',
      outputs: [
        'normalizedFacts',
        'dataCoverage',
        'missingDataFlags',
        'summary',
      ],
      configKeys: ['planDays'],
      notes: ['一般接在事实装载或采集任务装载节点之后。'],
    },
    skill_trend_scorer: {
      summary:
        '基于经营事实计算趋势评分、风险点和机会点，是后续规划节点的重要判断基础。',
      outputs: [
        'trendScore',
        'trendDirection',
        'riskPoints',
        'opportunityPoints',
        'summary',
      ],
      configKeys: ['trendWindowDays'],
      notes: ['趋势窗口越大越平滑，越小越敏感。'],
    },
    skill_calendar_reasoner: {
      summary: '结合趋势和经营周期，推导未来重点经营日期、防御日期和日历事件。',
      outputs: ['calendarEvents', 'boostedDates', 'defensiveDates', 'summary'],
      configKeys: ['planDays'],
      notes: ['通常依赖趋势评分节点的输出。'],
    },
    skill_ad_planner: {
      summary: '生成未来一段时间的广告投放计划和预算建议。',
      outputs: ['adPlan', 'summary'],
      configKeys: ['planDays'],
      notes: ['一般放在日历推理和趋势评分之后，效果更稳定。'],
    },
    skill_goods_optimizer: {
      summary: '产出商品优化建议、素材检查项和商品任务清单。',
      outputs: [
        'goodsOptimizationTasks',
        'goodsOptimizationPlan',
        'assetChecklist',
        'summary',
      ],
      configKeys: [],
      notes: ['依赖事实整理、广告计划和趋势节点的结果。'],
    },
    skill_visualization_planner: {
      summary: '生成月度经营看板结构、组件布局和图表载荷。',
      outputs: ['dashboardSchema', 'summary'],
      configKeys: [],
      notes: ['适合在广告计划和商品优化之后生成最终展示结构。'],
    },
    skill_monthly_plan_synthesizer: {
      summary: '汇总趋势、日历、广告和商品计划，生成最终月度经营工作计划。',
      outputs: [
        'executiveSummary',
        'monthlyPlan',
        'finalReportMarkdown',
        'dashboardSchema',
        'summary',
      ],
      configKeys: ['planDays'],
      notes: ['通常作为月度经营类流程的总装节点。'],
    },
  };

  const loading = ref(false);
  const modalVisible = ref(false);
  const editingId = ref('');
  const allRows = ref<WorkflowNodeTemplateItem[]>([]);
  const rows = ref<WorkflowNodeTemplateItem[]>([]);
  const useClientPagination = ref(false);
  const pagination = reactive({
    current: 1,
    pageSize: 10,
    total: 0,
    showTotal: true,
    showPageSize: true,
    pageSizeOptions: [10, 20, 50, 100],
  });
  const filters = reactive({
    keyword: '',
    category: '',
    nodeType: '',
    riskLevel: '',
    isActive: '',
  });
  const form = reactive({
    templateCode: '',
    templateName: '',
    nodeType: 'llm_summary',
    category: '',
    description: '',
    defaultConfigJson: '{}',
    inputSchemaJson: '{}',
    outputSchemaJson: '{}',
    applicableScopesText: 'platform,merchant',
    industryCodesText: '',
    riskLevel: 'low',
    costLevel: 'low',
    isBuiltIn: false,
    isActive: true,
  });

  const columns = computed<TableColumnData[]>(() => [
    { title: '模板', dataIndex: 'template', slotName: 'template' },
    { title: '节点类型', dataIndex: 'type', slotName: 'type', width: 220 },
    { title: '作用域', dataIndex: 'scope', slotName: 'scope', width: 220 },
    { title: '风险 / 成本', dataIndex: 'risk', slotName: 'risk', width: 180 },
    { title: '状态', dataIndex: 'status', slotName: 'status', width: 180 },
    {
      title: '更新时间',
      dataIndex: 'updated',
      slotName: 'updated',
      width: 180,
    },
    { title: '操作', dataIndex: 'actions', slotName: 'actions', width: 180 },
  ]);

  const metrics = computed(() => {
    const metricRows = useClientPagination.value ? allRows.value : rows.value;
    const activeCount = metricRows.filter((item) => item.isActive).length;
    const builtInCount = metricRows.filter((item) => item.isBuiltIn).length;
    const highRiskCount = metricRows.filter(
      (item) => item.riskLevel === 'high'
    ).length;
    return [
      {
        label: '模板总数',
        value: String(pagination.total),
        hint: '当前筛选条件下的节点模板总量',
      },
      {
        label: '启用模板',
        value: String(activeCount),
        hint: '可被工作流设计器直接选用的模板',
      },
      {
        label: '内置模板',
        value: String(builtInCount),
        hint: '系统默认维护的基础节点模板',
      },
      {
        label: '高风险模板',
        value: String(highRiskCount),
        hint: '建议在审查与发布前重点复核',
      },
    ];
  });

  const splitCommaValues = (value: string) =>
    value
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);

  const safeParseObject = (raw: string) => {
    try {
      const parsed = JSON.parse(raw || '{}');
      return typeof parsed === 'object' && parsed ? parsed : {};
    } catch (error) {
      return {};
    }
  };

  const getNodeConfigFields = (nodeType: string): NodeConfigField[] => {
    if (llmNodeTypes.has(nodeType)) return llmNodeConfigFields;
    if (planDaysNodeTypes.has(nodeType)) return planDaysConfigFields;
    return nodeConfigFieldMap[nodeType] || [];
  };

  const getNodeHelpInfo = (nodeType: string): NodeHelpInfo => {
    if (nodeHelpInfoMap[nodeType]) {
      return nodeHelpInfoMap[nodeType];
    }
    if (llmNodeTypes.has(nodeType)) {
      return {
        summary:
          'LLM 节点会基于当前上下文调用模型，适合做生成、总结、抽取、分类或推理。',
        outputs: ['text', 'usage', 'modelPreset'],
        configKeys: ['modelPreset', 'systemPrompt', 'instruction'],
        notes: ['systemPrompt 为空时会按节点类型自动补默认提示词。'],
      };
    }
    const configKeys = getNodeConfigFields(nodeType).map((item) => item.key);
    return {
      summary: '该节点类型已受工作流引擎支持，可结合上下文和链路位置使用。',
      outputs: [],
      configKeys,
      notes: ['如需更强控制，可在默认配置 JSON 中继续补充字段。'],
    };
  };

  const getNodeConfigFieldLayoutClass = (field: NodeConfigField) => {
    if (field.layout === 'full') return 'node-config-item--full';
    if (field.layout === 'third') return 'node-config-item--third';
    if (field.layout === 'half') return 'node-config-item--half';
    if (field.component === 'textarea') return 'node-config-item--full';
    if (field.component === 'number') return 'node-config-item--third';
    return 'node-config-item--half';
  };

  const setTemplateConfig = (payload: Record<string, unknown>) => {
    const nextConfig = Object.entries(payload).reduce<Record<string, unknown>>(
      (result, [key, value]) => {
        if (value === '' || value === null || value === undefined) {
          return result;
        }
        if (typeof value === 'number' && Number.isNaN(value)) {
          return result;
        }
        result[key] = value;
        return result;
      },
      {}
    );
    form.defaultConfigJson = JSON.stringify(nextConfig, null, 2);
  };

  const ensureTemplateConfigDefaults = () => {
    const config = safeParseObject(form.defaultConfigJson);
    let changed = false;
    getNodeConfigFields(form.nodeType).forEach((field) => {
      if (
        field.defaultValue !== undefined &&
        !Object.prototype.hasOwnProperty.call(config, field.key)
      ) {
        config[field.key] = field.defaultValue;
        changed = true;
      }
    });
    if (changed) {
      setTemplateConfig(config);
    }
  };

  const getTemplateConfigFieldValue = (field: NodeConfigField) => {
    const config = safeParseObject(form.defaultConfigJson);
    if (Object.prototype.hasOwnProperty.call(config, field.key)) {
      return config[field.key] as string | number;
    }
    return field.defaultValue ?? '';
  };

  const getTemplateNumberConfigFieldValue = (field: NodeConfigField) => {
    const value = getTemplateConfigFieldValue(field);
    return typeof value === 'number' ? value : undefined;
  };

  const updateTemplateConfigField = (
    field: NodeConfigField,
    value: unknown
  ) => {
    const config = safeParseObject(form.defaultConfigJson);
    if (field.component === 'number') {
      if (value === '' || value === null || value === undefined) {
        delete config[field.key];
      } else {
        const numericValue =
          typeof value === 'number' ? value : Number(String(value));
        if (Number.isFinite(numericValue)) {
          config[field.key] = numericValue;
        } else {
          delete config[field.key];
        }
      }
      setTemplateConfig(config);
      return;
    }

    const text = String(value ?? '').trim();
    if (text) {
      config[field.key] = text;
    } else {
      delete config[field.key];
    }
    setTemplateConfig(config);
  };

  const handleNodeTypeChange = () => {
    ensureTemplateConfigDefaults();
  };

  const getRiskColor = (riskLevel: string) => {
    if (riskLevel === 'high') return 'red';
    if (riskLevel === 'medium') return 'orange';
    return 'green';
  };

  const buildPayload = (): WorkflowNodeTemplatePayload => ({
    templateCode: form.templateCode.trim(),
    templateName: form.templateName.trim(),
    nodeType: form.nodeType.trim(),
    category: form.category.trim(),
    description: form.description.trim(),
    defaultConfigJson: form.defaultConfigJson.trim(),
    inputSchemaJson: form.inputSchemaJson.trim(),
    outputSchemaJson: form.outputSchemaJson.trim(),
    applicableScopes: splitCommaValues(form.applicableScopesText),
    industryCodes: splitCommaValues(form.industryCodesText),
    riskLevel: form.riskLevel.trim(),
    costLevel: form.costLevel.trim(),
    isBuiltIn: form.isBuiltIn,
    isActive: form.isActive,
  });

  const resetForm = () => {
    editingId.value = '';
    form.templateCode = '';
    form.templateName = '';
    form.nodeType = 'llm_summary';
    form.category = '';
    form.description = '';
    form.defaultConfigJson = '{}';
    form.inputSchemaJson = '{}';
    form.outputSchemaJson = '{}';
    form.applicableScopesText = 'platform,merchant';
    form.industryCodesText = '';
    form.riskLevel = 'low';
    form.costLevel = 'low';
    form.isBuiltIn = false;
    form.isActive = true;
    ensureTemplateConfigDefaults();
  };

  const loadData = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminWorkflowNodeTemplates({
        ...filters,
        page: pagination.current,
        pageSize: pagination.pageSize,
      });
      const fetchedRows = Array.isArray(data.rows) ? data.rows : [];
      const total = Number(data.total);
      const page = Number(data.page);
      const pageSize = Number(data.pageSize);
      const hasServerPagination =
        Number.isFinite(total) &&
        Number.isFinite(page) &&
        Number.isFinite(pageSize) &&
        page > 0 &&
        pageSize > 0;

      if (hasServerPagination) {
        useClientPagination.value = false;
        allRows.value = fetchedRows;
        rows.value = fetchedRows;
        pagination.total = total;
        pagination.current = page;
        pagination.pageSize = pageSize;
      } else {
        useClientPagination.value = true;
        allRows.value = fetchedRows;
        pagination.total = fetchedRows.length;
        const maxPage = Math.max(
          1,
          Math.ceil(fetchedRows.length / pagination.pageSize)
        );
        if (pagination.current > maxPage) {
          pagination.current = maxPage;
        }
        const start = (pagination.current - 1) * pagination.pageSize;
        rows.value = fetchedRows.slice(start, start + pagination.pageSize);
      }
    } catch (error) {
      Message.error('加载节点模板失败');
    } finally {
      loading.value = false;
    }
  };

  const loadFirstPage = () => {
    pagination.current = 1;
    loadData();
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.category = '';
    filters.nodeType = '';
    filters.riskLevel = '';
    filters.isActive = '';
    loadFirstPage();
  };

  const handlePageChange = (page: number) => {
    pagination.current = page;
    if (useClientPagination.value) {
      const start = (pagination.current - 1) * pagination.pageSize;
      rows.value = allRows.value.slice(start, start + pagination.pageSize);
      return;
    }
    loadData();
  };

  const handlePageSizeChange = (pageSize: number) => {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    if (useClientPagination.value) {
      rows.value = allRows.value.slice(0, pagination.pageSize);
      pagination.total = allRows.value.length;
      return;
    }
    loadData();
  };

  const reloadCurrentPageWithFallback = async () => {
    await loadData();
    if (!rows.value.length && pagination.current > 1) {
      pagination.current -= 1;
      await loadData();
    }
  };

  const openCreate = () => {
    resetForm();
    modalVisible.value = true;
  };

  const openEdit = (record: WorkflowNodeTemplateItem) => {
    editingId.value = record.id;
    form.templateCode = record.templateCode || '';
    form.templateName = record.templateName || '';
    form.nodeType = record.nodeType || 'llm_summary';
    form.category = record.category || '';
    form.description = record.description || '';
    form.defaultConfigJson = record.defaultConfigJson || '{}';
    form.inputSchemaJson = record.inputSchemaJson || '{}';
    form.outputSchemaJson = record.outputSchemaJson || '{}';
    form.applicableScopesText = (record.applicableScopes || []).join(',');
    form.industryCodesText = (record.industryCodes || []).join(',');
    form.riskLevel = record.riskLevel || 'low';
    form.costLevel = record.costLevel || 'low';
    form.isBuiltIn = record.isBuiltIn;
    form.isActive = record.isActive;
    ensureTemplateConfigDefaults();
    modalVisible.value = true;
  };

  const handleSubmit = async () => {
    try {
      const payload = buildPayload();
      if (editingId.value) {
        await updateAdminWorkflowNodeTemplate(editingId.value, payload);
        Message.success('节点模板已更新');
      } else {
        await createAdminWorkflowNodeTemplate(payload);
        Message.success('节点模板已创建');
      }
      modalVisible.value = false;
      resetForm();
      await reloadCurrentPageWithFallback();
      return true;
    } catch (error) {
      Message.error('保存节点模板失败，请检查必填项与 JSON 格式');
      return false;
    }
  };

  const handleDelete = async (record: WorkflowNodeTemplateItem) => {
    try {
      await deleteAdminWorkflowNodeTemplate(record.id);
      Message.success('节点模板已删除');
      await reloadCurrentPageWithFallback();
    } catch (error) {
      Message.error('删除节点模板失败');
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '新建模板') {
      openCreate();
      return;
    }
    loadFirstPage();
  };

  onMounted(loadData);
</script>

<style scoped lang="less">
  .section-gap {
    margin-top: 16px;
  }

  .main-cell {
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .disabled-action {
    color: var(--color-text-4);
    font-size: 12px;
  }

  .tag-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .config-block-title {
    margin: 4px 0 12px;
    font-weight: 600;
    line-height: 1.5;
  }

  .config-help {
    margin-top: 6px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .template-detail-layout {
    display: grid;
    grid-template-columns: minmax(0, 1.7fr) minmax(260px, 1fr);
    gap: 12px;
    margin-bottom: 16px;
    align-items: start;
  }

  .node-config-panel,
  .template-help-panel {
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    background: var(--color-fill-1);
  }

  .node-config-grid {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    gap: 12px;
    align-items: start;
  }

  .node-config-item {
    min-width: 0;
    grid-column: span 6;
  }

  .node-config-item--full {
    grid-column: 1 / -1;
  }

  .node-config-item--half {
    grid-column: span 6;
  }

  .node-config-item--third {
    grid-column: span 4;
  }

  :deep(.node-config-form-item) {
    margin-bottom: 0;
  }

  :deep(.node-config-form-item .arco-form-item-label-col) {
    white-space: normal;
  }

  :deep(.node-config-form-item .arco-form-item-label-item) {
    line-height: 1.5;
    white-space: normal;
    word-break: break-word;
  }

  :deep(.node-config-form-item .arco-form-item-content-flex) {
    align-items: stretch;
    min-width: 0;
  }

  :deep(.node-config-form-item .arco-form-item-content-wrapper),
  :deep(.node-config-form-item .arco-form-item-content),
  :deep(.node-config-form-item .arco-input-wrapper),
  :deep(.node-config-form-item .arco-textarea-wrapper),
  :deep(.node-config-form-item .arco-select-view),
  :deep(.node-config-form-item .arco-input-number) {
    width: 100%;
    min-width: 0;
  }

  .template-help-summary {
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .template-help-block + .template-help-block {
    margin-top: 12px;
  }

  .template-help-subtitle {
    margin-bottom: 6px;
    font-weight: 600;
    font-size: 12px;
  }

  @media (max-width: 1200px) {
    .template-detail-layout {
      grid-template-columns: 1fr;
    }

    .node-config-item,
    .node-config-item--half,
    .node-config-item--third {
      grid-column: span 6;
    }
  }

  @media (max-width: 992px) {
    .node-config-item,
    .node-config-item--half,
    .node-config-item--third,
    .node-config-item--full {
      grid-column: 1 / -1;
    }
  }
</style>
