<template>
	<view class="page-bg">
		<!-- 列表视图 -->
		<view v-if="!currentReport">
			<!-- 生成报告入口 -->
			<view class="gen-card" @tap="generateReport">
				<view class="gen-text-wrap">
					<text class="gen-title">生成新报告</text>
					<text class="gen-sub">数联AI 智能分析 · 一键生成店铺诊断报告</text>
				</view>
				<text class="gen-arrow">›</text>
			</view>

			<!-- 报告类型筛选 -->
			<view class="filter-row">
				<view
					v-for="(f, i) in filters" :key="i"
					class="filter-btn"
					:class="{ active: filterIdx === i }"
					@tap="filterIdx = i"
				>
					<text class="filter-text">{{ f }}</text>
				</view>
			</view>

			<!-- 报告列表 -->
			<scroll-view scroll-y style="flex:1">
				<view class="report-list">
					<view
						v-for="(r, i) in filteredReports" :key="i"
						class="report-item"
						@tap="openReport(r)"
					>
						<view class="ri-top">
							<view class="ri-type-badge" :class="r.type">
								<text class="ri-type-text">{{ r.typeLabel }}</text>
							</view>
							<text class="ri-date">{{ r.date }}</text>
						</view>
						<text class="ri-title">{{ r.title }}</text>
						<text class="ri-summary">{{ r.summary }}</text>
						<view class="ri-bottom">
							<view class="ri-score-row">
								<text class="ri-score-label">综合评分</text>
								<text class="ri-score" :class="r.score >= 80 ? 'good' : r.score >= 60 ? 'mid' : 'bad'">{{ r.score }}</text>
							</view>
							<text class="ri-read-btn">查看详情 ›</text>
						</view>
					</view>
				</view>
			</scroll-view>
		</view>

		<!-- 报告详情 -->
		<view v-else class="report-detail">
			<view class="rd-header">
				<view class="rd-back" @tap="currentReport = null">
					<text class="rd-back-text">‹ 返回</text>
				</view>
				<text class="rd-title">{{ currentReport.title }}</text>
				<text class="rd-date">{{ currentReport.date }}</text>
			</view>

			<scroll-view class="rd-content" scroll-y>
				<!-- 总分 -->
				<view class="rd-score-card">
					<view class="rd-score-left">
						<text class="rd-score-num">{{ currentReport.score }}</text>
						<text class="rd-score-label">综合评分</text>
					</view>
					<view class="rd-score-right">
						<view v-for="(d, i) in currentReport.dimensions" :key="i" class="rd-dim">
							<text class="rd-dim-label">{{ d.label }}</text>
							<view class="rd-dim-bar-bg">
								<view class="rd-dim-bar" :style="{ width: d.score + '%', background: d.color }"></view>
							</view>
							<text class="rd-dim-score" :style="{ color: d.color }">{{ d.score }}</text>
						</view>
					</view>
				</view>

				<!-- 报告正文（Markdown模拟）-->
				<view class="rd-body">
					<view v-for="(block, i) in currentReport.blocks" :key="i">
						<!-- 标题 -->
						<text v-if="block.type === 'h2'" class="rd-h2">{{ block.text }}</text>
						<text v-if="block.type === 'h3'" class="rd-h3">{{ block.text }}</text>
						<!-- 段落 -->
						<text v-if="block.type === 'p'" class="rd-p">{{ block.text }}</text>
						<!-- 要点 -->
						<view v-if="block.type === 'bullet'" class="rd-bullet">
							<text class="rd-bullet-dot">•</text>
							<text class="rd-bullet-text">{{ block.text }}</text>
						</view>
						<!-- 提示框 -->
						<view v-if="block.type === 'tip'" class="rd-tip" :class="block.level">
							<text class="rd-tip-badge">{{ block.level === 'warn' ? '注意' : '建议' }}</text>
							<text class="rd-tip-text">{{ block.text }}</text>
						</view>
						<!-- 分隔 -->
						<view v-if="block.type === 'divider'" class="rd-divider"></view>
					</view>
				</view>
			</scroll-view>
		</view>

		<!-- 生成中遮罩 -->
		<view v-if="generating" class="gen-overlay">
			<view class="gen-loading-card">
				<view class="gen-loading-icon">
					<text class="gen-loading-text">数</text>
				</view>
				<text class="gen-loading-title">数联AI正在生成中...</text>
				<text class="gen-loading-sub">{{ genStep }}</text>
				<view class="gen-progress-bg">
					<view class="gen-progress-bar" :style="{ width: genProgress + '%' }"></view>
				</view>
			</view>
		</view>

		<!-- 自定义底部导航栏 -->
		<custom-tabbar :current-index="3" />
	</view>
