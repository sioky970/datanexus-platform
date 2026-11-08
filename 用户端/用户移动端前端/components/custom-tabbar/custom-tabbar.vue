<template>
  <view class="custom-tabbar custom-tabbar-active" :key="'tabbar-' + currentIndex" :style="{ paddingBottom: safeAreaBottom + 'px' }">
    <view
      v-for="(item, index) in tabList"
      :key="index"
      class="tab-item"
      :class="{ active: currentIndex === index }"
      @tap="switchTab(index)"
    >
      <view class="tab-icon">
        <component
          :is="item.icon"
          :theme="currentIndex === index ? 'filled' : 'outline'"
          size="24"
          :fill="currentIndex === index ? '#6366f1' : '#6b7280'"
        />
      </view>
      <text class="tab-text" :class="{ active: currentIndex === index }">
        {{ item.text }}
      </text>
    </view>
  </view>
</template>

<script>
import {
  Message,
  ChartPie,
  Shop,
  FileText,
  User
} from '@icon-park/vue-next'

export default {
  components: {
    Message,
    ChartPie,
    Shop,
    FileText,
    User
  },
  props: {
    currentIndex: {
      type: Number,
      default: 0
    }
  },
  data() {
    return {
      safeAreaBottom: 0,
      tabList: [
        { path: '/pages/chat/chat', icon: 'Message', text: '数联AI' },
        { path: '/pages/dashboard/dashboard', icon: 'ChartPie', text: '总览' },
        { path: '/pages/store/store', icon: 'Shop', text: '店铺' },
        { path: '/pages/report/report', icon: 'FileText', text: '报告' },
        { path: '/pages/profile/profile', icon: 'User', text: '我的' }
      ]
    }
  },
  mounted() {
    const systemInfo = uni.getSystemInfoSync()
    this.safeAreaBottom = systemInfo.safeAreaInsets?.bottom || 0
  },
  methods: {
    switchTab(index) {
      if (this.currentIndex === index) return
      const url = this.tabList[index].path
      uni.switchTab({ url })
    }
  }
}
</script>

<style lang="scss">
.custom-tabbar {
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  height: 100rpx;
  background: #161b27;
  border-top: 1rpx solid rgba(255, 255, 255, 0.06);
  display: flex;
  align-items: center;
  justify-content: space-around;
  z-index: 999;
}

/* 确保只显示当前页面的 tabbar */
.custom-tabbar:not(.custom-tabbar-active) {
  display: none !important;
}

.tab-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  padding: 8rpx 0;
}

.tab-icon {
  width: 48rpx;
  height: 48rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 4rpx;
}

.tab-text {
  font-size: 20rpx;
  color: #6b7280;
  line-height: 1;
}

.tab-text.active {
  color: #6366f1;
}
</style>
