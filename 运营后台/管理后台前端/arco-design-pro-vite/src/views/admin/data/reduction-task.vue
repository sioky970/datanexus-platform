<template>
  <SafeAdminPage
    title="Reduction Tasks"
    subtitle="Reduction Tasks"
    description="Inspect data reduction jobs and processing status."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect data reduction jobs and processing status.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real job lists, retry actions, and outputs.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
