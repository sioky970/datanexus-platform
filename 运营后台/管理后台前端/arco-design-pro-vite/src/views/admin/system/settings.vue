<template>
  <SafeAdminPage
    title="System Settings"
    subtitle="System Settings"
    description="Inspect platform settings and runtime config."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect platform settings and runtime config.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real setting items and save actions.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
