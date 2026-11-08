<template>
  <a-modal
    :visible="visible"
    :width="620"
    :mask-closable="false"
    :modal-style="{ borderRadius: '14px' }"
    unmount-on-close
    title="重置用户数据"
    @cancel="handleCancel"
  >
    <div class="reset-body">
      <a-alert type="warning" :show-icon="true">
        <template #title>重置后账号回到「全新注册」状态，此操作不可恢复</template>
        <div class="alert-lines">
          <div>
            用户：<b>{{ username || '-' }}</b>
            <span class="dim">（{{ merchantName || '-' }}）</span>
          </div>
          <div class="dim">账号可继续登录，套餐权益、页面权限与登录会话均保留。</div>
        </div>
      </a-alert>

      <div class="scope">
        <div class="scope-title">将被清空</div>
        <ul class="scope-list">
          <li>店铺绑定与店铺记录（含店铺名称 / 京东数字店铺 ID）</li>
          <li>行业绑定与细分行业（重新绑定后方可采集行业榜单页）</li>
          <li>数据共享协议签署留证</li>
          <li>采集流水：流程组运行、页面运行、采集上报的每日数据</li>
          <li>分析结果：行业每日数据、市场指数、行业榜单快照、报表缓存、工作流运行</li>
          <li>页面布局个性化配置、商户上传密钥（如已配置需重新生成）</li>
        </ul>
        <div class="scope-title keep">将保留</div>
        <ul class="scope-list keep">
          <li>
            账号主体、商户主体、套餐权益、页面权限、AI 配额账户、登录会话（不会被踢下线）
          </li>
        </ul>
      </div>

      <div class="opt">
        <a-checkbox v-model="includeAI">
          同时清空 AI 用量与计费流水
        </a-checkbox>
        <div class="form-hint">
          勾选后，该用户的 AI 请求记录、用量统计与计费流水会一并归零；默认保留以便对账。
        </div>
      </div>

      <div class="confirm">
        <div class="form-hint">
          请输入该用户的登录名
          <b class="mono">{{ username }}</b>
          以确认重置：
        </div>
        <a-input
          v-model="confirmInput"
          :placeholder="username"
          allow-clear
          style="width: 100%"
          @press-enter="handleOk"
        />
      </div>

      <div class="form-hint tips">
        提示：建议在该用户采集结束后再执行重置，重置不会中断客户端正在进行的采集任务。
      </div>
    </div>

    <template #footer>
      <a-space>
        <a-button @click="handleCancel">取消</a-button>
        <a-button
          type="primary"
          status="danger"
          :loading="submitting"
          :disabled="!confirmed"
          @click="handleOk"
        >
          确认重置
        </a-button>
      </a-space>
    </template>
  </a-modal>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { Message } from '@arco-design/web-vue';
  import { resetMerchantData, type ResetMerchantDataResult } from '@/api/admin';

  const props = defineProps<{
    visible: boolean;
    /** 用户主键 merchant_users.id */
    userId: string;
    /** 登录名（二次确认需原样输入） */
    username: string;
    merchantName?: string;
  }>();

  const emit = defineEmits<{
    (e: 'update:visible', value: boolean): void;
    (e: 'done', result: ResetMerchantDataResult): void;
  }>();

  const submitting = ref(false);
  const includeAI = ref(false);
  const confirmInput = ref('');

  const confirmed = computed(
    () => confirmInput.value.trim() === (props.username || '').trim()
  );

  // 每次打开重置表单，避免上次输入残留导致误确认
  watch(
    () => props.visible,
    (v) => {
      if (v) {
        includeAI.value = false;
        confirmInput.value = '';
      }
    }
  );

  const handleCancel = () => {
    emit('update:visible', false);
  };

  const handleOk = async () => {
    if (!confirmed.value) {
      Message.warning('请输入该用户的登录名以确认重置');
      return;
    }
    submitting.value = true;
    try {
      const { data } = await resetMerchantData(
        props.userId,
        includeAI.value,
        confirmInput.value.trim()
      );
      const rows = data?.deletedRows ?? 0;
      Message.success(
        `用户数据已重置：共清空 ${rows} 条数据${
          data?.includeAI ? '（含 AI 用量与计费流水）' : ''
        }`
      );
      if (data?.warnings?.length) {
        Message.warning(`部分清理未完成：${data.warnings.join('；')}`);
      }
      emit('done', data);
      emit('update:visible', false);
    } catch (e: any) {
      Message.error(e?.msg || e?.message || '重置用户数据失败');
    } finally {
      submitting.value = false;
    }
  };
</script>

<style scoped lang="less">
  .reset-body {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .alert-lines {
    margin-top: 4px;
    line-height: 1.7;
  }
  .dim {
    color: var(--color-text-3);
  }
  .scope {
    border: 1px solid var(--color-border-2);
    border-radius: 10px;
    padding: 12px 14px;
  }
  .scope-title {
    font-weight: 600;
    font-size: 13px;
    color: rgb(var(--danger-6));
    margin-bottom: 6px;
  }
  .scope-title.keep {
    color: rgb(var(--success-6));
    margin-top: 12px;
  }
  .scope-list {
    margin: 0;
    padding-left: 18px;
    color: var(--color-text-2);
    font-size: 12px;
    line-height: 1.9;
  }
  .opt {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .confirm {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .form-hint {
    color: var(--color-text-3);
    font-size: 12px;
    line-height: 1.7;
  }
  .tips {
    border-top: 1px dashed var(--color-border-2);
    padding-top: 10px;
  }
  .mono {
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    color: var(--color-text-1);
  }
</style>
