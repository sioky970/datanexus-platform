/// <reference types="@tarojs/taro" />

declare module '*.png'
declare module '*.gif'
declare module '*.jpg'
declare module '*.jpeg'
declare module '*.svg'
declare module '*.css'
declare module '*.less'
declare module '*.scss'
declare module '*.sass'
declare module '*.styl'

declare namespace NodeJS {
  interface ProcessEnv {
    TARO_ENV: 'weapp' | 'swan' | 'alipay' | 'h5' | 'rn' | 'tt' | 'quickapp' | 'qq' | 'jd'
    WX_API_BASE?: string
    WX_USE_MOCK?: string
  }
}

/** 编译期注入：接口基地址（config/dev.ts / config/prod.ts 的 defineConstants） */
declare const WX_API_BASE: string
/** 编译期注入：是否启用 mock 登录层 */
declare const WX_USE_MOCK: boolean
/** 编译期注入：构建环境 */
declare const WX_BUILD_ENV: 'development' | 'production'
