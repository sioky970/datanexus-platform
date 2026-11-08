<template>
  <div class="page">
    <PageHero
      title="用户店铺"
      subtitle="User Shops"
      :description="heroDescription"
      primary-action="刷新列表"
      :actions="['刷新列表', '返回用户管理']"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-card :bordered="false" class="section-card section-gap" title="筛选条件">
      <a-space wrap size="large">
        <a-input
          v-model="filters.keyword"
          placeholder="搜索店铺名称 / 店铺 ID / 用户名称"
          style="width: 300px"
          @press-enter="loadShops"
        />
        <a-select
          v-model="filters.status"
          allow-clear
          placeholder="店铺状态"
          style="width: 160px"
        >
          <a-option value="active">正常</a-option>
          <a-option value="disabled">停用</a-option>
        </a-select>
        <a-select
          v-model="filters.bindStatus"
          allow-clear
          placeholder="绑定状态"
          style="width: 160px"
        >
          <a-option value="bound">已绑定</a-option>
          <a-option value="unbound">未绑定</a-option>
        </a-select>
        <a-button type="primary" :loading="loading" @click="loadShops">
          查询
        </a-button>
        <a-button @click="resetFilters">重置</a-button>
      </a-space>
    </a-card>

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="17">
        <a-card :bordered="false" class="section-card" title="店铺清单">
          <a-table
            :bordered="false"
            :columns="columns"
            :data="rows"
            :pagination="{ pageSize: 8 }"
            row-key="id"
            :loading="loading"
          >
            <template #shop="{ record }">
              <div class="main-cell">{{ record.shopName }}</div>
              <div class="sub-cell">{{ record.jdShopId }}</div>
            </template>

            <template #merchant="{ record }">
              <div class="main-cell">{{ record.merchantName }}</div>
              <div class="sub-cell">{{ record.merchantNo }}</div>
            </template>

            <template #plan="{ record }">
              <div class="main-cell">{{ record.planName }}</div>
              <div class="sub-cell">{{ record.shopTypeText }}</div>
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
              {{ record.updatedAtText }}
            </template>

            <template #action="{ record }">
              <a-space>
                <a-link @click="openEditDrawer(record)">编辑</a-link>
                <a-link
                  @click="
                    goToMerchantDetail(record.userId || record.merchantId)
                  "
                >
                  查看用户
                </a-link>
              </a-space>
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
      :width="560"
      title="编辑店铺"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="drawerVisible = false"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item field="shopName" label="店铺名称">
          <a-input v-model="form.shopName" placeholder="请输入店铺名称" />
        </a-form-item>
        <a-form-item field="shopType" label="店铺类型">
          <a-input v-model="form.shopType" placeholder="请输入店铺类型" />
        </a-form-item>
        <a-form-item field="status" label="店铺状态">
          <a-select v-model="form.status" placeholder="请选择店铺状态">
            <a-option value="active">正常</a-option>
            <a-option value="disabled">停用</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="bindStatus" label="绑定状态">
          <a-select v-model="form.bindStatus" placeholder="请选择绑定状态">
            <a-option value="bound">已绑定</a-option>
            <a-option value="unbound">未绑定</a-option>
          </a-select>
        </a-form-item>
      </a-form>

      <template #footer>
        <a-space>
          <a-button @click="drawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="saveShop">
            保存
          </a-button>
        </a-space>
      </template>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type {
    AdminShopItem,
    AdminShopListParams,
    MetricItem,
  } from '@/api/admin';
  import { getAdminShopList, updateAdminShop } from '@/api/admin';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface SummaryItem {
    title: string;
    content: string;
  }

  interface ShopRow extends AdminShopItem {
    statusText: string;
    statusColor: string;
    bindText: string;
    bindColor: string;
    planName: string;
    shopTypeText: string;
    updatedAtText: string;
  }

  const route = useRoute();
  const router = useRouter();
  const loading = ref(false);
  const saving = ref(false);
  const drawerVisible = ref(false);
  const editingId = ref('');
  const shopRows = ref<AdminShopItem[]>([]);
  const filters = reactive<AdminShopListParams>({
    merchantId: '',
    keyword: '',
    status: '',
    bindStatus: '',
  });
  const form = reactive({
    shopName: '',
    shopType: '',
    status: 'active',
    bindStatus: 'bound',
  });

  const merchantId = computed(() => String(route.query.merchantId || ''));

  function formatDateText(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  }

  function mapShopStatus(status: string) {
    return status === 'active' ? '正常' : '停用';
  }

  function mapBindStatus(status: string) {
    return status === 'bound' ? '已绑定' : '未绑定';
  }

  function mapShopType(type: string) {
    if (!type) return '-';
    if (type === 'flagship') return '旗舰店';
    if (type === 'franchise') return '专卖店';
    if (type === 'marketplace') return '平台店';
    return type;
  }

  function fallbackPlanName(item: AdminShopItem) {
    return item.currentPlanName || item.currentPlanCode || '未配置套餐';
  }

  const heroDescription = computed(() =>
    merchantId.value
      ? `当前按用户 ID ${merchantId.value} 查看京东店铺同步情况。`
      : '集中查看用户名下京东店铺、绑定状态和套餐归属。'
  );

  const columns = [
    { title: '店铺', slotName: 'shop' },
    { title: '所属用户', slotName: 'merchant', width: 180 },
    { title: '套餐 / 类型', slotName: 'plan', width: 180 },
    { title: '状态', slotName: 'status', width: 180 },
    { title: '更新时间', slotName: 'updated', width: 160 },
    { title: '操作', slotName: 'action', width: 140 },
  ];

  const rows = computed<ShopRow[]>(() =>
    shopRows.value.map((item) => ({
      ...item,
      statusText: mapShopStatus(item.status),
      statusColor: item.status === 'active' ? 'green' : 'red',
      bindText: mapBindStatus(item.bindStatus),
      bindColor: item.bindStatus === 'bound' ? 'arcoblue' : 'orange',
      planName: fallbackPlanName(item),
      shopTypeText: mapShopType(item.shopType),
      updatedAtText: formatDateText(item.updatedAt),
    }))
  );

  const metrics = computed<MetricItem[]>(() => {
    const total = shopRows.value.length;
    const activeCount = shopRows.value.filter(
      (item) => item.status === 'active'
    ).length;
    const boundCount = shopRows.value.filter(
      (item) => item.bindStatus === 'bound'
    ).length;
    const unboundCount = total - boundCount;

    return [
      {
        label: '店铺总数',
        value: String(total),
        hint: '当前筛选条件下命中的店铺数量',
      },
      {
        label: '活跃店铺',
        value: String(activeCount),
        hint: '可正常运营的店铺数量',
      },
      {
        label: '已绑定店铺',
        value: String(boundCount),
        hint: '已建立用户绑定关系的店铺数量',
      },
      {
        label: '未绑定店铺',
        value: String(unboundCount),
        hint: unboundCount > 0 ? '仍需补齐绑定关系' : '绑定关系完整',
      },
    ];
  });

  const summaries = computed<SummaryItem[]>(() => {
    const topMerchant = [...shopRows.value].sort((left, right) =>
      left.merchantName.localeCompare(right.merchantName)
    )[0];
    const inactiveCount = shopRows.value.filter(
      (item) => item.status !== 'active'
    ).length;
    const unboundCount = shopRows.value.filter(
      (item) => item.bindStatus !== 'bound'
    ).length;
    let merchantContext = '当前暂无店铺数据。';
    if (merchantId.value) {
      merchantContext = `当前已锁定用户 ${merchantId.value}，便于直接核对该用户名下店铺。`;
    } else if (topMerchant) {
      merchantContext =
        '当前结果覆盖多个用户，可继续按用户 ID 或关键词收口范围。';
    }

    return [
      {
        title: '用户上下文',
        content: merchantContext,
      },
      {
        title: '停用风险',
        content:
          inactiveCount > 0
            ? `当前有 ${inactiveCount} 家店铺处于停用状态，建议排查授权与账号可用性。`
            : '当前未发现停用店铺。',
      },
      {
        title: '绑定完整性',
        content:
          unboundCount > 0
            ? `当前有 ${unboundCount} 家店铺未完成绑定。`
            : '当前所有店铺均已完成绑定。',
      },
    ];
  });

  const buildParams = (): AdminShopListParams => ({
    merchantId: filters.merchantId || undefined,
    keyword: filters.keyword?.trim() || undefined,
    status: filters.status || undefined,
    bindStatus: filters.bindStatus || undefined,
  });

  const loadShops = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminShopList(buildParams());
      shopRows.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '用户店铺列表加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.status = '';
    filters.bindStatus = '';
    filters.merchantId = merchantId.value;
    loadShops();
  };

  const openEditDrawer = (record: AdminShopItem) => {
    editingId.value = record.id;
    form.shopName = record.shopName || '';
    form.shopType = record.shopType || '';
    form.status = record.status || 'active';
    form.bindStatus = record.bindStatus || 'bound';
    drawerVisible.value = true;
  };

  const saveShop = async () => {
    if (!editingId.value) {
      return;
    }
    if (!form.shopName.trim()) {
      Message.warning('请填写店铺名称');
      return;
    }

    saving.value = true;
    try {
      await updateAdminShop(editingId.value, {
        shopName: form.shopName.trim(),
        shopType: form.shopType.trim(),
        status: form.status,
        bindStatus: form.bindStatus,
      });
      Message.success('店铺信息已更新');
      drawerVisible.value = false;
      await loadShops();
    } catch (error) {
      Message.error((error as Error).message || '店铺信息保存失败');
    } finally {
      saving.value = false;
    }
  };

  const goToMerchantDetail = (id: string) => {
    router.push({
      name: 'MerchantDetail',
      params: { id },
    });
  };

  const goToMerchantList = () => {
    router.push({
      name: 'MerchantList',
    });
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新列表') {
      loadShops();
      return;
    }
    if (action === '返回用户管理') {
      goToMerchantList();
    }
  };

  watch(
    merchantId,
    (value) => {
      filters.merchantId = value;
    },
    { immediate: true }
  );

  onMounted(() => {
    loadShops();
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
