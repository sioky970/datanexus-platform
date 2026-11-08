<template>
	<view class="page-wrap">
		<scroll-view class="page-scroll" scroll-y>
			<!-- 1. 数据入库状态 -->
			<view class="section">
				<view class="card sync-card">
					<view class="card-header" @tap="syncExpanded = !syncExpanded">
						<view class="header-left">
							<text class="card-title">数据入库状态</text>
							<text class="card-subtitle">上传确认 · Data Ingestion Status</text>
						</view>
						<view class="header-right">
							<text v-if="!syncExpanded" class="sync-status-text" :class="syncStateClass">{{ syncStatusText }}</text>
							<text class="expand-icon" :class="{ expanded: syncExpanded }">▼</text>
						</view>
					</view>
					
					<view v-if="syncExpanded" class="sync-detail">
						<view class="progress-section">
							<view class="progress-header">
								<text class="progress-label">入库完成度</text>
								<text class="progress-value">{{ syncSuccess }}/{{ syncTasks.length }} 项</text>
							</view>
							<view class="progress-bar-bg">
								<view class="progress-bar-fill" :style="{ width: syncPercent + '%' }"></view>
							</view>
						</view>
						
						<view class="task-list">
							<view v-for="(task, i) in syncTasks" :key="i" class="task-item">
								<text class="task-dot" :class="'status-' + task.state"></text>
								<view class="task-info">
									<text class="task-name">{{ task.name }}</text>
									<text v-if="task.detail" class="task-detail">{{ task.detail }}</text>
								</view>
								<text class="task-status" :class="'status-' + task.state">{{ task.stateText }}</text>
							</view>
						</view>
					</view>
				</view>
			</view>

			<!-- 2. KPI 卡片 -->
			<view class="section">
				<view class="kpi-grid">
					<view v-for="(card, i) in kpiCards" :key="i" class="kpi-card" :class="{ 'kpi-gradient': card.gradient }">
						<view class="kpi-header">
							<text class="kpi-label">{{ card.label }}</text>
							<text class="kpi-label-en">{{ card.labelEn }}</text>
							<view class="kpi-change" :class="card.positive ? 'change-up' : 'change-down'">
								{{ card.change }}
							</view>
						</view>
						<text class="kpi-value" :class="{ 'kpi-value-light': card.gradient }">{{ card.value }}</text>
						<text class="kpi-sub" :class="{ 'kpi-sub-light': card.gradient }">{{ card.sub }}</text>
					</view>
				</view>
			</view>

			<!-- 3. 评分趋势 -->
			<view class="section">
				<view class="card">
					<view class="card-header">
						<view>
							<text class="card-title">店铺总体评分趋势</text>
							<text class="card-subtitle">近8天评分变化 · Store Rating Trend</text>
						</view>
					</view>
					<view class="chart-area">
						<svg class="line-chart" viewBox="0 0 400 200" preserveAspectRatio="none">
							<!-- 网格线 -->
							<line v-for="n in 5" :key="'g'+n" :x1="0" :y1="(n-1)*50" x2="400" :y2="(n-1)*50" stroke="rgba(255,255,255,0.05)" stroke-width="1"/>
							
							<!-- 服务评分线 -->
							<polyline :points="ratingData.service.map((v,i) => (i/7*380+10)+','+(200-(v-3.5)/1.5*180-10)).join(' ')" fill="none" stroke="#4f46e5" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>
							<circle v-for="(v,i) in ratingData.service" :key="'s'+i" :cx="i/7*380+10" :cy="200-(v-3.5)/1.5*180-10" r="4" fill="#4f46e5" stroke="#0f1117" stroke-width="2"/>
							
							<!-- 商品评分线 -->
							<polyline :points="ratingData.product.map((v,i) => (i/7*380+10)+','+(200-(v-3.5)/1.5*180-10)).join(' ')" fill="none" stroke="#10b981" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>
							<circle v-for="(v,i) in ratingData.product" :key="'p'+i" :cx="i/7*380+10" :cy="200-(v-3.5)/1.5*180-10" r="4" fill="#10b981" stroke="#0f1117" stroke-width="2"/>
							
							<!-- 综合评分线 -->
							<polyline :points="ratingData.overall.map((v,i) => (i/7*380+10)+','+(200-(v-3.5)/1.5*180-10)).join(' ')" fill="none" stroke="#f59e0b" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>
							<circle v-for="(v,i) in ratingData.overall" :key="'o'+i" :cx="i/7*380+10" :cy="200-(v-3.5)/1.5*180-10" r="4" fill="#f59e0b" stroke="#0f1117" stroke-width="2"/>
						</svg>
						<view class="chart-legend">
							<view class="legend-item"><view class="legend-dot dot-service"></view><text>服务评分</text></view>
							<view class="legend-item"><view class="legend-dot dot-product"></view><text>商品评分</text></view>
							<view class="legend-item"><view class="legend-dot dot-overall"></view><text>综合评分</text></view>
						</view>
					</view>
				</view>
			</view>

			<!-- 4. 商品销售占比 -->
			<view class="section">
				<view class="card">
					<view class="card-header">
						<view>
							<text class="card-title">商品销售占比</text>
							<text class="card-subtitle">本月各SKU销售额分布 · Product Sales Share</text>
						</view>
					</view>
					<scroll-view class="product-list-scroll" scroll-y>
						<view v-for="(item, i) in productSalesWithPct" :key="i" class="product-item">
							<view class="product-info">
								<view class="color-dot" :style="{ background: item.color }"></view>
								<view class="product-texts">
									<text class="product-name">{{ item.name }}</text>
									<text class="product-name-en">{{ item.nameEn }}</text>
								</view>
							</view>
							<view class="product-data">
								<text class="product-pct">{{ item.pct }}%</text>
								<text class="product-value">¥{{ item.valueK }}k</text>
							</view>
						</view>
					</scroll-view>
				</view>
			</view>

			<!-- 5. 广告费用支出 -->
			<view class="section">
				<view class="card">
					<view class="card-header">
						<view>
							<text class="card-title">广告费用支出</text>
							<text class="card-subtitle">各渠道月度花费趋势 · Ad Spend Overview</text>
						</view>
					</view>

					<!-- 本月金额摘要 -->
					<view class="ad-summary">
						<view class="ad-summary-left">
							<text class="ad-total-label">{{ adSummary.month }}总花费</text>
							<text class="ad-total-value">¥{{ adSummary.total }}<text class="ad-total-unit">万</text></text>
							<view class="ad-change" :class="adSummary.up ? 'change-up' : 'change-down'">
								{{ adSummary.up ? '↑' : '↓' }} {{ Math.abs(adSummary.change) }}% 环比
							</view>
						</view>
						<view class="ad-summary-right">
							<view class="ad-channel">
								<view class="ad-channel-dot dot-ztc"></view>
								<text class="ad-channel-name">直通车</text>
								<text class="ad-channel-val">¥{{ adSummary.ztc }}万</text>
							</view>
							<view class="ad-channel">
								<view class="ad-channel-dot dot-display"></view>
								<text class="ad-channel-name">展示广告</text>
								<text class="ad-channel-val">¥{{ adSummary.display }}万</text>
							</view>
							<view class="ad-channel">
								<view class="ad-channel-dot dot-shop"></view>
								<text class="ad-channel-name">店铺推广</text>
								<text class="ad-channel-val">¥{{ adSummary.shop }}万</text>
							</view>
						</view>
					</view>

					<!-- 柱状图 -->
					<view class="ad-chart">
						<view v-for="(bar, i) in adChartBars" :key="i" class="ad-month">
							<view class="ad-bars">
								<view class="ad-bar" :style="{ height: bar.ztcH + 'rpx', background: '#4f46e5' }"></view>
								<view class="ad-bar" :style="{ height: bar.displayH + 'rpx', background: '#10b981' }"></view>
								<view class="ad-bar" :style="{ height: bar.shopH + 'rpx', background: '#f59e0b' }"></view>
							</view>
							<text class="ad-label">{{ adData.months[i] }}</text>
						</view>
					</view>
					<view class="ad-legend">
						<view class="legend-item"><view class="legend-dot dot-ztc"></view><text>直通车</text></view>
						<view class="legend-item"><view class="legend-dot dot-display"></view><text>展示广告</text></view>
						<view class="legend-item"><view class="legend-dot dot-shop"></view><text>店铺推广</text></view>
					</view>
				</view>
			</view>

			<!-- 6. SKU投流预算 -->
			<view class="section">
				<view class="card">
					<view class="card-header">
						<view>
							<text class="card-title">SKU投流预算</text>
							<text class="card-subtitle">各SKU日预算消耗进度 · Ad Budget Progress</text>
						</view>
					</view>
					<view class="budget-list-scroll">
						<view v-for="(item, i) in skuBudgets" :key="i" class="budget-item">
							<view class="budget-info">
								<view class="budget-left">
									<text class="budget-sku">{{ item.sku }}</text>
									<text class="budget-sku-en">{{ item.skuEn }}</text>
								</view>
								<view class="budget-amount">
									<text class="budget-spent" :class="item.spent > item.daily ? 'over-budget' : 'normal-budget'">¥{{ item.spent.toLocaleString() }}</text>
									<text class="budget-daily"> / ¥{{ item.daily.toLocaleString() }}</text>
								</view>
							</view>
							<view class="budget-bar-bg">
								<view class="budget-bar-fill" :class="getBudgetBarClass(item)" :style="{ width: item.pct + '%' }"></view>
							</view>
						</view>
					</view>
				</view>
			</view>

			<!-- 5. 店铺健康评分 -->
			<view class="section">
				<view class="card">
					<view class="card-header">
						<view>
							<text class="card-title">店铺健康评分</text>
							<text class="card-subtitle">AI 综合评估 · Shop Health Score</text>
						</view>
						<view class="health-controls">
							<view class="period-btns">
								<view v-for="(btn, i) in periodBtns" :key="i" class="period-btn" :class="{ active: healthPeriod === btn.key }" @tap="healthPeriod = btn.key">
									{{ btn.label }}
								</view>
							</view>
							<view class="health-score-badge" :class="scoreLevelClass">
								<text class="score-num">{{ healthScore }}</text>
								<text class="score-label">{{ scoreLevelText }}</text>
							</view>
						</view>
					</view>
					<view class="health-dimensions-grid">
						<!-- 左列 -->
						<view class="health-col">
							<view v-for="(dim, i) in healthDimsLeft" :key="i" class="dim-item">
								<view class="dim-header">
									<text class="dim-name">{{ dim.subject }}</text>
									<view class="dim-score-row">
										<text class="dim-score">{{ dim.score }}</text>
										<text class="dim-delta" :class="dim.delta > 0 ? 'delta-up' : dim.delta < 0 ? 'delta-down' : ''">
											{{ dim.delta > 0 ? '+' : ''}}{{ dim.delta }}
										</text>
									</view>
								</view>
								<view class="dim-bar-bg">
									<view class="dim-bar-fill" :class="getDimBarClass(dim.score)" :style="{ width: dim.score + '%' }"></view>
								</view>
							</view>
						</view>
						<!-- 右列 -->
						<view class="health-col">
							<view v-for="(dim, i) in healthDimsRight" :key="i" class="dim-item">
								<view class="dim-header">
									<text class="dim-name">{{ dim.subject }}</text>
									<view class="dim-score-row">
										<text class="dim-score">{{ dim.score }}</text>
										<text class="dim-delta" :class="dim.delta > 0 ? 'delta-up' : dim.delta < 0 ? 'delta-down' : ''">
											{{ dim.delta > 0 ? '+' : ''}}{{ dim.delta }}
										</text>
									</view>
								</view>
								<view class="dim-bar-bg">
									<view class="dim-bar-fill" :class="getDimBarClass(dim.score)" :style="{ width: dim.score + '%' }"></view>
								</view>
							</view>
						</view>
					</view>
				</view>
			</view>

			<!-- 6. AI 智能分析 -->
			<view class="section">
				<view class="card ai-panel">
					<view class="card-header">
						<view>
							<text class="card-title">AI 智能分析</text>
							<text class="card-subtitle">数据驱动洞察 · AI-Powered Insights</text>
						</view>
						<view v-if="unreadCount > 0" class="unread-badge">
							{{ unreadCount }} 条未读
						</view>
					</view>
					
					<view class="ai-filter">
						<view v-for="(btn, i) in aiFilters" :key="i" class="filter-btn" :class="{ active: aiFilter === btn.key }" @tap="aiFilter = btn.key">
							{{ btn.label }}
						</view>
					</view>

					<view class="insights-list">
						<view v-for="item in filteredInsights" :key="item.id" class="insight-card" :class="'level-' + item.level">
							<view class="insight-header" @tap="toggleInsight(item.id)">
								<view class="insight-main">
									<view class="insight-tags">
										<text class="insight-level-tag" :class="'tag-' + item.level">{{ item.levelLabel }}</text>
										<text class="insight-module">{{ item.module }}</text>
									</view>
									<text class="insight-title">{{ item.title }}</text>
									<text class="insight-summary">{{ item.summary }}</text>
								</view>
								<view class="insight-side">
									<text class="insight-time">{{ item.time }}</text>
									<text class="expand-icon" :class="{ expanded: expandedId === item.id }">▼</text>
								</view>
							</view>
							
							<view v-if="expandedId === item.id" class="insight-detail">
								<view class="detail-block detail-info">
									<text class="detail-label">数据详情</text>
									<text class="detail-text">{{ item.detail }}</text>
								</view>
								<view class="detail-block detail-suggestion">
									<text class="detail-label">AI 建议</text>
									<text class="detail-text">{{ item.suggestion }}</text>
								</view>
							</view>
						</view>
					</view>
				</view>
			</view>

			<view style="height: 120rpx;"></view>
		</scroll-view>
		<custom-tabbar :current-index="1" />
	</view>
