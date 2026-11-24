export default defineAppConfig({
  pages: [
    // 主包：启动 / 登录绑定 / tabBar 首页 / 我的（登录基础设施必须最快可用，不进分包）
    'pages/launch/index',
    'pages/home/index',
    'pages/mine/index',
    'pages/bind/index',
  ],
  subPackages: [
    {
      // 报告与图表：图表运行时（Canvas 2D）只允许出现在此分包，主包不引图表依赖
      root: 'package-report',
      name: 'report',
      pages: ['pages/chart-demo/index', 'pages/assistant-viz/index'],
    },
    {
      // 行业数据 / 市场指数（业务范围待确认，先保留分包与占位页）
      root: 'package-industry',
      name: 'industry',
      pages: ['pages/index/index'],
    },
    {
      // 低频信息页：关于、隐私政策
      root: 'package-misc',
      name: 'misc',
      pages: ['pages/about/index', 'pages/privacy/index'],
    },
  ],
  window: {
    // 颜色取 theme.json 变量：深浅色随系统切换，且首屏底色在 JS 执行前即为主题色
    backgroundTextStyle: '@bgTxtStyle',
    backgroundColor: '@bgColor',
    backgroundColorTop: '@bgColor',
    backgroundColorBottom: '@bgColor',
    navigationBarBackgroundColor: '@navBgColor',
    navigationBarTitleText: '京策云图',
    navigationBarTextStyle: '@navTxtStyle',
  },
  tabBar: {
    color: '@tabBarColor',
    selectedColor: '@tabBarSelectedColor',
    backgroundColor: '@tabBarBgColor',
    // 运行时由 theme.json 的 light/dark 分别给值；TS 类型仅接受 white/black，故用断言保留主题变量
    borderStyle: '@tabBarBorderStyle' as unknown as 'white',
    list: [
      {
        pagePath: 'pages/home/index',
        text: '首页',
        iconPath: 'assets/tabbar/tab-home.png',
        selectedIconPath: 'assets/tabbar/tab-home-active.png',
      },
      {
        pagePath: 'pages/mine/index',
        text: '我的',
        iconPath: 'assets/tabbar/tab-mine.png',
        selectedIconPath: 'assets/tabbar/tab-mine-active.png',
      },
    ],
  },
  preloadRule: {
    // 首页空闲时预下载报告分包（微信默认仅在 Wi-Fi 下预下载）
    'pages/home/index': {
      network: 'wifi',
      packages: ['package-report'],
    },
  },
  plugins: {
    // 微信官方「同声传译」插件：首页语音输入（录音转文字），使用前需在小程序后台
    // 「设置 - 第三方设置 - 插件管理」添加该插件，否则 requirePlugin 会失败（前端已容错）。
    WechatSI: {
      version: '0.3.5',
      provider: 'wx069ba97219f66d99',
    },
  },
  darkmode: true,
  themeLocation: 'theme.json',
  lazyCodeLoading: 'requiredComponents',
  style: 'v2',
  sitemapLocation: 'sitemap.json',
})
