import { useState } from 'react'
import { Button, Image, Text, View } from '@tarojs/components'
import Taro, { useDidShow, useRouter } from '@tarojs/taro'
import { bootstrapSession, resumeLogin } from '../../services/auth'
import { resolveErrorMessage } from '../../services/api-error'
import logo320 from '../../assets/logo/logo-320.png'
import './index.scss'

/**
 * 启动页：登录态检查 → 静默登录 → 进入首页或绑定页
 * 该页属于登录基础设施，必须留在主包并保证最快可用（技术方案 1.4 / 5.2）
 */
export default function LaunchPage() {
  const router = useRouter()
  /** 从「我的」退出登录后带参进入：强制停在登录页，不做任何自动登录 */
  const forceLoggedOut = router.params?.logout === '1'
  const [errorMessage, setErrorMessage] = useState('')
  const [checking, setChecking] = useState(true)
  /** 手动退出后的登录入口态：不自动登录，等用户点「微信一键登录」 */
  const [loggedOut, setLoggedOut] = useState(false)
  const [resuming, setResuming] = useState(false)

  const run = async () => {
    setErrorMessage('')
    setLoggedOut(false)
    if (forceLoggedOut) {
      setChecking(false)
      setLoggedOut(true)
      return
    }
    setChecking(true)
    try {
      const result = await bootstrapSession()
      if (result.status === 'ready') {
        Taro.switchTab({ url: '/pages/home/index' })
        return
      }
      if (result.status === 'loggedout') {
        setLoggedOut(true)
        setChecking(false)
        return
      }
      Taro.redirectTo({
        url: `/pages/bind/index?ticket=${encodeURIComponent(result.bindTicket)}`,
      })
    } catch (error) {
      setErrorMessage(resolveErrorMessage(error))
      setChecking(false)
    }
  }

  /** 退出登录后的一键恢复：清标记 + 静默登录（已绑定直接进首页，未绑定进绑定页） */
  const handleResume = async () => {
    if (resuming) return
    setResuming(true)
    setErrorMessage('')
    try {
      const result = await resumeLogin()
      if (result.status === 'ready') {
        Taro.switchTab({ url: '/pages/home/index' })
        return
      }
      Taro.redirectTo({
        url: `/pages/bind/index?ticket=${encodeURIComponent(result.bindTicket)}`,
      })
    } catch (error) {
      setErrorMessage(resolveErrorMessage(error))
      setResuming(false)
    }
  }

  // 用 useDidShow 而非 useEffect：每次页面显示都重新判定登录态，
  // 避免 reLaunch 复用页面实例时仍停留在上一次的结果上。
  useDidShow(() => {
    run()
  })

  return (
    <View className="launch">
      <View className="launch__body">
        <Image className="launch__logo" src={logo320} mode="aspectFit" />
        <Text className="dn-brand__title">京策云图</Text>
        <Text className="dn-brand__subtitle">Datum Nebula</Text>
        <View className="launch__rule" />
        {checking && !errorMessage ? <Text className="launch__status">正在校验登录状态…</Text> : null}
      </View>

      {errorMessage ? (
        <View className="launch__error">
          <View className="dn-error">{errorMessage}</View>
          <Button className="dn-btn dn-btn--ghost dn-btn--block launch__retry" onClick={run}>
            重新加载
          </Button>
        </View>
      ) : null}

      {loggedOut && !errorMessage ? (
        <View className="launch__login">
          <Text className="launch__login-tip">已退出登录，绑定关系保留</Text>
          <Button
            className="dn-btn dn-btn--block"
            loading={resuming}
            disabled={resuming}
            onClick={handleResume}
          >
            微信一键登录
          </Button>
        </View>
      ) : null}

      <Text className="launch__foot">京策云图 · 经营数据查看</Text>
    </View>
  )
}
