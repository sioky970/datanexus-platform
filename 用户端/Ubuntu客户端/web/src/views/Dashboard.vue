<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Message } from '@arco-design/web-vue';
import { IconRefresh } from '@arco-design/web-vue/es/icon';
import { useRouter } from 'vue-router';
import {
  browserAction,
  getBrowser,
  getDevice,
  type BrowserStatus,
  type DeviceState,
} from '../api/client';

const router = useRouter();
const loading = ref(true);
const actionKey = ref('');
const device = ref<DeviceState | null>(null);
const browser = ref<BrowserStatus | null>(null);

async function load() {
  loading.value = true;
  try {
    const [deviceState, browserState] = await Promise.all([getDevice(), getBrowser()]);
    device.value = deviceState;
    browser.value = browserState;
  } catch (error) {
    Message.error(`读取本机状态失败：${String(error)}`);
  } finally {
    loading.value = false;
  }
}

async function act(action: 'start' | 'stop' | 'restart') {
  actionKey.value = action;
  try {
    await browserAction(action);
    Message.success(action === 'start' ? '已启动' : action === 'stop' ? '已停止' : '已重启');
    await load();
  } catch (error) {
    Message.error(String(error));
  } finally {
    actionKey.value = '';
  }
}

function openBrowser() {
  router.push('/browser');
}

function stateColor(state: string) {
  if (state === 'running') return 'green';
  if (state === 'exited' || state === 'not-found') return 'orange';
  return 'gray';
}

onMounted(load);
</script>

<template>
  <div class="page-head">
    <div>
      <div class="page-title">本机总览</div>
      <div class="page-sub">共享浏览器、设备绑定与本机服务状态</div>
    </div>
    <a-button :loading="loading" @click="load">
      <template #icon><icon-refresh /></template>
      刷新
    </a-button>
  </div>

  <a-spin :loading="loading" style="width: 100%">
    <a-card class="placeholder-card" :bordered="false" title="设备信息">
      <a-descriptions :column="2" size="small">
        <a-descriptions-item label="设备 ID">{{ device?.deviceId || '尚未注册' }}</a-descriptions-item>
        <a-descriptions-item label="绑定状态">
          <a-tag :color="device?.bound ? 'green' : 'orange'">
            {{ device?.bound ? '已绑定' : '未绑定' }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item label="归属账号">{{ device?.owner || '—' }}</a-descriptions-item>
        <a-descriptions-item label="云端地址">{{ device?.cloudBaseUrl || '—' }}</a-descriptions-item>
      </a-descriptions>
    </a-card>

    <div class="browser-grid" style="margin-top: 16px">
      <a-card v-if="browser" class="placeholder-card" :bordered="false">
        <template #title>
          <a-space>
            共享浏览器
            <a-tag :color="stateColor(browser.state)">{{ browser.state }}</a-tag>
            <a-tag v-if="browser.health !== 'none'" color="arcoblue">{{ browser.health }}</a-tag>
          </a-space>
        </template>
        <a-descriptions :column="1" size="small">
          <a-descriptions-item label="容器">{{ browser.container }}</a-descriptions-item>
          <a-descriptions-item label="VNC 地址">{{ browser.vncUrl }}</a-descriptions-item>
          <a-descriptions-item label="CDP 地址">{{ browser.cdpUrl }}</a-descriptions-item>
        </a-descriptions>

        <a-space style="margin-top: 16px" wrap>
          <a-button type="primary" @click="openBrowser">打开浏览器</a-button>
          <a-button
            :loading="actionKey === 'start'"
            :disabled="browser.state === 'running'"
            @click="act('start')"
          >
            启动
          </a-button>
          <a-button :loading="actionKey === 'restart'" @click="act('restart')">重启</a-button>
          <a-button
            status="danger"
            :loading="actionKey === 'stop'"
            :disabled="browser.state !== 'running'"
            @click="act('stop')"
          >
            停止
          </a-button>
        </a-space>
      </a-card>
      <a-empty v-else description="尚未检测到共享浏览器容器" />
    </div>
  </a-spin>
</template>
