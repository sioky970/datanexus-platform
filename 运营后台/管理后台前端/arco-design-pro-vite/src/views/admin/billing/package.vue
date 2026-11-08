<template>
  <div class="page">
    <PageHero
      title="用户套餐"
      subtitle="User Package"
      description="平台唯一的用户套餐设计：一个套餐同时定义可访问页面与 AI 额度（月度请求 / Token / 成本上限、店铺上限、能力开关）。给用户分配套餐时，会用套餐页面清单全量覆盖该用户的页面权限。"
    />

    <a-card :bordered="false" class="section-card">
      <div class="toolbar">
        <a-space>
          <a-input
            v-model="planSearch"
            placeholder="搜索套餐名称/编码"
            allow-clear
            style="width: 240px"
          />
          <a-button type="primary" @click="openEditor()">新建套餐</a-button>
          <a-button @click="loadPlans">刷新</a-button>
        </a-space>
        <div class="toolbar-hint">
          套餐 = 页面访问权限组 + AI 额度；给用户更换套餐会全量覆盖该用户的页面权限。
        </div>
      </div>

      <a-table
        :bordered="false"
        :columns="columns"
        :data="filteredPlans"
        :loading="loading"
        row-key="id"
        :pagination="{ pageSize: 10, showTotal: true }"
      >
        <template #plan="{ record }">
          <div class="main-cell">
            <a-tag :color="planTagColor(record)" class="plan-code-tag">
              {{ record.planCode || '-' }}
            </a-tag>
            {{ record.planName || '-' }}
          </div>
          <div class="sub-cell">{{ record.description || '-' }}</div>
        </template>
        <template #limits="{ record }">
          <div class="main-cell">{{ record.monthlyRequestLimit ?? 0 }} 次/月</div>
          <div class="sub-cell">{{ record.monthlyTokenLimit ?? 0 }} Tokens</div>
          <div class="sub-cell" v-if="record.monthlyCostLimit">
            成本 {{ record.monthlyCostLimit }}
          </div>
        </template>
        <template #shops="{ record }">
          {{ record.maxShopCount ?? 0 }} 个店铺
        </template>
        <template #features="{ record }">
          <a-space size="small" wrap>
            <a-tag v-if="record.allowAdvancedWorkflow" color="arcoblue">高级工作流</a-tag>
            <a-tag v-if="record.allowPremiumModel" color="purple">高级模型</a-tag>
            <a-tag
              v-if="!record.allowAdvancedWorkflow && !record.allowPremiumModel"
              color="gray"
            >
              基础能力
            </a-tag>
          </a-space>
        </template>
        <template #pages="{ record }">
          {{ (record.pageIds || []).length }} 个页面
        </template>
        <template #status="{ record }">
          <a-tag :color="record.isActive ? 'green' : 'gray'">
            {{ record.isActive ? '启用' : '停用' }}
          </a-tag>
        </template>
        <template #action="{ record }">
          <a-space>
            <a-button type="text" size="small" @click="openEditor(record)">
              编辑
            </a-button>
            <a-popconfirm
              content="删除前须无用户绑定该套餐，确定删除？"
              @ok="removePlan(record)"
            >
              <a-button type="text" size="small" status="danger">删除</a-button>
            </a-popconfirm>
          </a-space>
        </template>
      </a-table>
    </a-card>

    <!-- ==================== 用户套餐编辑弹窗 ==================== -->
    <a-modal
      v-model:visible="modalVisible"
      :title="form.id ? '编辑用户套餐' : '新建用户套餐'"
      :footer="false"
      width="720px"
    >
      <a-form :model="form" layout="vertical" class="editor-form">
        <a-row :gutter="16">
          <a-col :span="12">
            <a-form-item field="planCode" label="套餐编码" required>
              <a-input v-model="form.planCode" placeholder="如 ULTRA" />
            </a-form-item>
          </a-col>
          <a-col :span="12">
            <a-form-item field="planName" label="套餐名称" required>
              <a-input v-model="form.planName" placeholder="如 Ultra" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="description" label="套餐说明">
          <a-input v-model="form.description" placeholder="套餐说明" />
        </a-form-item>
        <a-row :gutter="16">
          <a-col :span="8">
            <a-form-item field="monthlyRequestLimit" label="月度请求上限">
              <a-input-number
                v-model="form.monthlyRequestLimit"
                :min="0"
                style="width: 100%"
              />
            </a-form-item>
          </a-col>
          <a-col :span="8">
            <a-form-item field="monthlyTokenLimit" label="月度 Token 上限">
              <a-input-number
                v-model="form.monthlyTokenLimit"
                :min="0"
                style="width: 100%"
              />
            </a-form-item>
          </a-col>
          <a-col :span="8">
            <a-form-item field="monthlyCostLimit" label="月度成本上限">
              <a-input v-model="form.monthlyCostLimit" placeholder="如 15000" />
            </a-form-item>
          </a-col>
        </a-row>
        <a-row :gutter="16">
          <a-col :span="8">
            <a-form-item field="maxShopCount" label="店铺数量上限">
              <a-input-number
                v-model="form.maxShopCount"
                :min="0"
                style="width: 100%"
              />
            </a-form-item>
          </a-col>
          <a-col :span="16">
            <a-form-item label="能力开关">
              <a-space size="large">
                <a-switch
                  v-model="form.allowAdvancedWorkflow"
                  checked-text="高级工作流"
                  unchecked-text="高级工作流"
                />
                <a-switch
                  v-model="form.allowPremiumModel"
                  checked-text="高级模型"
                  unchecked-text="高级模型"
                />
                <a-switch
                  v-model="form.isActive"
                  checked-text="启用"
                  unchecked-text="停用"
                />
              </a-space>
            </a-form-item>
          </a-col>
        </a-row>
        <a-form-item field="pageIds" label="可访问页面（勾选叶子节点）">
          <div class="tree-box">
            <a-tree
              v-model:checked-keys="checkedKeys"
              :data="treeData"
              checkable
              default-expand-all
              :field-names="{ key: 'id', title: 'label' }"
            />
          </div>
        </a-form-item>
      </a-form>
      <div class="action-row">
        <a-space>
          <a-button @click="modalVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="savePlan">
            保存
          </a-button>
        </a-space>
      </div>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import type { PagePermissionNode, PagePermissionPlan } from '@/api/admin';
  import {
    createAdminPagePermissionPlan,
    deleteAdminPagePermissionPlan,
    getAdminPagePermissionPlans,
    getPagePermissionCatalog,
    updateAdminPagePermissionPlan,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const loading = ref(false);
  const saving = ref(false);
  const plans = ref<PagePermissionPlan[]>([]);
  const planSearch = ref('');
  const modalVisible = ref(false);
  const treeData = ref<PagePermissionNode[]>([]);
  const checkedKeys = ref<string[]>([]);
  const leafIDs = ref<Set<string>>(new Set());

  const form = reactive({
    id: '',
    planCode: '',
    planName: '',
    description: '',
    pageIds: [] as string[],
    monthlyRequestLimit: 0,
    monthlyTokenLimit: 0,
    monthlyCostLimit: '',
    maxShopCount: 0,
    allowAdvancedWorkflow: false,
    allowPremiumModel: false,
    isActive: true,
  });

  const columns = [
    { title: '套餐', slotName: 'plan', width: 240 },
    { title: '月度额度', slotName: 'limits', width: 190 },
    { title: '店铺上限', slotName: 'shops', width: 100 },
    { title: '能力', slotName: 'features', width: 190 },
    { title: '可访问页面数', slotName: 'pages', width: 130 },
    { title: '状态', slotName: 'status', width: 90 },
    { title: '操作', slotName: 'action', width: 140 },
  ];

  const planKey = (item: {
    planLevel?: string;
    planCode?: string;
    planName?: string;
  }) => {
    const k =
      `${item.planLevel || ''} ${item.planCode || ''} ${item.planName || ''}`.toLowerCase();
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

  const filteredPlans = computed(() => {
    const q = planSearch.value.trim().toLowerCase();
    if (!q) return plans.value;
    return plans.value.filter((p) =>
      `${p.planName} ${p.planCode} ${p.description || ''}`
        .toLowerCase()
        .includes(q)
    );
  });

  const loadPlans = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminPagePermissionPlans();
      plans.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '用户套餐加载失败');
    } finally {
      loading.value = false;
    }
  };

  const loadCatalog = async () => {
    try {
      const { data } = await getPagePermissionCatalog();
      treeData.value = data.catalog || [];
      const leafSet = new Set<string>();
      const collect = (nodes: PagePermissionNode[]) => {
        nodes.forEach((n) => {
          if (n.children && n.children.length) {
            collect(n.children);
          } else {
            leafSet.add(n.id);
          }
        });
      };
      collect(data.catalog || []);
      leafIDs.value = leafSet;
    } catch (error) {
      Message.error((error as Error).message || '页面目录加载失败');
    }
  };

  const resetForm = () => {
    Object.assign(form, {
      id: '',
      planCode: '',
      planName: '',
      description: '',
      pageIds: [],
      monthlyRequestLimit: 0,
      monthlyTokenLimit: 0,
      monthlyCostLimit: '',
      maxShopCount: 1,
      allowAdvancedWorkflow: false,
      allowPremiumModel: false,
      isActive: true,
    });
    checkedKeys.value = [];
  };

  const openEditor = async (record?: PagePermissionPlan) => {
    if (treeData.value.length === 0) {
      await loadCatalog();
    }
    if (record) {
      Object.assign(form, {
        id: record.id,
        planCode: record.planCode,
        planName: record.planName,
        description: record.description || '',
        pageIds: [...(record.pageIds || [])],
        monthlyRequestLimit: record.monthlyRequestLimit ?? 0,
        monthlyTokenLimit: record.monthlyTokenLimit ?? 0,
        monthlyCostLimit: record.monthlyCostLimit || '',
        maxShopCount: record.maxShopCount ?? 0,
        allowAdvancedWorkflow: !!record.allowAdvancedWorkflow,
        allowPremiumModel: !!record.allowPremiumModel,
        isActive: record.isActive,
      });
      checkedKeys.value = [...(record.pageIds || [])];
    } else {
      resetForm();
    }
    modalVisible.value = true;
  };

  const savePlan = async () => {
    if (!form.planCode.trim()) {
      Message.warning('请填写套餐编码');
      return;
    }
    if (!form.planName.trim()) {
      Message.warning('请填写套餐名称');
      return;
    }
    const pageIds = (checkedKeys.value || []).filter((k) =>
      leafIDs.value.has(k)
    );
    saving.value = true;
    try {
      const payload = {
        planCode: form.planCode.trim(),
        planName: form.planName.trim(),
        description: form.description.trim(),
        pageIds,
        monthlyRequestLimit: Number(form.monthlyRequestLimit) || 0,
        monthlyTokenLimit: Number(form.monthlyTokenLimit) || 0,
        monthlyCostLimit: form.monthlyCostLimit.trim(),
        maxShopCount: Number(form.maxShopCount) || 0,
        allowAdvancedWorkflow: form.allowAdvancedWorkflow,
        allowPremiumModel: form.allowPremiumModel,
        isActive: form.isActive,
      };
      if (form.id) {
        await updateAdminPagePermissionPlan(form.id, payload);
        Message.success('用户套餐已更新');
      } else {
        await createAdminPagePermissionPlan(payload);
        Message.success('用户套餐已创建');
      }
      modalVisible.value = false;
      await loadPlans();
    } catch (error) {
      Message.error((error as Error).message || '保存用户套餐失败');
    } finally {
      saving.value = false;
    }
  };

  const removePlan = async (record: PagePermissionPlan) => {
    try {
      const { data } = await deleteAdminPagePermissionPlan(record.id);
      if (data?.deleted) {
        Message.success('套餐已删除');
        await loadPlans();
      } else {
        Message.warning('套餐仍被用户绑定，删除被拒绝');
      }
    } catch (error) {
      Message.error((error as Error).message || '删除套餐失败');
    }
  };

  onMounted(() => {
    loadPlans();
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

  .toolbar {
    margin-bottom: 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }

  .toolbar-hint {
    color: var(--color-text-3);
    font-size: 12px;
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

  .tree-box {
    width: 100%;
    max-height: 320px;
    overflow: auto;
    padding: 8px;
    border: 1px solid var(--color-neutral-3);
    border-radius: 6px;
  }

  .action-row {
    margin-top: 8px;
    display: flex;
    justify-content: flex-end;
  }
</style>