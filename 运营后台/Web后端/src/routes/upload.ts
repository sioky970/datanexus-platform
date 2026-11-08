/**
 * 文件上传路由
 *
 * POST /api/upload
 *  - 接收 multipart/form-data，字段名固定为 "files"
 *  - 在 data/uploads/<sessionId>/ 下临时存储
 *  - 返回 { sessionId, files: ScannedFileInfo[] }（与 Tauri 端 ScannedFileInfo 对齐）
 *
 * sessionId：随机字符串；前端再调用 ai_analyze_documents({ sessionId, templateId })
 * 触发分析。
 */
import { Router, type Request, type Response } from "express";
import multer from "multer";
import path from "node:path";
import fs from "node:fs";
import crypto from "node:crypto";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const UPLOAD_BASE = path.resolve(__dirname, "../../data/uploads");
fs.mkdirSync(UPLOAD_BASE, { recursive: true });

// 与 ai_report.rs::classify_file 保持一致
function classifyFile(ext: string): "data" | "document" | "unknown" {
  const lower = ext.toLowerCase().replace(/^\./, "");
  if (["xlsx", "xls", "csv"].includes(lower)) return "data";
  if (["txt", "md", "docx", "pdf"].includes(lower)) return "document";
  return "unknown";
}

const router = Router();

/**
 * 自定义 multer 存储：先生成 sessionId，再用作目录。
 * 通过 req 上下文传递 sessionId，避免 file fields 抢占。
 */
const storage = multer.diskStorage({
  destination(req, _file, cb) {
    let sessionId = (req as any).__sessionId as string | undefined;
    if (!sessionId) {
      sessionId = crypto.randomBytes(8).toString("hex");
      (req as any).__sessionId = sessionId;
    }
    const dir = path.join(UPLOAD_BASE, sessionId);
    fs.mkdirSync(dir, { recursive: true });
    cb(null, dir);
  },
  filename(_req, file, cb) {
    // 保留原始文件名（Buffer 解码避免 latin1 中文乱码）
    let original = file.originalname;
    try {
      original = Buffer.from(file.originalname, "latin1").toString("utf8");
    } catch {
      // ignore
    }
    cb(null, original);
  },
});

const upload = multer({
  storage,
  limits: {
    fileSize: 50 * 1024 * 1024, // 单文件 50MB
    files: 30,
  },
});

router.post("/upload", upload.array("files", 30), (req: Request, res: Response) => {
  const sessionId = (req as any).__sessionId as string | undefined;
  const arr = (req.files as Express.Multer.File[] | undefined) || [];
  if (!sessionId || arr.length === 0) {
    res.status(200).json({ __error: "未收到文件" });
    return;
  }

  const files = arr.map((f) => {
    const ext = path.extname(f.filename).replace(/^\./, "").toLowerCase();
    return {
      name: f.filename,
      path: f.path,
      size: f.size,
      ext,
      category: classifyFile(ext),
      parse_failed: false as const,
    };
  });

  res.json({
    result: {
      sessionId,
      files,
    },
  });
});

export default router;
