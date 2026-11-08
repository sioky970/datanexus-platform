<template>
  <div class="page">
    <PageHero
      title="开发模式密码"
      subtitle="Dev Mode Passwords"
      description="维护 Windows 桌面端「设置 → 开发模式」的开启密码。可配置多个密码，所有客户端用户通用；客户端开启开发模式时输入任一已启用密码即可通过校验。"
    />

    <a-card :bordered="false" class="section-card">
      <div class="toolbar">
        <a-space>
          <a-button type="primary" @click="openCreate">
            新增密码
          </a-button>
          <a-button :loading="loading" @click="loadList">刷新</a-button>
        </a-space>
        <div class="toolbar-hint">
          任一「已启用」密码均可开启客户端开发模式；停用或删除后立即失效。
        </div>
      </div>

      <a-table
        :bordered="false"
        :columns="columns"
        :data="rows"
        :loading="loading"
        row-key="id"
        :pagination="{ pageSize: 10, showTotal: true }"
      >
        <template #password="{ record }">
          <div class="main-cell mono">{{ record.password }}</div>
          <div class="sub-cell">{{ record.id }}</div>
        </template>
        <template #enabled="{ record }">
          <a-switch
            :model-value="record.enabled"
            @change="(v: any) => toggleEnabled(record, v)"
          />
        </template>
        <template #createdAt="{ record }">
          {{ formatTime(record.createdAt) }}
        </template>
        <template #action="{ record }">
          <a-popconfirm
            content="确定删除该密码？删除后客户端将无法用它开启开发模式。"
            @ok="remove(record)"
          >
            <a-button type="text" status="danger" size="small">
              删除
            </a-button>
          </a-popconfirm>
        </template>
      </a-table>
    </a-card>

    <!-- 新增密码弹窗 -->
    <a-modal
      v-model:visible="createVisible"
      title="新增开发模式密码"
      :mask-closable="false"
      width="440px"
      @ok="submitCreate"
      :ok-loading="creating"
      ok-text="保存"
    >
      <div class="create-body">
        <a-input-password
          v-model="newPassword"
          placeholder="请输入开发模式密码"
          allow-clear
          style="width: 100%"
          @press-enter="submitCreate"
        />
        <a-button class="gen-btn" @click="generatePassword">
          生成随机密码
        </a-button>
        <div class="form-hint">
          长度 1-128 位，建议使用足够强度的随机密码；保存后所有客户端用户通用。
        </div>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Message } from '@arco-design/web-vue';
import PageHero from '@/views/admin/shared/page-hero.vue';
import {
  getAdminDevModePasswords,
  createAdminDevModePassword,
  updateAdminDevModePassword,
  deleteAdminDevModePassword,
  type DevModePassword,
} from '@/api/admin';

const loading = ref(false);
const creating = ref(false);
const rows = ref<DevModePassword[]>([]);
const createVisible = ref(false);
const newPassword = ref('');

const columns = [
  { title: '密码', slotName: 'password', width: 320 },
  { title: '状态', slotName: 'enabled', width: 90 },
  { title: '创建时间', slotName: 'createdAt', width: 200 },
  { title: '操作', slotName: 'action', width: 100 },
];

const formatTime = (t?: string) => {
  if (!t) return '-';
  const d = new Date(t);
  if (Number.isNaN(d.getTime())) return t;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(
    d.getHours()
  )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
};

const loadList = async () => {
  loading.value = true;
  try {
    const { data } = await getAdminDevModePasswords();
    rows.value = data?.list ?? [];
  } catch (e: any) {
    Message.error(e?.msg || '加载开发模式密码失败');
  } finally {
    loading.value = false;
  }
};

const openCreate = () => {
  newPassword.value = '';
  createVisible.value = true;
};

const generatePassword = () => {
  const chars =
    'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789!@#$%^&*';
  const arr = new Uint32Array(12);
  crypto.getRandomValues(arr);
  newPassword.value = Array.from(arr, (n) => chars[n % chars.length]).join('');
};

const submitCreate = async () => {
  const pwd = newPassword.value.trim();
  if (!pwd) {
    Message.warning('请输入开发模式密码');
    return;
  }
  if (pwd.length > 128) {
    Message.warning('密码长度不能超过 128 位');
    return;
  }
  creating.value = true;
  try {
    await createAdminDevModePassword(pwd);
    Message.success('已新增开发模式密码');
    createVisible.value = false;
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '新增失败');
  } finally {
    creating.value = false;
  }
};

const toggleEnabled = async (record: DevModePassword, v: boolean) => {
  try {
    await updateAdminDevModePassword(record.id, v);
    record.enabled = v;
    Message.success(v ? '已启用' : '已停用');
  } catch (e: any) {
    Message.error(e?.msg || '更新状态失败');
    await loadList();
  }
};

const remove = async (record: DevModePassword) => {
  try {
    await deleteAdminDevModePassword(record.id);
    Message.success('已删除');
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '删除失败');
  }
};

onMounted(loadList);
</script>

<style scoped lang="less">
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}
.toolbar-hint {
  color: var(--color-text-3);
  font-size: 12px;
}
.main-cell {
  font-weight: 500;
}
.sub-cell {
  color: var(--color-text-3);
  font-size: 12px;
  margin-top: 2px;
}
.mono {
  font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
}
.create-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.gen-btn {
  align-self: flex-start;
}
.form-hint {
  color: var(--color-text-3);
  font-size: 12px;
}
</style>