</template>

<script>
const SAMPLE_BLOCKS = [
	{ type: 'h2', text: '一、店铺综合诊断' },
	{ type: 'p', text: '本报告基于过去7日的运营数据，结合行业基准进行全维度分析。店铺整体表现良好，GMV环比增长12.3%，但存在部分可优化空间。' },
	{ type: 'h3', text: '1.1 流量分析' },
	{ type: 'p', text: '近7日访客总量为89,929人次，搜索流量占比42%为主要来源。直播流量占比16%，较上月提升4个百分点，趋势向好。' },
	{ type: 'bullet', text: '搜索流量中，品牌词占比仅9%，建议加强品牌曝光投放' },
	{ type: 'bullet', text: '活动引流转化率为5.2%，高于搜索流量3.1%，建议持续参与平台活动' },
	{ type: 'tip', level: 'info', text: '建议：当前自然搜索排名有提升空间，可通过优化宝贝标题关键词布局改善' },
	{ type: 'divider' },
	{ type: 'h2', text: '二、广告效率分析' },
	{ type: 'p', text: '广告综合ROI为3.24，处于行业良好水平（行业均值2.8）。但点击率2.18%低于行业优质卖家的3.5%基准，主图优化空间较大。' },
	{ type: 'h3', text: '2.1 需重点关注的广告计划' },
	{ type: 'bullet', text: '「竞品关键词拦截」计划ROI仅1.8，建议暂停或调整出价策略' },
	{ type: 'bullet', text: '「618大促专场」计划点击转化率偏低，创意素材需更新' },
	{ type: 'tip', level: 'warn', text: '警告：有3个关键词的点击率持续低于1%超过5天，建议暂停或降价处理' },
	{ type: 'divider' },
	{ type: 'h2', text: '三、转化漏斗诊断' },
	{ type: 'p', text: '当前加购率18.3%处于正常区间，但支付转化率68.5%较上周下降1.4%，需关注转化流失环节。' },
	{ type: 'bullet', text: '部分商品详情页首屏信息不够清晰，建议A/B测试不同版本' },
	{ type: 'bullet', text: '运费设置偏高可能是支付流失主因，建议对高客单价商品设置免邮门槛' },
	{ type: 'tip', level: 'info', text: '建议：开启「限时优惠」标签可有效提升犹豫用户的决策速度' },
	{ type: 'divider' },
	{ type: 'h2', text: '四、优化行动清单' },
	{ type: 'bullet', text: '【紧急】更新点击率低于1%的广告素材（影响：广告ROI提升约0.3）' },
	{ type: 'bullet', text: '【本周】优化物流DSR评分：及时更新物流信息，差评回复率需达到100%' },
	{ type: 'bullet', text: '【本月】完善品牌词搜索布局，建议投放品牌专区广告' }
];

