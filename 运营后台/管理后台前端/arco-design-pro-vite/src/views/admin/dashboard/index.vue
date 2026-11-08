<template>
  <div class="dashboard-page">
    <a-spin :loading="loading" style="width: 100%">
      <a-card :bordered="false" class="hero-card">
        <div class="hero-header">
          <div>
            <div class="hero-title">管理工作台</div>
            <div class="hero-subtitle">DataNexus Operation Console</div>
            <div class="hero-description">
              面向平台运营、客服、Agent
              技术治理、数据治理与财务治理的统一中台入口。
              首屏聚焦待办、风险、成本和工作流健康度，适合作为管理后台的默认首页。
            </div>
          </div>
          <a-space wrap>
            <a-button type="primary">新建工作流</a-button>
            <a-button>分派工单</a-button>
            <a-button>查看成本告警</a-button>
          </a-space>
        </div>
      </a-card>

      <!-- 业务快捷操作 -->
      <a-card :bordered="false" class="section-gap biz-quick-card">
        <div class="quick-header">
          <div class="quick-head-left">
            <img alt="京策云图" class="quick-logo" :src="brandLogo" />
            <div>
              <div class="quick-title">业务快捷操作</div>
              <div class="quick-subtitle">
                开通新用户 · 在弹窗中完整维护用户资料、套餐与行业信息
              </div>
            </div>
          </div>
          <a-space wrap>
            <a-button
              type="primary"
              :loading="creating"
              @click="openCreateModal"
            >
              <template #icon><icon-plus /></template>
              新增用户
            </a-button>
            <a-button @click="router.push({ name: 'MerchantList' })">
              管理用户
            </a-button>
          </a-space>
        </div>
      </a-card>

      <!-- 新增用户弹窗（居中） -->
      <a-modal
        :visible="createModalVisible"
        :width="720"
        unmount-on-close
        :modal-style="{ borderRadius: '14px', overflow: 'hidden' }"
        :body-style="{
          maxHeight: '60vh',
          overflowY: 'auto',
          paddingTop: '4px',
        }"
        @cancel="createModalVisible = false"
      >
        <template #title>
          <div class="create-modal-head">
            <span class="create-modal-title">新增用户</span>
            <span class="create-modal-sub">
              开通新用户 · 完整维护资料、套餐与行业信息
            </span>
          </div>
        </template>

        <a-form :model="createForm" layout="vertical" class="create-form">
          <!-- 基本资料 -->
          <div class="form-section">
            <div class="section-head section-head-pro">
              <span class="section-bar" />
              <icon-user class="section-icon" />
              <span class="section-title">基本资料</span>
            </div>
            <div class="section-body">
              <a-grid :cols="2" :col-gap="16" :row-gap="0">
                <a-grid-item>
                  <a-form-item
                    field="merchantName"
                    label="用户显示名称"
                    required
                  >
                    <a-input
                      v-model="createForm.merchantName"
                      placeholder="请输入用户显示名称"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="status" label="账号状态">
                    <a-select
                      v-model="createForm.status"
                      placeholder="请选择账号状态"
                    >
                      <a-option value="active">正常</a-option>
                      <a-option value="disabled">停用</a-option>
                    </a-select>
                  </a-form-item>
                </a-grid-item>
              </a-grid>
            </div>
          </div>

          <!-- 账号信息 -->
          <div class="form-section">
            <div class="section-head section-head-max">
              <span class="section-bar" />
              <icon-lock class="section-icon" />
              <span class="section-title">账号信息</span>
            </div>
            <div class="section-body">
              <a-grid :cols="2" :col-gap="16" :row-gap="0">
                <a-grid-item>
                  <a-form-item field="username" label="登录用户名" required>
                    <a-input
                      v-model="createForm.username"
                      placeholder="请输入登录用户名"
                    />
                    <template #help>
                      <span style="color: var(--color-text-3)"
                        >登录用户名需保持唯一</span
                      >
                    </template>
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="password" label="登录密码" required>
                    <a-input-password
                      v-model="createForm.password"
                      placeholder="至少 6 位，建议包含字母和数字"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="ownerDisplayName" label="显示昵称">
                    <a-input
                      v-model="createForm.ownerDisplayName"
                      placeholder="请输入显示昵称"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="ownerPhone" label="用户手机号">
                    <a-input
                      v-model="createForm.ownerPhone"
                      placeholder="请输入用户手机号"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item :span="2">
                  <a-form-item field="email" label="邮箱">
                    <a-input
                      v-model="createForm.email"
                      placeholder="请输入邮箱"
                    />
                  </a-form-item>
                </a-grid-item>
              </a-grid>
            </div>
          </div>

          <!-- 联系信息 -->
          <div class="form-section">
            <div class="section-head section-head-contact">
              <span class="section-bar" />
              <icon-phone class="section-icon" />
              <span class="section-title">联系信息</span>
            </div>
            <div class="section-body">
              <a-grid :cols="2" :col-gap="16" :row-gap="0">
                <a-grid-item>
                  <a-form-item field="contactName" label="联系人">
                    <a-input
                      v-model="createForm.contactName"
                      placeholder="请输入联系人"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="contactPhone" label="联系电话">
                    <a-input
                      v-model="createForm.contactPhone"
                      placeholder="请输入联系电话"
                    />
                  </a-form-item>
                </a-grid-item>
              </a-grid>
            </div>
          </div>

          <!-- 套餐与到期时间 -->
          <div class="form-section">
            <div class="section-head section-head-plan">
              <span class="section-bar" />
              <icon-gift class="section-icon" />
              <span class="section-title">套餐与到期时间</span>
            </div>
            <div class="section-body">
              <a-form-item field="planId" label="用户套餐">
                <div class="plan-level-buttons">
                  <a-button
                    v-for="btn in planLevelButtons"
                    :key="btn.key"
                    class="plan-level-btn"
                    :class="planLevelBtnClass(btn)"
                    @click="
                      createForm.planId =
                        createForm.planId === btn.plan.id ? '' : btn.plan.id
                    "
                  >
                    {{ btn.plan.planName }}
                  </a-button>
                </div>
              </a-form-item>
              <a-grid :cols="2" :col-gap="16" :row-gap="0">
                <a-grid-item>
                  <a-form-item field="startedAt" label="生效时间">
                    <a-date-picker
                      v-model="createForm.startedAt"
                      style="width: 100%"
                      format="YYYY-MM-DD"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="expiredAt" label="到期时间" required>
                    <a-date-picker
                      v-model="createForm.expiredAt"
                      style="width: 100%"
                      format="YYYY-MM-DD"
                    />
                  </a-form-item>
                </a-grid-item>
              </a-grid>
              <div class="expire-quick-row">
                <span class="expire-quick-label">快捷到期</span>
                <div class="expire-quick">
                  <a-button
                    v-for="opt in expireQuickOptions"
                    :key="opt.label"
                    size="mini"
                    class="expire-quick-btn"
                    @click="applyExpireQuick(opt)"
                  >
                    {{ opt.label }}
                  </a-button>
                </div>
              </div>
            </div>
          </div>

          <!-- 行业信息 -->
          <div class="form-section">
            <div class="section-head section-head-industry">
              <span class="section-bar" />
              <icon-tags class="section-icon" />
              <span class="section-title">行业信息</span>
            </div>
            <div class="section-body">
              <a-grid :cols="2" :col-gap="16" :row-gap="0">
                <a-grid-item>
                  <a-form-item field="industryName" label="行业">
                    <a-input
                      v-model="createForm.industryName"
                      placeholder="可选，如：美妆个护"
                    />
                  </a-form-item>
                </a-grid-item>
                <a-grid-item>
                  <a-form-item field="subIndustry" label="细分行业">
                    <a-input
                      v-model="createForm.subIndustry"
                      placeholder="可选，如：口红 / 面霜（让 AI 分析更精准）"
                    />
                  </a-form-item>
                </a-grid-item>
              </a-grid>
            </div>
          </div>
        </a-form>

        <template #footer>
          <a-space>
            <a-button @click="createModalVisible = false">取消</a-button>
            <a-button
              type="primary"
              :loading="creating"
              @click="saveCreateUser"
            >
              <template #icon><icon-plus /></template>
              创建用户
            </a-button>
          </a-space>
        </template>
      </a-modal>

      <a-grid
        :cols="{ xs: 1, sm: 2, lg: 4 }"
        :col-gap="16"
        :row-gap="16"
        class="section-gap"
      >
        <a-grid-item v-for="card in metricCards" :key="card.title">
          <a-card :bordered="false" class="metric-card">
            <div class="metric-label">{{ card.title }}</div>
            <div class="metric-value">{{ card.value }}</div>
            <div class="metric-hint">{{ card.hint }}</div>
            <a-progress
              :color="card.color"
              :percent="card.percent"
              :show-text="false"
              size="small"
              class="metric-progress"
            />
          </a-card>
        </a-grid-item>
      </a-grid>

      <a-grid
        :cols="{ xs: 1, lg: 24 }"
        :col-gap="16"
        :row-gap="16"
        class="section-gap"
      >
        <a-grid-item :span="{ xs: 1, lg: 16 }">
          <a-card :bordered="false" title="核心待办">
            <a-table
              :bordered="false"
              :columns="todoColumns"
              :data="todoRows"
              :pagination="false"
            />
          </a-card>

          <a-grid
            :cols="{ xs: 1, lg: 2 }"
            :col-gap="16"
            :row-gap="16"
            class="section-gap"
          >
            <a-grid-item>
              <a-card :bordered="false" title="风险告警">
                <a-space direction="vertical" fill>
                  <a-alert
                    v-for="risk in risks"
                    :key="risk.title"
                    :type="risk.type"
                    show-icon
                  >
                    <template #title>{{ risk.title }}</template>
                    {{ risk.content }}
                  </a-alert>
                </a-space>
              </a-card>
            </a-grid-item>
            <a-grid-item>
              <a-card :bordered="false" title="角色化入口">
                <div class="quick-grid">
                  <div
                    v-for="entry in quickEntries"
                    :key="entry.title"
                    class="quick-item"
                  >
                    <div class="quick-title">{{ entry.title }}</div>
                    <div class="quick-text">{{ entry.content }}</div>
                  </div>
                </div>
              </a-card>
            </a-grid-item>
          </a-grid>
        </a-grid-item>

        <a-grid-item :span="{ xs: 1, lg: 8 }">
          <a-card :bordered="false" title="趋势与健康度">
            <a-space direction="vertical" fill :size="16">
              <div v-for="trend in trends" :key="trend.title" class="trend-row">
                <div class="trend-head">
                  <span>{{ trend.title }}</span>
                  <span>{{ trend.value }}</span>
                </div>
                <a-progress :percent="trend.percent" :show-text="false" />
                <div class="trend-hint">{{ trend.hint }}</div>
              </div>
            </a-space>
          </a-card>

          <a-card :bordered="false" class="section-gap" title="页面原则">
            <a-list :bordered="false" :data="principles">
              <template #item="{ item }">
                <a-list-item>
                  <div class="principle-item">{{ item }}</div>
                </a-list-item>
              </template>
            </a-list>
          </a-card>
        </a-grid-item>
      </a-grid>
    </a-spin>
  </div>
