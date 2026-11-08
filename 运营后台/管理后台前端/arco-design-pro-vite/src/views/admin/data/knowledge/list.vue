<template>
  <div class="page">
    <PageHero
      title="知识库管理"
      subtitle="Knowledge Base"
      description="统一治理平台全局、行业和商户私有知识文档，支持 RAG 检索、AI 分析报告、工作流知识节点与客服辅助场景。当前版本已接入真实知识文档与切片计数。"
      primary-action="新增知识文档"
      :actions="['新增知识文档', '刷新列表']"
      @action-click="handleHeroAction"
    />
    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选条件">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="搜索标题 / 内容 / 标签 / 来源"
          style="width: 260px"
          @press-enter="loadPageData"
        />
        <a-select
          v-model="filters.scopeType"
          allow-clear
          placeholder="知识范围"
          style="width: 160px"
        >
          <a-option
            v-for="item in scopeTypeOptions"
            :key="item"
            :value="item"
            >{{ mapScopeType(item) }}</a-option
          >
        </a-select>
        <a-select
          v-model="filters.industryCode"
          allow-clear
          placeholder="行业编码"
          style="width: 180px"
        >
          <a-option v-for="item in industryOptions" :key="item" :value="item">{{
            item
          }}</a-option>
        </a-select>
        <a-select
          v-model="filters.merchantId"
          allow-clear
          placeholder="商户范围"
          style="width: 220px"
          :disabled="
            Boolean(filters.scopeType && filters.scopeType !== 'merchant')
          "
        >
          <a-option
            v-for="item in merchantOptions"
            :key="item.id"
            :value="item.id"
          >
            {{ item.merchantName }} ({{ item.merchantNo }})
          </a-option>
        </a-select>
        <a-select
          v-model="filters.isActive"
          allow-clear
          placeholder="启用状态"
          style="width: 140px"
        >
          <a-option value="true">启用</a-option>
          <a-option value="false">停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadPageData"
          >查询</a-button
        >
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="知识文档清单">
          <template #extra>
            <a-space>
              <a-button type="primary" size="small" @click="openCreateDrawer"
                >新增知识文档</a-button
              >
              <a-button size="small" @click="loadPageData">刷新</a-button>
            </a-space>
          </template>
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #document="{ record }">
              <div class="main-cell">{{ record.title }}</div>
              <div class="sub-cell">{{ truncateText(record.content, 88) }}</div>
            </template>
            <template #scope="{ record }">
              <a-space direction="vertical" :size="4">
                <a-tag :color="getScopeColor(record.scopeType)">{{
                  mapScopeType(record.scopeType)
                }}</a-tag>
                <span class="sub-cell">{{ buildScopeHint(record) }}</span>
              </a-space>
            </template>
            <template #tags="{ record }">
              <a-space wrap>
                <a-tag
                  v-for="item in record.tags"
                  :key="`${record.id}-${item}`"
                  >{{ item }}</a-tag
                >
                <span v-if="!record.tags.length" class="sub-cell"
                  >未配置标签</span
                >
              </a-space>
            </template>
            <template #status="{ record }">
              <a-space direction="vertical" :size="4">
                <a-tag :color="record.isActive ? 'green' : 'gray'">{{
                  record.isActive ? '启用' : '停用'
                }}</a-tag>
                <span class="sub-cell">{{ record.chunkCount }} 个切片</span>
              </a-space>
            </template>
            <template #meta="{ record }">
              <div class="main-cell">{{
                mapSourceType(record.sourceType)
              }}</div>
              <div class="sub-cell">
                V{{ record.versionNo }} /
                {{ mapTrustLevel(record.trustLevel) }} /
                {{ mapVisibility(record.visibility) }}
              </div>
            </template>
            <template #updatedAt="{ record }">
              <span>{{ formatDateText(record.updatedAt) }}</span>
            </template>
            <template #action="{ record }">
              <a-link @click="openEditDrawer(record)">编辑</a-link>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="7">
        <a-card :bordered="false" class="section-card" title="知识治理摘要">
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in summaries"
              :key="item.title"
              class="summary-item"
            >
              <div class="summary-title">{{ item.title }}</div>
              <div class="summary-text">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>
    </a-grid>

    <a-modal
      :visible="drawerVisible"
      :width="760"
      unmount-on-close
      :title="editingId ? '编辑知识文档' : '新增知识文档'"
      :modal-style="{ borderRadius: '14px' }"
      @cancel="closeDrawer"
    >
      <a-space direction="vertical" fill>
        <a-select v-model="form.scopeType" placeholder="知识范围">
          <a-option value="global">平台全局</a-option>
          <a-option value="industry">行业知识</a-option>
          <a-option value="merchant">商户私有</a-option>
        </a-select>
        <a-select
          v-if="form.scopeType === 'merchant'"
          v-model="form.scopeId"
          allow-clear
          placeholder="选择商户"
        >
          <a-option
            v-for="item in merchantOptions"
            :key="item.id"
            :value="item.id"
          >
            {{ item.merchantName }} ({{ item.merchantNo }})
          </a-option>
        </a-select>
        <a-input
          v-if="form.scopeType === 'industry'"
          v-model="form.industryCode"
          placeholder="行业编码，如 beauty / home / food"
        />
        <a-input v-model="form.title" placeholder="知识标题" />
        <a-textarea
          v-model="form.content"
          :auto-size="{ minRows: 6, maxRows: 12 }"
          placeholder="知识正文，支持直接维护 SOP、经验总结、商户偏好与场景规则"
        />
        <a-input
          v-model="tagInput"
          placeholder="标签，使用英文逗号分隔，如 京东运营, SOP, 售后"
        />
        <a-input
          v-model="form.sourceRef"
          placeholder="来源引用，如 运营手册/周度复盘"
        />
        <a-grid :cols="24" :col-gap="12">
          <a-grid-item :span="12">
            <a-select v-model="form.sourceType" placeholder="来源类型">
              <a-option
                v-for="item in sourceTypeAllOptions"
                :key="item"
                :value="item"
                >{{ mapSourceType(item) }}</a-option
              >
            </a-select>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-input-number
              v-model="form.versionNo"
              :min="1"
              :step="1"
              placeholder="版本号"
              style="width: 100%"
            />
          </a-grid-item>
          <a-grid-item :span="12">
            <a-select v-model="form.trustLevel" placeholder="可信等级">
              <a-option value="high">高</a-option>
              <a-option value="medium">中</a-option>
              <a-option value="low">低</a-option>
            </a-select>
          </a-grid-item>
          <a-grid-item :span="12">
            <a-select v-model="form.visibility" placeholder="可见范围">
              <a-option value="internal">内部可见</a-option>
              <a-option value="public">公共可见</a-option>
              <a-option value="merchant">商户可见</a-option>
            </a-select>
          </a-grid-item>
        </a-grid>
        <a-switch
          v-model="form.isActive"
          checked-text="启用"
          unchecked-text="停用"
        />

        <a-card :bordered="false" class="preview-card" title="文档预览">
          <div class="preview-title">{{
            form.title.trim() || '未设置标题'
          }}</div>
          <div class="preview-scope"
            >{{ mapScopeType(form.scopeType) }} / {{ previewScopeName }}</div
          >
          <div class="preview-tags">
            <a-tag v-for="item in parsedTags" :key="item">{{ item }}</a-tag>
            <span v-if="!parsedTags.length" class="sub-cell"
              >当前未设置标签</span
            >
          </div>
          <div class="preview-content">{{
            form.content.trim() || '未设置正文内容'
          }}</div>
          <div class="preview-meta">
            预计生成 {{ estimatedChunkCount }} 个切片，可信等级
            {{ mapTrustLevel(form.trustLevel) }}，当前为
            {{ form.isActive ? '启用' : '停用' }} 状态。
          </div>
        </a-card>

        <a-button type="primary" :loading="saving" @click="saveDocument">
          {{ editingId ? '保存修改' : '创建知识文档' }}
        </a-button>
      </a-space>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type {
    AdminKnowledgeDocumentItem,
    AdminKnowledgeDocumentPayload,
    MerchantListItem,
    MetricItem,
  } from '@/api/admin';
  import {
    createAdminKnowledgeDocument,
    getAdminKnowledgeDocuments,
    getMerchantList,
    updateAdminKnowledgeDocument,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  const builtInScopeTypes = ['global', 'industry', 'merchant'];
  const builtInSourceTypes = [
    'manual',
    'platform_rule',
    'industry_research',
    'merchant_note',
    'workflow_output',
  ];

  const loading = ref(false);
  const saving = ref(false);
  const drawerVisible = ref(false);
  const editingId = ref('');
  const documentRows = ref<AdminKnowledgeDocumentItem[]>([]);
  const merchantRows = ref<MerchantListItem[]>([]);
  const tagInput = ref('');

  const filters = reactive({
    keyword: '',
    scopeType: '',
    industryCode: '',
    merchantId: '',
    isActive: '',
  });

  const form = reactive<AdminKnowledgeDocumentPayload>({
    scopeType: 'global',
    scopeId: '',
    industryCode: '',
    title: '',
    content: '',
    tags: [],
    sourceType: 'manual',
    sourceRef: '',
    versionNo: 1,
    trustLevel: 'medium',
    visibility: 'internal',
    isActive: true,
  });

  const columns = [
    { title: '知识文档', slotName: 'document' },
    { title: '范围', slotName: 'scope', width: 150 },
    { title: '标签', slotName: 'tags', width: 220 },
    { title: '状态', slotName: 'status', width: 120 },
    { title: '来源 / 版本', slotName: 'meta', width: 180 },
    { title: '更新时间', slotName: 'updatedAt', width: 160 },
    { title: '操作', slotName: 'action', width: 80 },
  ];

  function mapScopeType(value: string) {
    if (value === 'global') return '平台全局';
    if (value === 'industry') return '行业知识';
    if (value === 'merchant') return '商户私有';
    return value || '-';
  }

  const rows = computed(() => documentRows.value);
  const merchantOptions = computed(() => merchantRows.value);
  const scopeTypeOptions = computed(() =>
    Array.from(
      new Set([
        ...builtInScopeTypes,
        ...documentRows.value.map((item) => item.scopeType).filter(Boolean),
      ])
    )
  );
  const industryOptions = computed(() =>
    Array.from(
      new Set(
        documentRows.value.map((item) => item.industryCode).filter(Boolean)
      )
    ).sort()
  );
  const sourceTypeAllOptions = computed(() =>
    Array.from(
      new Set([
        ...builtInSourceTypes,
        ...documentRows.value.map((item) => item.sourceType).filter(Boolean),
      ])
    )
  );

  const parsedTags = computed(() =>
    tagInput.value
      .split(/[，,]/)
      .map((item) => item.trim())
      .filter(Boolean)
      .filter((item, index, array) => array.indexOf(item) === index)
  );

  const estimatedChunkCount = computed(() => {
    const segments = form.content
      .split('\n\n')
      .map((item) => item.trim())
      .filter(Boolean);
    return segments.length || (form.content.trim() ? 1 : 0);
  });

  const previewScopeName = computed(() => {
    if (form.scopeType === 'global') return '平台通用范围';
    if (form.scopeType === 'industry')
      return form.industryCode.trim() || '未设置行业编码';
    const matched = merchantRows.value.find((item) => item.id === form.scopeId);
    return matched ? matched.merchantName : form.scopeId || '未选择商户';
  });

  const metrics = computed<MetricItem[]>(() => {
    const activeCount = documentRows.value.filter(
      (item) => item.isActive
    ).length;
    const totalChunks = documentRows.value.reduce(
      (sum, item) => sum + item.chunkCount,
      0
    );
    const merchantScoped = documentRows.value.filter(
      (item) => item.scopeType === 'merchant'
    ).length;
    const industryScoped = documentRows.value.filter(
      (item) => item.scopeType === 'industry'
    ).length;
    return [
      {
        label: '知识文档',
        value: String(documentRows.value.length),
        hint: `当前启用 ${activeCount} 篇`,
      },
      {
        label: '知识切片',
        value: String(totalChunks),
        hint: '按当前筛选结果统计切片数量',
      },
      {
        label: '商户私有',
        value: String(merchantScoped),
        hint: '用于商户专属策略和私有语料',
      },
      {
        label: '行业知识',
        value: String(industryScoped),
        hint: '用于行业知识沉淀与 RAG 检索',
      },
    ];
  });

  const summaries = computed<SummaryItem[]>(() => {
    const latest = [...documentRows.value].sort((a, b) =>
      b.updatedAt.localeCompare(a.updatedAt)
    )[0];
    const inactiveCount = documentRows.value.filter(
      (item) => !item.isActive
    ).length;
    const merchantCoverage = new Set(
      documentRows.value
        .filter((item) => item.scopeType === 'merchant' && item.scopeId)
        .map((item) => item.scopeId)
    ).size;
    return [
      {
        title: '最近更新',
        content: latest
          ? `${latest.title} 最近一次更新时间为 ${
              latest.updatedAt
            }，当前属于 ${mapScopeType(latest.scopeType)}。`
          : '当前暂无知识文档，请先新增首篇 SOP、行业经验或商户私有知识。',
      },
      {
        title: '启停治理',
        content: inactiveCount
          ? `当前有 ${inactiveCount} 篇知识处于停用状态，建议确认是否仍被工作流和 AI 报告引用。`
          : '当前所有知识文档均处于启用状态。',
      },
      {
        title: '范围覆盖',
        content: merchantCoverage
          ? `当前已覆盖 ${merchantCoverage} 个商户的私有知识，平台与行业知识可共同作为公共底座。`
          : '当前尚未覆盖商户私有知识，建议优先沉淀重点商户售后和运营偏好。',
      },
    ];
  });

  const getScopeColor = (value: string) => {
    if (value === 'global') return 'arcoblue';
    if (value === 'industry') return 'purple';
    if (value === 'merchant') return 'orange';
    return 'gray';
  };

  const mapSourceType = (value: string) => {
    if (value === 'manual') return '手工录入';
    if (value === 'platform_rule') return '平台规则';
    if (value === 'industry_research') return '行业经验';
    if (value === 'merchant_note') return '商户沉淀';
    if (value === 'workflow_output') return '工作流产出';
    return value || '-';
  };

  const mapTrustLevel = (value: string) => {
    if (value === 'high') return '高';
    if (value === 'medium') return '中';
    if (value === 'low') return '低';
    return value || '-';
  };

  const mapVisibility = (value: string) => {
    if (value === 'internal') return '内部可见';
    if (value === 'public') return '公共可见';
    if (value === 'merchant') return '商户可见';
    return value || '-';
  };

  const buildScopeHint = (record: AdminKnowledgeDocumentItem) => {
    if (record.scopeType === 'global') return '平台通用知识';
    if (record.scopeType === 'industry')
      return `行业 ${record.industryCode || '-'}`;
    return `商户 ${record.scopeName || record.scopeId || '-'}`;
  };

  const truncateText = (value: string, max = 80) => {
    if (!value) return '-';
    if (value.length <= max) return value;
    return `${value.slice(0, max)}...`;
  };

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = new Date(value);
    if (Number.isNaN(parsed.getTime())) return value;
    const year = parsed.getFullYear();
    const month = String(parsed.getMonth() + 1).padStart(2, '0');
    const day = String(parsed.getDate()).padStart(2, '0');
    const hour = String(parsed.getHours()).padStart(2, '0');
    const minute = String(parsed.getMinutes()).padStart(2, '0');
    return `${year}-${month}-${day} ${hour}:${minute}`;
  };

  const loadPageData = async () => {
    loading.value = true;
    try {
      const [docsRes, merchantsRes] = await Promise.all([
        getAdminKnowledgeDocuments({
          keyword: filters.keyword || undefined,
          scopeType: filters.scopeType || undefined,
          industryCode: filters.industryCode || undefined,
          merchantId: filters.merchantId || undefined,
          isActive: filters.isActive || undefined,
        }),
        getMerchantList(),
      ]);
      documentRows.value = docsRes.data.rows;
      merchantRows.value = merchantsRes.data.rows;
    } catch (error) {
      Message.error((error as Error).message || '知识库文档加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetForm = () => {
    form.scopeType = 'global';
    form.scopeId = '';
    form.industryCode = '';
    form.title = '';
    form.content = '';
    form.tags = [];
    form.sourceType = 'manual';
    form.sourceRef = '';
    form.versionNo = 1;
    form.trustLevel = 'medium';
    form.visibility = 'internal';
    form.isActive = true;
    tagInput.value = '';
  };

  const openCreateDrawer = () => {
    editingId.value = '';
    resetForm();
    drawerVisible.value = true;
  };

  const handleHeroAction = (action: string) => {
    if (action === '新增知识文档') {
      openCreateDrawer();
      return;
    }
    if (action === '刷新列表') {
      loadPageData();
    }
  };

  const openEditDrawer = (record: AdminKnowledgeDocumentItem) => {
    editingId.value = record.id;
    form.scopeType = record.scopeType;
    form.scopeId = record.scopeId;
    form.industryCode = record.industryCode || '';
    form.title = record.title;
    form.content = record.content;
    form.tags = [...record.tags];
    form.sourceType = record.sourceType || 'manual';
    form.sourceRef = record.sourceRef || '';
    form.versionNo = record.versionNo || 1;
    form.trustLevel = record.trustLevel || 'medium';
    form.visibility = record.visibility || 'internal';
    form.isActive = record.isActive;
    tagInput.value = record.tags.join(', ');
    drawerVisible.value = true;
  };

  const closeDrawer = () => {
    drawerVisible.value = false;
    editingId.value = '';
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.scopeType = '';
    filters.industryCode = '';
    filters.merchantId = '';
    filters.isActive = '';
    loadPageData();
  };

  const saveDocument = async () => {
    if (!form.title.trim() || !form.content.trim()) {
      Message.warning('请完整填写知识标题和正文内容');
      return;
    }
    if (form.scopeType === 'industry' && !form.industryCode.trim()) {
      Message.warning('行业知识必须填写行业编码');
      return;
    }
    if (form.scopeType === 'merchant' && !form.scopeId) {
      Message.warning('商户私有知识必须选择商户');
      return;
    }
    saving.value = true;
    try {
      const payload: AdminKnowledgeDocumentPayload = {
        scopeType: form.scopeType,
        scopeId: form.scopeType === 'merchant' ? form.scopeId : '',
        industryCode:
          form.scopeType === 'industry'
            ? form.industryCode.trim().toLowerCase()
            : '',
        title: form.title.trim(),
        content: form.content.trim(),
        tags: [...parsedTags.value],
        sourceType: form.sourceType || 'manual',
        sourceRef: form.sourceRef.trim(),
        versionNo: form.versionNo || 1,
        trustLevel: form.trustLevel || 'medium',
        visibility:
          form.scopeType === 'merchant'
            ? 'merchant'
            : form.visibility || 'internal',
        isActive: form.isActive,
      };
      if (editingId.value) {
        await updateAdminKnowledgeDocument(editingId.value, payload);
      } else {
        await createAdminKnowledgeDocument(payload);
      }
      Message.success(editingId.value ? '知识文档已更新' : '知识文档已创建');
      closeDrawer();
      await loadPageData();
    } catch (error) {
      Message.error((error as Error).message || '知识文档保存失败');
    } finally {
      saving.value = false;
    }
  };

  watch(
    () => form.scopeType,
    (value) => {
      if (value !== 'merchant') {
        form.scopeId = '';
      }
      if (value !== 'industry') {
        form.industryCode = '';
      }
      if (value === 'merchant') {
        form.visibility = 'merchant';
      } else if (form.visibility === 'merchant') {
        form.visibility = 'internal';
      }
    }
  );

  onMounted(() => {
    loadPageData();
  });
</script>

<style scoped lang="less">
  .page {
    padding: 16px;
    background: var(--color-fill-2);
  }

  .section-gap {
    margin-top: 16px;
  }

  .section-card {
    margin-top: 16px;
    border-radius: 12px;
  }

  .main-cell,
  .summary-title,
  .preview-title {
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .sub-cell,
  .summary-text,
  .preview-content,
  .preview-meta,
  .preview-scope {
    margin-top: 4px;
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.6;
    word-break: break-word;
  }

  .summary-item,
  .preview-card {
    background: var(--color-fill-1);
    border-radius: 12px;
  }

  .preview-title {
    font-size: 16px;
  }

  .preview-tags {
    margin-top: 12px;
  }
</style>
