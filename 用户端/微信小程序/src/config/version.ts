/** 小程序版本号（发布前按仓库规范更新：V<大版本>-YYYYMMDD-XNNN） */
export const APP_VERSION = 'V1-20261121-F022'

/** 构建环境（编译期注入） */
export const BUILD_ENV: 'development' | 'production' = WX_BUILD_ENV

/** 是否处于 mock 登录层（开发调试入口据此显隐，生产构建恒为 false） */
export const MOCK_MODE: boolean = typeof WX_USE_MOCK !== 'undefined' && WX_USE_MOCK === true
