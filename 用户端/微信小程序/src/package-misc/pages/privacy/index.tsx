import { Button, Text, View } from '@tarojs/components'
import Taro from '@tarojs/taro'
import './index.scss'

const PRIVACY_URL = 'https://www.datanexus-agent.com/privacy'

/** 隐私政策（摘要）页：正式版本文案需运营与法务确认后在微信后台「用户隐私保护指引」同步配置 */
export default function PrivacyPage() {
  const copyLink = async () => {
    await Taro.setClipboardData({ data: PRIVACY_URL })
    Taro.showToast({ title: '链接已复制', icon: 'none' })
  }

  return (
    <View className="dn-page privacy">
      <View className="privacy__head">
        <Text className="dn-kicker">隐私政策 · 摘要</Text>
        <Text className="privacy__title">我们如何处理你的信息</Text>
      </View>

      <View className="privacy__section">
        <Text className="dn-section-title">我们收集的信息</Text>
        <Text className="dn-section-desc">为完成账号绑定与登录，本小程序会处理以下信息：</Text>
        <View className="privacy__list">
          <View className="privacy__item">
            <Text className="privacy__index">1</Text>
            <Text className="privacy__text">
              微信 openid：用于识别微信身份并绑定平台账号。
            </Text>
          </View>
          <View className="privacy__item">
            <Text className="privacy__index">2</Text>
            <Text className="privacy__text">
              手机号：仅在首次绑定/换绑时通过微信手机号快速验证获取，用于匹配平台已有账号，
              接口返回一律脱敏。
            </Text>
          </View>
          <View className="privacy__item">
            <Text className="privacy__index">3</Text>
            <Text className="privacy__text">
              设备与日志信息：用于故障排查与安全风控，不包含完整手机号与登录凭证。
            </Text>
          </View>
        </View>
      </View>

      <View className="privacy__section">
        <Text className="dn-section-title">信息用途与边界</Text>
        <Text className="dn-section-desc">
          上述信息仅用于账号绑定、登录鉴权与安全审计，不用于广告投放，不向第三方出售或共享。
          小程序不采集你的店铺经营数据，经营数据由你本机客户端采集并授权上传，仅向当前登录账号展示。
        </Text>
      </View>

      <View className="privacy__section">
        <Text className="dn-section-title">你的权利</Text>
        <Text className="dn-section-desc">
          你可以在「我的」页解绑微信或退出登录；解绑后小程序端会话立即失效。
          如需删除账号及绑定关系，请联系平台管理员处理。
        </Text>
      </View>

      <Button className="dn-btn dn-btn--ghost dn-btn--block privacy__copy" onClick={copyLink}>
        复制完整隐私政策链接
      </Button>
      <Text className="dn-footer-note">{PRIVACY_URL}</Text>
    </View>
  )
}
