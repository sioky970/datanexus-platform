/**
 * 数联千机 Web 后端入口
 *
 * 端口：3000（前端 vite dev 通过 proxy 转发 /api/*）
 * 主要路由：
 *   POST /api/cmd/:name   命令分发（替代 Tauri invoke）
 *   GET  /api/events/:topic  SSE（替代 Tauri event listen）
 *   POST /api/emit/:topic    前端反向 emit
 *   POST /api/upload         文件上传（multer）
 *   GET  /static/dist/*      生产部署时托管前端构建产物
 */
import express from "express";
import cors from "cors";
import cookieParser from "cookie-parser";
import path from "node:path";
import fs from "node:fs";
import { fileURLToPath } from "node:url";

import cmdRouter from "./routes/cmd.js";
import eventsRouter from "./routes/events.js";
import uploadRouter from "./routes/upload.js";
import { initDatabase } from "./lib/db.js";

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const PORT = Number(process.env.PORT || 3000);
const HOST = process.env.HOST || "0.0.0.0";

// 数据目录（SQLite + 上传临时文件）
const DATA_DIR = path.resolve(__dirname, "../data");
fs.mkdirSync(DATA_DIR, { recursive: true });
fs.mkdirSync(path.join(DATA_DIR, "uploads"), { recursive: true });

// 初始化 SQLite（建表 + 迁移）
initDatabase(path.join(DATA_DIR, "datanexus.db"));

const app = express();

app.use(
  cors({
    origin: (origin, cb) => cb(null, true),
    credentials: true,
  })
);
app.use(cookieParser());
app.use(express.json({ limit: "20mb" }));
app.use(express.urlencoded({ extended: true, limit: "20mb" }));

// 业务路由统一前缀 /api
app.use("/api", cmdRouter);
app.use("/api", eventsRouter);
app.use("/api", uploadRouter);

// 健康检查
app.get("/health", (_req, res) => {
  res.json({ ok: true, time: new Date().toISOString() });
});

// 生产托管前端构建产物（npm run build 之后）
const frontendDist = path.resolve(__dirname, "../../frontend/dist");
if (fs.existsSync(frontendDist)) {
  app.use(express.static(frontendDist));
  app.get("*", (_req, res, next) => {
    if (_req.path.startsWith("/api/")) return next();
    res.sendFile(path.join(frontendDist, "index.html"));
  });
}

// 全局错误兜底（multer 等中间件抛出时走这里）
app.use((err: any, _req: express.Request, res: express.Response, _next: express.NextFunction) => {
  console.error("[error]", err);
  if (res.headersSent) return;
  res.status(200).json({
    __error: typeof err === "string" ? err : err?.message || String(err),
  });
});

app.listen(PORT, HOST, () => {
  console.log(`\n  数联千机 Web 后端已启动`);
  console.log(`  http://localhost:${PORT}`);
  console.log(`  数据目录: ${DATA_DIR}\n`);
});
