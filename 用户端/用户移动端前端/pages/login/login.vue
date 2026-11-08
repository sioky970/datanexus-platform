<template>
	<view class="login-page">
		<!-- 顶部品牌区 -->
		<view class="brand-area">
			<image class="brand-logo" src="/static/cropped-image.png" mode="widthFix" />
			<text class="brand-sub">DataNexus · 电商智能分析平台</text>
		</view>

		<!-- Tab 切换 -->
		<view class="tab-bar">
			<view
				v-for="(tab, i) in tabs" :key="i"
				class="tab-item"
				:class="{ active: activeTab === i }"
				@tap="activeTab = i"
			>
				<text class="tab-text">{{ tab }}</text>
			</view>
		</view>

		<!-- 手机号验证码登录 -->
		<view v-if="activeTab === 0" class="form-area">
			<view class="input-group">
				<text class="input-label">手机号</text>
				<view class="input-wrap">
					<text class="prefix">+86</text>
					<input
						class="input-field"
						type="number"
						v-model="phone"
						placeholder="请输入手机号"
						placeholder-style="color:#475569"
						maxlength="11"
					/>
				</view>
			</view>
			<view class="input-group">
				<text class="input-label">验证码</text>
				<view class="input-wrap">
					<input
						class="input-field"
						type="number"
						v-model="smsCode"
						placeholder="请输入验证码"
						placeholder-style="color:#475569"
						maxlength="6"
					/>
					<view class="sms-btn" :class="{ disabled: smsCounting }" @tap="sendSms">
						<text class="sms-btn-text">{{ smsCounting ? `${smsCountdown}s` : '获取验证码' }}</text>
					</view>
				</view>
			</view>
			<view class="login-btn" @tap="doLogin">
				<text class="login-btn-text">登 录</text>
			</view>
		</view>

		<!-- 账号密码登录 -->
		<view v-if="activeTab === 1" class="form-area">
			<view class="input-group">
				<text class="input-label">账号</text>
				<view class="input-wrap">
					<input
						class="input-field"
						v-model="username"
						placeholder="请输入账号 / 手机号"
						placeholder-style="color:#475569"
					/>
				</view>
			</view>
			<view class="input-group">
				<text class="input-label">密码</text>
				<view class="input-wrap">
					<input
						class="input-field"
						:type="showPwd ? 'text' : 'password'"
						v-model="password"
						placeholder="请输入密码"
						placeholder-style="color:#475569"
					/>
					<text class="pwd-toggle" @tap="showPwd = !showPwd">{{ showPwd ? '隐藏' : '显示' }}</text>
				</view>
			</view>
			<view class="login-btn" @tap="doLogin">
				<text class="login-btn-text">登 录</text>
			</view>
			<view class="forgot-row">
				<text class="forgot-text">忘记密码？</text>
			</view>
		</view>

		<!-- 扫码登录 -->
		<view v-if="activeTab === 2" class="qr-area">
			<view class="qr-card">
				<view class="qr-box">
					<!-- 模拟二维码 -->
					<view class="qr-mock">
						<view class="qr-finder tl"></view>
						<view class="qr-finder tr"></view>
						<view class="qr-finder bl"></view>
						<view class="qr-dots">
							<view v-for="row in 11" :key="row" class="qr-row">
								<view
									v-for="col in 11" :key="col"
									class="qr-dot"
									:style="{ opacity: getDotOpacity(row, col) }"
								></view>
							</view>
						</view>
						<view class="qr-scan-line"></view>
						<!-- 中心 logo -->
						<view class="qr-center-logo">
							<text class="qr-logo-text">数</text>
						</view>
					</view>
				</view>
				<text class="qr-tip">使用数联千机 App 扫码登录</text>
				<text class="qr-sub">或使用已登录手机扫码确认</text>
			</view>
			<view class="qr-refresh" @tap="">
				<text class="qr-refresh-text">刷新二维码</text>
			</view>
		</view>

		<!-- 底部协议 -->
		<view class="agreement">
			<text class="agree-text">登录即代表同意</text>
			<text class="agree-link">《用户协议》</text>
			<text class="agree-text">和</text>
			<text class="agree-link">《隐私政策》</text>
		</view>
	</view>
</template>

