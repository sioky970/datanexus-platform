<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { getDevice, type DeviceState } from '../api/client';

const device = ref<DeviceState | null>(null);

onMounted(async () => {
  try {
    device.value = await getDevice();
  } catch {
    device.value = null;
  }
});
</script>

<template>
  <div class="page-head">
    <div>
      <div class="page-title">设置</div>
      <div class="page-sub">本机服务与云端接入信息</div>
    </div>
  </div>

  <a-card class="placeholder-card" :bordered="false" title="本机服务">
    <a-descriptions :column="2" size="small">
      <a-descriptions-item label="服务端口">8088</a-descriptions-item>
      <a-descriptions-item label="共享浏览器">noVNC :6080</a-descriptions-item>
      <a-descriptions-item label="共享 CDP">127.0.0.1:9222</a-descriptions-item>
      <a-descriptions-item label="浏览器容器">ba-browser</a-descriptions-item>
      <a-descriptions-item label="设备 ID">{{ device?.deviceId || '尚未注册' }}</a-descriptions-item>
      <a-descriptions-item label="云端地址">{{ device?.cloudBaseUrl || '—' }}</a-descriptions-item>
    </a-descriptions>
    <a-alert
      type="info"
      style="margin-top: 16px"
      title="云端登录、扫码绑定与远程任务下发将在 P1 后半段接入。"
    />
  </a-card>
</template>
