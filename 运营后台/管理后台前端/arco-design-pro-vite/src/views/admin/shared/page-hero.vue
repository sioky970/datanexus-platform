<template>
  <a-card :bordered="false" class="hero-card">
    <div class="hero-main">
      <div>
        <div class="hero-title">{{ title }}</div>
        <div class="hero-subtitle">{{ subtitle }}</div>
        <div class="hero-description">{{ description }}</div>
      </div>
      <a-space wrap>
        <a-button
          v-for="action in actions"
          :key="action"
          :type="action === primaryAction ? 'primary' : 'outline'"
          @click="handleActionClick(action)"
        >
          {{ action }}
        </a-button>
      </a-space>
    </div>
    <div v-if="extra" class="hero-extra">{{ extra }}</div>
  </a-card>
</template>

<script setup lang="ts">
  import { PropType } from 'vue';

  defineProps({
    title: {
      type: String,
      required: true,
    },
    subtitle: {
      type: String,
      required: true,
    },
    description: {
      type: String,
      default: '',
    },
    extra: {
      type: String,
      default: '',
    },
    primaryAction: {
      type: String,
      default: '',
    },
    actions: {
      type: Array as PropType<string[]>,
      default: () => [],
    },
  });

  const emit = defineEmits<{
    (event: 'actionClick', action: string): void;
  }>();

  const handleActionClick = (action: string) => {
    emit('actionClick', action);
  };
</script>

<style scoped lang="less">
  .hero-card {
    border-radius: 12px;
  }

  .hero-main {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    align-items: flex-start;
  }

  .hero-title {
    font-size: 24px;
    line-height: 32px;
    font-weight: 700;
    color: rgb(var(--gray-10));
  }

  .hero-subtitle {
    margin-top: 6px;
    color: rgb(var(--arcoblue-6));
    font-size: 13px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }

  .hero-description {
    margin-top: 12px;
    max-width: 760px;
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .hero-extra {
    margin-top: 12px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  @media (max-width: 768px) {
    .hero-main {
      flex-direction: column;
    }
  }
</style>
