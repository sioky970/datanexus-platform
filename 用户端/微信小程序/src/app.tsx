import type { PropsWithChildren } from 'react'
import { useLaunch } from '@tarojs/taro'
import { useSessionStore } from './stores/session'
import './app.scss'

function App({ children }: PropsWithChildren) {
  useLaunch(() => {
    // 热启动可能直接恢复到 tabBar 页而不经过启动页，这里先恢复本地会话，
    // 后续接口鉴权与刷新由请求层负责，避免出现「已登录但页面显示空账号」。
    useSessionStore.getState().hydrate()
  })

  return children
}

export default App
