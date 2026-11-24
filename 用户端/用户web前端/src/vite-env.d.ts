/// <reference types="vite/client" />

/** 构建标识，由 vite.config.ts 的 define 注入（每次 build 唯一，用于前端版本更新检测） */
declare const __APP_BUILD_ID__: string;
