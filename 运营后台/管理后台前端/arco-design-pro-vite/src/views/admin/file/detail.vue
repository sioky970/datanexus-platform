<template>
  <SafeAdminPage
    title="File Detail"
    subtitle="File Detail"
    description="Inspect one file status, lifecycle, and access logs."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect one file status, lifecycle, and access logs.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real detail data and state transitions.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
