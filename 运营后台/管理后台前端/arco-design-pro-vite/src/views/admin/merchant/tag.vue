<template>
  <div class="page">
    <PageHero
      title="用户标签"
      subtitle="User Tags"
      description="集中维护用户标签、标签分组、启用状态和已覆盖用户范围。"
      primary-action="新增标签"
      :actions="['新增标签', '刷新列表']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card section-gap" title="筛选条件">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="搜索标签名称 / 标签编码"
          style="width: 280px"
          @press-enter="loadTags"
        />
        <a-input
          v-model="filters.tagGroup"
          placeholder="按标签分组筛选"
          style="width: 220px"
          @press-enter="loadTags"
        />
        <a-select
          v-model="filters.isActive"
          allow-clear
          placeholder="启用状态"
          style="width: 160px"
        >
          <a-option value="true">启用</a-option>
          <a-option value="false">停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadTags">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="标签清单">
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #tag="{ record }">
              <div class="main-cell">{{ record.tagName }}</div>
              <div class="sub-cell">{{ record.tagCode }}</div>
            </template>

            <template #group="{ record }">
              <a-tag :color="record.color || 'arcoblue'">
                {{ record.tagGroup || '未分组' }}
              </a-tag>
            </template>

            <template #coverage="{ record }">
              <div class="main-cell">{{ record.usageCount }} 位用户</div>
              <div class="sub-cell">{{ record.coverageText }}</div>
            </template>

            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'red'">
                {{ record.isActive ? '启用' : '停用' }}
              </a-tag>
            </template>

            <template #updated="{ record }">
              {{ record.updatedAtText }}
            </template>

            <template #action="{ record }">
              <a-link @click="openEditDrawer(record)">编辑</a-link>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="7">
        <a-card :bordered="false" class="section-card" title="运营摘要">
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
      :width="620"
      :title="editingId ? '编辑标签' : '新增标签'"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="drawerVisible = false"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item field="tagCode" label="标签编码">
          <a-input v-model="form.tagCode" placeholder="请输入标签编码" />
        </a-form-item>
        <a-form-item field="tagName" label="标签名称">
          <a-input v-model="form.tagName" placeholder="请输入标签名称" />
        </a-form-item>
        <a-form-item field="tagGroup" label="标签分组">
          <a-input v-model="form.tagGroup" placeholder="请输入标签分组" />
        </a-form-item>
        <a-form-item field="color" label="标签颜色">
          <a-input
            v-model="form.color"
            placeholder="例如 arcoblue / green / red"
          />
        </a-form-item>
        <a-form-item field="description" label="标签说明">
          <a-textarea
            v-model="form.description"
            :auto-size="{ minRows: 3, maxRows: 5 }"
            placeholder="请输入标签说明"
          />
        </a-form-item>
        <a-form-item field="merchantIds" label="用户 ID">
          <a-input
            v-model="merchantIdsText"
            placeholder="多个用户 ID 使用逗号分隔"
          />
        </a-form-item>
        <a-form-item field="isActive" label="启用状态">
          <a-switch v-model="form.isActive" />
        </a-form-item>
      </a-form>

      <template #footer>
        <a-space>
          <a-button @click="drawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="saveTag">
            保存
          </a-button>
        </a-space>
      </template>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type {
    MerchantTagItem,
    MerchantTagListParams,
    MerchantTagPayload,
    MetricItem,
  } from '@/api/admin';
  import {
    createAdminMerchantTag,
    getAdminMerchantTags,
    updateAdminMerchantTag,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  interface TagRow extends MerchantTagItem {
    coverageText: string;
    updatedAtText: string;
  }

  const loading = ref(false);
  const saving = ref(false);
  const drawerVisible = ref(false);
  const editingId = ref('');
  const merchantIdsText = ref('');
  const tagRows = ref<MerchantTagItem[]>([]);
  const filters = reactive<MerchantTagListParams>({
    keyword: '',
    tagGroup: '',
    isActive: '',
  });
  const form = reactive({
    tagCode: '',
    tagName: '',
    tagGroup: '',
    color: 'arcoblue',
    description: '',
    isActive: true,
  });

  function formatDateText(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  }

  function parseMerchantIds(value: string) {
    return value
      .split(/[,\uff0c]/)
      .map((item) => item.trim())
      .filter(Boolean)
      .filter((item, index, array) => array.indexOf(item) === index);
  }

  const rows = computed<TagRow[]>(() =>
    tagRows.value.map((item) => ({
      ...item,
      coverageText: (item.userNames?.length
        ? item.userNames
        : item.merchantNames
      ).length
        ? (item.userNames?.length ? item.userNames : item.merchantNames)
            .slice(0, 3)
            .join(' / ')
        : '当前未绑定用户',
      updatedAtText: formatDateText(item.updatedAt),
    }))
  );

  const metrics = computed<MetricItem[]>(() => {
    const total = tagRows.value.length;
    const activeCount = tagRows.value.filter((item) => item.isActive).length;
    const inactiveCount = total - activeCount;
    const coverageCount = tagRows.value.reduce(
      (sum, item) => sum + item.usageCount,
      0
    );

    return [
      {
        label: '标签总数',
        value: String(total),
        hint: '当前标签库中已配置的用户标签数量',
      },
      {
        label: '启用标签',
        value: String(activeCount),
        hint: '可用于用户治理与分层分析的标签数量',
      },
      {
        label: '停用标签',
        value: String(inactiveCount),
        hint: inactiveCount > 0 ? '建议清理不再使用的旧标签' : '当前无停用标签',
      },
      {
        label: '覆盖商户',
        value: String(coverageCount),
        hint: '所有标签累计覆盖的用户次数',
      },
    ];
  });

  const summaries = computed<SummaryItem[]>(() => {
    const topTag = [...tagRows.value].sort(
      (left, right) => right.usageCount - left.usageCount
    )[0];
    const emptyCoverageCount = tagRows.value.filter(
      (item) => item.usageCount <= 0
    ).length;

    return [
      {
        title: '覆盖最多标签',
        content: topTag
          ? `${topTag.tagName} 当前覆盖 ${topTag.usageCount} 位用户。`
          : '当前暂无可统计的标签数据。',
      },
      {
        title: '空覆盖标签',
        content:
          emptyCoverageCount > 0
            ? `当前有 ${emptyCoverageCount} 个标签尚未关联任何用户。`
            : '当前所有标签都已覆盖用户。',
      },
      {
        title: '分组治理',
        content: filters.tagGroup
          ? `当前正在查看标签分组 ${filters.tagGroup}。`
          : '可按标签分组持续整理运营策略与用户分层标签。',
      },
    ];
  });

  const columns = [
    { title: '标签', slotName: 'tag' },
    { title: '分组', slotName: 'group', width: 140 },
    { title: '说明', dataIndex: 'description' },
    { title: '覆盖范围', slotName: 'coverage', width: 220 },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '更新时间', slotName: 'updated', width: 160 },
    { title: '操作', slotName: 'action', width: 80 },
  ];

  const buildParams = (): MerchantTagListParams => ({
    keyword: filters.keyword?.trim() || undefined,
    tagGroup: filters.tagGroup?.trim() || undefined,
    isActive: filters.isActive || undefined,
  });

  const loadTags = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminMerchantTags(buildParams());
      tagRows.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '标签列表加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.tagGroup = '';
    filters.isActive = '';
    loadTags();
  };

  const resetForm = () => {
    editingId.value = '';
    form.tagCode = '';
    form.tagName = '';
    form.tagGroup = '';
    form.color = 'arcoblue';
    form.description = '';
    form.isActive = true;
    merchantIdsText.value = '';
  };

  const openCreateDrawer = () => {
    resetForm();
    drawerVisible.value = true;
  };

  const openEditDrawer = (record: MerchantTagItem) => {
    editingId.value = record.id;
    form.tagCode = record.tagCode;
    form.tagName = record.tagName;
    form.tagGroup = record.tagGroup;
    form.color = record.color || 'arcoblue';
    form.description = record.description || '';
    form.isActive = record.isActive;
    merchantIdsText.value = (
      record.userIds?.length ? record.userIds : record.merchantIds
    ).join(', ');
    drawerVisible.value = true;
  };

  const buildPayload = (): MerchantTagPayload => ({
    tagCode: form.tagCode.trim(),
    tagName: form.tagName.trim(),
    tagGroup: form.tagGroup.trim(),
    color: form.color.trim() || 'arcoblue',
    description: form.description.trim(),
    userIds: parseMerchantIds(merchantIdsText.value),
    merchantIds: parseMerchantIds(merchantIdsText.value),
    isActive: form.isActive,
  });

  const saveTag = async () => {
    const payload = buildPayload();
    if (!payload.tagCode) {
      Message.warning('请填写标签编码');
      return;
    }
    if (!payload.tagName) {
      Message.warning('请填写标签名称');
      return;
    }

    saving.value = true;
    try {
      if (editingId.value) {
        await updateAdminMerchantTag(editingId.value, payload);
        Message.success('标签已更新');
      } else {
        await createAdminMerchantTag(payload);
        Message.success('标签已创建');
      }
      drawerVisible.value = false;
      await loadTags();
    } catch (error) {
      Message.error((error as Error).message || '标签保存失败');
    } finally {
      saving.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '新增标签') {
      openCreateDrawer();
      return;
    }
    if (action === '刷新列表') {
      loadTags();
    }
  };

  onMounted(() => {
    loadTags();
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
    border-radius: 12px;
  }

  .main-cell {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .sub-cell {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .summary-item + .summary-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .summary-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .summary-text {
    margin-top: 6px;
    color: var(--color-text-2);
    line-height: 1.7;
  }
</style>
