<template>
  <div class="page">
    <PageHero
      title="邀请注册链接"
      subtitle="Invite Registration Links"
      description="生成一次性邀请注册链接给客户：每个链接仅可注册一个用户，注册成功后自动作废。客户通过该链接打开注册页完成自注册。"
    />

    <a-card :bordered="false" class="section-card">
      <div class="toolbar">
        <a-space>
          <a-button type="primary" @click="openCreate">
            <template #icon><icon-plus /></template>
            生成邀请链接
          </a-button>
          <a-button :loading="loading" @click="loadList">刷新</a-button>
        </a-space>
        <div class="toolbar-hint">
          共 {{ list.length }} 条 · 一个链接仅可使用一次，注册成功后自动失效
        </div>
      </div>

      <a-table
        :bordered="false"
        :columns="columns"
        :data="list"
        :loading="loading"
        row-key="id"
        :pagination="{ pageSize: 10, showTotal: true }"
        :scroll="{ x: 960 }"
      >
        <template #inviteUrl="{ record }">
          <div class="link-cell">
            <a-tag :color="statusColor(record.status)" size="small">
              {{ statusLabel(record.status) }}
            </a-tag>
          </div>
          <div class="sub-cell url-text" :title="record.inviteUrl">
            {{ shortUrl(record.inviteUrl) }}
          </div>
          <div class="sub-cell mono">{{ record.token }}</div>
        </template>
        <template #remark="{ record }">
          {{ record.remark || '-' }}
        </template>
        <template #createdAt="{ record }">
          {{ formatTime(record.createdAt) }}
        </template>
        <template #expiresAt="{ record }">
          <span v-if="record.expiresAt">{{ formatTime(record.expiresAt) }}</span>
          <span v-else class="sub-cell">永久</span>
        </template>
        <template #usedBy="{ record }">
          <span v-if="record.usedAt">{{ formatTime(record.usedAt) }}</span>
          <span v-else class="sub-cell">-</span>
        </template>
        <template #action="{ record }">
          <a-space>
            <a-button type="text" size="small" @click="copyUrl(record)">
              复制链接
            </a-button>
            <a-button
              v-if="record.status === 'active'"
              type="text"
              size="small"
              status="warning"
              @click="revoke(record)"
            >
              作废
            </a-button>
            <a-button
              v-if="record.status === 'revoked'"
              type="text"
              size="small"
              @click="restore(record)"
            >
              恢复
            </a-button>
            <a-popconfirm
              content="确定删除该邀请链接？删除后不可恢复。"
              @ok="remove(record)"
            >
              <a-button type="text" status="danger" size="small">
                删除
              </a-button>
            </a-popconfirm>
          </a-space>
        </template>
      </a-table>
    </a-card>

    <!-- 生成邀请链接弹窗 -->
    <a-modal
      v-model:visible="createVisible"
      title="生成一次性邀请链接"
      :mask-closable="false"
      width="500px"
      @ok="submitCreate"
      :ok-loading="creating"
      ok-text="生成"
    >
      <div class="create-body" v-if="!newInvite">
        <a-form layout="vertical" :model="createForm">
          <a-form-item label="备注（可选，用于标记客户/用途）">
            <a-input
              v-model="createForm.remark"
              placeholder="例如：客户 A 试用"
              allow-clear
              maxlength="255"
            />
          </a-form-item>
          <a-form-item label="有效期（可选，留空为永久有效）">
            <a-input
              v-model="createForm.expiresAt"
              placeholder="YYYY-MM-DD HH:mm:ss，留空则永久有效"
              allow-clear
            />
          </a-form-item>
        </a-form>
        <div class="form-hint">
          生成的链接仅可使用一次：客户完成注册后链接自动作废，注册页将提示已失效并跳转主页。
        </div>
      </div>

      <!-- 生成成功后展示链接 -->
      <div class="create-body" v-else>
        <div class="result-title">邀请链接已生成，请复制并发送给客户</div>
        <a-input
          :model-value="newInvite.inviteUrl"
          readonly
          class="result-input"
        />
        <a-button type="primary" block @click="copyResult">复制链接</a-button>
        <div class="form-hint">
          请妥善保存此链接。它仅可注册一个用户，注册成功后即失效。
        </div>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Message } from '@arco-design/web-vue';
