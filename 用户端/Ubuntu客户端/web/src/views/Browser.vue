<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { Message } from '@arco-design/web-vue';
import { IconLeft, IconRefresh, IconRight, IconSync } from '@arco-design/web-vue/es/icon';
import {
  browserAction,
  browserPageCommand,
  getPageState,
  navigateBrowser,
  type PageState,
} from '../api/client';

const vncKey = ref(Date.now());
const vncSrc = computed(() => {
  // noVNC treats `path` as an absolute path from the site root, so it must
  // include our proxy prefix rather than the default bare `websockify`.
  const wsPath = encodeURIComponent('api/local/vnc/websockify');
  return `/api/local/vnc/vnc_embed.html?path=${wsPath}&v=${vncKey.value}`;
});
const reloadView = () => {
  vncKey.value = Date.now();
};

const address = ref('');
const addressFocused = ref(false);
const page = ref<PageState>({ url: '', title: '' });
const busy = ref('');
let timer: number | undefined;

async function loadState() {
  try {
    const state = await getPageState();
    page.value = state;
    if (!addressFocused.value) {
      address.value = state.url;
    }
  } catch {
    // The browser may still be starting; leave the toolbar empty.
  }
}

async function navigateToAddress() {
  let target = address.value.trim();
  if (!target) return;
  if (!/^https?:\/\//i.test(target)) {
    target = `https://${target}`;
  }
  busy.value = 'navigate';
  try {
    await navigateBrowser(target);
    address.value = target;
    window.setTimeout(() => {
      loadState();
      reloadView();
    }, 700);
  } catch (error) {
    Message.error(String(error));
  } finally {
    busy.value = '';
  }
}

async function command(action: 'back' | 'forward' | 'reload') {
  busy.value = action;
  try {
    await browserPageCommand(action);
    window.setTimeout(() => {
      loadState();
      reloadView();
    }, 400);
  } catch (error) {
    Message.error(String(error));
  } finally {
    busy.value = '';
  }
}

async function act(action: 'start' | 'stop' | 'restart') {
  busy.value = `container:${action}`;
  try {
    await browserAction(action);
    Message.success(action === 'start' ? '已启动' : action === 'stop' ? '已停止' : '已重启');
    window.setTimeout(() => {
      loadState();
      reloadView();
    }, 1200);
  } catch (error) {
    Message.error(String(error));
  } finally {
    busy.value = '';
  }
}

onMounted(() => {
  loadState();
  timer = window.setInterval(loadState, 3000);
});

onUnmounted(() => {
  if (timer) {
    window.clearInterval(timer);
  }
});
</script>

<template>
  <div class="browser-page">
    <div class="page-head">
      <div>
        <div class="page-title">浏览器</div>
        <div class="page-sub">用户与 Agent 共享同一个 Chromium，地址栏与前进/后退直接控制远端</div>
      </div>
      <a-space wrap>
        <a-button :loading="busy === 'container:restart'" @click="act('restart')">重启容器</a-button>
        <a-button :loading="busy === 'container:start'" @click="act('start')">启动</a-button>
        <a-button status="danger" :loading="busy === 'container:stop'" @click="act('stop')">停止</a-button>
      </a-space>
    </div>

    <div class="browser-toolbar">
      <a-button shape="circle" :loading="busy === 'back'" @click="command('back')">
        <template #icon><icon-left /></template>
      </a-button>
      <a-button shape="circle" :loading="busy === 'forward'" @click="command('forward')">
        <template #icon><icon-right /></template>
      </a-button>
      <a-button shape="circle" :loading="busy === 'reload'" @click="command('reload')">
        <template #icon><icon-refresh /></template>
      </a-button>
      <a-input
        v-model="address"
        class="browser-address"
        placeholder="输入网址，例如 https://www.baidu.com"
        allow-clear
        @press-enter="navigateToAddress"
        @focus="addressFocused = true"
        @blur="addressFocused = false"
      />
      <a-button type="primary" :loading="busy === 'navigate'" @click="navigateToAddress">打开</a-button>
      <a-button @click="reloadView">
        <template #icon><icon-sync /></template>
        刷新画面
      </a-button>
      <a-tag color="gray">{{ page.title || '未加载' }}</a-tag>
    </div>

    <iframe
      :key="vncKey"
      class="vnc-frame"
      :src="vncSrc"
      allow="clipboard-read; clipboard-write"
    />
  </div>
</template>
