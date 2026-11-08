<template>
  <view class="chat-container">
    <!-- 消息区域 -->
    <view class="message-area">
      <scroll-view
        class="message-scroll"
        scroll-y
        :scroll-into-view="scrollTo"
        :scroll-with-animation="true"
      >
        <!-- 欢迎页 -->
        <view v-if="messages.length === 0" class="welcome-section">
          <view class="topics-section">
            <text class="topics-heading">您可以问数联AI</text>
            <view class="topics-container">
              <view
                v-for="(q, i) in quickQuestions"
                :key="i"
                class="topic-card"
                @tap="sendQuick(q)"
              >
                <view class="topic-icon-box">
                  <component :is="q.icon" theme="filled" size="20" fill="#6366f1" />
                </view>
                <view class="topic-info">
                  <text class="topic-name">{{ q.title }}</text>
                  <text class="topic-desc">{{ q.desc }}</text>
                </view>
                <IconSearch theme="outline" size="16" fill="#475569" />
              </view>
            </view>
          </view>
        </view>

        <!-- 消息列表 -->
        <view v-else class="message-list">
          <view
            v-for="(msg, i) in messages"
            :key="i"
            class="message-item"
            :class="msg.role"
            :id="'msg' + i"
          >
            <view class="message-bubble" :class="msg.role + '-bubble'">
              <text class="message-text">{{ msg.content }}</text>
            </view>
            <view v-if="msg.typing" class="typing-indicator">
              <view class="dot"></view>
              <view class="dot"></view>
              <view class="dot"></view>
            </view>
            <text class="message-time">{{ msg.time }}</text>
          </view>
          <view id="message-bottom" class="message-bottom"></view>
        </view>
      </scroll-view>
    </view>

    <!-- 输入区域 -->
    <view class="input-area">
      <!-- 文字输入 -->
      <view v-if="inputMode === 'text'" class="text-input-wrap">
        <view class="input-box-wrap">
          <textarea
            class="text-input"
            v-model="inputText"
            placeholder="说点什么..."
            placeholder-class="placeholder-text"
            :auto-height="true"
            :maxlength="1000"
            :show-confirm-bar="false"
            @confirm="sendMsg"
          />
        </view>
        <view class="input-actions">
          <view class="action-btn voice-switch" @tap="inputMode = 'voice'">
            <IconMicrophone theme="outline" size="20" fill="#475569" />
          </view>
          <view
            class="action-btn send-btn"
            :class="{ active: inputText.trim().length > 0 }"
            @tap="sendMsg"
          >
            <IconSend theme="filled" size="18" fill="#ffffff" />
          </view>
        </view>
      </view>

      <!-- 语音输入 -->
      <view v-else class="voice-input-wrap">
        <view class="action-btn keyboard-switch" @tap="inputMode = 'text'">
          <IconKeyboard theme="outline" size="20" fill="#475569" />
        </view>
        <view
          class="voice-button"
          :class="{ recording: isRecording }"
          @touchstart="startRecord"
          @touchend="stopRecord"
        >
          <IconMicrophone theme="filled" size="20" :fill="isRecording ? '#818cf8' : '#94a3b8'" />
          <text class="voice-text">{{ isRecording ? '松开发送' : '按住说话' }}</text>
        </view>
      </view>
    </view>
    
    <!-- 自定义底部导航栏 -->
    <custom-tabbar :current-index="0" />
  </view>
</template>

<script>
import {
  ChartLine,
  Target,
  TrendingDown,
  Search,
  Microphone,
  Send,
  Keyboard
} from '@icon-park/vue-next'

