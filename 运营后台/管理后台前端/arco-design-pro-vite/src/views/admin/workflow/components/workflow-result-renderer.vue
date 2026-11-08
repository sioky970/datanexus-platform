<template>
  <div class="workflow-result-renderer">
    <a-grid
      v-if="summaryCards.length"
      :cols="24"
      :col-gap="12"
      :row-gap="12"
      class="result-section"
    >
      <a-grid-item
        v-for="card in summaryCards"
        :key="card.key"
        :span="card.span || 6"
      >
        <div class="result-stat-card">
          <div class="result-stat-label">{{ card.label }}</div>
          <div class="result-stat-value">{{ card.value }}</div>
          <div v-if="card.hint" class="result-stat-hint">{{ card.hint }}</div>
        </div>
      </a-grid-item>
    </a-grid>

    <a-grid
      v-if="charts.length"
      :cols="24"
      :col-gap="12"
      :row-gap="12"
      class="result-section"
    >
      <a-grid-item
        v-for="chart in charts"
        :key="chart.key"
        :span="chart.span || 12"
      >
        <div class="result-chart-panel">
          <div class="result-chart-header">
            <div>
              <div class="result-chart-title">{{ chart.title }}</div>
              <div v-if="chart.description" class="result-chart-desc">
                {{ chart.description }}
              </div>
            </div>
            <a-tag v-if="chart.type" size="small">{{ chart.type }}</a-tag>
          </div>
          <Chart :height="chart.height || '280px'" :option="chart.option" />
        </div>
      </a-grid-item>
    </a-grid>

    <a-table
      v-if="rows.length"
      :columns="columns"
      :data="rows"
      :pagination="false"
      :scroll="{ x: '100%' }"
      size="small"
      class="result-section"
    />

    <div v-else class="result-text-block">
      {{ outputText || errorMessage || '无输出' }}
    </div>

    <a-space class="result-actions">
      <a-button
        type="primary"
        :disabled="!rows.length && !outputText"
        @click="emit('downloadExcel')"
      >
        下载 Excel
      </a-button>
    </a-space>
  </div>
</template>

<script setup lang="ts">
  import type { TableColumnData } from '@arco-design/web-vue/es/table/interface';
  import type {
    WorkflowResultChartPanel,
    WorkflowResultSummaryCard,
  } from './workflow-result-types';

  defineProps<{
    summaryCards: WorkflowResultSummaryCard[];
    charts: WorkflowResultChartPanel[];
    rows: Record<string, unknown>[];
    columns: TableColumnData[];
    outputText: string;
    errorMessage?: string;
  }>();

  const emit = defineEmits<{
    (event: 'downloadExcel'): void;
  }>();
</script>

<style scoped>
  .workflow-result-renderer {
    min-width: 0;
  }

  .result-section {
    margin-bottom: 12px;
  }

  .result-stat-card,
  .result-chart-panel {
    border: 1px solid var(--color-border-2);
    border-radius: 8px;
    background: var(--color-bg-2);
  }

  .result-stat-card {
    min-height: 92px;
    padding: 12px 14px;
  }

  .result-stat-label {
    font-size: 12px;
    color: var(--color-text-3);
  }

  .result-stat-value {
    margin-top: 8px;
    font-size: 24px;
    line-height: 1.1;
    font-weight: 700;
    color: var(--color-text-1);
  }

  .result-stat-hint {
    margin-top: 8px;
    font-size: 12px;
    color: var(--color-text-3);
    line-height: 1.4;
  }

  .result-chart-panel {
    padding: 12px;
    overflow: hidden;
  }

  .result-chart-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    min-height: 42px;
    margin-bottom: 8px;
  }

  .result-chart-title {
    font-size: 14px;
    font-weight: 600;
    color: var(--color-text-1);
  }

  .result-chart-desc {
    margin-top: 4px;
    font-size: 12px;
    color: var(--color-text-3);
    line-height: 1.5;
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

  .result-actions {
    margin-top: 4px;
  }
</style>
