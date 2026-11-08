<template>
  <div class="page">
    <PageHero
      title="用户详情"
      subtitle="User Detail"
      :description="heroDescription"
      :extra="heroExtra"
      primary-action="刷新详情"
      :actions="['刷新详情', '查看店铺']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="15">
        <a-card :bordered="false" class="section-card" title="用户资料">
          <a-spin :loading="loading" style="width: 100%">
            <a-descriptions
              :column="2"
              bordered
              size="large"
              :label-style="{ width: '120px' }"
            >
              <a-descriptions-item label="用户显示名称">
                {{ merchant?.merchantName || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="用户编号">
                {{ merchant?.merchantNo || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="当前状态">
                <a-tag :color="merchantStatusColor">
                  {{ merchantStatusText }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item label="账号联系人">
                {{ ownerName }}
              </a-descriptions-item>
              <a-descriptions-item label="联系电话">
                {{ ownerPhone }}
              </a-descriptions-item>
              <a-descriptions-item label="更新时间">
                {{ formatDateText(merchant?.updatedAt) }}
              </a-descriptions-item>
            </a-descriptions>
          </a-spin>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="资料维护说明"
        >
          <a-alert type="info">
            当前平台按单账号模型运行，用户名称、商户名称、店铺名称等基础资料由用户在客户端自行维护，管理后台仅展示同步结果，不再作为主编辑入口。
          </a-alert>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="用户店铺"
        >
          <a-table
            :bordered="false"
            :columns="shopColumns"
            :data="shopRows"
            :pagination="{ pageSize: 6 }"
            row-key="id"
            :loading="loading"
          >
            <template #shop="{ record }">
              <div class="main-cell">{{ record.shopName }}</div>
              <div class="sub-cell">{{ record.jdShopId }}</div>
            </template>

            <template #status="{ record }">
              <a-space>
                <a-tag :color="record.statusColor">{{
                  record.statusText
                }}</a-tag>
                <a-tag :color="record.bindColor">{{ record.bindText }}</a-tag>
              </a-space>
            </template>

            <template #updated="{ record }">
              {{ formatDateText(record.updatedAt) }}
            </template>
          </a-table>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="9">
        <a-card :bordered="false" class="section-card" title="套餐信息">
          <a-empty v-if="!plan" description="当前未配置套餐" />
          <template v-else>
            <div class="main-cell">{{ plan.planName || plan.planCode }}</div>
            <div class="sub-cell">
              最多绑定 {{ plan.maxShopCount }} 家店铺
            </div>
            <div class="detail-block">
              <div class="detail-row">
                <span>状态</span>
                <span>{{ mapPlanStatus(plan.status) }}</span>
              </div>
              <div class="detail-row">
                <span>开始时间</span>
                <span>{{ formatDateText(plan.startedAt) }}</span>
              </div>
              <div class="detail-row">
                <span>到期时间</span>
                <span>{{ formatDateText(plan.expiredAt) }}</span>
              </div>
            </div>
          </template>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="运营提醒"
        >
          <a-space direction="vertical" fill :size="12">
            <div
              v-for="item in reminders"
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
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type {
    MerchantDetailResponse,
    MerchantPlanItem,
    MerchantShopItem,
    MetricItem,
  } from '@/api/admin';
  import { getMerchantDetail } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface ReminderItem {
    title: string;
    content: string;
  }

  interface ShopRow extends MerchantShopItem {
    statusText: string;
    statusColor: string;
    bindText: string;
    bindColor: string;
  }

  const route = useRoute();
  const router = useRouter();
  const loading = ref(false);
  const detail = ref<MerchantDetailResponse | null>(null);

  function fallbackText(...values: Array<string | undefined>) {
    return values.find((item) => item && item.trim()) || '-';
  }

  function formatDateText(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  }

  function mapMerchantStatus(status: string) {
    return status === 'active' ? '正常' : '停用';
  }

  function mapPlanStatus(status: string) {
    if (status === 'active') return '生效中';
    if (status === 'expired') return '已到期';
    if (status === 'disabled') return '已停用';
    return status || '-';
  }

  function mapShopStatus(status: string) {
    return status === 'active' ? '正常' : '停用';
  }

  function mapBindStatus(status: string) {
    return status === 'bound' ? '已绑定' : '未绑定';
  }

  const merchantId = computed(() => String(route.params.id || ''));
  const merchant = computed(() => detail.value?.merchant || null);
  const plan = computed<MerchantPlanItem | null>(
    () => detail.value?.plan || null
  );

  const heroDescription = computed(() =>
    merchant.value
      ? `查看 ${merchant.value.merchantName} 的账号资料、套餐状态和已同步店铺。`
      : '查看用户基础资料、套餐状态和店铺同步情况。'
  );

  const heroExtra = computed(() =>
    merchant.value ? `用户编号：${merchant.value.merchantNo}` : ''
  );

  const ownerName = computed(() =>
    fallbackText(
      merchant.value?.ownerDisplayName,
      merchant.value?.contactName,
      merchant.value?.ownerUsername
    )
  );

  const ownerPhone = computed(() =>
    fallbackText(merchant.value?.ownerPhone, merchant.value?.contactPhone)
  );

  const merchantStatusText = computed(() =>
    mapMerchantStatus(merchant.value?.status || '')
  );

  const merchantStatusColor = computed(() =>
    merchant.value?.status === 'active' ? 'green' : 'red'
  );

  const metrics = computed<MetricItem[]>(() => {
    const summary = detail.value?.summary || {};
    const shops = detail.value?.shops || [];

    return [
      {
        label: '店铺总数',
        value: String(summary.shopCount ?? shops.length),
        hint: '当前用户名下已同步的京东店铺数量',
      },
      {
        label: '活跃店铺',
        value: String(summary.activeShopCount ?? 0),
        hint: '反映当前可正常运营的店铺覆盖情况',
      },
      {
        label: '已绑定店铺',
        value: String(summary.boundShopCount ?? 0),
        hint: '已完成账号绑定关系的店铺数量',
      },
      {
        label: '套餐上限',
        value: String(plan.value?.maxShopCount ?? 0),
        hint: plan.value
          ? `${plan.value.planName} 当前可绑定店铺上限`
          : '尚未配置套餐',
      },
    ];
  });

  const reminders = computed<ReminderItem[]>(() => {
    const shops = detail.value?.shops || [];
    const inactiveShops = shops.filter(
      (item) => item.status !== 'active'
    ).length;
    const unboundShops = shops.filter(
      (item) => item.bindStatus !== 'bound'
    ).length;

    return [
      {
        title: '套餐状态',
        content: plan.value
          ? `${plan.value.planName} 当前状态为 ${mapPlanStatus(
              plan.value.status
            )}。`
          : '当前用户尚未配置套餐，建议尽快核对订阅信息。',
      },
      {
        title: '店铺风险',
        content:
          inactiveShops > 0
            ? `当前有 ${inactiveShops} 家店铺不是活跃状态，建议排查授权与可用性。`
            : '当前所有店铺均处于活跃状态。',
      },
      {
        title: '绑定完整性',
        content:
          unboundShops > 0
            ? `当前仍有 ${unboundShops} 家店铺未完成绑定。`
            : '当前店铺绑定关系完整。',
      },
    ];
  });

  const shopColumns = [
    { title: '店铺', slotName: 'shop' },
    { title: '店铺类型', dataIndex: 'shopType', width: 120 },
    { title: '状态', slotName: 'status', width: 180 },
    { title: '更新时间', slotName: 'updated', width: 160 },
  ];

  const shopRows = computed<ShopRow[]>(() =>
    (detail.value?.shops || []).map((item) => ({
      ...item,
      statusText: mapShopStatus(item.status),
      statusColor: item.status === 'active' ? 'green' : 'red',
      bindText: mapBindStatus(item.bindStatus),
      bindColor: item.bindStatus === 'bound' ? 'arcoblue' : 'orange',
    }))
  );

  const loadMerchantDetail = async () => {
    if (!merchantId.value) {
      Message.error('缺少用户 ID');
      return;
    }

    loading.value = true;
    try {
      const { data } = await getMerchantDetail(merchantId.value);
      detail.value = data;
    } catch (error) {
      Message.error((error as Error).message || '用户详情加载失败');
    } finally {
      loading.value = false;
    }
  };

  const goToMerchantStore = () => {
    router.push({
      name: 'MerchantStore',
      query: { merchantId: merchantId.value },
    });
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新详情') {
      loadMerchantDetail();
      return;
    }
    if (action === '查看店铺') {
      goToMerchantStore();
    }
  };

  onMounted(() => {
    loadMerchantDetail();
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

  .detail-block {
    margin-top: 16px;
  }

  .detail-row {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 0;
    color: var(--color-text-2);
    border-bottom: 1px solid var(--color-neutral-3);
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
