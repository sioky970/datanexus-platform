<template>
	<view class="page-wrap">
		<scroll-view class="page-bg" scroll-y>
		<!-- 用户信息头部 -->
		<view class="profile-header">
			<view class="user-info">
				<text class="user-name">{{ userInfo.name }}</text>
				<text class="user-id">账号ID：DN2025081234</text>
				<text class="user-shop">绑定店铺：{{ userInfo.shop }}</text>
			</view>
			<view class="vip-badge">
				<text class="vip-text">{{ userInfo.plan }}</text>
			</view>
		</view>

		<!-- 套餐信息卡片 -->
		<view class="section-pad">
			<view class="plan-card">
				<view class="plan-top">
					<view>
						<text class="plan-name">{{ planInfo.name }}</text>
						<text class="plan-desc">{{ planInfo.desc }}</text>
					</view>
					<view class="plan-renew-btn" @tap="showRenew = true">
						<text class="plan-renew-text">续费 ›</text>
					</view>
				</view>
				<view class="plan-progress-area">
					<view class="plan-dates">
						<text class="plan-date-text">有效期至 {{ planInfo.expire }}</text>
						<text class="plan-remain" :class="planInfo.remain <= 30 ? 'warn' : 'ok'">
							剩余 {{ planInfo.remain }} 天
						</text>
					</view>
					<view class="plan-bar-bg">
						<view class="plan-bar" :style="{ width: planInfo.usedPct + '%' }"></view>
					</view>
				</view>
				<view class="plan-features">
					<view v-for="(f, i) in planInfo.features" :key="i" class="plan-feature">
						<text class="pf-icon">✓</text>
						<text class="pf-text">{{ f }}</text>
					</view>
				</view>
			</view>
		</view>

		<!-- 数据用量 -->
		<view class="section-pad">
			<text class="section-title">本月用量</text>
			<view class="usage-list">
				<view v-for="(u, i) in usage" :key="i" class="usage-item">
					<view class="usage-left">
						<text class="usage-label">{{ u.label }}</text>
					</view>
					<view class="usage-right">
						<view class="usage-bar-bg">
							<view class="usage-bar" :style="{ width: (u.used/u.total*100) + '%', background: u.color }"></view>
						</view>
						<text class="usage-num">{{ u.used }} / {{ u.total }} {{ u.unit }}</text>
					</view>
				</view>
			</view>
		</view>

		<!-- 功能菜单 -->
		<view class="section-pad">
			<text class="section-title">账号管理</text>
			<view class="menu-group">
				<view
					v-for="(item, i) in accountMenus" :key="i"
					class="menu-item"
					:class="{ last: i === accountMenus.length - 1 }"
					@tap="handleMenu(item)"
				>
					<view class="mi-left">
						<text class="mi-label">{{ item.label }}</text>
					</view>
					<view class="mi-right">
						<text v-if="item.value" class="mi-value">{{ item.value }}</text>
						<text class="mi-arrow">›</text>
					</view>
				</view>
			</view>
		</view>
		
		<view class="section-pad">
			<text class="section-title">帮助与支持</text>
			<view class="menu-group">
				<view
					v-for="(item, i) in supportMenus" :key="i"
					class="menu-item"
					:class="{ last: i === supportMenus.length - 1 }"
					@tap="handleMenu(item)"
				>
					<view class="mi-left">
						<text class="mi-label">{{ item.label }}</text>
					</view>
					<view class="mi-right">
						<text v-if="item.badge" class="mi-badge">{{ item.badge }}</text>
						<text class="mi-arrow">›</text>
					</view>
				</view>
			</view>
		</view>

		<!-- 退出登录 -->
		<view class="section-pad logout-wrap">
			<view class="logout-btn" @tap="doLogout">
				<text class="logout-text">退出登录</text>
			</view>
			<text class="app-version">数联千机 DataNexus v1.0.0</text>
		</view>

		<!-- 续费弹窗 -->
		<view v-if="showRenew" class="renew-overlay" @tap.self="showRenew = false">
			<view class="renew-sheet">
				<text class="renew-title">选择续费套餐</text>
				<view class="plan-options">
					<view
						v-for="(p, i) in planOptions" :key="i"
						class="plan-option"
						:class="{ selected: selectedPlan === i, recommended: p.recommended }"
						@tap="selectedPlan = i"
					>
						<view v-if="p.recommended" class="recommend-tag">
							<text class="recommend-text">推荐</text>
						</view>
						<text class="po-name">{{ p.name }}</text>
						<text class="po-price">¥{{ p.price }}<text class="po-unit">/{{ p.period }}</text></text>
						<text class="po-desc">{{ p.desc }}</text>
					</view>
				</view>
				<view class="renew-confirm-btn" @tap="confirmRenew">
					<text class="renew-confirm-text">立即续费 · ¥{{ planOptions[selectedPlan].price }}</text>
				</view>
				<text class="renew-cancel" @tap="showRenew = false">取消</text>
			</view>
		</view>

		<view style="height: 130rpx;"></view>
		</scroll-view>
		<custom-tabbar :current-index="4" />
	</view>