</template>

<script>
export default {
	data() {
		return {
			// 数据上传与入库
			syncExpanded: false,
			syncTasks: [
				{ name: '订单数据文件', detail: '已确认 1,284 条订单', state: 'success', stateText: '已入库' },
				{ name: '广告投放报表', detail: '6 个计划', state: 'success', stateText: '已入库' },
				{ name: '商品评分截图', detail: '等待用户确认', state: 'syncing', stateText: '待确认' },
				{ name: '搜索流量数据', detail: '30天历史', state: 'success', stateText: '已入库' },
				{ name: '营销活动资料', detail: '文件格式需复核', state: 'error', stateText: '异常' },
				{ name: 'AI 分析资料', detail: '等待入库完成', state: 'pending', stateText: '等待中' }
			],
			
			// KPI
			kpiCards: [
				{ label: '今日销售额', labelEn: 'Today Sales', value: '¥38,642', change: '+18.3%', positive: true, sub: '与昨日对比', gradient: true },
				{ label: '今日订单量', labelEn: 'Today Orders', value: '1,284', change: '+9.6%', positive: true, sub: '含待发订单', gradient: true },
				{ label: '广告 ROI', labelEn: 'Ad ROI', value: '3.82x', change: '+0.24', positive: true, sub: '投入产出比' },
				{ label: '店铺评分', labelEn: 'Store Rating', value: '4.87', change: '+0.02', positive: true, sub: '本月综合评分' },
				{ label: 'AI 分析', labelEn: 'AI Analysis', value: '5 条', change: '待处理', positive: false, sub: '3个优化建议待查看' }
			],
			
			// 评分趋势
			ratingData: {
				days: ['10/28', '10/29', '10/30', '10/31', '11/1', '11/2', '11/3', '11/4'],
				service: [4.3, 4.1, 4.5, 4.2, 4.6, 4.3, 4.4, 4.2],
				product: [4.6, 4.5, 4.7, 4.4, 4.6, 4.5, 4.7, 4.6],
				overall: [4.4, 4.3, 4.6, 4.3, 4.5, 4.4, 4.5, 4.4]
			},
			
			// 商品销售
			productSales: [
				{ name: '无线耳机 Pro', nameEn: 'Wireless Earbuds Pro', value: 38400, color: '#4f46e5' },
				{ name: '智能手表 S2', nameEn: 'Smart Watch S2', value: 29600, color: '#10b981' },
				{ name: '蓝牙音箱', nameEn: 'Bluetooth Speaker', value: 18900, color: '#f59e0b' },
				{ name: '加湿器全效版', nameEn: 'Humidifier Max', value: 14200, color: '#ef4444' },
				{ name: '手持吸尘器', nameEn: 'Handheld Vacuum', value: 9800, color: '#3b82f6' }
			],
			
			// 广告费用（单位：元）
			adData: {
				months: ['9月', '10月', '11月', '12月', '1月', '2月', '3月', '4月'],
				ztc:     [8200,  9500, 12800, 18400, 11200,  9800, 14600, 16200],
				display: [3400,  4100,  5600,  7200,  4800,  3900,  6200,  6900],
				shop:    [1200,  1800,  2400,  3600,  2100,  1500,  2800,  3200]
			},
			
			// SKU预算
			skuBudgets: [
				{ sku: '无线耳机 Pro', skuEn: 'Wireless Earbuds Pro', spent: 8640, daily: 10000, pct: 86.4 },
				{ sku: '智能手表 S2', skuEn: 'Smart Watch S2', spent: 6200, daily: 7000, pct: 88.6 },
				{ sku: '蓝牙音箱', skuEn: 'Bluetooth Speaker', spent: 4980, daily: 5000, pct: 99.6 },
				{ sku: '加湿器全效版', skuEn: 'Humidifier Max', spent: 2100, daily: 3000, pct: 70.0 },
				{ sku: '手持吸尘器', skuEn: 'Handheld Vacuum', spent: 3800, daily: 3500, pct: 108.6 },
				{ sku: '充电宝 20000mAh', skuEn: 'Power Bank 20K', spent: 1500, daily: 2000, pct: 75.0 },
				{ sku: '机械键盘 RGB', skuEn: 'Mech Keyboard RGB', spent: 2800, daily: 2500, pct: 112.0 },
				{ sku: '游戏鼠标 无线', skuEn: 'Gaming Mouse Wireless', spent: 1900, daily: 2200, pct: 86.4 }
			],
			
			// 健康评分
			healthPeriod: '1d',
			periodBtns: [
				{ key: '1d', label: '前日对比' },
				{ key: '7d', label: '7日对比' },
				{ key: '15d', label: '15日对比' }
			],
			healthData: {
				'1d': [
					{ subject: '商品质量', score: 88, prev: 85 },
					{ subject: '服务体验', score: 92, prev: 90 },
					{ subject: '物流时效', score: 76, prev: 80 },
					{ subject: '营销效果', score: 81, prev: 74 },
					{ subject: '内容运营', score: 68, prev: 65 },
					{ subject: '价格竞争', score: 73, prev: 75 }
				],
				'7d': [
					{ subject: '商品质量', score: 88, prev: 82 },
					{ subject: '服务体验', score: 92, prev: 87 },
					{ subject: '物流时效', score: 76, prev: 83 },
					{ subject: '营销效果', score: 81, prev: 69 },
					{ subject: '内容运营', score: 68, prev: 61 },
					{ subject: '价格竞争', score: 73, prev: 78 }
				],
				'15d': [
					{ subject: '商品质量', score: 88, prev: 79 },
					{ subject: '服务体验', score: 92, prev: 84 },
					{ subject: '物流时效', score: 76, prev: 88 },
					{ subject: '营销效果', score: 81, prev: 64 },
					{ subject: '内容运营', score: 68, prev: 58 },
					{ subject: '价格竞争', score: 73, prev: 80 }
				]
			},
			
			// AI分析
			aiFilter: 'all',
			expandedId: null,
			aiInsights: [
				{ id: 1, level: 'critical', levelLabel: '紧急', title: '物流时效下滑,差评风险升高', summary: '近3天平均发货时效延长至52小时,超出行业均值36%', detail: '检测到近3天订单平均发货周期为52h,高于平台要求24h标准,京东物流评分从4.8降至4.2。', suggestion: '建议立即排查仓储备货量,针对热销SKU提前补货。', module: '物流分析', time: '5分钟前', read: false },
				{ id: 2, level: 'opportunity', levelLabel: '机会', title: '搜索词"蓝牙耳机降噪"流量上涨', summary: '该词近7天搜索量环比增长68%', detail: '"蓝牙耳机降噪"本周搜索量达42万次,环比+68%,您的SKU与该词匹配度达91%。', suggestion: '建议立即追加该关键词直通车出价,预估ROI可达4.2x。', module: '搜索运营', time: '32分钟前', read: false },
				{ id: 3, level: 'warning', levelLabel: '注意', title: '广告预算利用率偏低', summary: '直通车今日日预算消耗仅61%', detail: '3个活跃广告计划中,有2个计划因出价竞争力不足导致预算未耗尽。', suggestion: '建议在晚间高峰时段将出价系数调高至1.2-1.3。', module: '广告优化', time: '1小时前', read: true },
				{ id: 4, level: 'positive', levelLabel: '正向', title: '商品评分持续提升', summary: '本月商品综合评分4.87,超行业均值0.31分', detail: '用户好评率92.3%,买家秀UGC内容增长34%。', suggestion: '可将好评截图制作成主图素材,强化"高评价"卖点。', module: '口碑管理', time: '3小时前', read: true }
			],
			aiFilters: [
				{ key: 'all', label: '全部' },
				{ key: 'critical', label: '紧急' },
				{ key: 'opportunity', label: '机会' },
				{ key: 'warning', label: '注意' },
				{ key: 'positive', label: '正向' }
			]
		}
	},
	computed: {
		adChartBars() {
			const { ztc, display, shop } = this.adData
			const maxVal = Math.max(...ztc.map((v, i) => v + display[i] + shop[i]))
			return ztc.map((v, i) => ({
				ztcH:     Math.round(v / maxVal * 160),
				displayH: Math.round(display[i] / maxVal * 160),
				shopH:    Math.round(shop[i] / maxVal * 160),
				total:    v + display[i] + shop[i]
			}))
		},
		adSummary() {
			const { ztc, display, shop } = this.adData
			const lastIdx = ztc.length - 1
			const prevIdx = lastIdx - 1
			const total = (v, i) => v + display[i] + shop[i]
			const currTotal = total(ztc[lastIdx], lastIdx)
			const prevTotal = total(ztc[prevIdx], prevIdx)
			const pct = ((currTotal - prevTotal) / prevTotal * 100).toFixed(1)
			return {
				month: this.adData.months[lastIdx],
				total: (currTotal / 10000).toFixed(2),
				ztc: (ztc[lastIdx] / 10000).toFixed(2),
				display: (display[lastIdx] / 10000).toFixed(2),
				shop: (shop[lastIdx] / 10000).toFixed(2),
				change: pct,
				up: parseFloat(pct) > 0
			}
		},
		syncSuccess() { return this.syncTasks.filter(t => t.state === 'success').length },
		syncPercent() { return (this.syncSuccess / this.syncTasks.length) * 100 },
		syncStateClass() {
			if (this.syncTasks.some(t => t.state === 'error')) return 'text-red'
			if (this.syncTasks.some(t => t.state === 'syncing')) return 'text-primary'
			return 'text-green'
		},
		syncStatusText() {
			if (this.syncTasks.some(t => t.state === 'error')) return '部分任务异常'
			if (this.syncTasks.some(t => t.state === 'syncing')) return '正在同步...'
			return '数据已最新'
		},
		
		productSalesWithPct() {
			const total = this.productSales.reduce((s, p) => s + p.value, 0)
			return this.productSales.map(p => ({
				...p,
				pct: Math.round((p.value / total) * 100),
				valueK: (p.value / 1000).toFixed(1)
			}))
		},
		healthDims() {
			return this.healthData[this.healthPeriod].map(d => ({
				...d,
				delta: d.score - d.prev
			}))
		},
		healthDimsLeft() {
			return this.healthDims.slice(0, 3)
		},
		healthDimsRight() {
			return this.healthDims.slice(3, 6)
		},
		healthScore() {
			const dims = this.healthData[this.healthPeriod]
			return Math.round(dims.reduce((s, d) => s + d.score, 0) / dims.length)
		},
		scoreLevelText() {
			if (this.healthScore >= 85) return '优秀'
			if (this.healthScore >= 70) return '良好'
			if (this.healthScore >= 55) return '一般'
			return '待改善'
		},
		scoreLevelClass() {
			if (this.healthScore >= 85) return 'score-green'
			if (this.healthScore >= 70) return 'score-primary'
			if (this.healthScore >= 55) return 'score-yellow'
			return 'score-red'
		},
		
		unreadCount() { return this.aiInsights.filter(i => !i.read).length },
		filteredInsights() {
			if (this.aiFilter === 'all') return this.aiInsights
			return this.aiInsights.filter(i => i.level === this.aiFilter)
		}
	},
	methods: {
		getBudgetBarClass(item) {
			if (item.spent > item.daily) return 'bar-red'
			if (item.pct > 85) return 'bar-yellow'
			return 'bar-primary'
		},
		getDimBarClass(score) {
			if (score >= 85) return 'bar-green'
			if (score >= 70) return 'bar-primary'
			if (score >= 55) return 'bar-yellow'
			return 'bar-red'
		},
		toggleInsight(id) {
			this.expandedId = this.expandedId === id ? null : id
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

.page-scroll {
	background: #0f1117;
	min-height: 100vh;
}

.section {
	padding: 24rpx 24rpx 0;
}

.card {
	background: #161b27;
	border-radius: 24rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
	padding: 32rpx;
}

.card-header {
	display: flex;
	justify-content: space-between;
	align-items: flex-start;
	margin-bottom: 24rpx;
}

.card-title {
	font-size: 28rpx;
	font-weight: 600;
	color: #f1f5f9;
	display: block;
}

.card-subtitle {
	font-size: 20rpx;
	color: #94a3b8;
	display: block;
	margin-top: 6rpx;
}

/* 数据入库 */
.sync-card {
	.card-header { cursor: pointer; }
}

.expand-icon {
	font-size: 20rpx;
	color: #94a3b8;
	transition: transform 0.3s;
	&.expanded { transform: rotate(180deg); }
}

.sync-status-text {
	font-size: 22rpx;
	font-weight: 500;
	margin-right: 16rpx;
}

.sync-detail {
	border-top: 1rpx solid rgba(255,255,255,0.08);
	padding-top: 24rpx;
	margin-top: 8rpx;
}

.progress-section { margin-bottom: 20rpx; }
.progress-header {
	display: flex;
	justify-content: space-between;
	margin-bottom: 12rpx;
}
.progress-label { font-size: 22rpx; color: #94a3b8; }
.progress-value { font-size: 22rpx; color: #f1f5f9; font-weight: 600; }

.progress-bar-bg {
	height: 12rpx;
	background: rgba(255,255,255,0.08);
	border-radius: 6rpx;
	overflow: hidden;
}
.progress-bar-fill {
	height: 100%;
	background: #10b981;
	border-radius: 6rpx;
	transition: width 0.5s;
}

.task-list { display: flex; flex-direction: column; gap: 12rpx; }
.task-item {
	display: flex;
	align-items: center;
	gap: 16rpx;
	padding: 16rpx;
	background: rgba(255,255,255,0.02);
	border-radius: 12rpx;
}
.task-dot {
	width: 12rpx;
	height: 12rpx;
	border-radius: 50%;
	flex-shrink: 0;
}
.status-success { background: #10b981; }
.status-syncing { background: #6366f1; }
.status-error { background: #ef4444; }
.status-pending { background: #94a3b8; }

.task-info { flex: 1; }
.task-name { font-size: 24rpx; color: #f1f5f9; display: block; }
.task-detail { font-size: 20rpx; color: #94a3b8; margin-top: 4rpx; display: block; }
.task-status { font-size: 20rpx; font-weight: 500; }
.text-green { color: #10b981; }
.text-primary { color: #6366f1; }
.text-red { color: #ef4444; }

/* KPI 卡片 */
.kpi-grid {
	display: flex;
	gap: 16rpx;
	flex-wrap: wrap;
}

.kpi-card {
	flex: 1;
	min-width: 280rpx;
	background: #161b27;
	border-radius: 24rpx;
	padding: 32rpx;
	border: 1rpx solid rgba(255,255,255,0.07);
}

.kpi-gradient {
	background: linear-gradient(135deg, #6366f1, #818cf8);
	border: none;
}

.kpi-header {
	display: flex;
	justify-content: space-between;
	align-items: flex-start;
	margin-bottom: 16rpx;
}

.kpi-label {
	font-size: 24rpx;
	font-weight: 500;
	color: #f1f5f9;
	display: block;
}

.kpi-label-en {
	font-size: 18rpx;
	color: rgba(148,163,184,0.6);
	display: block;
	margin-top: 4rpx;
}

.kpi-change {
	padding: 6rpx 16rpx;
	border-radius: 12rpx;
	font-size: 18rpx;
	font-weight: 500;
}
.change-up { background: rgba(16,185,129,0.12); color: #10b981; }
.change-down { background: rgba(239,68,68,0.12); color: #ef4444; }

.kpi-value {
	font-size: 48rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
	margin-bottom: 8rpx;
}
.kpi-value-light { color: #fff; }

.kpi-sub {
	font-size: 20rpx;
	color: #94a3b8;
	display: block;
}
.kpi-sub-light { color: rgba(255,255,255,0.7); }

/* 商品列表（固定高度+内部滚动） */
.product-list-scroll {
	height: 400rpx;
	overflow-y: auto;
}

.product-item {
	display: flex;
	justify-content: space-between;
	align-items: center;
	padding: 20rpx 0;
	border-bottom: 1rpx solid rgba(255,255,255,0.06);
}

.product-item:last-child {
	border-bottom: none;
}

.product-info {
	display: flex;
	align-items: center;
	gap: 16rpx;
}

.color-dot {
	width: 20rpx;
	height: 20rpx;
	border-radius: 50%;
	flex-shrink: 0;
}

.product-texts {
	display: flex;
	flex-direction: column;
	gap: 4rpx;
}

.product-name {
	font-size: 26rpx;
	font-weight: 500;
	color: #f1f5f9;
	display: block;
}

.product-name-en {
	font-size: 18rpx;
	color: rgba(148,163,184,0.6);
	display: block;
}

.product-data {
	display: flex;
	align-items: center;
	gap: 20rpx;
}

.product-pct {
	font-size: 24rpx;
	font-weight: 600;
	color: #94a3b8;
}

.product-value {
	font-size: 28rpx;
	font-weight: 700;
	color: #f1f5f9;
}

/* 双列等分布局 */
.two-col-equal {
	display: flex;
	gap: 16rpx;
}
.col-half { flex: 1; min-width: 0; }

/* 图表区域 */
.chart-area { height: 280rpx; position: relative; }
.line-chart {
	width: 100%;
	height: 220rpx;
}

.chart-legend {
	position: absolute;
	bottom: 0;
	left: 0;
	right: 0;
	display: flex;
	gap: 24rpx;
	justify-content: center;
}
.legend-item {
	display: flex;
	align-items: center;
	gap: 8rpx;
	font-size: 20rpx;
	color: #94a3b8;
}
.legend-dot {
	width: 16rpx;
	height: 16rpx;
	border-radius: 50%;
}
.dot-service { background: #4f46e5; }
.dot-product { background: #10b981; }
.dot-overall { background: #f59e0b; }

/* 广告摘要 */
.ad-summary {
	display: flex;
	gap: 24rpx;
	margin-bottom: 32rpx;
	padding: 24rpx;
	background: rgba(255,255,255,0.02);
	border-radius: 16rpx;
	border: 1rpx solid rgba(255,255,255,0.06);
}

.ad-summary-left {
	display: flex;
	flex-direction: column;
	justify-content: center;
	gap: 8rpx;
	min-width: 180rpx;
}

.ad-total-label {
	font-size: 22rpx;
	color: #94a3b8;
	display: block;
}

.ad-total-value {
	font-size: 44rpx;
	font-weight: 700;
	color: #f1f5f9;
	display: block;
}

.ad-total-unit {
	font-size: 24rpx;
	font-weight: 400;
	color: #94a3b8;
	margin-left: 4rpx;
}

.ad-change {
	padding: 6rpx 16rpx;
	border-radius: 12rpx;
	font-size: 20rpx;
	font-weight: 500;
	display: inline-block;
	width: fit-content;
}

.ad-summary-right {
	flex: 1;
	display: flex;
	flex-direction: column;
	justify-content: center;
	gap: 12rpx;
}

.ad-channel {
	display: flex;
	align-items: center;
	gap: 12rpx;
}

.ad-channel-dot {
	width: 16rpx;
	height: 16rpx;
	border-radius: 50%;
	flex-shrink: 0;
}

.ad-channel-name {
	font-size: 22rpx;
	color: #94a3b8;
	flex: 1;
}

.ad-channel-val {
	font-size: 24rpx;
	font-weight: 600;
	color: #f1f5f9;
}

/* 广告图表 */
.ad-chart {
	display: flex;
	gap: 16rpx;
	height: 240rpx;
	align-items: flex-end;
	margin-bottom: 16rpx;
}
.ad-month {
	flex: 1;
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8rpx;
}
.ad-bars {
	display: flex;
	gap: 4rpx;
	align-items: flex-end;
	height: 200rpx;
}
.ad-bar {
	width: 16rpx;
	border-radius: 2rpx 2rpx 0 0;
}
.ad-label { font-size: 18rpx; color: #64748b; }

.ad-legend {
	display: flex;
	gap: 24rpx;
	justify-content: center;
	padding-top: 16rpx;
	border-top: 1rpx solid rgba(255,255,255,0.06);
}
.dot-ztc { background: #4f46e5; }
.dot-display { background: #10b981; }
.dot-shop { background: #f59e0b; }

/* 预算列表（固定高度+内部滚动） */
.budget-list-scroll {
	height: 360rpx;
	overflow-y: auto;
}
.budget-item {
	padding: 16rpx 0;
	border-bottom: 1rpx solid rgba(255,255,255,0.06);
}
.budget-item:last-child {
	border-bottom: none;
}
.budget-info {
	display: flex;
	justify-content: space-between;
	align-items: flex-start;
	margin-bottom: 12rpx;
}
.budget-left {
	display: flex;
	flex-direction: column;
	gap: 4rpx;
}
.budget-sku { font-size: 26rpx; font-weight: 500; color: #f1f5f9; display: block; }
.budget-sku-en { font-size: 18rpx; color: rgba(148,163,184,0.6); display: block; }
.budget-amount {
	display: flex;
	align-items: center;
	text-align: right;
}
.budget-spent {
	font-size: 26rpx;
	font-weight: 600;
}
.normal-budget { color: #f1f5f9; }
.over-budget { color: #ef4444; font-weight: 600; }
.budget-daily { color: #64748b; margin-left: 2rpx; font-size: 22rpx; }

.budget-bar-bg {
	height: 10rpx;
	background: rgba(255,255,255,0.08);
	border-radius: 5rpx;
	overflow: hidden;
}
.budget-bar-fill {
	height: 100%;
	border-radius: 5rpx;
	transition: width 0.5s;
}
.bar-primary { background: #6366f1; }
.bar-green { background: #10b981; }
.bar-yellow { background: #f59e0b; }
.bar-red { background: #ef4444; }

/* 健康评分 */
.health-controls {
	display: flex;
	align-items: center;
	gap: 24rpx;
}

.period-btns {
	display: flex;
	gap: 0;
	background: rgba(255,255,255,0.04);
	border-radius: 16rpx;
	padding: 4rpx;
	border: 1rpx solid rgba(255,255,255,0.08);
}

.period-btn {
	padding: 10rpx 24rpx;
	border-radius: 12rpx;
	font-size: 20rpx;
	color: #94a3b8;
	background: transparent;
	border: none;
	transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
	position: relative;
	font-weight: 500;
	min-width: 100rpx;
	text-align: center;
}

.period-btn:active {
	transform: scale(0.95);
}

.period-btn.active {
	background: linear-gradient(135deg, #6366f1, #818cf8);
	color: #fff;
	box-shadow: 0 4rpx 12rpx rgba(99,102,241,0.35);
	font-weight: 600;
}

.health-score-badge {
	display: flex;
	align-items: center;
	gap: 12rpx;
	padding: 12rpx 20rpx;
	border-radius: 20rpx;
}
.score-num { font-size: 32rpx; font-weight: 700; }
.score-label { font-size: 22rpx; }

.score-green { background: rgba(16,185,129,0.1); color: #10b981; }
.score-primary { background: rgba(99,102,241,0.1); color: #6366f1; }
.score-yellow { background: rgba(245,158,11,0.1); color: #f59e0b; }
.score-red { background: rgba(239,68,68,0.1); color: #ef4444; }

.health-dimensions-grid {
	display: flex;
	gap: 24rpx;
}

.health-col {
	flex: 1;
	min-width: 0;
	display: flex;
	flex-direction: column;
	gap: 20rpx;
}

.dim-header {
	display: flex;
	justify-content: space-between;
	margin-bottom: 8rpx;
}
.dim-name { font-size: 22rpx; color: #94a3b8; }
.dim-score-row { display: flex; gap: 12rpx; align-items: center; }
.dim-score { font-size: 22rpx; font-weight: 600; color: #f1f5f9; }
.dim-delta { font-size: 20rpx; font-weight: 500; }
.delta-up { color: #10b981; }
.delta-down { color: #ef4444; }

.dim-bar-bg {
	height: 8rpx;
	background: rgba(255,255,255,0.08);
	border-radius: 4rpx;
	overflow: hidden;
}
.dim-bar-fill {
	height: 100%;
	border-radius: 4rpx;
	transition: width 0.5s;
}

/* AI 分析 */
.ai-panel { padding: 32rpx; }

.unread-badge {
	font-size: 20rpx;
	color: #fff;
	background: #ef4444;
	font-weight: 600;
	padding: 6rpx 16rpx;
	border-radius: 20rpx;
}

.ai-filter {
	display: flex;
	gap: 12rpx;
	margin-bottom: 24rpx;
	flex-wrap: wrap;
}
.filter-btn {
	padding: 10rpx 24rpx;
	border-radius: 12rpx;
	font-size: 22rpx;
	color: #94a3b8;
	background: rgba(255,255,255,0.05);
	border: 1rpx solid rgba(255,255,255,0.08);
}
.filter-btn.active { background: #6366f1; color: #fff; border-color: #6366f1; }

.insights-list { display: flex; flex-direction: column; gap: 16rpx; }
.insight-card {
	border-radius: 16rpx;
	border: 1rpx solid rgba(255,255,255,0.08);
	overflow: hidden;
}
.level-critical { border-color: rgba(239,68,68,0.3); }
.level-warning { border-color: rgba(245,158,11,0.3); }
.level-opportunity { border-color: rgba(99,102,241,0.3); }
.level-positive { border-color: rgba(16,185,129,0.3); }

.insight-header {
	padding: 24rpx;
	display: flex;
	justify-content: space-between;
}
.insight-main { flex: 1; }
.insight-tags { display: flex; gap: 12rpx; margin-bottom: 8rpx; }
.insight-level-tag {
	font-size: 18rpx;
	padding: 4rpx 12rpx;
	border-radius: 8rpx;
	font-weight: 500;
}
.tag-critical { background: rgba(239,68,68,0.1); color: #ef4444; }
.tag-warning { background: rgba(245,158,11,0.1); color: #f59e0b; }
.tag-opportunity { background: rgba(99,102,241,0.1); color: #6366f1; }
.tag-positive { background: rgba(16,185,129,0.1); color: #10b981; }

.insight-module { font-size: 20rpx; color: #94a3b8; }
.insight-title { font-size: 26rpx; color: #f1f5f9; font-weight: 500; display: block; margin-bottom: 8rpx; }
.insight-summary { font-size: 22rpx; color: #94a3b8; display: block; }

.insight-side {
	display: flex;
	flex-direction: column;
	align-items: flex-end;
	gap: 8rpx;
	margin-left: 16rpx;
}
.insight-time { font-size: 18rpx; color: #64748b; }

.insight-detail {
	border-top: 1rpx solid rgba(255,255,255,0.08);
	padding: 24rpx;
}
.detail-block {
	padding: 20rpx;
	border-radius: 12rpx;
	margin-bottom: 16rpx;
}
.detail-block:last-child { margin-bottom: 0; }
.detail-info { background: rgba(255,255,255,0.03); }
.detail-suggestion { background: rgba(245,158,11,0.05); }

.detail-label { font-size: 20rpx; color: #94a3b8; font-weight: 500; display: block; margin-bottom: 8rpx; }
.detail-text { font-size: 24rpx; color: #f1f5f9; line-height: 1.6; display: block; }
</style>
