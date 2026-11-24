import { useEffect, useState } from 'react'
import { Button, Image, Input, Text, View } from '@tarojs/components'
import Taro, { useRouter } from '@tarojs/taro'
import { bindByAccount, bindByPhone, requestBindTicket } from '../../services/auth'
import { ApiCode, ApiError, resolveErrorMessage } from '../../services/api-error'
import logo160 from '../../assets/logo/logo-160.png'
import './index.scss'

type BindMode = 'phone' | 'account'
type FieldKey = 'username' | 'password'

/**
 * 首次绑定页（主包）
 * 绑定依据优先级：手机号快速验证（主）→ 账号密码（兜底）
 * 说明：绑定是一次性的，绑定成功后后续登录只认 openid，不再重复验证手机号
 */
export default function BindPage() {
  const router = useRouter()
  const [ticket, setTicket] = useState('')
  const [mode, setMode] = useState<BindMode>('phone')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [errorMessage, setErrorMessage] = useState('')
  /** 引导提示（非错误）：手机号匹配不到账号时，引导继续用账号密码绑定 */
  const [notice, setNotice] = useState('')
  // 字段级校验错误（就近展示）+ 表单级错误（服务端返回的非字段错误）
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<FieldKey, string>>>({})
  const [focusedField, setFocusedField] = useState<FieldKey | null>(null)
  const [focusField, setFocusField] = useState<FieldKey | null>(null)
  const [showPassword, setShowPassword] = useState(false)

  const goHome = () => {
    Taro.switchTab({ url: '/pages/home/index' })
  }

  const refreshTicket = async () => {
    setErrorMessage('')
    try {
      const result = await requestBindTicket()
      if (result.status === 'ready') {
        goHome()
        return
      }
      setTicket(result.bindTicket)
    } catch (error) {
      setErrorMessage(resolveErrorMessage(error))
    }
  }

  useEffect(() => {
    const incoming = router.params?.ticket
    if (incoming) {
      setTicket(decodeURIComponent(incoming))
      return
    }
    refreshTicket()
  }, [])

  const setFieldError = (key: FieldKey, message?: string) => {
    setFieldErrors((prev) => ({ ...prev, [key]: message }))
  }

  /** 失焦 / 提交时校验：只做必填校验，长度与正确性交给后端判定 */
  const validateField = (key: FieldKey, raw: string): boolean => {
    const value = key === 'username' ? raw.trim() : raw
    if (!value) {
      setFieldError(key, key === 'username' ? '请输入账号' : '请输入密码')
      return false
    }
    setFieldError(key, undefined)
    return true
  }

  const switchMode = (next: BindMode) => {
    if (submitting || mode === next) return
    // 只清错误与焦点，已填账号密码保留，切回时无需重新输入
    setErrorMessage('')
    setNotice('')
    setFieldErrors({})
    setFocusField(null)
    setMode(next)
  }

  const handlePhoneNumber = async (event: any) => {
    const detail = event?.detail || {}
    const phoneCode = detail.code
    if (!phoneCode) {
      setErrorMessage(
        detail.errMsg?.includes('deny')
          ? '你已拒绝授权手机号，可改用「账号密码绑定」'
          : '未获取到手机号验证凭证，请重试或改用「账号密码绑定」',
      )
      return
    }
    if (!ticket) {
      await refreshTicket()
      return
    }

    setSubmitting(true)
    setErrorMessage('')
    try {
      await bindByPhone(ticket, phoneCode)
      Taro.showToast({ title: '绑定成功', icon: 'success' })
      setTimeout(goHome, 400)
    } catch (error) {
      if (error instanceof ApiError && error.code === 40102) {
        await refreshTicket()
        setErrorMessage('绑定凭证已刷新，请再次点击「微信手机号一键绑定」')
      } else if (
        error instanceof ApiError &&
        (error.code === ApiCode.ACCOUNT_NOT_FOUND || error.code === ApiCode.PHONE_MULTI_MATCH)
      ) {
        // 手机号未关联账号（或匹配到多个）：这不属于错误，直接引导用账号密码继续绑定，
        // bindTicket 保持不变，用户无需重新进入小程序
        const message =
          error.code === ApiCode.PHONE_MULTI_MATCH
            ? '该手机号关联了多个平台账号，请继续输入平台账号和密码完成绑定。'
            : '该手机号未关联平台账号，请继续输入平台账号和密码完成绑定。'
        setMode('account')
        setErrorMessage('')
        setFieldErrors({})
        setNotice(message)
        // 切换后输入框才渲染，延迟聚焦避免 focus 属性未生效
        setTimeout(() => setFocusField('username'), 200)
      } else {
        setErrorMessage(resolveErrorMessage(error))
      }
    } finally {
      setSubmitting(false)
    }
  }

  const handleAccountBind = async () => {
    const usernameValid = validateField('username', username)
    const passwordValid = validateField('password', password)
    if (!usernameValid || !passwordValid) {
      setFocusField(!usernameValid ? 'username' : 'password')
      return
    }
    if (!ticket) {
      await refreshTicket()
      return
    }

    setSubmitting(true)
    setErrorMessage('')
    setNotice('')
    try {
      await bindByAccount(ticket, username.trim(), password)
      Taro.showToast({ title: '绑定成功', icon: 'success' })
      setTimeout(goHome, 400)
    } catch (error) {
      if (error instanceof ApiError && error.code === 40102) {
        await refreshTicket()
        setErrorMessage('绑定凭证已刷新，请重新提交')
      } else if (error instanceof ApiError && error.code === ApiCode.BAD_CREDENTIALS) {
        // 凭据错误定位到密码框，避免只在页面底部给一句笼统提示
        setFieldError('password', '账号或密码不正确')
        setFocusField('password')
      } else if (error instanceof ApiError && error.code === ApiCode.ACCOUNT_NOT_FOUND) {
        setFieldError('username', resolveErrorMessage(error))
        setFocusField('username')
      } else {
        setErrorMessage(resolveErrorMessage(error))
      }
    } finally {
      setSubmitting(false)
    }
  }

  const canSubmit = username.trim().length > 0 && password.length > 0 && !submitting

  return (
    <View className="dn-page bind">
      <View className="bind__head">
        <Image className="bind__logo" src={logo160} mode="aspectFit" />
        <View className="bind__head-text">
          <Text className="dn-kicker">首次使用</Text>
          <Text className="bind__title">绑定已有账号</Text>
        </View>
      </View>

      <View className="bind__tabs">
        <View
          className={`bind__tab ${mode === 'phone' ? 'bind__tab--active' : ''}`}
          hoverClass="dn-tap--on"
          onClick={() => switchMode('phone')}
        >
          微信手机号
        </View>
        <View
          className={`bind__tab ${mode === 'account' ? 'bind__tab--active' : ''}`}
          hoverClass="dn-tap--on"
          onClick={() => switchMode('account')}
        >
          账号密码
        </View>
      </View>

      {mode === 'phone' ? (
        <View className="dn-card">
          <Text className="bind__lead">使用微信绑定的手机号匹配平台账号，仅用于一次性校验。</Text>

          {errorMessage ? <View className="dn-error bind__form-error">{errorMessage}</View> : null}

          <Button
            className={`dn-btn dn-btn--block bind__submit ${submitting ? 'bind__submit--busy' : ''}`}
            openType="getPhoneNumber"
            disabled={submitting}
            onGetPhoneNumber={handlePhoneNumber}
          >
            {submitting ? '绑定中…' : '微信手机号一键绑定'}
          </Button>

          <View className="bind__alt" hoverClass="dn-tap--on" onClick={() => switchMode('account')}>
            改用账号密码绑定
          </View>
        </View>
      ) : (
        <View className="dn-card">
          {notice ? <View className="bind__notice">{notice}</View> : null}
          <View className="bind__field">
            <Text className="bind__label">账号</Text>
            <View
              className={`bind__control ${focusedField === 'username' ? 'bind__control--focus' : ''} ${
                fieldErrors.username ? 'bind__control--error' : ''
              }`}
            >
              <Input
                className="bind__input"
                type="text"
                value={username}
                placeholder="请输入网页端登录账号"
                placeholderClass="bind__placeholder"
                confirmType="next"
                adjustPosition
                cursorSpacing={24}
                focus={focusField === 'username'}
                onFocus={() => {
                  setFocusedField('username')
                  setFocusField('username')
                }}
                onBlur={() => {
                  setFocusedField(null)
                  setFocusField(null)
                  validateField('username', username)
                }}
                onInput={(event) => {
                  const value = event.detail.value
                  setUsername(value)
                  setErrorMessage('')
                  setNotice('')
                  if (value.trim()) setFieldError('username', undefined)
                }}
                onConfirm={() => setFocusField('password')}
              />
            </View>
            {fieldErrors.username ? <Text className="bind__field-error">{fieldErrors.username}</Text> : null}
          </View>

          <View className="bind__field">
            <Text className="bind__label">密码</Text>
            <View
              className={`bind__control ${focusedField === 'password' ? 'bind__control--focus' : ''} ${
                fieldErrors.password ? 'bind__control--error' : ''
              }`}
            >
              <Input
                className="bind__input"
                password={!showPassword}
                value={password}
                placeholder="请输入登录密码"
                placeholderClass="bind__placeholder"
                confirmType="done"
                adjustPosition
                cursorSpacing={24}
                focus={focusField === 'password'}
                onFocus={() => {
                  setFocusedField('password')
                  setFocusField('password')
                }}
                onBlur={() => {
                  setFocusedField(null)
                  setFocusField(null)
                  validateField('password', password)
                }}
                onInput={(event) => {
                  const value = event.detail.value
                  setPassword(value)
                  setErrorMessage('')
                  if (value) setFieldError('password', undefined)
                }}
                onConfirm={() => {
                  if (canSubmit) handleAccountBind()
                }}
              />
              <View
                className="bind__eye"
                hoverClass="dn-tap--on"
                onClick={() => setShowPassword((prev) => !prev)}
              >
                <Text className="bind__eye-text">{showPassword ? '隐藏' : '显示'}</Text>
              </View>
            </View>
            {fieldErrors.password ? <Text className="bind__field-error">{fieldErrors.password}</Text> : null}
          </View>

          {errorMessage ? <View className="dn-error bind__form-error">{errorMessage}</View> : null}

          <Button
            className={`dn-btn dn-btn--block bind__submit ${submitting ? 'bind__submit--busy' : ''}`}
            disabled={!canSubmit}
            onClick={handleAccountBind}
          >
            {submitting ? '绑定中…' : '绑定并登录'}
          </Button>

          <View className="bind__alt" hoverClass="dn-tap--on" onClick={() => switchMode('phone')}>
            使用微信手机号绑定
          </View>
        </View>
      )}

      <Text className="bind__tip">
        账号由平台管理员开通，小程序不支持注册。无法绑定时请联系客服核对账号手机号，或先在网页端登录确认账号信息。
      </Text>
    </View>
  )
}
