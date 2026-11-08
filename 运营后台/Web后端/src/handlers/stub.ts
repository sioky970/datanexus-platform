/**
 * Stub 处理器
 *
 * 作用：保留少量客户端独有命令的兼容占位。
 *
 * 采集、浏览器自动化与守护进程相关业务已经下线，不再在 Web 后端注册
 * 具体命令名；旧客户端若直接调用，应按未知命令或下线能力处理。
 *
 * 命令清单参考 Windows客户端/src-tauri/src/lib.rs 的 generate_handler! 列表。
 */
import type { CmdHandler, HandlerMap } from "../routes/cmd.js";

const WEB_UNSUPPORTED =
  "采集与浏览器自动化相关业务已下线，请改用资料上传、识别确认与数据入库流程";

const reject: CmdHandler = async () => {
  throw WEB_UNSUPPORTED;
};

// 一个简单 greet 保留响应，供前端探测后端连通
const greet: CmdHandler = async (args: any) => {
  const name = args?.name ?? "Web 用户";
  return `你好，${name}！欢迎使用数联千机 Web 版。`;
};

const stubCommands = [
  "check_shop_info",
  "bring_app_to_front",
  "import_products_excel",
];

export const handlers: HandlerMap = {
  greet,
  ...Object.fromEntries(stubCommands.map((c) => [c, reject])),
};
