<template>
  <div class="page">
    <PageHero
      title="商户账单"
      subtitle="Billing Ledger"
      description="查看各用户（商户）的套餐开通记录、有效期与状态，并为用户开通新套餐。到期记录将高亮提示。"
      primary-action="刷新"
      :actions="['刷新', '开通套餐']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card" title="筛选">
      <a-space wrap size="large">
        <a-input
          v-model="merchantId"
          placeholder="按用户 ID 筛选"
          allow-clear
          style="width: 240px"
          @press-enter="loadLedger"
        />
        <a-select
          v-model="status"
          placeholder="套餐状态"
          allow-clear
          style="width: 160px"
          @change="loadLedger"
        >
          <a-option value="active">有效</a-option>
          <a-option value="pending">待生效</a-option>
          <a-option value="expired">已过期</a-option>
          <a-option value="inactive">已停用</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadLedger">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-card :bordered="false" class="section-card" title="套餐账单">
      <a-table
        :bordered="false"
        :columns="columns"
        :data="rows"
        :loading="loading"
        row-key="id"
        :pagination="{ pageSize: 10, showTotal: true }"
      >
        <template #merchant="{ record }">
          <div class="main-cell">{{ record.merchantName || '-' }}</div>
          <div class="sub-cell">{{ record.merchantId || '-' }}</div>
        </template>
        <template #plan="{ record }">
          <div class="main-cell">
            <a-tag :color="planTagColor(record)" class="plan-code-tag">
              {{ record.planCode || '-' }}
            </a-tag>
            {{ record.planName || '-' }}
          </div>
          <div class="sub-cell">最多绑定 {{ record.maxShopCount ?? 0 }} 家店铺</div>
        </template>
        <template #status="{ record }">
          <a-tag :color="getStatusColor(record.status)">
            {{ formatStatus(record.status) }}
          </a-tag>
        </template>
        <template #period="{ record }">
          <div class="main-cell" :class="{ 'expired-text': isExpired(record) }">
            {{ formatDateText(record.startedAt) }} ~ {{ formatDateText(record.expiredAt) }}
          </div>
          <div class="sub-cell" v-if="isExpired(record)">已到期</div>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:visible="createDrawerVisible"
      title="开通套餐"
      :width="480"
      :footer="false"
      :modal-style="{ borderRadius: '14px' }"
    >
      <a-form :model="createForm" layout="vertical">
        <a-form-item field="merchantId" label="用户 ID" required>
          <a-input v-model="createForm.merchantId" placeholder="用户（商户）ID" />
        </a-form-item>
        <a-form-item field="planId" label="套餐" required>
          <a-select
            v-model="createForm.planId"
            placeholder="选择套餐"
            :loading="planLoading"
          >
            <a-option
              v-for="plan in planOptions"
              :key="plan.id"
              :value="plan.id"
            >
              {{ plan.planName }}（{{ plan.planCode }}）
            </a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="status" label="状态">
          <a-select v-model="createForm.status">
            <a-option value="active">有效</a-option>
            <a-option value="pending">待生效</a-option>
          </a-select>
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item field="startedAt" label="开始日期" required>
              <a-date-picker
                v-model="createForm.startedAt"
                style="width: 100%"
              />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="expiredAt" label="到期日期" required>
              <a-date-picker
                v-model="createForm.expiredAt"
                style="width: 100%"
              />
            </a-form-item>
          </a-col>
        </a-row>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="createDrawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="creating" @click="saveCreate">
            开通
          </a-button>
        </a-space>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type { MerchantPlanItem, MetricItem, PagePermissionPlan } from '@/api/admin';
  import {
    createAdminMerchantPlan,
    getAdminMerchantPlans,
    getAdminPagePermissionPlans,
  } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const loading = ref(false);
  const rows = ref<MerchantPlanItem[]>([]);
  const merchantId = ref('');
  const status = ref('');

  const createDrawerVisible = ref(false);
  const creating = ref(false);
  const planOptions = ref<PagePermissionPlan[]>([]);
  const planLoading = ref(false);

  const createForm = reactive({
    merchantId: '',
    planId: '',
    status: 'active',
    startedAt: '',
    expiredAt: '',
  });

  const columns = [
    { title: '用户（商户）', slotName: 'merchant', width: 220 },
    { title: '套餐', slotName: 'plan', width: 240 },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '有效期', slotName: 'period' },
  ];

  const planKey = (item: {
    planLevel?: string;
    planCode?: string;
    planName?: string;
  }) => {
    const k = `${item.planLevel || ''} ${item.planCode || ''} ${item.planName || ''}`.toLowerCase();
    if (k.includes('ultra') || k.includes('enterprise')) return 'ultra';
    if (k.includes('max') || k.includes('standard')) return 'max';
    return 'pro';
  };

  const planTagColor = (item: {
    planLevel?: string;
    planCode?: string;
    planName?: string;
  }) => {
    const key = planKey(item);
    if (key === 'ultra') return 'gold';
    if (key === 'max') return 'purple';
    return 'arcoblue';
  };

  const formatStatus = (value?: string) => {
    if (value === 'active') return '有效';
    if (value === 'pending') return '待生效';
    if (value === 'expired') return '已过期';
    if (value === 'inactive') return '已停用';
    return value || '-';
  };

  const getStatusColor = (value?: string) => {
    if (value === 'active') return 'green';
    if (value === 'pending') return 'gold';
    if (value === 'expired') return 'red';
    return 'gray';
  };

  const formatDateText = (value?: string) => {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD') : value;
  };

  const isExpired = (record: MerchantPlanItem) =>
    !!record.expiredAt &&
    dayjs(record.expiredAt).isBefore(dayjs(), 'day');

  const metrics = computed<MetricItem[]>(() => {
    const list = rows.value;
    const active = list.filter((r) => r.status === 'active');
    const expired = list.filter((r) => isExpired(r));
    const merchants = new Set(list.map((r) => r.merchantId));
    return [
      {
        label: '套餐记录',
        value: String(list.length),
        hint: '当前筛选范围内的套餐账单行',
      },
      {
        label: '有效套餐',
        value: String(active.length),
        hint: '状态为「有效」的套餐',
      },
      {
        label: '覆盖用户数',
        value: String(merchants.size),
        hint: '当前筛选范围内拥有套餐的用户（商户）数',
      },
      {
        label: '已到期',
        value: String(expired.length),
        hint: '到期时间早于今天的套餐，建议及时续费',
      },
    ];
  });

  const loadLedger = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminMerchantPlans({
        merchantId: merchantId.value.trim() || undefined,
        status: status.value || undefined,
      });
      rows.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '套餐账单加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    merchantId.value = '';
    status.value = '';
    loadLedger();
  };

  const loadPlanOptions = async () => {
    planLoading.value = true;
    try {
      const { data } = await getAdminPagePermissionPlans();
      planOptions.value = (data.rows || []).filter((p) => p.isActive);
    } catch (error) {
      Message.error((error as Error).message || '套餐列表加载失败');
    } finally {
      planLoading.value = false;
    }
  };

  const openCreateDrawer = async () => {
    Object.assign(createForm, {
      merchantId: '',
      planId: '',
      status: 'active',
      startedAt: dayjs().format('YYYY-MM-DD'),
      expiredAt: dayjs().add(1, 'year').format('YYYY-MM-DD'),
    });
    await loadPlanOptions();
    createDrawerVisible.value = true;
  };

  const saveCreate = async () => {
    if (!createForm.merchantId.trim()) {
      Message.warning('请填写用户 ID');
      return;
    }
    if (!createForm.planId) {
      Message.warning('请选择套餐');
      return;
    }
    if (!createForm.startedAt || !createForm.expiredAt) {
      Message.warning('请选择开始与到期日期');
      return;
    }
    creating.value = true;
    try {
      await createAdminMerchantPlan({
        merchantId: createForm.merchantId.trim(),
        planId: createForm.planId,
        status: createForm.status,
        startedAt: createForm.startedAt,
        expiredAt: createForm.expiredAt,
      });
      Message.success('套餐已开通');
      createDrawerVisible.value = false;
      await loadLedger();
    } catch (error) {
      Message.error((error as Error).message || '开通套餐失败');
    } finally {
      creating.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新') {
      loadLedger();
      return;
    }
    if (action === '开通套餐') {
      openCreateDrawer();
    }
  };

  onMounted(() => {
    loadLedger();
  });
</script>

<style scoped lang="less">
  .page {
    padding: 16px;
    background: var(--color-fill-2);
  }

  .section-card {
    margin-top: 16px;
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

  .plan-code-tag {
    margin-right: 4px;
  }

  .expired-text {
    color: rgb(var(--red-6));
  }

  .action-row {
    margin-top: 8px;
    display: flex;
    justify-content: flex-end;
  }
</style>
