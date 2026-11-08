<template>
  <SafeAdminPage
    :title="title"
    :subtitle="subtitle"
    :description="description"
    :sections="normalizedSections"
    :notices="normalizedNotices"
  />
</template>

<script lang="ts" setup>
  import { computed, PropType } from 'vue';
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  interface SectionItem {
    title: string;
    content: string;
  }

  const props = defineProps({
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

  const normalizedSections = computed(() => {
    if (props.sections.length) {
      return props.sections;
    }
    return [
      {
        title: '页面说明',
        content:
          '当前页面使用共享业务骨架承载，用于表达页面职责、后续接入方向与恢复状态。',
      },
    ];
  });

  const normalizedNotices = computed(() => {
    if (props.notices.length) {
      return props.notices;
    }
    return ['共享业务骨架', '可继续接入真实 API', '当前版本优先保证可访问'];
  });
</script>
