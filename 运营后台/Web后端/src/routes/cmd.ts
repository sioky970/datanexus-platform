/**
 * 命令分发路由
 *
 * POST /api/cmd/:name
 *  - 对应前端 invoke(name, args) 的转发
 *  - body 即 args 对象
 *  - 成功返回 { result: ... }
 *  - 失败返回 { __error: string }（HTTP 200 也可），shim 会抛出
 *
 * 命令注册：在各 handler 模块导出 record，本文件聚合后查表分发。
 * 未注册的命令默认走 stub（friendly error）。
 */
import { Router, type Request, type Response } from "express";
import * as dbHandlers from "../handlers/db.js";
import * as configHandlers from "../handlers/config.js";
import * as aiHandlers from "../handlers/ai.js";
import * as exportHandlers from "../handlers/export.js";
import * as adminHandlers from "../handlers/admin.js";
import * as stubHandlers from "../handlers/stub.js";

export type CmdHandler = (args: any, req: Request) => any | Promise<any>;
export type HandlerMap = Record<string, CmdHandler>;

// 汇总各模块导出的命令
const handlerTable: HandlerMap = {
  ...stubHandlers.handlers, // 先注册 stub 兜底命令
  ...dbHandlers.handlers,
  ...configHandlers.handlers,
  ...exportHandlers.handlers,
  ...adminHandlers.handlers,
  ...aiHandlers.handlers, // ai 在最后注册以便覆盖 stub 中同名
};

const router = Router();

router.post("/cmd/:name", async (req: Request, res: Response) => {
  const name = req.params.name;
  const args = (req.body && typeof req.body === "object") ? req.body : {};

  const handler = handlerTable[name];
  if (!handler) {
    res.status(200).json({
      __error: `命令未实现：${name}（Web 版可能不支持此功能，请使用 Windows 客户端）`,
    });
    return;
  }

  try {
    const result = await handler(args, req);
    res.status(200).json({ result: result ?? null });
  } catch (err: any) {
    // 把 Tauri 风格 throw string 也兜住
    const msg =
      typeof err === "string"
        ? err
        : err?.message
        ? String(err.message)
        : JSON.stringify(err);
    res.status(200).json({ __error: msg });
    if (process.env.NODE_ENV !== "production") {
      console.error(`[cmd] ${name} 失败:`, err);
    }
  }
});

// 调试：列出所有已注册命令
router.get("/cmd", (_req, res) => {
  res.json({ result: Object.keys(handlerTable).sort() });
});

export default router;
