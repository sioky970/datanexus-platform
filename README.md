# 数联千机（DataNexus）· 源码与生产提示词备份仓库

> **仓库性质**：**私有**备份仓库。收纳 `DataNexus` 目录下的全部源代码，以及生产服务器（43.161.240.172）上实际生效的 AI 流程提示词快照。
> **唯一基线**：本仓库对应本地目录 `E:\项目\DataNexus`（2026-09 旧副本 `A数联千机` 已于 2026-11-08 删除，不再保留）。
> **不参与部署**：这是备份与追溯用途，生产发布仍按 `AGENTS.md` 的流程执行。

---

## 一、当前基线版本

| 模块 | 版本号 | 版本来源 |
|---|---|---|
| Go 平台后端（AI 平台） | **V1-20261108-B002** | `运营后台/Go平台后端/main.go` → `appVersion` |
| Windows 桌面端客户端 | **V1-20261108-F001** | `用户端/Windows桌面端/src/config/version.ts`；同时登记在 `main.go` → `clientAppVersion` |
| 用户 web 前端（AI 平台） | **V1-20261106-F005** | `用户端/用户web前端/src/config/version.ts` → `APP_VERSION` |
| 管理后台前端（Vue 3 / Arco） | V1-20261105-F001 | `运营后台/管理后台前端/arco-design-pro-vite/src/config/version.ts` |
| 行业数据后端（独立业务线） | 0.6.1 | `运营后台/行业数据后端/main.go` → `appVersion` |

> 生产环境（`https://www.datanexus-agent.com`）当前运行后端 **V1-20261108-B002**，服务名 `datanexus-platform-go`。

---

## 二、目录结构

```
DataNexus/
├── 用户端/
│   ├── Windows桌面端/        Tauri 2 + React 19 客户端（Playwright sidecar 采集）
│   ├── 用户web前端/          React 19 + Vite 7 客户前台（AI 平台）
│   └── 行业数据定制/         独立业务线 · Tauri 2 + React 19
├── 运营后台/
│   ├── Go平台后端/           主平台后端（Go net/http，:8080）
│   ├── 管理后台前端/         内部运营管理端（Vue 3 + Arco Design Pro）
│   ├── 行业数据后端/         独立业务线后端（Go，:8082）
│   └── 无头浏览器采集服务/    已停用（代码与引擎同步目标保留）
├── 采集引擎/                 两端共用采集引擎真源（Node + Playwright）
├── 文档/                     架构 / 专题设计 / 运维记录
│   └── 生产流程提示词/        ★ 生产提示词导出快照（见第三节）
├── 品牌资源/、新logo/        logo 等设计资产（只读）
├── 测试数据/                 结构化测试用 CSV（合成数据）
└── AGENTS.md                 AI 编码助手工作约定（最高优先级约束）
```

---

## 三、生产提示词导出位置

**`文档/生产流程提示词/`** —— 从生产库实时导出的可读快照，入口见 [文档/生产流程提示词/README.md](文档/生产流程提示词/README.md)。

| 文件 | 来源 | 条数 |
|---|---|---|
| `01-数据库提示词/<category>.md` | MySQL `ai_prompts`（按分类拆分：report / industry / workflow / product_copy / market_index / cost_analysis / ai_processing / data_ingestion / jd_traffic / page_layout） | 165 |
| `02-采集流程总结提示词.md` | MySQL `flow_summaries.prompt_text` | 8 |
| `03-工作流节点模板.md` | MySQL `workflow_node_templates` | 32 |
| `04-工作流清单.md` | MySQL `workflows` | 9 |
| `05-通知消息模板.md` | MySQL `notification_templates` | 5 |
| `06-代码内提示词索引.md` | `运营后台/Go平台后端/*.go` 提示词常量索引（206 个常量 / 22 个文件） | — |

**权威性说明**：后端启动时 `ai_prompts.go` 的 `promptDefaults` 仅把代码常量**幂等插入**缺失 key，运行期 `getPrompt()` 每次直读数据库。因此 **数据库内容才是线上真实生效值**，代码常量只是种子与兜底。

---

## 四、常用命令