<script>
export default {
	data() {
		return {
			tabs: ['手机验证码', '账号密码', '扫码登录'],
			activeTab: 0,
			phone: '',
			smsCode: '',
			username: '',
			password: '',
			showPwd: false,
			smsCounting: false,
			smsCountdown: 60,
			smsTimer: null
		}
	},
	methods: {
		sendSms() {
			if (this.smsCounting) return;
			if (this.phone.length !== 11) {
				uni.showToast({ title: '请输入正确手机号', icon: 'none' });
				return;
			}
			uni.showToast({ title: '验证码已发送', icon: 'none' });
			this.smsCounting = true;
			this.smsCountdown = 60;
			this.smsTimer = setInterval(() => {
				this.smsCountdown--;
				if (this.smsCountdown <= 0) {
					clearInterval(this.smsTimer);
					this.smsCounting = false;
				}
			}, 1000);
		},
		doLogin() {
			uni.showLoading({ title: '登录中...' });
			setTimeout(() => {
				uni.hideLoading();
				uni.setStorageSync('dn_user', {
					name: this.phone || this.username || '演示用户',
					avatar: '',
					plan: 'Ultra',
					expire: '2026-12-31'
				});
				uni.reLaunch({ url: '/pages/chat/chat' });
			}, 800);
		},
		getDotOpacity(row, col) {
			const seed = (row * 13 + col * 7) % 3;
			return seed === 0 ? 1 : seed === 1 ? 0 : 0;
		}
	},
	onUnload() {
		if (this.smsTimer) clearInterval(this.smsTimer);
	}
}
</script>

<style lang="scss">
.login-page {
	min-height: 100vh;
	background: #0f1117;
	display: flex;
	flex-direction: column;
	align-items: center;
	padding: 0 48rpx;
}

.brand-area {
	display: flex;
	flex-direction: column;
	align-items: center;
	padding-top: 120rpx;
	padding-bottom: 60rpx;
}

.brand-logo {
	width: 400rpx;
	margin-bottom: 20rpx;
}

.brand-name {
	font-size: 48rpx;
	font-weight: 700;
	color: #f1f5f9;
	letter-spacing: 4rpx;
}

.brand-sub {
	font-size: 24rpx;
	color: #475569;
	margin-top: 12rpx;
	letter-spacing: 1rpx;
}

/* Tab */
.tab-bar {
	display: flex;
	width: 100%;
	background: #161b27;
	border-radius: 20rpx;
	padding: 8rpx;
	margin-bottom: 48rpx;
}

.tab-item {
	flex: 1;
	display: flex;
	justify-content: center;
	align-items: center;
	padding: 20rpx 0;
	border-radius: 14rpx;
	transition: all 0.2s;
}

.tab-item.active {
	background: #6366f1;
}

.tab-text {
	font-size: 28rpx;
	color: #94a3b8;
}

.tab-item.active .tab-text {
	color: #ffffff;
	font-weight: 600;
}

/* Form */
.form-area {
	width: 100%;
}

.input-group {
	margin-bottom: 32rpx;
}

.input-label {
	font-size: 26rpx;
	color: #94a3b8;
	margin-bottom: 16rpx;
	display: block;
}

.input-wrap {
	display: flex;
	align-items: center;
	background: #1e2535;
	border-radius: 16rpx;
	border: 1rpx solid rgba(255,255,255,0.08);
	padding: 0 28rpx;
	height: 96rpx;
}

.prefix {
	font-size: 28rpx;
	color: #94a3b8;
	margin-right: 20rpx;
	padding-right: 20rpx;
	border-right: 1rpx solid rgba(255,255,255,0.12);
}

.input-field {
	flex: 1;
	font-size: 30rpx;
	color: #f1f5f9;
	background: transparent;
	border: none;
	height: 100%;
}

.sms-btn {
	padding: 12rpx 24rpx;
	background: rgba(99,102,241,0.15);
	border-radius: 10rpx;
	border: 1rpx solid rgba(99,102,241,0.4);
}

.sms-btn.disabled {
	opacity: 0.5;
}

.sms-btn-text {
	font-size: 24rpx;
	color: #818cf8;
	white-space: nowrap;
}

.pwd-toggle {
	font-size: 24rpx;
	color: #6366f1;
	padding: 8rpx 0 8rpx 20rpx;
}

