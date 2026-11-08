<template>
  <SafeAdminPage
    title="Object Storage"
    subtitle="Object Storage"
    description="Inspect storage providers and lifecycle status."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect storage providers and lifecycle status.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real provider metrics and object status.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