```powershell
# 用户 web 前端（:5173）
cd 用户端\用户web前端; npm install; npm run dev

# 管理后台前端（:5180）
cd 运营后台\管理后台前端\arco-design-pro-vite; npm install; npm run dev

# Windows 桌面端（前端 :1420 + Tauri 窗口 + Playwright sidecar）
cd 用户端\Windows桌面端; npm install; npm run tauri:dev

# 采集引擎真源同步到各消费端（改采集逻辑后必须执行）
cd 采集引擎; node scripts/sync-engine.mjs

# Go 平台后端（:8080）
cd 运营后台\Go平台后端; go build ./...; go run .

# 行业数据后端（:8082）
cd 运营后台\行业数据后端; go run .
```

---

## 五、本仓库排除的内容

| 类别 | 说明 |
|---|---|
| `node_modules/`、`dist/`、`build/`、`unpackage/` | 依赖与前端构建产物 |
| `target/`、`gen/`、`binaries/`、`bin/`、`*.exe/*.msi/*.dll/*.lib/*.rlib` | Rust / Go 编译产物与安装包 |
| `datanexus-*-linux`、`*.zip`、`release.tar.gz` | 历史部署用 Linux 可执行文件与前端 dist 压缩包（单文件最大约 19MB） |
| `用户端/Windows桌面端/src-tauri/resources/` | 随包二进制（Playwright Chromium、node.exe、安装产物），单文件最大约 237MB |
| `用户端/Windows桌面端/sidecar/playwright-sidecar/engine/` | 由 `采集引擎/` 经 `sync-engine.mjs` 生成的副本，可重建 |
| `.tools/` | 本地 Go SDK（约 197MB / 1.4 万文件） |
| `.env*`（保留 `.env.example`） | 环境变量文件；已核实其中不含真实密钥 |
| `*.pem/*.key/*.p12/*.pfx/*.crt` 等 | 证书与私钥 |
| `*.log`、`.debug/`、`.dbg/`、`_tmp_shots/` | 日志与调试产物 |
| `diag_*.sh`、`deploy_*.sh`、`temp_*.sql`、`repro_*.sh`、`.tmp_*` | 历史一次性排障脚本 |
| `真实店铺文档数据/`、`真实店铺文档数据.zip` | 含真实 shopId 的京东离线报表，涉客户数据，不入库 |
| 根目录历史截图 | `batch_running.png` 等排障留痕 |

构建产物均可在本地按 `AGENTS.md` 重新生成；sidecar `engine/` 执行 `node scripts/sync-engine.mjs` 即可恢复。

---

## 六、安全约定

- 生产凭据（MySQL 密码、MinIO、DeepSeek Key、Cloudflare Token、Tauri 签名私钥）**只存在于服务器 `/opt/datanexus/env/*.env` 与本地未提交环境变量**，本仓库不含任何真实密钥。
- **已脱敏（2026-11-08 首次建仓时）**：以下 3 处原本硬编码的 DeepSeek API Key 已替换为空字符串，对应密钥需尽快在 DeepSeek 控制台**轮换作废**：
  - `用户端/Windows桌面端/src-tauri/src/ai_report.rs` → `DEFAULT_API_KEY`
  - `用户端/用户web前端/src/pages/Settings.tsx` → `DEFAULT_DEEPSEEK_KEY`
  - `运营后台/Web后端/src/lib/deepseek.ts` → `DEFAULT_API_KEY`
  脱敏后行为变化：桌面端「本地直连 DeepSeek」回退与 web 设置页默认 Key 预填失效，改由用户在设置页/环境变量提供。
- 提示词快照中的 `flow_summaries` 含 1 条历史测试记录（`example.com` 测试 URL），不含真实商户经营数据。
- ⚠️ 已知默认口令：行业数据后端首次启动会 seed 管理员 `admin/admin123`（可用 `INDUSTRY_DEFAULT_ADMIN_PASSWORD` 覆盖）。若生产未改密，请尽快处理。

---

## 七、刷新提示词快照

提示词在数据库中被修改后，需要重新导出才能与仓库保持一致。导出方式：在服务器上对 `ai_prompts`、`flow_summaries`、`workflow_node_templates`、`workflows`、`notification_templates` 取全量数据，按 `文档/生产流程提示词/` 现有文件结构重新生成即可（字段与来源已在各文件头部标注）。