.login-btn {
	width: 100%;
	height: 96rpx;
	background: linear-gradient(135deg, #6366f1, #818cf8);
	border-radius: 16rpx;
	display: flex;
	align-items: center;
	justify-content: center;
	margin-top: 16rpx;
	box-shadow: 0 8rpx 24rpx rgba(99,102,241,0.35);
}

.login-btn-text {
	font-size: 32rpx;
	color: #ffffff;
	font-weight: 600;
	letter-spacing: 8rpx;
}

.forgot-row {
	display: flex;
	justify-content: flex-end;
	margin-top: 20rpx;
}

.forgot-text {
	font-size: 24rpx;
	color: #6366f1;
}

/* 二维码 */
.qr-area {
	width: 100%;
	display: flex;
	flex-direction: column;
	align-items: center;
}

.qr-card {
	background: #161b27;
	border-radius: 24rpx;
	padding: 48rpx 40rpx 36rpx;
	width: 100%;
	display: flex;
	flex-direction: column;
	align-items: center;
	border: 1rpx solid rgba(255,255,255,0.08);
}

.qr-box {
	padding: 20rpx;
	background: #ffffff;
	border-radius: 16rpx;
	margin-bottom: 30rpx;
}

.qr-mock {
	width: 320rpx;
	height: 320rpx;
	position: relative;
	display: grid;
	grid-template-columns: repeat(11, 1fr);
	grid-template-rows: repeat(11, 1fr);
	gap: 4rpx;
	padding: 16rpx;
	background: #fff;
}

.qr-finder {
	position: absolute;
	width: 88rpx;
	height: 88rpx;
	border: 10rpx solid #000;
	background: #fff;
	z-index: 2;
}

.qr-finder::after {
	content: '';
	position: absolute;
	top: 50%;
	left: 50%;
	transform: translate(-50%, -50%);
	width: 36rpx;
	height: 36rpx;
	background: #000;
}

.qr-finder.tl { top: 16rpx; left: 16rpx; }
.qr-finder.tr { top: 16rpx; right: 16rpx; }
.qr-finder.bl { bottom: 16rpx; left: 16rpx; }

.qr-dots {
	position: absolute;
	inset: 0;
	display: flex;
	flex-direction: column;
	justify-content: center;
	align-items: center;
	gap: 5rpx;
	padding: 108rpx 108rpx 108rpx 108rpx;
}

.qr-row {
	display: flex;
	gap: 5rpx;
}

.qr-dot {
	width: 14rpx;
	height: 14rpx;
	background: #000;
	border-radius: 2rpx;
}

.qr-scan-line {
	position: absolute;
	left: 16rpx;
	right: 16rpx;
	height: 4rpx;
	background: linear-gradient(90deg, transparent, #6366f1, transparent);
	animation: scan 2s linear infinite;
	z-index: 3;
}

@keyframes scan {
	0% { top: 20rpx; opacity: 1; }
	50% { top: 295rpx; opacity: 1; }
	100% { top: 20rpx; opacity: 1; }
}

.qr-center-logo {
	position: absolute;
	top: 50%;
	left: 50%;
	transform: translate(-50%, -50%);
	width: 60rpx;
	height: 60rpx;
	background: #6366f1;
	border-radius: 12rpx;
	display: flex;
	align-items: center;
	justify-content: center;
	z-index: 4;
	border: 4rpx solid #fff;
}

.qr-logo-text {
	color: #fff;
	font-size: 28rpx;
	font-weight: 700;
}

.qr-tip {
	font-size: 28rpx;
	color: #f1f5f9;
	font-weight: 500;
}

.qr-sub {
	font-size: 22rpx;
	color: #475569;
	margin-top: 10rpx;
}

.qr-refresh {
	margin-top: 24rpx;
}

.qr-refresh-text {
	font-size: 26rpx;
	color: #6366f1;
}

/* 底部协议 */
.agreement {
	position: fixed;
	bottom: 60rpx;
	display: flex;
	flex-direction: row;
	align-items: center;
	flex-wrap: wrap;
	justify-content: center;
}

.agree-text {
	font-size: 22rpx;
	color: #475569;
}

.agree-link {
	font-size: 22rpx;
	color: #6366f1;
}
</style>