</template>

<script>
export default {
	data() {
		return {
			showRenew: false,
			selectedPlan: 1,
			userInfo: {
				name: '演示用户',
				plan: 'Ultra',
				shop: '数联千机旗舰店'
			},
			planInfo: {
				name: 'Ultra 旗舰版',
				desc: '全功能解锁 · 无限AI分析次数',
				expire: '2026-12-31',
				remain: 275,
				usedPct: 25,
				features: ['AI智能问答不限次', 'AI报告自动生成', '实时数据监控', '多店铺管理']
			},
			usage: [
				{ label: 'AI 问答', used: 342, total: 999, unit: '次', color: '#6366f1' },
				{ label: '分析报告', used: 8, total: 30, unit: '份', color: '#10b981' },
				{ label: '管理店铺', used: 1, total: 5, unit: '个', color: '#f59e0b' }
			],
			accountMenus: [
				{ uniIcon: 'person-filled', label: '账号信息', value: '' },
				{ uniIcon: 'notification-filled', label: '消息通知', value: '已开启' },
				{ uniIcon: 'locked-filled', label: '账号安全', value: '' },
				{ uniIcon: 'shop-filled', label: '店铺绑定', value: '1个店铺' },
				{ uniIcon: 'phone-filled', label: '登录设备', value: '2台' }
			],
			supportMenus: [
				{ uniIcon: 'help-filled', label: '使用帮助', badge: '' },
				{ uniIcon: 'chat-filled', label: '联系客服', badge: '' },
				{ uniIcon: 'loop', label: '检查更新', badge: '有新版本' },
				{ uniIcon: 'star-filled', label: '给我们评分', badge: '' }
			],
			planOptions: [
				{ name: '专业版 Pro', price: 299, period: '月', desc: '单店铺 · AI问答200次/月', recommended: false },
				{ name: '旗舰版 Ultra', price: 799, period: '季', desc: '多店铺 · AI问答不限次', recommended: true },
				{ name: '企业版 Enterprise', price: 2499, period: '年', desc: '5店铺 · 全功能 · 专属客服', recommended: false }
			]
		}
	},
	onLoad() {
		const user = uni.getStorageSync('dn_user');
		if (user && user.name) {
			this.userInfo.name = user.name;
		}
	},
	methods: {
		handleMenu(item) {
			if (item.label === '检查更新') {
				uni.showToast({ title: '发现新版本 v1.1.0', icon: 'none' });
				return;
			}
			if (item.label === '联系客服') {
				uni.showToast({ title: '客服：400-888-8888', icon: 'none', duration: 2500 });
				return;
			}
			uni.showToast({ title: item.label, icon: 'none' });
		},
		confirmRenew() {
			this.showRenew = false;
			uni.showToast({ title: '续费成功！', icon: 'success' });
		},
		doLogout() {
			uni.showModal({
				title: '退出登录',
				content: '确定要退出当前账号吗？',
				success: (res) => {
					if (res.confirm) {
						uni.removeStorageSync('dn_user');
						uni.reLaunch({ url: '/pages/login/login' });
					}
				}
			});
		}
	}
}
</script>

