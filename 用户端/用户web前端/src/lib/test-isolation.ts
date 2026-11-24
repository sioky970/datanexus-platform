/**
 * 测试版隔离（2026-11-24）
 *
 * 背景：测试版前端部署在同一域名的 /test/ 子路径下，与正式版**同源**。
 * 浏览器 localStorage / sessionStorage 按源隔离，同源即共享 —— 如果不做处理，
 * 在测试版登录会直接覆盖正式版的 datanexus-token / datanexus-user / datanexus_shop_id，
 * 用户回到正式版就被踢下线、店铺选择也变了。这是本方案唯一会真影响现网用户的点。
 *
 * 做法：只在测试版构建下，把 window.localStorage / window.sessionStorage
 * 替换为「带命名空间前缀」的代理，所有读写自动落到 __dnx_test__: 前缀下。
 * 业务代码里 60+ 处 localStorage 调用一行都不用改，也不存在漏改某个 key 的风险。
 *
 * 正式版构建下本模块是空操作（IS_TEST=false 直接 return），线上行为零变化。
 */

import { IS_TEST, SHARE_STORAGE, STORAGE_NS } from "./build-env";

/** 用前缀把原生 Storage 包一层：对外看起来仍是标准 Storage 接口 */
function withNamespace(store: Storage, ns: string): Storage {
  const ownKeys = (): string[] => {
    const out: string[] = [];
    for (let i = 0; i < store.length; i += 1) {
      const k = store.key(i);
      if (k !== null && k.startsWith(ns)) out.push(k.slice(ns.length));
    }
    return out;
  };

  const wrapper = {
    getItem: (key: string): string | null => store.getItem(ns + key),
    setItem: (key: string, value: string): void => store.setItem(ns + key, String(value)),
    removeItem: (key: string): void => store.removeItem(ns + key),
    // 只清本命名空间的键，绝不触碰正式版数据
    clear: (): void => {
      ownKeys().forEach((k) => store.removeItem(ns + k));
    },
    key: (index: number): string | null => ownKeys()[index] ?? null,
    get length(): number {
      return ownKeys().length;
    },
  };

  return wrapper as unknown as Storage;
}

let installed = false;

/**
 * 安装测试版隔离（幂等）。模块被 import 时会自动调用一次 —— 因为 ES 模块的
 * import 会被提升，只有放在模块顶层执行才能保证早于业务模块读取 localStorage。
 */
export function installTestIsolation(): void {
  // SHARE_STORAGE=1 时主动放弃隔离：测试版与正式版共用登录态（会互相覆盖），
  // 只适合"少登录一次"的临时验收，不要用在对外暴露的测试入口上。
  if (!IS_TEST || SHARE_STORAGE || installed) return;
  installed = true;

  try {
    const rawLocal = window.localStorage;
    const rawSession = window.sessionStorage;
    const local = withNamespace(rawLocal, STORAGE_NS);
    const session = withNamespace(rawSession, STORAGE_NS);

    Object.defineProperty(window, "localStorage", {
      configurable: true,
      get: () => local,
    });
    Object.defineProperty(window, "sessionStorage", {
      configurable: true,
      get: () => session,
    });

    // 标签页标题加前缀，避免开了一堆标签分不清测试版 / 正式版
    document.title = `[测试版] ${document.title}`;
  } catch (err) {
    // 极端情况（浏览器禁止改写 Storage）下退化为不隔离，但要让开发者知道
    console.warn("[test-isolation] 存储命名空间安装失败", err);
  }
}

// 导入即安装：ES 模块按 import 顺序求值，此处执行早于 App 及所有业务模块
installTestIsolation();