const AI_REPLIES = [
  "根据您店铺过去7天的数据分析，整体GMV呈上升趋势，增长率约为12.3%。主要增长来源于搜索流量和活动引流。",
  "您的广告ROI当前为3.2，相比行业均值2.8表现良好。建议重点关注点击率低于1.5%的关键词，进行出价优化或暂停。",
  "从转化漏斗来看，加购率较上周提升了8%，但支付转化率下降了2.1%，可能存在价格或物流方面的顾虑，建议检查运费设置和评价质量。",
  "近期访客数据显示，移动端流量占比达到87%，建议优化商品主图在移动端的展示效果，并检查详情页的加载速度。",
  "您的店铺综合健康评分为82分，属于良好水平。扣分主要来源于：纠纷率偏高（-5分）、DSR物流评分低于行业均值（-8分）。",
  "基于历史销售数据，系统预测本周末将迎来流量高峰，建议提前做好库存备货，同时可以设置限时优惠活动提升转化。"
]

export default {
  components: {
    ChartLine,
    Target,
    TrendingDown,
    Search,
    Microphone,
    Send,
    Keyboard
  },
 data() {
    return {
      messages: [],
      inputText: '',
      inputMode: 'text',
      isRecording: false,
      scrollTo: '',
      quickQuestions: [
        { icon: 'ChartLine', title: '分析近7天店铺数据', desc: '查看GMV、访客、转化等核心指标' },
        { icon: 'Target', title: '广告ROI优化建议', desc: '获取投放策略和关键词优化方案' },
        { icon: 'TrendingDown', title: '转化率为什么下降了', desc: '诊断漏斗流失环节和优化建议' },
        { icon: 'Search', title: '如何提高搜索排名', desc: 'SEO优化和关键词布局建议' }
      ]
    }
  },
  mounted() {
    // scroll-view height handled by flex layout
  },
  beforeDestroy() {},
  methods: {
    sendQuick(q) {
      this.inputText = q.title
      this.sendMsg()
    },
    sendMsg() {
      const text = this.inputText.trim()
      if (!text) return
      
      const now = this.getTime()
      this.messages.push({ role: 'user', content: text, time: now })
      this.inputText = ''
      this.scrollTo = 'msg' + (this.messages.length - 1)

      const replyText = AI_REPLIES[Math.floor(Math.random() * AI_REPLIES.length)]
      const typingMsg = { role: 'ai', content: '', time: this.getTime(), typing: true }
      this.messages.push(typingMsg)

      this.$nextTick(() => {
        this.scrollTo = 'msg' + (this.messages.length - 1)
      })

      let i = 0
      const timer = setInterval(() => {
        if (i < replyText.length) {
          typingMsg.content += replyText[i++]
        } else {
          typingMsg.typing = false
          clearInterval(timer)
          this.$nextTick(() => {
            this.scrollTo = 'msg' + (this.messages.length - 1)
          })
        }
      }, 30)
    },
    startRecord() {
      this.isRecording = true
    },
    stopRecord() {
      this.isRecording = false
      this.inputText = '分析我最近一周的广告数据'
      setTimeout(() => this.sendMsg(), 200)
    },
    getTime() {
      const d = new Date()
      return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
    }
  }
}
</script>

<style lang="scss">
/* ========== 页面容器 ========== */
.chat-container {
  width: 100%;
  height: 100vh;
  background: #0f1117;
  display: flex;
  flex-direction: column;
}

/* ========== 消息区域 ========== */
.message-area {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  position: relative;
  padding-bottom: 120rpx; /* 为 fixed input-area 预留空间 */
}

.message-scroll {
  width: 100%;
  height: 100%;
}

/* ========== 欢迎页 ========== */
.welcome-section {
  padding: 32rpx;
  min-height: 100%;
}

.topics-section {
  margin-top: 20rpx;
}

.topics-heading {
  font-size: 24rpx;
  color: #64748b;
  margin-bottom: 20rpx;
  display: block;
}

.topics-container {
  display: flex;
  flex-direction: column;
  gap: 16rpx;
}

.topic-card {
  display: flex;
  align-items: center;
  gap: 20rpx;
  background: #161b27;
  border: 1rpx solid rgba(255, 255, 255, 0.06);
  border-radius: 16rpx;
  padding: 24rpx;
}

.topic-card:active {
  background: #1a1f2e;
}

