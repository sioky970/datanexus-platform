/**
 * 配置 KV handler
 *
 *  - db_get_config({ key })           → string | null
 *  - db_set_config({ key, value })    → void
 *
 * 与 Tauri 端 lib.rs::db_get_config/db_set_config 完全对齐。
 */
import type { CmdHandler, HandlerMap } from "../routes/cmd.js";
import { getConfig, setConfig } from "../lib/db.js";

const dbGetConfig: CmdHandler = async (args) => {
  const key = String(args?.key ?? "");
  if (!key) throw "缺少参数：key";
  return getConfig(key);
};

const dbSetConfig: CmdHandler = async (args) => {
  const key = String(args?.key ?? "");
  if (!key) throw "缺少参数：key";
  const value = String(args?.value ?? "");
  setConfig(key, value);
  return null;
};

export const handlers: HandlerMap = {
  db_get_config: dbGetConfig,
  db_set_config: dbSetConfig,
};
