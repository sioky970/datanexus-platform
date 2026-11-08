<template>
  <SafeAdminPage
    title="File Registry"
    subtitle="File Registry"
    description="Inspect file status, ownership, and storage info."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect file status, ownership, and storage info.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real file list, filters, and state mapping.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