export default {
	data() {
		return {
			filters: ['全部', '日报', '周报', '月报'],
			filterIdx: 0,
			currentReport: null,
			generating: false,
			genStep: '',
			genProgress: 0,
			genTimer: null,
			reports: [
				{
					title: '店铺7日综合诊断报告',
					type: 'weekly', typeLabel: '周报',
					date: '2026-03-25',
					summary: '本周GMV环比增长12.3%，广告ROI 3.24，物流DSR低于行业均值需改善',
					score: 82,
					dimensions: [
						{ label: '流量', score: 78, color: '#6366f1' },
						{ label: '转化', score: 84, color: '#10b981' },
						{ label: '广告', score: 88, color: '#f59e0b' },
						{ label: '服务', score: 74, color: '#ef4444' }
					],
					blocks: SAMPLE_BLOCKS
				},
				{
					title: '3月份运营月度报告',
					type: 'monthly', typeLabel: '月报',
					date: '2026-03-01',
					summary: '月度GMV ¥743,880，较2月增长20.1%，新品测款ROI达4.2表现亮眼',
					score: 79,
					dimensions: [
						{ label: '流量', score: 75, color: '#6366f1' },
						{ label: '转化', score: 80, color: '#10b981' },
						{ label: '广告', score: 82, color: '#f59e0b' },
						{ label: '服务', score: 71, color: '#ef4444' }
					],
					blocks: SAMPLE_BLOCKS
				},
				{
					title: '今日店铺日报',
					type: 'daily', typeLabel: '日报',
					date: '2026-03-31',
					summary: '今日GMV ¥28,340，访客1,284人，广告花费¥1,284，整体运营正常',
					score: 88,
					dimensions: [
						{ label: '流量', score: 85, color: '#6366f1' },
						{ label: '转化', score: 90, color: '#10b981' },
						{ label: '广告', score: 92, color: '#f59e0b' },
						{ label: '服务', score: 80, color: '#ef4444' }
					],
					blocks: SAMPLE_BLOCKS
				}
			]
		}
	},
	computed: {
		filteredReports() {
			const typeMap = ['', 'daily', 'weekly', 'monthly'];
			if (this.filterIdx === 0) return this.reports;
			return this.reports.filter(r => r.type === typeMap[this.filterIdx]);
		}
	},
	methods: {
		openReport(r) {
			this.currentReport = r;
		},
		generateReport() {
			this.generating = true;
			this.genProgress = 0;
			const steps = ['读取已入库经营数据...', '分析流量结构...', '诊断广告效率...', '生成优化建议...', '报告生成完成 ✓'];
			let i = 0;
			this.genStep = steps[0];
			this.genTimer = setInterval(() => {
				this.genProgress += 20;
				i++;
				if (i < steps.length) {
					this.genStep = steps[i];
				}
				if (this.genProgress >= 100) {
					clearInterval(this.genTimer);
					setTimeout(() => {
						this.generating = false;
						const newReport = {
							title: `店铺今日AI诊断报告`,
							type: 'daily', typeLabel: '日报',
							date: new Date().toISOString().slice(0, 10),
							summary: 'AI实时分析生成 · 综合运营状况良好，有3项优化建议',
							score: 85,
							dimensions: [
								{ label: '流量', score: 82, color: '#6366f1' },
								{ label: '转化', score: 87, color: '#10b981' },
								{ label: '广告', score: 90, color: '#f59e0b' },
								{ label: '服务', score: 78, color: '#ef4444' }
							],
							blocks: SAMPLE_BLOCKS
						};
						this.reports.unshift(newReport);
						this.currentReport = newReport;
					}, 500);
				}
			}, 500);
		}
	},
	onUnload() {
		if (this.genTimer) clearInterval(this.genTimer);
	}
}
</script>

<style lang="scss">
.page-bg {
	background: #0f1117;
	min-height: 100vh;
	height: 100vh;
	display: flex;
	flex-direction: column;
}