import type { TableColumnData } from '@arco-design/web-vue';
import PageHero from '@/views/admin/shared/page-hero.vue';
import {
  getAdminInviteCodes,
  createAdminInviteCode,
  updateAdminInviteCode,
  deleteAdminInviteCode,
  type InviteCodeItem,
} from '@/api/admin';

const loading = ref(false);
const creating = ref(false);
const list = ref<InviteCodeItem[]>([]);
const createVisible = ref(false);
const createForm = reactive<{ remark: string; expiresAt: string }>({
  remark: '',
  expiresAt: '',
});
const newInvite = ref<{ inviteUrl: string; token: string } | null>(null);

const columns: TableColumnData[] = [
  { title: '链接 / 状态', slotName: 'inviteUrl', width: 300 },
  { title: '备注', slotName: 'remark', width: 160 },
  { title: '创建时间', slotName: 'createdAt', width: 180 },
  { title: '有效期至', slotName: 'expiresAt', width: 170 },
  { title: '使用时间', slotName: 'usedBy', width: 170 },
  { title: '操作', slotName: 'action', width: 220, fixed: 'right' },
];

const statusLabel = (s: string) => {
  const map: Record<string, string> = {
    active: '可用',
    used: '已使用',
    revoked: '已撤销',
    expired: '已过期',
  };
  return map[s] || s;
};

const statusColor = (s: string) => {
  const map: Record<string, string> = {
    active: 'green',
    used: 'gray',
    revoked: 'red',
    expired: 'orange',
  };
  return map[s] || 'gray';
};

const shortUrl = (u: string) => {
  if (!u) return '';
  const idx = u.indexOf('/invite/');
  return idx > 0 ? `…${u.slice(idx)}` : u;
};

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
    const { data } = await getAdminInviteCodes();
    list.value = data?.list ?? [];
  } catch (e: any) {
    Message.error(e?.msg || '加载邀请链接失败');
  } finally {
    loading.value = false;
  }
};

const openCreate = () => {
  createForm.remark = '';
  createForm.expiresAt = '';
  newInvite.value = null;
  createVisible.value = true;
};

const copyText = async (text: string) => {
  try {
    await navigator.clipboard.writeText(text);
    Message.success('已复制到剪贴板');
  } catch {
    Message.error('复制失败，请手动复制');
  }
};

const copyUrl = (record: InviteCodeItem) => copyText(record.inviteUrl);
const copyResult = () => {
  if (newInvite.value) copyText(newInvite.value.inviteUrl);
};

const submitCreate = async () => {
  creating.value = true;
  try {
    let expiresAt = '';
    if (createForm.expiresAt) {
      const raw = createForm.expiresAt.trim();
      // 兼容无默认格式：若只填了日期，补 00:00:00
      expiresAt = /^\d{4}-\d{2}-\d{2}$/.test(raw)
        ? `${raw} 00:00:00`
        : raw;
    }
    if (
      expiresAt &&
      !/^\d{4}-\d{2}-\d{2}( \d{2}:\d{2}(:\d{2})?)?$/.test(expiresAt) &&
      Number.isNaN(new Date(expiresAt.replace(' ', 'T')).getTime())
    ) {
      Message.warning('有效期格式应为 YYYY-MM-DD HH:mm:ss');
      return;
    }
    const { data } = await createAdminInviteCode({
      remark: createForm.remark?.trim(),
      expiresAt: expiresAt || undefined,
    });
    newInvite.value = { inviteUrl: data.inviteUrl, token: data.token };
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '生成邀请链接失败');
  } finally {
    creating.value = false;
  }
};

const revoke = async (record: InviteCodeItem) => {
  try {
    await updateAdminInviteCode(record.id, { status: 'revoked' });
    Message.success('已作废');
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '作废失败');
  }
};

const restore = async (record: InviteCodeItem) => {
  try {
    await updateAdminInviteCode(record.id, { status: 'active' });
    Message.success('已恢复为可用');
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '恢复失败');
  }
};

const remove = async (record: InviteCodeItem) => {
  try {
    await deleteAdminInviteCode(record.id);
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
.link-cell {
  margin-bottom: 4px;
}
.sub-cell {
  color: var(--color-text-3);
  font-size: 12px;
  margin-top: 2px;
}
.url-text {
  word-break: break-all;
}
.mono {
  font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
}
.create-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.form-hint {
  color: var(--color-text-3);
  font-size: 12px;
  line-height: 1.6;
}
.result-title {
  font-weight: 500;
  margin-bottom: 4px;
}
.result-input {
  width: 100%;
}
</style>