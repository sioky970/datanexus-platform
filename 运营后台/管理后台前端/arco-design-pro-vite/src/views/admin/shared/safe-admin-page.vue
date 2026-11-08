<template>
  <div class="page">
    <PageHero
      :title="title"
      :subtitle="subtitle"
      :description="description"
      :extra="entityExtra"
      :actions="[]"
    />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="当前状态">
          <a-alert type="warning" show-icon>
            当前页面已从受损源码恢复到安全版本，优先保证页面可访问、路由可加载、不会继续触发整站编译错误。
          </a-alert>
          <a-alert type="info" show-icon class="notice-item">
            当前版本不会伪装成“已全部接通真实后端”；如果后端接口尚未补齐，会明确保留为业务骨架。
          </a-alert>
        </a-card>

        <a-card
          v-if="sections.length"
          :bordered="false"
          class="section-card section-gap"
          title="页面职责"
        >
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in sections"
              :key="item.title"
              class="section-item"
            >
              <div class="section-title">{{ item.title }}</div>
              <div class="section-text">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="后续接入">
          <a-space direction="vertical" fill :size="12">
            <a-tag
              v-for="item in notices"
              :key="item"
              size="large"
              color="arcoblue"
            >
              {{ item }}
            </a-tag>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, PropType } from 'vue';
  import { useRoute } from 'vue-router';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface SectionItem {
    title: string;
    content: string;
  }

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
    sections: {
      type: Array as PropType<SectionItem[]>,
      default: () => [],
    },
    notices: {
      type: Array as PropType<string[]>,
      default: () => [],
    },
  });

  const route = useRoute();

  const entityExtra = computed(() => {
    const rawId = route.params.id;
    if (!rawId) {
      return '';
    }
    return `当前记录 ID：${String(rawId)}`;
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
    border-radius: 12px;
  }

  .notice-item {
    margin-top: 12px;
  }

  .section-item + .section-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .section-title {
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .section-text {
    margin-top: 6px;
    line-height: 1.7;
    color: var(--color-text-2);
  }
</style>
