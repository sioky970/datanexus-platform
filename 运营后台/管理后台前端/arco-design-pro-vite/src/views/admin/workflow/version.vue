<template>
  <div class="workflow-version-page">
    <PageHero
      title="版本治理"
      subtitle="Workflow Version Governance"
      description="管理员可在这里创建版本、通过节点与连线配置工作流结构、执行带断言的版本测试，并完成发布与回滚。"
      :actions="['刷新', '返回设计页', '进入测试中心']"
      @action-click="handleHeroAction"
    />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="8">
        <a-card :bordered="false" title="创建新版本">
          <a-form :model="createForm" layout="vertical">
            <a-form-item field="versionNo" label="版本号">
              <a-input
                v-model="createForm.versionNo"
                placeholder="例如 v1.0.0"
              />
            </a-form-item>
            <a-form-item field="changeLog" label="版本说明">
              <a-textarea
                v-model="createForm.changeLog"
                :auto-size="{ minRows: 3, maxRows: 5 }"
              />
            </a-form-item>
            <a-button
              type="primary"
              :loading="creating"
              @click="handleCreateVersion"
            >
              创建草稿版本
            </a-button>
          </a-form>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="版本列表">
          <a-table
            :columns="columns"
            :data="versions"
            row-key="id"
            :pagination="false"
          >
            <template #status="{ record }">
              <a-tag :color="getStatusColor(record.status)">
                {{ getStatusLabel(record.status) }}
              </a-tag>
            </template>
            <template #actions="{ record }">
              <a-space size="mini">
                <a-link @click="selectVersion(record.id)">编辑</a-link>
                <a-tooltip
                  :content="getDeleteVersionBlockReason(record)"
                  :disabled="!getDeleteVersionBlockReason(record)"
                >
                  <a-link
                    status="danger"
                    :disabled="!!getDeleteVersionBlockReason(record)"
                    @click="handleDeleteVersion(record)"
                  >
                    删除
                  </a-link>
                </a-tooltip>
              </a-space>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="16">
        <a-card :bordered="false" title="版本定义编辑">
          <a-alert type="info" show-icon class="section-gap-sm">
            这里维护的是后端可直接执行的工作流定义，节点类型与连线条件会按运行引擎支持的协议输出为
            JSON。
          </a-alert>
          <a-form :model="editorForm" layout="vertical">
            <a-grid :cols="24" :col-gap="12">
              <a-grid-item :span="8">
                <a-form-item field="versionNo" label="版本号">
                  <a-input
                    v-model="editorForm.versionNo"
                    :disabled="!selectedVersionId"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="16">
                <a-form-item field="changeLog" label="变更说明">
                  <a-input
                    v-model="editorForm.changeLog"
                    :disabled="!selectedVersionId"
                  />
                </a-form-item>
              </a-grid-item>
            </a-grid>
          </a-form>

          <a-tabs v-model:active-key="editorTabKey" class="section-gap">
            <a-tab-pane key="designer" title="可视化设计器">
              <a-grid :cols="24" :col-gap="16">
                <a-grid-item :span="14">
                  <a-card
                    :bordered="false"
                    class="designer-card"
                    title="节点设计器"
                  >
                    <template #extra>
                      <a-space>
                        <a-button
                          size="small"
                          :disabled="!selectedVersionId"
                          @click="addNode"
                        >
                          新增节点
                        </a-button>
                        <a-button
                          size="small"
                          :disabled="!selectedVersionId"
                          @click="fillDefaultDefinition"
                        >
                          默认骨架
                        </a-button>
                        <a-button
                          size="small"
                          type="primary"
                          :disabled="!selectedVersionId"
                          @click="fillDataCurationReportDefinition"
                        >
                          数据治理报表模板
                        </a-button>
                      </a-space>
                    </template>
                    <div v-if="designerNodes.length" class="designer-list">
                      <div
                        v-for="(node, index) in designerNodes"
                        :key="node.id"
                        class="designer-node designer-node--summary"
                      >
                        <div class="designer-node-head">
                          <div class="designer-node-head-main">
                            <div class="designer-node-index">
                              节点 {{ index + 1 }}
                            </div>
                            <div class="designer-node-title-row">
                              <span class="designer-node-title">
                                {{ node.title || '未命名节点' }}
                              </span>
                              <a-tag size="small" color="arcoblue">
                                {{ getNodeTypePrimaryLabel(node.type) }}
                              </a-tag>
                            </div>
                            <div class="designer-node-meta">
                              <span>编码：{{ node.code || '-' }}</span>
                              <span>{{ getNodeConfigStatusText(node) }}</span>
                            </div>
                          </div>
                          <a-space>
                            <a-button
                              size="mini"
                              :disabled="index === 0"
                              @click="moveNode(index, -1)"
                            >
                              上移
                            </a-button>
                            <a-button
                              size="mini"
                              :disabled="index === designerNodes.length - 1"
                              @click="moveNode(index, 1)"
                            >
                              下移
                            </a-button>
                            <a-button
                              size="mini"
                              type="primary"
                              @click="openNodeEditor(node)"
                            >
                              编辑节点
                            </a-button>
                            <a-button
                              size="mini"
                              status="danger"
                              @click="removeNode(index)"
                            >
                              删除
                            </a-button>
                          </a-space>
                        </div>
                        <div class="designer-node-summary">
                          <div class="designer-node-summary-item">
                            <div class="designer-node-summary-label"
                              >参数概况</div
                            >
                            <div class="designer-node-summary-value">
                              {{
                                getNodeConfigSummary(node) ||
                                '当前节点未填写专属参数，使用默认行为'
                              }}
                            </div>
                          </div>
                          <div class="designer-node-summary-item">
                            <div class="designer-node-summary-label"
                              >节点说明</div
                            >
                            <div class="designer-node-summary-value">
                              {{ getNodeHelpInfo(node.type).summary }}
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>
                    <a-empty v-else description="请选择版本后开始设计节点" />
                  </a-card>
                </a-grid-item>

                <a-grid-item :span="10">
                  <a-card
                    :bordered="false"
                    class="designer-card"
                    title="连线规则"
                  >
                    <template #extra>
                      <a-space>
                        <a-button size="small" @click="edgeFaqVisible = true">
                          规则说明
                        </a-button>
                        <a-button
                          size="small"
                          :disabled="!selectedVersionId"
                          @click="addEdge"
                        >
                          新增连线
                        </a-button>
                      </a-space>
                    </template>
                    <div class="edge-rule-tip">
                      <div class="edge-rule-tip-title">连线规则怎么理解？</div>
                      <div class="edge-rule-tip-text">
                        `from` 表示从哪个节点出发，`to`
                        表示流转到哪个节点，`conditionExpr`
                        留空时表示默认命中；填写表达式后，只有条件为真才会走这条连线。
                      </div>
                    </div>
                    <div v-if="designerEdges.length" class="designer-list">
                      <div
                        v-for="(edge, index) in designerEdges"
                        :key="edge.id"
                        class="designer-edge"
                      >
                        <div class="designer-node-head">
                          <span>连线 {{ index + 1 }}</span>
                          <a-button
                            size="mini"
                            status="danger"
                            @click="removeEdge(index)"
                          >
                            删除
                          </a-button>
                        </div>
                        <div class="edge-field-label">来源节点</div>
                        <a-select
                          v-model="edge.from"
                          class="section-gap-xs"
                          placeholder="选择来源节点"
                          @change="syncDefinitionFromDesigner"
                        >
                          <a-option
                            v-for="node in designerNodes"
                            :key="node.id"
                            :value="node.code"
                          >
                            {{ getEdgeNodeDisplayName(node) }}
                          </a-option>
                        </a-select>
                        <div class="edge-field-label">目标节点</div>
                        <a-select
                          v-model="edge.to"
                          class="section-gap-xs"
                          placeholder="选择目标节点"
                          @change="syncDefinitionFromDesigner"
                        >
                          <a-option
                            v-for="node in designerNodes"
                            :key="node.id"
                            :value="node.code"
                          >
                            {{ getEdgeNodeDisplayName(node) }}
                          </a-option>
                        </a-select>
                        <div class="edge-field-label">
                          命中条件
                          <span class="edge-field-label-tip">
                            留空表示默认通路
                          </span>
                        </div>
                        <a-input
                          v-model="edge.conditionExpr"
                          placeholder="例如 result.valid === true"
                          @change="syncDefinitionFromDesigner"
                        />
                        <div class="edge-rule-summary">
                          <div class="edge-rule-summary-title">规则解读</div>
                          <div class="edge-rule-summary-text">
                            {{ getEdgeRuleSummary(edge) }}
                          </div>
                        </div>
                      </div>
                    </div>
                    <a-empty v-else description="当前没有连线规则" />
                  </a-card>
                </a-grid-item>
              </a-grid>

              <div class="edge-faq-float">
                <transition name="edge-faq">
                  <div v-if="edgeFaqVisible" class="edge-faq-panel">
                    <div class="edge-faq-header">
                      <div>
                        <div class="edge-faq-title">连线规则 FAQ</div>
                        <div class="edge-faq-subtitle">
                          帮助理解节点之间如何流转
                        </div>
                      </div>
                      <a-button
                        size="mini"
                        type="text"
                        @click="edgeFaqVisible = false"
                      >
                        关闭
                      </a-button>
                    </div>
                    <div class="edge-faq-list">
                      <div
                        v-for="item in edgeFaqItems"
                        :key="item.question"
                        class="edge-faq-item"
                      >
                        <div class="edge-faq-question">
                          {{ item.question }}
                        </div>
                        <div class="edge-faq-answer">{{ item.answer }}</div>
                      </div>
                    </div>
                  </div>
                </transition>
              </div>

              <a-modal
                :visible="nodeEditorVisible"
                :width="960"
                unmount-on-close
                title="编辑节点"
                @cancel="closeNodeEditor"
              >
                <template v-if="currentEditingNode">
                  <a-alert type="info" show-icon class="section-gap-sm">
                    在弹窗中集中调整节点基础信息、参数配置和高级
                    JSON，避免列表区域过度拥挤。
                  </a-alert>
                  <a-grid :cols="24" :col-gap="12">
                    <a-grid-item :span="8">
                      <a-form-item label="节点编码">
                        <a-input
                          v-model="currentEditingNode.code"
                          placeholder="例如 llm_summary"
                          @change="syncDefinitionFromDesigner"
                        />
                      </a-form-item>
                    </a-grid-item>
                    <a-grid-item :span="8">
                      <a-form-item label="节点类型">
                        <a-select
                          v-model="currentEditingNode.type"
                          @change="handleNodeTypeChange(currentEditingNode)"
                        >
                          <a-option
                            v-for="option in workflowNodeTypeOptions"
                            :key="option.value"
                            :value="option.value"
                          >
                            {{ option.label }}
                          </a-option>
                        </a-select>
                      </a-form-item>
                    </a-grid-item>
                    <a-grid-item :span="8">
                      <a-form-item label="显示标题">
                        <a-input
                          v-model="currentEditingNode.title"
                          placeholder="例如 AI 总结"
                          @change="syncDefinitionFromDesigner"
                        />
                      </a-form-item>
                    </a-grid-item>
                  </a-grid>
                  <div class="node-detail-layout section-gap-sm">
                    <div class="node-config-panel">
                      <header class="node-config-header">
                        <div class="node-config-header-main">
                          <div class="node-config-title">节点参数</div>
                          <div class="node-config-header-meta">
                            <a-tag size="small" color="arcoblue">
                              {{
                                getNodeTypePrimaryLabel(currentEditingNode.type)
                              }}
                            </a-tag>
                            <a-tag size="small">
                              {{
                                getNodeConfigFields(currentEditingNode.type)
                                  .length
                              }}
                              个字段
                            </a-tag>
                          </div>
                        </div>
                        <a-button
                          v-if="
                            getNodeConfigFields(currentEditingNode.type).length
                          "
                          size="mini"
                          @click="resetAllNodeConfigFields(currentEditingNode)"
                        >
                          全部恢复默认
                        </a-button>
                      </header>
                      <div
                        v-if="
                          getNodeConfigFields(currentEditingNode.type).length
                        "
                        class="node-config-grid"
                      >
                        <div
                          v-for="field in getNodeConfigFields(
                            currentEditingNode.type
                          )"
                          :key="field.key"
                          :class="[
                            'node-config-item',
                            getNodeConfigFieldLayoutClass(field),
                          ]"
                        >
                          <div class="node-config-field">
                            <div class="node-config-field-head">
                              <div class="node-config-field-label">
                                <span class="node-config-field-label-text">
                                  {{ field.label }}
                                </span>
                                <a-tag
                                  size="small"
                                  :color="getFieldComponentColor(field)"
                                  class="node-config-field-type"
                                >
                                  {{ getFieldComponentLabel(field) }}
                                </a-tag>
                                <a-tooltip
                                  v-if="field.help"
                                  :content="field.help"
                                >
                                  <span
                                    class="node-config-field-help-icon"
                                    tabindex="0"
                                  >
                                    ?
                                  </span>
                                </a-tooltip>
                              </div>
                              <a-button
                                v-if="
                                  hasNodeConfigFieldDefault(field) &&
                                  isNodeConfigFieldChanged(
                                    currentEditingNode,
                                    field
                                  )
                                "
                                size="mini"
                                type="text"
                                class="node-config-field-reset"
                                @click="
                                  resetNodeConfigField(
                                    currentEditingNode,
                                    field
                                  )
                                "
                              >
                                还原
                              </a-button>
                            </div>
                            <div class="node-config-field-control">
                              <a-textarea
                                v-if="field.component === 'textarea'"
                                :model-value="
                                  String(
                                    getNodeConfigFieldValue(
                                      currentEditingNode,
                                      field
                                    )
                                  )
                                "
                                :auto-size="{ minRows: 3, maxRows: 8 }"
                                :placeholder="field.placeholder"
                                @change="
                                  updateNodeConfigField(
                                    currentEditingNode,
                                    field,
                                    $event
                                  )
                                "
                              />
                              <a-input-number
                                v-else-if="field.component === 'number'"
                                mode="button"
                                :min="field.min"
                                :max="field.max"
                                :model-value="
                                  getNodeNumberConfigFieldValue(
                                    currentEditingNode,
                                    field
                                  )
                                "
                                :placeholder="field.placeholder"
                                @change="
                                  updateNodeConfigField(
                                    currentEditingNode,
                                    field,
                                    $event
                                  )
                                "
                              />
                              <a-select
                                v-else-if="field.component === 'select'"
                                :model-value="
                                  String(
                                    getNodeConfigFieldValue(
                                      currentEditingNode,
                                      field
                                    )
                                  )
                                "
                                :placeholder="field.placeholder"
                                allow-clear
                                @change="
                                  updateNodeConfigField(
                                    currentEditingNode,
                                    field,
                                    $event
                                  )
                                "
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
                                :model-value="
                                  String(
                                    getNodeConfigFieldValue(
                                      currentEditingNode,
                                      field
                                    )
                                  )
                                "
                                :placeholder="field.placeholder"
                                allow-clear
                                @change="
                                  updateNodeConfigField(
                                    currentEditingNode,
                                    field,
                                    $event
                                  )
                                "
                              />
                            </div>
                            <div v-if="field.help" class="node-config-help">
                              {{ field.help }}
                            </div>
                          </div>
                        </div>
                      </div>
                      <div v-else class="node-config-empty">
                        <div class="node-config-empty-icon">
                          <span class="node-config-empty-icon-dot" />
                          <span class="node-config-empty-icon-dot" />
                          <span class="node-config-empty-icon-dot" />
                        </div>
                        <div class="node-config-empty-title">
                          当前节点类型没有专属参数
                        </div>
                        <div class="node-config-empty-subtitle">
                          保持默认即可，引擎会按节点类型自动补齐运行所需字段。
                        </div>
                      </div>
                    </div>
                    <div class="node-help-panel">
                      <div class="node-config-title">节点帮助</div>
                      <div class="node-help-summary">
                        {{ getNodeHelpInfo(currentEditingNode.type).summary }}
                      </div>
                      <div class="node-help-block">
                        <div class="node-help-subtitle">后端主要输出</div>
                        <div
                          v-if="
                            getNodeHelpInfo(currentEditingNode.type).outputs
                              .length
                          "
                          class="node-help-tags"
                        >
                          <a-tag
                            v-for="item in getNodeHelpInfo(
                              currentEditingNode.type
                            ).outputs"
                            :key="item"
                            color="arcoblue"
                          >
                            {{ item }}
                          </a-tag>
                        </div>
                        <div v-else class="node-help-empty">
                          当前没有专属输出字段
                        </div>
                      </div>
                      <div class="node-help-block">
                        <div class="node-help-subtitle">生效配置键</div>
                        <div
                          v-if="
                            getNodeHelpInfo(currentEditingNode.type).configKeys
                              .length
                          "
                          class="node-help-tags"
                        >
                          <a-tag
                            v-for="item in getNodeHelpInfo(
                              currentEditingNode.type
                            ).configKeys"
                            :key="item"
                            color="green"
                          >
                            {{ item }}
                          </a-tag>
                        </div>
                        <div v-else class="node-help-empty">
                          当前节点通常不读取 config
                        </div>
                      </div>
                      <div
                        v-if="
                          getNodeHelpInfo(currentEditingNode.type).notes.length
                        "
                        class="node-help-block"
                      >
                        <div class="node-help-subtitle">使用提示</div>
                        <div
                          v-for="item in getNodeHelpInfo(
                            currentEditingNode.type
                          ).notes"
                          :key="item"
                          class="node-help-note"
                        >
                          {{ item }}
                        </div>
                      </div>
                    </div>
                  </div>
                  <div class="node-config-title">高级配置 JSON</div>
                  <a-textarea
                    v-model="currentEditingNode.configText"
                    class="section-gap-sm"
                    :auto-size="{ minRows: 6, maxRows: 10 }"
                    placeholder='可直接编辑完整 config JSON，例如 {"systemPrompt":"..."}'
                    @change="syncDefinitionFromDesigner"
                  />
                </template>
                <template #footer>
                  <a-space>
                    <a-button @click="closeNodeEditor">关闭</a-button>
                  </a-space>
                </template>
              </a-modal>
            </a-tab-pane>

            <a-tab-pane key="json" title="定义 JSON">
              <a-form :model="editorForm" layout="vertical">
                <a-form-item field="definitionJson" label="定义 JSON">
                  <a-textarea
                    v-model="editorForm.definitionJson"
                    :disabled="!selectedVersionId"
                    :auto-size="{ minRows: 18, maxRows: 24 }"
                  />
                </a-form-item>
              </a-form>
            </a-tab-pane>
          </a-tabs>

          <a-form :model="editorForm" layout="vertical" class="section-gap">
            <a-space wrap>
              <a-button
                :disabled="!selectedVersionId"
                @click="syncDefinitionFromDesigner"
              >
                从设计器同步到 JSON
              </a-button>
              <a-button
                :disabled="!selectedVersionId"
                @click="parseDefinitionToDesigner"
              >
                从 JSON 反向加载
              </a-button>
              <a-button
                type="primary"
                :loading="saving"
                :disabled="!selectedVersionId"
                @click="handleSaveVersion"
              >
                保存定义
              </a-button>
              <a-button
                :disabled="!selectedVersionId"
                @click="handleSubmitReview"
              >
                提交审查
              </a-button>
              <a-button :disabled="!selectedVersionId" @click="handleApprove">
                审查通过
              </a-button>
              <a-button
                :disabled="!selectedVersionId"
                status="warning"
                @click="handleReject"
              >
                驳回到草稿
              </a-button>
            </a-space>
          </a-form>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="测试与发布">
          <a-form :model="testForm" layout="vertical">
            <a-form-item field="prompt" label="测试提示词">
              <a-textarea
                v-model="testForm.prompt"
                :disabled="!selectedVersionId"
                :auto-size="{ minRows: 3, maxRows: 5 }"
                placeholder="例如：请根据上传的数据生成店铺运营分析结论。"
              />
            </a-form-item>
            <a-grid :cols="24" :col-gap="12">
              <a-grid-item :span="12">
                <a-form-item field="summary" label="测试说明">
                  <a-input
                    v-model="testForm.summary"
                    :disabled="!selectedVersionId"
                    placeholder="记录本次测试目的"
                  />
                </a-form-item>
              </a-grid-item>
              <a-grid-item :span="12">
                <a-form-item field="expectedText" label="预期文本包含断言">
                  <a-input
                    v-model="testForm.expectedText"
                    :disabled="!selectedVersionId"
                    placeholder="例如：利润、成本、建议"
                  />
                </a-form-item>
              </a-grid-item>
            </a-grid>
            <a-space wrap>
              <a-button
                type="primary"
                :loading="testing"
                :disabled="!selectedVersionId"
                @click="handleTestVersion"
              >
                执行版本测试
              </a-button>
              <a-button
                status="success"
                :loading="publishing"
                :disabled="!selectedVersionId"
                @click="handlePublish"
              >
                发布当前版本
              </a-button>
            </a-space>
          </a-form>
          <a-card
            v-if="testResult"
            :bordered="false"
            class="section-gap result-card"
            title="最近一次测试结果"
          >
            <a-descriptions :column="2" layout="inline-horizontal">
              <a-descriptions-item label="测试状态">
                {{ testResult.testStatus || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="断言状态">
                <a-tag :color="getAssertionColor(testResult.assertionStatus)">
                  {{ testResult.assertionStatus || 'not_configured' }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item label="运行 ID">
                {{ testResult.workflowRunId || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="断言说明">
                {{ testResult.assertionSummary || '-' }}
              </a-descriptions-item>
            </a-descriptions>
            <div class="result-block">
              <div class="result-title">预期文本</div>
              <div class="result-content">{{
                testResult.expectedText || '-'
              }}</div>
            </div>
            <div class="result-block">
              <div class="result-title">实际输出摘要</div>
              <div class="result-content">{{
                testResult.actualText || '-'
              }}</div>
            </div>
          </a-card>
        </a-card>

        <a-card :bordered="false" class="section-gap" title="版本回滚">
          <a-form :model="rollbackForm" layout="vertical">
            <a-form-item field="targetVersionId" label="目标版本">
              <a-select
                v-model="rollbackForm.targetVersionId"
                :disabled="!selectedVersionId"
                placeholder="选择要恢复为线上版本的目标版本"
              >
                <a-option
                  v-for="item in versions"
                  :key="item.id"
                  :value="item.id"
                >
                  {{ item.versionNo }} / {{ item.status }}
                </a-option>
              </a-select>
            </a-form-item>
            <a-form-item field="reason" label="回滚原因">
              <a-input
                v-model="rollbackForm.reason"
                :disabled="!selectedVersionId"
                placeholder="例如：新版本结果异常，回退到稳定版本"
              />
            </a-form-item>
            <a-button
              status="danger"
              :disabled="!selectedVersionId || !rollbackForm.targetVersionId"
              @click="handleRollback"
            >
              执行回滚
            </a-button>
          </a-form>
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message, Modal } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type {
    WorkflowVersionItem,
    WorkflowVersionTestResponse,
  } from '@/api/admin';
  import {
    createWorkflowVersion,
    deleteWorkflowVersion,
    getWorkflowDetail,
    publishWorkflowVersion,
    reviewWorkflowVersion,
    rollbackWorkflowVersion,
    testWorkflowVersion,
    updateWorkflowVersion,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface DesignerNode {
    id: string;
    code: string;
    type: string;
    title: string;
    configText: string;
  }

  interface DesignerEdge {
    id: string;
    from: string;
    to: string;
    conditionExpr: string;
  }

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

  const route = useRoute();
  const router = useRouter();
  const workflowId = route.params.id as string;
  const versions = ref<WorkflowVersionItem[]>([]);
  const selectedVersionId = ref('');
  const editorTabKey = ref('designer');
  const creating = ref(false);
  const saving = ref(false);
  const testing = ref(false);
  const publishing = ref(false);
  const designerNodes = ref<DesignerNode[]>([]);
  const designerEdges = ref<DesignerEdge[]>([]);
  const testResult = ref<WorkflowVersionTestResponse | null>(null);
  const nodeEditorVisible = ref(false);
  const editingNodeId = ref('');
  const edgeFaqVisible = ref(false);

  const edgeFaqItems = [
    {
      question: '1. 连线规则的作用是什么？',
      answer:
        '连线决定节点之间的执行顺序。一个节点执行完后，工作流会根据连线配置判断接下来应该进入哪个节点。',
    },
    {
      question: '2. `from` 和 `to` 分别表示什么？',
      answer:
        '`from` 是当前出发节点，`to` 是命中后要跳转到的目标节点。可以理解为“从哪里来，往哪里去”。',
    },
    {
      question: '3. `conditionExpr` 留空时会怎样？',
      answer:
        '留空表示这是一条默认通路。当前节点执行完成后，如果没有更前置的条件限制，这条连线会直接命中。',
    },
    {
      question: '4. 什么时候需要填写 `conditionExpr`？',
      answer:
        '当一个节点后面有多条分支，或者需要根据上一步结果做条件判断时，就应该填写表达式，例如 `result.valid === true`。',
    },
    {
      question: '5. 连线配置的常见建议是什么？',
      answer:
        '每条连线都应保证 `from` 和 `to` 明确；分支场景建议至少保留一条兜底通路；表达式尽量简洁，避免把复杂业务判断塞进连线。',
    },
  ] as const;

  const currentEditingNode = computed(
    () =>
      designerNodes.value.find((item) => item.id === editingNodeId.value) ||
      null
  );

  const getDeleteVersionBlockedMessage = (rawMessage: string) => {
    if (rawMessage.includes('published workflow version cannot be deleted')) {
      return '已发布版本不能删除';
    }
    if (rawMessage.includes('workflow version not found')) {
      return '版本不存在或已被删除';
    }

    return '';
  };

  const getDeleteVersionBlockReason = (record: WorkflowVersionItem) => {
    if (record.status === 'published') {
      return '已发布版本不能删除';
    }
    const backendReason = getDeleteVersionBlockedMessage(
      record.deleteBlockedReason || ''
    );
    if (backendReason) {
      return backendReason;
    }
    if (record.canDelete === false) {
      return '该版本当前不能删除';
    }
    return '';
  };

  const getDeleteVersionErrorMessage = (error: unknown) => {
    const rawMessage =
      error instanceof Error ? error.message : String(error || '');
    return (
      getDeleteVersionBlockedMessage(rawMessage) || '删除版本失败，请稍后重试'
    );
  };

  const createForm = reactive({
    versionNo: '',
    changeLog: '',
  });
  const editorForm = reactive({
    versionNo: '',
    changeLog: '',
    definitionJson: '',
  });
  const testForm = reactive({
    prompt: '请根据当前工作流定义处理本次测试任务，并输出结构化结论。',
    summary: '管理后台发起版本测试。',
    expectedText: '',
  });
  const rollbackForm = reactive({
    targetVersionId: '',
    reason: '恢复稳定线上版本',
  });

  const columns: TableColumnData[] = [
    {
      title: '版本号',
      dataIndex: 'versionNo',
      width: 180,
      ellipsis: true,
      tooltip: true,
    },
    { title: '状态', dataIndex: 'status', slotName: 'status', width: 120 },
    {
      title: '变更说明',
      dataIndex: 'changeLog',
      ellipsis: true,
      tooltip: true,
    },
    { title: '创建时间', dataIndex: 'createdAt', width: 160 },
    { title: '操作', dataIndex: 'actions', slotName: 'actions', width: 140 },
  ];

  const workflowNodeTypeOptions = [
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
      value: 'ai_data_curation_report',
      label: 'AI 数据治理报表 / ai_data_curation_report',
    },
    {
      value: 'generate_chart_payload',
      label: '图表载荷生成 / generate_chart_payload',
    },
    {
      value: 'llm_chart_design',
      label: 'AI 图表设计 / llm_chart_design',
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
      placeholder: '补充本节点的专属执行要求',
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
    ai_data_curation_report: [
      {
        key: 'modelPreset',
        label: '模型预设',
        component: 'input',
        placeholder: '默认 report_standard',
        help: '该节点会优先使用工作流绑定的 API Key，再按这里的模型预设执行。',
        span: 12,
      },
      {
        key: 'sourceType',
        label: '入库来源类型',
        component: 'select',
        placeholder: '默认 report_analysis',
        span: 12,
        options: [
          { label: '经营报表 / report_analysis', value: 'report_analysis' },
          { label: '广告数据 / ad_analysis', value: 'ad_analysis' },
          { label: '关键词数据 / keyword_analysis', value: 'keyword_analysis' },
          { label: '商品数据 / sku_analysis', value: 'sku_analysis' },
          { label: '评价数据 / review_analysis', value: 'review_analysis' },
        ],
      },
      {
        key: 'factType',
        label: '默认事实类型',
        component: 'select',
        placeholder: '由 AI 按数据内容判断',
        span: 12,
        options: [
          { label: '店铺经营事实 / shop_daily_fact', value: 'shop_daily_fact' },
          { label: '广告日报事实 / ad_daily_fact', value: 'ad_daily_fact' },
          { label: '关键词日报事实 / keyword_daily_fact', value: 'keyword_daily_fact' },
          { label: '商品日报事实 / sku_daily_fact', value: 'sku_daily_fact' },
          { label: '评价日报事实 / review_daily_fact', value: 'review_daily_fact' },
        ],
      },
      {
        key: 'instruction',
        label: '治理规则补充',
        component: 'textarea',
        placeholder:
          '例如：只把有日期、店铺维度和明确经营指标的数据入库；临时备注、格式说明、不可确认字段只进入本次报表汇总。',
        help: '用于告诉 AI 哪些数据可长期沉淀，哪些只能作为本次报告元数据。',
        span: 24,
      },
    ],
    llm_chart_design: [
      {
        key: 'modelPreset',
        label: '模型预设',
        component: 'input',
        placeholder: '默认 report_standard',
        help: '该节点会优先使用工作流绑定的 API Key，再按这里的模型预设执行。',
        span: 12,
      },
      {
        key: 'maxCharts',
        label: '最大图表数量',
        component: 'number',
        placeholder: '默认 3',
        help: 'AI 最多生成的图表数量，范围 1-6。',
        min: 1,
        max: 6,
        span: 12,
        defaultValue: 3,
      },
      {
        key: 'instruction',
        label: '图表设计指令',
        component: 'textarea',
        placeholder:
          '例如：请根据数据字段含义设计合理的可视化图表，X轴应选择时间或分类维度，Y轴应选择相关的经营指标。',
        help: '用于告诉 AI 如何选择 X/Y 轴字段和图表类型。',
        span: 24,
      },
    ],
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
    ai_data_curation_report: {
      summary:
        '调用工作流绑定的大模型 API Key，把用户或管理员上传的任意数据拆成可入库经营事实和本次报表汇总表。',
      outputs: [
        'persistedFacts',
        'persistedFactCount',
        'reportTable',
        'reportRows',
        'metadataOnlyData',
        'analysisSummary',
      ],
      configKeys: ['modelPreset', 'sourceType', 'factType', 'instruction'],
      notes: [
        '适合放在 parse_document 后面，作为上传数据治理、入库和报表汇总的核心业务节点。',
        '只有 AI 判断为可丰富店铺运营情况的数据会写入事实表，其余数据只进入本次 reportTable。',
      ],
    },
    generate_chart_payload: {
      summary: '把当前上下文整理成平台内置图表载荷，供看板或报表节点直接消费。',
      outputs: ['chartPayload', 'text'],
      configKeys: [],
      notes: ['当前为内置图表载荷生成逻辑，不需要额外配置参数。'],
    },
    llm_chart_design: {
      summary:
        '调用 AI 大模型分析前序节点的报表数据字段语义，智能设计图表的 X/Y 轴字段和图表类型，输出 chartPayloads 供前端直接渲染。',
      outputs: ['chartPayloads', 'reportTable', 'reportRows', 'text'],
      configKeys: ['modelPreset', 'maxCharts', 'instruction'],
      notes: [
        '适合放在 ai_data_curation_report 之后，让 AI 根据数据语义设计合理图表。',
        '节点会保留前序节点的报表数据，确保表格和统计信息正常显示。',
        '如果 AI 未生成有效图表方案，前端会回退到默认的自动推断模式。',
      ],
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

  const buildDefaultDefinition = () => ({
    nodes: [
      { code: 'start', type: 'start', title: '开始', config: {} },
      {
        code: 'load_context',
        type: 'load_context',
        title: '上下文装载',
        config: {},
      },
      {
        code: 'llm_summary',
        type: 'llm_summary',
        title: 'AI 总结',
        config: {
          systemPrompt: '你是一名电商经营分析助手，请基于输入给出结构化结论。',
        },
      },
      {
        code: 'validate_output',
        type: 'validate_output',
        title: '输出校验',
        config: {
          requireText: true,
        },
      },
      { code: 'end', type: 'end', title: '结束', config: {} },
    ],
    edges: [
      { from: 'start', to: 'load_context' },
      { from: 'load_context', to: 'llm_summary' },
      { from: 'llm_summary', to: 'validate_output' },
      { from: 'validate_output', to: 'end' },
    ],
  });

  const buildDataCurationReportDefinition = () => ({
    nodes: [
      { code: 'start', type: 'start', title: '开始', config: {} },
      {
        code: 'load_context',
        type: 'load_context',
        title: '读取上传上下文',
        config: {},
      },
      {
        code: 'parse_document',
        type: 'parse_document',
        title: '整理上传资料',
        config: {},
      },
      {
        code: 'ai_data_curation_report',
        type: 'ai_data_curation_report',
        title: 'AI 数据分流入库与报表汇总',
        config: {
          modelPreset: 'report_standard',
          sourceType: 'report_analysis',
          factType: 'shop_daily_fact',
          instruction:
            '请保守判断长期可沉淀数据：只有具备日期、店铺/商品/广告/关键词等维度，且包含明确经营指标或可解释运营事实的数据，才进入 persistableFacts 并写入事实表。其余上传内容必须进入 metadataOnlyData 与 reportTable，用于本次报表统筹，不得入库。',
        },
      },
      {
        code: 'llm_chart_design',
        type: 'llm_chart_design',
        title: 'AI 图表设计',
        config: {
          modelPreset: 'report_standard',
          maxCharts: 3,
          instruction:
            '请根据数据字段含义设计合理的可视化图表，X轴应选择时间或分类维度，Y轴应选择相关的经营指标。',
        },
      },
      {
        code: 'validate_output',
        type: 'validate_output',
        title: '结果校验',
        config: {
          requireText: true,
        },
      },
      { code: 'end', type: 'end', title: '结束', config: {} },
    ],
    edges: [
      { from: 'start', to: 'load_context' },
      { from: 'load_context', to: 'parse_document' },
      { from: 'parse_document', to: 'ai_data_curation_report' },
      { from: 'ai_data_curation_report', to: 'llm_chart_design' },
      { from: 'llm_chart_design', to: 'validate_output' },
      { from: 'validate_output', to: 'end' },
    ],
  });

  const createDesignerNode = (
    payload?: Partial<DesignerNode>
  ): DesignerNode => ({
    id: `${Date.now()}-${Math.random()}`,
    code: payload?.code || `node_${designerNodes.value.length + 1}`,
    type: payload?.type || 'llm_summary',
    title: payload?.title || '',
    configText: payload?.configText || '{}',
  });

  const createDesignerEdge = (
    payload?: Partial<DesignerEdge>
  ): DesignerEdge => ({
    id: `${Date.now()}-${Math.random()}`,
    from: payload?.from || '',
    to: payload?.to || '',
    conditionExpr: payload?.conditionExpr || '',
  });

  const safeParseObject = (raw: string) => {
    try {
      const parsed = JSON.parse(raw || '{}');
      return typeof parsed === 'object' && parsed ? parsed : {};
    } catch (error) {
      return {};
    }
  };

  function normalizeNodeType(rawType: string) {
    const value = rawType.trim();
    if (!value) return 'llm_summary';
    const legacyMap: Record<string, string> = {
      llm: 'llm_generate',
      data_fetch: 'load_context',
      data_loader: 'load_context',
      load_data: 'load_context',
      prompt: 'llm_generate',
      prompt_generate: 'llm_generate',
      summarize: 'llm_summary',
      summary: 'llm_summary',
      extract: 'llm_extract',
      classify: 'llm_classify',
      reasoning: 'llm_reasoning',
      validate: 'validate_output',
      parse: 'parse_document',
      doc_parse: 'parse_document',
      merge_result: 'merge',
    };
    return legacyMap[value] || value;
  }

  const getNodeTypePrimaryLabel = (rawType: string) => {
    const type = normalizeNodeType(rawType);
    const option = workflowNodeTypeOptions.find((item) => item.value === type);
    if (!option) return type;
    return option.label.split('/')[0].trim();
  };

  const getNodeConfigFields = (rawType: string): NodeConfigField[] => {
    const type = normalizeNodeType(rawType);
    if (llmNodeTypes.has(type)) return llmNodeConfigFields;
    if (planDaysNodeTypes.has(type)) return planDaysConfigFields;
    return nodeConfigFieldMap[type] || [];
  };

  const getNodeHelpInfo = (rawType: string): NodeHelpInfo => {
    const type = normalizeNodeType(rawType);
    if (nodeHelpInfoMap[type]) {
      return nodeHelpInfoMap[type];
    }
    if (llmNodeTypes.has(type)) {
      return {
        summary:
          'LLM 节点会基于当前上下文调用模型，适合做生成、总结、抽取、分类或推理。',
        outputs: ['text', 'usage', 'modelPreset'],
        configKeys: ['modelPreset', 'systemPrompt', 'instruction'],
        notes: ['systemPrompt 为空时会按节点类型自动补默认提示词。'],
      };
    }
    const configKeys = getNodeConfigFields(type).map((item) => item.key);
    return {
      summary: '该节点类型已受工作流引擎支持，可结合上下文和链路位置使用。',
      outputs: [],
      configKeys,
      notes: ['如需更强控制，可在高级配置 JSON 中继续补充字段。'],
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

  const getFieldComponentLabel = (field: NodeConfigField) => {
    if (field.component === 'textarea') return '长文本';
    if (field.component === 'number') return '数字';
    if (field.component === 'select') return '选择';
    return '文本';
  };

  const getFieldComponentColor = (field: NodeConfigField) => {
    if (field.component === 'textarea') return 'purple';
    if (field.component === 'number') return 'orange';
    if (field.component === 'select') return 'green';
    return 'blue';
  };

  const hasNodeConfigFieldDefault = (field: NodeConfigField) =>
    field.defaultValue !== undefined;

  const parseNodeConfig = (node: DesignerNode) =>
    safeParseObject(node.configText);

  const setNodeConfig = (
    node: DesignerNode,
    payload: Record<string, unknown>,
    sync = true
  ) => {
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
    node.configText = JSON.stringify(nextConfig, null, 2);
    if (sync) {
      editorForm.definitionJson = JSON.stringify(
        {
          nodes: designerNodes.value.map((item) => ({
            code: item.code || 'node',
            type: item.type || 'llm_summary',
            title: item.title || undefined,
            config: safeParseObject(item.configText),
          })),
          edges: designerEdges.value
            .filter((edge) => edge.from && edge.to)
            .map((edge) => ({
              from: edge.from,
              to: edge.to,
              conditionExpr: edge.conditionExpr || undefined,
            })),
        },
        null,
        2
      );
    }
  };

  const getNodeConfigFieldValue = (
    node: DesignerNode,
    field: NodeConfigField
  ) => {
    const config = parseNodeConfig(node);
    if (Object.prototype.hasOwnProperty.call(config, field.key)) {
      return config[field.key] as string | number;
    }
    return field.defaultValue ?? '';
  };

  const isNodeConfigFieldChanged = (
    node: DesignerNode,
    field: NodeConfigField
  ) => {
    const config = parseNodeConfig(node);
    return Object.prototype.hasOwnProperty.call(config, field.key);
  };

  const resetNodeConfigField = (node: DesignerNode, field: NodeConfigField) => {
    const config = parseNodeConfig(node);
    delete config[field.key];
    setNodeConfig(node, config);
  };

  const resetAllNodeConfigFields = (node: DesignerNode) => {
    getNodeConfigFields(node.type).forEach((field) => {
      if (isNodeConfigFieldChanged(node, field)) {
        const config = parseNodeConfig(node);
        delete config[field.key];
        setNodeConfig(node, config);
      }
    });
  };

  const getNodeNumberConfigFieldValue = (
    node: DesignerNode,
    field: NodeConfigField
  ) => {
    const value = getNodeConfigFieldValue(node, field);
    return typeof value === 'number' ? value : undefined;
  };

  const getNodeConfigFilledCount = (node: DesignerNode) =>
    Object.keys(parseNodeConfig(node)).length;

  const getNodeConfigStatusText = (node: DesignerNode) =>
    `已配置 ${getNodeConfigFilledCount(node)} / ${
      getNodeConfigFields(node.type).length
    } 个参数`;

  const getNodeConfigSummary = (node: DesignerNode) => {
    const config = parseNodeConfig(node);
    const fields = getNodeConfigFields(node.type);
    const parts = fields
      .map((field) => {
        if (!Object.prototype.hasOwnProperty.call(config, field.key)) {
          return '';
        }
        const value = config[field.key];
        const text =
          typeof value === 'string' ? value.trim() : JSON.stringify(value);
        if (!text) return '';
        return `${field.label}：${text}`;
      })
      .filter(Boolean);
    return parts.slice(0, 3).join('；');
  };

  const getEdgeNodeDisplayName = (node: DesignerNode) =>
    `${node.title || '未命名节点'} + ${getNodeTypePrimaryLabel(node.type)}`;

  const getNodeDisplayNameByCode = (code: string) => {
    const node = designerNodes.value.find((item) => item.code === code);
    if (!node) return code || '未选择节点';
    return getEdgeNodeDisplayName(node);
  };

  const getEdgeRuleSummary = (edge: DesignerEdge) => {
    if (!edge.from && !edge.to) {
      return '请先选择来源节点和目标节点，再决定是否需要条件表达式。';
    }
    if (!edge.from) {
      return '当前缺少来源节点，系统还无法判断这条连线从哪里开始。';
    }
    if (!edge.to) {
      return '当前缺少目标节点，系统还无法判断这条连线会流转到哪里。';
    }
    const fromLabel = getNodeDisplayNameByCode(edge.from);
    const toLabel = getNodeDisplayNameByCode(edge.to);
    const expr = edge.conditionExpr.trim();
    if (!expr) {
      return `当流程执行到 ${fromLabel} 时，会默认流转到 ${toLabel}。`;
    }
    return `当流程执行到 ${fromLabel}，且条件“${expr}”成立时，才会流转到 ${toLabel}。`;
  };

  const ensureNodeConfigDefaults = (node: DesignerNode, sync = false) => {
    const config = parseNodeConfig(node);
    let changed = false;
    getNodeConfigFields(node.type).forEach((field) => {
      if (
        field.defaultValue !== undefined &&
        !Object.prototype.hasOwnProperty.call(config, field.key)
      ) {
        config[field.key] = field.defaultValue;
        changed = true;
      }
    });
    if (changed) {
      setNodeConfig(node, config, sync);
    }
  };

  const updateNodeConfigField = (
    node: DesignerNode,
    field: NodeConfigField,
    value: unknown
  ) => {
    const config = parseNodeConfig(node);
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
      setNodeConfig(node, config);
      return;
    }

    const text = String(value ?? '').trim();
    if (text) {
      config[field.key] = text;
    } else {
      delete config[field.key];
    }
    setNodeConfig(node, config);
  };

  const isLikelyCorruptedText = (value?: string) => {
    const text = (value || '').trim();
    if (!text) return false;
    const chars = Array.from(text).filter((char) => !/\s/.test(char));
    if (!chars.length) return false;
    const questionCount = chars.filter((char) => char === '?').length;
    if (!questionCount) return false;
    return questionCount * 2 >= chars.length || text.includes('??');
  };

  const getNodeTypeSummaryLabel = (rawType: string) => {
    const type = normalizeNodeType(rawType);
    const option = workflowNodeTypeOptions.find((item) => item.value === type);
    if (!option) return type;
    const segments = option.label.split('/');
    return (segments[1] || segments[0] || type).trim();
  };

  const parseMaybeJson = (raw: unknown) => {
    if (typeof raw !== 'string') return raw;
    const trimmed = raw.trim();
    if (!trimmed) return null;
    try {
      return JSON.parse(trimmed);
    } catch (error) {
      return raw;
    }
  };

  const normalizeDefinitionJson = (rawDefinition?: unknown) => {
    const parsed = parseMaybeJson(rawDefinition);
    const definitionSource =
      typeof parsed === 'object' && parsed
        ? parseMaybeJson(
            (parsed as Record<string, unknown>).definitionJson ||
              (parsed as Record<string, unknown>).definition ||
              parsed
          )
        : parsed;

    if (
      !definitionSource ||
      typeof definitionSource !== 'object' ||
      (!Array.isArray((definitionSource as Record<string, unknown>).nodes) &&
        !Array.isArray((definitionSource as Record<string, unknown>).nodeList))
    ) {
      return JSON.stringify(buildDefaultDefinition(), null, 2);
    }

    const source = definitionSource as Record<string, unknown>;
    let rawNodes: unknown[] = [];
    if (Array.isArray(source.nodes)) {
      rawNodes = source.nodes;
    } else if (Array.isArray(source.nodeList)) {
      rawNodes = source.nodeList;
    }

    let rawEdges: unknown[] = [];
    if (Array.isArray(source.edges)) {
      rawEdges = source.edges;
    } else if (Array.isArray(source.links)) {
      rawEdges = source.links;
    } else if (Array.isArray(source.connections)) {
      rawEdges = source.connections;
    }

    const normalizedNodes = rawNodes.map((item, index) => {
      const node =
        item && typeof item === 'object'
          ? (item as Record<string, unknown>)
          : {};
      const configSource =
        node.config || node.settings || node.params || node.payload || {};
      let normalizedConfig: Record<string, unknown> = {};
      if (typeof configSource === 'string') {
        normalizedConfig = safeParseObject(configSource);
      } else if (typeof configSource === 'object' && configSource) {
        normalizedConfig = configSource as Record<string, unknown>;
      }

      return {
        code: String(
          node.code || node.nodeCode || node.id || `node_${index + 1}`
        ),
        type: normalizeNodeType(
          String(node.type || node.nodeType || node.kind || 'llm_summary')
        ),
        title: String(node.title || node.label || node.name || ''),
        config: normalizedConfig,
      };
    });

    const normalizedEdges = rawEdges
      .map((item) => {
        const edge =
          item && typeof item === 'object'
            ? (item as Record<string, unknown>)
            : {};
        return {
          from: String(edge.from || edge.source || edge.fromNodeCode || ''),
          to: String(edge.to || edge.target || edge.toNodeCode || ''),
          conditionExpr: String(
            edge.conditionExpr || edge.condition || edge.expression || ''
          ),
        };
      })
      .filter((edge) => edge.from && edge.to);

    const normalizedDefinition = {
      nodes: normalizedNodes,
      edges:
        normalizedEdges.length > 0
          ? normalizedEdges
          : normalizedNodes.slice(0, -1).map((node, index) => ({
              from: node.code,
              to: normalizedNodes[index + 1].code,
            })),
    };

    return JSON.stringify(normalizedDefinition, null, 2);
  };

  const buildFallbackChangeLog = (
    changeLog: string,
    definitionJson?: string,
    status?: string,
    versionNo?: string
  ) => {
    if (!isLikelyCorruptedText(changeLog)) {
      return changeLog || '';
    }
    try {
      const parsed = JSON.parse(normalizeDefinitionJson(definitionJson));
      const nodeTypes = Array.isArray(parsed.nodes)
        ? parsed.nodes
            .map((item: Record<string, unknown>) =>
              getNodeTypeSummaryLabel(String(item.type || ''))
            )
            .filter(Boolean)
        : [];
      const visibleNodeTypes = nodeTypes.filter(
        (item: string) => item !== '开始' && item !== '结束'
      );
      const summary =
        visibleNodeTypes.slice(0, 4).join(' -> ') ||
        nodeTypes.slice(0, 4).join(' -> ') ||
        '工作流节点链路';
      return `历史版本说明疑似编码异常，已按定义生成摘要：${summary}。当前状态：${
        status || '-'
      }，版本号：${versionNo || '-'}`;
    } catch (error) {
      return `历史版本说明疑似编码异常，请重新补录版本说明。当前状态：${
        status || '-'
      }，版本号：${versionNo || '-'}`;
    }
  };

  function syncDefinitionFromDesigner() {
    const definition = {
      nodes: designerNodes.value.map((node) => ({
        code: node.code || 'node',
        type: node.type || 'llm_summary',
        title: node.title || undefined,
        config: safeParseObject(node.configText),
      })),
      edges: designerEdges.value
        .filter((edge) => edge.from && edge.to)
        .map((edge) => ({
          from: edge.from,
          to: edge.to,
          conditionExpr: edge.conditionExpr || undefined,
        })),
    };
    editorForm.definitionJson = JSON.stringify(definition, null, 2);
  }

  const handleNodeTypeChange = (node: DesignerNode) => {
    node.type = normalizeNodeType(node.type);
    if (!node.title.trim()) {
      node.title = getNodeTypePrimaryLabel(node.type);
    }
    ensureNodeConfigDefaults(node, true);
    syncDefinitionFromDesigner();
  };

  const parseDefinitionToDesigner = () => {
    try {
      const parsed = JSON.parse(
        normalizeDefinitionJson(editorForm.definitionJson)
      );
      designerNodes.value = Array.isArray(parsed.nodes)
        ? parsed.nodes.map((node: Record<string, unknown>) =>
            createDesignerNode({
              code: String(node.code || ''),
              type: normalizeNodeType(String(node.type || 'llm_summary')),
              title: String(node.title || ''),
              configText: JSON.stringify(node.config || {}, null, 2),
            })
          )
        : [];
      designerEdges.value = Array.isArray(parsed.edges)
        ? parsed.edges.map((edge: Record<string, unknown>) =>
            createDesignerEdge({
              from: String(edge.from || ''),
              to: String(edge.to || ''),
              conditionExpr: String(edge.conditionExpr || edge.condition || ''),
            })
          )
        : [];
      designerNodes.value.forEach((node) => ensureNodeConfigDefaults(node));
      syncDefinitionFromDesigner();
    } catch (error) {
      Message.error('定义 JSON 不是合法格式，无法反向加载到设计器');
    }
  };

  const fillDefaultDefinition = () => {
    editorForm.definitionJson = JSON.stringify(
      buildDefaultDefinition(),
      null,
      2
    );
    parseDefinitionToDesigner();
  };

  const fillDataCurationReportDefinition = () => {
    editorForm.definitionJson = JSON.stringify(
      buildDataCurationReportDefinition(),
      null,
      2
    );
    parseDefinitionToDesigner();
  };

  function selectVersion(versionId: string) {
    const item = versions.value.find((current) => current.id === versionId);
    if (!item) return;
    selectedVersionId.value = item.id;
    editorForm.versionNo = item.versionNo || '';
    editorForm.changeLog = buildFallbackChangeLog(
      item.changeLog,
      item.definitionJson,
      item.status,
      item.versionNo
    );
    editorForm.definitionJson = normalizeDefinitionJson(item.definitionJson);
    rollbackForm.targetVersionId = item.id;
    testResult.value = null;
    nodeEditorVisible.value = false;
    editingNodeId.value = '';
    parseDefinitionToDesigner();
  }

  const loadData = async () => {
    try {
      const { data } = await getWorkflowDetail(workflowId);
      versions.value = (data.versions || []).map((item) => ({
        ...item,
        changeLog: buildFallbackChangeLog(
          item.changeLog,
          item.definitionJson,
          item.status,
          item.versionNo
        ),
      }));
      if (!versions.value.length) {
        selectedVersionId.value = '';
        editorForm.versionNo = '';
        editorForm.changeLog = '';
        editorForm.definitionJson = '';
        designerNodes.value = [];
        designerEdges.value = [];
        return;
      }
      const nextVersionId =
        selectedVersionId.value &&
        versions.value.some((item) => item.id === selectedVersionId.value)
          ? selectedVersionId.value
          : versions.value[0].id;
      selectVersion(nextVersionId);
    } catch (error) {
      Message.error('加载工作流版本失败');
    }
  };

  const addNode = () => {
    const node = createDesignerNode();
    ensureNodeConfigDefaults(node);
    if (!node.title.trim()) {
      node.title = getNodeTypePrimaryLabel(node.type);
    }
    designerNodes.value.push(node);
    syncDefinitionFromDesigner();
  };

  function openNodeEditor(node: DesignerNode) {
    editingNodeId.value = node.id;
    nodeEditorVisible.value = true;
  }

  function closeNodeEditor() {
    nodeEditorVisible.value = false;
    editingNodeId.value = '';
  }

  const moveNode = (index: number, offset: number) => {
    const targetIndex = index + offset;
    if (targetIndex < 0 || targetIndex >= designerNodes.value.length) return;
    const current = [...designerNodes.value];
    const [item] = current.splice(index, 1);
    current.splice(targetIndex, 0, item);
    designerNodes.value = current;
    syncDefinitionFromDesigner();
  };

  const removeNode = (index: number) => {
    const removed = designerNodes.value[index];
    designerNodes.value.splice(index, 1);
    designerEdges.value = designerEdges.value.filter(
      (edge) => edge.from !== removed.code && edge.to !== removed.code
    );
    if (editingNodeId.value === removed.id) {
      closeNodeEditor();
    }
    syncDefinitionFromDesigner();
  };

  const addEdge = () => {
    designerEdges.value.push(createDesignerEdge());
    syncDefinitionFromDesigner();
  };

  const removeEdge = (index: number) => {
    designerEdges.value.splice(index, 1);
    syncDefinitionFromDesigner();
  };

  const handleCreateVersion = async () => {
    creating.value = true;
    try {
      await createWorkflowVersion(workflowId, {
        versionNo: createForm.versionNo,
        changeLog: createForm.changeLog,
      });
      Message.success('版本草稿已创建');
      createForm.versionNo = '';
      createForm.changeLog = '';
      await loadData();
    } catch (error) {
      Message.error('创建版本失败');
    } finally {
      creating.value = false;
    }
  };

  const handleSaveVersion = async () => {
    if (!selectedVersionId.value) return;
    syncDefinitionFromDesigner();
    saving.value = true;
    try {
      await updateWorkflowVersion(selectedVersionId.value, {
        versionNo: editorForm.versionNo,
        changeLog: editorForm.changeLog,
        definitionJson: editorForm.definitionJson,
      });
      Message.success('版本定义已保存');
      await loadData();
      selectVersion(selectedVersionId.value);
    } catch (error) {
      Message.error('保存版本定义失败');
    } finally {
      saving.value = false;
    }
  };

  const handleDeleteVersion = (record: WorkflowVersionItem) => {
    const blockedReason = getDeleteVersionBlockReason(record);
    if (blockedReason) {
      Message.warning(blockedReason);
      return;
    }
    Modal.confirm({
      title: '删除版本',
      content: `确认删除版本「${record.versionNo}」吗？已发布版本不能删除；其它版本删除后将不再出现在版本列表中，运行与测试历史仍保留。`,
      okButtonProps: {
        status: 'danger',
      },
      onOk: async () => {
        try {
          await deleteWorkflowVersion(record.id);
          Message.success('版本已删除');
          await loadData();
        } catch (error) {
          Message.error(getDeleteVersionErrorMessage(error));
        }
      },
    });
  };

  const runReviewAction = async (reviewStatus: string, successText: string) => {
    if (!selectedVersionId.value) return;
    try {
      await reviewWorkflowVersion(selectedVersionId.value, {
        reviewStatus,
        reviewComment: successText,
      });
      Message.success(successText);
      await loadData();
    } catch (error) {
      Message.error('版本审查操作失败');
    }
  };

  const handleSubmitReview = () =>
    runReviewAction('submitted', '版本已提交审查');
  const handleApprove = () => runReviewAction('approved', '版本已审查通过');
  const handleReject = () => runReviewAction('rejected', '版本已退回草稿');

  const handleTestVersion = async () => {
    if (!selectedVersionId.value) return;
    syncDefinitionFromDesigner();
    testing.value = true;
    try {
      const { data } = await testWorkflowVersion(selectedVersionId.value, {
        testType: 'admin_console',
        summary: testForm.summary,
        prompt: testForm.prompt,
        title: '管理后台版本测试',
        expectedText: testForm.expectedText,
      });
      testResult.value = data;
      Message.success(
        data.testStatus === 'failed'
          ? '版本测试已执行，但结果失败'
          : '版本测试通过'
      );
      await loadData();
    } catch (error) {
      Message.error('执行版本测试失败');
    } finally {
      testing.value = false;
    }
  };

  const handlePublish = async () => {
    if (!selectedVersionId.value) return;
    publishing.value = true;
    try {
      await publishWorkflowVersion(selectedVersionId.value, {
        changeLog: editorForm.changeLog,
      });
      Message.success('版本已发布');
      await loadData();
    } catch (error) {
      Message.error('发布版本失败');
    } finally {
      publishing.value = false;
    }
  };

  const handleRollback = async () => {
    if (!selectedVersionId.value || !rollbackForm.targetVersionId) return;
    try {
      await rollbackWorkflowVersion(selectedVersionId.value, {
        targetVersionId: rollbackForm.targetVersionId,
        reason: rollbackForm.reason,
      });
      Message.success('版本已回滚');
      await loadData();
    } catch (error) {
      Message.error('执行回滚失败');
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '返回设计页') {
      router.push(`/workflow/${workflowId}`);
      return;
    }
    if (action === '进入测试中心') {
      router.push(`/workflow/${workflowId}/test`);
      return;
    }
    loadData();
  };

  const getStatusColor = (status: string) => {
    if (status === 'published') return 'green';
    if (status === 'approved') return 'arcoblue';
    if (status === 'in_review') return 'orange';
    if (status === 'testing') return 'gold';
    return 'gray';
  };

  const getStatusLabel = (status: string) => {
    if (status === 'draft') return '草稿';
    if (status === 'submitted' || status === 'in_review') return '审查中';
    if (status === 'approved') return '已通过';
    if (status === 'testing') return '测试中';
    if (status === 'published') return '已发布';
    if (status === 'rejected') return '已驳回';
    if (status === 'rolled_back') return '已回滚';
    return status || '-';
  };

  const getAssertionColor = (status?: string) => {
    if (status === 'passed') return 'green';
    if (status === 'failed' || status === 'execution_failed') return 'red';
    return 'gray';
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

  .section-gap-xs {
    margin-bottom: 8px;
  }

  .designer-card {
    min-height: 320px;
  }

  .designer-list {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .designer-node,
  .designer-edge {
    padding: 12px;
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    background: var(--color-fill-1);
  }

  .designer-node-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 10px;
    font-weight: 600;
  }

  .designer-node--summary {
    background: var(--color-bg-2);
  }

  .designer-node-head-main {
    min-width: 0;
  }

  .designer-node-index {
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.6;
  }

  .designer-node-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 2px;
  }

  .designer-node-title {
    font-size: 15px;
    font-weight: 600;
    color: var(--color-text-1);
  }

  .designer-node-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    margin-top: 8px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.6;
  }

  .designer-node-summary {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }

  .designer-node-summary-item {
    min-width: 0;
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-1);
  }

  .designer-node-summary-label {
    margin-bottom: 6px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.5;
  }

  .designer-node-summary-value {
    color: var(--color-text-1);
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .edge-rule-tip {
    margin-bottom: 12px;
    padding: 12px;
    border: 1px solid rgb(var(--arcoblue-2));
    border-radius: 8px;
    background: linear-gradient(
      180deg,
      rgba(var(--arcoblue-1), 0.7) 0%,
      rgba(var(--arcoblue-1), 0.22) 100%
    );
  }

  .edge-rule-tip-title {
    margin-bottom: 4px;
    color: var(--color-text-1);
    font-weight: 600;
    line-height: 1.5;
  }

  .edge-rule-tip-text {
    color: var(--color-text-2);
    line-height: 1.7;
    word-break: break-word;
  }

  .edge-field-label {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
    color: var(--color-text-1);
    font-size: 12px;
    font-weight: 600;
    line-height: 1.5;
  }

  .edge-field-label-tip {
    color: var(--color-text-3);
    font-size: 12px;
    font-weight: 400;
  }

  .edge-rule-summary {
    margin-top: 10px;
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--color-bg-2);
  }

  .edge-rule-summary-title {
    margin-bottom: 4px;
    color: var(--color-text-1);
    font-size: 12px;
    font-weight: 600;
    line-height: 1.5;
  }

  .edge-rule-summary-text {
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .edge-faq-float {
    position: fixed;
    right: 24px;
    bottom: 24px;
    z-index: 1001;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 12px;
    pointer-events: none;
  }

  .edge-faq-panel,
  .edge-faq-trigger {
    pointer-events: auto;
  }

  .edge-faq-panel {
    width: min(360px, calc(100vw - 32px));
    max-height: min(70vh, 620px);
    overflow: auto;
    padding: 14px;
    border: 1px solid var(--color-border-2);
    border-radius: 12px;
    background: rgba(255, 255, 255, 0.96);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.12);
    backdrop-filter: blur(10px);
  }

  html[arco-theme='dark'] .edge-faq-panel {
    background: rgba(29, 33, 41, 0.96);
  }

  .edge-faq-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 10px;
  }

  .edge-faq-title {
    color: var(--color-text-1);
    font-weight: 600;
    line-height: 1.5;
  }

  .edge-faq-subtitle {
    margin-top: 2px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.6;
  }

  .edge-faq-list {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .edge-faq-item {
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--color-fill-1);
  }

  .edge-faq-question {
    margin-bottom: 4px;
    color: var(--color-text-1);
    font-weight: 600;
    line-height: 1.6;
  }

  .edge-faq-answer {
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .edge-faq-enter-active,
  .edge-faq-leave-active {
    transition: opacity 0.18s ease, transform 0.18s ease;
  }

  .edge-faq-enter-from,
  .edge-faq-leave-to {
    opacity: 0;
    transform: translateY(8px);
  }

  .node-config-title {
    margin-bottom: 0;
    font-weight: 600;
    line-height: 1.5;
  }

  .node-detail-layout {
    display: grid;
    grid-template-columns: minmax(0, 1.7fr) minmax(280px, 1fr);
    gap: 12px;
    align-items: start;
  }

  .node-config-panel,
  .node-help-panel {
    min-width: 0;
  }

  .node-config-panel {
    padding: 12px;
    border: 1px solid var(--color-border-2);
    border-radius: 10px;
    background: var(--color-bg-2);
    box-shadow: 0 1px 0 rgba(0, 0, 0, 0.01);
  }

  .node-config-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 10px;
    margin-bottom: 12px;
    border-bottom: 1px dashed var(--color-border-2);
  }

  .node-config-header-main {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    min-width: 0;
  }

  .node-config-header-meta {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .node-config-grid {
    display: grid;
    grid-template-columns: repeat(12, minmax(0, 1fr));
    gap: 12px;
    align-items: stretch;
  }

  .node-config-item {
    min-width: 0;
    grid-column: span 6;
    display: flex;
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

  .node-config-field {
    display: flex;
    flex-direction: column;
    gap: 8px;
    width: 100%;
    min-width: 0;
    padding: 12px;
    border: 1px solid var(--color-border-1);
    border-radius: 8px;
    background: var(--color-bg-1);
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }

  .node-config-field:hover {
    border-color: rgb(var(--arcoblue-3));
    box-shadow: 0 2px 8px rgba(var(--arcoblue-1), 0.18);
  }

  .node-config-field-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-height: 24px;
  }

  .node-config-field-label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    min-width: 0;
  }

  .node-config-field-label-text {
    font-weight: 600;
    color: var(--color-text-1);
    line-height: 1.5;
  }

  :deep(.node-config-field-type) {
    height: 20px;
    padding: 0 6px;
    font-size: 11px;
    line-height: 18px;
    border-radius: 4px;
  }

  .node-config-field-help-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--color-fill-2);
    color: var(--color-text-3);
    font-size: 11px;
    font-weight: 600;
    cursor: help;
    user-select: none;
    transition: background 0.15s ease, color 0.15s ease;
  }

  .node-config-field-help-icon:hover {
    background: rgb(var(--arcoblue-1));
    color: rgb(var(--arcoblue-6));
  }

  .node-config-field-reset {
    padding: 0 6px;
    height: 22px;
    font-size: 12px;
    color: rgb(var(--arcoblue-6));
  }

  .node-config-field-control {
    width: 100%;
    min-width: 0;
  }

  .node-config-field-control :deep(.arco-input-wrapper),
  .node-config-field-control :deep(.arco-textarea-wrapper),
  .node-config-field-control :deep(.arco-select-view),
  .node-config-field-control :deep(.arco-input-number) {
    width: 100%;
    min-width: 0;
  }

  .node-config-field-control :deep(.arco-input-number) {
    display: flex;
  }

  .node-config-empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 28px 16px;
    text-align: center;
    background: var(--color-fill-1);
    border: 1px dashed var(--color-border-2);
    border-radius: 8px;
  }

  .node-config-empty-icon {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-bottom: 10px;
  }

  .node-config-empty-icon-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: rgb(var(--arcoblue-3));
  }

  .node-config-empty-icon-dot:nth-child(2) {
    background: rgb(var(--arcoblue-5));
  }

  .node-config-empty-icon-dot:nth-child(3) {
    background: rgb(var(--arcoblue-6));
  }

  .node-config-empty-title {
    color: var(--color-text-1);
    font-weight: 600;
    font-size: 13px;
    line-height: 1.5;
  }

  .node-config-empty-subtitle {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.7;
    max-width: 320px;
  }

  .node-help-panel {
    height: 100%;
    padding: 12px;
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    background: var(--color-bg-2);
  }

  .node-help-summary {
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .node-help-block + .node-help-block {
    margin-top: 12px;
  }

  .node-help-subtitle {
    margin-bottom: 6px;
    font-weight: 600;
    font-size: 12px;
  }

  .node-help-tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .node-help-empty,
  .node-help-note,
  .node-config-help {
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .node-help-note + .node-help-note {
    margin-top: 4px;
  }

  .node-config-help {
    margin-top: 8px;
    padding: 8px 10px;
    border-radius: 6px;
    background: var(--color-fill-1);
  }

  @media (max-width: 1440px) {
    .node-detail-layout {
      grid-template-columns: 1fr;
    }
  }

  @media (max-width: 1200px) {
    .designer-node-head {
      align-items: flex-start;
      flex-direction: column;
    }

    .designer-node-summary {
      grid-template-columns: 1fr;
    }
  }

  @media (max-width: 768px) {
    .edge-faq-float {
      right: 16px;
      bottom: 16px;
    }

    .edge-faq-panel {
      width: min(320px, calc(100vw - 24px));
    }
  }

  @media (max-width: 1200px) {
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

  .result-card {
    background: var(--color-fill-1);
  }

  .result-block + .result-block {
    margin-top: 12px;
  }

  .result-title {
    margin-bottom: 6px;
    font-weight: 600;
  }

  .result-content {
    color: var(--color-text-2);
    line-height: 1.7;
    white-space: pre-wrap;
  }
</style>