/* 生成入口 */
.gen-card {
	margin: 28rpx 28rpx 0;
	background: linear-gradient(135deg, #1a1f35, #1e2a45);
	border: 1rpx solid rgba(99,102,241,0.3);
	border-radius: 24rpx;
	padding: 32rpx;
	display: flex;
	align-items: center;
	gap: 24rpx;
}

.gen-text-wrap {
	flex: 1;
}

.gen-title {
	font-size: 32rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 6rpx;
}

.gen-sub {
	font-size: 22rpx;
	color: #6366f1;
}

.gen-arrow {
	font-size: 48rpx;
	color: #475569;
}

/* 筛选 */
.filter-row {
	display: flex;
	gap: 12rpx;
	padding: 24rpx 28rpx 12rpx;
}

.filter-btn {
	padding: 12rpx 28rpx;
	border-radius: 12rpx;
	background: #161b27;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.filter-btn.active {
	background: rgba(99,102,241,0.15);
	border-color: rgba(99,102,241,0.4);
}

.filter-text {
	font-size: 26rpx;
	color: #94a3b8;
}

.filter-btn.active .filter-text {
	color: #818cf8;
	font-weight: 600;
}

/* 报告列表 */
.report-list {
	padding: 12rpx 28rpx 130rpx;
	display: flex;
	flex-direction: column;
	gap: 20rpx;
}

.report-item {
	background: #161b27;
	border-radius: 24rpx;
	padding: 32rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.ri-top {
	display: flex;
	justify-content: space-between;
	align-items: center;
	margin-bottom: 16rpx;
}

.ri-type-badge {
	padding: 6rpx 18rpx;
	border-radius: 10rpx;
}

.ri-type-badge.daily { background: rgba(99,102,241,0.15); }
.ri-type-badge.weekly { background: rgba(16,185,129,0.12); }
.ri-type-badge.monthly { background: rgba(245,158,11,0.12); }

.ri-type-text {
	font-size: 22rpx;
}

.ri-type-badge.daily .ri-type-text { color: #818cf8; }
.ri-type-badge.weekly .ri-type-text { color: #10b981; }
.ri-type-badge.monthly .ri-type-text { color: #f59e0b; }

.ri-date {
	font-size: 22rpx;
	color: #475569;
}

.ri-title {
	font-size: 30rpx;
	font-weight: 600;
	color: #f1f5f9;
	display: block;
	margin-bottom: 12rpx;
}

.ri-summary {
	font-size: 24rpx;
	color: #94a3b8;
	line-height: 1.6;
	display: block;
	margin-bottom: 24rpx;
}

.ri-bottom {
	display: flex;
	justify-content: space-between;
	align-items: center;
}

.ri-score-row {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.ri-score-label {
	font-size: 22rpx;
	color: #475569;
}

.ri-score {
	font-size: 36rpx;
	font-weight: 800;
}

.ri-score.good { color: #10b981; }
.ri-score.mid { color: #f59e0b; }
.ri-score.bad { color: #ef4444; }

.ri-read-btn {
	font-size: 26rpx;
	color: #6366f1;
}

/* 详情页 */
.report-detail {
	display: flex;
	flex-direction: column;
	height: 100vh;
	position: relative;
}

.rd-header {
	background: #161b27;
	padding: 24rpx 28rpx;
	border-bottom: 1rpx solid rgba(255,255,255,0.07);
	position: fixed;
	top: 0;
	left: 0;
	right: 0;
	z-index: 100;
}

.rd-back {
	margin-bottom: 12rpx;
	display: flex;
	align-items: center;
}

.rd-back-text {
	font-size: 28rpx;
	color: #6366f1;
}

.rd-title {
	font-size: 34rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
}

.rd-date {
	font-size: 22rpx;
	color: #475569;
	margin-top: 6rpx;
	display: block;
}

.rd-content {
	flex: 1;
	overflow: hidden;
}

.rd-score-card {
	margin: 28rpx;
	background: #161b27;
	border-radius: 24rpx;
	padding: 32rpx;
	display: flex;
	gap: 32rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.rd-score-left {
	display: flex;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	width: 140rpx;
	flex-shrink: 0;
}

.rd-score-num {
	font-size: 72rpx;
	font-weight: 800;
	color: #10b981;
}

.rd-score-label {
	font-size: 20rpx;
	color: #475569;
}

.rd-score-right {
	flex: 1;
	display: flex;
	flex-direction: column;
	gap: 16rpx;
	justify-content: center;
}

.rd-dim {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.rd-dim-label {
	font-size: 22rpx;
	color: #94a3b8;
	width: 60rpx;
}

.rd-dim-bar-bg {
	flex: 1;
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.rd-dim-bar {
	height: 100%;
	border-radius: 4rpx;
}

.rd-dim-score {
	font-size: 24rpx;
	font-weight: 700;
	width: 40rpx;
	text-align: right;
}

.rd-body {
	padding: 0 28rpx 240rpx;
	padding-top: 28rpx;
}

.rd-h2 {
	font-size: 34rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin: 40rpx 0 16rpx;
}

.rd-h3 {
	font-size: 30rpx;
	font-weight: 600;
	color: #e2e8f0;
	display: block;
	margin: 28rpx 0 12rpx;
}

.rd-p {
	font-size: 28rpx;
	color: #94a3b8;
	line-height: 1.8;
	display: block;
	margin-bottom: 16rpx;
}

.rd-bullet {
	display: flex;
	gap: 12rpx;
	margin-bottom: 12rpx;
	padding-left: 8rpx;
}

.rd-bullet-dot {
	color: #6366f1;
	font-size: 28rpx;
	line-height: 1.8;
	flex-shrink: 0;
}

.rd-bullet-text {
	font-size: 27rpx;
	color: #94a3b8;
	line-height: 1.8;
}

.rd-tip {
	display: flex;
	gap: 16rpx;
	padding: 20rpx 24rpx;
	border-radius: 16rpx;
	margin: 16rpx 0;
	align-items: flex-start;
}

.rd-tip.info {
	background: rgba(99,102,241,0.1);
	border-left: 4rpx solid #6366f1;
}

.rd-tip.warn {
	background: rgba(245,158,11,0.1);
	border-left: 4rpx solid #f59e0b;
}

.rd-tip-badge {
	font-size: 20rpx;
	font-weight: 600;
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
	flex-shrink: 0;
}

.rd-tip.info .rd-tip-badge {
	background: rgba(99,102,241,0.2);
	color: #818cf8;
}

.rd-tip.warn .rd-tip-badge {
	background: rgba(245,158,11,0.2);
	color: #f59e0b;
}

.rd-tip-text {
	font-size: 26rpx;
	line-height: 1.7;
	flex: 1;
}

.rd-tip.info .rd-tip-text { color: #818cf8; }
.rd-tip.warn .rd-tip-text { color: #f59e0b; }

.rd-divider {
	height: 1rpx;
	background: rgba(255,255,255,0.07);
	margin: 32rpx 0;
}

/* 生成遮罩 */
.gen-overlay {
	position: fixed;
	inset: 0;
	background: rgba(0,0,0,0.7);
	display: flex;
	align-items: center;
	justify-content: center;
	z-index: 999;
}

.gen-loading-card {
	background: #161b27;
	border-radius: 28rpx;
	padding: 56rpx 48rpx;
	width: 560rpx;
	display: flex;
	flex-direction: column;
	align-items: center;
	border: 1rpx solid rgba(99,102,241,0.3);
}

.gen-loading-icon {
	width: 100rpx;
	height: 100rpx;
	background: linear-gradient(135deg, #6366f1, #818cf8);
	border-radius: 28rpx;
	display: flex;
	align-items: center;
	justify-content: center;
	margin-bottom: 28rpx;
	animation: pulse 1.5s ease-in-out infinite;
}

@keyframes pulse {
	0%, 100% { box-shadow: 0 0 0 0 rgba(99,102,241,0.4); }
	50% { box-shadow: 0 0 0 20rpx rgba(99,102,241,0); }
}

.gen-loading-text {
	font-size: 44rpx;
	color: #fff;
	font-weight: 700;
}

.gen-loading-title {
	font-size: 32rpx;
	font-weight: 700;
	color: #f1f5f9;
	margin-bottom: 12rpx;
}

.gen-loading-sub {
	font-size: 24rpx;
	color: #94a3b8;
	margin-bottom: 32rpx;
}

.gen-progress-bg {
	width: 100%;
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.gen-progress-bar {
	height: 100%;
	background: linear-gradient(90deg, #6366f1, #818cf8);
	border-radius: 4rpx;
	transition: width 0.4s ease;
}
</style>
