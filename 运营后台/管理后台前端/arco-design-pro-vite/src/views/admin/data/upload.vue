<template>
  <SafeAdminPage
    title="Data Upload"
    subtitle="Data Upload"
    description="Inspect upload batches and ingestion progress."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect upload batches and ingestion progress.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real upload records and retry details.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
