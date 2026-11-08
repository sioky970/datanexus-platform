<template>
  <SafeAdminPage
    title="Training Samples"
    subtitle="Training Samples"
    description="Inspect training samples and review status."
    :sections="sections"
    :notices="notices"
  />
</template>

<script setup lang="ts">
  import SafeAdminPage from '@/views/admin/shared/safe-admin-page.vue';

  const sections = [
    {
      title: 'Scope',
      content: 'Inspect training samples and review status.',
    },
    {
      title: 'Next Step',
      content: 'Continue with real sample list, review actions, and labels.',
    },
  ];
  const notices = [
    'Safe recovery page',
    'No fake backend completion',
    'Ready for next iteration',
  ];
</script>
