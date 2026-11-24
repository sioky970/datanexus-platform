import { defineConfig, type UserConfigExport } from '@tarojs/cli'
import devConfig from './dev'
import prodConfig from './prod'

// Taro 4 + webpack5；仅编译微信小程序（weapp）
export default defineConfig<'webpack5'>(async (merge) => {
  const baseConfig: UserConfigExport<'webpack5'> = {
    projectName: 'datanexus-wx',
    date: '2026-11-19',
    designWidth: 750,
    deviceRatio: {
      640: 2.34 / 2,
      750: 1,
      375: 2,
      828: 1.81 / 2,
    },
    sourceRoot: 'src',
    outputRoot: 'dist',
    plugins: [],
    defineConstants: {},
    copy: {
      // 小程序 sitemap / 深色模式配色清单需随产物落在 dist 根目录（Taro 不会自动搬运）
      patterns: [
        { from: 'src/sitemap.json', to: 'dist/sitemap.json' },
        { from: 'src/theme.json', to: 'dist/theme.json' },
      ],
      options: {},
    },
    framework: 'react',
    compiler: {
      type: 'webpack5',
      // 关闭依赖预编译：包体统计更接近真实产物，也避免 node_modules 变更后缓存失真
      prebundle: { enable: false },
    },
    cache: {
      enable: false,
    },
    mini: {
      postcss: {
        pxtransform: {
          enable: true,
          config: {},
        },
        cssModules: {
          enable: false,
        },
      },
    },
  }

  if (process.env.NODE_ENV === 'development') {
    return merge({}, baseConfig, devConfig)
  }
  return merge({}, baseConfig, prodConfig)
})
