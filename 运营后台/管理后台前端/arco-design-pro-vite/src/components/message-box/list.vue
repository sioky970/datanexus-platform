<template>
  <a-list :bordered="false">
    <a-list-item
      v-for="item in renderList"
      :key="item.id"
      action-layout="vertical"
      :style="{
        opacity: item.status === 'read' ? 0.56 : 1,
      }"
    >
      <template #extra>
        <a-space direction="vertical" :size="6" align="end">
          <a-tag :color="priorityColorMap[item.priority] || 'arcoblue'">
            {{ priorityTextMap[item.priority] || '普通' }}
          </a-tag>
          <a-typography-text class="time-text">
            {{ item.createdAt }}
          </a-typography-text>
        </a-space>
      </template>
      <div class="item-wrap" @click="onItemClick(item)">
        <a-list-item-meta>
          <template #title>
            <a-space :size="6">
              <span v-if="item.status === 'unread'" class="unread-dot"></span>
              <span>{{ item.title }}</span>
              <a-typography-text type="secondary">
                {{ categoryTextMap[item.category] }}
              </a-typography-text>
            </a-space>
          </template>
          <template #description>
            <div>
              <a-typography-paragraph :ellipsis="{ rows: 2 }">
                {{ item.content }}
              </a-typography-paragraph>
              <a-typography-text v-if="item.shopId" class="time-text">
                店铺：{{ item.shopId }}
              </a-typography-text>
            </div>
          </template>
        </a-list-item-meta>
      </div>
    </a-list-item>
    <template #footer>
      <a-space
        fill
        :size="0"
        :class="{ 'add-border-top': renderList.length < showMax }"
      >
        <div class="footer-wrap">
          <a-link @click="allRead">全部已读</a-link>
        </div>
        <div class="footer-wrap">
          <a-link @click="viewMore">进入处理页</a-link>
        </div>
      </a-space>
    </template>
    <div
      v-if="renderList.length && renderList.length < 3"
      :style="{ height: (showMax - renderList.length) * 86 + 'px' }"
    ></div>
  </a-list>
</template>

<script lang="ts" setup>
  import { PropType } from 'vue';
  import { MessageRecord } from '@/api/message';

  const categoryTextMap: Record<string, string> = {
    todo: '待办提醒',
    business: '业务通知',
    announcement: '系统公告',
  };

  const priorityTextMap: Record<string, string> = {
    high: '高优先级',
    normal: '普通',
    low: '低优先级',
  };

  const priorityColorMap: Record<string, string> = {
    high: 'red',
    normal: 'arcoblue',
    low: 'gray',
  };

  const props = defineProps({
    renderList: {
      type: Array as PropType<MessageRecord[]>,
      required: true,
    },
  });

  const emit = defineEmits(['itemClick', 'actionClick']);

  const allRead = () => {
    emit('itemClick', [...props.renderList]);
  };

  const onItemClick = (item: MessageRecord) => {
    emit('actionClick', item);
  };

  const viewMore = () => {
    if (props.renderList.length === 0) {
      return;
    }
    emit('actionClick', props.renderList[0]);
  };

  const showMax = 3;
</script>

<style scoped lang="less">
  :deep(.arco-list) {
    .arco-list-item {
      min-height: 86px;
      border-bottom: 1px solid rgb(var(--gray-3));
    }
    .arco-list-item-extra {
      position: absolute;
      right: 20px;
    }
    .arco-list-item-meta-content {
      flex: 1;
    }
    .item-wrap {
      cursor: pointer;
    }
    .unread-dot {
      width: 8px;
      height: 8px;
      background: rgb(var(--red-6));
      border-radius: 50%;
    }
    .time-text {
      font-size: 12px;
      color: rgb(var(--gray-6));
    }
    .arco-empty {
      display: none;
    }
    .arco-list-footer {
      padding: 0;
      height: 50px;
      line-height: 50px;
      border-top: none;
      .arco-space-item {
        width: 100%;
        border-right: 1px solid rgb(var(--gray-3));
        &:last-child {
          border-right: none;
        }
      }
      .add-border-top {
        border-top: 1px solid rgb(var(--gray-3));
      }
    }
    .footer-wrap {
      text-align: center;
    }
    .arco-typography {
      margin-bottom: 0;
    }
    .add-border {
      border-top: 1px solid rgb(var(--gray-3));
    }
  }
</style>
