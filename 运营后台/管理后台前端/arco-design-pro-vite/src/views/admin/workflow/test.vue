<template>
  <div class="workflow-test-page">
    <PageHero
      title="工作流测试中心"
      subtitle="Workflow Test Center"
      description="用于 Agent 技术部上传测试输入、记录文件解析与 OCR 结果、验证工作流版本输出并进行人工评估。Excel、CSV、文本等资料走结构化解析，图片和 PDF 才进入 OCR 通道。"
      :actions="['刷新']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" class="section-gap" />

    <a-grid :cols="24" :col-gap="16" :row-gap="16" class="section-gap">
      <a-grid-item :span="9">
        <a-card :bordered="false" title="开始测试">
          <a-alert type="info" show-icon class="section-gap-sm">
            选择版本并上传文件后，点击「开始测试」即可一键执行工作流，实时查看进度并下载结果。
          </a-alert>
          <a-form :model="createForm" layout="vertical">
            <a-form-item field="workflowVersionId" label="工作流版本">
              <a-select
                v-model="createForm.workflowVersionId"
                placeholder="请选择版本"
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
            <a-form-item label="上传文件">
              <a-upload
                :auto-upload="false"
                :multiple="true"
                :file-list="pendingAssets"
                :show-file-list="true"
                accept="image/*,.pdf,.xlsx,.xls,.xlsm,.xlsb,.ods,.txt,.md,.csv,.json,.log,.doc,.docx"
                @change="handleAssetListChange"
                @remove="handleAssetListRemove"
              >
                <template #upload-button>
                  <a-button type="primary"> 选择文件（可多选） </a-button>
                </template>
              </a-upload>
              <div
                v-if="visibleParseResults.length"
                class="parse-preview-section"
              >
                <div class="editor-section-title">
                  解析预览
                  <span class="parse-preview-summary">
                    共 {{ visibleParseResults.length }} 个文件，成功
                    {{
                      visibleParseResults.filter((p) => p.status === 'success')
                        .length
                    }}，失败
                    {{
                      visibleParseResults.filter((p) => p.status === 'failure')
                        .length
                    }}
                  </span>
                </div>
                <a-collapse
                  :default-active-key="
                    visibleParseResults
                      .filter((p) => p.status === 'success')
                      .slice(0, 1)
                      .map((p) => p.uid)
                  "
                >
                  <a-collapse-item
                    v-for="preview in visibleParseResults"
                    :key="preview.uid"
                    :name="preview.uid"
                  >
                    <template #header>
                      <div class="parse-preview-header">
                        <span class="parse-preview-name">{{
                          preview.fileName
                        }}</span>
                        <a-tag :color="getParseStatusColor(preview.status)">
                          {{ getParseStatusLabel(preview.status) }}
                        </a-tag>
                        <span
                          v-if="preview.status === 'success'"
                          class="parse-preview-meta"
                        >
                          {{ preview.rowCount }} 行 /
                          {{ preview.sheetCount }} sheet
                        </span>
                      </div>
                    </template>
                    <div
                      v-if="
                        preview.status === 'failure' ||
                        preview.status === 'unsupported'
                      "
                      class="parse-preview-error"
                    >
                      {{ preview.errorMessage }}
                    </div>
                    <div v-else class="parse-preview-json-wrap">
                      <pre class="parse-preview-json">{{
                        preview.jsonText
                      }}</pre>
                    </div>
                  </a-collapse-item>
                </a-collapse>
              </div>
            </a-form-item>
            <a-space>
              <a-button
                type="primary"
                :loading="testStarting || analyzing || workflowRunStarting"
                @click="handleStartTest"
              >
                开始测试
              </a-button>
              <a-button @click="resetCreateForm">重置</a-button>
            </a-space>
          </a-form>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="15">
        <a-card :bordered="false" title="当前工作流概览">
          <a-descriptions
            v-if="workflowDetail"
            :column="2"
            layout="inline-horizontal"
            size="large"
          >
            <a-descriptions-item label="工作流">
              {{ workflowDetail.workflowName }}
            </a-descriptions-item>
            <a-descriptions-item label="分类">
              {{ workflowDetail.category || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="当前状态">
              {{ workflowDetail.status || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="已发布版本">
              {{ workflowDetail.publishedVersion || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="最近测试数">
              {{ runs.length }}
            </a-descriptions-item>
            <a-descriptions-item label="最近运行态">
              {{ workflowDetail.runtime || '-' }}
            </a-descriptions-item>
          </a-descriptions>
          <a-empty v-else description="未加载到工作流详情" />
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-card
      v-if="selectedRun || progressVisible"
      :bordered="false"
      class="section-gap inline-run-card"
      title="本次测试实时运行"
    >
      <a-spin
        :loading="detailLoading || workflowRunLoading"
        style="width: 100%"
      >
        <template v-if="selectedRun">
          <div class="inline-run-layout">
            <section class="inline-run-panel">
              <div class="inline-panel-title">运行概览</div>
              <a-descriptions
                :column="3"
                layout="inline-horizontal"
                size="small"
              >
                <a-descriptions-item label="测试名称">
                  {{ selectedRun.runTitle || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="版本">
                  {{ selectedRun.versionNo || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="测试状态">
                  <a-tag :color="getStatusColor(selectedRun.testStatus)">
                    {{ selectedRun.testStatus || '-' }}
                  </a-tag>
                </a-descriptions-item>
                <a-descriptions-item label="创建时间">
                  {{ selectedRun.createdAt || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="解析块">
                  {{ selectedRun.rawBlockCount || 0 }}
                </a-descriptions-item>
                <a-descriptions-item label="候选项">
                  {{ selectedRun.recognizedItemCount || 0 }}
                </a-descriptions-item>
              </a-descriptions>
            </section>

            <section class="inline-run-panel">
              <div class="inline-panel-title">实时节点</div>
              <div class="progress-header">
                <a-progress
                  :percent="progressPercent"
                  :status="progressStatus"
                />
                <span class="progress-step-label">
                  步骤 {{ currentStep }} / {{ totalSteps || '?' }}
                </span>
              </div>
              <div
                v-if="isRunInProgress || progressNodes.length"
                class="run-stage-banner"
                :class="{
                  'run-stage-banner--processing':
                    currentStageInfo.isProcessing,
                  'run-stage-banner--done':
                    !currentStageInfo.isProcessing &&
                    progressNodes.some(
                      (n) => n.type === 'workflow_complete'
                    ),
                  'run-stage-banner--error':
                    progressNodes.some((n) => n.type === 'workflow_error'),
                }"
              >
                <a-spin
                  v-if="currentStageInfo.isProcessing"
                  class="run-stage-spinner"
                />
                <div v-else class="run-stage-status-icon">
                  <icon-check-circle-fill
                    v-if="
                      progressNodes.some(
                        (n) => n.type === 'workflow_complete'
                      )
                    "
                  />
                  <icon-close-circle-fill
                    v-else-if="
                      progressNodes.some((n) => n.type === 'workflow_error')
                    "
                  />
                </div>
                <div class="run-stage-info">
                  <div class="run-stage-title">
                    {{ currentStageInfo.title }}
                  </div>
                  <div class="run-stage-description">
                    {{ currentStageInfo.description }}
                  </div>
                  <div class="run-stage-hint" v-if="currentStageInfo.hint">
                    {{ currentStageInfo.hint }}
                  </div>
                  <div class="run-stage-meta">
                    <span class="run-stage-meta-item">
                      <icon-clock-circle />
                      总耗时 <strong>{{ runElapsedText }}</strong>
                    </span>
                    <span
                      v-if="
                        currentNodeElapsedText &&
                        currentStageInfo.isProcessing
                      "
                      class="run-stage-meta-item run-stage-meta-item--accent"
                    >
                      本节点已耗时 <strong>{{
                        currentNodeElapsedText
                      }}</strong>
                    </span>
                  </div>
                </div>
              </div>
              <a-steps
                v-if="progressNodes.length"
                :current="currentStep - 1"
                size="small"
                direction="vertical"
              >
                <a-step
                  v-for="node in progressNodes"
                  :key="node.stepNo"
                  :title="node.nodeCode"
                  :status="
                    node.type === 'node_start'
                      ? 'process'
                      : node.status === 'succeeded'
                      ? 'finish'
                      : 'error'
                  "
                >
                  <template #description>
                    <div class="step-stage-label">
                      {{ nodeStageLabel(node.nodeType) }}
                    </div>
                    <span v-if="node.latencyMs" class="step-latency">
                      <icon-clock-circle />
                      {{ formatLatency(node.latencyMs) }}
                    </span>
                    <div v-if="node.error" class="error-text">
                      {{ node.error }}
                    </div>
                  </template>
                </a-step>
              </a-steps>
              <a-alert v-else type="info" show-icon class="section-gap-sm">
                当前测试运行已选中，开始执行后会在这里显示节点进度。
              </a-alert>
            </section>

            <section class="inline-run-panel inline-run-result">
              <div class="inline-panel-title">输出结果</div>
              <template
                v-if="
                  workflowRunDetail &&
                  (workflowRunDetail.status === 'succeeded' ||
                    workflowRunDetail.status === 'failed')
                "
              >
                <WorkflowResultRenderer
                  :summary-cards="resultSummaryCards"
                  :charts="resultCharts"
                  :rows="resultRows"
                  :columns="resultColumns"
                  :output-text="workflowOutputText"
                  :error-message="workflowRunDetail.errorMessage"
                  @download-excel="handleDownloadExcel"
                />
              </template>
              <a-alert v-else type="info" show-icon>
                工作流完成后，AI 汇总表格和文本结果会显示在这里。
              </a-alert>
            </section>

            <section v-if="workflowRunDetail" class="inline-run-panel">
              <div class="inline-panel-title">运行详情</div>
              <a-descriptions
                :column="3"
                layout="inline-horizontal"
                size="small"
              >
                <a-descriptions-item label="运行 ID">
                  {{ workflowRunDetail.id || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="运行状态">
                  <a-tag :color="getStatusColor(workflowRunDetail.status)">
                    {{ workflowRunDetail.status || '-' }}
                  </a-tag>
                </a-descriptions-item>
                <a-descriptions-item label="Token / 成本">
                  {{ workflowRunDetail.totalTokens || 0 }} /
                  {{ workflowRunDetail.totalCost || '0' }}
                </a-descriptions-item>
                <a-descriptions-item label="开始时间">
                  {{ workflowRunDetail.startedAt || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="结束时间">
                  {{ workflowRunDetail.finishedAt || '进行中' }}
                </a-descriptions-item>
                <a-descriptions-item label="错误信息">
                  {{ workflowRunDetail.errorMessage || '无' }}
                </a-descriptions-item>
              </a-descriptions>
            </section>
          </div>
        </template>
        <a-empty v-else description="开始测试后会在这里显示实时节点和结果" />
      </a-spin>
    </a-card>

    <a-card :bordered="false" class="section-gap" title="测试运行记录">
      <a-table
        :loading="loading"
        :columns="columns"
        :data="runs"
        row-key="id"
        :pagination="false"
      >
        <template #runTitle="{ record }">
          <div class="table-title">{{
            record.runTitle || '未命名测试运行'
          }}</div>
          <div class="table-subtitle">
            {{ record.versionNo }} / {{ record.testType }}
          </div>
        </template>
        <template #ocr="{ record }">
          <div class="table-title">
            {{ getRunParseMethodLabel(record) }}
          </div>
          <div class="table-subtitle">
            {{ record.ocrEngineType || '-' }}
          </div>
        </template>
        <template #status="{ record }">
          <a-tag :color="getStatusColor(record.testStatus)">
            {{ record.testStatus }}
          </a-tag>
          <div class="table-subtitle">
            评估：{{ record.evaluationStatus || '-' }}
          </div>
        </template>
        <template #stats="{ record }">
          <div class="table-title">块 {{ record.rawBlockCount }}</div>
          <div class="table-subtitle">
            候选项 {{ record.recognizedItemCount }}
          </div>
        </template>
        <template #operator="{ record }">
          <div class="table-title">{{ record.operatorName || '-' }}</div>
          <div class="table-subtitle">{{ record.createdAt }}</div>
        </template>
        <template #actions="{ record }">
          <a-space>
            <a-button type="text" size="small" @click="openDetail(record.id)">
              查看详情
            </a-button>
          </a-space>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:visible="detailVisible"
      width="720px"
      :footer="false"
      title="测试运行详情"
      :modal-style="{ borderRadius: '14px' }"
    >
      <a-spin :loading="detailLoading" style="width: 100%">
        <template v-if="selectedRun">
          <a-space direction="vertical" fill :size="16">
            <a-card :bordered="false" title="运行概览">
              <a-descriptions :column="2" layout="inline-horizontal">
                <a-descriptions-item label="测试名称">
                  {{ selectedRun.runTitle || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="工作流">
                  {{ selectedRun.workflowName || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="版本">
                  {{ selectedRun.versionNo || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="状态">
                  {{ selectedRun.testStatus || '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="解析方式">
                  {{ getRunParseMethodLabel(selectedRun) }}
                </a-descriptions-item>
                <a-descriptions-item label="创建时间">
                  {{ selectedRun.createdAt || '-' }}
                </a-descriptions-item>
              </a-descriptions>
              <div class="detail-summary">{{ selectedRun.summary || '-' }}</div>
            </a-card>

            <a-card :bordered="false" title="测试资料">
              <a-alert type="info" show-icon class="section-gap-sm">
                这里上传的是 Agent
                技术部用于测试工作流的内部资料，文件会绑定到当前测试运行，不进入商家正式业务链路。
              </a-alert>
              <a-upload
                :auto-upload="false"
                :multiple="true"
                :file-list="pendingAssets"
                :show-file-list="true"
                accept="image/*,.pdf,.xlsx,.xls,.xlsm,.xlsb,.ods,.txt,.md,.csv,.json,.log,.doc,.docx"
                @change="handleAssetListChange"
                @remove="handleAssetListRemove"
              >
                <template #upload-button>
                  <a-button type="primary"> 选择测试资料（可多选） </a-button>
                </template>
              </a-upload>

              <!-- 解析预览：选完文件后立即在此显示每个文件的整合 JSON（提交时也是这段 JSON） -->
              <div
                v-if="visibleParseResults.length"
                class="parse-preview-section"
              >
                <div class="editor-section-title">
                  解析预览（JSON 形式，提交到后端也是这段）
                  <span class="parse-preview-summary">
                    共 {{ visibleParseResults.length }} 个文件，已成功
                    {{
                      visibleParseResults.filter((p) => p.status === 'success')
                        .length
                    }}
                    个，失败
                    {{
                      visibleParseResults.filter((p) => p.status === 'failure')
                        .length
                    }}
                    个，不支持
                    {{
                      visibleParseResults.filter(
                        (p) => p.status === 'unsupported'
                      ).length
                    }}
                    个
                  </span>
                </div>
                <a-collapse
                  :default-active-key="
                    visibleParseResults
                      .filter((p) => p.status === 'success')
                      .slice(0, 1)
                      .map((p) => p.uid)
                  "
                >
                  <a-collapse-item
                    v-for="preview in visibleParseResults"
                    :key="preview.uid"
                    :name="preview.uid"
                  >
                    <template #header>
                      <div class="parse-preview-header">
                        <span class="parse-preview-name">{{
                          preview.fileName
                        }}</span>
                        <a-tag :color="getParseStatusColor(preview.status)">
                          {{ getParseStatusLabel(preview.status) }}
                        </a-tag>
                        <span
                          v-if="preview.status === 'success'"
                          class="parse-preview-meta"
                        >
                          {{ preview.rowCount }}
                          {{
                            isExcelLikeExt(preview.fileExt)
                              ? '行'
                              : '行（文本）'
                          }}
                          / {{ preview.sheetCount }} 个 sheet /
                          {{ formatCharCount(preview.jsonCharCount) }} 字符
                        </span>
                      </div>
                    </template>
                    <div
                      v-if="
                        preview.status === 'failure' ||
                        preview.status === 'unsupported'
                      "
                      class="parse-preview-error"
                    >
                      {{ preview.errorMessage }}
                    </div>
                    <div
                      v-else-if="preview.status === 'parsing'"
                      class="parse-preview-loading"
                    >
                      <a-spin :size="14" />
                      <span>正在解析，请稍候…</span>
                    </div>
                    <div v-else class="parse-preview-json-wrap">
                      <a-typography-paragraph
                        copyable
                        :copy-text="preview.jsonText || ''"
                        class="parse-preview-json-meta"
                      >
                        点击右上角复制可把这段 JSON 完整拷走
                      </a-typography-paragraph>
                      <pre class="parse-preview-json">{{
                        preview.jsonText
                      }}</pre>
                    </div>
                  </a-collapse-item>
                </a-collapse>
              </div>

              <a-space class="section-gap-sm">
                <a-button
                  type="primary"
                  :disabled="
                    !pendingAssets.length || analyzing || workflowRunStarting
                  "
                  :loading="analyzing || workflowRunStarting"
                  @click="handleAnalyzeTestRun"
                >
                  提交分析到后端
                </a-button>
                <span class="hint-text">
                  已选 {{ pendingAssets.length }} 个，已绑定
                  {{ selectedRun.assets?.length || 0 }} 个；
                  点击「提交分析到后端」后，前端解析结果会与已绑定文件一并提交，
                  由后端工作流触发 AI 分析
                </span>
              </a-space>
              <div class="editor-section">
                <div class="editor-section-title">已绑定文件</div>
                <div v-if="selectedRun.assets?.length" class="editor-list">
                  <div
                    v-for="asset in selectedRun.assets"
                    :key="asset.id"
                    class="editor-card"
                  >
                    <div class="record-head">
                      <span class="record-title">{{
                        asset.originalFileName
                      }}</span>
                      <a-tag
                        :color="asset.status === 'available' ? 'green' : 'gray'"
                      >
                        {{ asset.status }}
                      </a-tag>
                    </div>
                    <div class="record-body">
                      {{ formatFileSize(asset.fileSize) }} /
                      {{ asset.fileExt || '-' }}
                    </div>
                    <div class="record-meta">
                      {{ asset.createdAt }}
                    </div>
                    <a-space class="section-gap-sm">
                      <a-link
                        v-if="asset.previewUrl"
                        @click="handlePreviewAsset(asset)"
                      >
                        预览
                      </a-link>
                      <a-link
                        v-if="asset.downloadUrl"
                        @click="handleDownloadAsset(asset)"
                      >
                        下载
                      </a-link>
                    </a-space>
                  </div>
                </div>
                <a-empty
                  v-else
                  description="当前还没有绑定测试资料，请先上传截图、PDF、Excel 或文本文件"
                />
              </div>
            </a-card>

            <a-collapse>
              <a-collapse-item
                key="advanced"
                title="高级功能（解析结果 / 人工评估）"
              >
                <a-card :bordered="false" title="文件解析 / OCR / 结构化输入">
                  <a-grid :cols="2" :col-gap="12">
                    <a-grid-item>
                      <div class="table-title">原始块数量</div>
                      <div class="table-subtitle">{{
                        selectedRun.rawBlockCount
                      }}</div>
                    </a-grid-item>
                    <a-grid-item>
                      <div class="table-title">候选项数量</div>
                      <div class="table-subtitle">
                        {{ selectedRun.recognizedItemCount }}
                      </div>
                    </a-grid-item>
                  </a-grid>
                  <a-divider />
                  <a-alert type="info" show-icon class="section-gap-sm">
                    Excel、CSV、JSON、日志和文本资料会直接解析为原始块；图片和
                    PDF 才需要
                    OCR。也支持继续手动录入或调整后再「提交解析结果」。
                  </a-alert>
                  <a-form :model="ocrEngineForm" layout="vertical">
                    <a-grid :cols="24" :col-gap="12">
                      <a-grid-item :span="8">
                        <a-form-item field="engine_type" label="解析方式">
                          <a-select v-model="ocrEngineForm.engine_type">
                            <a-option value="client_json">
                              前端结构化解析（Excel/CSV/文本）
                            </a-option>
                            <a-option value="passthrough">
                              文本直通（自动解析 txt/md/csv）
                            </a-option>
                            <a-option value="manual_text">
                              手动文本（自动解析文本类资料）
                            </a-option>
                            <a-option value="tesseract_js">
                              OCR（图片/PDF，暂未接入）
                            </a-option>
                            <a-option value="manual_mock"
                              >人工录入解析块</a-option
                            >
                          </a-select>
                        </a-form-item>
                      </a-grid-item>
                      <a-grid-item :span="8">
                        <a-form-item field="engine_version" label="引擎版本">
                          <a-input
                            v-model="ocrEngineForm.engine_version"
                            placeholder="例如 5.1.0"
                          />
                        </a-form-item>
                      </a-grid-item>
                      <a-grid-item :span="8">
                        <a-form-item field="language" label="识别语言">
                          <a-input
                            v-model="ocrEngineForm.language"
                            placeholder="例如 zh-CN"
                          />
                        </a-form-item>
                      </a-grid-item>
                    </a-grid>
                    <div class="engine-hint">
                      文本类资料（.txt/.md/.csv/.json/.log）自动按行解析；Excel
                      类（.xlsx/.xls/.xlsm/.xlsb）由前端 SheetJS
                      直接读取生成原始块；图片和 PDF 进入 OCR 通道；Word
                      暂不支持自动解析，可手动录入解析结果。
                    </div>
                  </a-form>
                  <div class="editor-toolbar">
                    <a-space wrap>
                      <a-button size="small" @click="appendRecognizedItem">
                        新增候选项
                      </a-button>
                      <a-button size="small" @click="fillSampleOCRDraft">
                        填充示例
                      </a-button>
                      <a-button
                        size="small"
                        status="warning"
                        @click="resetOCRDraft"
                      >
                        清空草稿
                      </a-button>
                      <a-button
                        type="primary"
                        size="small"
                        :loading="submittingOCR"
                        @click="handleSubmitOCR"
                      >
                        提交解析结果
                      </a-button>
                    </a-space>
                  </div>
                  <div class="editor-section">
                    <div class="editor-section-title">结构化候选项草稿</div>
                    <div v-if="recognizedItemDrafts.length" class="editor-list">
                      <div
                        v-for="(item, index) in recognizedItemDrafts"
                        :key="item.item_id || index"
                        class="editor-card"
                      >
                        <div class="record-head">
                          <span class="record-title"
                            >候选项 {{ index + 1 }}</span
                          >
                          <a-button
                            type="text"
                            status="danger"
                            size="mini"
                            @click="removeRecognizedItem(index)"
                          >
                            删除
                          </a-button>
                        </div>
                        <a-grid :cols="24" :col-gap="12">
                          <a-grid-item :span="8">
                            <a-form-item label="指标标题">
                              <a-input v-model="item.metric_title" />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="指标编码">
                              <a-input v-model="item.metric_code" />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="业务域">
                              <a-input
                                v-model="item.domain_code"
                                placeholder="如 shop / ad"
                              />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="业务日期">
                              <a-input
                                v-model="item.biz_date"
                                placeholder="YYYY-MM-DD"
                              />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="数值">
                              <a-input v-model="item.value" />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="单位">
                              <a-input
                                v-model="item.unit"
                                placeholder="元 / % / 次"
                              />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="来源类型">
                              <a-input v-model="item.source_type" />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="来源文件 ID">
                              <a-input
                                v-model="item.source_asset_id"
                                placeholder="可留空"
                              />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="8">
                            <a-form-item label="置信度">
                              <a-input-number
                                v-model="item.confidence_score"
                                :min="0"
                                :max="1"
                                :step="0.01"
                                mode="button"
                                :precision="2"
                              />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="24">
                            <a-form-item label="来源原始块">
                              <a-select
                                v-model="item.raw_block_ids"
                                multiple
                                allow-clear
                                placeholder="选择该候选项引用的原始块"
                              >
                                <a-option
                                  v-for="option in rawBlockOptions"
                                  :key="option.value"
                                  :value="option.value"
                                >
                                  {{ option.label }}
                                </a-option>
                              </a-select>
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="12">
                            <a-form-item label="AI 推断">
                              <a-switch v-model="item.inferred" />
                            </a-form-item>
                          </a-grid-item>
                          <a-grid-item :span="12">
                            <a-form-item label="需人工确认">
                              <a-switch v-model="item.needs_user_confirm" />
                            </a-form-item>
                          </a-grid-item>
                        </a-grid>
                      </div>
                    </div>
                    <a-empty
                      v-else
                      description="当前还没有结构化候选项草稿，可新增或填充示例"
                    />
                  </div>
                  <div class="editor-section">
                    <div class="editor-section-title">已保存结果预览</div>
                    <a-space direction="vertical" fill :size="8">
                      <div
                        v-for="item in selectedRun.recognizedItems?.slice(
                          0,
                          6
                        ) || []"
                        :key="item.item_id"
                        class="history-item"
                      >
                        <div class="record-head">
                          <span class="record-title">{{
                            item.metric_title
                          }}</span>
                          <a-tag
                            :color="
                              item.confidence_score >= 0.85 ? 'green' : 'orange'
                            "
                          >
                            {{ item.confidence_score }}
                          </a-tag>
                        </div>
                        <div class="record-body">
                          {{ item.biz_date }} / {{ item.value }}
                          {{ item.unit || '' }}
                        </div>
                        <div class="record-meta">
                          {{ item.metric_code }}
                          <span v-if="item.raw_block_ids?.length">
                            · 来源块 {{ item.raw_block_ids.join(', ') }}
                          </span>
                        </div>
                      </div>
                      <a-empty
                        v-if="!selectedRun.recognizedItems?.length"
                        description="当前还没有已保存的解析结果"
                      />
                    </a-space>
                  </div>
                </a-card>

                <a-card
                  v-if="progressVisible"
                  :bordered="false"
                  title="执行进度"
                >
                  <div class="progress-header">
                    <a-progress
                      :percent="progressPercent"
                      :status="progressStatus"
                    />
                    <span class="progress-step-label">
                      步骤 {{ currentStep }} / {{ totalSteps || '?' }}
                    </span>
                  </div>
                  <div
                    v-if="isRunInProgress || progressNodes.length"
                    class="run-stage-banner"
                    :class="{
                      'run-stage-banner--processing':
                        currentStageInfo.isProcessing,
                      'run-stage-banner--done':
                        !currentStageInfo.isProcessing &&
                        progressNodes.some(
                          (n) => n.type === 'workflow_complete'
                        ),
                      'run-stage-banner--error':
                        progressNodes.some((n) => n.type === 'workflow_error'),
                    }"
                  >
                    <a-spin
                      v-if="currentStageInfo.isProcessing"
                      class="run-stage-spinner"
                    />
                    <div v-else class="run-stage-status-icon">
                      <icon-check-circle-fill
                        v-if="
                          progressNodes.some(
                            (n) => n.type === 'workflow_complete'
                          )
                        "
                      />
                      <icon-close-circle-fill
                        v-else-if="
                          progressNodes.some((n) => n.type === 'workflow_error')
                        "
                      />
                    </div>
                    <div class="run-stage-info">
                      <div class="run-stage-title">
                        {{ currentStageInfo.title }}
                      </div>
                      <div class="run-stage-description">
                        {{ currentStageInfo.description }}
                      </div>
                      <div class="run-stage-hint" v-if="currentStageInfo.hint">
                        {{ currentStageInfo.hint }}
                      </div>
                      <div class="run-stage-meta">
                        <span class="run-stage-meta-item">
                          <icon-clock-circle />
                          总耗时 <strong>{{ runElapsedText }}</strong>
                        </span>
                        <span
                          v-if="
                            currentNodeElapsedText &&
                            currentStageInfo.isProcessing
                          "
                          class="run-stage-meta-item run-stage-meta-item--accent"
                        >
                          本节点已耗时 <strong>{{
                            currentNodeElapsedText
                          }}</strong>
                        </span>
                      </div>
                    </div>
                  </div>
                  <a-steps
                    v-if="progressNodes.length"
                    :current="currentStep - 1"
                    size="small"
                    direction="vertical"
                    class="section-gap-sm"
                  >
                    <a-step
                      v-for="node in progressNodes"
                      :key="node.stepNo"
                      :title="node.nodeCode"
                      :status="
                        node.type === 'node_start'
                          ? 'process'
                          : node.status === 'succeeded'
                          ? 'finish'
                          : 'error'
                      "
                    >
                      <template #description>
                        <div class="step-stage-label">
                          {{ nodeStageLabel(node.nodeType) }}
                        </div>
                        <span v-if="node.latencyMs" class="step-latency">
                          <icon-clock-circle />
                          {{ formatLatency(node.latencyMs) }}
                        </span>
                        <div v-if="node.error" class="error-text">
                          {{ node.error }}
                        </div>
                      </template>
                    </a-step>
                  </a-steps>
                  <a-alert
                    v-else
                    type="info"
                    show-icon
                    class="section-gap-sm"
                  >
                    点击「提交分析到后端」或「开始测试」后会在此显示 AI
                    处理流程提示与计时。
                  </a-alert>
                </a-card>

                <a-card
                  v-if="
                    workflowRunDetail &&
                    (workflowRunDetail.status === 'succeeded' ||
                      workflowRunDetail.status === 'failed')
                  "
                  :bordered="false"
                  title="执行结果"
                >
                  <WorkflowResultRenderer
                    :summary-cards="resultSummaryCards"
                    :charts="resultCharts"
                    :rows="resultRows"
                    :columns="resultColumns"
                    :output-text="workflowOutputText"
                    :error-message="workflowRunDetail.errorMessage"
                    @download-excel="handleDownloadExcel"
                  />
                </a-card>

                <a-card
                  v-if="workflowRunDetail"
                  :bordered="false"
                  title="运行详情"
                >
                  <a-descriptions :column="2" layout="inline-horizontal">
                    <a-descriptions-item label="运行 ID">
                      {{ workflowRunDetail.id || '-' }}
                    </a-descriptions-item>
                    <a-descriptions-item label="运行状态">
                      <a-tag :color="getStatusColor(workflowRunDetail.status)">
                        {{ workflowRunDetail.status || '-' }}
                      </a-tag>
                    </a-descriptions-item>
                    <a-descriptions-item label="开始时间">
                      {{ workflowRunDetail.startedAt || '-' }}
                    </a-descriptions-item>
                    <a-descriptions-item label="结束时间">
                      {{ workflowRunDetail.finishedAt || '进行中' }}
                    </a-descriptions-item>
                    <a-descriptions-item label="Token / 成本">
                      {{ workflowRunDetail.totalTokens || 0 }} /
                      {{ workflowRunDetail.totalCost || '0' }}
                    </a-descriptions-item>
                    <a-descriptions-item :span="2" label="错误信息">
                      {{ workflowRunDetail.errorMessage || '无' }}
                    </a-descriptions-item>
                  </a-descriptions>
                </a-card>

                <a-card :bordered="false" title="人工评估">
                  <a-alert
                    v-if="selectedRun.evaluationComment"
                    type="success"
                    show-icon
                    class="section-gap-sm"
                  >
                    当前已保存备注：{{ selectedRun.evaluationComment }}
                  </a-alert>
                  <a-form :model="evaluateForm" layout="vertical">
                    <a-form-item field="evaluationStatus" label="评估结论">
                      <a-select v-model="evaluateForm.evaluationStatus">
                        <a-option value="passed">通过</a-option>
                        <a-option value="warning">需关注</a-option>
                        <a-option value="failed">失败</a-option>
                      </a-select>
                    </a-form-item>
                    <a-form-item field="reviewComment" label="评估备注">
                      <a-textarea
                        v-model="evaluateForm.reviewComment"
                        :auto-size="{ minRows: 3, maxRows: 5 }"
                        placeholder="记录本次测试的主要问题、风险与发布建议"
                      />
                    </a-form-item>
                    <a-space>
                      <a-button
                        type="primary"
                        :loading="evaluating"
                        @click="handleEvaluate"
                      >
                        保存评估
                      </a-button>
                    </a-space>
                  </a-form>
                </a-card>
              </a-collapse-item>
            </a-collapse>
          </a-space>
        </template>
      </a-spin>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import {
    computed,
    onBeforeUnmount,
    onMounted,
    reactive,
    ref,
    watch,
  } from 'vue';
  import { useRoute } from 'vue-router';
  import axios from 'axios';
  import { Message } from '@arco-design/web-vue';
  import type { FileItem } from '@arco-design/web-vue/es/upload/interfaces';
  import type {
    AdminWorkflowRecognizedItem,
    AdminWorkflowTestAssetItem,
    AdminWorkflowTestRunDetailResponse,
    AdminWorkflowTestRunItem,
    CreateAdminWorkflowTestRunPayload,
    WorkflowRunDetailResponse,
    WorkflowDetailResponse,
    WorkflowProgressEvent,
    WorkflowVersionItem,
    MetricItem,
  } from '@/api/admin';
  import {
    createAdminWorkflowTestRun,
    evaluateAdminWorkflowTestRun,
    getAdminWorkflowTestRunDetail,
    getAdminWorkflowTestRunList,
    getWorkflowRunDetail,
    getWorkflowDetail,
    submitAdminWorkflowTestOCRResult,
    startAdminWorkflowTestRunExecution,
    uploadAdminWorkflowTestAsset,
    analyzeAdminWorkflowTestRun,
    subscribeWorkflowTestProgress,
  } from '@/api/admin';
  import {
    excelRowsToRawBlocks,
    isExcelLikeExt,
    parseExcelFile,
  } from '@/utils/excel-parser';
  import { getToken } from '@/utils/auth';
  import * as XLSX from 'xlsx';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import WorkflowResultRenderer from './components/workflow-result-renderer.vue';
  import type {
    WorkflowResultChartPanel,
    WorkflowResultSummaryCard,
  } from './components/workflow-result-types';

  const route = useRoute();
  const workflowId = computed(() => String(route.params.id || ''));
  const WORKFLOW_EXCEL_PARSE_OPTIONS = { includeEmpty: true };

  const loading = ref(false);
  const detailLoading = ref(false);
  const workflowRunLoading = ref(false);
  const workflowRunStarting = ref(false);
  const evaluating = ref(false);
  const submittingOCR = ref(false);
  const analyzing = ref(false);
  const detailVisible = ref(false);
  const pendingAssets = ref<FileItem[]>([]);
  const workflowDetail = ref<WorkflowDetailResponse | null>(null);
  const runs = ref<AdminWorkflowTestRunItem[]>([]);
  const selectedRun = ref<AdminWorkflowTestRunDetailResponse | null>(null);
  const workflowRunDetail = ref<WorkflowRunDetailResponse | null>(null);
  const recognizedItemDrafts = ref<AdminWorkflowRecognizedItem[]>([]);
  let workflowRunPollTimer: ReturnType<typeof setTimeout> | null = null;

  // SSE 进度监听状态
  const progressNodes = ref<WorkflowProgressEvent[]>([]);
  const currentStep = ref(0);
  const totalSteps = ref(0);
  const testStarting = ref(false);
  let unlistenProgress: (() => void) | null = null;

  // 解析预览状态：每个 uid → 一次解析的快照。
  // 预览层仍保留文件级 JSON，方便人工核对；
  // 真正提交给 `/ocr-result` 时改为按 Excel 行 / 文本行拆成多个解析原始块。
  // 接口名仍沿用 ocr-result 是为了兼容旧库与旧流程。
  type ParseStatus = 'parsing' | 'success' | 'failure' | 'unsupported';
  interface ParsedPreviewOCRBlock {
    text: string;
    confidence: number;
    bbox: { x: number; y: number; width: number; height: number };
    line_index: number;
    paragraph_index: number;
  }
  interface ParsedPreview {
    uid: string;
    fileName: string;
    fileExt: string;
    status: ParseStatus;
    /** Excel = row_count，文本 = line_count */
    rowCount: number;
    /** Excel = sheet_count，文本 = 1 */
    sheetCount: number;
    /** 字符数（用于在预览上方展示规模） */
    jsonCharCount: number;
    /** 提交到后端时的文本载荷；preview 里展示的就是这个 JSON */
    jsonText?: string;
    /** 实际提交给 /ocr-result 的解析原始块明细 */
    ocrBlocks?: ParsedPreviewOCRBlock[];
    errorMessage?: string;
  }
  const parseResults = ref<Record<string, ParsedPreview>>({});

  const createForm = reactive<CreateAdminWorkflowTestRunPayload>({
    workflowVersionId: '',
    runTitle: '',
    testType: 'ocr_parse',
    inputType: 'mixed',
    ocrEnabled: false,
    ocrEngineType: 'client_json',
    summary: '',
    assetIds: [],
  });

  const evaluateForm = reactive({
    evaluationStatus: 'passed',
    reviewComment: '',
  });
  const ocrEngineForm = reactive({
    engine_type: 'client_json',
    engine_version: '',
    language: 'zh-CN',
  });

  const columns = [
    { title: '测试运行', slotName: 'runTitle' },
    { title: '解析方式', slotName: 'ocr', width: 160 },
    { title: '状态', slotName: 'status', width: 140 },
    { title: '识别统计', slotName: 'stats', width: 120 },
    { title: '操作人 / 时间', slotName: 'operator', width: 180 },
    { title: '操作', slotName: 'actions', width: 120 },
  ];

  const versions = computed<WorkflowVersionItem[]>(
    () => workflowDetail.value?.versions || []
  );

  const OCR_ENGINE_TYPES = ['tesseract_js', 'rapidocr', 'paddle_ocr'];
  const TEXT_PARSE_ENGINE_TYPES = ['passthrough', 'manual_text'];
  const STRUCTURED_PARSE_ENGINE_TYPES = ['client_json'];
  const isOCRRun = (record: {
    ocrEnabled?: boolean;
    ocrEngineType?: string;
    inputType?: string;
  }) => {
    const engine = (record.ocrEngineType || '').toLowerCase();
    return (
      record.ocrEnabled ||
      OCR_ENGINE_TYPES.includes(engine) ||
      record.inputType === 'image' ||
      record.inputType === 'pdf'
    );
  };
  const getRunParseMethodLabel = (record: {
    ocrEnabled?: boolean;
    ocrEngineType?: string;
    inputType?: string;
  }) => {
    const engine = (record.ocrEngineType || '').toLowerCase();
    if (STRUCTURED_PARSE_ENGINE_TYPES.includes(engine)) return '结构化解析';
    if (TEXT_PARSE_ENGINE_TYPES.includes(engine)) return '文本解析';
    if (isOCRRun(record)) return 'OCR 解析';
    return '结构化解析';
  };

  const metrics = computed<MetricItem[]>(() => [
    {
      label: '测试运行数',
      value: String(runs.value.length),
      hint: '当前工作流最近测试运行',
    },
    {
      label: '需要 OCR',
      value: String(runs.value.filter((item) => isOCRRun(item)).length),
      hint: '图片 / PDF 等进入 OCR 通道的测试运行数',
    },
    {
      label: '通过评估',
      value: String(
        runs.value.filter((item) => item.evaluationStatus === 'passed').length
      ),
      hint: '人工评估标记为通过',
    },
    {
      label: '待处理',
      value: String(runs.value.filter((item) => !item.evaluationStatus).length),
      hint: '尚未人工评估的运行',
    },
  ]);
  const rawBlockOptions = computed(() =>
    (selectedRun.value?.rawBlocks || []).map((item, index) => ({
      value: item.block_id,
      label: `${item.block_id || `block_${index + 1}`} / ${
        item.text || '未填写文本'
      }`,
    }))
  );

  const IMAGE_EXTS = [
    '.png',
    '.jpg',
    '.jpeg',
    '.webp',
    '.gif',
    '.bmp',
    '.tif',
    '.tiff',
    '.heic',
  ];
  const PDF_EXTS = ['.pdf'];
  // 文本类扩展名：与后端 workflow_test_center.isTextLikeExt 保持一致
  const TEXT_LIKE_EXTS = ['.txt', '.md', '.log', '.csv', '.json'];
  const normalizeFileExt = (value?: string) => {
    const ext = (value || '').toLowerCase().replace(/^\s+|\s+$/g, '');
    if (!ext) return '';
    return ext.startsWith('.') ? ext : `.${ext}`;
  };
  const getExtFromName = (fileName?: string) => {
    if (!fileName || !fileName.includes('.')) return '';
    return `.${fileName.split('.').pop() || ''}`.toLowerCase();
  };
  const isImageLikeAsset = (params: {
    fileExt?: string;
    mimeType?: string;
    fileName?: string;
  }) => {
    const ext = normalizeFileExt(
      params.fileExt || getExtFromName(params.fileName)
    );
    const mimeType = (params.mimeType || '').toLowerCase();
    return IMAGE_EXTS.includes(ext) || mimeType.startsWith('image/');
  };
  const isPdfLikeAsset = (params: {
    fileExt?: string;
    mimeType?: string;
    fileName?: string;
  }) => {
    const ext = normalizeFileExt(
      params.fileExt || getExtFromName(params.fileName)
    );
    const mimeType = (params.mimeType || '').toLowerCase();
    return PDF_EXTS.includes(ext) || mimeType === 'application/pdf';
  };
  const isOCRRequiredAsset = (params: {
    fileExt?: string;
    mimeType?: string;
    fileName?: string;
  }) => isImageLikeAsset(params) || isPdfLikeAsset(params);
  const isTextLikeExt = (ext: string) =>
    TEXT_LIKE_EXTS.includes(normalizeFileExt(ext));
  const hasOCRMaterials = computed(() => {
    const existingAssets = selectedRun.value?.assets || [];
    if (
      existingAssets.some((asset) =>
        isOCRRequiredAsset({
          fileExt: asset.fileExt,
          mimeType: asset.mimeType,
          fileName: asset.originalFileName,
        })
      )
    ) {
      return true;
    }
    return pendingAssets.value.some((item) =>
      isOCRRequiredAsset({
        mimeType: item.file?.type,
        fileName: item.file?.name,
      })
    );
  });
  const syncCreateFormParseModeFromPendingAssets = () => {
    const files = pendingAssets.value
      .map((item) => item.file)
      .filter((file): file is File => Boolean(file));
    if (!files.length) {
      createForm.inputType = 'mixed';
      createForm.ocrEnabled = false;
      createForm.ocrEngineType = 'client_json';
      return;
    }
    const hasOCR = files.some((file) =>
      isOCRRequiredAsset({ mimeType: file.type, fileName: file.name })
    );
    const hasExcel = files.some((file) =>
      isExcelLikeExt(getExtFromName(file.name))
    );
    const hasText = files.some((file) =>
      isTextLikeExt(getExtFromName(file.name))
    );
    if (hasOCR) {
      const onlyPDF = files.every((file) =>
        isPdfLikeAsset({ mimeType: file.type, fileName: file.name })
      );
      const onlyImage = files.every((file) =>
        isImageLikeAsset({ mimeType: file.type, fileName: file.name })
      );
      if (onlyPDF) {
        createForm.inputType = 'pdf';
      } else if (onlyImage) {
        createForm.inputType = 'image';
      } else {
        createForm.inputType = 'mixed';
      }
      createForm.ocrEnabled = true;
      createForm.ocrEngineType = 'tesseract_js';
      return;
    }
    createForm.ocrEnabled = false;
    if (hasExcel) {
      createForm.inputType = hasText ? 'mixed' : 'excel';
      createForm.ocrEngineType = 'client_json';
      return;
    }
    if (hasText) {
      createForm.inputType = 'text';
      createForm.ocrEngineType = 'passthrough';
      return;
    }
    createForm.inputType = 'mixed';
    createForm.ocrEngineType = 'client_json';
  };
  const progressPercent = computed(() => {
    if (!totalSteps.value) return 0;
    return Math.round((currentStep.value / totalSteps.value) * 100);
  });
  const progressStatus = computed(() => {
    if (!progressNodes.value.length) return 'normal';
    const last = progressNodes.value[progressNodes.value.length - 1];
    if (last.type === 'workflow_error') return 'danger';
    if (last.type === 'workflow_complete') return 'success';
    return 'normal';
  });
  const progressVisible = computed(
    () =>
      workflowRunStarting.value ||
      progressNodes.value.length > 0 ||
      Boolean(workflowRunDetail.value)
  );

  // ============ AI 处理流程：阶段提示 / 计时 / 等待 ============
  const NODE_STAGE_LABELS: Record<string, string> = {
    start: '启动工作流',
    end: '汇总与持久化结果',
    load_context: '加载上传文件与上下文',
    parse_document: '解析文档与提取文本',
    ai_data_curation_report: 'AI 分析数据并生成报表',
    llm_chart_design: 'AI 设计可视化图表',
    validate_output: '校验输出与持久化',
    ai_node: '调用 AI 节点',
    http_request: '调用外部 HTTP 接口',
    workflow_error: '处理错误',
    workflow_complete: '全部完成',
  };
  const nodeStageLabel = (type?: string) => {
    const key = type || '';
    return NODE_STAGE_LABELS[key] || `执行节点（${key || '未知类型'}）`;
  };

  const runStartTimestamp = ref<number | null>(null);
  const nowTick = ref<number>(Date.now());
  let runTickTimer: ReturnType<typeof setInterval> | null = null;

  const startRunTicker = () => {
    runStartTimestamp.value = Date.now();
    nowTick.value = Date.now();
    if (runTickTimer) clearInterval(runTickTimer);
    runTickTimer = setInterval(() => {
      nowTick.value = Date.now();
    }, 1000);
  };
  const stopRunTicker = () => {
    if (runTickTimer) {
      clearInterval(runTickTimer);
      runTickTimer = null;
    }
  };

  const formatElapsed = (ms: number) => {
    const totalSec = Math.max(0, Math.floor(ms / 1000));
    const mm = String(Math.floor(totalSec / 60)).padStart(2, '0');
    const ss = String(totalSec % 60).padStart(2, '0');
    return `${mm}:${ss}`;
  };
  const runElapsedText = computed(() => {
    if (!runStartTimestamp.value) return '00:00';
    return formatElapsed(nowTick.value - runStartTimestamp.value);
  });

  const currentNodeStartTimestamp = ref<number | null>(null);
  const currentNodeElapsedText = computed(() => {
    if (!currentNodeStartTimestamp.value) return '';
    return formatElapsed(nowTick.value - currentNodeStartTimestamp.value);
  });

  const formatLatencySafe = (ms?: number) => {
    if (!ms || ms <= 0) return '';
    if (ms < 1000) return `${ms} ms`;
    return `${(ms / 1000).toFixed(2)} s`;
  };

  // 当前阶段提示信息（中文）
  const currentStageInfo = computed<{
    title: string;
    description: string;
    isProcessing: boolean;
    hint?: string;
  }>(() => {
    const lastNode = progressNodes.value[progressNodes.value.length - 1];
    if (!lastNode) {
      if (workflowRunStarting.value) {
        return {
          title: '正在准备启动工作流',
          description:
            '已选择文件并完成解析预览，后端正在创建运行实例并加载节点定义。',
          isProcessing: true,
          hint: '请稍候几秒，工作流启动后会自动推送节点进度。',
        };
      }
      return {
        title: '工作流尚未开始',
        description: '点击「开始测试」后会在此显示流程提示与计时信息。',
        isProcessing: false,
      };
    }
    if (lastNode.type === 'workflow_complete') {
      return {
        title: '工作流已执行完成',
        description:
          '所有节点已运行结束，正在刷新结果区域；你可以在下方查看图表、表格与文本输出。',
        isProcessing: false,
      };
    }
    if (lastNode.type === 'workflow_error') {
      return {
        title: '工作流执行异常',
        description:
          lastNode.error ||
          '工作流出现错误，请稍后查看节点步骤详情或联系 Agent 技术部排查。',
        isProcessing: false,
      };
    }
    if (lastNode.type === 'node_start') {
      return {
        title: nodeStageLabel(lastNode.nodeType),
        description: `正在执行节点 ${lastNode.nodeCode || ''}（${
          lastNode.nodeType || ''
        }）。AI 调用通常需要数秒至数十秒，OCR / 外部 HTTP 调用可能更久，请耐心等待。`,
        isProcessing: true,
        hint: '如需取消，可以关闭此页面或等待后端超时自动结束。',
      };
    }
    if (lastNode.type === 'node_finish') {
      return {
        title: `${nodeStageLabel(lastNode.nodeType)} · 已完成`,
        description: `节点 ${lastNode.nodeCode || ''} 已完成，耗时 ${
          lastNode.latencyMs ? formatLatencySafe(lastNode.latencyMs) : '未知'
        }。`,
        isProcessing: false,
      };
    }
    return {
      title: '处理中',
      description: '正在等待下一个节点事件…',
      isProcessing: true,
    };
  });

  const isRunInProgress = computed(
    () => workflowRunStarting.value || currentStageInfo.value.isProcessing
  );

  // 工作流结束（成功 / 失败）时停止累计计时器与当前节点计时
  watch(
    () => progressNodes.value,
    (nodes) => {
      const terminated = nodes.some(
        (n) => n.type === 'workflow_complete' || n.type === 'workflow_error'
      );
      if (terminated) {
        stopRunTicker();
        if (currentNodeStartTimestamp.value) {
          currentNodeStartTimestamp.value = null;
        }
      }
    }
  );

  // 每个节点开始时记录当前节点时间戳
  watch(
    () => progressNodes.value,
    (nodes) => {
      const last = nodes[nodes.length - 1];
      if (last?.type === 'node_start') {
        currentNodeStartTimestamp.value = Date.now();
      }
    }
  );

  const toRecord = (value: unknown): Record<string, unknown> | null => {
    if (!value) return null;
    if (typeof value === 'string') {
      try {
        const parsed = JSON.parse(value);
        return toRecord(parsed);
      } catch {
        return null;
      }
    }
    if (typeof value === 'object' && !Array.isArray(value)) {
      return value as Record<string, unknown>;
    }
    return null;
  };
  const toArray = (value: unknown): unknown[] =>
    Array.isArray(value) ? value : [];
  const toFiniteNumber = (value: unknown): number | null => {
    if (typeof value === 'number' && Number.isFinite(value)) return value;
    if (typeof value !== 'string') return null;
    const normalized = value.replace(/,/g, '').replace(/%$/, '').trim();
    if (!normalized) return null;
    const parsed = Number(normalized);
    return Number.isFinite(parsed) ? parsed : null;
  };
  const isDateLikeKey = (key: string) =>
    /日期|时间|date|day|month|week/i.test(key);
  const isNonMetricKey = (key: string) =>
    /来源|备注|建议|判断|是否|原因|类型|层级|source|remark|reason|status/i.test(
      key
    );
  const getRowValue = (row: Record<string, unknown>, key: string) => row[key];
  const getStringValue = (value: unknown) => {
    if (value === null || value === undefined) return '';
    return String(value).trim();
  };
  const getResultColumnKeys = (
    tableColumns: Array<{ dataIndex?: unknown; title?: unknown }>
  ) => tableColumns.map((item) => String(item.dataIndex || item.title));
  const detectResultDimensions = (
    rows: Record<string, unknown>[],
    tableColumns: Array<{ dataIndex?: unknown; title?: unknown }>
  ) => {
    const keys = getResultColumnKeys(tableColumns);
    const numericKeys = keys.filter((key) => {
      if (isNonMetricKey(key)) return false;
      const values = rows
        .map((row) => toFiniteNumber(getRowValue(row, key)))
        .filter((item): item is number => item !== null);
      return values.length > 0 && values.length >= Math.max(1, rows.length / 3);
    });
    const dateKey =
      keys.find((key) => isDateLikeKey(key) && !numericKeys.includes(key)) ||
      '';
    const categoryKey =
      keys.find((key) => !numericKeys.includes(key) && !isNonMetricKey(key)) ||
      dateKey ||
      keys.find((key) => !numericKeys.includes(key)) ||
      '';
    return { keys, numericKeys, dateKey, categoryKey };
  };
  const buildBaseChartOption = (
    title: string,
    categories: string[],
    series: Record<string, unknown>[],
    type: 'bar' | 'line'
  ) => ({
    tooltip: { trigger: 'axis' },
    legend: { top: 0, type: 'scroll' },
    grid: { left: 36, right: 18, top: 42, bottom: 42, containLabel: true },
    xAxis: {
      type: 'category',
      data: categories,
      axisLabel: { interval: 0, rotate: categories.length > 6 ? 35 : 0 },
    },
    yAxis: { type: 'value' },
    dataZoom:
      categories.length > 12
        ? [{ type: 'inside' }, { type: 'slider', height: 18, bottom: 8 }]
        : [],
    series: series.map((item) => ({
      ...item,
      type,
      smooth: type === 'line',
      barMaxWidth: 36,
    })),
    title: { text: title, show: false },
  });
  const buildPieChartOption = (
    rows: Record<string, unknown>[],
    categoryKey: string,
    metricKey: string
  ) => ({
    tooltip: { trigger: 'item' },
    legend: {
      type: 'scroll',
      orient: 'vertical',
      right: 0,
      top: 20,
      bottom: 20,
    },
    series: [
      {
        type: 'pie',
        radius: ['42%', '68%'],
        center: ['38%', '52%'],
        label: { formatter: '{b}: {d}%' },
        data: rows
          .map((row, index) => ({
            name:
              getStringValue(getRowValue(row, categoryKey)) ||
              `row-${index + 1}`,
            value: toFiniteNumber(getRowValue(row, metricKey)) || 0,
          }))
          .filter((item) => item.value > 0),
      },
    ],
  });
  const normalizeChartPayloadOption = (
    payload: Record<string, unknown>
  ): WorkflowResultChartPanel | null => {
    const option = toRecord(payload.option) || toRecord(payload.echartsOption);
    if (option) {
      return {
        key: getStringValue(payload.key) || getStringValue(payload.id),
        title:
          getStringValue(payload.title) ||
          getStringValue(payload.name) ||
          'Chart',
        description: getStringValue(payload.description),
        type: getStringValue(payload.type),
        option,
        span: Number(payload.span) || 12,
      };
    }
    const type = getStringValue(payload.type).toLowerCase();
    const series = toArray(payload.series);
    if (!series.length || !['bar', 'line'].includes(type)) return null;
    const categories = series.map((item, index) => {
      const row = toRecord(item) || {};
      return (
        getStringValue(row.date) ||
        getStringValue(row.bizDate) ||
        getStringValue(row.name) ||
        `item-${index + 1}`
      );
    });
    const metricKeys = Object.keys(toRecord(series[0]) || {}).filter(
      (key) => toFiniteNumber((toRecord(series[0]) || {})[key]) !== null
    );
    if (!metricKeys.length) return null;
    return {
      key: getStringValue(payload.key) || `payload_${type}`,
      title:
        getStringValue(payload.title) ||
        (type === 'line' ? '趋势图' : '柱状图'),
      type,
      option: buildBaseChartOption(
        getStringValue(payload.title) || '',
        categories,
        metricKeys.slice(0, 4).map((metricKey) => ({
          name: metricKey,
          data: series.map(
            (item) => toFiniteNumber((toRecord(item) || {})[metricKey]) || 0
          ),
        })),
        type as 'bar' | 'line'
      ),
      span: 12,
    };
  };
  const hasReportRows = (value: unknown) => {
    const payload = toRecord(value);
    if (!payload) return false;
    const reportTable = toRecord(payload.reportTable);
    return (
      Array.isArray(payload.reportRows) ||
      Array.isArray(reportTable?.rows) ||
      Array.isArray(payload.persistableFacts) ||
      Array.isArray(payload.persistedFacts)
    );
  };
  const isValidationOnlyOutput = (value: unknown) => {
    const payload = toRecord(value);
    if (!payload) return false;
    const keys = Object.keys(payload);
    return (
      keys.length > 0 &&
      keys.every((key) => ['valid', 'message'].includes(key)) &&
      'valid' in payload
    );
  };
  const collectWorkflowOutputCandidates = () => {
    const candidates: unknown[] = [];
    const output = workflowRunDetail.value?.outputJson;
    if (output) {
      candidates.push((output as Record<string, unknown>).finalOutput, output);
    }
    (workflowRunDetail.value?.nodes || [])
      .slice()
      .reverse()
      .forEach((node) => {
        candidates.push(node.outputJson?.finalOutput, node.outputJson);
      });
    return candidates;
  };
  const workflowDisplayOutput = computed<Record<string, unknown> | null>(() => {
    const candidates = collectWorkflowOutputCandidates();
    const businessOutput = candidates
      .map(toRecord)
      .find((item) => hasReportRows(item));
    if (businessOutput) return businessOutput;
    const nonValidationOutput = candidates
      .map(toRecord)
      .find((item) => item && !isValidationOnlyOutput(item));
    return nonValidationOutput || null;
  });

  const resultRows = computed<Record<string, unknown>[]>(() => {
    const output = workflowDisplayOutput.value || undefined;
    if (!output) return [];
    const { finalOutput } = output;
    const finalOutputObject =
      finalOutput &&
      typeof finalOutput === 'object' &&
      !Array.isArray(finalOutput)
        ? (finalOutput as Record<string, unknown>)
        : null;
    const outputReportTable = output.reportTable as
      | Record<string, unknown>
      | undefined;
    const finalReportTable = finalOutputObject?.reportTable as
      | Record<string, unknown>
      | undefined;
    const reportRows =
      output.reportRows ||
      outputReportTable?.rows ||
      finalOutputObject?.reportRows ||
      finalReportTable?.rows;
    if (Array.isArray(reportRows)) {
      return reportRows as Record<string, unknown>[];
    }
    if (Array.isArray(finalOutput)) return finalOutput;
    if (typeof finalOutput === 'string') {
      try {
        const parsed = JSON.parse(finalOutput);
        if (Array.isArray(parsed)) return parsed;
        if (
          parsed?.reportTable?.rows &&
          Array.isArray(parsed.reportTable.rows)
        ) {
          return parsed.reportTable.rows;
        }
        if (parsed?.reportRows && Array.isArray(parsed.reportRows)) {
          return parsed.reportRows;
        }
      } catch {
        // not JSON, fall through to text path
      }
    }
    return [];
  });
  const resultColumns = computed(() => {
    if (!resultRows.value.length) return [];
    const output = workflowDisplayOutput.value || undefined;
    const finalOutput = output?.finalOutput;
    const finalOutputObject =
      finalOutput &&
      typeof finalOutput === 'object' &&
      !Array.isArray(finalOutput)
        ? (finalOutput as Record<string, unknown>)
        : null;
    const outputReportTable = output?.reportTable as
      | Record<string, unknown>
      | undefined;
    const finalReportTable = finalOutputObject?.reportTable as
      | Record<string, unknown>
      | undefined;
    const configuredColumns =
      output?.reportColumns ||
      outputReportTable?.columns ||
      finalOutputObject?.reportColumns ||
      finalReportTable?.columns;
    const keys = Array.isArray(configuredColumns)
      ? configuredColumns.map((item) => String(item))
      : Object.keys(resultRows.value[0]);
    return keys.map((k) => ({
      title: k,
      dataIndex: k,
      ellipsis: true,
      tooltip: true,
    }));
  });
  const workflowOutputText = computed(() => {
    const output = workflowDisplayOutput.value || undefined;
    if (!output) return '';
    const finalOutput = output.finalOutput as Record<string, unknown> | string;
    if (typeof finalOutput === 'object' && finalOutput) {
      return String(
        finalOutput.analysisSummary ||
          finalOutput.text ||
          JSON.stringify(finalOutput, null, 2)
      );
    }
    return String(output.text || output.analysisSummary || finalOutput || '');
  });
  const resultSummaryCards = computed<WorkflowResultSummaryCard[]>(() => {
    const output = workflowDisplayOutput.value || {};
    const persistedFacts =
      toArray(output.persistedFacts).length ||
      toArray(output.persistableFacts).length ||
      Number(output.persistedFactCount || 0);
    const metadataOnly = toArray(output.metadataOnlyData).length;
    const { numericKeys } = detectResultDimensions(
      resultRows.value,
      resultColumns.value
    );
    return [
      {
        key: 'rows',
        label: '报表行数',
        value: String(resultRows.value.length),
        hint: '本次工作流输出的明细/汇总行',
        span: 6,
      },
      {
        key: 'facts',
        label: '可入库事实',
        value: String(Number.isFinite(persistedFacts) ? persistedFacts : 0),
        hint: 'AI 判定可沉淀到店铺数据的记录',
        span: 6,
      },
      {
        key: 'metadata',
        label: '本次元数据',
        value: String(metadataOnly),
        hint: '仅用于本次报表统筹的数据',
        span: 6,
      },
      {
        key: 'metrics',
        label: '可视化指标',
        value: String(numericKeys.length),
        hint: '从实际表头识别出的数值字段',
        span: 6,
      },
    ];
  });
  const resultCharts = computed<WorkflowResultChartPanel[]>(() => {
    const output = workflowDisplayOutput.value || {};
    const dashboardSchema = toRecord(output.dashboardSchema);
    const explicitPayloads = [
      ...toArray(output.chartPayloads),
      ...toArray(dashboardSchema?.chartPayloads),
    ]
      .map(toRecord)
      .filter((item): item is Record<string, unknown> => Boolean(item))
      .map(normalizeChartPayloadOption)
      .filter((item): item is WorkflowResultChartPanel => Boolean(item));
    if (explicitPayloads.length) {
      return explicitPayloads.map((item, index) => ({
        ...item,
        key: item.key || `chart_${index + 1}`,
      }));
    }

    const rows = resultRows.value;
    if (!rows.length) return [];
    const { numericKeys, dateKey, categoryKey } = detectResultDimensions(
      rows,
      resultColumns.value
    );
    if (!numericKeys.length) return [];

    const charts: WorkflowResultChartPanel[] = [];
    const xKey = dateKey || categoryKey;
    const categories = rows.map((row, index) => {
      if (xKey) {
        const value = getStringValue(getRowValue(row, xKey));
        if (value) return value;
      }
      return `row-${index + 1}`;
    });
    const mainMetricKeys = numericKeys.slice(0, 4);
    const metricSeries = mainMetricKeys.map((metricKey) => ({
      name: metricKey,
      data: rows.map((row) => toFiniteNumber(getRowValue(row, metricKey)) || 0),
    }));
    charts.push({
      key: 'metric_compare',
      title: '核心指标对比',
      description: '根据结果表中的真实数值字段生成',
      type: 'bar',
      option: buildBaseChartOption(
        '核心指标对比',
        categories,
        metricSeries,
        'bar'
      ),
      span: dateKey ? 12 : 24,
    });

    if (dateKey) {
      charts.push({
        key: 'metric_trend',
        title: '时间趋势',
        description: `按 ${dateKey} 展示`,
        type: 'line',
        option: buildBaseChartOption(
          '时间趋势',
          categories,
          metricSeries.slice(0, 3),
          'line'
        ),
        span: 12,
      });
    }

    if (categoryKey && numericKeys[0]) {
      const pieOption = buildPieChartOption(rows, categoryKey, numericKeys[0]);
      const pieSeries = toArray(toRecord(toArray(pieOption.series)[0])?.data);
      if (pieSeries.length >= 2) {
        charts.push({
          key: 'metric_share',
          title: `${numericKeys[0]}占比`,
          description: `按 ${categoryKey} 汇总`,
          type: 'pie',
          option: pieOption,
          span: 12,
        });
      }
    }
    return charts.slice(0, 3);
  });

  const localDraftId = (prefix: string) =>
    `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;

  const getToday = () => new Date().toISOString().slice(0, 10);

  const formatFileSize = (value?: number) => {
    if (!value) return '0 B';
    if (value < 1024) return `${value} B`;
    if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
    return `${(value / (1024 * 1024)).toFixed(1)} MB`;
  };
  const formatLatency = (value?: number) => {
    if (!value) return '0 ms';
    if (value < 1000) return `${value} ms`;
    return `${(value / 1000).toFixed(2)} s`;
  };
  // 把字符数格式化成「1.2 万 / 25.6 K / 320」之类的简写，方便在大体积 JSON 预览上快速感知规模
  const formatCharCount = (value?: number) => {
    if (!value && value !== 0) return '0';
    if (value < 1024) return `${value}`;
    if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)}K`;
    return `${(value / (1024 * 1024)).toFixed(2)}M`;
  };

  const createEmptyRecognizedItem = (
    partial: Partial<AdminWorkflowRecognizedItem> = {}
  ): AdminWorkflowRecognizedItem => ({
    item_id: partial.item_id || localDraftId('item'),
    domain_code: partial.domain_code || '',
    metric_code: partial.metric_code || '',
    metric_title: partial.metric_title || '',
    biz_date: partial.biz_date || getToday(),
    value: partial.value || '',
    unit: partial.unit || '',
    source_type: partial.source_type || 'ocr_local',
    source_asset_id: partial.source_asset_id || '',
    confidence_score: partial.confidence_score ?? 0.92,
    inferred: partial.inferred ?? false,
    needs_user_confirm: partial.needs_user_confirm ?? true,
    raw_block_ids: [...(partial.raw_block_ids || [])],
  });

  const resetOCRDraft = () => {
    recognizedItemDrafts.value = [];
    ocrEngineForm.engine_type = 'client_json';
    ocrEngineForm.engine_version = '';
    ocrEngineForm.language = 'zh-CN';
  };

  const hydrateOCRDraft = (
    detail: AdminWorkflowTestRunDetailResponse | null
  ) => {
    resetOCRDraft();
    if (!detail) return;
    ocrEngineForm.engine_type = detail.ocrEngineType || 'client_json';
    recognizedItemDrafts.value = (detail.recognizedItems || []).map((item) =>
      createEmptyRecognizedItem(item)
    );
  };

  const appendRecognizedItem = () => {
    recognizedItemDrafts.value.push(createEmptyRecognizedItem());
  };

  const removeRecognizedItem = (index: number) => {
    recognizedItemDrafts.value.splice(index, 1);
  };

  const fillSampleOCRDraft = () => {
    const savedBlocks = selectedRun.value?.rawBlocks || [];
    const firstBlockID = savedBlocks[0]?.block_id;
    const secondBlockID = savedBlocks[1]?.block_id || firstBlockID;
    recognizedItemDrafts.value = [
      createEmptyRecognizedItem({
        domain_code: 'ad',
        metric_code: 'ad_cost',
        metric_title: '广告消耗',
        biz_date: getToday(),
        value: '152',
        unit: '元',
        source_type: 'ocr_local',
        confidence_score: 0.97,
        inferred: false,
        needs_user_confirm: false,
        raw_block_ids: firstBlockID ? [firstBlockID] : [],
      }),
      createEmptyRecognizedItem({
        domain_code: 'shop',
        metric_code: 'labor_cost',
        metric_title: '人力成本',
        biz_date: getToday(),
        value: '230',
        unit: '元',
        source_type: 'ocr_local',
        confidence_score: 0.9,
        inferred: false,
        needs_user_confirm: true,
        raw_block_ids: secondBlockID ? [secondBlockID] : [],
      }),
    ];
  };

  const setDefaultVersion = () => {
    if (createForm.workflowVersionId || !versions.value.length) return;
    const preferred =
      versions.value.find((item) => item.status === 'published') ||
      versions.value.find((item) => item.status === 'testing') ||
      versions.value[0];
    createForm.workflowVersionId = preferred?.id || '';
  };

  const getStatusColor = (status?: string) => {
    if (status === 'passed') return 'green';
    if (status === 'failed') return 'red';
    if (status === 'warning') return 'orange';
    if (status === 'executed') return 'green';
    if (status === 'running') return 'arcoblue';
    if (status === 'ocr_completed') return 'arcoblue';
    return 'gray';
  };

  const loadRuns = async () => {
    const { data } = await getAdminWorkflowTestRunList({
      workflowId: workflowId.value,
    });
    runs.value = data.rows || [];
  };

  const loadPage = async () => {
    if (!workflowId.value) return;
    loading.value = true;
    try {
      const [{ data: detail }] = await Promise.all([
        getWorkflowDetail(workflowId.value),
        loadRuns(),
      ]);
      workflowDetail.value = detail;
      setDefaultVersion();
    } catch (error) {
      Message.error('加载工作流测试中心失败');
    } finally {
      loading.value = false;
    }
  };

  const resetCreateForm = () => {
    createForm.runTitle = '';
    createForm.testType = 'ocr_parse';
    createForm.inputType = 'mixed';
    createForm.ocrEnabled = false;
    createForm.ocrEngineType = 'client_json';
    createForm.summary = '';
    createForm.assetIds = [];
    setDefaultVersion();
  };

  const clearWorkflowRunPolling = () => {
    if (workflowRunPollTimer) {
      clearTimeout(workflowRunPollTimer);
      workflowRunPollTimer = null;
    }
  };

  const loadWorkflowRun = async (runID: string, silent = false) => {
    if (!runID) {
      workflowRunDetail.value = null;
      return;
    }
    if (!silent) workflowRunLoading.value = true;
    try {
      const { data } = await getWorkflowRunDetail(runID);
      workflowRunDetail.value = data;
    } catch (error) {
      if (!silent) {
        Message.error('加载工作流运行详情失败');
      }
    } finally {
      workflowRunLoading.value = false;
    }
  };

  const loadTestRunDetail = async (id: string, silent = false) => {
    if (!silent) detailLoading.value = true;
    try {
      const { data } = await getAdminWorkflowTestRunDetail(id);
      selectedRun.value = data;
      evaluateForm.evaluationStatus = data.evaluationStatus || 'passed';
      evaluateForm.reviewComment = data.evaluationComment || '';
      hydrateOCRDraft(data);
      if (data.workflowRunId) {
        await loadWorkflowRun(data.workflowRunId, silent);
      } else {
        workflowRunDetail.value = null;
        clearWorkflowRunPolling();
      }
    } catch (error) {
      if (!silent) Message.error('加载测试运行详情失败');
    } finally {
      detailLoading.value = false;
    }
  };

  const stopProgressListener = () => {
    if (unlistenProgress) {
      unlistenProgress();
      unlistenProgress = null;
    }
  };

  const startProgressListener = (runId: string) => {
    progressNodes.value = [];
    currentStep.value = 0;
    totalSteps.value = 0;
    currentNodeStartTimestamp.value = null;
    stopProgressListener();
    unlistenProgress = subscribeWorkflowTestProgress(
      runId,
      (event) => {
        if (event.type === 'node_start') {
          currentStep.value = event.stepNo;
          totalSteps.value = event.totalSteps;
          currentNodeStartTimestamp.value = Date.now();
          progressNodes.value.push(event);
        } else if (event.type === 'node_finish') {
          const idx = progressNodes.value.findIndex(
            (n) => n.stepNo === event.stepNo
          );
          if (idx >= 0) {
            progressNodes.value[idx] = event;
          } else {
            progressNodes.value.push(event);
          }
          currentStep.value = event.stepNo;
          // 若后续没有其他节点启动，则重置当前节点计时
          if (
            currentNodeStartTimestamp.value &&
            event.stepNo === currentStep.value
          ) {
            // 保留最后一次节点耗时用于 UI 展示，计时器仍持续推进
          }
        } else if (
          event.type === 'workflow_complete' ||
          event.type === 'workflow_error'
        ) {
          stopRunTicker();
          currentNodeStartTimestamp.value = null;
          if (selectedRun.value?.workflowRunId) {
            loadWorkflowRun(selectedRun.value.workflowRunId, true);
          }
          if (selectedRun.value?.id) {
            loadTestRunDetail(selectedRun.value.id, true);
          }
          loadRuns();
        }
      },
      () => {
        // SSE 关闭后兜底刷新
        if (selectedRun.value?.workflowRunId) {
          loadWorkflowRun(selectedRun.value.workflowRunId, true);
        }
        if (selectedRun.value?.id) {
          loadTestRunDetail(selectedRun.value.id, true);
        }
      }
    );
  };

  const selectRunDetail = async (id: string, showDrawer = false) => {
    if (showDrawer) {
      detailVisible.value = true;
    }
    await loadTestRunDetail(id);
    startProgressListener(id);
  };

  const openDetail = async (id: string) => {
    await selectRunDetail(id, true);
  };

  const startWorkflowAnalysis = async (id: string) => {
    workflowRunStarting.value = true;
    try {
      const { data } = await startAdminWorkflowTestRunExecution(id);
      await loadRuns();
      await loadTestRunDetail(id, true);
      if (data.workflowRunId) {
        await loadWorkflowRun(data.workflowRunId, true);
      }
      Message.success('已启动工作流分析，可在下方实时查看进度');
    } catch (error) {
      const describeAxiosError = (err: unknown): string => {
        if (err && typeof err === 'object' && 'response' in err) {
          const resp = (err as { response?: { data?: { message?: string } } })
            .response;
          if (resp?.data?.message) return resp.data.message;
        }
        if (err instanceof Error) return err.message;
        return String(err);
      };
      Message.error(`启动工作流分析失败：${describeAxiosError(error)}`);
    } finally {
      workflowRunStarting.value = false;
    }
  };

  // 把 axios / fetch 错误收敛成统一的简短文案，避免 toString 出一长串 stack
  const describeAxiosError = (error: unknown): string => {
    if (axios.isAxiosError(error) && error.response) {
      const msg = String(
        (error.response.data as { msg?: unknown } | undefined)?.msg || ''
      ).trim();
      if (msg) return msg;
      return `${error.response.status} ${error.response.statusText}`;
    }
    if (error instanceof Error) return error.message;
    return '未知错误';
  };

  const handleSubmitOCR = async () => {
    if (!selectedRun.value?.id) return;
    const rawBlocks = (selectedRun.value.rawBlocks || [])
      .map((item) => ({
        ...item,
        text: item.text?.trim() || '',
        asset_id: item.asset_id?.trim() || '',
      }))
      .filter((item) => item.text);
    const recognizedItems = recognizedItemDrafts.value
      .map((item) => ({
        ...item,
        domain_code: item.domain_code?.trim() || '',
        metric_code: item.metric_code?.trim() || '',
        metric_title: item.metric_title?.trim() || '',
        value: item.value?.trim() || '',
        unit: item.unit?.trim() || '',
        source_type: item.source_type?.trim() || 'ocr_local',
        source_asset_id: item.source_asset_id?.trim() || '',
        raw_block_ids: (item.raw_block_ids || []).filter(Boolean),
      }))
      .filter((item) => item.metric_code && item.metric_title && item.biz_date);
    if (!rawBlocks.length && !recognizedItems.length) {
      Message.warning('当前没有可提交的解析原始块或结构化候选项');
      return;
    }
    const payload = {
      engine: {
        engine_type: ocrEngineForm.engine_type || 'manual_mock',
        engine_version: ocrEngineForm.engine_version || undefined,
        language: ocrEngineForm.language || undefined,
      },
      raw_blocks: rawBlocks,
      recognized_items: recognizedItems,
    };
    submittingOCR.value = true;
    try {
      await submitAdminWorkflowTestOCRResult(selectedRun.value.id, payload);
      Message.success('解析结果已提交');
      await Promise.all([loadRuns(), openDetail(selectedRun.value.id)]);
    } catch (error) {
      Message.error(`提交解析结果失败：${describeAxiosError(error)}`);
    } finally {
      submittingOCR.value = false;
    }
  };

  // 解析状态展示辅助
  const getParseStatusLabel = (status: ParseStatus): string => {
    switch (status) {
      case 'parsing':
        return '解析中';
      case 'success':
        return '解析成功';
      case 'failure':
        return '解析失败';
      case 'unsupported':
        return '暂不支持前端解析';
      default:
        return '待解析';
    }
  };
  const getParseStatusColor = (status: ParseStatus): string => {
    switch (status) {
      case 'parsing':
        return 'blue';
      case 'success':
        return 'green';
      case 'failure':
        return 'red';
      case 'unsupported':
        return 'orange';
      default:
        return 'gray';
    }
  };

  const buildOCRBlocksFromLines = (
    lines: string[],
    paragraphIndex = 0
  ): ParsedPreviewOCRBlock[] =>
    lines.map((text, index) => ({
      text,
      confidence: 1.0,
      bbox: { x: 0, y: index * 24, width: 800, height: 24 },
      line_index: index,
      paragraph_index: paragraphIndex,
    }));

  const buildOCRBlocksFromExcelRows = (
    rows: Awaited<ReturnType<typeof parseExcelFile>>
  ): ParsedPreviewOCRBlock[] =>
    excelRowsToRawBlocks(rows, '').map((block) => ({
      text: block.text,
      confidence: block.confidence,
      bbox: { x: 0, y: block.lineIndex * 24, width: 800, height: 24 },
      line_index: block.lineIndex,
      paragraph_index: block.paragraphIndex,
    }));

  // 把一个待上传文件解析成一份结构化预览，缓存在 parseResults[uid] 里：
  //   - 预览组件直接展示格式化 JSON；
  //   - 提交阶段则复用同步生成好的细粒度解析原始块。
  const parsePendingFileForPreview = async (item: FileItem) => {
    const { uid: rawUid, file } = item;
    const uid = rawUid || '';
    if (!file) return;
    const ext = getExtFromName(file.name);

    parseResults.value = {
      ...parseResults.value,
      [uid]: {
        uid,
        fileName: file.name,
        fileExt: ext,
        status: 'parsing',
        rowCount: 0,
        sheetCount: 0,
        jsonCharCount: 0,
      },
    };

    try {
      let jsonText: string | undefined;
      let rowCount = 0;
      let sheetCount = 0;
      let ocrBlocks: ParsedPreviewOCRBlock[] = [];

      if (isExcelLikeExt(ext)) {
        const rows = await parseExcelFile(file, WORKFLOW_EXCEL_PARSE_OPTIONS);
        const sheetMap = new Map<string, string[][]>();
        rows.forEach((row) => {
          const list = sheetMap.get(row.sheetName) || [];
          list.push(row.text.split('\t'));
          sheetMap.set(row.sheetName, list);
        });
        const payload = {
          type: 'excel',
          file_name: file.name,
          file_ext: ext,
          sheet_count: sheetMap.size,
          row_count: rows.length,
          sheets: Array.from(sheetMap.entries()).map(([name, sheetRows]) => ({
            name,
            row_count: sheetRows.length,
            rows: sheetRows,
          })),
        };
        jsonText = JSON.stringify(payload, null, 2);
        rowCount = rows.length;
        sheetCount = sheetMap.size;
        ocrBlocks = buildOCRBlocksFromExcelRows(rows);
      } else if (isTextLikeExt(ext)) {
        const content = await file.text();
        const lines = content
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter((line) => line.length > 0);
        const payload = {
          type: 'text',
          file_name: file.name,
          file_ext: ext,
          line_count: lines.length,
          content: lines.join('\n'),
          lines,
        };
        jsonText = JSON.stringify(payload, null, 2);
        rowCount = lines.length;
        sheetCount = 1;
        ocrBlocks = buildOCRBlocksFromLines(lines);
      } else {
        const needsOCR = isOCRRequiredAsset({
          mimeType: file.type,
          fileName: file.name,
        });
        parseResults.value = {
          ...parseResults.value,
          [uid]: {
            uid,
            fileName: file.name,
            fileExt: ext,
            status: 'unsupported',
            rowCount: 0,
            sheetCount: 0,
            jsonCharCount: 0,
            errorMessage: needsOCR
              ? '图片 / PDF 需要 OCR 解析；当前构建未接入自动 OCR 时，可先手动录入解析结果。'
              : '该文件暂不支持前端结构化解析，可先手动录入解析结果。',
          },
        };
        return;
      }

      parseResults.value = {
        ...parseResults.value,
        [uid]: {
          uid,
          fileName: file.name,
          fileExt: ext,
          status: 'success',
          rowCount,
          sheetCount,
          jsonCharCount: jsonText?.length || 0,
          jsonText,
          ocrBlocks,
        },
      };
    } catch (error) {
      parseResults.value = {
        ...parseResults.value,
        [uid]: {
          uid,
          fileName: file.name,
          fileExt: ext,
          status: 'failure',
          rowCount: 0,
          sheetCount: 0,
          jsonCharCount: 0,
          errorMessage: error instanceof Error ? error.message : '未知解析错误',
        },
      };
    }
  };

  // 把一个已下载回来的二进制文件（Excel / 文本）整合成：
  // 1) 预览用 JSON 文本；
  // 2) 提交 /ocr-result 用的细粒度解析原始块。
  const buildPreviewPayloadFromBuffer = async (
    fileName: string,
    mimeType: string,
    buffer: ArrayBuffer
  ): Promise<{
    jsonText: string;
    rowCount: number;
    sheetCount: number;
    ocrBlocks: ParsedPreviewOCRBlock[];
  }> => {
    const ext = getExtFromName(fileName);
    if (isExcelLikeExt(ext)) {
      const file = new File([buffer], fileName, { type: mimeType });
      const rows = await parseExcelFile(file, WORKFLOW_EXCEL_PARSE_OPTIONS);
      const sheetMap = new Map<string, string[][]>();
      rows.forEach((row) => {
        const list = sheetMap.get(row.sheetName) || [];
        list.push(row.text.split('\t'));
        sheetMap.set(row.sheetName, list);
      });
      const payload = {
        type: 'excel',
        file_name: fileName,
        file_ext: ext,
        sheet_count: sheetMap.size,
        row_count: rows.length,
        sheets: Array.from(sheetMap.entries()).map(([name, sheetRows]) => ({
          name,
          row_count: sheetRows.length,
          rows: sheetRows,
        })),
      };
      return {
        jsonText: JSON.stringify(payload, null, 2),
        rowCount: rows.length,
        sheetCount: sheetMap.size,
        ocrBlocks: buildOCRBlocksFromExcelRows(rows),
      };
    }
    // 文本类
    const content = new TextDecoder('utf-8').decode(buffer);
    const lines = content
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line.length > 0);
    const payload = {
      type: 'text',
      file_name: fileName,
      file_ext: ext,
      line_count: lines.length,
      content: lines.join('\n'),
      lines,
    };
    return {
      jsonText: JSON.stringify(payload, null, 2),
      rowCount: lines.length,
      sheetCount: 1,
      ocrBlocks: buildOCRBlocksFromLines(lines),
    };
  };

  // 已选文件变更：把每个待上传项的 File 引用保存下来，并立即触发前端解析（SheetJS / 文本读取）。
  // 解析结果落到 parseResults[uid]，模板里的「解析预览」卡片直接订阅它。
  const handleAssetListChange = (fileList: FileItem[]) => {
    pendingAssets.value = fileList || [];
    syncCreateFormParseModeFromPendingAssets();
    const list = fileList || [];
    Promise.all(
      list.map(async (item) => {
        const { uid } = item;
        if (!uid || !item.file) return;
        if (parseResults.value[uid]) return; // 已解析过（重选同一文件会重建 uid，这里主要防重复触发）
        await parsePendingFileForPreview(item);
      })
    ).catch(() => {
      // 单文件失败已在 parsePendingFileForPreview 内 toast，此处不再重复
    });
  };
  const handleAssetListRemove = (fileItem: FileItem) => {
    pendingAssets.value = pendingAssets.value.filter(
      (item) => item.uid !== fileItem.uid
    );
    if (fileItem.uid && parseResults.value[fileItem.uid]) {
      const next = { ...parseResults.value };
      delete next[fileItem.uid];
      parseResults.value = next;
    }
    syncCreateFormParseModeFromPendingAssets();
  };

  // 仅取当前仍处于待上传列表中的预览项，避免已删除文件的预览残留在 UI 上
  const visibleParseResults = computed(() => {
    const uids = new Set(
      pendingAssets.value.map((item) => item.uid || '').filter(Boolean)
    );
    return Object.values(parseResults.value)
      .filter((p) => uids.has(p.uid))
      .sort((a, b) => a.fileName.localeCompare(b.fileName));
  });

  // 把后端返回的相对 downloadUrl（/api/admin/files/{id}/download）解析成绝对 URL。
  // 原生 fetch 不会自动套 axios 的 baseURL，必须手动拼上 VITE_API_BASE_URL；
  // 否则浏览器会按页面 origin（localhost:5180）去解析，命中 Vite dev server 的 404。
  const resolveAbsoluteDownloadURL = (rawURL: string): string => {
    if (!rawURL) return rawURL;
    if (/^https?:\/\//i.test(rawURL)) return rawURL;
    const base = (axios.defaults.baseURL || '').replace(/\/$/, '');
    if (!base) return rawURL;
    return `${base}${rawURL.startsWith('/') ? rawURL : `/${rawURL}`}`;
  };

  // 把一个 URL（一般指向 /api/admin/files/{id}/download）读取为 ArrayBuffer。
  // 注意：后端走 Bearer token 鉴权（withAdminMethodPermissions），
  // 必须显式带上 Authorization 头；原生 fetch 不会自动注入 axios 拦截器加的 token。
  const fetchAsArrayBuffer = async (url: string): Promise<ArrayBuffer> => {
    const absoluteURL = resolveAbsoluteDownloadURL(url);
    const headers: Record<string, string> = { Accept: '*/*' };
    const token = getToken();
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }
    const response = await fetch(absoluteURL, {
      credentials: 'include',
      headers,
    });
    if (!response.ok) {
      throw new Error(
        `下载文件失败：${response.status} ${response.statusText} (${absoluteURL})`
      );
    }
    return response.arrayBuffer();
  };

  // 通过 axios 取 blob。axios 默认会带 baseURL + Authorization，
  // 所以「预览/下载」按钮直接走这条路，不用管相对 URL、也不用手动塞 Bearer。
  const fetchAssetBlob = async (
    url: string
  ): Promise<{ blob: Blob; mimeType: string }> => {
    const absoluteURL = resolveAbsoluteDownloadURL(url);
    const token = getToken();
    const resp = await axios.get<Blob>(absoluteURL, {
      responseType: 'blob',
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    });
    const mimeType = resp.headers['content-type'] || 'application/octet-stream';
    return { blob: resp.data, mimeType };
  };

  // 触发浏览器下载：axios → blob → 临时 URL → 模拟 a[download]
  const handleDownloadAsset = async (asset: AdminWorkflowTestAssetItem) => {
    if (!asset.downloadUrl) {
      Message.warning('该文件暂未提供下载链接');
      return;
    }
    try {
      const { blob, mimeType } = await fetchAssetBlob(asset.downloadUrl);
      const knownMime = blob.type && blob.type !== 'application/octet-stream';
      const fileBlob = knownMime ? blob : new Blob([blob], { type: mimeType });
      const objectURL = URL.createObjectURL(fileBlob);
      const a = document.createElement('a');
      a.href = objectURL;
      a.download = asset.originalFileName || 'download';
      a.style.display = 'none';
      document.body.appendChild(a);
      a.click();
      a.remove();
      // 给浏览器一点时间把流拉到下载队列，再回收 URL
      setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
    } catch (error) {
      Message.error(`下载失败：${describeAxiosError(error)}`);
    }
  };

  // 预览：axios → blob → 在新 tab 里打开（objectURL 是浏览器内 blob URL，跨源 OK）
  const handlePreviewAsset = async (asset: AdminWorkflowTestAssetItem) => {
    if (!asset.previewUrl) {
      Message.warning('该文件暂未提供预览链接');
      return;
    }
    try {
      const { blob, mimeType } = await fetchAssetBlob(asset.previewUrl);
      const knownMime = blob.type && blob.type !== 'application/octet-stream';
      const fileBlob = knownMime ? blob : new Blob([blob], { type: mimeType });
      const objectURL = URL.createObjectURL(fileBlob);
      const w = window.open(objectURL, '_blank');
      // 浏览器拦截弹窗 / objectURL 失效时降级为下载
      if (!w) {
        const a = document.createElement('a');
        a.href = objectURL;
        a.download = asset.originalFileName || 'preview';
        a.style.display = 'none';
        document.body.appendChild(a);
        a.click();
        a.remove();
      }
      // objectURL 在新窗口里引用，过 60s 后回收足够窗口里把内容渲染完
      setTimeout(() => URL.revokeObjectURL(objectURL), 60_000);
    } catch (error) {
      Message.error(`预览失败：${describeAxiosError(error)}`);
    }
  };

  // Excel / 文本 主流程：
  // 1) pending：复用预览缓存里的细粒度解析原始块；
  // 2) 已有资产：通过 downloadUrl 拉回后重新切成原始块；
  // 3) 调 /ocr-result，状态推进到 ocr_completed。
  const runExcelClientPath = async (params: {
    excelPending: ParsedPreview[];
    textPending: ParsedPreview[];
    excelExisting: AdminWorkflowTestAssetItem[];
    textExisting: AdminWorkflowTestAssetItem[];
    nonTextExisting: AdminWorkflowTestAssetItem[];
  }) => {
    if (!selectedRun.value?.id) return;
    analyzing.value = true;
    try {
      // 1) 上传 pending：保证后端有原始文件 + 拿到真实 asset_id
      const allPending: Array<{ preview: ParsedPreview; file: File }> = [];
      params.excelPending.forEach((preview) => {
        const item = pendingAssets.value.find((it) => it.uid === preview.uid);
        if (item?.file) allPending.push({ preview, file: item.file });
      });
      params.textPending.forEach((preview) => {
        const item = pendingAssets.value.find((it) => it.uid === preview.uid);
        if (item?.file) allPending.push({ preview, file: item.file });
      });

      let uploadedAssets: AdminWorkflowTestAssetItem[] = [];
      if (allPending.length > 0) {
        const formData = new FormData();
        allPending.forEach(({ file }) => formData.append('file', file));
        const { data } = await uploadAdminWorkflowTestAsset(
          selectedRun.value.id,
          formData
        );
        uploadedAssets = data.items;
      }
      const uploadedByName = new Map<string, AdminWorkflowTestAssetItem>();
      uploadedAssets.forEach((a) => {
        if (a.originalFileName) uploadedByName.set(a.originalFileName, a);
      });

      // 2) 每个文件 = 一组解析原始块
      interface PreparedOCRPayload {
        assetId: string;
        fileName: string;
        blocks: ParsedPreviewOCRBlock[];
        rowCount: number;
      }
      const prepared: PreparedOCRPayload[] = [];

      // 2a) pending：直接复用预览里整合好的解析原始块
      allPending.forEach(({ preview }) => {
        const asset = uploadedByName.get(preview.fileName);
        if (!asset || !preview.ocrBlocks?.length) return;
        prepared.push({
          assetId: asset.id,
          fileName: preview.fileName,
          blocks: preview.ocrBlocks,
          rowCount: preview.rowCount,
        });
      });

      // 2b) existing：拉回后用统一逻辑重新切分解析原始块
      const existingAssets = [...params.excelExisting, ...params.textExisting];
      const existingPrepared = await Promise.all(
        existingAssets.map(async (asset) => {
          if (!asset.downloadUrl) return null;
          try {
            const buffer = await fetchAsArrayBuffer(asset.downloadUrl);
            const fileName = asset.originalFileName || asset.fileExt || 'file';
            const { rowCount, ocrBlocks } = await buildPreviewPayloadFromBuffer(
              fileName,
              asset.mimeType || 'application/octet-stream',
              buffer
            );
            return {
              assetId: asset.id,
              fileName,
              blocks: ocrBlocks,
              rowCount,
            } satisfies PreparedOCRPayload;
          } catch (error) {
            // 拉回失败时给一个最小错误块占位，不阻塞其他文件提交
            const reason = error instanceof Error ? error.message : '未知错误';
            return {
              assetId: asset.id,
              fileName: asset.originalFileName || 'unknown',
              blocks: buildOCRBlocksFromLines([
                `[文件读取失败] ${
                  asset.originalFileName || 'unknown'
                }: ${reason}`,
              ]),
              rowCount: 0,
            } satisfies PreparedOCRPayload;
          }
        })
      );
      existingPrepared.forEach((entry) => {
        if (entry) prepared.push(entry);
      });

      if (prepared.length === 0) {
        Message.warning('解析后没有可写入的原始块');
        return;
      }

      const rawBlocks = prepared.flatMap((entry) =>
        entry.blocks.map((block) => ({
          block_id: '',
          text: block.text,
          confidence: block.confidence,
          bbox: block.bbox,
          line_index: block.line_index,
          paragraph_index: block.paragraph_index,
          asset_id: entry.assetId,
          metadata: {
            fileName: entry.fileName,
            rowIndex: block.line_index,
          },
        }))
      );
      if (rawBlocks.length === 0) {
        Message.warning('解析后没有可提交的原始块');
        return;
      }

      // 3) 把文件拆成多条解析原始块后提交，兼容旧服务端 / 旧库的 TEXT 容量上限。
      const ocrResp = await submitAdminWorkflowTestOCRResult(
        selectedRun.value.id,
        {
          engine: {
            engine_type: 'client_json',
            engine_version: '1.0',
            language: ocrEngineForm.language || 'zh-CN',
          },
          raw_blocks: rawBlocks,
          recognized_items: [],
        }
      );
      Message.success(
        `已提交 ${prepared.length} 份文件的解析原始块（合计 ${
          ocrResp.data.rawBlockCount
        } 条，${prepared
          .map((p) => `${p.fileName}: ${p.rowCount} 行`)
          .join('；')}）`
      );
      const currentRunID = selectedRun.value.id;
      pendingAssets.value = [];
      // 清空预览缓存
      parseResults.value = {};
      await selectRunDetail(currentRunID, detailVisible.value);
      await startWorkflowAnalysis(currentRunID);
    } catch (error) {
      // 错误提示由 axios 拦截器统一展示
      // 但原生 fetch（拉回 Excel）的失败不会经过 axios，这里补一道 toast
      if (error instanceof Error && error.message.startsWith('下载文件失败')) {
        Message.error(`前端解析 Excel 失败：${error.message}`);
      } else {
        Message.error(`提交结构化 JSON 失败：${describeAxiosError(error)}`);
      }
    } finally {
      analyzing.value = false;
    }
  };

  // 图片 / PDF OCR 主流程：上传资料后交给后端 OCR 引擎。
  // 当前 Go 后端尚未接入真实 OCR sidecar，接口会返回明确错误；这里负责把路由分发做正确。
  const runOCRPath = async (params: {
    ocrPending: FileItem[];
    ocrExisting: AdminWorkflowTestAssetItem[];
  }) => {
    if (!selectedRun.value?.id) return;
    analyzing.value = true;
    try {
      let uploadedCount = 0;
      const pendingFiles = params.ocrPending
        .map((item) => item.file)
        .filter((file): file is File => Boolean(file));
      if (pendingFiles.length > 0) {
        const formData = new FormData();
        pendingFiles.forEach((file) => formData.append('file', file));
        const { data } = await uploadAdminWorkflowTestAsset(
          selectedRun.value.id,
          formData
        );
        uploadedCount = data.fileCount;
      }
      const selectedEngine = (
        ocrEngineForm.engine_type ||
        selectedRun.value.ocrEngineType ||
        ''
      ).toLowerCase();
      const engineType = OCR_ENGINE_TYPES.includes(selectedEngine)
        ? selectedEngine
        : 'tesseract_js';
      const { data } = await analyzeAdminWorkflowTestRun(selectedRun.value.id, {
        engineType,
        language: ocrEngineForm.language,
      });
      Message.success(
        `OCR 已生成 ${data.rawBlockCount} 个原始块，处理 ${
          data.processedAssetCount
        } 个文件${uploadedCount ? `（含新上传 ${uploadedCount} 个）` : ''}`
      );
      const currentRunID = selectedRun.value.id;
      pendingAssets.value = [];
      parseResults.value = {};
      await selectRunDetail(currentRunID, detailVisible.value);
      await startWorkflowAnalysis(currentRunID);
    } catch (error) {
      Message.error(`OCR 解析失败：${describeAxiosError(error)}`);
    } finally {
      analyzing.value = false;
    }
  };

  // 仅文本类的快速通道：上传 pending 后让后端 passthrough 解析（保持旧行为）
  const runPassthroughPath = async (params: {
    textPending: ParsedPreview[];
    textExisting: AdminWorkflowTestAssetItem[];
  }) => {
    if (!selectedRun.value?.id) return;
    analyzing.value = true;
    try {
      let uploadedCount = 0;
      const pendingFiles = params.textPending
        .map((p) => pendingAssets.value.find((it) => it.uid === p.uid)?.file)
        .filter((f): f is File => Boolean(f));
      if (pendingFiles.length > 0) {
        const formData = new FormData();
        pendingFiles.forEach((file) => formData.append('file', file));
        const { data } = await uploadAdminWorkflowTestAsset(
          selectedRun.value.id,
          formData
        );
        uploadedCount = data.fileCount;
      }
      const selectedEngine = (
        ocrEngineForm.engine_type ||
        selectedRun.value.ocrEngineType ||
        ''
      ).toLowerCase();
      const engineType = TEXT_PARSE_ENGINE_TYPES.includes(selectedEngine)
        ? selectedEngine
        : 'passthrough';
      const { data } = await analyzeAdminWorkflowTestRun(selectedRun.value.id, {
        engineType,
        language: ocrEngineForm.language,
      });
      const skippedNote =
        data.skippedAssetCount > 0
          ? `，跳过 ${data.skippedAssetCount} 个非文本类文件`
          : '';
      Message.success(
        `已生成 ${data.rawBlockCount} 个解析原始块，处理 ${
          data.processedAssetCount
        } 个文件${skippedNote}${
          uploadedCount ? `（含新上传 ${uploadedCount} 个）` : ''
        }`
      );
      const currentRunID = selectedRun.value.id;
      pendingAssets.value = [];
      parseResults.value = {};
      await selectRunDetail(currentRunID, detailVisible.value);
      await startWorkflowAnalysis(currentRunID);
    } catch (error) {
      // 错误提示由 axios 拦截器统一展示
    } finally {
      analyzing.value = false;
    }
  };

  // 执行分析：根据已选 / 已绑定资料的分布选择最快路径
  // 1) 含可前端解析的 Excel / 文本 pending → 复用「解析预览」缓存的 jsonText，按 /ocr-result 写回；
  // 2) 已有 Excel / 文本资产 → 拉回再整合一并提交；
  // 3) 全部是图片 / PDF → 进入 OCR 提示；其他不可解析格式提示手动提交解析结果。
  const handleAnalyzeTestRun = async () => {
    if (!selectedRun.value?.id) {
      Message.warning('请先选择测试运行');
      return;
    }

    // 收集前端 pending 中已成功解析的预览（按 Excel / 文本分流）
    const excelPending: ParsedPreview[] = [];
    const textPending: ParsedPreview[] = [];
    const ocrPending: FileItem[] = [];
    pendingAssets.value.forEach((item) => {
      if (
        item.file &&
        isOCRRequiredAsset({
          mimeType: item.file.type,
          fileName: item.file.name,
        })
      ) {
        ocrPending.push(item);
      }
      const preview = parseResults.value[item.uid || ''];
      if (!preview || preview.status !== 'success') return;
      const ext = preview.fileExt;
      if (isExcelLikeExt(ext)) excelPending.push(preview);
      else if (isTextLikeExt(ext)) textPending.push(preview);
    });

    // 已经上传的资料
    const existingAssets = selectedRun.value.assets || [];
    const excelExisting = existingAssets.filter((a) =>
      isExcelLikeExt(a.fileExt)
    );
    const textExisting = existingAssets.filter(
      (a) => isTextLikeExt(a.fileExt) && !isExcelLikeExt(a.fileExt)
    );
    const ocrExisting = existingAssets.filter((a) =>
      isOCRRequiredAsset({
        fileExt: a.fileExt,
        mimeType: a.mimeType,
        fileName: a.originalFileName,
      })
    );
    const nonExcelNonTextExisting = existingAssets.filter(
      (a) => !isExcelLikeExt(a.fileExt) && !isTextLikeExt(a.fileExt)
    );
    const unsupportedExisting = nonExcelNonTextExisting.filter(
      (a) =>
        !isOCRRequiredAsset({
          fileExt: a.fileExt,
          mimeType: a.mimeType,
          fileName: a.originalFileName,
        })
    );

    // 1) 含 Excel → 走 client_json 路径
    if (excelPending.length > 0 || excelExisting.length > 0) {
      if (ocrPending.length > 0 || ocrExisting.length > 0) {
        Message.warning(
          '本次会先提交 Excel / 文本解析结果；图片 / PDF 需要 OCR，当前构建未接入自动 OCR 时暂不纳入本次工作流输入。'
        );
      }
      await runExcelClientPath({
        excelPending,
        textPending,
        excelExisting,
        textExisting,
        nonTextExisting: nonExcelNonTextExisting,
      });
      return;
    }

    // 2) 仅文本类 → 走后端 passthrough
    if (
      (textPending.length > 0 || textExisting.length > 0) &&
      unsupportedExisting.length === 0
    ) {
      if (ocrPending.length > 0 || ocrExisting.length > 0) {
        Message.warning(
          '本次会先提交文本解析结果；图片 / PDF 需要 OCR，当前构建未接入自动 OCR 时暂不纳入本次工作流输入。'
        );
      }
      await runPassthroughPath({
        textPending,
        textExisting,
      });
      return;
    }

    // 3) 纯图片 / PDF → 进入 OCR 通道
    if (
      excelPending.length === 0 &&
      excelExisting.length === 0 &&
      textPending.length === 0 &&
      textExisting.length === 0 &&
      (ocrPending.length > 0 || ocrExisting.length > 0) &&
      unsupportedExisting.length === 0
    ) {
      await runOCRPath({ ocrPending, ocrExisting });
      return;
    }

    // 4) 既没 Excel / 文本，也不是可 OCR 的图片 / PDF
    if (
      excelPending.length === 0 &&
      excelExisting.length === 0 &&
      textPending.length === 0 &&
      textExisting.length === 0
    ) {
      const unsupportedPending = visibleParseResults.value.filter(
        (p) => p.status === 'unsupported' || p.status === 'failure'
      );
      const sampleParts: string[] = [];
      unsupportedPending
        .slice(0, 3)
        .forEach((p) => sampleParts.push(p.fileName));
      unsupportedExisting
        .slice(0, 3)
        .forEach((a) =>
          sampleParts.push(a.originalFileName || a.fileExt || '?')
        );
      const note = hasOCRMaterials.value
        ? '图片 / PDF 需要 OCR 解析；当前构建未接入自动 OCR 时，请先手动提交解析结果。'
        : '当前资料前端无法自动解析，请手动提交解析结果。';
      Message.warning(
        `当前 ${
          unsupportedPending.length + unsupportedExisting.length
        } 个资料（${sampleParts.join('、')}）${note}`
      );
    }
  };

  const handleStartTest = async () => {
    if (!createForm.workflowVersionId) {
      Message.warning('请先选择工作流版本');
      return;
    }
    if (!pendingAssets.value.length) {
      Message.warning('请先上传测试文件');
      return;
    }
    testStarting.value = true;
    progressNodes.value = [];
    currentNodeStartTimestamp.value = null;
    startRunTicker();
    try {
      // 设置默认测试名称
      if (!createForm.runTitle) {
        createForm.runTitle = `测试_${new Date().toLocaleString('zh-CN')}`;
      }
      syncCreateFormParseModeFromPendingAssets();
      // 1. 创建测试运行
      const { data: run } = await createAdminWorkflowTestRun(createForm);
      await loadRuns();
      // 2. 设置 selectedRun，并在本页面展示实时节点与结果
      await selectRunDetail(run.id, false);
      // 3. 上传 + 解析/OCR + 执行（复用现有 handleAnalyzeTestRun 逻辑）
      await handleAnalyzeTestRun();
    } catch (error) {
      Message.error(`测试启动失败：${describeAxiosError(error)}`);
      stopRunTicker();
      currentNodeStartTimestamp.value = null;
    } finally {
      testStarting.value = false;
    }
  };

  const handleDownloadExcel = () => {
    const rows = resultRows.value;
    const orderedColumns = resultColumns.value
      .map((item) => {
        const dataIndex = String(item.dataIndex || item.title || '');
        const title = String(item.title || item.dataIndex || '');
        return { dataIndex, title };
      })
      .filter((item) => item.dataIndex && item.title);
    const exportRows = rows.map((row) => {
      const next: Record<string, unknown> = {};
      orderedColumns.forEach((column) => {
        next[column.title] = row[column.dataIndex];
      });
      return next;
    });
    const ws = rows.length
      ? XLSX.utils.json_to_sheet(exportRows, {
          header: orderedColumns.map((column) => column.title),
        })
      : XLSX.utils.aoa_to_sheet([['工作流结果'], [workflowOutputText.value]]);
    const wb = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(wb, ws, '工作流结果');
    const fileName = `workflow_test_${selectedRun.value?.id || 'result'}.xlsx`;
    XLSX.writeFile(wb, fileName);
  };

  const handleEvaluate = async () => {
    if (!selectedRun.value?.id) return;
    evaluating.value = true;
    try {
      await evaluateAdminWorkflowTestRun(selectedRun.value.id, evaluateForm);
      Message.success('评估结果已保存');
      await Promise.all([loadRuns(), openDetail(selectedRun.value.id)]);
    } catch (error) {
      Message.error('保存评估失败');
    } finally {
      evaluating.value = false;
    }
  };

  const handleHeroAction = async (action: string) => {
    if (action === '刷新') {
      await loadPage();
    }
  };

  watch(
    () => detailVisible.value,
    (visible) => {
      if (!visible) {
        clearWorkflowRunPolling();
      }
    }
  );

  onMounted(async () => {
    await loadPage();
  });

  onBeforeUnmount(() => {
    clearWorkflowRunPolling();
    stopProgressListener();
  });
</script>

<style scoped>
  .workflow-test-page {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .section-gap {
    margin-top: 16px;
  }

  .section-gap-sm {
    margin-bottom: 12px;
  }

  .engine-hint {
    margin: 8px 0 0;
    padding: 8px 12px;
    background: var(--color-fill-2);
    border-left: 3px solid var(--color-primary-light-3);
    font-size: 12px;
    color: var(--color-text-3);
    border-radius: 4px;
  }

  .hint-text {
    font-size: 12px;
    color: var(--color-text-3);
  }

  .table-title {
    font-weight: 600;
    color: var(--color-text-1);
  }

  .table-subtitle {
    margin-top: 4px;
    font-size: 12px;
    color: var(--color-text-3);
  }

  .detail-summary {
    margin-top: 12px;
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .drawer-state {
    min-height: 120px;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .json-block {
    margin: 0;
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-2);
    border: 1px solid var(--color-border-2);
    white-space: pre-wrap;
    word-break: break-word;
    max-height: 360px;
    overflow: auto;
    font-size: 12px;
    line-height: 1.6;
    color: var(--color-text-1);
  }

  .history-item {
    border: 1px solid var(--color-border-2);
    border-radius: 10px;
    padding: 12px;
  }

  .editor-toolbar {
    margin-bottom: 16px;
  }

  .editor-section {
    margin-top: 16px;
  }

  .editor-section-title {
    margin-bottom: 12px;
    font-weight: 600;
    color: var(--color-text-1);
  }

  .editor-list {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .editor-card {
    border: 1px solid var(--color-border-2);
    border-radius: 10px;
    padding: 12px;
    background: var(--color-fill-1);
  }

  .record-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .record-title {
    font-weight: 600;
    color: var(--color-text-1);
  }

  .record-body {
    margin-top: 8px;
    color: var(--color-text-2);
  }

  .record-meta {
    margin-top: 6px;
    font-size: 12px;
    color: var(--color-text-3);
  }

  .parse-preview-section {
    margin-top: 16px;
    border: 1px dashed var(--color-border-2);
    border-radius: 10px;
    padding: 12px 16px;
    background: var(--color-fill-1);
  }

  .parse-preview-summary {
    margin-left: 12px;
    font-weight: normal;
    font-size: 12px;
    color: var(--color-text-3);
  }

  .parse-preview-header {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .parse-preview-name {
    font-weight: 600;
    color: var(--color-text-1);
  }

  .parse-preview-meta {
    font-size: 12px;
    color: var(--color-text-3);
  }

  .parse-preview-error {
    color: var(--color-danger-6);
    background: var(--color-danger-light-1);
    border-radius: 6px;
    padding: 8px 12px;
  }

  .parse-preview-loading {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--color-text-3);
    padding: 8px 0;
  }

  .parse-preview-json-wrap {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .parse-preview-json-meta {
    margin: 0 !important;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .parse-preview-json {
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, Courier,
      monospace;
    font-size: 12px;
    line-height: 1.55;
    color: var(--color-text-1);
    background: var(--color-fill-2);
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    padding: 12px 14px;
    max-height: 480px;
    overflow: auto;
    white-space: pre;
    margin: 0;
  }

  .inline-run-card :deep(.arco-card-body) {
    padding-top: 16px;
  }

  .inline-run-layout {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }

  .inline-run-panel {
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    padding: 14px 16px;
    background: var(--color-fill-1);
    min-width: 0;
  }

  .inline-run-result {
    overflow: hidden;
  }

  .inline-panel-title {
    margin-bottom: 12px;
    font-size: 14px;
    font-weight: 600;
    color: var(--color-text-1);
  }

  @media (min-width: 1200px) {
    .inline-run-layout {
      grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
    }

    .inline-run-result {
      grid-column: 1 / -1;
    }
  }

  .progress-header {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 16px;
  }

  .progress-header :deep(.arco-progress) {
    flex: 1;
  }

  .progress-step-label {
    font-size: 13px;
    color: var(--color-text-2);
    white-space: nowrap;
  }

  .result-text-block {
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-2);
    border: 1px solid var(--color-border-2);
    white-space: pre-wrap;
    word-break: break-word;
    max-height: 360px;
    overflow: auto;
    font-size: 13px;
    line-height: 1.6;
    color: var(--color-text-1);
  }

  .error-text {
    color: var(--color-danger-6);
    font-size: 12px;
    margin-top: 4px;
  }

  /* ==================== AI 处理流程：阶段提示 / 计时 / 等待 ==================== */
  .run-stage-banner {
    display: flex;
    gap: 16px;
    align-items: flex-start;
    padding: 16px 18px;
    border-radius: 10px;
    border: 1px solid rgba(22, 93, 255, 0.18);
    background: linear-gradient(
      135deg,
      rgba(22, 93, 255, 0.08) 0%,
      rgba(0, 184, 212, 0.05) 100%
    );
    margin-bottom: 16px;
    position: relative;
    overflow: hidden;
  }

  .run-stage-banner::before {
    content: '';
    position: absolute;
    inset: 0;
    background: linear-gradient(
      90deg,
      transparent,
      rgba(22, 93, 255, 0.06),
      transparent
    );
    transform: translateX(-100%);
    animation: run-stage-shimmer 2.4s linear infinite;
    pointer-events: none;
  }

  @keyframes run-stage-shimmer {
    to {
      transform: translateX(100%);
    }
  }

  .run-stage-banner--processing {
    animation: run-stage-pulse 2.4s ease-in-out infinite;
  }

  @keyframes run-stage-pulse {
    0%,
    100% {
      box-shadow: 0 0 0 0 rgba(22, 93, 255, 0.18);
    }
    50% {
      box-shadow: 0 0 0 6px rgba(22, 93, 255, 0);
    }
  }

  .run-stage-banner--done {
    border-color: rgba(0, 180, 42, 0.25);
    background: linear-gradient(
      135deg,
      rgba(0, 180, 42, 0.08) 0%,
      rgba(0, 180, 42, 0.02) 100%
    );
  }
  .run-stage-banner--done::before {
    display: none;
  }

  .run-stage-banner--error {
    border-color: rgba(245, 63, 63, 0.25);
    background: linear-gradient(
      135deg,
      rgba(245, 63, 63, 0.08) 0%,
      rgba(245, 63, 63, 0.02) 100%
    );
  }
  .run-stage-banner--error::before {
    display: none;
  }

  .run-stage-spinner {
    flex-shrink: 0;
    padding-top: 2px;
  }

  .run-stage-status-icon {
    flex-shrink: 0;
    font-size: 24px;
    line-height: 1;
    padding-top: 2px;
    color: rgb(var(--success-6));
  }

  .run-stage-banner--error .run-stage-status-icon {
    color: rgb(var(--danger-6));
  }

  .run-stage-info {
    flex: 1;
    min-width: 0;
  }

  .run-stage-title {
    font-size: 16px;
    font-weight: 600;
    color: var(--color-text-1);
    margin-bottom: 6px;
    line-height: 1.4;
  }

  .run-stage-description {
    font-size: 13px;
    line-height: 1.7;
    color: var(--color-text-2);
    margin-bottom: 4px;
  }

  .run-stage-hint {
    font-size: 12px;
    line-height: 1.6;
    color: var(--color-text-3);
    margin-top: 2px;
  }

  .run-stage-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 18px;
    margin-top: 10px;
    font-size: 12px;
    color: var(--color-text-3);
  }

  .run-stage-meta-item {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fill-2);
    border: 1px solid var(--color-border-2);
  }

  .run-stage-meta-item strong {
    color: var(--color-text-1);
    font-family: 'JetBrains Mono', Consolas, 'Courier New', monospace;
    font-weight: 600;
    margin-left: 2px;
    font-variant-numeric: tabular-nums;
  }

  .run-stage-meta-item--accent {
    border-color: rgba(22, 93, 255, 0.35);
    background: rgba(22, 93, 255, 0.08);
  }

  .run-stage-meta-item--accent strong {
    color: rgb(var(--primary-6));
  }

  .step-stage-label {
    font-size: 12px;
    color: var(--color-text-2);
    margin-bottom: 4px;
  }

  .step-latency {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: rgb(var(--primary-6));
    font-family: 'JetBrains Mono', Consolas, 'Courier New', monospace;
    font-variant-numeric: tabular-nums;
  }
</style>
