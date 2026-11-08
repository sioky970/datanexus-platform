<template>
	<view class="page-wrap">
		<scroll-view class="page-bg" scroll-y>
		<!-- 顶部 Tab（店铺 / 广告） -->
		<view class="top-tab-bar">
			<view
				v-for="(tab, i) in topTabs" :key="i"
				class="top-tab"
				:class="{ active: topTab === i }"
				@tap="topTab = i"
			>
				<text class="top-tab-text">{{ tab }}</text>
			</view>
		</view>

		<!-- ========== 店铺数据 ========== -->
		<view v-if="topTab === 0">
			<!-- 健康评分 -->
			<view class="section-pad">
				<view class="health-card">
					<view class="health-left">
						<text class="health-score-label">店铺健康评分</text>
						<text class="health-score">82</text>
						<view class="health-badge">
							<text class="health-badge-text">良好</text>
						</view>
					</view>
					<view class="health-right">
						<view v-for="(item, i) in healthItems" :key="i" class="health-item">
							<text class="hi-label">{{ item.label }}</text>
							<view class="hi-bar-bg">
								<view class="hi-bar" :style="{ width: item.score + '%', background: item.color }"></view>
							</view>
							<text class="hi-score" :style="{ color: item.color }">{{ item.score }}</text>
						</view>
					</view>
				</view>
			</view>

			<!-- 店铺指标 -->
			<view class="section-pad">
				<text class="section-title">核心指标</text>
				<view class="store-metrics">
					<view v-for="(m, i) in storeMetrics" :key="i" class="sm-card">
						<text class="sm-label">{{ m.label }}</text>
						<text class="sm-value">{{ m.value }}</text>
						<text class="sm-change" :class="m.up ? 'up' : 'down'">
							{{ m.up ? '↑' : '↓' }} {{ m.change }}
						</text>
					</view>
				</view>
			</view>

			<!-- DSR 评分 -->
			<view class="section-pad">
				<text class="section-title">DSR 服务评分</text>
				<view class="dsr-list">
					<view v-for="(d, i) in dsrList" :key="i" class="dsr-item">
						<text class="dsr-label">{{ d.label }}</text>
						<view class="dsr-bar-bg">
							<view class="dsr-bar" :style="{ width: (d.score/5*100) + '%' }"></view>
						</view>
						<text class="dsr-score">{{ d.score }}</text>
						<text class="dsr-avg">行业 {{ d.avg }}</text>
					</view>
				</view>
			</view>

			<!-- 热销商品 -->
			<view class="section-pad">
				<text class="section-title">热销商品</text>
				<scroll-view class="goods-list-scroll" scroll-y>
					<view v-for="(g, i) in hotGoods" :key="i" class="goods-item">
						<view class="goods-info">
							<text class="goods-name">{{ g.name }}</text>
							<text class="goods-sku">{{ g.sku }}</text>
							<text class="goods-sub">销量 {{ g.sales }} · ¥{{ g.price }}</text>
						</view>
						<view class="goods-data">
							<text class="goods-gmv">¥{{ g.gmv }}</text>
							<text class="goods-rank" :class="i < 3 ? 'top3' : ''">TOP {{ i+1 }}</text>
						</view>
					</view>
				</scroll-view>
			</view>
		</view>

		<!-- ========== 广告数据 ========== -->
		<view v-if="topTab === 1">
			<!-- 广告总览 -->
			<view class="section-pad">
				<view class="ad-overview">
					<view v-for="(a, i) in adOverview" :key="i" class="ad-ov-item">
						<text class="ao-label">{{ a.label }}</text>
						<text class="ao-value" :style="{ color: a.color }">{{ a.value }}</text>
						<view class="ao-change" :class="a.up ? 'up' : 'down'">
							<text class="ao-change-text">{{ a.up ? '↑' : '↓' }} {{ a.change }}</text>
						</view>
					</view>
				</view>
			</view>

			<!-- 广告计划列表 -->
			<view class="section-pad">
				<view class="list-header">
					<text class="section-title" style="margin-bottom:0">广告计划</text>
					<view class="status-filter">
						<view
							v-for="(s, i) in statusFilters" :key="i"
							class="sf-btn"
							:class="{ active: statusFilter === i }"
							@tap="statusFilter = i"
						>
							<text class="sf-text">{{ s }}</text>
						</view>
					</view>
				</view>
				<view class="ad-plan-list">
					<view v-for="(plan, i) in filteredPlans" :key="i" class="ad-plan-item">
						<view class="plan-top">
							<view class="plan-name-row">
								<view class="plan-status-dot" :class="plan.status"></view>
								<text class="plan-name">{{ plan.name }}</text>
							</view>
							<view class="plan-badge" :class="plan.status">
								<text class="plan-badge-text">{{ plan.statusText }}</text>
							</view>
						</view>
						<view class="plan-metrics">
							<view class="pm-item">
								<text class="pm-label">花费</text>
								<text class="pm-value">¥{{ plan.cost }}</text>
							</view>
							<view class="pm-item">
								<text class="pm-label">点击</text>
								<text class="pm-value">{{ plan.clicks }}</text>
							</view>
							<view class="pm-item">
								<text class="pm-label">ROI</text>
								<text class="pm-value roi" :class="plan.roi >= 3 ? 'good' : 'warn'">{{ plan.roi }}</text>
							</view>
							<view class="pm-item">
								<text class="pm-label">转化率</text>
								<text class="pm-value">{{ plan.cvr }}%</text>
							</view>
						</view>
					</view>
				</view>
			</view>

			<!-- TOP关键词 -->
			<view class="section-pad">
				<text class="section-title">TOP 关键词</text>
				<view class="keyword-list">
					<view v-for="(kw, i) in keywords" :key="i" class="kw-item">
						<text class="kw-rank" :class="i < 3 ? 'hot' : ''">{{ i+1 }}</text>
						<text class="kw-word">{{ kw.word }}</text>
						<view class="kw-right">
							<text class="kw-clicks">{{ kw.clicks }}次</text>
							<text class="kw-roi" :class="kw.roi >= 3 ? 'good' : 'warn'">ROI {{ kw.roi }}</text>
						</view>
					</view>
				</view>
			</view>
		</view>

		<!-- ========== 成本分析 ========== -->
		<view v-if="topTab === 2">
			<!-- 时间范围选择 -->
			<view class="section-pad">
				<view class="time-range-bar">
					<view
						v-for="(range, i) in timeRanges" :key="i"
						class="tr-btn"
						:class="{ active: timeRange === i }"
						@tap="timeRange = i"
					>
						<text class="tr-text">{{ range }}</text>
					</view>
				</view>
			</view>

			<!-- KPI 卡片 -->
			<view class="section-pad">
				<view class="cost-kpi-grid">
					<view v-for="(kpi, i) in costKPIs" :key="i" class="cost-kpi-card">
						<text class="ckpi-label">{{ kpi.label }}</text>
						<text class="ckpi-value" :style="{ color: kpi.color }">{{ kpi.value }}</text>
						<view class="ckpi-change" :class="kpi.up ? 'up' : 'down'">
							<text class="ckpi-change-text">{{ kpi.change }}</text>
						</view>
					</view>
				</view>
			</view>

			<!-- 收支趋势 -->
			<view class="section-pad">
				<text class="section-title">收支趋势</text>
				<view class="trend-chart-container">
					<view class="trend-legend">
						<view class="trend-legend-item">
							<view class="trend-dot" style="background: #3b82f6;"></view>
							<text class="trend-legend-text">销售额</text>
						</view>
						<view class="trend-legend-item">
							<view class="trend-dot" style="background: #ef4444;"></view>
							<text class="trend-legend-text">总成本</text>
						</view>
						<view class="trend-legend-item">
							<view class="trend-dot" style="background: #10b981;"></view>
							<text class="trend-legend-text">利润</text>
						</view>
					</view>
					<view class="trend-bars">
						<view v-for="(item, i) in trendData" :key="i" class="trend-bar-group">
							<view class="trend-bar-cluster">
								<view class="trend-bar" :style="{ height: Math.max(4, (item.sales / getMaxValue() * 200)) + 'rpx', background: '#3b82f6' }"></view>
								<view class="trend-bar" :style="{ height: Math.max(4, (item.cost / getMaxValue() * 200)) + 'rpx', background: '#ef4444' }"></view>
								<view class="trend-bar" :style="{ height: Math.max(4, (item.profit / getMaxValue() * 200)) + 'rpx', background: '#10b981' }"></view>
							</view>
							<text class="trend-date">{{ item.date }}</text>
						</view>
					</view>
				</view>
			</view>

			<!-- 成本明细 -->
			<view class="section-pad">
				<text class="section-title">成本明细</text>
				<view class="cost-detail-list">
					<view v-for="(detail, i) in costDetails" :key="i" class="cost-detail-item">
						<view class="cdi-left">
							<text class="cdi-name">{{ detail.name }}</text>
							<view class="cdi-bar-bg">
								<view class="cdi-bar" :style="{ width: detail.percent + '%' }"></view>
							</view>
							<text class="cdi-percent">{{ detail.percent }}%</text>
						</view>
						<view class="cdi-right">
							<text class="cdi-amount">￥{{ detail.amount }}</text>
							<text class="cdi-trend" :class="detail.up ? 'up' : 'down'">{{ detail.trend }}</text>
						</view>
					</view>
				</view>
			</view>

			<!-- 效率指标 -->
			<view class="section-pad">
				<text class="section-title">广告效率指标</text>
				<view class="efficiency-grid">
					<view v-for="(metric, i) in efficiencyMetrics" :key="i" class="efficiency-card">
						<text class="eff-label">{{ metric.label }}</text>
						<text class="eff-value">{{ metric.value }}</text>
						<text class="eff-desc">{{ metric.desc }}</text>
					</view>
				</view>
			</view>
		</view>

		<view style="height: 130rpx;"></view>
		</scroll-view>
		<custom-tabbar :current-index="2" />
	</view>
