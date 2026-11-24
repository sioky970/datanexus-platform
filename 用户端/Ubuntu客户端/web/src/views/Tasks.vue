<script setup lang="ts">
import { ref } from 'vue';
import { Message } from '@arco-design/web-vue';

const prompt = ref('');

function submit() {
  Message.info('任务执行链路将在 P2 接入：本机 DSH + Playwright MCP');
}
</script>

<template>
  <div class="page-head">
    <div>
      <div class="page-title">任务</div>
      <div class="page-sub">自然语言任务将由本机 DSH Agent 操作 Agent 浏览器执行</div>
    </div>
  </div>

  <a-card class="placeholder-card" :bordered="false" title="新建任务">
    <a-textarea
      v-model="prompt"
      placeholder="例如：查看电商后台今日订单，列表给我"
      :auto-size="{ minRows: 4, maxRows: 8 }"
    />
    <template #extra>
      <a-tag color="orange">P2 接入</a-tag>
    </template>
    <div style="margin-top: 16px">
      <a-button type="primary" :disabled="!prompt.trim()" @click="submit">提交任务</a-button>
    </div>
  </a-card>
</template>
