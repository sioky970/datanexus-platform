import { Image, Text, View } from '@tarojs/components'
import { APP_VERSION, BUILD_ENV } from '../../../config/version'
import logo256 from '../../../assets/logo/logo-256.png'
import './index.scss'

export default function AboutPage() {
  return (
    <View className="dn-page about">
      <View className="about__brand">
        <Image className="about__logo" src={logo256} mode="aspectFit" />
        <Text className="about__name">京策云图</Text>
        <Text className="about__en">Datum Nebula</Text>
      </View>

      <View className="dn-card dn-card--flush about__meta">
        <View className="dn-row">
          <Text className="dn-row__label">版本</Text>
          <Text className="dn-row__value">{APP_VERSION}</Text>
        </View>
        <View className="dn-row">
          <Text className="dn-row__label">构建环境</Text>
          <Text className="dn-row__value">{BUILD_ENV === 'development' ? '开发' : '生产'}</Text>
        </View>
        <View className="dn-row">
          <Text className="dn-row__label">官网</Text>
          <Text className="dn-row__value">www.datanexus-agent.com</Text>
        </View>
      </View>

      <View className="about__section">
        <Text className="dn-kicker">产品说明</Text>
        <Text className="dn-section-desc">
          本小程序用于查看经营分析结果，定位为「看数据 + 轻操作」。数据由用户本机客户端采集并授权上传，
          平台仅做分析与展示；小程序不承载数据采集与执行任务。
        </Text>
        <View className="dn-divider about__divider" />
        <Text className="dn-hint">
          本小程序与京东集团无隶属或代理关系，不代表京东官方。所有指标口径以平台内展示说明为准。
        </Text>
      </View>
    </View>
  )
}