</template>

<script>
export default {
	data() {
		return {
			topTabs: ['店铺数据', '广告管理', '成本分析'],
			topTab: 0,
			statusFilters: ['全部', '投放中', '暂停'],
			statusFilter: 0,
			healthItems: [
				{ label: '商品质量', score: 88, color: '#10b981' },
				{ label: '服务体验', score: 76, color: '#f59e0b' },
				{ label: '物流履约', score: 72, color: '#ef4444' },
				{ label: '营销能力', score: 91, color: '#6366f1' }
			],
			storeMetrics: [
				{ label: '访客UV', value: '12,847', change: '8.2%', up: true },
				{ label: '加购率', value: '18.3%', change: '2.1%', up: true },
				{ label: '支付率', value: '68.5%', change: '1.4%', up: false },
				{ label: '退款率', value: '2.3%', change: '0.2%', up: false }
			],
			dsrList: [
				{ label: '商品描述', score: 4.82, avg: 4.75 },
				{ label: '卖家服务', score: 4.79, avg: 4.80 },
				{ label: '物流服务', score: 4.61, avg: 4.73 }
			],
			hotGoods: [
				{ name: '夏季透气棉质短袖T恤', sku: 'SKU-TSHIRT-001', sales: 1248, price: 89, gmv: '111,072' },
				{ name: '高腰牛仔裤女宽松版型', sku: 'SKU-JEANS-002', sales: 986, price: 159, gmv: '156,774' },
				{ name: '运动休闲套装男士', sku: 'SKU-SPORT-003', sales: 834, price: 198, gmv: '165,132' },
				{ name: '防晒衫薄款冰丝外套', sku: 'SKU-SUN-004', sales: 712, price: 128, gmv: '91,136' },
				{ name: '韩版百搭连衣裙', sku: 'SKU-DRESS-005', sales: 658, price: 219, gmv: '144,102' },
				{ name: '冬季加厚羽绒服', sku: 'SKU-DOWN-006', sales: 542, price: 399, gmv: '216,258' },
				{ name: '商务休闲衬衫男', sku: 'SKU-SHIRT-007', sales: 486, price: 168, gmv: '81,648' },
				{ name: '纯棉卫衣男女同款', sku: 'SKU-HOODIE-008', sales: 428, price: 149, gmv: '63,772' }
			],
			adOverview: [
				{ label: '今日花费', value: '¥3,842', change: '12%', up: true, color: '#f1f5f9' },
				{ label: '综合ROI', value: '3.24', change: '0.18', up: true, color: '#10b981' },
				{ label: '点击量', value: '28,640', change: '5.3%', up: true, color: '#6366f1' },
				{ label: '点击率', value: '2.18%', change: '0.3%', up: false, color: '#f59e0b' }
			],
			adPlans: [
				{ name: '女装夏季主推款', status: 'active', statusText: '投放中', cost: '1,284', clicks: '9,832', roi: 3.8, cvr: 4.2 },
				{ name: '男装休闲系列', status: 'active', statusText: '投放中', cost: '956', clicks: '7,241', roi: 3.1, cvr: 3.8 },
				{ name: '618大促专场', status: 'paused', statusText: '已暂停', cost: '2,108', clicks: '15,320', roi: 2.6, cvr: 2.9 },
				{ name: '新品测款计划', status: 'active', statusText: '投放中', cost: '428', clicks: '3,198', roi: 4.2, cvr: 5.1 },
				{ name: '竞品关键词拦截', status: 'paused', statusText: '已暂停', cost: '312', clicks: '2,048', roi: 1.8, cvr: 1.6 }
			],
			keywords: [
				{ word: '夏季女装连衣裙', clicks: 4820, roi: 4.2 },
				{ word: '棉质短袖宽松', clicks: 3641, roi: 3.8 },
				{ word: '牛仔裤高腰显瘦', clicks: 3102, roi: 3.5 },
				{ word: '运动套装男', clicks: 2847, roi: 2.9 },
				{ word: '防晒衫女2025', clicks: 2314, roi: 3.1 },
				{ word: '大码女装T恤', clicks: 1982, roi: 2.4 },
				{ word: '网红同款穿搭', clicks: 1748, roi: 1.9 }
			],
			timeRanges: ['1日', '3日', '7日', '月度', '季度'],
			timeRange: 2,
			costDataByRange: {
				// 1日数据
				0: {
					costKPIs: [
						{ label: '销售总额', value: '￥18,500', change: '+5.2%', up: true, color: '#3b82f6' },
						{ label: '广告支出', value: '￥4,200', change: '-1.8%', up: false, color: '#f59e0b' },
						{ label: '总成本', value: '￥10,800', change: '+2.1%', up: true, color: '#ef4444' },
						{ label: '净利润', value: '￥3,500', change: '+8.4%', up: true, color: '#10b981' }
					],
					costDetails: [
						{ name: '商品成本', amount: '6,500', percent: 60.2, trend: '+2.3%', up: true },
						{ name: '物流成本', amount: '1,800', percent: 16.7, trend: '-0.5%', up: false },
						{ name: '平台费用', amount: '1,200', percent: 11.1, trend: '+0.3%', up: true },
						{ name: '包装成本', amount: '520', percent: 4.8, trend: '-0.2%', up: false },
						{ name: '退换货成本', amount: '480', percent: 4.4, trend: '+1.1%', up: true },
						{ name: '其他成本', amount: '300', percent: 2.8, trend: '+0.1%', up: true }
					],
					efficiencyMetrics: [
						{ label: 'CPC', value: '￥1.15', desc: '单次点击成本' },
						{ label: 'CPM', value: '￥14.20', desc: '千次展示成本' },
						{ label: 'ROI', value: '3.42', desc: '投资回报率' },
						{ label: '转化率', value: '4.8%', desc: '广告转化率' }
					],
					trendData: [
						{ date: '00:00', sales: 800, cost: 520, profit: 280 },
						{ date: '04:00', sales: 450, cost: 310, profit: 140 },
						{ date: '08:00', sales: 1200, cost: 780, profit: 420 },
						{ date: '12:00', sales: 2100, cost: 1350, profit: 750 },
						{ date: '16:00', sales: 2400, cost: 1520, profit: 880 },
						{ date: '20:00', sales: 2800, cost: 1780, profit: 1020 },
						{ date: '24:00', sales: 1900, cost: 1240, profit: 660 }
					]
				},
				// 3日数据
				1: {
					costKPIs: [
						{ label: '销售总额', value: '￥52,800', change: '+8.7%', up: true, color: '#3b82f6' },
						{ label: '广告支出', value: '￥11,500', change: '-2.5%', up: false, color: '#f59e0b' },
						{ label: '总成本', value: '￥30,200', change: '+3.8%', up: true, color: '#ef4444' },
						{ label: '净利润', value: '￥11,100', change: '+12.6%', up: true, color: '#10b981' }
					],
					costDetails: [
						{ name: '商品成本', amount: '18,600', percent: 61.6, trend: '+4.1%', up: true },
						{ name: '物流成本', amount: '4,900', percent: 16.2, trend: '-1.2%', up: false },
						{ name: '平台费用', amount: '3,300', percent: 10.9, trend: '+0.8%', up: true },
						{ name: '包装成本', amount: '1,500', percent: 5.0, trend: '-0.3%', up: false },
						{ name: '退换货成本', amount: '1,200', percent: 4.0, trend: '+2.1%', up: true },
						{ name: '其他成本', amount: '700', percent: 2.3, trend: '+0.4%', up: true }
					],
					efficiencyMetrics: [
						{ label: 'CPC', value: '￥1.18', desc: '单次点击成本' },
						{ label: 'CPM', value: '￥14.60', desc: '千次展示成本' },
						{ label: 'ROI', value: '3.38', desc: '投资回报率' },
						{ label: '转化率', value: '4.7%', desc: '广告转化率' }
					],
					trendData: [
						{ date: 'Day1', sales: 17200, cost: 11500, profit: 5700 },
						{ date: 'Day2', sales: 18600, cost: 12200, profit: 6400 },
						{ date: 'Day3', sales: 17000, cost: 11500, profit: 5500 }
					]
				},
				// 7日数据（默认）
				2: {
					costKPIs: [
						{ label: '销售总额', value: '￥128,000', change: '+12.5%', up: true, color: '#3b82f6' },
						{ label: '广告支出', value: '￥32,000', change: '-3.2%', up: false, color: '#f59e0b' },
						{ label: '总成本', value: '￥73,300', change: '+5.1%', up: true, color: '#ef4444' },
						{ label: '净利润', value: '￥22,700', change: '+18.3%', up: true, color: '#10b981' }
					],
					costDetails: [
						{ name: '商品成本', amount: '45,000', percent: 61.4, trend: '+5.2%', up: true },
						{ name: '物流成本', amount: '12,000', percent: 16.4, trend: '-2.1%', up: false },
						{ name: '平台费用', amount: '8,000', percent: 10.9, trend: '+1.8%', up: true },
						{ name: '包装成本', amount: '3,500', percent: 4.8, trend: '-0.5%', up: false },
						{ name: '退换货成本', amount: '2,800', percent: 3.8, trend: '+3.2%', up: true },
						{ name: '其他成本', amount: '2,000', percent: 2.7, trend: '+0.8%', up: true }
					],
					efficiencyMetrics: [
						{ label: 'CPC', value: '￥1.20', desc: '单次点击成本' },
						{ label: 'CPM', value: '￥15.00', desc: '千次展示成本' },
						{ label: 'ROI', value: '3.24', desc: '投资回报率' },
						{ label: '转化率', value: '4.5%', desc: '广告转化率' }
					],
					trendData: [
						{ date: 'Day1', sales: 18000, cost: 12000, profit: 6000 },
						{ date: 'Day2', sales: 16500, cost: 11200, profit: 5300 },
						{ date: 'Day3', sales: 19200, cost: 12800, profit: 6400 },
						{ date: 'Day4', sales: 17800, cost: 11900, profit: 5900 },
						{ date: 'Day5', sales: 20100, cost: 13200, profit: 6900 },
						{ date: 'Day6', sales: 18600, cost: 12400, profit: 6200 },
						{ date: 'Day7', sales: 17300, cost: 11800, profit: 5500 }
					]
				},
				// 月度数据
				3: {
					costKPIs: [
						{ label: '销售总额', value: '￥486,000', change: '+15.3%', up: true, color: '#3b82f6' },
						{ label: '广告支出', value: '￥125,000', change: '-5.8%', up: false, color: '#f59e0b' },
						{ label: '总成本', value: '￥298,500', change: '+6.2%', up: true, color: '#ef4444' },
						{ label: '净利润', value: '￥62,500', change: '+22.7%', up: true, color: '#10b981' }
					],
					costDetails: [
						{ name: '商品成本', amount: '182,000', percent: 61.0, trend: '+6.5%', up: true },
						{ name: '物流成本', amount: '48,000', percent: 16.1, trend: '-3.2%', up: false },
						{ name: '平台费用', amount: '32,000', percent: 10.7, trend: '+2.1%', up: true },
						{ name: '包装成本', amount: '14,500', percent: 4.9, trend: '-0.8%', up: false },
						{ name: '退换货成本', amount: '12,000', percent: 4.0, trend: '+4.5%', up: true },
						{ name: '其他成本', amount: '10,000', percent: 3.3, trend: '+1.2%', up: true }
					],
					efficiencyMetrics: [
						{ label: 'CPC', value: '￥1.25', desc: '单次点击成本' },
						{ label: 'CPM', value: '￥15.80', desc: '千次展示成本' },
						{ label: 'ROI', value: '3.18', desc: '投资回报率' },
						{ label: '转化率', value: '4.3%', desc: '广告转化率' }
					],
					trendData: [
						{ date: 'W1', sales: 108000, cost: 72000, profit: 36000 },
						{ date: 'W2', sales: 125000, cost: 78000, profit: 47000 },
						{ date: 'W3', sales: 132000, cost: 82000, profit: 50000 },
						{ date: 'W4', sales: 121000, cost: 66500, profit: 54500 }
					]
				},
				// 季度数据
				4: {
					costKPIs: [
						{ label: '销售总额', value: '￥1,520,000', change: '+18.6%', up: true, color: '#3b82f6' },
						{ label: '广告支出', value: '￥385,000', change: '-8.2%', up: false, color: '#f59e0b' },
						{ label: '总成本', value: '￥925,000', change: '+7.5%', up: true, color: '#ef4444' },
						{ label: '净利润', value: '￥210,000', change: '+28.4%', up: true, color: '#10b981' }
					],
					costDetails: [
						{ name: '商品成本', amount: '565,000', percent: 61.1, trend: '+7.8%', up: true },
						{ name: '物流成本', amount: '148,000', percent: 16.0, trend: '-4.2%', up: false },
						{ name: '平台费用', amount: '98,000', percent: 10.6, trend: '+2.5%', up: true },
						{ name: '包装成本', amount: '45,000', percent: 4.9, trend: '-1.2%', up: false },
						{ name: '退换货成本', amount: '38,000', percent: 4.1, trend: '+5.8%', up: true },
						{ name: '其他成本', amount: '31,000', percent: 3.3, trend: '+1.5%', up: true }
					],
					efficiencyMetrics: [
						{ label: 'CPC', value: '￥1.32', desc: '单次点击成本' },
						{ label: 'CPM', value: '￥16.50', desc: '千次展示成本' },
						{ label: 'ROI', value: '3.05', desc: '投资回报率' },
						{ label: '转化率', value: '4.1%', desc: '广告转化率' }
					],
					trendData: [
						{ date: 'M1', sales: 486000, cost: 312000, profit: 174000 },
						{ date: 'M2', sales: 528000, cost: 325000, profit: 203000 },
						{ date: 'M3', sales: 506000, cost: 288000, profit: 218000 }
					]
				}
			}
		}
	},
	computed: {
		filteredPlans() {
			if (this.statusFilter === 0) return this.adPlans;
			if (this.statusFilter === 1) return this.adPlans.filter(p => p.status === 'active');
			return this.adPlans.filter(p => p.status === 'paused');
		},
		// 当前时间范围的成本数据
		currentCostData() {
			return this.costDataByRange[this.timeRange] || this.costDataByRange[2];
		},
		costKPIs() {
			return this.currentCostData.costKPIs;
		},
		costDetails() {
			return this.currentCostData.costDetails;
		},
		efficiencyMetrics() {
			return this.currentCostData.efficiencyMetrics;
		},
		trendData() {
			return this.currentCostData.trendData;
		}
	},
	methods: {
		// 获取趋势数据中的最大值，用于动态计算柱状图高度
		getMaxValue() {
			let maxVal = 0;
			this.trendData.forEach(item => {
				maxVal = Math.max(maxVal, item.sales, item.cost, item.profit);
			});
			return maxVal || 1;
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

.top-tab-bar {
	display: flex;
	background: #161b27;
	border-bottom: 1rpx solid rgba(255,255,255,0.07);
	padding: 0 32rpx;
}

.top-tab {
	flex: 1;
	padding: 28rpx 0;
	display: flex;
	justify-content: center;
	border-bottom: 4rpx solid transparent;
}

.top-tab.active {
	border-bottom-color: #6366f1;
}

.top-tab-text {
	font-size: 30rpx;
	color: #475569;
	font-weight: 500;
}

.top-tab.active .top-tab-text {
	color: #6366f1;
	font-weight: 700;
}

.section-pad {
	padding: 32rpx 28rpx 0;
}

.section-title {
	font-size: 30rpx;
	font-weight: 600;
	color: #f1f5f9;
	display: block;
	margin-bottom: 24rpx;
}

/* 健康评分 */
.health-card {
	background: #161b27;
	border-radius: 24rpx;
	padding: 32rpx;
	display: flex;
	gap: 32rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.health-left {
	display: flex;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	width: 160rpx;
}

.health-score-label {
	font-size: 20rpx;
	color: #475569;
	text-align: center;
	margin-bottom: 8rpx;
}

.health-score {
	font-size: 72rpx;
	font-weight: 800;
	color: #10b981;
}

.health-badge {
	background: rgba(16,185,129,0.15);
	border-radius: 10rpx;
	padding: 4rpx 16rpx;
	margin-top: 4rpx;
}

.health-badge-text {
	font-size: 22rpx;
	color: #10b981;
}

.health-right {
	flex: 1;
	display: flex;
	flex-direction: column;
	gap: 18rpx;
	justify-content: center;
}

.health-item {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.hi-label {
	font-size: 22rpx;
	color: #94a3b8;
	width: 100rpx;
}

.hi-bar-bg {
	flex: 1;
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.hi-bar {
	height: 100%;
	border-radius: 4rpx;
}

.hi-score {
	font-size: 22rpx;
	font-weight: 700;
	width: 40rpx;
	text-align: right;
}

/* 店铺指标 */
.store-metrics {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 20rpx;
}

.sm-card {
	background: #161b27;
	border-radius: 20rpx;
	padding: 28rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.sm-label {
	font-size: 22rpx;
	color: #94a3b8;
	display: block;
	margin-bottom: 12rpx;
}

.sm-value {
	font-size: 36rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 6rpx;
}

.sm-change {
	font-size: 22rpx;
}

.sm-change.up { color: #10b981; }
.sm-change.down { color: #ef4444; }

/* DSR */
.dsr-list {
	background: #161b27;
	border-radius: 20rpx;
	padding: 8rpx 28rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.dsr-item {
	display: flex;
	align-items: center;
	padding: 22rpx 0;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
	gap: 16rpx;
}

.dsr-item:last-child { border-bottom: none; }

.dsr-label {
	font-size: 26rpx;
	color: #94a3b8;
	width: 140rpx;
}

.dsr-bar-bg {
	flex: 1;
	height: 10rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 5rpx;
	overflow: hidden;
}

.dsr-bar {
	height: 100%;
	background: #6366f1;
	border-radius: 5rpx;
}

.dsr-score {
	font-size: 28rpx;
	font-weight: 700;
	color: #f1f5f9;
	width: 64rpx;
	text-align: right;
}

.dsr-avg {
	font-size: 20rpx;
	color: #475569;
	width: 90rpx;
}

/* 热销商品（固定高度+内部滚动） */
.goods-list-scroll {
	height: 520rpx;
	overflow-y: auto;
	background: #161b27;
	border-radius: 20rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.goods-item {
	display: flex;
	align-items: center;
	padding: 24rpx 28rpx;
	gap: 20rpx;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
}

.goods-item:last-child { border-bottom: none; }

.goods-info {
	flex: 1;
}

.goods-name {
	font-size: 26rpx;
	color: #e2e8f0;
	display: block;
	margin-bottom: 6rpx;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.goods-sku {
	font-size: 20rpx;
	color: #64748b;
	display: block;
	margin-bottom: 6rpx;
	font-family: monospace;
}

.goods-sub {
	font-size: 22rpx;
	color: #475569;
	display: block;
}

.goods-data {
	display: flex;
	flex-direction: column;
	align-items: flex-end;
	gap: 8rpx;
}

.goods-gmv {
	font-size: 28rpx;
	font-weight: 700;
	color: #10b981;
}

.goods-rank {
	font-size: 18rpx;
	font-weight: 600;
	color: #64748b;
}

.goods-rank.top3 { color: #f59e0b; }

/* 广告总览 */
.ad-overview {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 20rpx;
}

.ad-ov-item {
	background: #161b27;
	border-radius: 20rpx;
	padding: 28rpx 24rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.ao-label {
	font-size: 22rpx;
	color: #94a3b8;
	display: block;
	margin-bottom: 10rpx;
}

.ao-value {
	font-size: 40rpx;
	font-weight: 700;
	display: block;
	margin-bottom: 8rpx;
}

.ao-change {
	display: inline-flex;
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
}

.ao-change.up { background: rgba(16,185,129,0.12); }
.ao-change.down { background: rgba(239,68,68,0.12); }

.ao-change-text {
	font-size: 20rpx;
}

.ao-change.up .ao-change-text { color: #10b981; }
.ao-change.down .ao-change-text { color: #ef4444; }

/* 广告计划 */
.list-header {
	display: flex;
	justify-content: space-between;
	align-items: center;
	margin-bottom: 24rpx;
}

.status-filter {
	display: flex;
	gap: 8rpx;
}

.sf-btn {
	padding: 8rpx 20rpx;
	border-radius: 10rpx;
	background: #1e2535;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.sf-btn.active {
	background: rgba(99,102,241,0.15);
	border-color: rgba(99,102,241,0.4);
}

.sf-text {
	font-size: 22rpx;
	color: #94a3b8;
}

.sf-btn.active .sf-text { color: #818cf8; }

.ad-plan-list {
	display: flex;
	flex-direction: column;
	gap: 16rpx;
}

.ad-plan-item {
	background: #161b27;
	border-radius: 20rpx;
	padding: 28rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.plan-top {
	display: flex;
	justify-content: space-between;
	align-items: center;
	margin-bottom: 20rpx;
}

.plan-name-row {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.plan-status-dot {
	width: 14rpx;
	height: 14rpx;
	border-radius: 50%;
}

.plan-status-dot.active { background: #10b981; }
.plan-status-dot.paused { background: #475569; }

.plan-name {
	font-size: 28rpx;
	color: #e2e8f0;
	font-weight: 500;
}

.plan-badge {
	padding: 6rpx 16rpx;
	border-radius: 10rpx;
}

.plan-badge.active {
	background: rgba(16,185,129,0.12);
}

.plan-badge.paused {
	background: rgba(71,85,105,0.3);
}

.plan-badge-text {
	font-size: 22rpx;
}

.plan-badge.active .plan-badge-text { color: #10b981; }
.plan-badge.paused .plan-badge-text { color: #64748b; }

.plan-metrics {
	display: grid;
	grid-template-columns: 1fr 1fr 1fr 1fr;
	gap: 12rpx;
}

.pm-item {
	display: flex;
	flex-direction: column;
	gap: 6rpx;
}

.pm-label {
	font-size: 20rpx;
	color: #475569;
}

.pm-value {
	font-size: 26rpx;
	font-weight: 600;
	color: #f1f5f9;
}

.pm-value.roi.good { color: #10b981; }
.pm-value.roi.warn { color: #f59e0b; }

/* 关键词 */
.keyword-list {
	background: #161b27;
	border-radius: 20rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
	overflow: hidden;
}

.kw-item {
	display: flex;
	align-items: center;
	padding: 22rpx 28rpx;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
	gap: 20rpx;
}

.kw-item:last-child { border-bottom: none; }

.kw-rank {
	font-size: 26rpx;
	font-weight: 700;
	color: #475569;
	width: 30rpx;
}

.kw-rank.hot { color: #f59e0b; }

.kw-word {
	flex: 1;
	font-size: 26rpx;
	color: #e2e8f0;
}

.kw-right {
	display: flex;
	flex-direction: column;
	align-items: flex-end;
	gap: 4rpx;
}

.kw-clicks {
	font-size: 22rpx;
	color: #94a3b8;
}

.kw-roi {
	font-size: 24rpx;
	font-weight: 600;
}

.kw-roi.good { color: #10b981; }
.kw-roi.warn { color: #f59e0b; }

/* 成本分析 - 时间范围选择 */
.time-range-bar {
	display: flex;
	gap: 12rpx;
	flex-wrap: wrap;
}

.tr-btn {
	padding: 12rpx 28rpx;
	border-radius: 12rpx;
	background: #161b27;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.tr-btn.active {
	background: rgba(99,102,241,0.2);
	border-color: rgba(99,102,241,0.5);
}

.tr-text {
	font-size: 24rpx;
	color: #94a3b8;
}

.tr-btn.active .tr-text {
	color: #818cf8;
	font-weight: 600;
}

/* 成本 KPI */
.cost-kpi-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 16rpx;
}

.cost-kpi-card {
	background: #161b27;
	border-radius: 20rpx;
	padding: 28rpx 24rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.ckpi-label {
	font-size: 22rpx;
	color: #94a3b8;
	display: block;
	margin-bottom: 12rpx;
}

.ckpi-value {
	font-size: 36rpx;
	font-weight: 700;
	display: block;
	margin-bottom: 8rpx;
}

.ckpi-change {
	display: inline-flex;
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
}

.ckpi-change.up { background: rgba(16,185,129,0.12); }
.ckpi-change.down { background: rgba(239,68,68,0.12); }

.ckpi-change-text {
	font-size: 20rpx;
}

.ckpi-change.up .ckpi-change-text { color: #10b981; }
.ckpi-change.down .ckpi-change-text { color: #ef4444; }

/* 收支趋势图 */
.trend-chart-container {
	background: #161b27;
	border-radius: 20rpx;
	padding: 24rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.trend-legend {
	display: flex;
	justify-content: center;
	gap: 32rpx;
	margin-bottom: 24rpx;
}

.trend-legend-item {
	display: flex;
	align-items: center;
	gap: 8rpx;
}

.trend-dot {
	width: 16rpx;
	height: 16rpx;
	border-radius: 50%;
}

.trend-legend-text {
	font-size: 22rpx;
	color: #94a3b8;
}

.trend-bars {
	display: flex;
	justify-content: space-around;
	align-items: flex-end;
	height: 240rpx;
	gap: 8rpx;
}

.trend-bar-group {
	flex: 1;
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8rpx;
}

.trend-bar-cluster {
	display: flex;
	gap: 4rpx;
	align-items: flex-end;
	height: 200rpx;
}

.trend-bar {
	width: 12rpx;
	border-radius: 4rpx;
	min-height: 4rpx;
}

.trend-date {
	font-size: 18rpx;
	color: #475569;
}

/* 成本明细 */
.cost-detail-list {
	background: #161b27;
	border-radius: 20rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
	overflow: hidden;
}

.cost-detail-item {
	padding: 24rpx 28rpx;
	border-bottom: 1rpx solid rgba(255,255,255,0.05);
}

.cost-detail-item:last-child { border-bottom: none; }

.cdi-left {
	display: flex;
	align-items: center;
	gap: 16rpx;
	margin-bottom: 12rpx;
}

.cdi-name {
	font-size: 26rpx;
	color: #e2e8f0;
	width: 160rpx;
}

.cdi-bar-bg {
	flex: 1;
	height: 8rpx;
	background: rgba(255,255,255,0.07);
	border-radius: 4rpx;
	overflow: hidden;
}

.cdi-bar {
	height: 100%;
	background: #6366f1;
	border-radius: 4rpx;
}

.cdi-percent {
	font-size: 22rpx;
	color: #94a3b8;
	width: 80rpx;
	text-align: right;
}

.cdi-right {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding-left: 176rpx;
}

.cdi-amount {
	font-size: 28rpx;
	font-weight: 600;
	color: #f1f5f9;
}

.cdi-trend {
	font-size: 22rpx;
}

.cdi-trend.up { color: #ef4444; }
.cdi-trend.down { color: #10b981; }

/* 效率指标 */
.efficiency-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 16rpx;
}

.efficiency-card {
	background: #161b27;
	border-radius: 20rpx;
	padding: 28rpx 24rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.eff-label {
	font-size: 20rpx;
	color: #64748b;
	display: block;
	margin-bottom: 8rpx;
}

.eff-value {
	font-size: 32rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 6rpx;
}

.eff-desc {
	font-size: 18rpx;
	color: #475569;
	display: block;
}
</style>
