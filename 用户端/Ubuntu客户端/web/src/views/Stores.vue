<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Message, Modal } from '@arco-design/web-vue';
import { IconPlus, IconRefresh } from '@arco-design/web-vue/es/icon';
import { useRouter } from 'vue-router';
import {
  captureProfile,
  clearBrowserCookies,
  deleteProfile,
  listProfiles,
  refreshProfile,
  switchProfile,
  type CookieProfile,
} from '../api/client';

const router = useRouter();
const loading = ref(true);
const saving = ref(false);
const busy = ref('');
const profiles = ref<CookieProfile[]>([]);
const activeId = ref(0);
const modalVisible = ref(false);
const name = ref('');

const activeProfile = computed(
  () => profiles.value.find((item) => item.id === activeId.value) ?? null,
);

const columns = [
  { title: '店铺名称', dataIndex: 'name', slotName: 'name' },
  { title: '平台', dataIndex: 'platform', slotName: 'platform', width: 90 },
  { title: 'Cookie', dataIndex: 'cookieCount', width: 90 },
  { title: '最后更新', dataIndex: 'updatedAt', slotName: 'updatedAt', width: 175 },
  { title: '状态', slotName: 'status', width: 90 },
  { title: '操作', slotName: 'actions', width: 240 },
];

function formatTime(ts?: number) {
  if (!ts) return '—';
  return new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false });
}

function platformLabel(platform: string) {
  return platform === 'jd' ? '京东' : platform.toUpperCase();
}

async function load() {
  loading.value = true;
  try {
    const data = await listProfiles();
    profiles.value = data.profiles;
    activeId.value = data.activeId;
  } catch (error) {
    Message.error(`读取店铺列表失败：${String(error)}`);
  } finally {
    loading.value = false;
  }
}

function openSave() {
  name.value = activeProfile.value ? `${activeProfile.value.name} 副本` : '';
  modalVisible.value = true;
}

async function save() {
  const value = name.value.trim();
  if (!value) {
    Message.warning('请填写店铺名称');
    return;
  }
  saving.value = true;
  try {
    await captureProfile(value);
    Message.success('已保存当前登录');
    modalVisible.value = false;
    await load();
  } catch (error) {
    Message.error(String(error));
  } finally {
    saving.value = false;
  }
}

async function use(profile: CookieProfile) {
  busy.value = `switch-${profile.id}`;
  try {
    await switchProfile(profile.id);
    Message.success(`已切换到「${profile.name}」`);
    await load();
  } catch (error) {
    Message.error(String(error));
  } finally {
    busy.value = '';
  }
}

async function recapture(profile: CookieProfile) {
  busy.value = `capture-${profile.id}`;
  try {
    await refreshProfile(profile.id);
    Message.success(`已更新「${profile.name}」的 Cookie`);
    await load();
  } catch (error) {
    Message.error(String(error));
  } finally {
    busy.value = '';
  }
}

function remove(profile: CookieProfile) {
  Modal.warning({
    title: '删除店铺',
    content: `确定删除「${profile.name}」及其已保存的 Cookie？此操作不可恢复。`,
    okText: '删除',
    okButtonProps: { status: 'danger' },
    onOk: async () => {
      try {
        await deleteProfile(profile.id);
        Message.success('已删除');
        await load();
      } catch (error) {
        Message.error(String(error));
        throw error;
      }
    },
  });
}

function clearLogin() {
  Modal.warning({
    title: '清除浏览器登录',
    content: '将清除共享浏览器中的全部 Cookie，并取消当前店铺标记。确定继续？',
    okText: '清除',
    okButtonProps: { status: 'danger' },
    onOk: async () => {
      try {
        await clearBrowserCookies();
        Message.success('已清除浏览器 Cookie');
        await load();
      } catch (error) {
        Message.error(String(error));
        throw error;
      }
    },
  });
}

onMounted(load);
</script>

<template>
  <div class="page-head">
    <div>
      <div class="page-title">店铺管理</div>
      <div class="page-sub">多店铺登录 Cookie 的本机加密存储与一键切换</div>
    </div>
    <a-space>
      <a-button :loading="loading" @click="load">
        <template #icon><icon-refresh /></template>
        刷新
      </a-button>
      <a-button type="primary" @click="openSave">
        <template #icon><icon-plus /></template>
        保存当前登录
      </a-button>
    </a-space>
  </div>

  <a-alert type="info" style="margin-bottom: 16px">
    在共享浏览器中登录店铺后，点击“保存当前登录”把 Cookie 加密保存到本机 SQLite；切换店铺时会替换浏览器 Cookie 并打开京东首页。
  </a-alert>

  <a-card class="placeholder-card" :bordered="false">
    <template #title>
      <a-space>
        当前店铺
        <a-tag v-if="activeProfile" color="green">{{ activeProfile.name }}</a-tag>
        <a-tag v-else color="orange">未标记</a-tag>
      </a-space>
    </template>
    <a-descriptions :column="3" size="small">
      <a-descriptions-item label="Cookie 数量">
        {{ activeProfile?.cookieCount ?? '—' }}
      </a-descriptions-item>
      <a-descriptions-item label="最近切换">
        {{ formatTime(activeProfile?.lastUsedAt) }}
      </a-descriptions-item>
      <a-descriptions-item label="存储方式">
        本机 SQLite（AES-GCM 加密）
      </a-descriptions-item>
    </a-descriptions>
    <a-space style="margin-top: 16px" wrap>
      <a-button type="primary" @click="router.push('/browser')">打开共享浏览器</a-button>
      <a-button status="danger" @click="clearLogin">清除浏览器登录</a-button>
    </a-space>
  </a-card>

  <a-card
    class="placeholder-card"
    :bordered="false"
    title="已保存店铺"
    style="margin-top: 16px"
  >
    <a-table
      :data="profiles"
      :columns="columns"
      :loading="loading"
      :pagination="false"
      row-key="id"
    >
      <template #name="{ record }">
        <span style="font-weight: 600">{{ record.name }}</span>
      </template>
      <template #platform="{ record }">
        <a-tag color="arcoblue">{{ platformLabel(record.platform) }}</a-tag>
      </template>
      <template #updatedAt="{ record }">
        {{ formatTime(record.updatedAt) }}
      </template>
      <template #status="{ record }">
        <a-tag v-if="record.id === activeId" color="green">当前</a-tag>
        <span v-else style="color: #7785ad">—</span>
      </template>
      <template #actions="{ record }">
        <a-space>
          <a-button
            size="mini"
            type="primary"
            :loading="busy === `switch-${record.id}`"
            :disabled="record.id === activeId"
            @click="use(record)"
          >
            切换
          </a-button>
          <a-button
            size="mini"
            :loading="busy === `capture-${record.id}`"
            @click="recapture(record)"
          >
            更新 Cookie
          </a-button>
          <a-button size="mini" status="danger" @click="remove(record)">删除</a-button>
        </a-space>
      </template>
    </a-table>
  </a-card>

  <a-modal
    v-model:visible="modalVisible"
    title="保存当前登录"
    ok-text="保存"
    :confirm-loading="saving"
    @ok="save"
  >
    <a-form layout="vertical">
      <a-form-item label="店铺名称" required>
        <a-input
          v-model="name"
          placeholder="例如：京东旗舰店 A"
          allow-clear
          @press-enter="save"
        />
      </a-form-item>
    </a-form>
    <div style="color: #8e9bc4; font-size: 12px">
      将读取共享浏览器中 jd.com 的登录 Cookie，并加密保存到本机。
    </div>
  </a-modal>
</template>
