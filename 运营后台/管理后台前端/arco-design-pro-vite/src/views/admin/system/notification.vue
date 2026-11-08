<template>
  <div class="page">
    <PageHero
      title="通知模板"
      subtitle="Notification Templates"
      description="维护站内消息、邮件与 Webhook 模板，当前优先落地后台模板治理 MVP，覆盖模板筛选、新增、编辑和启停管理。"
      primary-action="新增模板"
      :actions="['新增模板', '刷新列表']"
      @action-click="handleHeroAction"
    />
    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选条件">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="模板编码 / 名称 / 事件编码"
          style="width: 240px"
          @press-enter="loadTemplates"
        />
        <a-select
          v-model="filters.channel"
          allow-clear
          placeholder="渠道"
          style="width: 180px"
        >
          <a-option v-for="item in channelOptions" :key="item" :value="item">{{
            formatChannel(item)
          }}</a-option>
        </a-select>
        <a-input
          v-model="filters.eventCode"
          placeholder="事件编码，如 ticket_created"
          style="width: 220px"
          @press-enter="loadTemplates"
        />
        <a-select
          v-model="filters.isActive"
          allow-clear
          placeholder="启用状态"
          style="width: 140px"
        >
          <a-option value="true">启用</a-option>
          <a-option value="false">停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadTemplates"
          >查询</a-button
        >
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="模板列表">
          <template #extra>
            <a-space>
              <a-button type="primary" size="small" @click="openCreateDrawer"
                >新增模板</a-button
              >
              <a-button size="small" @click="loadTemplates">刷新</a-button>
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
            <template #template="{ record }">
              <div class="main-cell">{{ record.templateName }}</div>
              <div class="sub-cell"
                >{{ record.templateCode }} / {{ record.eventCode }}</div
              >
            </template>
            <template #channel="{ record }">
              <a-tag :color="getChannelColor(record.channel)">{{
                formatChannel(record.channel)
              }}</a-tag>
            </template>
            <template #variables="{ record }">
              <a-space wrap>
                <a-tag
                  v-for="item in record.variablesJson"
                  :key="`${record.id}-${item}`"
                  >{{ item }}</a-tag
                >
                <span v-if="!record.variablesJson.length" class="sub-cell"
                  >无变量</span
                >
              </a-space>
            </template>
            <template #status="{ record }">
              <a-tag :color="record.isActive ? 'green' : 'gray'">{{
                record.isActive ? '启用' : '停用'
              }}</a-tag>
            </template>
            <template #updated="{ record }">
              <div class="main-cell">{{ record.updatedAt || '-' }}</div>
              <div class="sub-cell">创建于 {{ record.createdAt || '-' }}</div>
            </template>
            <template #action="{ record }">
              <a-link @click="openEditDrawer(record)">编辑</a-link>
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="7">
        <a-card :bordered="false" class="section-card" title="治理摘要">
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
      :width="720"
      unmount-on-close
      :title="editingId ? '编辑通知模板' : '新增通知模板'"
      :modal-style="{ borderRadius: '14px' }"
      @cancel="closeDrawer"
    >
      <a-space direction="vertical" fill>
        <a-input
          v-model="form.templateCode"
          placeholder="模板编码，如 ticket_created_in_app"
        />
        <a-input v-model="form.templateName" placeholder="模板名称" />
        <a-input
          v-model="form.eventCode"
          placeholder="事件编码，如 ticket_created"
        />
        <a-select v-model="form.channel" placeholder="选择通知渠道">
          <a-option v-for="item in channelOptions" :key="item" :value="item">{{
            formatChannel(item)
          }}</a-option>
        </a-select>
        <a-input v-model="form.titleTemplate" placeholder="标题模板，可为空" />
        <a-textarea
          v-model="form.contentTemplate"
          :auto-size="{ minRows: 4, maxRows: 8 }"
          placeholder="内容模板，例如：工单 {ticketNo} 已创建，请及时处理。"
        />
        <a-textarea
          v-model="variablesText"
          :auto-size="{ minRows: 3, maxRows: 6 }"
          placeholder="变量占位符，支持逗号或换行分隔，例如：{ticketNo}, {shopName}"
        />
        <a-switch
          v-model="form.isActive"
          checked-text="启用"
          unchecked-text="停用"
        />

        <a-card :bordered="false" class="preview-card" title="预览">
          <div class="preview-title">{{
            form.titleTemplate.trim() || '未设置标题模板'
          }}</div>
          <div class="preview-content">{{
            form.contentTemplate.trim() || '未设置内容模板'
          }}</div>
          <div class="preview-vars">
            <a-tag v-for="item in parsedVariables" :key="item">{{
              item
            }}</a-tag>
            <span v-if="!parsedVariables.length" class="sub-cell"
              >当前未配置变量占位符</span
            >
          </div>
        </a-card>

        <a-button type="primary" :loading="saving" @click="saveTemplate">
          {{ editingId ? '保存修改' : '创建模板' }}
        </a-button>
      </a-space>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type {
    MetricItem,
    NotificationTemplateItem,
    NotificationTemplatePayload,
  } from '@/api/admin';
  import {
    createAdminNotificationTemplate,
    getAdminNotificationTemplates,
    updateAdminNotificationTemplate,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  const channelOptions = ['in_app', 'email', 'sms', 'webhook'];

  const loading = ref(false);
  const saving = ref(false);
  const drawerVisible = ref(false);
  const editingId = ref('');
  const templateRows = ref<NotificationTemplateItem[]>([]);
  const variablesText = ref('');

  const filters = reactive({
    keyword: '',
    channel: '',
    eventCode: '',
    isActive: '',
  });

  const form = reactive<NotificationTemplatePayload>({
    templateCode: '',
    templateName: '',
    eventCode: '',
    channel: 'in_app',
    titleTemplate: '',
    contentTemplate: '',
    variablesJson: [],
    isActive: true,
  });

  const columns = [
    { title: '模板', slotName: 'template' },
    { title: '渠道', slotName: 'channel', width: 120 },
    { title: '变量占位符', slotName: 'variables', width: 240 },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '更新时间', slotName: 'updated', width: 180 },
    { title: '操作', slotName: 'action', width: 80 },
  ];

  const rows = computed(() => templateRows.value);

  const parsedVariables = computed(() =>
    variablesText.value
      .split(/[\n,，]/)
      .map((item) => item.trim())
      .filter(Boolean)
  );

  const formatChannel = (value: string) => {
    switch (value) {
      case 'in_app':
        return '站内信';
      case 'email':
        return '邮件';
      case 'sms':
        return '短信';
      case 'webhook':
        return 'Webhook';
      default:
        return value || '-';
    }
  };

  const getChannelColor = (value: string) => {
    switch (value) {
      case 'in_app':
        return 'arcoblue';
      case 'email':
        return 'green';
      case 'sms':
        return 'orange';
      case 'webhook':
        return 'purple';
      default:
        return 'gray';
    }
  };

  const metrics = computed<MetricItem[]>(() => {
    const activeCount = templateRows.value.filter(
      (item) => item.isActive
    ).length;
    const channelCount = new Set(
      templateRows.value.map((item) => item.channel).filter(Boolean)
    ).size;
    const eventCount = new Set(
      templateRows.value.map((item) => item.eventCode).filter(Boolean)
    ).size;
    const variableCount = templateRows.value.reduce(
      (sum, item) => sum + item.variablesJson.length,
      0
    );
    return [
      {
        label: '模板总数',
        value: String(templateRows.value.length),
        hint: `当前启用 ${activeCount} 个`,
      },
      {
        label: '通知渠道',
        value: String(channelCount),
        hint: '按当前筛选结果去重统计',
      },
      {
        label: '事件编码',
        value: String(eventCount),
        hint: '用于衡量业务触发覆盖度',
      },
      {
        label: '变量占位符',
        value: String(variableCount),
        hint: '模板变量总数，便于识别复杂度',
      },
    ];
  });

  const summaries = computed<SummaryItem[]>(() => {
    const latest = templateRows.value[0];
    const inactiveRows = templateRows.value.filter((item) => !item.isActive);
    const channelMap = channelOptions
      .map(
        (item) =>
          `${formatChannel(item)} ${
            templateRows.value.filter((row) => row.channel === item).length
          } 个`
      )
      .join(' / ');
    return [
      {
        title: '最新模板',
        content: latest
          ? `${latest.templateName}，渠道 ${formatChannel(
              latest.channel
            )}，更新时间 ${latest.updatedAt}。`
          : '当前暂无通知模板数据。',
      },
      {
        title: '渠道分布',
        content: channelMap || '当前暂无可统计的渠道分布。',
      },
      {
        title: '停用提醒',
        content: inactiveRows.length
          ? `当前有 ${inactiveRows.length} 个模板处于停用状态，发布前建议逐项确认。`
          : '当前所有模板均处于启用状态。',
      },
      {
        title: '当前范围',
        content:
          '本页先覆盖模板治理 MVP，测试发送、投递链路和通知中心仍待后续后端能力继续补齐。',
      },
    ];
  });

  const loadTemplates = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminNotificationTemplates({
        keyword: filters.keyword || undefined,
        channel: filters.channel || undefined,
        eventCode: filters.eventCode || undefined,
        isActive: filters.isActive || undefined,
      });
      templateRows.value = data.rows;
    } catch (error) {
      Message.error((error as Error).message || '通知模板加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetForm = () => {
    form.templateCode = '';
    form.templateName = '';
    form.eventCode = '';
    form.channel = 'in_app';
    form.titleTemplate = '';
    form.contentTemplate = '';
    form.variablesJson = [];
    form.isActive = true;
    variablesText.value = '';
  };

  const openCreateDrawer = () => {
    editingId.value = '';
    resetForm();
    drawerVisible.value = true;
  };

  const handleHeroAction = (action: string) => {
    if (action === '新增模板') {
      openCreateDrawer();
      return;
    }
    if (action === '刷新列表') {
      loadTemplates();
    }
  };

  const openEditDrawer = (record: NotificationTemplateItem) => {
    editingId.value = record.id;
    form.templateCode = record.templateCode;
    form.templateName = record.templateName;
    form.eventCode = record.eventCode;
    form.channel = record.channel;
    form.titleTemplate = record.titleTemplate;
    form.contentTemplate = record.contentTemplate;
    form.variablesJson = [...record.variablesJson];
    form.isActive = record.isActive;
    variablesText.value = record.variablesJson.join('\n');
    drawerVisible.value = true;
  };

  const closeDrawer = () => {
    drawerVisible.value = false;
    editingId.value = '';
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.channel = '';
    filters.eventCode = '';
    filters.isActive = '';
    loadTemplates();
  };

  const saveTemplate = async () => {
    if (
      !form.templateCode.trim() ||
      !form.templateName.trim() ||
      !form.eventCode.trim() ||
      !form.channel
    ) {
      Message.warning('请完整填写模板编码、模板名称、事件编码和渠道');
      return;
    }
    if (!form.contentTemplate.trim()) {
      Message.warning('请填写内容模板');
      return;
    }
    saving.value = true;
    try {
      const payload: NotificationTemplatePayload = {
        templateCode: form.templateCode.trim(),
        templateName: form.templateName.trim(),
        eventCode: form.eventCode.trim(),
        channel: form.channel,
        titleTemplate: form.titleTemplate.trim(),
        contentTemplate: form.contentTemplate.trim(),
        variablesJson: parsedVariables.value,
        isActive: form.isActive,
      };
      if (editingId.value) {
        await updateAdminNotificationTemplate(editingId.value, payload);
      } else {
        await createAdminNotificationTemplate(payload);
      }
      Message.success(editingId.value ? '通知模板已更新' : '通知模板已创建');
      closeDrawer();
      await loadTemplates();
    } catch (error) {
      Message.error((error as Error).message || '通知模板保存失败');
    } finally {
      saving.value = false;
    }
  };

  onMounted(() => {
    loadTemplates();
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
  .preview-content {
    margin-top: 4px;
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.6;
    word-break: break-word;
  }

  .summary-item + .summary-item {
    padding-top: 12px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .preview-card {
    background: var(--color-fill-1);
    border-radius: 12px;
  }

  .preview-vars {
    margin-top: 12px;
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
