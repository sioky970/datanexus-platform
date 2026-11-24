<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  IconDashboard,
  IconDesktop,
  IconFile,
  IconRobot,
  IconSettings,
  IconStorage,
} from '@arco-design/web-vue/es/icon';
import { getDevice, type DeviceState } from '../api/client';

const route = useRoute();
const router = useRouter();
const device = ref<DeviceState | null>(null);

const selectedKeys = computed(() => [route.path || '/']);
const onMenuClick = (key: string) => {
  router.push(key);
};

onMounted(async () => {
  try {
    device.value = await getDevice();
  } catch {
    device.value = null;
  }
});
</script>

<template>
  <a-layout class="app-shell">
    <a-layout-sider class="app-sider" :width="224">
      <div class="brand">
        <img class="brand-logo" src="/logo-dark-horizontal.png" alt="京策云图 DatumNebula" />
        <div class="brand-sub">Ubuntu Client</div>
      </div>
      <a-menu :selected-keys="selectedKeys" @menu-item-click="onMenuClick">
        <a-menu-item key="/">
          <template #icon><icon-dashboard /></template>
          总览
        </a-menu-item>
        <a-menu-item key="/browser">
          <template #icon><icon-desktop /></template>
          浏览器
        </a-menu-item>
        <a-menu-item key="/stores">
          <template #icon><icon-storage /></template>
          店铺
        </a-menu-item>
        <a-menu-item key="/tasks">
          <template #icon><icon-robot /></template>
          任务
        </a-menu-item>
        <a-menu-item key="/results">
          <template #icon><icon-file /></template>
          结果
        </a-menu-item>
        <a-menu-item key="/settings">
          <template #icon><icon-settings /></template>
          设置
        </a-menu-item>
      </a-menu>
      <div class="sider-footer">
        <a-tag :color="device?.bound ? 'green' : 'orange'" size="small">
          {{ device?.bound ? '设备已绑定' : '设备未绑定' }}
        </a-tag>
        <div class="sider-footer-text">{{ device?.deviceId || '尚未注册' }}</div>
      </div>
    </a-layout-sider>

    <a-layout>
      <a-layout-header class="app-header">
        <div>
          <div class="header-title">本机管理</div>
          <div class="header-sub">用户与 Agent 共享同一个浏览器环境</div>
        </div>
        <a-space>
          <a-tag color="arcoblue">local :8088</a-tag>
          <a-tag color="gray">{{ device?.cloudBaseUrl || '云端未配置' }}</a-tag>
        </a-space>
      </a-layout-header>
      <a-layout-content class="app-content">
        <router-view />
      </a-layout-content>
    </a-layout>
  </a-layout>
</template>
