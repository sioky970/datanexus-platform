// =====================================================================
// config.js · 客户端采集 sidecar 配置
// ---------------------------------------------------------------------
// 采集参数（京东页面地址、分页/滚动/等待/超时等）统一取自采集引擎真源
// （engine/config.js，env 驱动），本文件只补充 sidecar 侧独有配置：
//   SIDECAR_PORT      本地 HTTP 监听端口（缺省/0 = 由系统分配空闲端口）
//   SIDECAR_TOKEN     本地 HTTP 鉴权 token（由 Tauri 主程序生成注入，必填）
//   SIDECAR_DATA_DIR  本地数据根目录（可选）
//   SIDECAR_DEV       置为 1 时进入开发模式（注册 /browser/* 调试接口）
//   SIDECAR_DEBUG_DIR 调试产物目录（可选，默认 <sidecar>/.debug）
//   PROFILES_DIR      京东登录态 profile 根目录（由 Tauri 主程序注入用户数据目录）
//   PLATFORM_BASE_URL 平台后端地址（由 Tauri 主程序注入）
//   PLATFORM_TOKEN    商户 token（由 Tauri 主程序注入；刷新后可经 POST /token 推送）
//   IDLE_HIBERNATE_MS 浏览器空闲休眠毫秒数（客户端默认 0 = 禁用）
//
// 客户端与服务器的运行形态差异：
//   服务器 —— headless:true，reportChannel=headless（serverApiKey 通道）
//   客户端 —— headless:false 真窗口，reportChannel=merchant（商户 token 通道）
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { cfg as engineCfg } from '../engine/config.js';

const here = path.dirname(fileURLToPath(import.meta.url));

// 版本取自 package.json，与服务器采集服务的版本台账相互独立
const pkg = JSON.parse(fs.readFileSync(path.resolve(here, '..', 'package.json'), 'utf8'));
export const APP_VERSION = pkg.version;

function resolveProfilesDir() {
  const raw = process.env.PROFILES_DIR;
  if (raw && raw.trim()) return path.resolve(raw.trim());
  // 兜底：落到用户数据目录，避免误用服务器的 /data/profiles
  const base = process.env.APPDATA || process.env.LOCALAPPDATA || process.cwd();
  return path.join(base, 'com.datanexus.app', 'jd-profiles');
}

// ⚠️ 关键：引擎模块（platform_api / report / jdlogin / profile 等）读取的是**引擎侧导出的
// 同一个 cfg 对象**。此处若用「展开后覆盖」（{ ...engineCfg, xxx }）只会改到本文件导出的
// 副本，引擎读到的仍是原值——表现为「sidecar 配了 merchant 通道，但采集仍走服务器通道，
// 报错『未注册接主（缺少 serverApiKey）』」。
// 因此必须**就地改写同一个对象**，引擎模块才看得到（与 main.js 处理 runtime.headless 同理）。
Object.assign(engineCfg, {
  // 客户端上报通道：商户 token 直连平台商户接口，归属由服务端从 token 解析；
  // 绝不使用服务器专用的 serverApiKey 通道（该凭据不下发客户端）。
  // 仍允许经环境变量显式覆盖（运维排障用）。
  reportChannel: process.env.REPORT_CHANNEL || 'merchant',
  // 客户端固定真窗口：扫码登录与采集过程对用户可见
  headless: false,
  profilesDir: resolveProfilesDir(),
  // 客户端禁用浏览器空闲休眠：桌面场景下浏览器窗口是用户的工作界面，
  // 且主程序退出时会统一停止 sidecar，无需为省内存自动关窗（0 = 禁用）
  idleHibernateMs: Number(process.env.IDLE_HIBERNATE_MS || 0),
});

// 引擎 cfg 就地扩写 sidecar 独有字段后直接复用（避免再产生第二个副本）。
// 注意 sidecar 自身 HTTP 端口用 sidecarPort，不覆盖引擎的 cfg.port（那是采集服务端口）。
export const cfg = Object.assign(engineCfg, {
  sidecarPort: Number(process.env.SIDECAR_PORT || 0),
  token: process.env.SIDECAR_TOKEN || '',
  dataDir: process.env.SIDECAR_DATA_DIR ? path.resolve(process.env.SIDECAR_DATA_DIR) : null,
  // 开发模式：注册 /browser/* 调试接口（含 eval）。生产路径不设该变量，接口不存在。
  dev: process.env.SIDECAR_DEV === '1',
  debugDir: process.env.SIDECAR_DEBUG_DIR
    ? path.resolve(process.env.SIDECAR_DEBUG_DIR)
    : path.resolve(here, '..', '.debug'),
  // 京东账号标识（决定 profile 目录：PROFILES_DIR/<account>）。
  // 客户端一台机器一个京东登录环境；由 Tauri 主程序注入 SIDECAR_ACCOUNT（形如 u_<userId>），
  // 保证同一机器上不同平台账号的京东登录态物理隔离。
  jdAccount: process.env.SIDECAR_ACCOUNT || 'default',
});
