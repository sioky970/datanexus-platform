import { Text, View } from '@tarojs/components'
import ChartCanvas, { ChartData } from '../../components/chart-canvas'
import './index.scss'

/**
 * 图表运行时验证页（分包 package-report）
 * 仅用于验证「分包 + Canvas 2D」渲染链路与包体占用；展示的是示例数据，不是真实经营数据。
 */
const SAMPLE_LINE: ChartData = {
  categories: ['11-13', '11-14', '11-15', '11-16', '11-17', '11-18', '11-19'],
  series: [
    { name: '示例指标 A', data: [120, 168, 152, null, 196, 210, 232] },
    { name: '示例指标 B', data: [80, 92, 110, 104, 128, 132, 145] },
  ],
}

const SAMPLE_BAR: ChartData = {
  categories: ['周一', '周二', '周三', '周四', '周五', '周六', '周日'],
  series: [
    { name: '示例指标 C', data: [32, 45, 38, 52, 60, 48, 41] },
  ],
}

export default function ChartDemoPage() {
  return (
    <View className="dn-page">
      <View className="chart-demo__head">
        <Text className="chart-demo__title">图表运行时</Text>
        <Text className="dn-tag">示例数据</Text>
      </View>

      <View className="dn-card">
        <Text className="dn-section-title">折线图（缺失点断线）</Text>
        <Text className="dn-section-desc">验证 Canvas 2D 渲染、坐标轴与缺失值处理。</Text>
        <ChartCanvas chartId="chart-line" data={SAMPLE_LINE} type="line" />
        <View className="chart-demo__legend">
          <View className="chart-demo__legend-item">
            <View className="chart-demo__dot chart-demo__dot--a" />
            <Text>示例指标 A</Text>
          </View>
          <View className="chart-demo__legend-item">
            <View className="chart-demo__dot chart-demo__dot--b" />
            <Text>示例指标 B</Text>
          </View>
        </View>
      </View>

      <View className="dn-card">
        <Text className="dn-section-title">柱状图</Text>
        <Text className="dn-section-desc">验证分组柱状渲染。</Text>
        <ChartCanvas chartId="chart-bar" data={SAMPLE_BAR} type="bar" />
      </View>

      <Text className="dn-hint">
        该页用于技术验证：图表运行时与 Canvas 依赖只存在于 package-report 分包，主包不引入任何图表库。
      </Text>
    </View>
  )
}