.topic-icon-box {
  width: 44rpx;
  height: 44rpx;
  background: rgba(99, 102, 241, 0.12);
  border-radius: 10rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.topic-info {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4rpx;
}

.topic-name {
  font-size: 28rpx;
  color: #e2e8f0;
  font-weight: 500;
}

.topic-desc {
  font-size: 22rpx;
  color: #64748b;
}

/* ========== 消息列表 ========== */
.message-list {
  padding: 24rpx;
  padding-bottom: 40rpx;
}

.message-item {
  display: flex;
  margin-bottom: 24rpx;
}

.message-item.user {
  justify-content: flex-end;
}

.message-item.ai {
  justify-content: flex-start;
}

.message-bubble {
  max-width: 75%;
  padding: 18rpx 24rpx;
  border-radius: 20rpx;
}

.user-bubble {
  background: #6366f1;
  border-bottom-right-radius: 4rpx;
}

.ai-bubble {
  background: #1e2535;
  border: 1rpx solid rgba(255, 255, 255, 0.08);
  border-bottom-left-radius: 4rpx;
}

.message-text {
  font-size: 28rpx;
  line-height: 1.6;
  color: #d1d5db;
}

.user-bubble .message-text {
  color: #ffffff;
}

.typing-indicator {
  display: flex;
  gap: 8rpx;
  margin-top: 12rpx;
  padding-left: 8rpx;
}

.dot {
  width: 8rpx;
  height: 8rpx;
  background: #6366f1;
  border-radius: 50%;
  animation: bounce 1.4s infinite ease-in-out;
}

.dot:nth-child(2) {
  animation-delay: 0.2s;
}

.dot:nth-child(3) {
  animation-delay: 0.4s;
}

@keyframes bounce {
  0%, 80%, 100% {
    opacity: 0.3;
    transform: scale(0.8);
  }
  40% {
    opacity: 1;
    transform: scale(1);
  }
}

.message-time {
  font-size: 20rpx;
  color: #475569;
  margin-top: 8rpx;
}

.message-bottom {
  height: 20rpx;
}

/* ========== 输入区域 ========== */
.input-area {
  position: fixed;
  bottom: 100rpx; /* tabbar 高度 */
  left: 0;
  right: 0;
  z-index: 998;
  background: #0f1117;
  border-top: 1rpx solid rgba(255, 255, 255, 0.06);
  padding: 16rpx 24rpx;
}

/* 文字输入 */
.text-input-wrap {
  display: flex;
  align-items: flex-end;
  gap: 16rpx;
}

.input-box-wrap {
  flex: 1;
  background: #1e2535;
  border: 1rpx solid rgba(255, 255, 255, 0.08);
  border-radius: 24rpx;
  padding: 14rpx 20rpx;
  min-height: 72rpx;
  max-height: 140rpx;
}

.text-input {
  width: 100%;
  font-size: 28rpx;
  color: #f1f5f9;
  line-height: 1.5;
}

.placeholder-text {
  color: #475569;
  font-size: 28rpx;
}

.input-actions {
  display: flex;
  align-items: center;
  gap: 12rpx;
}

.action-btn {
  width: 64rpx;
  height: 64rpx;
  border-radius: 50%;
  background: #1e2535;
  border: 1rpx solid rgba(255, 255, 255, 0.08);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.send-btn {
  background: #2a2f40;
}

.send-btn.active {
  background: #6366f1;
}

/* 语音输入 */
.voice-input-wrap {
  display: flex;
  align-items: center;
  gap: 16rpx;
}

.voice-button {
  flex: 1;
  height: 72rpx;
  background: #1e2535;
  border: 1rpx solid rgba(255, 255, 255, 0.08);
  border-radius: 36rpx;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12rpx;
}

.voice-button.recording {
  background: rgba(99, 102, 241, 0.15);
  border-color: rgba(99, 102, 241, 0.4);
}

.voice-text {
  font-size: 28rpx;
  color: #94a3b8;
  font-weight: 500;
}

.voice-button.recording .voice-text {
  color: #818cf8;
}
</style>
