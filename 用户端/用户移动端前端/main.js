import App from './App'

// #ifndef VUE3
import Vue from 'vue'
import './uni.promisify.adaptor'
Vue.config.productionTip = false
App.mpType = 'app'
const app = new Vue({
  ...App
})
app.$mount()
// #endif

// #ifdef VUE3
import { createSSRApp } from 'vue'

// IconPark 图标库
import {
  ChartLine,
  Target,
  TrendingDown,
  Search,
  Microphone,
  Send,
  Keyboard,
  Message,
  Close
} from '@icon-park/vue-next'

// 自定义组件
import CustomTabbar from './components/custom-tabbar/custom-tabbar.vue'

export function createApp() {
  const app = createSSRApp(App)
  
  // 注册 IconPark 图标组件
  app.component('IconChart', ChartLine)
  app.component('IconTarget', Target)
  app.component('IconTrendDown', TrendingDown)
  app.component('IconSearch', Search)
  app.component('IconMicrophone', Microphone)
  app.component('IconSend', Send)
  app.component('IconKeyboard', Keyboard)
  app.component('IconMessage', Message)
  app.component('IconClose', Close)
  
  // 注册自定义组件
  app.component('CustomTabbar', CustomTabbar)
  
  return {
    app
  }
}
// #endif