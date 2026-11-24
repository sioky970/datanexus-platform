﻿﻿﻿import { useState } from 'react'
import { Image, Text, View } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { fetchBinding, logout, unbindCurrentWx, BindingInfo } from '../../services/auth'
import { resolveErrorMessage } from '../../services/api-error'
import { currentAccessToken, useSessionStore } from '../../stores/session'
import { formatDateTime } from '../../utils/format'
import { APP_VERSION, BUILD_ENV, MOCK_MODE } from '../../config/version'
import logo160 from '../../assets/logo/logo-160.png'
import './index.scss'

/**
 * 我的（tabBar）：账号信息、微信绑定状态、解绑 / 退出、关于与隐私政策
 * 解绑只吊销小程序端会话，不影响网页端与桌面端
 */
export default function MinePage() {
  const user = useSessionStore((state) => state.user)
  const [binding, setBinding] = useState<BindingInfo | null>(null)
  const [errorMessage, setErrorMessage] = useState('')

  const loadBinding = async () => {
    try {
      const info = await fetchBinding()
      setBinding(info)
      setErrorMessage('')
    } catch (error) {
      setErrorMessage(resolveErrorMessage(error))
    }
  }

  useDidShow(() => {
    if (!currentAccessToken()) {
      Taro.reLaunch({ url: '/pages/launch/index' })
      return
    }
    loadBinding()
  })

  const handleUnbind = async () => {
    const modal = await Taro.showModal({
      title: '解绑微信',
      content: '解绑后需重新绑定才能使用小程序，网页端与客户端登录不受影响。',
      confirmText: '解绑',
      confirmColor: '#b3202a',
    })
    if (!modal.confirm) return

    try {
      await unbindCurrentWx()
      await Taro.showToast({ title: '已解绑', icon: 'success' })
      Taro.reLaunch({ url: '/pages/launch/index' })
    } catch (error) {
      await Taro.showModal({
        title: '解绑失败',
        content: resolveErrorMessage(error),
        showCancel: false,
      })
    }
  }

  const handleLogout = async () => {
    const modal = await Taro.showModal({
      title: '退出登录',
      content: '将清除本机登录状态，微信绑定关系保留。',
      confirmText: '退出',
    })
    if (!modal.confirm) return

    await logout()
    // 带 logout=1 进入启动页：强制展示登录入口，不再自动恢复会话
    Taro.reLaunch({ url: '/pages/launch/index?logout=1' })
  }

  const openPage = (url: string) => {
    Taro.navigateTo({ url })
  }

  return (
    <View className="dn-page mine">
      <View className="mine__profile">
        <View className="mine__avatar">
          <Image className="mine__avatar-img" src={logo160} mode="aspectFit" />
        </View>
        <View className="mine__profile-body">
          <Text className="mine__profile-name">{user?.displayName || '平台用户'}</Text>
          <Text className="mine__profile-merchant">{user?.merchantName || '—'}</Text>
        </View>
      </View>

      <View className="mine__group">
        <Text className="mine__group-title">微信绑定</Text>
        <View className="dn-card dn-card--flush">
          <View className="dn-row">
            <Text className="dn-row__label">绑定状态</Text>
            <Text className="dn-row__value">{binding?.bound ? '已绑定' : '未绑定'}</Text>
          </View>
          <View className="dn-row">
            <Text className="dn-row__label">绑定手机号</Text>
            <Text className="dn-row__value">{binding?.phoneMasked || '—'}</Text>
          </View>
          <View className="dn-row">
            <Text className="dn-row__label">绑定时间</Text>
            <Text className="dn-row__value">{formatDateTime(binding?.boundAt)}</Text>
          </View>
        </View>
      </View>

      {errorMessage ? <View className="dn-error">{errorMessage}</View> : null}

      <View className="mine__group">
        <Text className="mine__group-title">账号</Text>
        <View className="dn-card dn-card--flush">
          <View className="mine__action" hoverClass="dn-tap--on" onClick={handleLogout}>
            <Text>退出登录</Text>
            <View className="dn-ic dn-ic-right-muted mine__action-arrow-glyph" />
          </View>
          <View className="mine__action mine__action--danger" hoverClass="dn-tap--on" onClick={handleUnbind}>
            <Text>解绑微信</Text>
            <View className="dn-ic dn-ic-right-muted mine__action-arrow-glyph" />
          </View>
        </View>
      </View>

      <View className="mine__group">
        <Text className="mine__group-title">更多</Text>
        <View className="dn-card dn-card--flush">
          <View
            className="mine__action"
            hoverClass="dn-tap--on"
            onClick={() => openPage('/package-misc/pages/about/index')}
          >
            <Text>关于</Text>
            <View className="dn-ic dn-ic-right-muted mine__action-arrow-glyph" />
          </View>
          <View
            className="mine__action"
            hoverClass="dn-tap--on"
            onClick={() => openPage('/package-misc/pages/privacy/index')}
          >
            <Text>隐私政策</Text>
            <View className="dn-ic dn-ic-right-muted mine__action-arrow-glyph" />
          </View>
          {MOCK_MODE ? (
            <View
              className="mine__action"
              hoverClass="dn-tap--on"
              onClick={() => openPage('/package-report/pages/chart-demo/index')}
            >
              <Text>图表运行时（开发验证）</Text>
              <View className="dn-ic dn-ic-right-muted mine__action-arrow-glyph" />
            </View>
          ) : null}
        </View>
      </View>

      <View className="mine__version">
        <View>版本 {APP_VERSION}</View>
        <View>
          {BUILD_ENV === 'development' ? '开发构建' : '生产构建'}
          {MOCK_MODE ? ' · Mock 登录' : ''}
        </View>
      </View>
    </View>
  )
}
