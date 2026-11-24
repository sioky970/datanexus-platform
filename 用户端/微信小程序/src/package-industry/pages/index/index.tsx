import { Text, View } from '@tarojs/components'
import './index.scss'

/**
 * 行业数据分包占位页
 * 业务范围（行业数据 / 市场指数 / 行业榜单）待业务方确认后在此分包内新增页面；
 * 该分包预留用于承载 ECharts 裁剪版与轮询进度逻辑，避免污染主包体积。
 */
export default function IndustryPlaceholderPage() {
  return (
    <View className="dn-page">
      <View className="dn-card">
        <Text className="dn-section-title">行业数据</Text>
        <Text className="dn-section-desc">
          该分包已预留（package-industry），用于承接行业数据、市场指数与行业榜单。
        </Text>
        <View className="dn-empty">
          页面清单与接口清单待业务方确认后接入。
          {'\n'}
          采集仍在 Windows 客户端完成，小程序只做数据查看。
        </View>
      </View>
      <Text className="dn-footer-note">京策云图 · 微信小程序</Text>
    </View>
  )
}
