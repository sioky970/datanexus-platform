<script>
	export default {
		onLaunch: function() {
			// 强制深色模式
			uni.setNavigationBarColor({
				frontColor: '#ffffff',
				backgroundColor: '#0f1117'
			});
		},
		onShow: function() {},
		onHide: function() {}
	}
</script>

<style>
/* 全局字体图标 */
@font-face {
	font-family: uniicons;
	font-weight: normal;
	font-style: normal;
	src: url('/static/fonts/uniicons.ttf') format('truetype');
}

.uniui-icon {
	font-family: uniicons !important;
	display: inline-block;
	line-height: 1;
}

/* 全局深色主题变量 */
page {
	height: 100%;
	--bg-primary: #0f1117;
	--bg-card: #161b27;
	--bg-card2: #1e2535;
	--bg-input: #1e2535;
	--border-color: rgba(255,255,255,0.08);
	--text-primary: #f1f5f9;
	--text-secondary: #94a3b8;
	--text-muted: #475569;
	--accent: #6366f1;
	--accent-light: rgba(99,102,241,0.15);
	--accent-green: #10b981;
	--accent-red: #ef4444;
	--accent-yellow: #f59e0b;
	--accent-blue: #3b82f6;
	background-color: #0f1117;
}

/* 全局基础样式 */
view, text, input, textarea {
	box-sizing: border-box;
}

.page-container {
	min-height: 100vh;
	background-color: var(--bg-primary);
	padding-bottom: 20rpx;
}

/* 卡片通用样式 */
.card {
	background: var(--bg-card);
	border-radius: 20rpx;
	padding: 32rpx;
	border: 1rpx solid var(--border-color);
}

.card + .card {
	margin-top: 24rpx;
}

/* 标签颜色 */
.tag-up { color: var(--accent-green); background: rgba(16,185,129,0.12); }
.tag-down { color: var(--accent-red); background: rgba(239,68,68,0.12); }
.tag-neutral { color: var(--accent-yellow); background: rgba(245,158,11,0.12); }
.tag-base {
	font-size: 20rpx;
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
}

/* 隐藏原生 tabBar 容器（使用自定义 tabBar） */
.uni-tabbar,
uni-tabbar,
.uni-tabbar-wrapper {
	display: none !important;
	height: 0 !important;
	visibility: hidden !important;
}

/* 引入图标类定义 */
@import '/static/fonts/uniicons.css';
</style>