<style lang="scss">
.page-wrap {
	width: 100%;
	height: 100%;
	position: relative;
}

.page-bg {
	background: #0f1117;
	min-height: 100vh;
}

/* 头部 */
.profile-header {
	background: linear-gradient(160deg, #1a1f35, #161b27);
	padding: 48rpx 32rpx 40rpx;
	display: flex;
	align-items: center;
	justify-content: space-between;
	border-bottom: 1rpx solid rgba(255,255,255,0.06);
}

.user-info { flex: 1; }

.user-name {
	font-size: 36rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 8rpx;
}

.user-id, .user-shop {
	font-size: 22rpx;
	color: #475569;
	display: block;
	margin-top: 4rpx;
}

.vip-badge {
	background: linear-gradient(135deg, #f59e0b, #fbbf24);
	border-radius: 12rpx;
	padding: 8rpx 20rpx;
	flex-shrink: 0;
}

.vip-text {
	font-size: 22rpx;
	color: #1a1000;
	font-weight: 800;
}

/* 套餐卡片 */
.section-pad {
	padding: 32rpx 28rpx 0;
}

.section-title {
	font-size: 30rpx;
	font-weight: 600;
	color: #f1f5f9;
	display: block;
	margin-bottom: 20rpx;
}

.plan-card {
	background: linear-gradient(135deg, #1a1f35, #1e2a45);
	border: 1rpx solid rgba(99,102,241,0.3);
	border-radius: 24rpx;
	padding: 32rpx;
}

.plan-top {
	display: flex;
	justify-content: space-between;
	align-items: flex-start;
	margin-bottom: 24rpx;
}

.plan-name {
	font-size: 32rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 6rpx;
}

.plan-desc {
	font-size: 22rpx;
	color: #6366f1;
}

.plan-renew-btn {
	background: linear-gradient(135deg, #6366f1, #818cf8);
	padding: 14rpx 28rpx;
	border-radius: 14rpx;
}

.plan-renew-text {
	font-size: 26rpx;
	color: #fff;
	font-weight: 600;
}

.plan-progress-area {
	margin-bottom: 24rpx;
}

.plan-dates {
	display: flex;
	justify-content: space-between;
	margin-bottom: 12rpx;
}

.plan-date-text {
	font-size: 22rpx;
	color: #94a3b8;
}

.plan-remain {
	font-size: 22rpx;
	font-weight: 600;
}

.plan-remain.ok { color: #10b981; }
.plan-remain.warn { color: #f59e0b; }

.plan-bar-bg {
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.plan-bar {
	height: 100%;
	background: linear-gradient(90deg, #6366f1, #818cf8);
	border-radius: 4rpx;
}

.plan-features {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 12rpx;
}

.plan-feature {
	display: flex;
	gap: 10rpx;
	align-items: center;
}

.pf-icon {
	font-size: 22rpx;
	color: #10b981;
}

.pf-text {
	font-size: 22rpx;
	color: #94a3b8;
}

/* 用量 */
.usage-list {
	background: #161b27;
	border-radius: 20rpx;
	padding: 8rpx 28rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.usage-item {
	display: flex;
	align-items: center;
	gap: 16rpx;
	padding: 22rpx 0;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
}

.usage-item:last-child { border-bottom: none; }

.usage-left {
	display: flex;
	align-items: center;
	width: 160rpx;
}

.usage-label {
	font-size: 26rpx;
	color: #94a3b8;
}

.usage-right {
	flex: 1;
	display: flex;
	flex-direction: column;
	gap: 8rpx;
}

.usage-bar-bg {
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.usage-bar {
	height: 100%;
	border-radius: 4rpx;
}

.usage-num {
	font-size: 20rpx;
	color: #475569;
}

/* 菜单 */
.menu-group {
	background: #161b27;
	border-radius: 20rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
	overflow: hidden;
}

.menu-item {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 28rpx 28rpx;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
}

.menu-item.last { border-bottom: none; }

.mi-left {
	display: flex;
	align-items: center;
}

.mi-icon { font-size: 30rpx; }

.mi-label {
	font-size: 28rpx;
	color: #e2e8f0;
}

.mi-right {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.mi-value {
	font-size: 24rpx;
	color: #475569;
}

.mi-badge {
	font-size: 20rpx;
	color: #f59e0b;
	background: rgba(245,158,11,0.12);
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
}

.mi-arrow {
	font-size: 36rpx;
	color: #334155;
	line-height: 1;
}

/* 退出 */
.logout-wrap {
	display: flex;
	flex-direction: column;
	align-items: center;
	padding-top: 48rpx;
	padding-bottom: 60rpx;
}

.logout-btn {
	width: 100%;
	height: 88rpx;
	background: #161b27;
	border: 1rpx solid rgba(239,68,68,0.3);
	border-radius: 20rpx;
	display: flex;
	align-items: center;
	justify-content: center;
	margin-bottom: 32rpx;
}

.logout-text {
	font-size: 30rpx;
	color: #ef4444;
	font-weight: 500;
}

.app-version {
	font-size: 22rpx;
	color: #1e293b;
}

/* 续费弹窗 */
.renew-overlay {
	position: fixed;
	inset: 0;
	background: rgba(0,0,0,0.6);
	display: flex;
	align-items: flex-end;
	z-index: 999;
}

.renew-sheet {
	width: 100%;
	background: #161b27;
	border-radius: 36rpx 36rpx 0 0;
	padding: 40rpx 28rpx 60rpx;
}

.renew-title {
	font-size: 34rpx;
	font-weight: 700;
	color: #f1f5f9;
	text-align: center;
	display: block;
	margin-bottom: 32rpx;
}

.plan-options {
	display: flex;
	flex-direction: column;
	gap: 16rpx;
	margin-bottom: 32rpx;
}

.plan-option {
	background: #1e2535;
	border: 2rpx solid rgba(255,255,255,0.08);
	border-radius: 20rpx;
	padding: 28rpx;
	position: relative;
}

.plan-option.selected {
	border-color: #6366f1;
	background: rgba(99,102,241,0.08);
}

.plan-option.recommended {
	border-color: #f59e0b;
}

.recommend-tag {
	position: absolute;
	top: -16rpx;
	right: 28rpx;
	background: #f59e0b;
	border-radius: 8rpx;
	padding: 4rpx 16rpx;
}

.recommend-text {
	font-size: 20rpx;
	color: #1a1000;
	font-weight: 700;
}

.po-name {
	font-size: 30rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 8rpx;
}

.po-price {
	font-size: 44rpx;
	font-weight: 800;
	color: #6366f1;
	display: block;
	margin-bottom: 8rpx;
}

.po-unit {
	font-size: 24rpx;
	color: #94a3b8;
}

.po-desc {
	font-size: 22rpx;
	color: #475569;
}

.renew-confirm-btn {
	width: 100%;
	height: 96rpx;
	background: linear-gradient(135deg, #6366f1, #818cf8);
	border-radius: 20rpx;
	display: flex;
	align-items: center;
	justify-content: center;
	margin-bottom: 20rpx;
}

.renew-confirm-text {
	font-size: 32rpx;
	color: #fff;
	font-weight: 700;
}

.renew-cancel {
	font-size: 28rpx;
	color: #475569;
	text-align: center;
	display: block;
}
</style>
