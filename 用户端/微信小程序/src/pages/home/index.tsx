import { useEffect, useRef, useState } from 'react'
import { Image, Input, ScrollView, Text, View } from '@tarojs/components'
import Taro, { useDidShow } from '@tarojs/taro'
import { currentAccessToken } from '../../stores/session'
import {
  AssistantContext,
  AssistantMessage,
  AssistantStreamHandle,
  AssistantTopic,
  fetchAssistantContext,
  fetchAssistantTopics,
  streamAssistantChat,
} from '../../services/assistant'
import {
  ChatMessageRecord,
  ChatSessionMeta,
  clearAllSessions,
  createSessionId,
  deleteSession,
  ensureSessions,
  loadSessionMessages,
  saveSessionMessages,
  setActiveSessionId,
} from '../../services/sessions'
import { parseAssistantContent, saveVizViews } from '../../services/viz'
import Markdown from '../../components/markdown'
import logo96 from '../../assets/logo/logo-96.png'
import mascot128 from '../../assets/logo/mascot/mascot-128.png'
import './index.scss'

type ChatMessage = ChatMessageRecord

const HISTORY_WINDOW = 10

/** 话题生成失败时的兜底（与后端兜底保持一致：2 入门 + 1 进阶） */
const FALLBACK_TOPICS: AssistantTopic[] = [
  { text: '怎么写出高点击的商品标题', level: 'basic' },
  { text: '哪些长尾词适合我的类目', level: 'basic' },
  { text: '如何搭建更健康的流量结构', level: 'advanced' },
]

/**
 * 思考过程演绎步骤（前端模拟展示，不代表模型真实推理内容）。
 * 覆盖数据查询、交叉核对、指标推演与结论组织，正文开始后折叠为一行。
 */
const THINKING_STEPS = [
  '理解你的问题，明确分析目标',
  '检索店铺经营数据（成交 / 流量 / 转化）',
  '核对行业大盘与竞品表现',
  '进行指标推演与原因归因',
  '组织结论与落地方案',
]
const THINKING_STEP_INTERVAL = 420

interface ThinkingState {
  messageId: string
  /** 已展示到第几步（1 起步） */
  visible: number
  collapsed: boolean
}

/** 追问兜底：模型与后端补全都失败时仍给出可点击的下一步 */
const FALLBACK_FOLLOWUPS = ['具体该怎么落地执行？', '执行时要避开哪些坑？', '效果怎么衡量和复盘？']

/** 微信小程序全局函数：加载已在小程序后台添加的插件 */
declare const requirePlugin: (name: string) => any

function createId(): string {
  return `m_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`
}