</template>

<script lang="ts" setup>
  import { computed, onMounted, reactive, ref } from 'vue';
  import { useRouter } from 'vue-router';
  import { Message } from '@arco-design/web-vue';
  import dayjs from 'dayjs';
  import brandLogo from '@/assets/brand-logo.png';
  import type {
    DashboardMetricCard,
    DashboardTodo,
    PagePermissionPlan,
    QuickEntry,
    RiskItem,
    TrendItem,
  } from '@/api/admin';
  import {
    createAdminMerchantPlan,
    createMerchant,
    getAdminPagePermissionPlans,
    getDashboardOverview,
    updateAdminIndustryBinding,
  } from '@/api/admin';

  const router = useRouter();
  const loading = ref(false);
  const metricCards = ref<DashboardMetricCard[]>([]);
  const todoRows = ref<DashboardTodo[]>([]);
  const risks = ref<RiskItem[]>([]);
  const quickEntries = ref<QuickEntry[]>([]);
  const trends = ref<TrendItem[]>([]);
  const principles = ref<string[]>([]);

  // --- 业务快捷操作：新增用户 ---
  const createModalVisible = ref(false);
  const creating = ref(false);
  const planLoading = ref(false);
  const planOptions = ref<PagePermissionPlan[]>([]);
  const createForm = reactive({
    merchantName: '',
    username: '',
    password: '',
    status: 'active',
    ownerDisplayName: '',
    ownerPhone: '',
    email: '',
    contactName: '',
    contactPhone: '',
    planId: '',
    startedAt: '',
    expiredAt: '',
    industryName: '',
    subIndustry: '',
  });

  // 会员等级卡片配色与用户后台 Sidebar 的套餐配色保持一致（pro 天蓝 / max 紫罗兰 / ultra 琥珀金）
  const planKey = (item: PagePermissionPlan) => {
    const k = `${item.planCode || ''} ${item.planName || ''}`.toLowerCase();
    if (k.includes('ultra') || k.includes('enterprise')) return 'ultra';
    if (k.includes('max') || k.includes('standard')) return 'max';
    return 'pro';
  };

  const loadPlanOptions = async () => {
    if (planOptions.value.length > 0) return;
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

  const openCreateModal = async () => {
    createForm.merchantName = '';
    createForm.username = '';
    createForm.password = '';
    createForm.status = 'active';
    createForm.ownerDisplayName = '';
    createForm.ownerPhone = '';
    createForm.email = '';
    createForm.contactName = '';
    createForm.contactPhone = '';
    createForm.planId = '';
    createForm.startedAt = dayjs().format('YYYY-MM-DD');
    createForm.expiredAt = dayjs().add(1, 'year').format('YYYY-MM-DD');
    createForm.industryName = '';
    createForm.subIndustry = '';
    await loadPlanOptions();
    createModalVisible.value = true;
  };

  // 会员等级：三选一按钮（pro / max / ultra，各取该等级代表套餐）
  const planLevelButtons = computed(() => {
    const order = ['pro', 'max', 'ultra'];
    const levelPlanMap: Record<string, PagePermissionPlan> = {};
    planOptions.value.forEach((p) => {
      const k = planKey(p);
      if (!levelPlanMap[k]) levelPlanMap[k] = p;
    });
    return order
      .filter((k) => levelPlanMap[k])
      .map((k) => ({ key: k, plan: levelPlanMap[k] }));
  });

  const planLevelBtnClass = (btn: { key: string; plan: PagePermissionPlan }) =>
    `plan-level-${btn.key}${
      createForm.planId === btn.plan.id ? ' plan-level-active' : ''
    }`;

  // 到期时间快捷按钮
  const expireQuickOptions = [
    { label: '三天', days: 3 },
    { label: '七天', days: 7 },
    { label: '月', days: 0, months: 1 },
    { label: '季度', days: 0, months: 3 },
    { label: '半年', days: 0, months: 6 },
    { label: '一年', days: 0, months: 12 },
    { label: '长期', longTerm: true },
  ];

  const applyExpireQuick = (opt: (typeof expireQuickOptions)[number]) => {
    if (opt.longTerm) {
      createForm.expiredAt = '2099-12-31';
      return;
    }
    let d = dayjs();
    if (opt.months) d = d.add(opt.months, 'month');
    if (opt.days) d = d.add(opt.days, 'day');
    createForm.expiredAt = d.format('YYYY-MM-DD');
  };

  const saveCreateUser = async () => {
    if (!createForm.merchantName.trim()) {
      Message.warning('请填写用户显示名称');
      return;
    }
    if (!createForm.username.trim()) {
      Message.warning('请填写登录用户名');
      return;
    }
    if (!createForm.password.trim()) {
      Message.warning('请填写登录密码');
      return;
    }
    if (!createForm.expiredAt) {
      Message.warning('请选择套餐到期时间');
      return;
    }
    creating.value = true;
    try {
      // 1. 创建用户
      const { data: merchant } = await createMerchant({
        merchantName: createForm.merchantName.trim(),
        username: createForm.username.trim(),
        password: createForm.password.trim(),
        status: createForm.status,
        contactName: createForm.contactName.trim(),
        contactPhone: createForm.contactPhone.trim(),
        ownerDisplayName: createForm.ownerDisplayName.trim(),
        ownerPhone: createForm.ownerPhone.trim(),
        email: createForm.email.trim(),
      });
      // 套餐以 merchant_id 关联，行业绑定以 user_id（merchant_users.id）关联
      const merchantId: string = merchant.merchantId || merchant.id;
      const userId: string = merchant.id;
      // 2. 分配套餐
      if (createForm.planId) {
        await createAdminMerchantPlan({
          merchantId,
          planId: createForm.planId,
          status: 'active',
          startedAt: createForm.startedAt,
          expiredAt: createForm.expiredAt,
        });
      }
      // 3. 设置行业 + 细分行业
      if (createForm.industryName.trim()) {
        await updateAdminIndustryBinding(
          userId,
          createForm.industryName.trim(),
          createForm.subIndustry.trim()
        );
      }
      Message.success('用户创建成功，并已分配套餐');
      createModalVisible.value = false;
    } catch (error) {
      Message.error((error as Error).message || '用户创建失败');
    } finally {
      creating.value = false;
    }
  };

  const todoColumns = [
    { title: '待办事项', dataIndex: 'name' },
    { title: '责任角色', dataIndex: 'owner' },
    { title: '优先级', dataIndex: 'priority' },
    { title: '建议动作', dataIndex: 'action' },
  ];

  const loadOverview = async () => {
    loading.value = true;
    try {
      const { data } = await getDashboardOverview();
      metricCards.value = data.metricCards;
      todoRows.value = data.todoRows;
      risks.value = data.risks;
      quickEntries.value = data.quickEntries;
      trends.value = data.trends;
      principles.value = data.principles;
    } catch (error) {
      Message.error((error as Error).message || '仪表盘加载失败');
    } finally {
      loading.value = false;
    }
  };

  onMounted(() => {
    loadOverview();
  });
</script>

<style lang="less" scoped>
  .dashboard-page {
    padding: 16px;
    background: var(--color-fill-2);
  }

  .section-gap {
    margin-top: 16px;
  }

  .hero-card,
  .metric-card {
    border-radius: 12px;
  }

  .hero-header {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    align-items: flex-start;
  }

  .hero-title {
    font-size: 26px;
    font-weight: 700;
    color: rgb(var(--gray-10));
  }

  .hero-subtitle {
    margin-top: 6px;
    color: rgb(var(--arcoblue-6));
    font-size: 13px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
  }

  .hero-description {
    margin-top: 12px;
    max-width: 780px;
    color: var(--color-text-2);
    line-height: 1.8;
  }

  .biz-quick-card {
    border-radius: 12px;
  }

  .quick-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
  }

  .quick-title {
    font-size: 16px;
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .quick-subtitle {
    margin-top: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  /* 会员等级三选一按钮 */
  .plan-level-buttons {
    display: flex;
    gap: 10px;
  }

  .plan-level-btn {
    flex: 1;
    border-radius: 8px;
    font-weight: 600;
    transition: all 0.15s ease;
  }

  .plan-level-pro {
    color: #0ea5e9;
    border-color: rgba(14, 165, 233, 0.4);
  }

  .plan-level-pro.plan-level-active {
    color: #0ea5e9;
    background: rgba(14, 165, 233, 0.12);
    border-color: #0ea5e9;
    box-shadow: 0 0 0 1px #0ea5e9 inset;
  }

  .plan-level-max {
    color: #8b5cf6;
    border-color: rgba(139, 92, 246, 0.4);
  }

  .plan-level-max.plan-level-active {
    color: #8b5cf6;
    background: rgba(139, 92, 246, 0.12);
    border-color: #8b5cf6;
    box-shadow: 0 0 0 1px #8b5cf6 inset;
  }

  .plan-level-ultra {
    color: #f59e0b;
    border-color: rgba(245, 158, 11, 0.4);
  }

  .plan-level-ultra.plan-level-active {
    color: #f59e0b;
    background: rgba(245, 158, 11, 0.12);
    border-color: #f59e0b;
    box-shadow: 0 0 0 1px #f59e0b inset;
  }

  /* 快捷到期行 */
  .expire-quick-row {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 2px 0 14px;
    padding: 8px 12px;
    border: 1px dashed var(--color-neutral-3);
    border-radius: 8px;
    background: var(--color-fill-2);
  }

  .expire-quick-label {
    flex-shrink: 0;
    font-size: 12px;
    font-weight: 500;
    color: var(--color-text-3);
    white-space: nowrap;
  }

  .expire-quick {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .expire-quick-btn {
    border-radius: 6px;
    font-size: 12px;
  }

  /* 新增用户弹窗：头部 */
  .create-modal-head {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }

  .create-modal-title {
    font-size: 16px;
    font-weight: 700;
    line-height: 1.4;
    color: rgb(var(--gray-10));
  }

  .create-modal-sub {
    font-size: 12px;
    line-height: 1.4;
    color: var(--color-text-3);
  }

  /* 业务快捷操作：logo + 标题 */
  .quick-head-left {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .quick-logo {
    width: 40px;
    height: 40px;
    border-radius: 10px;
  }

  /* 新增用户弹窗：表单分区卡片 */
  .form-section {
    margin-bottom: 14px;
    border: 1px solid var(--color-neutral-3);
    border-radius: 10px;
    background: var(--color-fill-1);
    overflow: hidden;
  }

  .section-head {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--color-neutral-3);
    background: var(--color-fill-2);
  }

  .section-bar {
    width: 4px;
    height: 14px;
    border-radius: 2px;
  }

  .section-icon {
    font-size: 15px;
  }

  .section-title {
    font-size: 14px;
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .section-body {
    padding: 14px 16px 2px;
  }

  /* 分区配色（与套餐色系呼应） */
  .section-head-pro .section-bar {
    background: #0ea5e9;
  }

  .section-head-pro .section-icon {
    color: #0ea5e9;
  }

  .section-head-max .section-bar {
    background: #8b5cf6;
  }

  .section-head-max .section-icon {
    color: #8b5cf6;
  }

  .section-head-contact .section-bar {
    background: #14b8a6;
  }

  .section-head-contact .section-icon {
    color: #14b8a6;
  }

  .section-head-plan .section-bar {
    background: #f59e0b;
  }

  .section-head-plan .section-icon {
    color: #f59e0b;
  }

  .section-head-industry .section-bar {
    background: #6366f1;
  }

  .section-head-industry .section-icon {
    color: #6366f1;
  }

  .metric-label {
    color: var(--color-text-3);
  }

  .metric-value {
    margin-top: 8px;
    font-size: 28px;
    line-height: 1.2;
    font-weight: 700;
  }

  .metric-hint {
    margin-top: 8px;
    min-height: 36px;
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.6;
  }

  .metric-progress {
    margin-top: 14px;
  }

  .quick-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }

  .quick-item,
  .principle-item {
    padding: 12px;
    border-radius: 8px;
    background: var(--color-fill-2);
  }

  .quick-title {
    font-weight: 600;
    color: rgb(var(--gray-10));
  }

  .quick-text,
  .trend-hint {
    margin-top: 6px;
    color: var(--color-text-2);
    line-height: 1.7;
  }

  .trend-row + .trend-row {
    padding-top: 16px;
    border-top: 1px solid var(--color-neutral-3);
  }

  .trend-head {
    display: flex;
    justify-content: space-between;
    margin-bottom: 8px;
    font-weight: 600;
  }

  @media (max-width: 768px) {
    .hero-header {
      flex-direction: column;
    }

    .quick-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
