<template>
  <a-grid
    :cols="{ xs: 1, sm: 2, md: 2, lg: 4 }"
    :col-gap="16"
    :row-gap="16"
    class="metric-grid"
  >
    <a-grid-item v-for="item in items" :key="item.label">
      <a-card :bordered="false" class="metric-card">
        <div class="metric-label">{{ item.label }}</div>
        <div class="metric-value">{{ item.value }}</div>
        <div class="metric-hint">{{ item.hint }}</div>
      </a-card>
    </a-grid-item>
  </a-grid>
</template>

<script setup lang="ts">
  import { PropType } from 'vue';

  interface MetricItem {
    label: string;
    value: string;
    hint: string;
  }

  defineProps({
    items: {
      type: Array as PropType<MetricItem[]>,
      default: () => [],
    },
  });
</script>

<style scoped lang="less">
  .metric-grid {
    margin-top: 16px;
  }

  .metric-card {
    border-radius: 12px;
  }

  .metric-label {
    color: var(--color-text-3);
    font-size: 13px;
  }

  .metric-value {
    margin-top: 10px;
    font-size: 28px;
    line-height: 1.2;
    font-weight: 700;
    color: rgb(var(--gray-10));
  }

  .metric-hint {
    margin-top: 8px;
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.6;
  }
</style>
