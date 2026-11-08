/**
 * Dialog Shim —— 替代 @tauri-apps/plugin-dialog 的 open/save。
 *
 * 通过 vite alias 把对该插件的 import 重定向到本文件。
 * Web 端：
 *   - open()：用隐藏 <input type="file"> 触发选择，返回伪路径或文件信息
 *   - save()：返回固定的下载文件名（实际下载交给浏览器 Blob+<a download>）
 *
 * 注意：Web 端不再有"系统文件路径"概念，老代码若拿到的"路径"再传回后端
 * 让 Tauri 读盘会失败 —— 这正是计划里把"选择文件夹"改造成"上传文件"的
 * 原因。其它使用 dialog 的非关键路径直接返回占位字符串保证不阻塞。
 */

export interface OpenDialogOptions {
  multiple?: boolean;
  directory?: boolean;
  defaultPath?: string;
  title?: string;
  filters?: { name: string; extensions: string[] }[];
  recursive?: boolean;
}

export interface SaveDialogOptions {
  defaultPath?: string;
  title?: string;
  filters?: { name: string; extensions: string[] }[];
}

function buildAcceptFromFilters(
  filters?: { name: string; extensions: string[] }[]
): string {
  if (!filters || filters.length === 0) return "";
  const exts = new Set<string>();
  for (const f of filters) {
    for (const ext of f.extensions) {
      exts.add(ext.startsWith(".") ? ext : `.${ext}`);
    }
  }
  return Array.from(exts).join(",");
}

/**
 * 模拟 Tauri 的 open dialog。
 * - directory=true：用 webkitdirectory 选目录，返回选中目录的占位字符串
 *   （Web 版应当避免使用文件夹选择；调用方需要走上传 API 替代）
 * - 其它：用 <input type="file"> 选文件，返回文件名（或 null）
 */
export async function open(
  options: OpenDialogOptions = {}
): Promise<string | string[] | null> {
  return new Promise((resolve) => {
    if (typeof document === "undefined") {
      resolve(null);
      return;
    }
    const input = document.createElement("input");
    input.type = "file";
    input.style.display = "none";
    if (options.multiple) input.multiple = true;
    if (options.directory) {
      // 非标准属性，但主流 chromium / webkit 浏览器支持
      (input as any).webkitdirectory = true;
      (input as any).directory = true;
    }
    const accept = buildAcceptFromFilters(options.filters);
    if (accept) input.accept = accept;

    let settled = false;
    const finish = (val: string | string[] | null) => {
      if (settled) return;
      settled = true;
      try {
        document.body.removeChild(input);
      } catch {
        // ignore
      }
      resolve(val);
    };

    input.onchange = () => {
      const files = input.files;
      if (!files || files.length === 0) {
        finish(null);
        return;
      }
      const names: string[] = [];
      for (let i = 0; i < files.length; i++) {
        // webkitRelativePath 在 directory 模式下包含相对路径；否则用 name
        const f = files[i];
        names.push((f as any).webkitRelativePath || f.name);
      }
      finish(options.multiple || options.directory ? names : names[0]);
    };
    // 用户取消：focus 回来仍未 change，约 300ms 后判定取消
    input.oncancel = () => finish(null);

    document.body.appendChild(input);
    input.click();
  });
}

/**
 * 模拟 save dialog。Web 端无系统保存框，仅返回一个建议文件名。
 * 真正的下载请用 Blob + URL.createObjectURL + <a download>。
 */
export async function save(options: SaveDialogOptions = {}): Promise<string | null> {
  if (options.defaultPath) return options.defaultPath;
  if (options.filters && options.filters.length > 0) {
    const ext = options.filters[0].extensions[0] || "txt";
    return `download.${ext}`;
  }
  return "download";
}

export async function ask(
  message: string,
  _opts?: { title?: string; type?: "info" | "warning" | "error" }
): Promise<boolean> {
  if (typeof window === "undefined") return false;
  return window.confirm(message);
}

export async function confirm(
  message: string,
  _opts?: { title?: string; type?: "info" | "warning" | "error" }
): Promise<boolean> {
  return ask(message);
}

export async function message(
  msg: string,
  _opts?: { title?: string; type?: "info" | "warning" | "error" }
): Promise<void> {
  if (typeof window !== "undefined") {
    window.alert(msg);
  }
}

export default { open, save, ask, confirm, message };
