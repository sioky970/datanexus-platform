/**
 * SSE 事件路由
 *
 * GET /api/events/:topic
 *  - 建立 EventSource 长连接，订阅 progress-bus 上指定 topic 的事件
 *  - 每条事件以 `data: <json>\n\n` 形式推送
 *
 * POST /api/emit/:topic
 *  - 让前端反向触发后端 bus（Tauri 的 emit 兼容）
 */
import { Router, type Request, type Response } from "express";
import { publish, subscribe } from "../lib/progress-bus.js";

const router = Router();

router.get("/events/:topic", (req: Request, res: Response) => {
  const topic = req.params.topic;

  res.status(200);
  res.setHeader("Content-Type", "text/event-stream; charset=utf-8");
  res.setHeader("Cache-Control", "no-cache, no-transform");
  res.setHeader("Connection", "keep-alive");
  res.setHeader("X-Accel-Buffering", "no"); // 禁止反向代理缓冲
  // CORS 简单允许同源开发使用 credentials
  res.flushHeaders?.();

  // 初始注释，触发浏览器建立连接
  res.write(`: connected to ${topic}\n\n`);

  // 心跳，每 25s 发送一条空注释，防止代理超时
  const heartbeat = setInterval(() => {
    try {
      res.write(`: ping ${Date.now()}\n\n`);
    } catch {
      // ignore
    }
  }, 25000);

  const unsubscribe = subscribe(topic, (payload) => {
    try {
      const json = typeof payload === "string" ? payload : JSON.stringify(payload);
      res.write(`data: ${json}\n\n`);
    } catch (e) {
      // 单条事件失败不要拖垮连接
      console.error("[SSE] write error:", e);
    }
  });

  const cleanup = () => {
    clearInterval(heartbeat);
    try {
      unsubscribe();
    } catch {
      // ignore
    }
    try {
      res.end();
    } catch {
      // ignore
    }
  };

  req.on("close", cleanup);
  req.on("error", cleanup);
});

router.post("/emit/:topic", (req, res) => {
  const topic = req.params.topic;
  const payload = (req.body && (req.body.payload ?? req.body)) ?? null;
  publish(topic, payload);
  res.json({ result: true });
});

export default router;
