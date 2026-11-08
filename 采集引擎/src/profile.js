// =====================================================================
// profile.js 京东登录态 profile 目录管理
// ---------------------------------------------------------------------
// 每个账号一个 persistent profile 目录 /data/profiles/<账号>/，由
// Playwright 落盘 cookie/localStorage，实现登录态持久化与按账号隔离
// （AGENTS.md 服务器方案要点①）。采集结果另存 <账号>/collect_results/。
// =====================================================================

import fs from 'node:fs';
import path from 'node:path';
import { cfg } from './config.js';

// 账号标识仅允许安全字符，避免路径注入
export function accountDir(account) {
  const safe = String(account || '').replace(/[^A-Za-z0-9._-]/g, '_');
  return path.join(cfg.profilesDir, safe);
}

export function loginMetaPath(account) {
  return path.join(accountDir(account), 'login-meta.json');
}

export function writeLoginMeta(account, meta) {
  const dir = accountDir(account);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(loginMetaPath(account), JSON.stringify(meta, null, 2), 'utf8');
}

export function readLoginMeta(account) {
  try {
    return JSON.parse(fs.readFileSync(loginMetaPath(account), 'utf8'));
  } catch (e) {
    return null;
  }
}

// 采集结果落盘目录（供排障回溯）
export function collectResultsDir(account) {
  const dir = path.join(accountDir(account), 'collect_results');
  fs.mkdirSync(dir, { recursive: true });
  return dir;
}

// 浏览器运行模式持久化文件（全局，非按账号）：/data/profiles/mode.json
export function modeFilePath() {
  return path.join(cfg.profilesDir, 'mode.json');
}

export function readModeFile() {
  try {
    const raw = JSON.parse(fs.readFileSync(modeFilePath(), 'utf8'));
    if (typeof raw.headless === 'boolean') return raw.headless;
  } catch (e) { /* 无文件/损坏则返回 null */ }
  return null;
}

export function writeModeFile(headless) {
  fs.mkdirSync(cfg.profilesDir, { recursive: true });
  fs.writeFileSync(modeFilePath(), JSON.stringify({ headless: !!headless, updatedAt: new Date().toISOString() }, null, 2), 'utf8');
}

// 删除账号 profile（退出登录时清理）
export function removeAccountDir(account) {
  const dir = accountDir(account);
  if (fs.existsSync(dir)) {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

// ---------------------------------------------------------------------
// 多 cookie 环境管理（多账号切换采集）
// 环境 = 一个账号标识 + 独立 profile 目录 + 独立登录态 meta
// （login-meta.json）。profile 目录天然按账号隔离，环境切换即改变
// 当前活跃 jd.account，新会话以 accountDir(jd.account) 为 profile。
// =====================================================================

// 环境列表扫描时需排除的系统目录/文件（/data/profiles 下非账号数据）
// collect_results 为采集结果落盘目录（账号内），冗余排除以防顶层误建
const ENV_SYSTEM_NAMES = new Set(['.debug', '.registry', 'mode.json', 'collect_results']);

// 校验 + 规范化账号标识；非法则抛出
export function assertValidAccount(account) {
  const a = String(account || '').trim();
  if (!a) throw new Error('账号标识不能为空');
  if (a.startsWith('.')) throw new Error('账号标识不能以 . 开头（该前缀保留给系统目录）');
  if (/[^A-Za-z0-9._-]/.test(a)) {
    throw new Error('账号标识仅允许字母/数字/._- 字符');
  }
  return a;
}

// 列出所有环境账号目录（排除 .debug/.registry/mode.json 及所有点开头条目）
export function listAccounts() {
  if (!fs.existsSync(cfg.profilesDir)) return [];
  return fs
    .readdirSync(cfg.profilesDir, { withFileTypes: true })
    .filter((e) => e.isDirectory() && !ENV_SYSTEM_NAMES.has(e.name) && !e.name.startsWith('.'))
    .map((e) => e.name)
    .sort();
}

// 环境列表：账号 + 登录态 meta（login-meta.json）
export function listEnvironments() {
  return listAccounts().map((account) => {
    const meta = readLoginMeta(account) || {};
    return {
      account,
      loginAt: meta.loginAt || null,
      state: meta.state || '',
      ok: !!meta.ok,
      shopId: meta.shopId || '',
      merchantId: meta.merchantId || '',
      // 店铺名称：京麦「店铺信息」页提取（无头浏览器实采值，非平台存储店铺名）
      shopName: meta.shopName || '',
      // 公司主体名称（同上，来自京麦店铺信息页）
      companyName: meta.companyName || '',
      // 店铺身份提取失败原因（非空表示登录态有效但未取到店铺名/店铺ID，
      // 供登录页显式提示，不再静默留空）
      identityError: meta.identityError || '',
      // 账号类型（自营供应商 vc / POP 商家 pop，来源：京麦首页 + 商智顶栏身份 chip）
      accountType: meta.accountType || '',
      // 自营（VC）账号绑定的自营店铺清单 [{id,name,category,type,status}]，
      // 供绑定页多店铺选择（POP 账号为空，用 shopId/merchantId 单店铺口径）
      shops: Array.isArray(meta.shops) ? meta.shops : [],
      accountTypeError: meta.accountTypeError || '',
      // 店铺自身类目（品类）：商智行业大盘页类目控件默认值实采（如「电脑、办公 > 办公设备 > 塑封机/塑封膜」），
      // 平台未设置行业/细分行业时，经用户同意可直接录入
      shopCategoryPath: meta.shopCategoryPath || '',
    };
  });
}

// 创建环境（建独立 cookie profile 目录）；已存在则幂等
export function createEnvironment(account) {
  const safe = assertValidAccount(account);
  const dir = accountDir(safe);
  const exists = fs.existsSync(dir);
  fs.mkdirSync(dir, { recursive: true });
  return { account: safe, path: dir, created: !exists };
}

// 删除环境（清空其 cookie profile 目录与登录态），复用 removeAccountDir
export function removeEnvironment(account) {
  const safe = assertValidAccount(account);
  removeAccountDir(safe);
  return { account: safe, removed: true };
}
