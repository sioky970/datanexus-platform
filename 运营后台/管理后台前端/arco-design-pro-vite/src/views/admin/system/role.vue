<template>
  <SafeAdminPage
    title="Role Permission"
    subtitle="Role Permission"
    description="Inspect roles, permission points, and access scope."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect roles, permission points, and access scope.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real role maintenance and permission matrix.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
