<template>
  <div class="page">
    <PageHero
      title="采集流程组管理"
      subtitle="Collect Flow Management"
      description="管理员仅需配置每个需要识别的页面 URL。客户端访问 URL → 选择昨日 → 缓慢下拉到底触发懒加载 → 提取 DOM XML + 截图交给视觉模型归类；全部页面完成后合并交给 DeepSeek 生成完整店铺经营日报并入库。"
      primary-action="刷新"
      :actions="['刷新']"
      @action-click="handleHeroAction"
    />

    <a-card :bordered="false" class="section-card section-gap">
      <a-tabs v-model:active-key="activeTab">
        <a-tab-pane key="flows" title="流程组列表">
          <a-space wrap size="large" class="filter-bar">
            <a-select
              v-model="filters.status"
              allow-clear
              placeholder="按状态筛选"
              style="width: 160px"
            >
              <a-option value="draft">草稿</a-option>
              <a-option value="published">已发布</a-option>
            </a-select>
            <a-button type="primary" :loading="loading" @click="loadFlows">
              查询
            </a-button>
            <a-button @click="resetFilters">重置</a-button>
            <a-button type="primary" status="success" @click="openCreateDrawer">
              新建流程组
            </a-button>
          </a-space>

          <a-table
            class="data-table"
            :bordered="false"
            :columns="flowColumns"
            :data="flowRows"
            row-key="id"
            :loading="loading"
            :pagination="{ pageSize: 10, showTotal: true }"
            :scroll="{ x: 1000 }"
            :empty-description="emptyText"
          >
            <template #flow="{ record }">
              <div class="main-cell">{{ record.flowName }}</div>
              <div class="sub-cell">{{ record.flowCode }}</div>
            </template>
            <template #status="{ record }">
              <a-tag
                :color="
                  record.status === 'published'
                    ? 'green'
                    : record.status === 'draft'
                    ? 'orange'
                    : 'gray'
                "
              >
                {{ statusText(record.status) }}
              </a-tag>
            </template>
            <template #publishedAt="{ record }">
              {{ formatTime(record.publishedAt) }}
            </template>
            <template #updatedAt="{ record }">
              {{ formatTime(record.updatedAt) }}
            </template>
            <template #action="{ record }">
              <a-space>
                <a-button
                  size="mini"
                  type="text"
                  @click="openEditDrawer(record)"
                >
                  编辑
                </a-button>
                <a-popconfirm
                  content="发布后该流程组将被客户端按该版本执行，确认发布？"
                  @ok="handlePublish(record)"
                >
                  <a-button
                    size="mini"
                    type="text"
                    status="success"
                    :disabled="record.status === 'published'"
                  >
                    发布
                  </a-button>
                </a-popconfirm>
                <a-popconfirm
                  content="删除后不可恢复，确认删除该流程组？"
                  @ok="handleDelete(record)"
                >
                  <a-button size="mini" type="text" status="danger">
                    删除
                  </a-button>
                </a-popconfirm>
              </a-space>
            </template>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="runs" title="执行记录">
          <a-space wrap size="large" class="filter-bar">
            <a-input
              v-model="runFilters.flowCode"
              placeholder="按流程组标识筛选"
              style="width: 220px"
              allow-clear
              @press-enter="loadRuns"
            />
            <a-select
              v-model="runFilters.status"
              allow-clear
              placeholder="按执行状态筛选"
              style="width: 160px"
            >
              <a-option value="running">执行中</a-option>
              <a-option value="success">成功</a-option>
              <a-option value="failed">失败</a-option>
            </a-select>
            <a-button
              type="primary"
              :loading="runningLoading"
              @click="loadRuns"
            >
              查询
            </a-button>
            <a-button @click="resetRunFilters">重置</a-button>
          </a-space>

          <a-table
            class="data-table"
            :bordered="false"
            :columns="runColumns"
            :data="runRows"
            row-key="id"
            :loading="runningLoading"
            :pagination="{ pageSize: 10, showTotal: true }"
            :scroll="{ x: 1150 }"
          >
            <template #runCode="{ record }">
              <div class="main-cell">{{ record.flowCode }}</div>
              <div class="sub-cell"
                >v{{ record.flowVersion }} · 数据日
                {{ record.factDate || '-' }}</div
              >
            </template>
            <template #account="{ record }">
              <div class="sub-cell">商户 {{ record.merchantId || '-' }}</div>
              <div class="sub-cell">店铺 {{ record.shopId || '-' }}</div>
            </template>
            <template #status="{ record }">
              <a-tag :color="runStatusColor(record.status)">
                {{ runStatusText(record.status) }}
              </a-tag>
            </template>
            <template #startedAt="{ record }">
              {{ formatTime(record.startedAt) }}
            </template>
            <template #finishedAt="{ record }">
              {{ formatTime(record.finishedAt) }}
            </template>
            <template #action="{ record }">
              <a-button size="mini" type="text" @click="openRunDetail(record)">
                查看详情
              </a-button>
            </template>
          </a-table>
        </a-tab-pane>
      </a-tabs>
    </a-card>

    <!-- 流程组新建 / 编辑弹窗（居中）：仅维护页面 URL 列表 -->
    <a-modal
      width="920"
      :align-center="true"
      class="collect-flow-modal"
      :title="
        isCreating ? '新建采集流程组' : `编辑流程组：${form.flowCode || ''}`
      "
      :visible="drawerVisible"
      unmount-on-close
      :mask-closable="false"
      @cancel="drawerVisible = false"
    >
      <a-spin :loading="detailLoading" style="width: 100%">
        <a-form
          :model="form"
          layout="vertical"
          :auto-label-width="true"
          class="editor-form"
        >
          <template v-if="isCreating">
            <a-form-item
              field="flowCode"
              label="流程组标识（flowCode）"
              required
            >
              <a-input
                v-model="form.flowCode"
                placeholder="客户端按此标识拉取流程组，发布前需唯一"
              />
            </a-form-item>
          </template>
          <a-form-item field="flowName" label="流程组名称" required>
            <a-input v-model="form.flowName" placeholder="请输入流程组名称" />
          </a-form-item>
          <a-form-item field="description" label="描述">
            <a-textarea
              v-model="form.description"
              placeholder="说明该流程组的采集目标与用途"
              :auto-size="{ minRows: 2, maxRows: 4 }"
            />
          </a-form-item>

          <a-form-item
            label="待识别页面（客户端将逐个访问，选择昨日并截图交给视觉模型归类）"
          >
            <div class="pages-wrap">
              <a-button
                type="outline"
                size="small"
                class="add-page-btn"
                @click="addPage"
              >
                + 添加页面
              </a-button>
              <div
                v-for="(page, index) in form.pages"
                :key="index"
                class="page-row"
              >
                <div class="page-head">
                  <a-tag>页面 {{ index + 1 }}</a-tag>
                  <a-space size="small">
                    <span class="seq-label">
                      序号
                      <a-input-number
                        v-model="page.seq"
                        :min="1"
                        :max="999"
                        size="small"
                        :style="{ width: '80px' }"
                      />
                    </span>
                    <a-button
                      size="mini"
                      type="text"
                      status="danger"
                      @click="removePage(index)"
                    >
                      删除
                    </a-button>
                  </a-space>
                </div>
                <a-grid :cols="24" :col-gap="12">
                  <a-grid-item :span="12">
                    <span class="page-label">页面 URL *</span>
                    <a-input
                      v-model="page.url"
                      placeholder="https://sz.jd.com/szweb/..."
                    />
                  </a-grid-item>
                  <a-grid-item :span="4">
                    <span class="page-label">采集模式</span>
                    <a-select v-model="page.collectMode">
                      <a-option value="">AI 归类（并入日报）</a-option>
                      <a-option value="structured">结构化直采（单独入库）</a-option>
                    </a-select>
                  </a-grid-item>
                  <a-grid-item :span="4">
                    <span class="page-label">页面类型</span>
                    <a-input
                      v-model="page.pageType"
                      placeholder="如 流量概况"
                    />
                  </a-grid-item>
                  <a-grid-item :span="4">
                    <span class="page-label">来源类型</span>
                    <a-input
                      v-model="page.sourceType"
                      :placeholder="
                        isStructuredPage(page)
                          ? '结构化直采页必填'
                          : '如 flow-summary'
                      "
                    />
                  </a-grid-item>
                </a-grid>
                <a-collapse class="script-collapse" :bordered="false">
                  <a-collapse-item
                    :name="`scripts-${index}`"
                    :header="
                      isStructuredPage(page)
                        ? '结构化直采脚本（必填：脚本自行完成交互与提取）'
                        : '可选定制脚本（留空使用内置通用脚本）'
                    "
                  >
                    <div class="script-row">
                      <span class="page-label">日期脚本 dateScript</span>
                      <a-textarea
                        v-model="page.dateScript"
                        placeholder="自定义「选择昨日日期」JS：切换页面日期控件至昨日并返回任意值；留空自动用内置多策略"
                        :auto-size="{ minRows: 1, maxRows: 4 }"
                      />
                    </div>
                    <div class="script-row">
                      <span class="page-label">提取脚本 extractScript</span>
                      <a-textarea
                        v-model="page.extractScript"
                        :placeholder="
                          isStructuredPage(page)
                            ? '结构化直采脚本：自行完成页面交互与提取，返回 { summary, dataGroups:[{ group, items:[{ name, value }] }] }；可用占位符 {{subIndustry}}（用户细分行业）/ {{factDate}}（数据日）'
                            : '自定义「提取 DOM XML」JS：返回页面文本字符串；留空自动用内置通用提取脚本'
                        "
                        :auto-size="{ minRows: 1, maxRows: 4 }"
                      />
                    </div>
                    <div class="script-row">
                      <span class="page-label">翻页脚本 paginateScript</span>
                      <a-textarea
                        v-model="page.paginateScript"
                        placeholder="自定义「翻页」JS：点击下一页并返回 'clicked'，无下一页返回其他值；留空自动用内置通用翻页脚本"
                        :auto-size="{ minRows: 1, maxRows: 4 }"
                      />
                    </div>
                  </a-collapse-item>
                </a-collapse>
                <div class="page-hint">
                  <a-typography-text
                    v-if="isStructuredPage(page)"
                    type="secondary"
                    :font-size="12"
                  >
                    结构化直采：脚本自行完成页面交互与提取并返回结构化结果，跳过分页与
                    AI 单页归类（不计 AI 额度），由采集端在日报汇总后按本页「来源类型」
                    单独入库（供行业快照/行业分析消费），因此来源类型必填。
                  </a-typography-text>
                  <a-typography-text v-else type="secondary" :font-size="12">
                    平台访问该 URL 后自动选择「昨日」→ 缓慢下拉到底触发懒加载
                    → 提取 DOM XML 交给模型单页归类，最终并入当日店铺经营日报。
                  </a-typography-text>
                </div>
              </div>
              <a-empty
                v-if="form.pages.length === 0"
                :description="'请添加至少 1 个待识别页面 URL'"
                :style="{ padding: '8px 0' }"
              />
            </div>
          </a-form-item>
          <a-form-item label="流程登录策略">
            <div class="policy-wrap">
              <div class="policy-row">
                <span class="page-label">登录检测 JS（loginCheckJs）</span>
                <a-textarea
                  v-model="form.policy.loginCheckJs"
                  placeholder="可选：返回未登录匹配词的自定义 JS（返回空串=已登录）；留空客户端回退内置默认登录检测"
                  :auto-size="{ minRows: 1, maxRows: 3 }"
                />
              </div>
              <div class="policy-row">
                <span class="page-label">未登录跳转地址（goto）</span>
                <a-input
                  v-model="form.policy.onNotLoggedIn.goto"
                  placeholder="未登录时跳转地址（缺省 https://shop.jd.com/jdm/home）"
                />
              </div>
              <div class="policy-row">
                <a-checkbox v-model="form.policy.onNotLoggedIn.stop">
                  未登录时停止本次采集
                </a-checkbox>
              </div>
              <div class="page-hint">
                <a-typography-text type="secondary" :font-size="12">
                  纯配置驱动：采集前按本策略检测登录态，未登录则跳转、并按需停止采集。
                  修改后重新发布，客户端无需升级即生效。
                </a-typography-text>
              </div>
            </div>
          </a-form-item>
        </a-form>
      </a-spin>

      <template #footer>
        <a-space>
          <a-button @click="drawerVisible = false">取消</a-button>
          <a-button type="primary" :loading="saving" @click="saveFlow">
            保存
          </a-button>
        </a-space>
      </template>
    </a-modal>

    <!-- 执行记录详情弹窗 -->
    <a-modal
      :width="780"
      title="执行记录详情"
      :visible="runDetailVisible"
      :footer="false"
      :modal-style="{ borderRadius: '14px' }"
      unmount-on-close
      @cancel="runDetailVisible = false"
    >
      <a-spin :loading="runDetailLoading" style="width: 100%">
        <template v-if="runDetail">
          <a-descriptions :column="2" bordered size="small">
            <a-descriptions-item label="流程组标识">
              {{ runDetail.flowCode }}
            </a-descriptions-item>
            <a-descriptions-item label="流程组版本">
              v{{ runDetail.flowVersion }}
            </a-descriptions-item>
            <a-descriptions-item label="数据日期（昨日）">
              {{ runDetail.factDate || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="状态">
              <a-tag :color="runStatusColor(runDetail.status)">
                {{ runStatusText(runDetail.status) }}
              </a-tag>
            </a-descriptions-item>
            <a-descriptions-item label="商户 / 店铺">
              {{ runDetail.merchantId || '-' }} / {{ runDetail.shopId || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="开始 / 结束">
              {{ formatTime(runDetail.startedAt) }} ~
              {{ formatTime(runDetail.finishedAt) }}
            </a-descriptions-item>
            <a-descriptions-item
              v-if="runDetail.errorMessage"
              label="错误信息"
              :span="2"
            >
              {{ runDetail.errorMessage }}
            </a-descriptions-item>
          </a-descriptions>

          <a-divider>总体分析结果（summary）</a-divider>
          <div v-if="!summaryText" class="empty-block">
            该记录暂无总体分析结果。
          </div>
          <pre v-else class="summary-pre">{{ summaryText }}</pre>

          <a-divider>页面归类结果（pagesResult）</a-divider>
          <div v-if="pagesResultRows.length === 0" class="empty-block">
            该记录暂无页面结果。
          </div>
          <div
            v-for="(item, index) in pagesResultRows"
            :key="index"
            class="page-result-row"
          >
            <div class="page-result-head">
              <a-tag>页面 {{ pageResultSeq(item) }}</a-tag>
              <a-tag color="arcoblue">{{ pageResultUrl(item) }}</a-tag>
              <a-tag :color="pageResultStatusColor(item)">
                {{ pageResultStatus(item) }}
              </a-tag>
            </div>
            <pre class="page-result-pre">{{ prettyPageResult(item) }}</pre>
          </div>
        </template>
      </a-spin>
    </a-modal>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import dayjs from 'dayjs';
  import { Message } from '@arco-design/web-vue';
  import type { TableColumnData } from '@arco-design/web-vue';
  import PageHero from '@/views/admin/shared/page-hero.vue';
  import {
    createAdminCollectFlow,
    deleteAdminCollectFlow,
    getAdminCollectFlow,
    getAdminCollectFlowRunDetail,
    getAdminCollectFlowRuns,
    getAdminCollectFlows,
    publishAdminCollectFlow,
    updateAdminCollectFlow,
    type CollectFlowDetail,
    type CollectFlowLoginPolicy,
    type CollectFlowListItem,
    type CollectFlowRunDetail,
    type CollectFlowRunItem,
  } from '@/api/admin';

  const loading = ref(false);
  const saving = ref(false);
  const detailLoading = ref(false);
  const drawerVisible = ref(false);
  const isCreating = ref(false);
  const activeTab = ref('flows');
  const editingId = ref('');

  const filters = reactive<{ status?: string }>({ status: undefined });
  const flowRows = ref<CollectFlowListItem[]>([]);

  const runFilters = reactive<{
    flowCode?: string;
    status?: string;
  }>({ flowCode: undefined, status: undefined });
  const runningLoading = ref(false);
  const runRows = ref<CollectFlowRunItem[]>([]);

  const runDetailVisible = ref(false);
  const runDetailLoading = ref(false);
  const runDetail = ref<CollectFlowRunDetail | null>(null);

  const pagesResultRows = computed<Array<Record<string, unknown>>>(() => {
    const items = runDetail.value?.pagesResult ?? [];
    return items as Array<Record<string, unknown>>;
  });

  const summaryText = computed(() => {
    const s = runDetail.value?.summary;
    if (!s) return '';
    if (typeof s === 'string') return s;
    return JSON.stringify(s, null, 2);
  });

  const emptyText = '暂无采集流程组，可点击「新建流程组」创建草稿。';

  interface EditorPage {
    seq: number;
    url: string;
    pageType: string;
    sourceType: string;
    collectMode: string;
    dateScript: string;
    extractScript: string;
    paginateScript: string;
  }

  const emptyPage = (): EditorPage => ({
    seq: 1,
    url: '',
    pageType: '',
    sourceType: '',
    collectMode: '',
    dateScript: '',
    extractScript: '',
    paginateScript: '',
  });

  // 结构化直采页（collectMode=structured）：脚本自包含，需填来源类型与其交互提取脚本
  const isStructuredPage = (page: EditorPage) =>
    (page.collectMode || '').trim() === 'structured';

  const form = reactive<{
    flowCode: string;
    flowName: string;
    description: string;
    pages: EditorPage[];
    policy: {
      loginCheckJs: string;
      onNotLoggedIn: { goto: string; stop: boolean };
    };
  }>({
    flowCode: '',
    flowName: '',
    description: '',
    pages: [emptyPage()],
    policy: { loginCheckJs: '', onNotLoggedIn: { goto: '', stop: true } },
  });

  function statusText(status: string) {
    if (status === 'draft') return '草稿';
    if (status === 'published') return '已发布';
    return status;
  }

  function formatTime(value?: string) {
    if (!value) return '-';
    const parsed = dayjs(value);
    return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : value;
  }

  function runStatusText(status: string) {
    if (status === 'running') return '执行中';
    if (status === 'success') return '成功';
    if (status === 'failed') return '失败';
    return status;
  }

  function runStatusColor(status: string) {
    if (status === 'running') return 'arcoblue';
    if (status === 'success') return 'green';
    if (status === 'failed') return 'red';
    return 'gray';
  }

  const flowColumns: TableColumnData[] = [
    { title: '流程组', slotName: 'flow' },
    { title: '状态', slotName: 'status', width: 120 },
    { title: '版本', dataIndex: 'versionNo', width: 90 },
    { title: '页面数', dataIndex: 'pageCount', width: 90 },
    { title: '发布时间', slotName: 'publishedAt', width: 160 },
    { title: '更新时间', slotName: 'updatedAt', width: 170 },
    { title: '操作', slotName: 'action', width: 180, fixed: 'right' },
  ];

  const runColumns: TableColumnData[] = [
    { title: '记录', slotName: 'runCode', width: 220 },
    { title: '商户 / 店铺', slotName: 'account' },
    { title: '状态', slotName: 'status', width: 100 },
    { title: '开始时间', slotName: 'startedAt', width: 160 },
    { title: '结束时间', slotName: 'finishedAt', width: 160 },
    { title: '操作', slotName: 'action', width: 110, fixed: 'right' },
  ];

  const loadFlows = async () => {
    loading.value = true;
    try {
      const { data } = await getAdminCollectFlows({
        status: filters.status || undefined,
      });
      const list = data.list || [];
      flowRows.value = list.map((item) => ({ ...item }));
    } catch (error) {
      Message.error((error as Error).message || '流程组列表加载失败');
    } finally {
      loading.value = false;
    }
  };

  const resetFilters = () => {
    filters.status = undefined;
    loadFlows();
  };

  const loadRuns = async () => {
    runningLoading.value = true;
    try {
      const { data } = await getAdminCollectFlowRuns({
        flowCode: runFilters.flowCode || undefined,
        status: runFilters.status || undefined,
        limit: 50,
      });
      const list = data.list || [];
      runRows.value = list.map((item) => ({ ...item }));
    } catch (error) {
      Message.error((error as Error).message || '执行记录加载失败');
    } finally {
      runningLoading.value = false;
    }
  };

  const resetRunFilters = () => {
    runFilters.flowCode = undefined;
    runFilters.status = undefined;
    loadRuns();
  };

  const openCreateDrawer = () => {
    isCreating.value = true;
    form.flowCode = '';
    form.flowName = '';
    form.description = '';
    form.pages = [emptyPage()];
    drawerVisible.value = true;
  };

  const openEditDrawer = async (record: CollectFlowListItem) => {
    isCreating.value = false;
    editingId.value = record.id;
    drawerVisible.value = true;
    detailLoading.value = true;
    try {
      const { data } = await getAdminCollectFlow(record.id);
      const detail: CollectFlowDetail = data;
      form.flowCode = detail.flowCode;
      form.flowName = detail.flowName;
      form.description = detail.description || '';
      form.pages =
        (detail.pages || []).length > 0
          ? (detail.pages || []).map((p) => ({
              seq: p.seq || 0,
              url: p.url || '',
              pageType: p.pageType || '',
              sourceType: p.sourceType || '',
              collectMode: p.collectMode || '',
              dateScript: p.dateScript || '',
              extractScript: p.extractScript || '',
              paginateScript: p.paginateScript || '',
            }))
          : [emptyPage()];
      // 补齐缺失的 seq
      form.pages.forEach((p, i) => {
        if (!p.seq || p.seq <= 0) p.seq = i + 1;
      });
      form.policy = {
        loginCheckJs: detail.policy?.loginCheckJs || '',
        onNotLoggedIn: {
          goto: detail.policy?.onNotLoggedIn?.goto || '',
          stop: detail.policy?.onNotLoggedIn?.stop !== false,
        },
      };
    } catch (error) {
      Message.error((error as Error).message || '流程组详情加载失败');
      drawerVisible.value = false;
    } finally {
      detailLoading.value = false;
    }
  };

  const addPage = () => {
    const next = emptyPage();
    next.seq = form.pages.length + 1;
    form.pages.push(next);
  };

  const removePage = (index: number) => {
    form.pages.splice(index, 1);
    form.pages.forEach((p, i) => {
      if (!p.seq || p.seq <= 0) p.seq = i + 1;
    });
  };

  // 校验并返回待提交的页面数组
  function buildPages(): Array<{
    seq: number;
    url: string;
    pageType?: string;
    sourceType?: string;
    collectMode?: string;
    dateScript?: string;
    extractScript?: string;
    paginateScript?: string;
  }> {
    const result: Array<{
      seq: number;
      url: string;
      pageType?: string;
      sourceType?: string;
      collectMode?: string;
      dateScript?: string;
      extractScript?: string;
      paginateScript?: string;
    }> = [];
    for (let i = 0; i < form.pages.length; i += 1) {
      const p = form.pages[i];
      const url = (p.url || '').trim();
      if (!url) {
        Message.error(`第 ${i + 1} 个页面缺少 URL`);
        throw new Error('missing url');
      }
      // 结构化直采页：来源类型决定入库与行业快照归属，脚本必填（无脚本则退化为无结果）
      const collectMode = (p.collectMode || '').trim();
      if (collectMode === 'structured') {
        if (!(p.sourceType || '').trim()) {
          Message.error(`第 ${i + 1} 个页面为结构化直采页，必须填写「来源类型」`);
          throw new Error('missing sourceType');
        }
        if (!(p.extractScript || '').trim()) {
          Message.error(`第 ${i + 1} 个页面为结构化直采页，必须填写「提取脚本」`);
          throw new Error('missing extractScript');
        }
      }
      result.push({
        seq: i + 1,
        url,
        pageType: (p.pageType || '').trim() || undefined,
        sourceType: (p.sourceType || '').trim() || undefined,
        collectMode: collectMode || undefined,
        dateScript: (p.dateScript || '').trim() || undefined,
        extractScript: (p.extractScript || '').trim() || undefined,
        paginateScript: (p.paginateScript || '').trim() || undefined,
      });
    }
    return result;
  }

  const saveFlow = async () => {
    if (!form.flowName.trim()) {
      Message.error('请填写流程组名称');
      return;
    }
    if (isCreating.value && !form.flowCode.trim()) {
      Message.error('请填写流程组标识 flowCode');
      return;
    }
    let pages: ReturnType<typeof buildPages>;
    try {
      pages = buildPages();
    } catch {
      return;
    }
    if (pages.length === 0) {
      Message.error('请至少添加 1 个待识别页面 URL');
      return;
    }
    // 组装流程登录策略（空字段不发送，保持缺省回退）
    const policy: CollectFlowLoginPolicy = {
      loginCheckJs: (form.policy.loginCheckJs || '').trim() || undefined,
      onNotLoggedIn: {
        goto: (form?.policy?.onNotLoggedIn?.goto || '').trim() || undefined,
        stop: form.policy.onNotLoggedIn?.stop !== false,
      },
    };
    saving.value = true;
    try {
      if (isCreating.value) {
        await createAdminCollectFlow({
          flowCode: form.flowCode.trim(),
          flowName: form.flowName.trim(),
          description: form.description,
          pages,
          policy,
        });
        Message.success('采集流程组草稿已创建');
      } else {
        if (!editingId.value) {
          Message.error('流程组 ID 缺失，无法保存');
          return;
        }
        await updateAdminCollectFlow(editingId.value, {
          flowName: form.flowName.trim(),
          description: form.description,
          pages,
          policy,
        });
        Message.success('流程组已保存为草稿');
      }
      drawerVisible.value = false;
      await loadFlows();
    } catch (error) {
      Message.error((error as Error).message || '保存失败');
    } finally {
      saving.value = false;
    }
  };

  const handlePublish = async (record: CollectFlowListItem) => {
    try {
      const { data } = await publishAdminCollectFlow(record.id);
      Message.success(
        `流程组已发布，版本号 v${data.versionNo ?? record.versionNo + 1}`
      );
      await loadFlows();
    } catch (error) {
      Message.error((error as Error).message || '发布失败');
    }
  };

  const handleDelete = async (record: CollectFlowListItem) => {
    try {
      await deleteAdminCollectFlow(record.id);
      Message.success('流程组已删除');
      await loadFlows();
    } catch (error) {
      Message.error((error as Error).message || '删除失败');
    }
  };

  const openRunDetail = async (record: CollectFlowRunItem) => {
    runDetailVisible.value = true;
    runDetailLoading.value = true;
    runDetail.value = null;
    try {
      const { data } = await getAdminCollectFlowRunDetail(record.id);
      runDetail.value = data;
    } catch (error) {
      Message.error((error as Error).message || '执行记录详情加载失败');
      runDetailVisible.value = false;
    } finally {
      runDetailLoading.value = false;
    }
  };

  function pageResultSeq(item: Record<string, unknown>) {
    const { seq } = item;
    return seq === undefined ? '-' : String(seq);
  }

  function pageResultUrl(item: Record<string, unknown>) {
    const url = String(item.url ?? '');
    if (url) return url;
    const pt = String(item.pageType ?? '');
    return pt || '-';
  }

  function pageResultStatus(item: Record<string, unknown>) {
    const status = String(item.status ?? '');
    if (status === 'success') return '成功';
    if (status === 'failed' || status === 'error') return '失败';
    if (status === 'running') return '执行中';
    return status || '-';
  }

  function pageResultStatusColor(item: Record<string, unknown>) {
    const status = String(item.status ?? '');
    if (status === 'success') return 'green';
    if (status === 'failed' || status === 'error') return 'red';
    if (status === 'running') return 'arcoblue';
    return 'gray';
  }

  function prettyPageResult(item: Record<string, unknown>) {
    return JSON.stringify(item, null, 2);
  }

  const handleHeroAction = (action: string) => {
    if (action === '刷新') {
      if (activeTab.value === 'runs') {
        loadRuns();
      } else {
        loadFlows();
      }
    }
  };

  onMounted(() => {
    loadFlows();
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

  .filter-bar {
    margin-bottom: 16px;
  }

  .data-table {
    margin-top: 8px;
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

  .editor-form {
    margin-top: 8px;
  }

  .pages-wrap {
    width: 100%;
  }

  .add-page-btn {
    margin-bottom: 12px;
  }

  .page-row {
    border: 1px solid var(--color-neutral-3);
    border-radius: 8px;
    padding: 12px;
    margin-bottom: 12px;
  }

  .page-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 10px;
  }

  .seq-label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .page-label {
    display: block;
    margin-bottom: 4px;
    color: var(--color-text-3);
    font-size: 12px;
  }

  .page-hint {
    margin-top: 8px;
    padding: 6px 8px;
    border: 1px dashed var(--color-neutral-3);
    border-radius: 6px;
    background: var(--color-fill-1);
    line-height: 1.6;
  }

  .policy-row {
    margin-bottom: 8px;
  }

  .script-collapse {
    margin-top: 8px;
    border-radius: 6px;
    background: var(--color-fill-1);
  }

  .script-row {
    margin-bottom: 8px;
  }

  .script-row:last-child {
    margin-bottom: 0;
  }

  .empty-block {
    color: var(--color-text-3);
    text-align: center;
    padding: 12px 0;
  }

  .summary-pre {
    margin: 0;
    padding: 10px;
    background: var(--color-fill-2);
    border-radius: 6px;
    font-size: 12px;
    overflow: auto;
    max-height: 320px;
    color: var(--color-text-2);
    white-space: pre-wrap;
    word-break: break-all;
  }

  .page-result-row {
    border: 1px solid var(--color-neutral-3);
    border-radius: 8px;
    padding: 10px;
    margin-bottom: 12px;
  }

  .page-result-head {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 8px;
    flex-wrap: wrap;
    word-break: break-all;
  }

  .page-result-pre {
    margin: 0;
    padding: 8px;
    background: var(--color-fill-2);
    border-radius: 6px;
    font-size: 12px;
    overflow: auto;
    max-height: 220px;
    color: var(--color-text-2);
  }
</style>

<style lang="less">
  /* 采集流程组编辑弹窗：内容超出时弹窗内滚动（弹窗挂载于 body，故用非 scoped 样式） */
  .collect-flow-modal .arco-modal-content {
    max-height: 76vh;
    overflow-y: auto;
  }
</style>
