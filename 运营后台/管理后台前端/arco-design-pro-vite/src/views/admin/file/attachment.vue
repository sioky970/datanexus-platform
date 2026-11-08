<template>
  <SafeAdminPage
    title="Attachment Registry"
    subtitle="Attachment Registry"
    description="Inspect business attachments and bindings."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect business attachments and bindings.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real attachment parsing and binding summary.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
