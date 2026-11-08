<template>
  <div class="page">
    <PageHero
      title="用户管理"
      subtitle="User Management"
      description="按「用户 = 商户 = 店铺集合」的单账号模型统一管理用户资料。每个用户账号对应一个商户主体与其名下店铺，店铺归属于用户，无需单独绑定操作。"
      primary-action="刷新全部"
      :actions="heroActions"
      @action-click="handleHeroAction"
    />

    <MetricGrid :items="metrics" />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="24">
        <a-card :bordered="false" class="section-card">
          <a-card :bordered="false" class="filter-card" title="筛选条件">
            <a-space wrap size="large">
              <a-input
                v-model="filters.keyword"
                placeholder="搜索用户名 / 用户编号 / 联系人 / 联系电话"
                style="width: 320px"
                allow-clear
                @press-enter="loadData"
              />
              <a-select
                v-model="filters.status"
                allow-clear
                placeholder="用户状态"
                style="width: 140px"
              >
                <a-option value="active">正常</a-option>
                <a-option value="disabled">停用</a-option>
              </a-select>
              <a-select
                v-model="filters.planCode"
                allow-clear
                placeholder="套餐筛选"
                style="width: 180px"
              >
                <a-option
                  v-for="item in planOptions"
                  :key="item.value"
                  :value="item.value"
                >
                  {{ item.label }}
                </a-option>
              </a-select>
              <a-button type="primary" :loading="loading" @click="loadData">
                查询
              </a-button>
              <a-button @click="resetFilters">重置</a-button>
              <a-button
                type="primary"
                status="success"
                @click="openCreateDrawer"
              >
                添加用户
              </a-button>
            </a-space>
          </a-card>

          <div v-if="selectedKeys.length > 0" class="batch-bar">
            <a-space>
              <span class="batch-text">
                已选择 {{ selectedKeys.length }} 项
              </span>
              <a-button
                size="small"
                type="outline"
                :loading="batchLoading"
                @click="handleBatchStatus('active')"
              >
                批量启用
              </a-button>
              <a-button
                size="small"
                type="outline"
                status="danger"
                :loading="batchLoading"
                @click="handleBatchStatus('disabled')"
              >
                批量停用
              </a-button>
              <a-button size="small" type="text" @click="selectedKeys = []">
                取消选择
              </a-button>
            </a-space>
          </div>

          <div class="tab-pane">
            <a-alert class="notice" type="info">
              店铺归属于用户，是用户资料的组成部分。用户名称、店铺名称等基础资料由用户在客户端自行维护，管理后台以展示、检索与异常排查为主。
            </a-alert>
            <a-table
              v-model:selected-keys="selectedKeys"
              :bordered="false"
              :columns="userColumns"
              :data="userRows"
              :pagination="{
                pageSize: 10,
                showTotal: true,
                showPageSize: true,
              }"
              row-key="id"
              :loading="loading"
              :row-selection="{ type: 'checkbox', showCheckedAll: true }"
              :scroll="{ x: 1670 }"
            >
              <template #user="{ record }">
                <div class="main-cell">{{ record.merchantName }}</div>
                <div class="sub-cell">{{ record.merchantNo }}</div>
              </template>
              <template #username="{ record }">
                <div class="main-cell">{{ record.ownerUsername || '-' }}</div>
              </template>
              <template #contact="{ record }">
                <div class="main-cell">{{ record.ownerName }}</div>
                <div class="sub-cell">{{ record.ownerPhone }}</div>
              </template>
              <template #plan="{ record }">
                <div class="main-cell">{{ record.planName }}</div>
                <div class="sub-cell">{{ record.createdAtText }}</div>
              </template>
              <template #pagePermPlan="{ record }">
                <a-tag
                  v-if="record.pagePermPlanName"
                  :color="userLevelColor(record.pagePermPlanName)"
                >
                  {{ record.pagePermPlanName }}
                </a-tag>
                <span v-else class="sub-cell">未设置</span>
              </template>
              <template #status="{ record }">
                <a-switch
                  :model-value="record.status === 'active'"
                  :loading="!!statusLoadingMap[record.id]"
                  size="small"
                  @change="(val: any) => handleStatusToggle(record, val)"
                />
              </template>
              <template #updated="{ record }">
                {{ record.updatedAtText }}
              </template>
              <template #expiry="{ record }">
                <template v-if="record.expiresAt">
                  <div class="main-cell">{{
                    formatDateText(record.expiresAt)
                  }}</div>
                  <div
                    v-if="isExpired(record.expiresAt)"
                    class="sub-cell"
                    style="color: rgb(var(--red-6))"
                  >
                    已到期
                  </div>
                </template>
                <span v-else class="sub-cell">永久</span>
              </template>
              <template #unlimitedIndustry="{ record }">
                <a-switch
                  :model-value="!!record.hasAllCategories"
                  :loading="!!industryLoadingMap[record.id]"
                  size="small"
                  @change="(val: any) => handleIndustrySwitchToggle(record, val)"
                />
              </template>
              <template #dailyCollect="{ record }">
                <a-tooltip
                  content="点击进入「基础资料」设置每日采集次数与自动采集时刻（0 = 不限）"
                >
                  <a-button
                    size="mini"
                    type="text"
                    @click="openManageModal(record, 'profile')"
                  >
                    {{
                      record.unlimitedCollect || !record.dailyCollectLimit
                        ? '不限'
                        : `${record.dailyCollectLimit} 次/日`
                    }}
                    <span style="color: var(--color-text-3); margin-left: 4px">
                      {{ record.collectAutoAssignTime || '10:00' }}
                    </span>
                  </a-button>
                </a-tooltip>
              </template>
              <template #industry="{ record }">
                <div
                  class="industry-cell"
                  title="点击管理行业与品牌"
                  @click="openManageModal(record, 'industry')"
                >
                  <template v-if="getBinding(record)">
                    <a-tag color="arcoblue">{{
                      getBinding(record)?.industryName || '-'
                    }}</a-tag>
                    <div
                      v-if="getBinding(record)?.subIndustry"
                      class="sub-cell"
                    >
                      细分：{{ getBinding(record)?.subIndustry }}
                    </div>
                    <div class="sub-cell">
                      今日
                      <b
                        :style="
                          bindingRequestCount(record) > 0
                            ? 'color: rgb(var(--orangered-6))'
                            : ''
                        "
                      >
                        {{ bindingRequestCount(record) }}
                      </b>
                      次
                    </div>
                  </template>
                  <span v-else class="sub-cell">未绑定</span>
                  <a-link :hoverable="false" class="industry-edit-link"
                    >编辑</a-link
                  >
                </div>
              </template>
              <template #tokenUsage="{ record }">
                <template v-if="getTokenUsage(record)">
                  <a-tooltip
                    :content="`今日（北京时间自然日）AI 请求 ${
                      getTokenUsage(record)?.requestCount || 0
                    } 次，与用户端额度统计同口径`"
                  >
                    <b
                      :style="
                        (getTokenUsage(record)?.totalTokens || 0) > 0
                          ? 'color: rgb(var(--blue-6))'
                          : ''
                      "
                    >
                      {{
                        formatTokenCount(
                          getTokenUsage(record)?.totalTokens || 0
                        )
                      }}
                    </b>
                  </a-tooltip>
                </template>
                <span v-else class="sub-cell">—</span>
              </template>
              <template #action="{ record }">
                <a-space>
                  <a-link @click="openManageModal(record, 'overview')">
                    管理
                  </a-link>
                  <a-link @click="openResetDataModal(record)"> 重置数据 </a-link>
                  <a-popconfirm
                    content="确定要删除该用户吗？将永久清空该用户的全部数据（业务数据、采集数据、AI 使用记录、上传文件），名下店铺、套餐一并删除，此操作不可恢复。若该用户正在采集，需等待采集结束后再删除。"
                    type="warning"
                    @ok="handleDeleteUser(record)"
                  >
                    <a-link status="danger">删除</a-link>
                  </a-popconfirm>
                </a-space>
              </template>
            </a-table>
          </div>
        </a-card>
      </a-grid-item>
    </a-grid>

    <!-- 用户统一管理弹窗：居中 + 标签页整合操作列全部功能 -->
    <a-modal
      :visible="manageVisible"
      :width="920"
      :title="`用户管理 · ${manageUserName}`"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="manageVisible = false"
    >
      <a-tabs
        :active-key="manageActiveTab"
        size="medium"
        @change="(k: any) => (manageActiveTab = k)"
      >
        <!-- 概览：原用户详情 + 到期时间设置 -->
        <a-tab-pane key="overview" title="概览">
          <a-spin :loading="detailLoading" style="width: 100%">
            <a-descriptions
              :column="2"
              bordered
              size="large"
              :label-style="{ width: '100px' }"
            >
              <a-descriptions-item label="显示名称">
                {{ detailData?.merchantName || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="用户编号">
                {{ detailData?.merchantNo || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="账号状态">
                <a-tag :color="detailData?.status === 'active' ? 'green' : 'red'">
                  {{ detailData?.status === 'active' ? '正常' : '停用' }}
                </a-tag>
              </a-descriptions-item>
              <a-descriptions-item label="套餐">
                {{ detailPlanName }}
              </a-descriptions-item>
              <a-descriptions-item label="联系人">
                {{ detailContactName }}
              </a-descriptions-item>
              <a-descriptions-item label="联系电话">
                {{ detailContactPhone }}
              </a-descriptions-item>
              <a-descriptions-item label="登录用户名">
                {{ detailData?.ownerUsername || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="显示昵称">
                {{ detailData?.ownerDisplayName || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="邮箱">
                {{ detailData?.email || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="店铺总数">
                {{ detailData?.shopCount ?? 0 }}
              </a-descriptions-item>
              <a-descriptions-item label="活跃店铺">
                {{ detailData?.activeShopCount ?? 0 }}
              </a-descriptions-item>
              <a-descriptions-item label="主店铺">
                {{ detailData?.primaryShopName || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="注册时间">
                {{ formatDateText(detailData?.createdAt) }}
              </a-descriptions-item>
              <a-descriptions-item label="更新时间">
                {{ formatDateText(detailData?.updatedAt) }}
              </a-descriptions-item>
              <a-descriptions-item label="到期时间">
                <template v-if="detailData?.expiresAt">
                  <span
                    :style="
                      isExpired(detailData.expiresAt)
                        ? 'color: rgb(var(--red-6))'
                        : ''
                    "
                  >
                    {{ formatDateText(detailData.expiresAt) }}
                  </span>
                  <a-tag
                    v-if="isExpired(detailData.expiresAt)"
                    color="red"
                    size="small"
                  >
                    已到期
                  </a-tag>
                </template>
                <span v-else>永久</span>
              </a-descriptions-item>
            </a-descriptions>

            <div class="detail-plan-section">
              <div class="detail-section-title">套餐信息</div>
              <a-descriptions
                v-if="detailPlan"
                :column="2"
                bordered
                size="large"
                :label-style="{ width: '100px' }"
              >
                <a-descriptions-item label="套餐名称">
                  {{ detailPlan.planName || '-' }}
                  <span v-if="detailPlan.planCode" class="sub-cell">
                    （{{ detailPlan.planCode }}）
                  </span>
                </a-descriptions-item>
                <a-descriptions-item label="最大店铺数">
                  {{ detailPlan.maxShopCount ?? '-' }}
                </a-descriptions-item>
                <a-descriptions-item label="订阅状态">
                  <a-tag :color="detailPlan.status === 'active' ? 'green' : 'red'">
                    {{ detailPlan.status === 'active' ? '生效中' : '已失效' }}
                  </a-tag>
                </a-descriptions-item>
                <a-descriptions-item label="生效时间">
                  {{ formatDateText(detailPlan.startedAt) }}
                </a-descriptions-item>
                <a-descriptions-item label="到期时间">
                  {{ formatDateText(detailPlan.expiredAt) }}
                </a-descriptions-item>
              </a-descriptions>
              <a-empty v-else description="暂无套餐，可点击下方按钮分配" />
              <div
                v-if="detailPlan"
                class="sub-cell"
                style="margin-top: 4px"
              >
                套餐到期时间与用户到期时间为同一数据，修改套餐到期后自动同步到用户。
              </div>
            </div>

            <div class="detail-shops-section">
              <div class="detail-shops-title">名下店铺</div>
              <a-table
                :bordered="false"
                :columns="detailShopColumns"
                :data="detailShops"
                :pagination="false"
                row-key="id"
                size="small"
              >
                <template #shop="{ record }">
                  <div class="main-cell">{{ record.shopName }}</div>
                  <div class="sub-cell">{{ record.jdShopId }}</div>
                </template>
                <template #type="{ record }">
                  {{ mapShopType(record.shopType) }}
                </template>
                <template #status="{ record }">
                  <a-tag :color="record.status === 'active' ? 'green' : 'red'">
                    {{ record.status === 'active' ? '正常' : '停用' }}
                  </a-tag>
                </template>
              </a-table>
            </div>

            <div class="detail-expiry-section">
              <div class="detail-section-title">到期时间设置</div>
              <a-form :model="{ expiresAt: expiryValue }" layout="inline">
                <a-form-item label="到期时间">
                  <a-date-picker
                    v-model="expiryValue"
                    style="width: 220px"
                    format="YYYY-MM-DD HH:mm"
                    show-time
                    placeholder="选择到期时间"
                  />
                </a-form-item>
                <a-space>
                  <a-button :disabled="expirySaving" @click="clearExpiry">
                    设为永久
                  </a-button>
                  <a-button
                    type="primary"
                    :loading="expirySaving"
                    @click="saveExpiry"
                  >
                    保存到期时间
                  </a-button>
                </a-space>
              </a-form>
              <div class="sub-cell" style="margin-top: 6px">
                不设置 / 清空后为「永久」。到期后用户将无法登录用户后台。此处与用户套餐的「到期时间」为同一数据，保存后自动双向同步。
              </div>
            </div>
          </a-spin>
          <div class="manage-tab-footer">
            <a-space>
              <a-button type="primary" @click="editFromDetail">
                编辑基础资料
              </a-button>
              <a-button status="success" @click="gotoManageTab('plan')">
                用户套餐
              </a-button>
            </a-space>
          </div>
        </a-tab-pane>

        <!-- 基础资料：原「编辑用户资料」 -->
        <a-tab-pane key="profile" title="基础资料">
          <a-form :model="userForm" layout="vertical">
            <div class="profile-section">
              <div class="detail-section-title">基本资料</div>
              <a-form-item field="merchantName" label="用户显示名称">
                <a-input
                  v-model="userForm.merchantName"
                  placeholder="请输入用户显示名称"
                />
              </a-form-item>
              <a-form-item field="status" label="账号状态">
                <a-select v-model="userForm.status" placeholder="请选择账号状态">
                  <a-option value="active">正常</a-option>
                  <a-option value="disabled">停用</a-option>
                </a-select>
              </a-form-item>
            </div>
            <div class="profile-section">
              <div class="detail-section-title">账号信息</div>
              <a-form-item field="ownerUsername" label="登录用户名">
                <a-input
                  v-model="userForm.ownerUsername"
                  placeholder="请输入登录用户名"
                />
                <template #help>
                  <span style="color: var(--color-text-3)">登录用户名需保持唯一</span>
                </template>
              </a-form-item>
              <a-form-item field="ownerDisplayName" label="显示昵称">
                <a-input
                  v-model="userForm.ownerDisplayName"
                  placeholder="请输入显示昵称"
                />
              </a-form-item>
              <a-form-item field="ownerPhone" label="用户手机号">
                <a-input
                  v-model="userForm.ownerPhone"
                  placeholder="请输入用户手机号"
                />
              </a-form-item>
              <a-form-item field="email" label="邮箱">
                <a-input v-model="userForm.email" placeholder="请输入邮箱" />
              </a-form-item>
            </div>
            <div class="profile-section">
              <div class="detail-section-title">联系信息</div>
              <a-form-item field="contactName" label="联系人">
                <a-input v-model="userForm.contactName" placeholder="请输入联系人" />
              </a-form-item>
              <a-form-item field="contactPhone" label="联系电话">
                <a-input
                  v-model="userForm.contactPhone"
                  placeholder="请输入联系电话"
                />
              </a-form-item>
            </div>
            <div class="profile-section">
              <div class="detail-section-title">采集设定</div>
              <a-form-item field="primaryShopId" label="绑定店铺 ID">
                <a-input
                  v-model="userForm.primaryShopId"
                  placeholder="请输入商家后台实际店铺ID（纯数字，如 767741）"
                  allow-clear
                />
                <template #help>
                  <span style="color: var(--color-text-3)">
                    与用户商家后台登录店铺的「商家 ID」一致时采集才会放行；清空则阻断采集。填写纯数字后保存，平台会自动关联（必要时补建）该店铺记录并置为已审核，可在「店铺」标签页查看店铺名称
                  </span>
                </template>
              </a-form-item>
              <a-form-item field="dailyCollectLimit" label="每日采集次数">
                <a-input-number
                  v-model="userForm.dailyCollectLimit"
                  :min="0"
                  :max="99"
                  placeholder="0 = 不限制"
                />
                <template #help>
                  <span style="color: var(--color-text-3)">
                    每日允许发起的采集次数上限；0 表示不限制；采集失败与补采不计入
                  </span>
                </template>
              </a-form-item>
              <a-form-item field="dailyAnalysisLimit" label="每日分析次数">
                <a-input-number
                  v-model="userForm.dailyAnalysisLimit"
                  :min="0"
                  :max="99"
                  placeholder="0 = 不限制"
                />
                <template #help>
                  <span style="color: var(--color-text-3)">
                    用户端顶部「一键生成全部」每日可执行次数；0 表示不限制；默认每日 1 次
                  </span>
                </template>
              </a-form-item>
              <a-form-item field="collectAutoAssignTime" label="自动采集时刻">
                <a-input
                  v-model="userForm.collectAutoAssignTime"
                  placeholder="HH:MM，如 10:00（留空 = 默认 10:00）"
                  allow-clear
                />
                <template #help>
                  <span style="color: var(--color-text-3)">
                    客户端每日自动采集从此时刻开始（客户端从平台读取本时刻）
                  </span>
                </template>
              </a-form-item>
            </div>
            <div class="profile-section">
              <div class="detail-section-title">密码重置</div>
              <a-form-item
                field="newPassword"
                label="新密码"
                :rules="[{ minLength: 6, message: '密码至少需要 6 位' }]"
              >
                <a-input-password
                  v-model="newPassword"
                  placeholder="输入新密码，不填则不修改"
                  allow-clear
                />
                <template #help>
                  <span style="color: var(--color-text-3)">
                    密码至少 6 位。留空则保持原密码不变
                  </span>
                </template>
              </a-form-item>
            </div>
          </a-form>
          <div class="manage-tab-footer">
            <a-button type="primary" :loading="saving" @click="saveUser">
              保存
            </a-button>
          </div>
        </a-tab-pane>

        <!-- 行业与品牌：原「编辑行业绑定」 -->
        <a-tab-pane key="industry" title="行业与品牌">
          <a-form :model="bindingForm" layout="vertical">
            <a-descriptions
              :column="1"
              bordered
              size="large"
              :label-style="{ width: '120px' }"
              style="margin-bottom: 20px"
            >
              <a-descriptions-item label="用户名称">
                {{ editingBindingRow?.userName || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="联系电话">
                {{ editingBindingRow?.userPhone || '-' }}
              </a-descriptions-item>
              <a-descriptions-item label="当前绑定行业">
                <a-tag color="arcoblue">
                  {{ editingBindingRow?.industryName || '未绑定' }}
                </a-tag>
                <span
                  v-if="editingBindingRow?.subIndustry"
                  style="margin-left: 8px; color: var(--color-text-3)"
                >
                  细分：{{ editingBindingRow?.subIndustry }}
                </span>
              </a-descriptions-item>
            </a-descriptions>

            <a-form-item
              field="industryName"
              label="新的行业"
              :rules="[{ required: true, message: '请输入行业' }]"
              style="margin-top: 20px"
            >
              <a-input
                v-model="bindingForm.industryName"
                placeholder="请输入行业文本，如：美妆个护"
                allow-clear
                :max-length="50"
              />
              <template #help>
                <span style="color: var(--color-text-3)">
                  通过自定义文本设定行业，不限于预设目录；修改后用户将按新行业获取行业数据，历史生成的数据不会删除
                </span>
              </template>
            </a-form-item>

            <a-form-item
              field="subIndustry"
              label="细分行业"
              :rules="[{ maxLength: 50, message: '细分行业不能超过 50 个字' }]"
            >
              <a-input
                v-model="bindingForm.subIndustry"
                placeholder="可选，如：口红 / 面霜（细分行业可让 AI 分析更精准）"
                allow-clear
                :max-length="50"
              />
              <template #help>
                <span style="color: var(--color-text-3)">
                  可选填，用于让 AI 生成行业数据时更精准地聚焦细分品类
                </span>
              </template>
            </a-form-item>

            <a-form-item label="品牌列表">
              <div style="display: flex; flex-direction: column; gap: 8px; width: 100%">
                <div
                  v-for="(_, bi) in brandRows"
                  :key="bi"
                  style="display: flex; gap: 8px; align-items: center"
                >
                  <a-input
                    v-model="brandRows[bi]"
                    placeholder="品牌名称，如：慕思 / 喜临门"
                    allow-clear
                    :max-length="50"
                  />
                  <a-button
                    type="outline"
                    status="danger"
                    :disabled="brandRows.length <= 1"
                    @click="brandRows.splice(bi, 1)"
                  >
                    删除
                  </a-button>
                </div>
                <a-button
                  type="dashed"
                  :disabled="brandRows.length >= 50"
                  style="width: 100%"
                  @click="brandRows.push('')"
                >
                  + 添加品牌
                </a-button>
              </div>
              <template #help>
                <span style="color: var(--color-text-3)">
                  支持一个或多个品牌；用户端「产品文本方案」页将通过下拉菜单选择这些品牌
                </span>
              </template>
            </a-form-item>

            <a-form-item label="竞品品牌">
              <div style="display: flex; flex-direction: column; gap: 8px; width: 100%">
                <div
                  v-for="(_, ci) in competitorBrandRows"
                  :key="ci"
                  style="display: flex; gap: 8px; align-items: center"
                >
                  <a-input
                    v-model="competitorBrandRows[ci]"
                    placeholder="竞品品牌名称，如：喜临门 / 顾家家居"
                    allow-clear
                    :max-length="50"
                  />
                  <a-button
                    type="outline"
                    status="danger"
                    :disabled="competitorBrandRows.length <= 1"
                    @click="competitorBrandRows.splice(ci, 1)"
                  >
                    删除
                  </a-button>
                </div>
                <a-button
                  type="dashed"
                  :disabled="competitorBrandRows.length >= 20"
                  style="width: 100%"
                  @click="competitorBrandRows.push('')"
                >
                  + 添加竞品品牌
                </a-button>
              </div>
              <template #help>
                <span style="color: var(--color-text-3)">
                  竞品品牌最多 20 个，留空表示不设置；将用于行业数据「竞品分析」章节的生成参考
                </span>
              </template>
            </a-form-item>
          </a-form>
          <div class="manage-tab-footer">
            <a-space>
              <a-button
                v-if="editingBindingRow?.industryName"
                status="danger"
                @click="clearSubIndustryFromDrawer"
              >
                清空细分行业
              </a-button>
              <a-button
                v-if="editingBindingRow?.industryName"
                status="danger"
                @click="clearBindingFromDrawer"
              >
                清空行业
              </a-button>
              <a-button
                :disabled="!getBinding(manageRow!)"
                @click="manageRow && handleResetDailyRequest(manageRow)"
              >
                重置今日次数
              </a-button>
              <a-button type="primary" :loading="bindingSaving" @click="saveBinding">
                保存修改
              </a-button>
            </a-space>
          </div>
        </a-tab-pane>

        <!-- 页面权限：原「页面权限配置」 -->
        <a-tab-pane key="pageperm" title="页面权限">
          <a-spin :loading="pagePermLoading" style="width: 100%">
            <a-alert class="pageperm-notice" type="info">
              配置该用户在前端可访问的页面。未勾选的页面不显示在其前端导航栏中；「系统设置」始终可见，无需配置。
            </a-alert>
            <div class="pageperm-toolbar">
              <a-space>
                <a-button size="small" @click="checkAllPermLeaves"
                  >全部勾选</a-button
                >
                <a-button size="small" @click="clearAllPermLeaves"
                  >全部取消</a-button
                >
              </a-space>
            </div>
            <a-divider style="margin: 8px 0" />
            <a-tree
              class="page-perm-tree"
              :data="pagePermTreeData"
              :checked-keys="pagePermCheckedKeys"
              checkable
              :default-expanded-keys="pagePermExpandedKeys"
              @check="handlePagePermCheck"
            />
          </a-spin>
          <div class="manage-tab-footer">
            <a-button
              type="primary"
              :loading="pagePermSaving"
              @click="savePagePermission"
            >
              保存权限
            </a-button>
          </div>
        </a-tab-pane>

        <!-- 用户套餐（2026-09-20 统一）：全平台唯一套餐设计，套餐即「页面权限 + AI 额度」 -->
        <a-tab-pane key="plan" title="用户套餐">
          <a-alert class="pageperm-notice" type="info">
            用户套餐为全平台唯一套餐设计：可选套餐与列表「套餐档位」同源（在「计费中心 →
            用户套餐」维护）。分配生效套餐后，将按该套餐的页面清单自动全量覆盖用户可访问页面；
            页面权限仍可在「页面权限」标签页手动微调。
          </a-alert>
          <a-form :model="planForm" layout="vertical">
            <a-form-item field="planId" label="选择用户套餐">
              <a-select v-model="planForm.planId" placeholder="请选择用户套餐">
                <a-option
                  v-for="item in availablePlans"
                  :key="item.id"
                  :value="item.id"
                >
                  {{ item.planName }}（{{ item.planCode }}）
                </a-option>
              </a-select>
            </a-form-item>
            <a-form-item field="status" label="订阅状态">
              <a-select v-model="planForm.status">
                <a-option value="active">生效中</a-option>
                <a-option value="expired">已过期</a-option>
                <a-option value="cancelled">已取消</a-option>
              </a-select>
            </a-form-item>
            <a-form-item field="startedAt" label="生效时间">
              <a-date-picker
                v-model="planForm.startedAt"
                style="width: 100%"
                format="YYYY-MM-DD"
              />
            </a-form-item>
            <a-form-item field="expiredAt" label="到期时间">
              <a-date-picker
                v-model="planForm.expiredAt"
                style="width: 100%"
                format="YYYY-MM-DD"
              />
            </a-form-item>
          </a-form>
          <div class="manage-tab-footer">
            <a-button type="primary" :loading="saving" @click="savePlan">
              保存
            </a-button>
          </div>
        </a-tab-pane>

        <!-- 店铺：原「店铺列表」 -->
        <a-tab-pane key="shops" title="店铺">
          <a-table
            :bordered="false"
            :columns="shopDrawerColumns"
            :data="drawerShopRows"
            :pagination="false"
            row-key="id"
            :loading="shopDrawerLoading"
            size="small"
          >
            <template #shop="{ record }">
              <div class="main-cell">{{ record.shopName }}</div>
              <div class="sub-cell">{{ record.jdShopId }}</div>
            </template>
            <template #type="{ record }">
              {{ mapShopType(record.shopType) }}
            </template>
            <template #status="{ record }">
              <a-space>
                <a-switch
                  :model-value="record.status === 'active'"
                  :loading="!!statusLoadingMap[record.id]"
                  size="small"
                  @change="(val: any) => handleShopStatusToggle(record, val)"
                />
                <a-tag :color="record.status === 'active' ? 'green' : 'red'">
                  {{ record.status === 'active' ? '正常' : '停用' }}
                </a-tag>
              </a-space>
            </template>
            <template #updated="{ record }">
              {{ formatDateText(record.updatedAt) }}
            </template>
            <template #action="{ record }">
              <a-link @click="openShopEditDrawer(record)">编辑</a-link>
            </template>
          </a-table>
        </a-tab-pane>

        <!-- AI 用量：原「AI 用量」 -->
        <a-tab-pane key="usage" title="AI 用量">
          <a-spin :loading="aiUsageLoading" style="width: 100%">
            <div class="aiusage-summary">
              <a-space size="large" wrap>
                <a-tooltip content="北京时间自然日，与用户端额度统计同口径">
                  <span>
                    今日请求：<b>{{ aiUsageTodayRequests }}</b>
                  </span>
                </a-tooltip>
                <a-tooltip content="北京时间自然日，与用户端额度统计同口径">
                  <span>
                    今日 Token：<b>{{ formatTokenCount(aiUsageTodayTokens) }}</b>
                  </span>
                </a-tooltip>
                <a-tooltip content="北京时间自然月">
                  <span>
                    本月 Token：<b>{{ formatTokenCount(aiUsageMonthTokens) }}</b>
                  </span>
                </a-tooltip>
                <span>
                  累计请求：<b>{{ aiUsageRequestSum }}</b>
                </span>
                <span>
                  累计 Token：<b>{{ aiUsageTokenSum }}</b>
                </span>
              </a-space>
            </div>
            <a-table
              :columns="aiUsageColumns"
              :data="aiUsageRows"
              :pagination="false"
              :bordered="false"
              row-key="modelName"
            />
            <a-empty v-if="!aiUsageLoading && aiUsageRows.length === 0" />
          </a-spin>
        </a-tab-pane>
      </a-tabs>
      <template #footer>
        <a-button @click="manageVisible = false">关闭</a-button>
      </template>
    </a-modal>

    <!-- 创建用户抽屉 -->
    <a-modal
      :visible="createDrawerVisible"
      :width="480"
      title="添加用户"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="createDrawerVisible = false"
    >
      <a-form :model="createForm" layout="vertical">
        <a-divider orientation="left" :size="14">基本资料</a-divider>
        <a-form-item field="merchantName" label="用户显示名称" required>
          <a-input
            v-model="createForm.merchantName"
            placeholder="请输入用户显示名称"
          />
        </a-form-item>
        <a-form-item field="status" label="账号状态">
          <a-select v-model="createForm.status" placeholder="请选择账号状态">
            <a-option value="active">正常</a-option>
            <a-option value="disabled">停用</a-option>
          </a-select>
        </a-form-item>
        <a-divider orientation="left" :size="14">账号信息</a-divider>
        <a-form-item field="username" label="登录用户名" required>
          <a-input
            v-model="createForm.username"
            placeholder="请输入登录用户名"
          />
          <template #help>
            <span style="color: var(--color-text-3)">登录用户名需保持唯一</span>
          </template>
        </a-form-item>
        <a-form-item field="password" label="登录密码" required>
          <a-input-password
            v-model="createForm.password"
            placeholder="请输入登录密码"
          />
        </a-form-item>
        <a-form-item field="ownerDisplayName" label="显示昵称">
          <a-input
            v-model="createForm.ownerDisplayName"
            placeholder="请输入显示昵称"
          />
        </a-form-item>
        <a-form-item field="ownerPhone" label="用户手机号">
          <a-input
            v-model="createForm.ownerPhone"
            placeholder="请输入用户手机号"
          />
        </a-form-item>
        <a-form-item field="email" label="邮箱">
          <a-input v-model="createForm.email" placeholder="请输入邮箱" />
        </a-form-item>
        <a-divider orientation="left" :size="14">联系信息</a-divider>
        <a-form-item field="contactName" label="联系人">
          <a-input
            v-model="createForm.contactName"
            placeholder="请输入联系人"
          />
        </a-form-item>
        <a-form-item field="contactPhone" label="联系电话">
          <a-input
            v-model="createForm.contactPhone"
            placeholder="请输入联系电话"
          />
        </a-form-item>
      </a-form>
      <template #footer>
        <a-space>
          <a-button @click="createDrawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="saveCreateUser">
            创建
          </a-button>
        </a-space>
      </template>
    </a-modal>

    <!-- 店铺编辑抽屉 -->
    <a-modal
      :visible="shopEditDrawerVisible"
      :width="480"
      title="编辑店铺"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="shopEditDrawerVisible = false"
    >
      <a-form :model="shopForm" layout="vertical">
        <a-form-item field="jdShopId" label="京东店铺ID">
          <a-input v-model="shopForm.jdShopId" placeholder="请输入京东店铺ID" />
        </a-form-item>
        <a-form-item field="shopName" label="店铺名称">
          <a-input v-model="shopForm.shopName" placeholder="请输入店铺名称" />
        </a-form-item>
        <a-form-item field="shopType" label="店铺类型">
          <a-select v-model="shopForm.shopType" placeholder="请选择店铺类型">
            <a-option value="pop">POP店</a-option>
            <a-option value="self">自营店</a-option>
          </a-select>
        </a-form-item>
        <a-form-item field="status" label="店铺状态">
          <a-select v-model="shopForm.status" placeholder="请选择店铺状态">
            <a-option value="active">正常</a-option>
            <a-option value="disabled">停用</a-option>
          </a-select>
        </a-form-item>
      </a-form>
      <template #footer>
        <a-space>
          <a-button @click="shopEditDrawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="saveShop">
            保存
          </a-button>
        </a-space>
      </template>
    </a-modal>

    <!-- 重置用户数据：保留账号主体与权益，账号回到「全新注册」状态 -->
    <ResetDataModal
      v-model:visible="resetDataVisible"
      :user-id="resetDataUser?.id || ''"
      :username="resetDataUser?.ownerUsername || ''"
      :merchant-name="resetDataUser?.merchantName || ''"
      @done="handleResetDataDone"
    />

  </div>
</template>

<script setup lang="ts">
  /* eslint-disable import/no-cycle -- @/api/interceptor 依赖 @/router 用于 401 跳转，而本组件经路由模块注册，形成既有且必要的交互环，由 Vite 运行时正常处理。 */
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import dayjs from 'dayjs';
  import type { Dayjs } from 'dayjs';
  import { Message, Modal } from '@arco-design/web-vue';
  import { useRouter } from 'vue-router';
  import ResetDataModal from './reset-data-modal.vue';
  import type {
    AdminAIUserUsageModelItem,
    AdminShopItem,
    AdminShopListParams,
    IndustryBindingItem,
    MerchantListItem,
    MerchantListParams,
    MerchantPlanItem,
    MerchantShopItem,
    MetricItem,
    PagePermissionNode,
    PagePermissionPlan,
    ResetMerchantDataResult,
  } from '@/api/admin';
  import {
    createAdminMerchantPlan,
    createMerchant,
    deleteAdminIndustryBinding,
    deleteMerchant,
    getAdminAIUserUsage,
    getAdminCompetitorBrands,
    getAdminIndustryBindings,
    getAdminMerchantBrands,
    getAdminMerchantTokenUsage,
    getAdminPagePermissionPlans,
    getAdminShopList,
    getMerchantDetail,
    getMerchantList,
    getPagePermissionCatalog,
    getUserPagePermissions,
    resetAdminIndustryDailyRequest,
    resetMerchantPassword,
    saveUserPagePermissions,
    updateAdminIndustryBinding,
    updateAdminCompetitorBrands,
    updateAdminMerchantBrands,
    updateAdminShop,
    updateMerchant,
  } from '@/api/admin';
  import { ApiError } from '@/api/interceptor';
  import MetricGrid from '@/views/admin/shared/metric-grid.vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  interface UserRow {
    id: string;
    merchantName: string;
    merchantNo: string;
    planName: string;
    planCode: string;
    createdAtText: string;
    shopCount: number;
    activeShopCount: number;
    ownerName: string;
    ownerPhone: string;
    ownerDisplayName: string;
    ownerUsername: string;
    email: string;
    contactName: string;
    contactPhone: string;
    status: string;
    updatedAtText: string;
    pagePermPlanId: string;
    pagePermPlanName: string;
    hasAllCategories: boolean;
    /** 无限次采集开关（后端 merchant_users.unlimited_collect） */
    unlimitedCollect: boolean;
    /** 每日采集次数上限（0 = 不限，后端 merchant_users.daily_collect_limit） */
    dailyCollectLimit: number;
    /** 无限次分析开关（后端 merchant_users.unlimited_analysis） */
    unlimitedAnalysis: boolean;
    /** 每日分析次数上限（0 = 不限，后端 merchant_users.daily_analysis_limit） */
    dailyAnalysisLimit: number;
    /** 自动采集时刻 HH:MM（空 = 默认 10:00） */
    collectAutoAssignTime: string;
    expiresAt: string;
    primaryShopId?: string;
    /** 绑定店铺的京东数字店铺ID：表单按此口径回显与填写（后端负责归一化为内部店铺标识） */
    primaryShopJdId?: string;
  }

  const router = useRouter();
  const loading = ref(false);
  const saving = ref(false);
  const batchLoading = ref(false);
  const merchantRows = ref<MerchantListItem[]>([]);
  const shopRows = ref<AdminShopItem[]>([]);
  const selectedKeys = ref<string[]>([]);
  const statusLoadingMap = ref<Record<string, boolean>>({});
  const heroActions = ['刷新全部', '导出CSV', '用户标签'];

  const filters = reactive<{
    keyword: string;
    status: string;
    planCode: string;
  }>({
    keyword: '',
    status: '',
    planCode: '',
  });

  // --- 用户统一管理弹窗状态 ---
  const manageVisible = ref(false);
  const manageActiveTab = ref('overview');
  const manageRow = ref<UserRow | null>(null);
  const manageUserName = ref('');
  // 各标签页数据是否已加载（切换标签时按需懒加载）
  const manageLoadedTabs = ref<Record<string, boolean>>({});

  // --- 重置用户数据弹窗状态（保留账号主体，清空业务数据与绑定关系）---
  const resetDataVisible = ref(false);
  const resetDataUser = ref<UserRow | null>(null);

  const openResetDataModal = (record: UserRow) => {
    resetDataUser.value = record;
    resetDataVisible.value = true;
  };

  const handleResetDataDone = async (result: ResetMerchantDataResult) => {
    // 行业绑定、店铺绑定均已被清空，刷新列表让「店铺数 / 行业」等列同步为新状态
    if ((result?.deletedRows ?? 0) > 0) await loadData();
  };

  // --- 用户详情数据（管理弹窗「概览」标签页）---
  const detailLoading = ref(false);
  const detailData = ref<MerchantListItem | null>(null);
  const detailShops = ref<MerchantShopItem[]>([]);

  // --- 用户编辑表单状态（管理弹窗「基础资料」标签页）---
  const editingUserId = ref('');
  const newPassword = ref('');
  const userForm = reactive({
    merchantName: '',
    status: 'active',
    contactName: '',
    contactPhone: '',
    ownerDisplayName: '',
    ownerPhone: '',
    ownerUsername: '',
    email: '',
    primaryShopId: '',
    dailyCollectLimit: 0,
    dailyAnalysisLimit: 1,
    collectAutoAssignTime: '',
  });

  // --- 到期时间设置（管理弹窗「概览」标签页内嵌）---
  const expirySaving = ref(false);
  const expiryValue = ref<string | undefined>(undefined);
  const editingTargetUserId = ref('');

  // --- 创建用户抽屉状态 ---
  const createDrawerVisible = ref(false);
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
  });

  // --- 店铺列表数据（管理弹窗「店铺」标签页）---
  const shopDrawerLoading = ref(false);
  const shopDrawerMerchantId = ref('');
  const drawerShopRows = ref<AdminShopItem[]>([]);

  // --- 店铺编辑抽屉状态 ---
  const shopEditDrawerVisible = ref(false);
  const editingShopId = ref('');
  const shopForm = reactive({
    jdShopId: '',
    shopName: '',
    shopType: '',
    status: 'active',
  });

  // --- 套餐信息状态 ---
  const detailPlan = ref<MerchantPlanItem | null>(null);
  const detailSummary = ref<Record<string, number>>({});

  // --- 套餐分配表单（管理弹窗「用户套餐」标签页；套餐唯一来源为用户套餐 page_permission_plans）---
  const availablePlans = ref<PagePermissionPlan[]>([]);
  const planForm = reactive({
    planId: '',
    status: 'active',
    startedAt: '',
    expiredAt: '',
  });

  // --- 页面权限表单（管理弹窗「页面权限」标签页）---
  interface PagePermTreeNode {
    key: string;
    title: string;
    children?: PagePermTreeNode[];
  }
  const pagePermLoading = ref(false);
  const pagePermSaving = ref(false);
  const pagePermUserName = ref('');
  const pagePermUserId = ref('');
  const pagePermTreeData = ref<PagePermTreeNode[]>([]);
  const pagePermCheckedKeys = ref<string[]>([]);
  const pagePermExpandedKeys = ref<string[]>([]);
  const pagePermLeafIds = ref<string[]>([]);

  // --- 无限换行业开关 loading ---
  const industryLoadingMap = ref<Record<string, boolean>>({});

  // --- 行业绑定（管理弹窗「行业与品牌」标签页）---
  const bindingMap = ref<Record<string, IndustryBindingItem>>({});
  const bindingSaving = ref(false);
  const editingBindingRow = ref<IndustryBindingItem | null>(null);
  const bindingUserId = ref('');
  const bindingForm = reactive<{ industryName: string; subIndustry: string }>({
    industryName: '',
    subIndustry: '',
  });
  // 品牌列表编辑行（随行业绑定抽屉一并保存，写入 merchant_users.brands）
  const brandRows = ref<string[]>(['']);
  // 竞品品牌编辑行（随行业绑定抽屉一并保存，写入 merchant_users.competitor_brands，最多 20 个）
  const competitorBrandRows = ref<string[]>(['']);

  // --- 今日 Token 用量（按用户聚合，辅助展示）---
  const tokenUsageMap = ref<
    Record<string, { totalTokens: number; requestCount: number }>
  >({});

  // --- AI 用量数据（管理弹窗「AI 用量」标签页）---
  const aiUsageLoading = ref(false);
  const aiUsageUserName = ref('');
  const aiUsageRows = ref<AdminAIUserUsageModelItem[]>([]);
  const aiUsageRequestSum = ref(0);
  const aiUsageTokenSum = ref(0);
  const aiUsageTodayRequests = ref(0);
  const aiUsageTodayTokens = ref(0);
  const aiUsageMonthRequests = ref(0);
  const aiUsageMonthTokens = ref(0);

  // --- 列定义 ---
  const userColumns = [
    { title: '用户', slotName: 'user', width: 150 },
    { title: '用户名', slotName: 'username', width: 130 },
    { title: '联系人', slotName: 'contact', width: 150 },
    { title: '套餐 / 注册', slotName: 'plan', width: 170 },
    { title: '套餐档位', slotName: 'pagePermPlan', width: 110 },
    { title: '无限换行业', slotName: 'unlimitedIndustry', width: 110 },
    { title: '每日采集', slotName: 'dailyCollect', width: 110 },
    { title: '行业绑定', slotName: 'industry', width: 150 },
    { title: '今日 Token', slotName: 'tokenUsage', width: 130 },
    { title: '到期时间', slotName: 'expiry', width: 170 },
    { title: '状态', slotName: 'status', width: 80 },
    { title: '更新时间', slotName: 'updated', width: 150 },
    { title: '操作', slotName: 'action', width: 300 },
  ];

  const shopDrawerColumns = [
    { title: '店铺', slotName: 'shop' },
    { title: '类型', slotName: 'type', width: 100 },
    { title: '状态', slotName: 'status', width: 160 },
    { title: '更新时间', slotName: 'updated', width: 150 },
    { title: '操作', slotName: 'action', width: 80 },
  ];

  const aiUsageColumns = [
    { title: '模型', dataIndex: 'modelName' },
    { title: '调用次数', dataIndex: 'requestCount' },
    { title: '成功次数', dataIndex: 'successCount' },
    { title: 'Prompt Tokens', dataIndex: 'promptTokens' },
    { title: 'Completion Tokens', dataIndex: 'completionTokens' },
    { title: 'Token 合计', dataIndex: 'totalTokens' },
    { title: '预计成本(元)', dataIndex: 'estimatedCost' },
  ];

  const detailShopColumns = [
    { title: '店铺', slotName: 'shop' },
    { title: '类型', slotName: 'type', width: 100 },
    { title: '状态', slotName: 'status', width: 80 },
  ];

  // --- 工具函数（function 声明，自动提升） ---
  function fallbackText(...values: Array<string | undefined>) {
    return values.find((item) => item && item.trim()) || '-';
  }

  function formatDateText(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  }

  function mapShopType(type: string) {
    if (!type) return '-';
    if (type === 'pop') return 'POP店';
    if (type === 'self') return '自营店';
    // 历史存量值（旗舰店/专卖店/平台店等）统一按 POP 店展示
    return 'POP店';
  }

  // --- 计算属性 ---
  const planOptions = computed(() => {
    const map = new Map<string, string>();
    merchantRows.value.forEach((item) => {
      const code = item.currentPlanCode || item.planType || '';
      const name = item.currentPlanName || '';
      if (code && !map.has(code)) {
        map.set(code, name || code);
      }
    });
    return Array.from(map.entries()).map(([value, label]) => ({
      value,
      label,
    }));
  });

  const userRows = computed<UserRow[]>(() => {
    let rows = merchantRows.value.map((item) => ({
      id: item.id,
      merchantName: item.merchantName,
      merchantNo: item.merchantNo,
      planName: fallbackText(
        item.currentPlanName,
        item.planType,
        item.currentPlanCode,
        '未配置套餐'
      ),
      planCode: item.currentPlanCode || item.planType || '',
      createdAtText: formatDateText(item.createdAt),
      shopCount: item.shopCount,
      activeShopCount: item.activeShopCount,
      ownerName: fallbackText(
        item.ownerDisplayName,
        item.contactName,
        item.ownerUsername
      ),
      ownerPhone: fallbackText(item.ownerPhone, item.contactPhone),
      ownerDisplayName: item.ownerDisplayName || '',
      ownerUsername: item.ownerUsername || '',
      email: item.email || '',
      contactName: item.contactName || '',
      contactPhone: item.contactPhone || '',
      status: item.status,
      updatedAtText: formatDateText(item.updatedAt),
      pagePermPlanId: item.pagePermPlanId || '',
      pagePermPlanName: item.pagePermPlanName || '',
      hasAllCategories: !!item.hasAllCategories,
      unlimitedCollect: !!item.unlimitedCollect,
      dailyCollectLimit: item.dailyCollectLimit ?? 0,
      unlimitedAnalysis: !!item.unlimitedAnalysis,
      dailyAnalysisLimit: item.dailyAnalysisLimit ?? 1,
      collectAutoAssignTime: item.collectAutoAssignTime || '',
      expiresAt: item.expiresAt || '',
    }));
    if (filters.planCode) {
      rows = rows.filter((r) => r.planCode === filters.planCode);
    }
    return rows;
  });

  const metrics = computed<MetricItem[]>(() => {
    const totalUsers = merchantRows.value.length;
    const activeUsers = merchantRows.value.filter(
      (item) => item.status === 'active'
    ).length;
    const totalShops = shopRows.value.length;
    const activeShops = shopRows.value.filter(
      (item) => item.status === 'active'
    ).length;
    const noShopUsers = merchantRows.value.filter(
      (item) => item.shopCount <= 0
    ).length;
    const planConfigured = merchantRows.value.filter(
      (item) => item.currentPlanCode || item.planType
    ).length;
    return [
      {
        label: '用户总数',
        value: String(totalUsers),
        hint: `正常 ${activeUsers} / 停用 ${totalUsers - activeUsers}`,
      },
      {
        label: '用户店铺',
        value: String(totalShops),
        hint: `活跃 ${activeShops} / 停用 ${totalShops - activeShops}`,
      },
      {
        label: '无店铺用户',
        value: String(noShopUsers),
        hint:
          noShopUsers > 0
            ? '需关注：尚未添加店铺的用户'
            : '所有用户均已添加店铺',
      },
      {
        label: '套餐覆盖',
        value: `${planConfigured}/${totalUsers}`,
        hint:
          planConfigured < totalUsers ? '部分用户未配置套餐' : '全部已配置套餐',
      },
    ];
  });

  const detailPlanName = computed(() =>
    detailData.value
      ? fallbackText(
          detailData.value.currentPlanName,
          detailData.value.planType,
          detailData.value.currentPlanCode,
          '未配置套餐'
        )
      : '-'
  );

  const detailContactName = computed(() =>
    detailData.value
      ? fallbackText(
          detailData.value.contactName,
          detailData.value.ownerDisplayName,
          detailData.value.ownerUsername
        )
      : '-'
  );

  const detailContactPhone = computed(() =>
    detailData.value
      ? fallbackText(detailData.value.contactPhone, detailData.value.ownerPhone)
      : '-'
  );

  // --- API 调用函数（按依赖顺序排列） ---
  const buildMerchantParams = (): MerchantListParams => ({
    keyword: filters.keyword?.trim() || undefined,
    status: filters.status || undefined,
  });

  const buildShopParams = (): AdminShopListParams => ({});

  const loadData = async () => {
    loading.value = true;
    selectedKeys.value = [];
    try {
      const [merchantResult, shopResult] = await Promise.all([
        getMerchantList(buildMerchantParams()),
        getAdminShopList(buildShopParams()),
      ]);
      merchantRows.value = merchantResult.data.rows || [];
      shopRows.value = shopResult.data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '用户数据加载失败');
    } finally {
      loading.value = false;
    }
    // 行业绑定为辅助展示，失败不阻断主列表
    try {
      const { data } = await getAdminIndustryBindings();
      const bindingMapValue: Record<string, IndustryBindingItem> = {};
      (data.rows || []).forEach((item) => {
        bindingMapValue[item.userId] = item;
      });
      bindingMap.value = bindingMapValue;
    } catch (error) {
      // 行业绑定加载失败时保留上一次数据，不阻断主列表
    }
    // 今日 Token 用量为辅助展示，失败不阻断主列表
    try {
      const { data } = await getAdminMerchantTokenUsage();
      const usageMapValue: Record<
        string,
        { totalTokens: number; requestCount: number }
      > = {};
      (data.rows || []).forEach((item) => {
        usageMapValue[item.userId] = {
          totalTokens: item.totalTokens || 0,
          requestCount: item.requestCount || 0,
        };
      });
      tokenUsageMap.value = usageMapValue;
    } catch (error) {
      // Token 用量加载失败时保留上一次数据，不阻断主列表
    }
  };

  const resetFilters = () => {
    filters.keyword = '';
    filters.status = '';
    filters.planCode = '';
    loadData();
  };

  const goToMerchantTag = () => {
    router.push({ name: 'MerchantTag' });
  };

  // --- 用户统一管理弹窗：打开 / 标签页懒加载 ---
  const loadUserDetail = async (record: UserRow) => {
    detailLoading.value = true;
    detailData.value = null;
    detailShops.value = [];
    detailPlan.value = null;
    detailSummary.value = {};
    try {
      const { data } = await getMerchantDetail(record.id);
      detailData.value = data.merchant;
      detailShops.value = data.shops || [];
      detailPlan.value = data.plan;
      detailSummary.value = data.summary || {};
    } catch (error) {
      Message.error((error as Error).message || '用户详情加载失败');
    } finally {
      detailLoading.value = false;
    }
  };

  // 标签页数据准备（惰性：仅在对应标签页首次展示时调用）
  const ensureManageTabData = (tab: string) => {
    const record = manageRow.value;
    if (!record) return;
    if (tab === 'pageperm') {
      loadManagePagePerm(record);
    } else if (tab === 'plan') {
      preparePlanForm();
    } else if (tab === 'shops') {
      loadManageShops(record);
    } else if (tab === 'usage') {
      loadManageAiUsage(record);
    }
  };

  // 标签页切换时懒加载未加载过的数据
  watch(manageActiveTab, (tab) => {
    if (!manageVisible.value) return;
    if (manageLoadedTabs.value[tab]) return;
    manageLoadedTabs.value[tab] = true;
    ensureManageTabData(tab);
  });

  const openManageModal = (record: UserRow, tab = 'overview') => {
    manageRow.value = record;
    manageUserName.value =
      (record.merchantName && record.merchantName !== '-'
        ? record.merchantName
        : '') ||
      record.ownerDisplayName ||
      record.ownerUsername ||
      '-';
    manageActiveTab.value = tab;
    manageVisible.value = true;
    // 概览数据始终加载（套餐分配 / 保存均依赖 detailData）
    loadUserDetail(record);
    // 基础资料与行业与品牌为同步表单准备（行业页含品牌回填请求），随打开一并就绪
    prepareUserEditForm(record);
    prepareBindingEdit(record);
    expiryValue.value = record.expiresAt || undefined;
    editingTargetUserId.value = record.id;
    manageLoadedTabs.value = {
      overview: true,
      profile: true,
      industry: true,
      [tab]: true,
    };
    ensureManageTabData(tab);
  };

  // 弹窗内页脚 / 概览快捷按钮：切换到指定标签页
  const gotoManageTab = (tab: string) => {
    if (!manageVisible.value) return;
    if (manageActiveTab.value === tab) {
      ensureManageTabData(tab);
      return;
    }
    manageActiveTab.value = tab;
  };

  // --- 到期时间设置（概览标签页内嵌）---
  const serializeExpiry = (val?: Dayjs | string): string => {
    if (!val) return '';
    if (dayjs.isDayjs(val)) return val.format('YYYY-MM-DD HH:mm:ss');
    return String(val);
  };

  const clearExpiry = () => {
    expiryValue.value = undefined;
  };

  const saveExpiry = async () => {
    if (!editingTargetUserId.value) return;
    expirySaving.value = true;
    try {
      const val = expiryValue.value;
      const expiresAt = serializeExpiry(val);
      await updateMerchant(editingTargetUserId.value, { expiresAt });
      Message.success(expiresAt ? '到期时间已更新' : '已设为永久');
      if (manageRow.value?.id === editingTargetUserId.value) {
        manageRow.value = {
          ...manageRow.value,
          expiresAt: expiresAt || '',
        };
      }
      await loadData();
    } catch (error) {
      Message.error((error as Error).message || '到期时间设置失败');
    } finally {
      expirySaving.value = false;
    }
  };

  const isExpired = (value?: string) => {
    if (!value) return false;
    const parsed = dayjs(value);
    if (!parsed.isValid()) return false;
    return parsed.isBefore(dayjs());
  };

  // --- 行业绑定操作（原行业绑定管理页集成）---
  const getBinding = (userRow: UserRow): IndustryBindingItem | undefined =>
    bindingMap.value[userRow.id];

  // --- 今日 Token 用量展示 helper ---
  const getTokenUsage = (userRow: UserRow) => tokenUsageMap.value[userRow.id];

  const formatTokenCount = (value: number): string => {
    if (!value || value <= 0) return '0';
    return value.toLocaleString('en-US');
  };

  const bindingRequestCount = (userRow: UserRow): number =>
    getBinding(userRow)?.todayRequests ?? 0;

  // 准备「行业与品牌」标签页数据（打开管理弹窗时调用）
  const prepareBindingEdit = (record: UserRow) => {
    const binding = getBinding(record);
    bindingUserId.value = record.id;
    editingBindingRow.value = binding
      ? { ...binding }
      : {
          id: '',
          userId: record.id,
          merchantId: '',
          userName:
            record.merchantName ||
            record.ownerDisplayName ||
            record.ownerUsername ||
            '-',
          userPhone: record.ownerPhone || '',
          industryCode: '',
          industryName: '',
          subIndustry: '',
          boundAt: '',
          todayRequests: 0,
        };
    bindingForm.industryName = binding?.industryName || '';
    bindingForm.subIndustry = binding?.subIndustry || '';
    // 品牌列表：拉取当前商户已设置的品牌（失败时按空列表处理）
    brandRows.value = [''];
    getAdminMerchantBrands(record.id)
      .then(({ data }) => {
        const list = (data as any)?.data?.brands ?? (data as any)?.brands;
        brandRows.value = Array.isArray(list) && list.length ? [...list] : [''];
      })
      .catch(() => {});
    // 竞品品牌：同品牌列表模式回填（失败时按空列表处理）
    competitorBrandRows.value = [''];
    getAdminCompetitorBrands(record.id)
      .then(({ data }) => {
        const list = (data as any)?.data?.brands ?? (data as any)?.brands;
        competitorBrandRows.value =
          Array.isArray(list) && list.length ? [...list] : [''];
      })
      .catch(() => {});
  };

  const saveBinding = async () => {
    if (!bindingUserId.value) {
      Message.warning('请选择要设置行业的用户');
      return;
    }
    const industryName = bindingForm.industryName.trim();
    if (!industryName) {
      Message.warning('请输入行业');
      return;
    }
    const subIndustry = bindingForm.subIndustry.trim();
    // 品牌列表：清洗空白行后随行业绑定一并保存
    const brands = brandRows.value.map((b) => (b || '').trim()).filter(Boolean);
    // 竞品品牌：同样清洗（空列表 = 清空竞品品牌设置），最多 20 个
    const competitorBrands = competitorBrandRows.value
      .map((b) => (b || '').trim())
      .filter(Boolean)
      .slice(0, 20);
    bindingSaving.value = true;
    try {
      await Promise.all([
        updateAdminIndustryBinding(bindingUserId.value, industryName, subIndustry),
        updateAdminMerchantBrands(bindingUserId.value, brands),
        updateAdminCompetitorBrands(bindingUserId.value, competitorBrands),
      ]);
      Message.success('行业绑定与品牌保存成功');
      // 同步展示行，保持「行业与品牌」标签页描述区与表单一致
      if (editingBindingRow.value) {
        editingBindingRow.value = {
          ...editingBindingRow.value,
          industryName: industryName,
          subIndustry: subIndustry,
        };
      }
      loadData();
    } catch (error) {
      Message.error((error as Error).message || '保存失败');
    } finally {
      bindingSaving.value = false;
    }
  };

  // 抽屉内「清空细分行业」：仅清空细分行业，行业本身保持不变
  const clearSubIndustryFromDrawer = () => {
    if (!bindingUserId.value || !editingBindingRow.value?.industryName) return;
    Modal.warning({
      title: '清空细分行业',
      content: `确定要清空用户「${editingBindingRow.value?.userName || ''}」的细分行业吗？行业本身保持不变，AI 分析将不再聚焦细分品类。`,
      okText: '确认清空',
      hideCancel: false,
      onOk: async () => {
        try {
          await updateAdminIndustryBinding(
            bindingUserId.value,
            editingBindingRow.value!.industryName,
            ''
          );
          Message.success('细分行业已清空');
          if (editingBindingRow.value) {
            editingBindingRow.value = { ...editingBindingRow.value, subIndustry: '' };
          }
          bindingForm.subIndustry = '';
          loadData();
        } catch (error) {
          Message.error((error as Error).message || '清空细分行业失败');
        }
      },
    });
  };

  // 抽屉内「清空行业」：清除整条行业绑定，用户需在客户端重新选择行业
  const clearBindingFromDrawer = () => {
    if (!bindingUserId.value) return;
    Modal.warning({
      title: '清空行业',
      content: `确定要清除用户「${editingBindingRow.value?.userName || ''}」的行业绑定吗？清除后用户需在客户端重新选择行业，此操作不可恢复。`,
      okText: '确认清除',
      hideCancel: false,
      onOk: async () => {
        try {
          await deleteAdminIndustryBinding(bindingUserId.value);
          Message.success('行业绑定已清除，用户可在客户端重新选择');
          if (editingBindingRow.value) {
            editingBindingRow.value = {
              ...editingBindingRow.value,
              industryCode: '',
              industryName: '',
              subIndustry: '',
            };
          }
          bindingForm.industryName = '';
          bindingForm.subIndustry = '';
          loadData();
        } catch (error) {
          Message.error((error as Error).message || '清空行业绑定失败');
        }
      },
    });
  };

  const handleClearBinding = (record: UserRow) => {
    const targetId = record.id;
    Modal.warning({
      title: '清除行业绑定',
      content:
        '确定要清除该用户的行业绑定吗？清除后用户需在客户端重新选择行业，此操作不可恢复。',
      okText: '确认清除',
      hideCancel: false,
      onOk: async () => {
        try {
          await deleteAdminIndustryBinding(targetId);
          Message.success('行业绑定已清除，用户可在客户端重新选择');
          loadData();
        } catch (error) {
          Message.error((error as Error).message || '清除行业绑定失败');
        }
      },
    });
  };

  const handleResetDailyRequest = (record: UserRow) => {
    const targetId = record.id;
    const binding = getBinding(record);
    Modal.warning({
      title: '重置今日获取次数',
      content:
        binding && binding.todayRequests > 0
          ? '确定要重置该用户今日的行业数据获取次数吗？重置后用户当日可重新获取。'
          : '该用户今日暂无获取记录，是否仍要执行重置？',
      okText: '确认重置',
      onOk: async () => {
        try {
          const { data } = await resetAdminIndustryDailyRequest(targetId);
          const deleted = data?.deletedRequests ?? 0;
          Message.success(
            deleted > 0
              ? `已重置今日获取次数，删除 ${deleted} 条记录`
              : '该用户今日无获取记录，无需重置'
          );
          loadData();
        } catch (error) {
          Message.error((error as Error).message || '重置今日次数失败');
        }
      },
    });
  };

  // 准备「基础资料」标签页表单（打开管理弹窗时调用）
  const prepareUserEditForm = (record: UserRow) => {
    editingUserId.value = record.id;
    newPassword.value = '';
    userForm.merchantName =
      record.merchantName !== '-' ? record.merchantName : '';
    userForm.status = record.status || 'active';
    userForm.contactName = record.contactName || '';
    userForm.contactPhone = record.contactPhone || '';
    userForm.ownerDisplayName = record.ownerDisplayName || '';
    userForm.ownerPhone = record.ownerPhone !== '-' ? record.ownerPhone : '';
    userForm.ownerUsername = record.ownerUsername || '';
    userForm.email = record.email || '';
    // 绑定店铺 ID 按京东数字店铺ID 回显（内部店铺标识不展示，避免与管理员输入值错位）
    userForm.primaryShopId = (
      record.primaryShopJdId ||
      record.primaryShopId ||
      ''
    ).trim();
    userForm.dailyCollectLimit = record.dailyCollectLimit ?? 0;
    userForm.dailyAnalysisLimit = record.dailyAnalysisLimit ?? 1;
    userForm.collectAutoAssignTime = record.collectAutoAssignTime || '';
  };

  // 概览页「编辑基础资料」：用详情数据回填表单后切换到基础资料标签页
  const editFromDetail = () => {
    if (!detailData.value) return;
    prepareUserEditForm({
      id: detailData.value.id,
      merchantName: detailData.value.merchantName,
      merchantNo: detailData.value.merchantNo,
      planName: '',
      planCode: '',
      createdAtText: '',
      shopCount: detailData.value.shopCount,
      activeShopCount: detailData.value.activeShopCount,
      ownerName: '',
      ownerPhone: detailData.value.ownerPhone,
      ownerDisplayName: detailData.value.ownerDisplayName,
      ownerUsername: detailData.value.ownerUsername,
      email: detailData.value.email,
      contactName: detailData.value.contactName,
      contactPhone: detailData.value.contactPhone,
      status: detailData.value.status,
      updatedAtText: '',
      pagePermPlanId: detailData.value.pagePermPlanId || '',
      pagePermPlanName: detailData.value.pagePermPlanName || '',
      hasAllCategories: !!detailData.value.hasAllCategories,
      unlimitedCollect: !!detailData.value.unlimitedCollect,
      dailyCollectLimit: detailData.value.dailyCollectLimit ?? 0,
      unlimitedAnalysis: !!detailData.value.unlimitedAnalysis,
      dailyAnalysisLimit: detailData.value.dailyAnalysisLimit ?? 1,
      collectAutoAssignTime: detailData.value.collectAutoAssignTime || '',
      expiresAt: detailData.value.expiresAt || '',
      primaryShopId:
        detailData.value.primaryShopJdId ||
        detailData.value.primaryShopId ||
        '',
    });
    gotoManageTab('profile');
  };

  const saveUser = async () => {
    if (!editingUserId.value) return;
    if (!userForm.merchantName.trim()) {
      Message.warning('请填写用户显示名称');
      return;
    }
    const assignTime = userForm.collectAutoAssignTime.trim();
    if (assignTime && !/^([01]?\d|2[0-3]):[0-5]\d$/.test(assignTime)) {
      Message.warning('自动采集时刻格式应为 HH:MM（如 10:00）');
      return;
    }
    saving.value = true;
    let hasPasswordError = false;
    try {
      await updateMerchant(editingUserId.value, {
        merchantName: userForm.merchantName.trim(),
        status: userForm.status,
        contactName: userForm.contactName.trim(),
        contactPhone: userForm.contactPhone.trim(),
        ownerDisplayName: userForm.ownerDisplayName.trim(),
        ownerPhone: userForm.ownerPhone.trim(),
        ownerUsername: userForm.ownerUsername.trim(),
        email: userForm.email.trim(),
        primaryShopId: userForm.primaryShopId.trim(),
        dailyCollectLimit: Math.max(0, Math.floor(Number(userForm.dailyCollectLimit) || 0)),
        dailyAnalysisLimit: Math.max(0, Math.floor(Number(userForm.dailyAnalysisLimit) || 0)),
        collectAutoAssignTime: assignTime,
      });
      const pwd = newPassword.value.trim();
      if (pwd) {
        if (pwd.length < 6) {
          Message.warning('密码至少需要 6 位');
          hasPasswordError = true;
          return;
        }
        await resetMerchantPassword(editingUserId.value, pwd);
        Message.success('用户资料已更新，密码已重置');
      } else {
        Message.success('用户资料已更新');
      }
      await loadData();
      // 同步刷新概览展示（名称 / 状态等可能已变更）
      if (manageRow.value?.id === editingUserId.value) {
        loadUserDetail(manageRow.value);
      }
    } catch (error) {
      if (!hasPasswordError) {
        Message.error((error as Error).message || '用户资料保存失败');
      }
    } finally {
      saving.value = false;
    }
  };

  // --- 创建用户 ---
  const openCreateDrawer = () => {
    createForm.merchantName = '';
    createForm.username = '';
    createForm.password = '';
    createForm.status = 'active';
    createForm.ownerDisplayName = '';
    createForm.ownerPhone = '';
    createForm.email = '';
    createForm.contactName = '';
    createForm.contactPhone = '';
    createDrawerVisible.value = true;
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
    saving.value = true;
    try {
      await createMerchant({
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
      Message.success('用户创建成功');
      createDrawerVisible.value = false;
      await loadData();
    } catch (error) {
      const apiErr = error instanceof ApiError ? error : null;
      let message =
        apiErr?.message || (error as Error)?.message || '用户创建失败';
      if (apiErr?.code === 40901) {
        message = '该登录用户名已被使用';
      } else if (apiErr?.code === 40015) {
        message = '密码至少 6 位，建议包含字母和数字';
      } else if (apiErr?.code === 40013) {
        message = `字段格式不正确：${apiErr.field || '未知字段'}`;
      } else if (apiErr?.code === 40301) {
        message = '当前账号无权创建用户';
      } else if (apiErr?.code && apiErr.code >= 50000 && apiErr.traceId) {
        message = `${message}（traceId: ${apiErr.traceId}）`;
      }
      Message.error(message);
    } finally {
      saving.value = false;
    }
  };

  // --- 删除用户（彻底清空：业务数据 + 上传文件对象，不可恢复）---
  const handleDeleteUser = async (record: UserRow) => {
    try {
      const { data } = await deleteMerchant(record.id);
      const parts = [`已清空 ${data?.deletedRows ?? 0} 条数据`];
      if (data?.filesDeleted) parts.push(`文件对象 ${data.filesDeleted} 个`);
      Message.success(`用户已删除：${parts.join('，')}`);
      if (data?.warnings?.length) {
        Message.warning(`部分清理未完成：${data.warnings.join('；')}`);
      }
      await loadData();
    } catch (error) {
      Message.error((error as Error).message || '用户删除失败');
    }
  };

  // --- 套餐管理（套餐唯一来源：用户套餐 page_permission_plans，与列表「套餐档位」同源）---
  const loadPlanOptions = async () => {
    try {
      const { data } = await getAdminPagePermissionPlans();
      availablePlans.value = (data.rows || []).filter((p) => p.isActive);
    } catch (error) {
      Message.error((error as Error).message || '用户套餐列表加载失败');
    }
  };

  // 准备「用户套餐」标签页表单（首次展示时调用）
  const preparePlanForm = () => {
    loadPlanOptions();
    // 预选当前已绑定的用户套餐（与列表「套餐档位」列同一数据）
    planForm.planId = detailData.value?.pagePermPlanId || '';
    planForm.status = 'active';
    planForm.startedAt = dayjs().format('YYYY-MM-DD');
    planForm.expiredAt = dayjs().add(1, 'year').format('YYYY-MM-DD');
  };

  const savePlan = async () => {
    if (!detailData.value) return;
    if (!planForm.planId) {
      Message.warning('请选择用户套餐');
      return;
    }
    saving.value = true;
    try {
      await createAdminMerchantPlan({
        merchantId: detailData.value.merchantId || detailData.value.id,
        planId: planForm.planId,
        status: planForm.status,
        startedAt: planForm.startedAt,
        expiredAt: planForm.expiredAt,
      });
      Message.success('用户套餐已分配，页面权限已按该套餐同步');
      if (detailData.value) {
        const { data } = await getMerchantDetail(detailData.value.id);
        detailData.value = data.merchant;
        detailPlan.value = data.plan;
        detailSummary.value = data.summary || {};
      }
      await loadData();
    } catch (error) {
      Message.error((error as Error).message || '用户套餐分配失败');
    } finally {
      saving.value = false;
    }
  };

  // --- 店铺列表刷新 ---
  const refreshDrawerShops = async (merchantId: string) => {
    shopDrawerLoading.value = true;
    try {
      const { data } = await getAdminShopList({ merchantId });
      drawerShopRows.value = data.rows || [];
    } catch (error) {
      Message.error((error as Error).message || '店铺列表加载失败');
    } finally {
      shopDrawerLoading.value = false;
    }
  };

  // --- 状态切换 ---
  const handleStatusToggle = async (
    record: UserRow,
    value: boolean | string | number
  ) => {
    const newStatus = value === true ? 'active' : 'disabled';
    statusLoadingMap.value[record.id] = true;
    try {
      await updateMerchant(record.id, { status: newStatus });
      Message.success(`用户已${newStatus === 'active' ? '启用' : '停用'}`);
      await loadData();
    } catch (error) {
      Message.error((error as Error).message || '状态更新失败');
    } finally {
      statusLoadingMap.value[record.id] = false;
    }
  };

  const handleShopStatusToggle = async (
    record: AdminShopItem,
    value: boolean | string | number
  ) => {
    const newStatus = value === true ? 'active' : 'disabled';
    statusLoadingMap.value[record.id] = true;
    try {
      await updateAdminShop(record.id, { status: newStatus });
      Message.success(`店铺已${newStatus === 'active' ? '启用' : '停用'}`);
      await loadData();
      if (shopDrawerMerchantId.value) {
        await refreshDrawerShops(shopDrawerMerchantId.value);
      }
    } catch (error) {
      Message.error((error as Error).message || '状态更新失败');
    } finally {
      statusLoadingMap.value[record.id] = false;
    }
  };

  // --- 批量操作 ---
  const handleBatchStatus = async (targetStatus: string) => {
    if (selectedKeys.value.length === 0) return;
    const label = targetStatus === 'active' ? '启用' : '停用';
    const count = selectedKeys.value.length;
    Modal.warning({
      title: `确认批量${label}`,
      content: `确定要批量${label} ${count} 条用户记录吗？`,
      hideCancel: false,
      okText: `确认${label}`,
      onOk: async () => {
        batchLoading.value = true;
        let success = 0;
        let failed = 0;
        try {
          await Promise.all(
            selectedKeys.value.map(async (id) => {
              try {
                await updateMerchant(id, { status: targetStatus });
                success += 1;
              } catch {
                failed += 1;
              }
            })
          );
          Message.success(
            `批量操作完成：成功 ${success} 条${
              failed > 0 ? `，失败 ${failed} 条` : ''
            }`
          );
          selectedKeys.value = [];
          await loadData();
        } catch (error) {
          Message.error((error as Error).message || '批量操作失败');
        } finally {
          batchLoading.value = false;
        }
      },
    });
  };

  // 加载「店铺」标签页店铺列表（首次展示时调用）
  const loadManageShops = (record: UserRow) => {
    const merchant = merchantRows.value.find((m) => m.id === record.id);
    shopDrawerMerchantId.value = merchant?.merchantId || record.id;
    refreshDrawerShops(shopDrawerMerchantId.value);
  };

  // --- 店铺编辑抽屉 ---
  const openShopEditDrawer = (record: AdminShopItem) => {
    editingShopId.value = record.id;
    shopForm.jdShopId = record.jdShopId || '';
    shopForm.shopName = record.shopName || '';
    shopForm.shopType = record.shopType || '';
    shopForm.status = record.status || 'active';
    shopEditDrawerVisible.value = true;
  };

  const saveShop = async () => {
    if (!editingShopId.value) return;
    if (!shopForm.shopName.trim()) {
      Message.warning('请填写店铺名称');
      return;
    }
    saving.value = true;
    try {
      await updateAdminShop(editingShopId.value, {
        jdShopId: shopForm.jdShopId.trim(),
        shopName: shopForm.shopName.trim(),
        shopType: shopForm.shopType,
        status: shopForm.status,
      });
      Message.success('店铺信息已更新');
      shopEditDrawerVisible.value = false;
      await loadData();
      if (shopDrawerMerchantId.value) {
        await refreshDrawerShops(shopDrawerMerchantId.value);
      }
    } catch (error) {
      Message.error((error as Error).message || '店铺信息保存失败');
    } finally {
      saving.value = false;
    }
  };

  // --- 无限换行业开关 ---
  const handleIndustrySwitchToggle = async (record: UserRow, val: boolean) => {
    industryLoadingMap.value[record.id] = true;
    try {
      await updateMerchant(record.id, { hasAllCategories: val === true });
      Message.success(val ? '已开启无限换行业' : '已关闭无限换行业');
      await loadData();
    } catch (error) {
      Message.error((error as Error).message || '更新失败');
    } finally {
      industryLoadingMap.value[record.id] = false;
    }
  };

  // --- AI 用量数据（「AI 用量」标签页）---
  const loadManageAiUsage = async (record: UserRow) => {
    aiUsageUserName.value = record.merchantName || record.merchantNo;
    aiUsageRows.value = [];
    aiUsageRequestSum.value = 0;
    aiUsageTokenSum.value = 0;
    aiUsageTodayRequests.value = 0;
    aiUsageTodayTokens.value = 0;
    aiUsageMonthRequests.value = 0;
    aiUsageMonthTokens.value = 0;
    aiUsageLoading.value = true;
    try {
      const resp = await getAdminAIUserUsage(record.id);
      const { data } = resp;
      aiUsageRows.value = data.rows || [];
      aiUsageRequestSum.value = data.requestSum || 0;
      aiUsageTokenSum.value = data.tokenSum || 0;
      aiUsageTodayRequests.value = data.todayRequests || 0;
      aiUsageTodayTokens.value = data.todayTokens || 0;
      aiUsageMonthRequests.value = data.monthRequests || 0;
      aiUsageMonthTokens.value = data.monthTokens || 0;
    } catch (error) {
      Message.error((error as Error).message || 'AI 用量查询失败');
    } finally {
      aiUsageLoading.value = false;
    }
  };
  const downloadCSV = (content: string, filename: string) => {
    const blob = new Blob([content], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${filename}_${dayjs().format('YYYYMMDD_HHmmss')}.csv`;
    link.click();
    URL.revokeObjectURL(url);
    Message.success(`${filename}已导出`);
  };

  const exportUsersCSV = () => {
    const rows = userRows.value;
    if (rows.length === 0) {
      Message.warning('当前没有可导出的用户数据');
      return;
    }
    const headers = [
      '用户显示名称',
      '用户编号',
      '联系人',
      '联系电话',
      '店铺数',
      '活跃店铺',
      '套餐',
      '状态',
      '注册时间',
      '更新时间',
    ];
    const lines = rows.map((r) =>
      [
        r.merchantName,
        r.merchantNo,
        r.ownerName,
        r.ownerPhone,
        String(r.shopCount),
        String(r.activeShopCount),
        r.planName,
        r.status === 'active' ? '正常' : '停用',
        r.createdAtText,
        r.updatedAtText,
      ]
        .map((v) => `"${String(v).replace(/"/g, '""')}"`)
        .join(',')
    );
    downloadCSV(`\uFEFF${headers.join(',')}\n${lines.join('\n')}`, '用户列表');
  };

  // --- Hero 动作 ---
  const handleHeroAction = (action: string) => {
    if (action === '刷新全部') {
      loadData();
    } else if (action === '导出CSV') {
      exportUsersCSV();
    } else if (action === '用户标签') {
      goToMerchantTag();
    }
  };

  // --- 页面权限配置 ---
  function buildPermTree(nodes: PagePermissionNode[]): PagePermTreeNode[] {
    return nodes.map((n) => ({
      key: n.id,
      title: n.labelEn ? `${n.label}（${n.labelEn}）` : n.label,
      children:
        n.children && n.children.length > 0
          ? buildPermTree(n.children)
          : undefined,
    }));
  }

  function flattenPermLeafIds(nodes: PagePermissionNode[]): string[] {
    const out: string[] = [];
    const walk = (list: PagePermissionNode[]) => {
      list.forEach((n) => {
        if (n.children && n.children.length > 0) walk(n.children);
        else out.push(n.id);
      });
    };
    walk(nodes);
    return out;
  }

  // 加载「页面权限」标签页数据（首次展示时调用）
  const loadManagePagePerm = async (record: UserRow) => {
    pagePermUserId.value = record.id;
    pagePermUserName.value = record.merchantName;
    pagePermCheckedKeys.value = [];
    pagePermLoading.value = true;
    try {
      const catalogRes = await getPagePermissionCatalog();
      const catalog = catalogRes.data.catalog || [];
      pagePermTreeData.value = buildPermTree(catalog);
      pagePermLeafIds.value = flattenPermLeafIds(catalog);
      pagePermExpandedKeys.value = buildPermTree(catalog).map((t) => t.key);
      const permRes = await getUserPagePermissions(record.id);
      pagePermCheckedKeys.value = (permRes.data.pageIds || []).filter((id) =>
        pagePermLeafIds.value.includes(id)
      );
    } catch (error) {
      Message.error((error as Error).message || '页面权限加载失败');
    } finally {
      pagePermLoading.value = false;
    }
  };

  const handlePagePermCheck = (
    checkedKeys: (string | number)[] | { checked: (string | number)[] }
  ) => {
    pagePermCheckedKeys.value = (
      Array.isArray(checkedKeys) ? checkedKeys : checkedKeys.checked || []
    ).map(String);
  };

  const setAllPermLeaves = (checked: boolean) => {
    pagePermCheckedKeys.value = checked ? [...pagePermLeafIds.value] : [];
  };

  const checkAllPermLeaves = () => setAllPermLeaves(true);

  const clearAllPermLeaves = () => setAllPermLeaves(false);

  const savePagePermission = async () => {
    if (!pagePermUserId.value) return;
    pagePermSaving.value = true;
    try {
      // 仅保存叶子页面 id（分组节点为目录结构，不落库）
      const leaves = pagePermCheckedKeys.value.filter((id) =>
        pagePermLeafIds.value.includes(id)
      );
      await saveUserPagePermissions(pagePermUserId.value, leaves);
      Message.success('页面权限已保存，用户重新登录后生效');
    } catch (error) {
      Message.error((error as Error).message || '页面权限保存失败');
    } finally {
      pagePermSaving.value = false;
    }
  };

  // --- 套餐档位徽标（列表「套餐档位」列）：Ultra 金 / Max 紫 / Pro 蓝 ---
  function userLevelColor(name: string) {
    const n = (name || '').toUpperCase();
    if (n.includes('ULTRA')) return 'gold';
    if (n.includes('MAX')) return 'purple';
    if (n.includes('PRO')) return 'arcoblue';
    return 'gray';
  }

  // --- 生命周期 --
  onMounted(() => {
    loadData();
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
  .filter-card {
    margin-top: 12px;
    padding-bottom: 0;
  }
  .batch-bar {
    margin-top: 12px;
    padding: 10px 16px;
    background: var(--color-fill-1);
    border-radius: 8px;
  }
  .batch-text {
    color: var(--color-text-2);
    font-size: 13px;
  }
  .tab-pane {
    margin-top: 16px;
  }
  .notice {
    margin-bottom: 16px;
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
  .industry-cell {
    display: inline-flex;
    flex-direction: column;
    align-items: flex-start;
    cursor: pointer;
    border-radius: 4px;
    padding: 2px 4px;
    margin: -2px -4px;
    transition: background-color 0.2s;
  }
  .industry-cell:hover {
    background-color: var(--color-fill-2);
  }
  .industry-edit-link {
    margin-top: 2px;
    font-size: 12px;
    color: rgb(var(--arcoblue-6));
    visibility: hidden;
  }
  .industry-cell:hover .industry-edit-link {
    visibility: visible;
  }
  .shop-count-text {
    font-size: 13px;
    color: rgb(var(--gray-10));
  }
  .detail-plan-section {
    margin-top: 24px;
  }
  .detail-shops-section {
    margin-top: 24px;
  }
  .detail-section-title {
    margin-bottom: 12px;
    font-size: 15px;
    font-weight: 600;
    color: rgb(var(--gray-10));
  }
  .detail-shops-title {
    margin-bottom: 12px;
    font-size: 15px;
    font-weight: 600;
    color: rgb(var(--gray-10));
  }
  .pageperm-notice {
    margin-bottom: 12px;
  }
  .pageperm-toolbar {
    margin-bottom: 4px;
  }
  .page-perm-tree {
    max-height: 420px;
    overflow-y: auto;
  }
  /* 统一管理弹窗：各标签页底部操作区 */
  .manage-tab-footer {
    display: flex;
    justify-content: flex-end;
    margin-top: 16px;
    padding-top: 12px;
    border-top: 1px solid var(--color-fill-3);
  }
  /* 「基础资料」标签页：分区容器（与概览分区风格一致） */
  .profile-section {
    margin-top: 24px;
  }
  .profile-section:first-child {
    margin-top: 0;
  }
  /* 「概览」标签页：到期时间设置区块 */
  .detail-expiry-section {
    margin-top: 16px;
    padding-top: 12px;
    border-top: 1px solid var(--color-fill-3);
  }
  /* 「AI 用量」标签页：汇总行 */
  .aiusage-summary {
    margin-bottom: 12px;
    color: var(--color-text-2);
  }
</style>
