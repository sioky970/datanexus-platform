<template>
  <div class="page">
    <PageHero
      title="法律文件管理"
      subtitle="Legal Documents"
      description="管理注册页展示的《注册协议》与《免责声明》。客户必须在注册页勾选同意后才可提交；仅「已发布」的文件会展示给客户。"
    />

    <a-card :bordered="false" class="section-card">
      <div class="toolbar">
        <a-space>
          <a-button type="primary" @click="openCreate">
            <template #icon><icon-plus /></template>
            新增文件
          </a-button>
          <a-button :loading="loading" @click="loadList">刷新</a-button>
        </a-space>
        <div class="toolbar-hint">
          发布后注册页实时生效 · 内置初始的「注册协议 / 免责声明」可供编辑
        </div>
      </div>

      <a-table
        :bordered="false"
        :columns="columns"
        :data="list"
        :loading="loading"
        row-key="id"
        :pagination="{ pageSize: 10, showTotal: true }"
      >
        <template #code="{ record }">
          <div class="main-cell">{{ record.title }}</div>
          <div class="sub-cell mono">{{ record.code }}</div>
        </template>
        <template #status="{ record }">
          <a-tag :color="record.status === 'published' ? 'green' : 'gray'">
            {{ record.status === 'published' ? '已发布' : '草稿' }}
          </a-tag>
        </template>
        <template #version="{ record }">
          {{ record.version }}
        </template>
        <template #updatedAt="{ record }">
          {{ formatTime(record.updatedAt) }}
        </template>
        <template #action="{ record }">
          <a-space>
            <a-button type="text" size="small" @click="openEdit(record)">
              编辑
            </a-button>
            <a-button
              v-if="record.status === 'published'"
              type="text"
              size="small"
              status="warning"
              @click="setStatus(record, 'draft')"
            >
              下架
            </a-button>
            <a-button
              v-else
              type="text"
              size="small"
              @click="setStatus(record, 'published')"
            >
              发布
            </a-button>
            <a-popconfirm
              content="确定删除该法律文件？删除后注册页不再展示。"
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

    <!-- 新增 / 编辑弹窗 -->
    <a-modal
      v-model:visible="editVisible"
      :title="editingId ? '编辑法律文件' : '新增法律文件'"
      :mask-closable="false"
      width="640px"
      @ok="submitSave"
      :ok-loading="saving"
      ok-text="保存"
    >
      <div class="create-body">
        <a-form layout="vertical" :model="form">
          <a-form-item label="文件标识 code（唯一，如 register_agreement / disclaimer）">
            <a-input
              v-model="form.code"
              placeholder="小写英文与下划线"
              :disabled="!!editingId"
              allow-clear
              maxlength="64"
            />
          </a-form-item>
          <a-form-item label="标题">
            <a-input
              v-model="form.title"
              placeholder="如：注册协议 / 免责声明"
              allow-clear
              maxlength="128"
            />
          </a-form-item>
          <a-form-item label="正文内容">
            <a-textarea
              v-model="form.content"
              placeholder="请输入法律文件正文"
              :auto-size="{ minRows: 8, maxRows: 18 }"
            />
          </a-form-item>
          <a-form-item label="状态">
            <a-radio-group v-model="form.status">
              <a-radio value="published">已发布（注册页展示）</a-radio>
              <a-radio value="draft">草稿（暂不展示）</a-radio>
            </a-radio-group>
          </a-form-item>
        </a-form>
        <div class="form-hint">
          保存编辑会自动递增版本号。客户须在注册页勾选同意后，方可完成注册。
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
  getAdminLegalDocuments,
  getAdminLegalDocument,
  createAdminLegalDocument,
  updateAdminLegalDocument,
  deleteAdminLegalDocument,
  type LegalDocumentItem,
  type LegalDocumentStatus,
} from '@/api/admin';

const loading = ref(false);
const saving = ref(false);
const list = ref<LegalDocumentItem[]>([]);
const editVisible = ref(false);
const editingId = ref('');
const form = reactive<{
  code: string;
  title: string;
  content: string;
  status: LegalDocumentStatus;
}>({ code: '', title: '', content: '', status: 'published' });

const columns: TableColumnData[] = [
  { title: '标题 / code', slotName: 'code', width: 260 },
  { title: '状态', slotName: 'status', width: 100 },
  { title: '版本', slotName: 'version', width: 90 },
  { title: '更新时间', slotName: 'updatedAt', width: 180 },
  { title: '操作', slotName: 'action', width: 220, fixed: 'right' },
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
    const { data } = await getAdminLegalDocuments();
    list.value = data?.list ?? [];
  } catch (e: any) {
    Message.error(e?.msg || '加载法律文件失败');
  } finally {
    loading.value = false;
  }
};

const resetForm = () => {
  form.code = '';
  form.title = '';
  form.content = '';
  form.status = 'published';
};

const openCreate = () => {
  editingId.value = '';
  resetForm();
  editVisible.value = true;
};

const openEdit = async (record: LegalDocumentItem) => {
  try {
    const { data } = await getAdminLegalDocument(record.id);
    editingId.value = record.id;
    form.code = data.code;
    form.title = data.title;
    form.content = data.content;
    form.status = data.status;
    editVisible.value = true;
  } catch (e: any) {
    Message.error(e?.msg || '加载法律文件详情失败');
  }
};

const submitSave = async () => {
  if (!editingId.value && !form.code.trim()) {
    Message.warning('请输入文件标识 code');
    return;
  }
  if (!form.title.trim()) {
    Message.warning('请输入标题');
    return;
  }
  if (!form.content.trim()) {
    Message.warning('请输入正文内容');
    return;
  }
  saving.value = true;
  try {
    if (editingId.value) {
      await updateAdminLegalDocument(editingId.value, {
        title: form.title.trim(),
        content: form.content,
        status: form.status,
      });
      Message.success('已保存');
    } else {
      await createAdminLegalDocument({
        code: form.code.trim(),
        title: form.title.trim(),
        content: form.content,
        status: form.status,
      });
      Message.success('已新增');
    }
    editVisible.value = false;
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '保存失败');
  } finally {
    saving.value = false;
  }
};

const setStatus = async (record: LegalDocumentItem, status: LegalDocumentStatus) => {
  try {
    await updateAdminLegalDocument(record.id, { status });
    Message.success(status === 'published' ? '已发布' : '已下架');
    await loadList();
  } catch (e: any) {
    Message.error(e?.msg || '更新状态失败');
  }
};

const remove = async (record: LegalDocumentItem) => {
  try {
    await deleteAdminLegalDocument(record.id);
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
  gap: 4px;
}
.form-hint {
  color: var(--color-text-3);
  font-size: 12px;
  line-height: 1.6;
}
</style>