/** 会话时间展示：今天显示时刻，昨天显示「昨天」，更早显示月-日 */
function formatSessionTime(timestamp: number): string {
  if (!timestamp) return ''
  const date = new Date(timestamp)
  const now = new Date()
  const pad = (value: number) => String(value).padStart(2, '0')
  if (date.toDateString() === now.toDateString()) {
    return `${pad(date.getHours())}:${pad(date.getMinutes())}`
  }
  const yesterday = new Date(now.getTime() - 86400000)
  if (date.toDateString() === yesterday.toDateString()) return '昨天'
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function buildRequestMessages(messages: ChatMessage[]): AssistantMessage[] {
  const usable = messages
    .filter((item) => !item.local && !item.error && item.content.trim())
    .slice(-HISTORY_WINDOW)
    .map((item) => ({ role: item.role, content: item.content.trim() }))
  return usable
}

/**
 * 首页 = AI 经营助手（2026-11-20）
 * 定位：豆包式对话入口，回答基于当前用户真实店铺数据；流式逐字输出。
 */
export default function HomePage() {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const [context, setContext] = useState<AssistantContext | null>(null)
  const [contextError, setContextError] = useState('')
  const [activeShopId, setActiveShopId] = useState('')
  const [shopMenuOpen, setShopMenuOpen] = useState(false)
  const [bottomAnchor, setBottomAnchor] = useState(0)
  const [sessions, setSessions] = useState<ChatSessionMeta[]>([])
  const [activeSessionId, setActiveSessionIdState] = useState('')
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [vizOpeningId, setVizOpeningId] = useState('')
  const [topics, setTopics] = useState<AssistantTopic[]>(FALLBACK_TOPICS)
  const [topicsLoading, setTopicsLoading] = useState(false)
  const [thinking, setThinking] = useState<ThinkingState | null>(null)
  const [voiceActive, setVoiceActive] = useState(false)
  /** 微信式输入模式切换：false = 文字输入，true = 按住说话（语音） */
  const [voiceMode, setVoiceMode] = useState(false)
  const [voiceHint, setVoiceHint] = useState('')
  const [voiceSeconds, setVoiceSeconds] = useState(0)
  const [voiceCancel, setVoiceCancel] = useState(false)

  const streamRef = useRef<AssistantStreamHandle | null>(null)
  /** 原始 SSE 累积（含 viz/sugg 块），用于最终解析与视图落库 */
  const rawRef = useRef('')
  /** 已播放的可见字符数（打字机进度） */
  const shownRef = useRef(0)
  const typingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const typingStartRef = useRef(0)
  const streamDoneRef = useRef(false)
  const thinkingTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const thinkingDoneRef = useRef(true)
  /** 后端在 done 事件下发的追问（模型漏输出时由后端补齐） */
  const serverSuggestionsRef = useRef<string[]>([])
  const voiceManagerRef = useRef<any>(null)
  const voiceHintTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const voiceTimerRef = useRef<ReturnType<typeof setInterval> | null>(null)
  const voiceStartYRef = useRef(0)
  const voiceCancelRef = useRef(false)
  const streamingRef = useRef(false)
  const sendMessageRef = useRef<((text: string) => void) | null>(null)
  const activeAssistantIdRef = useRef('')
  const messagesRef = useRef<ChatMessage[]>(messages)
  const sessionIdRef = useRef('')
  const vizOpeningRef = useRef(false)

  useEffect(() => {
    messagesRef.current = messages
  }, [messages])

  useEffect(() => {
    streamingRef.current = streaming
  }, [streaming])

  const switchSessionId = (id: string) => {
    sessionIdRef.current = id
    setActiveSessionIdState(id)
    setActiveSessionId(id)
  }

  /** 持久化到当前会话；新对话在首次写入时自动创建会话记录 */
  const persist = (list: ChatMessage[]) => {
    if (!list.length) return
    if (!sessionIdRef.current) {
      switchSessionId(createSessionId())
    }
    const updated = saveSessionMessages(sessionIdRef.current, list)
    setSessions(updated)
  }

  /** 汇总用户近期关注点：当前会话的提问 + 最近几个会话的标题 */
  const collectInterests = (sessionList: ChatSessionMeta[], current: ChatMessage[]): string[] => {
    const list: string[] = []
    current
      .filter((item) => item.role === 'user' && !item.local && item.content.trim())
      .slice(-4)
      .forEach((item) => list.push(item.content.trim()))
    sessionList.slice(0, 6).forEach((item) => {
      if (item.title && item.title !== '新对话') list.push(item.title)
    })
    return list.slice(0, 8)
  }

  /** 新建对话时由模型生成 3 个话题：2 个延续历史关注点 + 1 个拓展 */
  const refreshTopics = (sessionList: ChatSessionMeta[], currentMessages: ChatMessage[]) => {
    setTopicsLoading(true)
    fetchAssistantTopics(collectInterests(sessionList, currentMessages))
      .then((items) => {
        if (items.length >= 3) setTopics(items)
      })
      .catch(() => {
        // 生成失败保留兜底话题，不打断体验
      })
      .finally(() => setTopicsLoading(false))
  }

  const scrollToBottom = () => {
    setBottomAnchor((value) => value + 1)
  }

  /** 同步更新 ref 与 state：ref 作为唯一真源，避免在 setState updater 中做副作用 */
  const commitMessages = (next: ChatMessage[]) => {
    messagesRef.current = next
    setMessages(next)
  }

  const appendVisibleText = (assistantId: string, text: string) => {
    if (!text) return
    commitMessages(
      messagesRef.current.map((item) =>
        item.id === assistantId ? { ...item, content: item.content + text } : item,
      ),
    )
  }

  const clearTypingTimer = () => {
    if (typingTimerRef.current) {
      clearTimeout(typingTimerRef.current)
      typingTimerRef.current = null
    }
  }

  const clearThinkingTimer = () => {
    if (thinkingTimerRef.current) {
      clearTimeout(thinkingTimerRef.current)
      thinkingTimerRef.current = null
    }
  }

  const resetThinking = () => {
    clearThinkingTimer()
    thinkingDoneRef.current = true
    setThinking(null)
  }

  const toggleThinking = () => {
    setThinking((prev) => (prev ? { ...prev, collapsed: !prev.collapsed } : prev))
  }

  /** 思考过程演绎：逐条点亮步骤，走完折叠并启动正文逐字播放 */
  const runThinking = (assistantId: string) => {
    clearThinkingTimer()
    thinkingDoneRef.current = false
    setThinking({ messageId: assistantId, visible: 1, collapsed: false })

    let index = 1
    const step = () => {
      if (thinkingDoneRef.current) return
      index += 1
      if (index > THINKING_STEPS.length) {
        thinkingDoneRef.current = true
        setThinking((prev) =>
          prev && prev.messageId === assistantId
            ? { ...prev, visible: THINKING_STEPS.length, collapsed: true }
            : prev,
        )
        wakeTyping()
        return
      }
      setThinking((prev) => (prev && prev.messageId === assistantId ? { ...prev, visible: index } : prev))
      thinkingTimerRef.current = setTimeout(step, THINKING_STEP_INTERVAL)
    }
    thinkingTimerRef.current = setTimeout(step, THINKING_STEP_INTERVAL)
  }

  /** 收尾：用原始内容解析出视图与追问，正文落到完整可见文本 */
  const finishTyping = (assistantId: string) => {
    clearTypingTimer()
    clearThinkingTimer()
    thinkingDoneRef.current = true
    setThinking((prev) => (prev ? { ...prev, collapsed: true } : prev))
    const parsed = parseAssistantContent(rawRef.current)
    const vizId = parsed.views.length ? saveVizViews(parsed.views) : ''
    const suggestions = parsed.suggestions.length
      ? parsed.suggestions
      : serverSuggestionsRef.current.length
        ? serverSuggestionsRef.current
        : FALLBACK_FOLLOWUPS
    const nextList = messagesRef.current.map((item) => {
      if (item.id !== assistantId || item.error) return item
      return {
        ...item,
        content: parsed.text || item.content,
        vizId: vizId || item.vizId,
        suggestions,
      }
    })
    commitMessages(nextList)
    persist(nextList)
    streamDoneRef.current = false
    streamRef.current = null
    setStreaming(false)
  }

  /**
   * 打字机节奏：整段回答目标 7-10 秒播完（短回答按最大间隔自然加快）。
   * 只播放「可见文本」，viz/sugg 数据块不计入节奏，避免用户盯着一串 JSON 等。
   */
  const scheduleTyping = () => {
    clearTypingTimer()
    if (!thinkingDoneRef.current) return
    const assistantId = activeAssistantIdRef.current
    if (!assistantId) return

    const visible = parseAssistantContent(rawRef.current).text
    const remaining = visible.length - shownRef.current
    if (remaining <= 0) {
      if (streamDoneRef.current) finishTyping(assistantId)
      return
    }

    const elapsed = Date.now() - typingStartRef.current
    const target = Math.min(10000, Math.max(7000, visible.length * 80))
    const remainMs = Math.max(0, target - elapsed)
    const interval = Math.min(110, Math.max(30, remainMs / remaining))

    typingTimerRef.current = setTimeout(() => {
      typingTimerRef.current = null
      const latest = parseAssistantContent(rawRef.current).text
      if (shownRef.current < latest.length) {
        appendVisibleText(assistantId, latest.charAt(shownRef.current))
        shownRef.current += 1
        // 每 3 个字滚动一次，避免逐字触发滚动造成抖动
        if (shownRef.current % 3 === 0) scrollToBottom()
      }
      scheduleTyping()
    }, interval)
  }

  /** 有新内容到达时唤醒播放器（正在播放或思考未结束则不启动） */
  const wakeTyping = () => {
    if (typingTimerRef.current || !thinkingDoneRef.current) return
    const visible = parseAssistantContent(rawRef.current).text
    if (visible.length <= shownRef.current) return
    scheduleTyping()
  }

  const stopStream = () => {
    if (streamRef.current) {
      streamRef.current.abort()
      streamRef.current = null
    }
    clearThinkingTimer()
    thinkingDoneRef.current = true
    setThinking((prev) => (prev ? { ...prev, collapsed: true } : prev))
    streamDoneRef.current = true
    clearTypingTimer()
    finishTyping(activeAssistantIdRef.current)
  }

  const loadContext = async () => {
    try {
      const result = await fetchAssistantContext()
      setContext(result)
      setContextError('')
      setActiveShopId((prev) => {
        if (prev && result.shops.some((shop) => shop.id === prev)) return prev
        return result.activeShopId || result.primaryShopId || result.shops[0]?.id || ''
      })
    } catch (error) {
      const message = error instanceof Error ? error.message : 'AI 助手初始化失败'
      setContextError(message)
    }
  }

  useEffect(() => {
    const { sessions: list, activeId } = ensureSessions()
    setSessions(list)
    if (activeId) {
      switchSessionId(activeId)
      const loaded = loadSessionMessages(activeId)
      setMessages(loaded)
      messagesRef.current = loaded
    } else {
      // 首次使用（无历史会话）：直接让模型按电商通用方向生成话题
      refreshTopics(list, [])
    }
  }, [])

  useEffect(() => {
    loadContext()
  }, [])

  useDidShow(() => {
    // 无会话（被清理 / 热启动恢复到本页）时回到启动页重新走登录链路
    if (!currentAccessToken()) {
      Taro.reLaunch({ url: '/pages/launch/index' })
    }
  })

  useEffect(() => {
    return () => {
      if (typingTimerRef.current) clearTimeout(typingTimerRef.current)
      if (thinkingTimerRef.current) clearTimeout(thinkingTimerRef.current)
      if (voiceHintTimerRef.current) clearTimeout(voiceHintTimerRef.current)
      if (voiceManagerRef.current) {
        try {
          voiceManagerRef.current.stop()
        } catch {
          // ignore
        }
      }
      if (streamRef.current) streamRef.current.abort()
    }
  }, [])

  const sendMessage = (rawText: string, baseMessages?: ChatMessage[]) => {
    const text = rawText.trim()
    if (!text || streaming) return

    const base = baseMessages ?? messagesRef.current
    const userMessage: ChatMessage = { id: createId(), role: 'user', content: text }
    const assistantId = createId()
    activeAssistantIdRef.current = assistantId
    rawRef.current = ''
    shownRef.current = 0
    typingStartRef.current = Date.now()
    streamDoneRef.current = false
    serverSuggestionsRef.current = []
    clearTypingTimer()
    runThinking(assistantId)

    const next = [...base, userMessage, { id: assistantId, role: 'assistant' as const, content: '' }]
    commitMessages(next)
    persist(next)
    setInput('')
    setStreaming(true)
    scrollToBottom()

    const requestMessages = buildRequestMessages([...base, userMessage])
    streamRef.current = streamAssistantChat(
      { shopId: activeShopId || undefined, messages: requestMessages },
      {
        onDelta: (delta) => {
          rawRef.current += delta
          wakeTyping()
        },
        onDone: (serverSuggestions) => {
          serverSuggestionsRef.current = serverSuggestions
          streamDoneRef.current = true
          const visible = parseAssistantContent(rawRef.current).text
          if (visible.length > shownRef.current) {
            // 还有未播完的内容，交给打字机收尾
            scheduleTyping()
          } else {
            streamRef.current = null
            finishTyping(assistantId)
          }
        },
        onError: (message) => {
          clearTypingTimer()
          streamDoneRef.current = false
          streamRef.current = null
          setStreaming(false)
          const nextList = messagesRef.current.map((item) =>
            item.id === assistantId
              ? {
                  ...item,
                  content: item.content || message,
                  error: true,
                }
              : item,
          )
          commitMessages(nextList)
          persist(nextList)
        },
      },
    )
  }

  // 语音识别回调在首次渲染时注册，这里始终指向最新的 sendMessage（避免捕获旧店铺/旧状态）
  useEffect(() => {
    sendMessageRef.current = sendMessage
  })

  const retryLast = () => {
    const list = messagesRef.current
    let lastUserIndex = -1
    for (let index = list.length - 1; index >= 0; index -= 1) {
      if (list[index].role === 'user') {
        lastUserIndex = index
        break
      }
    }
    if (lastUserIndex < 0) return
    const text = list[lastUserIndex].content
    const kept = list.slice(0, lastUserIndex)
    commitMessages(kept)
    persist(kept)
    sendMessage(text, kept)
  }

  const handleSend = () => {
    if (streaming) return
    sendMessage(input)
  }

  const handleSuggestion = (text: string) => {
    if (streaming) return
    sendMessage(text)
  }

  const handleShopChange = (shopId: string) => {
    const shops = context?.shops ?? []
    const shop = shops.find((item) => item.id === shopId)
    setShopMenuOpen(false)
    if (!shop || shop.id === activeShopId) return
    setActiveShopId(shop.id)
    const note: ChatMessage = {
      id: createId(),
      role: 'assistant',
      content: `已切换到「${shop.name}」，接下来的回答会使用该店铺的数据。`,
      local: true,
    }
    const nextList = [...messagesRef.current, note]
    commitMessages(nextList)
    persist(nextList)
    scrollToBottom()
  }

  /** 打开可视化详情页：分包首次加载可能耗时，这里给出即时反馈并阻止重复点击 */
  const openViz = (vizId: string) => {
    if (vizOpeningRef.current) return
    vizOpeningRef.current = true
    setVizOpeningId(vizId)
    Taro.showLoading({ title: '正在打开', mask: true })
    Taro.navigateTo({
      url: `/package-report/pages/assistant-viz/index?vizId=${vizId}`,
      complete: () => {
        Taro.hideLoading()
        vizOpeningRef.current = false
        setVizOpeningId('')
      },
    })
  }

  const showVoiceHint = (message: string) => {
    setVoiceHint(message)
    if (voiceHintTimerRef.current) clearTimeout(voiceHintTimerRef.current)
    voiceHintTimerRef.current = setTimeout(() => setVoiceHint(''), 2600)
  }

  const clearVoiceTimer = () => {
    if (voiceTimerRef.current) {
      clearInterval(voiceTimerRef.current)
      voiceTimerRef.current = null
    }
  }

  const formatVoiceDuration = (seconds: number) => {
    const value = Math.max(0, Math.floor(seconds))
    return `${String(Math.floor(value / 60)).padStart(2, '0')}:${String(value % 60).padStart(2, '0')}`
  }

  /** 微信式切换：左侧图标点击，在文字输入 / 按住说话两种模式间切换 */
  const handleToggleVoiceMode = () => {
    if (voiceActive) return
    setVoiceMode((mode) => !mode)
  }

  /** 语音输入：语音模式下按住「按住 说话」录音，松开发送，上滑取消 */
  const initVoiceManager = () => {
    if (voiceManagerRef.current) return voiceManagerRef.current
    try {
      const plugin = requirePlugin('WechatSI')
      const manager = plugin.getRecordRecognitionManager()
      manager.onStart = () => {
        setVoiceActive(true)
        setVoiceSeconds(0)
        clearVoiceTimer()
        voiceTimerRef.current = setInterval(() => setVoiceSeconds((value) => value + 1), 1000)
      }
      manager.onRecognize = (res: any) => {
        const text = String(res?.result || '').trim()
        if (text) setInput(text)
      }
      manager.onStop = (res: any) => {
        clearVoiceTimer()
        setVoiceActive(false)
        setVoiceSeconds(0)
        if (voiceCancelRef.current) {
          voiceCancelRef.current = false
          setVoiceCancel(false)
          showVoiceHint('已取消')
          return
        }
        const text = String(res?.result || '').trim()
        if (!text) {
          showVoiceHint('没有听清，请再说一次')
          return
        }
        // 豆包式交互：识别完成直接提问；正在回答时先填入输入框
        if (streamingRef.current) {
          setInput(text)
          showVoiceHint('识别完成，等待当前回答结束')
          return
        }
        sendMessageRef.current?.(text)
      }
      manager.onError = (res: any) => {
        clearVoiceTimer()
        setVoiceActive(false)
        setVoiceSeconds(0)
        const message = String(res?.msg || '')
        if (/auth|permission|denied/i.test(message)) {
          showVoiceHint('需要录音权限，请在右上角设置中开启')
        } else {
          showVoiceHint('语音识别失败，请重试')
        }
      }
      voiceManagerRef.current = manager
      return manager
    } catch {
      return null
    }
  }

  const handleVoiceStart = (event: any) => {
    if (streaming) return
    const manager = initVoiceManager()
    if (!manager) {
      showVoiceHint('语音输入不可用，请先在小程序后台添加同声传译插件')
      return
    }
    const touch = event?.touches?.[0] || event?.changedTouches?.[0]
    voiceStartYRef.current = touch?.clientY || 0
    voiceCancelRef.current = false
    setVoiceCancel(false)
    setVoiceHint('')
    try {
      manager.start({ duration: 60000, lang: 'zh_CN' })
    } catch {
      showVoiceHint('录音启动失败，请重试')
    }
  }

  /** 手指上移超过 60px 进入取消态 */
  const handleVoiceMove = (event: any) => {
    const touch = event?.touches?.[0]
    if (!touch) return
    const cancel = voiceStartYRef.current - touch.clientY > 60
    if (cancel !== voiceCancelRef.current) {
      voiceCancelRef.current = cancel
      setVoiceCancel(cancel)
    }
  }

  const handleVoiceEnd = () => {
    clearVoiceTimer()
    const manager = voiceManagerRef.current
    if (!manager) return
    try {
      manager.stop()
    } catch {
      // ignore
    }
  }

  const resetToEmpty = () => {
    clearTypingTimer()
    resetThinking()
    rawRef.current = ''
    shownRef.current = 0
    streamDoneRef.current = false
    setMessages([])
    messagesRef.current = []
    switchSessionId('')
  }

  /** 新对话：当前内容已随发送/收尾持久化，这里切到空白会话并按历史兴趣重新生成话题 */
  const handleNewChat = () => {
    if (streaming) stopStream()
    setDrawerOpen(false)
    const historyMessages = messagesRef.current
    const sessionList = sessions
    resetToEmpty()
    scrollToBottom()
    refreshTopics(sessionList, historyMessages)
  }

  const handleSwitchSession = (id: string) => {
    setDrawerOpen(false)
    if (!id || id === sessionIdRef.current) return
    if (streaming) stopStream()
    resetThinking()
    switchSessionId(id)
    const loaded = loadSessionMessages(id)
    setMessages(loaded)
    messagesRef.current = loaded
    scrollToBottom()
  }

  const handleDeleteSession = (id: string) => {
    Taro.showModal({
      title: '删除对话',
      content: '删除后本机记录无法恢复，是否继续？',
      confirmText: '删除',
      confirmColor: '#b3202a',
      success: (result) => {
        if (!result.confirm) return
        if (id === sessionIdRef.current) stopStream()
        const next = deleteSession(id)
        setSessions(next)
        if (id === sessionIdRef.current) {
          const nextId = next[0]?.id || ''
          resetThinking()
          switchSessionId(nextId)
          const loaded = nextId ? loadSessionMessages(nextId) : []
          setMessages(loaded)
          messagesRef.current = loaded
        }
      },
    })
  }

  const handleClearAllSessions = () => {
    Taro.showModal({
      title: '清空全部对话',
      content: '所有往期对话将被删除且无法恢复，是否继续？',
      confirmText: '清空',
      confirmColor: '#b3202a',
      success: (result) => {
        if (!result.confirm) return
        stopStream()
        clearAllSessions()
        setSessions([])
        resetToEmpty()
        setDrawerOpen(false)
      },
    })
  }

  const shops = context?.shops ?? []
  const activeShop = shops.find((shop) => shop.id === activeShopId)
  const canSend = input.trim().length > 0 && !streaming
  const lastMessage = messages[messages.length - 1]

  return (
    <View className="home">
      <View className="home__header">
        <Image className="home__logo" src={logo96} mode="aspectFit" />
        <View className="home__brand">
          <Text className="home__brand-name">京策云图</Text>
          <Text className="home__brand-en">Datum Nebula</Text>
        </View>
        <View className="home__header-actions">
          <Text className="home__header-btn" onClick={() => setDrawerOpen(true)}>
            记录
          </Text>
          <View className="home__header-btn home__header-btn--primary" onClick={handleNewChat}>
            <View className="dn-ic dn-ic-plus home__plus-glyph" />
          </View>
        </View>
      </View>

      <View className="home__shopbar">
        {shops.length > 1 ? (
          <View className="home__shop" hoverClass="home__shop--tap" onClick={() => setShopMenuOpen((open) => !open)}>
            <Text className="home__shop-name">{activeShop?.name || '选择店铺'}</Text>
            <View
              className={`dn-ic dn-ic-caret-down home__shop-arrow-glyph ${
                shopMenuOpen ? 'home__shop-arrow-glyph--up' : ''
              }`}
            />
          </View>
        ) : (
          <Text className="home__shop-name home__shop-name--plain">{activeShop?.name || '未绑定店铺'}</Text>
        )}
      </View>

      {drawerOpen ? (
        <View className="home__drawer-mask" onClick={() => setDrawerOpen(false)}>
          <View className="home__drawer" onClick={(event: any) => event.stopPropagation()}>
            <View className="home__drawer-head">
              <Text className="home__drawer-title">往期对话</Text>
              <View className="home__drawer-new" onClick={handleNewChat}>
                <View className="dn-ic dn-ic-plus home__plus-glyph" />
                <Text>新对话</Text>
              </View>
            </View>
            <ScrollView className="home__drawer-list" scrollY>
              {sessions.length === 0 ? (
                <Text className="home__drawer-empty">暂无往期对话</Text>
              ) : (
                sessions.map((item) => (
                  <View
                    key={item.id}
                    className={`home__session ${item.id === activeSessionId ? 'home__session--active' : ''}`}
                    hoverClass="home__session--tap"
                    onClick={() => handleSwitchSession(item.id)}
                  >
                    <View className="home__session-main">
                      <Text className="home__session-title">{item.title}</Text>
                      <Text className="home__session-meta">
                        {formatSessionTime(item.updatedAt)} · {item.messageCount} 条
                      </Text>
                    </View>
                    <Text
                      className="home__session-del"
                      onClick={(event: any) => {
                        event.stopPropagation()
                        handleDeleteSession(item.id)
                      }}
                    >
                      删除
                    </Text>
                  </View>
                ))
              )}
            </ScrollView>
            {sessions.length > 0 ? (
              <Text className="home__drawer-clear" onClick={handleClearAllSessions}>
                清空全部对话
              </Text>
            ) : null}
          </View>
        </View>
      ) : null}

      {shopMenuOpen && shops.length > 0 ? (
        <View className="home__shop-menu">
          {shops.map((shop) => (
            <View
              key={shop.id}
              className={`home__shop-option ${shop.id === activeShopId ? 'home__shop-option--active' : ''}`}
              hoverClass="home__shop-option--tap"
              onClick={() => handleShopChange(shop.id)}
            >
              <Text className="home__shop-option-name">{shop.name}</Text>
              {shop.id === activeShopId ? <Text className="home__shop-option-check">当前</Text> : null}
            </View>
          ))}
        </View>
      ) : null}

      {contextError ? <View className="home__banner">{contextError}</View> : null}

      <ScrollView className="home__scroll" scrollY scrollIntoView={`bottom-${bottomAnchor}`} scrollWithAnimation>
        <View className="home__scroll-inner">
          {messages.length === 0 ? (
          <View className="home__welcome">
            <Text className="home__welcome-title">今天想了解店铺的什么？</Text>
            <Text className="home__welcome-sub">
              我会基于你的真实经营数据回答；数据未覆盖时会直接说明，不编造数值。
            </Text>
            <View className="home__chips">
              {topicsLoading
                ? [0, 1, 2].map((index) => <View key={index} className="home__chip home__chip--loading" />)
                : topics.map((item) => (
                    <View
                      key={item.text}
                      className="home__chip"
                      hoverClass="home__chip--tap"
                      onClick={() => handleSuggestion(item.text)}
                    >
                      <Text className="home__chip-text">{item.text}</Text>
                      {item.level === 'advanced' ? <Text className="home__chip-tag">进阶</Text> : null}
                    </View>
                  ))}
            </View>
            <Text className="home__model-note">京策云图AI混合模型</Text>
            {context && !context.hasData ? (
              <Text className="home__empty-data">
                当前店铺暂无已入库数据，可先在 Windows 客户端完成一次采集后再提问。
              </Text>
            ) : null}
          </View>
        ) : null}

        {messages.map((item) => {
          const parsed = item.role === 'assistant' ? parseAssistantContent(item.content) : null
          const displayText = parsed ? parsed.text : item.content
          const vizId = item.vizId || ''
          const followups =
            item.role === 'assistant' && item.id === lastMessage?.id && !streaming ? item.suggestions || [] : []
          return (
            <View key={item.id} className={`home__row home__row--${item.role}`} id={item.id}>
              {item.role === 'assistant' ? (
                <Image className="home__avatar" src={mascot128} mode="aspectFit" />
              ) : null}
              <View className={`home__bubble home__bubble--${item.role} ${item.error ? 'home__bubble--error' : ''}`}>
                {item.id === thinking?.messageId && thinking ? (
                  <View
                    className={`home__thinking ${thinking.collapsed ? 'home__thinking--collapsed' : ''}`}
                    onClick={toggleThinking}
                  >
                    {thinking.collapsed ? (
                      <Text className="home__thinking-summary">已完成思考 · {THINKING_STEPS.length} 步</Text>
                    ) : (
                      <View className="home__thinking-body">
                        <Text className="home__thinking-title">思考中</Text>
                        {THINKING_STEPS.slice(0, thinking.visible).map((stepText, stepIndex) => (
                          <View className="home__thinking-step" key={stepText}>
                          <View
                            className={`home__thinking-dot ${
                              stepIndex === thinking.visible - 1 ? 'home__thinking-dot--active' : ''
                            }`}
                          >
                            <View
                              className={`dn-ic home__thinking-glyph ${
                                stepIndex === thinking.visible - 1 ? 'dn-ic-loading home__spin' : 'dn-ic-check'
                              }`}
                            />
                          </View>
                            <Text className="home__thinking-text">{stepText}</Text>
                          </View>
                        ))}
                      </View>
                    )}
                  </View>
                ) : null}
                {displayText ? (
                  item.role === 'assistant' ? (
                    <Markdown content={displayText} />
                  ) : (
                    <Text className="home__text">{displayText}</Text>
                  )
                ) : item.id === lastMessage?.id && streaming && !(thinking && thinking.messageId === item.id) ? (
                  <View className="home__typing">
                    <View className="home__dot" />
                    <View className="home__dot home__dot--delay1" />
                    <View className="home__dot home__dot--delay2" />
                  </View>
                ) : null}
                {vizId ? (
                  <View
                    className={`home__viz ${vizOpeningId === vizId ? 'home__viz--loading' : ''}`}
                    hoverClass={vizOpeningId === vizId ? 'none' : 'home__viz--tap'}
                    onClick={() => openViz(vizId)}
                  >
                    <View
                      className={`dn-ic home__viz-glyph ${
                        vizOpeningId === vizId ? 'dn-ic-loading home__spin' : 'dn-ic-bar-chart'
                      }`}
                    />
                    <View className="home__viz-body">
                      <Text className="home__viz-title">
                        {vizOpeningId === vizId ? '正在打开…' : '查看数据图表'}
                      </Text>
                      <Text className="home__viz-sub">
                        {vizOpeningId === vizId ? '图表加载中，请稍候' : '趋势 · 占比 · 明细'}
                      </Text>
                    </View>
                    {vizOpeningId === vizId ? null : (
                      <View className="dn-ic dn-ic-right home__viz-arrow-glyph" />
                    )}
                  </View>
                ) : null}
                {followups.length ? (
                  <View className="home__followups">
                    {followups.map((question) => (
                      <View
                        key={question}
                        className="home__followup"
                        hoverClass="home__followup--tap"
                        onClick={() => sendMessage(question)}
                      >
                        <Text>{question}</Text>
                      </View>
                    ))}
                  </View>
                ) : null}
                {item.error ? (
                  <View className="home__retry" hoverClass="home__retry--tap" onClick={retryLast}>
                    重试
                  </View>
                ) : null}
              </View>
            </View>
          )
        })}
        <View id={`bottom-${bottomAnchor}`} className="home__anchor" />
        </View>
      </ScrollView>

      {voiceHint ? (
        <View className="home__voice-hint">
          <Text>{voiceHint}</Text>
        </View>
      ) : null}
      <View className="home__input-bar">
        <View
          className="home__toggle"
          hoverClass="home__toggle--tap"
          onClick={handleToggleVoiceMode}
        >
          {voiceMode ? (
            <View className="dn-ic dn-ic-keyboard home__toggle-glyph" />
          ) : (
            <View className="dn-ic dn-ic-audio home__toggle-glyph" />
          )}
        </View>
        {voiceMode ? (
          <View
            className={`home__voice-btn ${voiceActive ? 'home__voice-btn--recording' : ''} ${
              voiceCancel ? 'home__voice-btn--cancel' : ''
            } ${streaming ? 'home__voice-btn--disabled' : ''}`}
            onTouchStart={handleVoiceStart}
            onTouchMove={handleVoiceMove}
            onTouchEnd={handleVoiceEnd}
            onTouchCancel={handleVoiceEnd}
          >
            <Text>
              {voiceActive ? (voiceCancel ? '松开取消' : '松开发送') : streaming ? '回答生成中…' : '按住 说话'}
            </Text>
          </View>
        ) : (
          <Input
            className="home__input"
            value={input}
            placeholder="问点什么，比如：最近 7 天成交额为什么下降？"
            placeholderClass="home__placeholder"
            maxlength={500}
            adjustPosition
            cursorSpacing={24}
            confirmType="send"
            onInput={(event: any) => setInput(event.detail.value)}
            onConfirm={handleSend}
          />
        )}
        {streaming ? (
          <View className="home__send home__send--stop" onClick={stopStream}>
            <Text className="home__send-stop-icon" />
          </View>
        ) : (
          <View
            className={`home__send ${canSend ? '' : 'home__send--disabled'}`}
            hoverClass={canSend ? 'home__send--tap' : 'none'}
            onClick={handleSend}
          >
            <View className="dn-ic dn-ic-send home__send-glyph" />
          </View>
        )}
      </View>

      {voiceActive ? (
        <View className="home__voice-mask">
          <View className={`home__voice-panel ${voiceCancel ? 'home__voice-panel--cancel' : ''}`}>
            <View className="home__voice-wave">
              {[0, 1, 2, 3, 4].map((index) => (
                <View key={index} className={`home__voice-bar home__voice-bar--${index}`} />
              ))}
            </View>
            <Text className="home__voice-time">{formatVoiceDuration(voiceSeconds)}</Text>
            <Text className="home__voice-tip">{voiceCancel ? '松开取消' : '松开发送，上滑取消'}</Text>
          </View>
        </View>
      ) : null}
    </View>
  )
}
