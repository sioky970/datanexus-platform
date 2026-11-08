# 数联千机 Web 客户端部署配置

本目录只存放 **Web 镜像构建 + 远程部署** 相关脚本。实际源码位于：

- 前端（临时演示版）：`用户端/用户web前端/`
- 后端：`运营后台/Web后端/`

> 业务说明见项目根目录 [AGENTS.md](../../AGENTS.md)。Web 端与 Windows 桌面端 约 90% 代码同源，唯一业务差异：AI 文档分析的“选择文件夹”改为浏览器“上传文件”。

## 镜像构建与启动

从本目录运行 docker compose，**build context 会自动上溯到项目根目录**（见 docker-compose.yml `context: ../..`）：

```powershell
cd 'e:\项目\DataNexus\运营后台\Web部署配置'
docker compose up -d --build
# 健康检查：http://127.0.0.1:3000/health
```

## 本地开发（不走 Docker）

```powershell
# 1. 后端（默认端口 3000）
cd 运营后台\Web后端
npm install
npm run dev

# 2. 前端（默认端口 5173）
cd 用户端\用户web前端
npm install
npm run dev
```

浏览器访问 `http://localhost:5173` 即可（前端已配置 `/api` 反代到 3000）。

### 生产构建（不走 Docker）

```powershell
# 前端打包到 用户端/用户web前端/dist（后端默认静态托管）
cd 用户端\用户web前端
npm run build

# 后端编译并以 node 启动
cd 运营后台\Web后端
npm run build
npm start
```

### 数据迁移（可选）

如需把 Windows 桌面端已有数据带到 Web 端，将 `%APPDATA%\com.datanexus.app\datanexus.db` 复制到 `运营后台\Web后端\data\datanexus.db` 即可。后端启动会自动建表与做向后兼容迁移，不会覆盖已有数据。

## AI 报表分析使用流程（Web 端）

1. 进入「AI 报表分析」页面
2. 在「步骤 1」区域点击 **上传报表与文档** 或将文件拖入虚线框
   - 支持：`.xlsx / .xls / .csv / .txt / .md / .docx / .pdf`
   - 后端 multer 接收后保存到 `backend/data/uploads/<sessionId>/`
3. 在「步骤 2」选择分析模板
4. 点击「开始分析」：前端通过 `invoke("ai_analyze_documents", { sessionId, templateId })` 调用
5. 进度通过 SSE (`/api/events/analysis_progress`) 实时推送：
   - `step 1/3` 数据分析（仅当含 .xlsx/.csv）
   - `step 2/3` 文档分析（仅当含 .docx/.pdf/.md）
   - `step 3/3` 综合汇总（按用户选择的最终模板）
6. 结果以 Block 富 UI 渲染，可一键 **下载 Markdown** 或 **复制全文**

## 实现要点

- `用户端/用户web前端/src/lib/tauri-shim.ts`：拦截 `import { invoke } from "@tauri-apps/api/core"`，所有调用转发到 `POST /api/cmd/<name>`；加载时注入 `(window as any).__TAURI__ = { isWeb: true }` 供业务代码做 `IS_WEB` 分支
- `用户端/用户web前端/src/lib/dialog-shim.ts`：替代 `@tauri-apps/plugin-dialog`，`open()` 用隐藏 `<input type=file>`，`save()` 仅返回建议文件名
- `用户端/用户web前端/vite.config.ts` + `tsconfig.app.json`：通过 `resolve.alias` 与 `compilerOptions.paths` 双重重定向，让运行时与类型检查都走 shim；`proxy /api` 到后端
- `运营后台/Web后端/src/routes/cmd.ts`：统一命令分发表，未实现命令返回友好错误；命令注册顺序为 stub → db → config → export → admin → ai
- `运营后台/Web后端/src/routes/events.ts`：SSE 实现 Tauri event 的 `listen`
- `运营后台/Web后端/src/routes/upload.ts`：multer 接收文件，按 sessionId 分目录隔离，路径穿越校验
- `运营后台/Web后端/src/lib/db.ts`：SQLite 表结构 1:1 移植自 `用户端/Windows桌面端/src-tauri/src/db.rs`，6 张表 + 索引 + 兼容迁移
- `运营后台/Web后端/src/lib/parser.ts`：xlsx/csv/txt/md/docx/pdf 6 种格式解析，data 类保留表头+前 100 行+数值列统计；document 类折叠普通段落
- `运营后台/Web后端/src/lib/deepseek.ts`：3 步分组编排（数据分析 → 文档分析 → 综合汇总），`analysis_progress` 事件推送进度
- `运营后台/Web后端/src/handlers/admin.ts`：透传 `http://124.223.90.124:8081`，token 持久化到 SQLite `config` 表
- `运营后台/Web后端/src/handlers/export.ts`：`XLSX.write` 生成 Buffer，base64 返回，前端用 `Blob + a[download]` 浏览器下载

## 与 Windows 桌面端的差异

| 能力 | Windows 桌面端 | Web 客户端 |
|---|---|---|
| 数据采集 / 浏览器自动化 | ✅ | ❌（命令返回 stub 错误） |
| AI 文档分析 | 选择文件夹 | 上传文件（multer 临时存 + sessionId 隔离） |
| 数据查询 | SQLite 本地 | SQLite 服务端（多浏览器共享） |
| 管理端登录 | 直连 124.223.90.124 | 后端透传 + token 写入 SQLite config |
| 导出 Excel | 系统保存框 | 浏览器下载（base64 → Blob → `<a download>`） |
| 进度通知 | Tauri `emit/listen` | SSE (`/api/events/<topic>`) |

## 端口与代理

| 服务 | 端口 | 备注 |
|---|---|---|
| 前端 dev server | 5173 | `vite`，`/api` 代理到 3000 |
| 后端 | 3000 | `express`，开发期 `tsx watch` |
| 上游管理端 | 124.223.90.124:8081 | `admin_*` handler 直接 `fetch` |

## 默认 DeepSeek API Key

后端 `运营后台/Web后端/src/lib/deepseek.ts` 内置默认 Key（与 Windows 桌面端 `用户端/Windows桌面端/src-tauri/src/ai_report.rs::DEFAULT_API_KEY` 一致）。用户在「设置」页填入自定义 Key 后，会优先使用 SQLite `config.deepseek_api_key`。
