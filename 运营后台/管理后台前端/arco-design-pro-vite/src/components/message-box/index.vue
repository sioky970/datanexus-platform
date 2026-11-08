<template>
  <a-spin style="display: block" :loading="loading">
    <a-tabs v-model:active-key="messageType" type="rounded" destroy-on-hide>
      <a-tab-pane v-for="item in tabList" :key="item.key">
        <template #title>
          <span>{{ item.title }}{{ formatUnreadLength(item.key) }}</span>
        </template>
        <a-result v-if="!renderList.length" status="404">
          <template #subtitle>暂无消息</template>
        </a-result>
        <List
          :render-list="renderList"
          @item-click="handleItemClick"
          @action-click="handleActionClick"
        />
      </a-tab-pane>
      <template #extra>
        <a-button type="text" @click="readCurrentTab"> 全部标记已读 </a-button>
      </template>
    </a-tabs>
  </a-spin>
</template>

<script lang="ts" setup>
  import { computed, reactive, ref } from 'vue';
  import { useRouter } from 'vue-router';
  import { Message } from '@arco-design/web-vue';
  import {
    queryMessageList,
    setMessageStatus,
    MessageRecord,
  } from '@/api/message';
  import useLoading from '@/hooks/loading';
  import List from './list.vue';

  interface TabItem {
    key: string;
    title: string;
  }

  const emit = defineEmits<{
    (event: 'unreadChange', value: number): void;
  }>();

  const { loading, setLoading } = useLoading(true);
  const router = useRouter();
  const messageType = ref('todo');
  const messageData = reactive<{
    messageList: MessageRecord[];
  }>({
    messageList: [],
  });
  const tabList: TabItem[] = [
    {
      key: 'todo',
      title: '待办提醒',
    },
    {
      key: 'business',
      title: '业务通知',
    },
    {
      key: 'announcement',
      title: '系统公告',
    },
  ];

  async function fetchSourceData() {
    setLoading(true);
    try {
      const { data } = await queryMessageList();
      messageData.messageList = data.rows;
      emit('unreadChange', data.unreadCount);
    } catch (err) {
      messageData.messageList = [];
      emit('unreadChange', 0);
    } finally {
      setLoading(false);
    }
  }

  async function readMessage(data: MessageRecord[]) {
    const ids = data.map((item) => item.id);
    if (!ids.length) {
      return;
    }
    await setMessageStatus({ ids });
    await fetchSourceData();
  }

  const renderList = computed(() => {
    return messageData.messageList.filter(
      (item) => messageType.value === item.category
    );
  });

  const getUnreadList = (type: string) => {
    return messageData.messageList.filter(
      (item) => item.category === type && item.status === 'unread'
    );
  };

  const formatUnreadLength = (type: string) => {
    const list = getUnreadList(type);
    return list.length ? `(${list.length})` : '';
  };

  const handleItemClick = async (items: MessageRecord[]) => {
    if (!items.length) {
      return;
    }
    await readMessage(items);
  };

  const handleActionClick = async (item: MessageRecord) => {
    if (item.status === 'unread') {
      await readMessage([item]);
    }
    if (item.actionPath) {
      router.push(item.actionPath);
      return;
    }
    Message.info('当前消息暂无可跳转页面');
  };

  const readCurrentTab = async () => {
    const unreadRows = renderList.value.filter(
      (item) => item.status === 'unread'
    );
    if (!unreadRows.length) {
      Message.info('当前分类没有未读消息');
      return;
    }
    await readMessage(unreadRows);
  };

  fetchSourceData();
</script>

<style scoped lang="less">
  :deep(.arco-popover-popup-content) {
    padding: 0;
  }

  :deep(.arco-list-item-meta) {
    align-items: flex-start;
  }
  :deep(.arco-tabs-nav) {
    padding: 14px 0 12px 16px;
    border-bottom: 1px solid var(--color-neutral-3);
  }
  :deep(.arco-tabs-content) {
    padding-top: 0;
    .arco-result-subtitle {
      color: rgb(var(--gray-6));
    }
  }
</style>
