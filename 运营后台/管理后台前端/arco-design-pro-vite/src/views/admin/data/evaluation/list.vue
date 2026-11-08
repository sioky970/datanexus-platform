<template>
  <SafeAdminPage
    title="Evaluation Center"
    subtitle="Evaluation Center"
    description="Inspect evaluation sets and regression runs."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect evaluation sets and regression runs.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real evaluation datasets and run details.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
