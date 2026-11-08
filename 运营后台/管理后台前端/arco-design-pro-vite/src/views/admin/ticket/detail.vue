<template>
  <div class="page">
    <PageHero
      title="工单详情"
      subtitle="Ticket Detail"
      :description="heroDescription"
      :extra="heroExtra"
      primary-action="刷新详情"
      :actions="heroActions"
      @action-click="handleHeroAction"
    />

    <a-grid :cols="24" :col-gap="16" class="section-gap">
      <a-grid-item :span="16">
        <a-card :bordered="false" class="section-card" title="基础信息">
          <a-descriptions
            :column="{ xs: 1, md: 2 }"
            bordered
            layout="inline-horizontal"
          >
            <a-descriptions-item label="工单号">
              {{ detail?.ticketNo || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="用户 / 店铺">
              {{ detail?.merchantName || '-' }} / {{ detail?.shopId || '-' }}
            </a-descriptions-item>
            <a-descriptions-item label="优先级">
              <a-tag :color="getPriorityColor(detail?.priority || '')">
                {{ detail?.priority || '-' }}
              </a-tag>
            </a-descriptions-item>
            <a-descriptions-item label="当前状态">
              <a-tag :color="getStatusColor(detail?.status || '')">
                {{ detail?.status || '-' }}
              </a-tag>
            </a-descriptions-item>
            <a-descriptions-item label="负责人">
              {{ detail?.assigneeName || '未分派' }}
            </a-descriptions-item>
            <a-descriptions-item label="描述">
              {{ detail?.description || '-' }}
            </a-descriptions-item>
          </a-descriptions>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="SLA 与流转"
        >
          <a-grid :cols="2" :col-gap="16" :row-gap="16">
            <a-grid-item>
              <div class="info-block">
                <div class="info-label">首次响应目标</div>
                <div class="info-value">{{
                  detail?.sla?.firstResponse || '-'
                }}</div>
                <div class="info-hint">
                  剩余 {{ detail?.sla?.firstResponseRemain || '-' }}
                </div>
              </div>
            </a-grid-item>
            <a-grid-item>
              <div class="info-block">
                <div class="info-label">解决时限</div>
                <div class="info-value">{{
                  detail?.sla?.resolveDeadline || '-'
                }}</div>
                <div class="info-hint">
                  当前风险 {{ detail?.sla?.currentRisk || '正常' }}
                </div>
              </div>
            </a-grid-item>
          </a-grid>

          <div class="timeline-list">
            <div
              v-for="item in detail?.timeline || []"
              :key="item.label + item.content"
              class="timeline-item"
            >
              <div class="timeline-label">{{ item.label }}</div>
              <div class="timeline-content">{{ item.content }}</div>
            </div>
          </div>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="外部沟通记录"
        >
          <a-space direction="vertical" fill :size="12">
            <a-empty
              v-if="!detail?.publicReplies?.length"
              description="暂无外部沟通记录"
            />
            <div
              v-for="item in detail?.publicReplies || []"
              :key="item.id"
              class="record-item"
            >
              <div class="record-head">
                <span class="record-title">{{
                  item.actorName || '处理人'
                }}</span>
                <span class="record-meta">{{ item.createdAt }}</span>
              </div>
              <div class="record-body">{{ item.content || '未填写内容' }}</div>
              <div v-if="item.attachmentFiles?.length" class="attachment-list">
                <a-link
                  v-for="file in item.attachmentFiles"
                  :key="file.id"
                  :href="file.previewURL || file.downloadURL"
                  target="_blank"
                >
                  {{ file.fileName }}
                </a-link>
              </div>
            </div>
          </a-space>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="内部备注"
        >
          <a-textarea
            v-model="noteDraft"
            :auto-size="{ minRows: 4, maxRows: 8 }"
            placeholder="记录当前排障判断、跨团队协作备注或需要回访的信息"
          />
          <div class="action-row">
            <a-button type="primary" :loading="noteSaving" @click="saveNote">
              保存备注
            </a-button>
          </div>

          <a-space direction="vertical" fill :size="12">
            <a-empty
              v-if="!detail?.internalNotes?.length"
              description="暂无内部备注"
            />
            <div
              v-for="item in detail?.internalNotes || []"
              :key="item.id"
              class="record-item"
            >
              <div class="record-head">
                <span class="record-title">{{ item.author }}</span>
                <span class="record-meta">{{ item.createdAt }}</span>
              </div>
              <div class="record-body">{{ item.content }}</div>
            </div>
          </a-space>
        </a-card>
      </a-grid-item>

      <a-grid-item :span="8">
        <a-card :bordered="false" class="section-card" title="快捷处理">
          <a-space direction="vertical" fill :size="16">
            <div>
              <div class="panel-label">受理工单</div>
              <a-input
                v-model="acceptReason"
                placeholder="可选填写受理说明"
                allow-clear
              />
              <div class="action-row">
                <a-button
                  type="primary"
                  :loading="accepting"
                  @click="acceptCurrentTicket"
                >
                  受理工单
                </a-button>
              </div>
            </div>

            <div>
              <div class="panel-label">分派负责人</div>
              <a-input
                v-model="assignForm.assigneeName"
                placeholder="请输入负责人姓名"
              />
              <a-input
                v-model="assignForm.reason"
                placeholder="分派说明，可选"
                allow-clear
                class="input-gap"
              />
              <div class="action-row">
                <a-button
                  type="primary"
                  :loading="assigning"
                  @click="submitAssign"
                >
                  保存分派
                </a-button>
              </div>
            </div>

            <div>
              <div class="panel-label">状态流转</div>
              <a-select
                v-model="statusForm.status"
                placeholder="请选择目标状态"
                allow-clear
              >
                <a-option
                  v-for="item in statusOptions"
                  :key="item"
                  :value="item"
                >
                  {{ item }}
                </a-option>
              </a-select>
              <div class="action-row">
                <a-button
                  type="primary"
                  :loading="statusSaving"
                  @click="submitStatus"
                >
                  更新状态
                </a-button>
              </div>
            </div>

            <div>
              <div class="panel-label">外部回复</div>
              <a-textarea
                v-model="replyForm.content"
                :auto-size="{ minRows: 3, maxRows: 6 }"
                placeholder="填写同步给用户的处理进展"
              />
              <a-space class="input-gap">
                <a-switch v-model="replyForm.isPublic" />
                <span class="switch-text">
                  {{ replyForm.isPublic ? '用户可见' : '仅内部留痕' }}
                </span>
              </a-space>
              <div class="action-row">
                <a-button
                  type="primary"
                  :loading="replying"
                  @click="submitReply"
                >
                  发送回复
                </a-button>
              </div>
            </div>

            <div>
              <div class="panel-label">关闭工单</div>
              <a-input
                v-model="closeReason"
                placeholder="填写关闭原因，可选"
                allow-clear
              />
              <div class="action-row">
                <a-button
                  status="danger"
                  :loading="closing"
                  @click="closeCurrentTicket"
                >
                  强制关闭
                </a-button>
              </div>
            </div>
          </a-space>
        </a-card>

        <a-card :bordered="false" class="section-card section-gap" title="附件">
          <a-space direction="vertical" fill :size="12">
            <a-empty
              v-if="!detail?.attachmentFiles?.length"
              description="暂无附件"
            />
            <div
              v-for="file in detail?.attachmentFiles || []"
              :key="file.id"
              class="attachment-item"
            >
              <div class="record-head">
                <span class="record-title">{{ file.fileName }}</span>
                <span class="record-meta">{{
                  formatFileSize(file.sizeBytes)
                }}</span>
              </div>
              <a-space>
                <a-link
                  :href="file.previewURL || file.downloadURL"
                  target="_blank"
                >
                  预览
                </a-link>
                <a-link :href="file.downloadURL" target="_blank">下载</a-link>
              </a-space>
            </div>
          </a-space>
        </a-card>

        <a-card
          :bordered="false"
          class="section-card section-gap"
          title="处理日志"
        >
          <a-tabs type="rounded">
            <a-tab-pane key="assign" title="分派日志">
              <a-empty
                v-if="!detail?.assignLogs?.length"
                description="暂无分派记录"
              />
              <div
                v-for="item in detail?.assignLogs || []"
                :key="item.id"
                class="log-item"
              >
                <div class="record-head">
                  <span class="record-title">
                    {{ item.fromAssignee || '未分派' }} ->
                    {{ item.toAssignee || '未分派' }}
                  </span>
                  <span class="record-meta">{{ item.createdAt }}</span>
                </div>
                <div class="record-body"
                  >{{ item.operator }}：{{ item.reason || '未填写说明' }}</div
                >
              </div>
            </a-tab-pane>
            <a-tab-pane key="status" title="状态日志">
              <a-empty
                v-if="!detail?.statusLogs?.length"
                description="暂无状态记录"
              />
              <div
                v-for="item in detail?.statusLogs || []"
                :key="item.id"
                class="log-item"
              >
                <div class="record-head">
                  <span class="record-title">
                    {{ item.fromStatus || '初始' }} -> {{ item.toStatus }}
                  </span>
                  <span class="record-meta">{{ item.createdAt }}</span>
                </div>
                <div class="record-body"
                  >{{ item.operator }}：{{ item.reason || '未填写说明' }}</div
                >
              </div>
            </a-tab-pane>
          </a-tabs>
        </a-card>
      </a-grid-item>
    </a-grid>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { useRoute, useRouter } from 'vue-router';
  import type { TicketDetailResponse } from '@/api/admin';
  import {
    acceptTicket,
    assignTicket,
    closeTicket,
    getTicketDetail,
    replyTicket,
    saveTicketInternalNote,
    updateTicketStatus,
  } from '@/api/admin';
  import PageHero from '@/views/admin/shared/page-hero.vue';

  const route = useRoute();
  const router = useRouter();
  const loading = ref(false);
  const accepting = ref(false);
  const assigning = ref(false);
  const replying = ref(false);
  const statusSaving = ref(false);
  const noteSaving = ref(false);
  const closing = ref(false);
  const detail = ref<TicketDetailResponse | null>(null);
  const noteDraft = ref('');
  const acceptReason = ref('');
  const closeReason = ref('');

  const assignForm = reactive({
    assigneeName: '',
    reason: '',
  });

  const replyForm = reactive({
    content: '',
    isPublic: true,
  });

  const statusForm = reactive({
    status: '',
  });

  const statusOptions = [
    '已受理',
    '处理中',
    '待用户补充',
    '待第三方/内部协同',
    '待用户确认',
    '已解决',
    '已重开',
    '已关闭',
  ];

  const ticketId = computed(() => String(route.params.id || ''));

  const heroDescription = computed(() =>
    detail.value
      ? `处理 ${detail.value.ticketNo} 的状态流转、负责人分派、外部回复与内部备注。`
      : '查看工单流转、SLA 风险与处理记录。'
  );

  const heroExtra = computed(() =>
    detail.value
      ? `用户 ${detail.value.merchantName || '-'} / 店铺 ${
          detail.value.shopId || '-'
        }`
      : ''
  );

  const heroActions = computed(() => [
    '刷新详情',
    '受理工单',
    '保存备注',
    '返回列表',
  ]);

  const getPriorityColor = (priority: string) => {
    if (priority === '高') return 'red';
    if (priority === '中') return 'gold';
    return 'gray';
  };

  const getStatusColor = (status: string) => {
    if (status === '待受理') return 'orange';
    if (status === '已受理' || status === '处理中') return 'arcoblue';
    if (status === '待用户补充' || status === '待第三方/内部协同') {
      return 'purple';
    }
    if (status === '已解决') return 'green';
    if (status === '已关闭') return 'gray';
    return 'gray';
  };

  const formatFileSize = (size?: number) => {
    if (!size) return '0 B';
    if (size < 1024) return `${size} B`;
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
    return `${(size / 1024 / 1024).toFixed(1)} MB`;
  };

  const loadDetail = async () => {
    if (!ticketId.value) {
      Message.error('缺少工单 ID');
      return;
    }
    loading.value = true;
    try {
      const { data } = await getTicketDetail(ticketId.value);
      detail.value = data;
      noteDraft.value = data.internalNoteDraft || '';
      assignForm.assigneeName = data.assigneeName || '';
      statusForm.status = data.status || '';
    } catch (error) {
      Message.error((error as Error).message || '工单详情加载失败');
    } finally {
      loading.value = false;
    }
  };

  const acceptCurrentTicket = async () => {
    if (!ticketId.value) return;
    accepting.value = true;
    try {
      await acceptTicket(
        ticketId.value,
        acceptReason.value.trim() || undefined
      );
      Message.success('工单已受理');
      acceptReason.value = '';
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '工单受理失败');
    } finally {
      accepting.value = false;
    }
  };

  const submitAssign = async () => {
    if (!ticketId.value) return;
    if (!assignForm.assigneeName.trim()) {
      Message.warning('请填写负责人姓名');
      return;
    }
    assigning.value = true;
    try {
      await assignTicket(
        ticketId.value,
        assignForm.assigneeName.trim(),
        assignForm.reason.trim() || undefined
      );
      Message.success('负责人已更新');
      assignForm.reason = '';
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '工单分派失败');
    } finally {
      assigning.value = false;
    }
  };

  const submitReply = async () => {
    if (!ticketId.value) return;
    if (!replyForm.content.trim()) {
      Message.warning('请填写回复内容');
      return;
    }
    replying.value = true;
    try {
      await replyTicket(ticketId.value, {
        content: replyForm.content.trim(),
        attachments: [],
        isPublic: replyForm.isPublic,
        messageType: replyForm.isPublic ? 'public_reply' : 'internal_reply',
      });
      Message.success(replyForm.isPublic ? '回复已发送' : '内部回复已记录');
      replyForm.content = '';
      replyForm.isPublic = true;
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '工单回复失败');
    } finally {
      replying.value = false;
    }
  };

  const submitStatus = async () => {
    if (!ticketId.value) return;
    if (!statusForm.status) {
      Message.warning('请选择目标状态');
      return;
    }
    statusSaving.value = true;
    try {
      await updateTicketStatus(ticketId.value, statusForm.status);
      Message.success('工单状态已更新');
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '状态更新失败');
    } finally {
      statusSaving.value = false;
    }
  };

  const saveNote = async () => {
    if (!ticketId.value) return;
    noteSaving.value = true;
    try {
      await saveTicketInternalNote(ticketId.value, noteDraft.value.trim());
      Message.success('内部备注已保存');
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '内部备注保存失败');
    } finally {
      noteSaving.value = false;
    }
  };

  const closeCurrentTicket = async () => {
    if (!ticketId.value) return;
    closing.value = true;
    try {
      await closeTicket(ticketId.value, closeReason.value.trim() || undefined);
      Message.success('工单已关闭');
      closeReason.value = '';
      await loadDetail();
    } catch (error) {
      Message.error((error as Error).message || '关闭工单失败');
    } finally {
      closing.value = false;
    }
  };

  const handleHeroAction = (action: string) => {
    if (action === '刷新详情') {
      loadDetail();
      return;
    }
    if (action === '受理工单') {
      acceptCurrentTicket();
      return;
    }
    if (action === '保存备注') {
      saveNote();
      return;
    }
    if (action === '返回列表') {
      router.push({ name: 'TicketList' });
    }
  };

  onMounted(() => {
    loadDetail();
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

  .info-block {
    padding: 16px;
    border-radius: 12px;
    background: var(--color-fill-1);
  }

  .info-label {
    color: var(--color-text-3);
    font-size: 12px;
  }

  .info-value {
    margin-top: 8px;
    color: rgb(var(--gray-10));
    font-size: 18px;
    font-weight: 600;
  }

  .info-hint {
    margin-top: 6px;
    color: var(--color-text-2);
    font-size: 12px;
  }

  .timeline-list,
  .attachment-list {
    margin-top: 16px;
  }

  .timeline-item + .timeline-item,
  .record-item + .record-item,
  .log-item + .log-item,
  .attachment-item + .attachment-item {
    margin-top: 12px;
  }

  .timeline-label,
  .panel-label,
  .record-title {
    color: rgb(var(--gray-10));
    font-weight: 600;
  }

  .timeline-content,
  .record-body {
    margin-top: 4px;
    color: var(--color-text-2);
    line-height: 1.6;
  }

  .record-head {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    align-items: center;
  }

  .record-meta,
  .switch-text {
    color: var(--color-text-3);
    font-size: 12px;
  }

  .action-row {
    margin-top: 12px;
  }

  .input-gap {
    margin-top: 8px;
  }
</style>
