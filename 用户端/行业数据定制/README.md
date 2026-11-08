# 行业数据定制 · Industry Data Customization

> 数联千机（DataNexus）平台的行业数据定制桌面客户端，基于 Tauri 2 / React 19 / TypeScript / Vite 7 构建。

## 技术栈

| 层 | 技术 |
|---|---|
| 框架 | Tauri 2 / React 19 / TypeScript / Vite 7 |
| UI | Tailwind CSS 4（`@tailwindcss/vite`）+ shadcn/ui（Radix UI primitives） |
| 图表 | Recharts |
| 图标 | lucide-react（`unplugin-auto-import` 自动按使用扫描注入） |
| 数据 | `@tanstack/react-query` |
| 路由 | `react-router-dom@7` |
| Rust | tauri 2 / serde / serde_json / log |

## 目录结构

```
行业数据定制/
├── package.json                前端依赖与脚本
├── tsconfig.json               TypeScript 项目引用
├── tsconfig.app.json           应用编译配置
├── tsconfig.node.json          Node 编译配置
├── vite.config.ts              Vite + Tauri 配置（dev 端口 1421）
├── index.html                  HTML 入口
├── components.json             shadcn/ui 配置
├── auto-imports.d.ts           unplugin-auto-import 类型声明
├── .gitignore
├── README.md
├── src/                        React 前端源码
│   ├── main.tsx                React 入口
│   ├── App.tsx                 根组件
│   ├── index.css               Tailwind 4 + 主题 token（深色/浅色）
│   ├── vite-env.d.ts           Vite 类型声明
│   ├── lib/
│   │   └── utils.ts            cn() 工具函数（tailwind-merge + clsx）
│   ├── components/
│   │   └── ui/                 shadcn/ui 组件（按需添加）
│   ├── pages/                  页面组件
│   ├── hooks/                  自定义 hooks
│   └── assets/                 静态资源
└── src-tauri/                  Tauri / Rust 后端
    ├── Cargo.toml              Rust 依赖
    ├── tauri.conf.json         Tauri 配置（identifier: com.datanexus.industry-custom）
    ├── build.rs                Tauri 构建脚本
    ├── .gitignore
    ├── capabilities/
    │   └── default.json        窗口权限配置
    ├── icons/                  应用图标
    └── src/
        ├── main.rs             Rust 入口
        └── lib.rs              Tauri 应用逻辑（命令注册）
```

## 开发

```powershell
cd 用户端\行业数据定制
npm install
npm run tauri:dev      # 前端 1421 + Tauri 窗口
```

> **注意**：启动前需先安装 Rust 工具链（`rustup`）与 Tauri 2 CLI 依赖。
> 前端开发服务同一时间只能运行一个实例，启动前请检查并终止已有 dev server。

## 构建

```powershell
npm run tauri:build     # 生成 NSIS 安装包
```

## 约定

- 窗口标题：「行业数据定制  DataNexus」
- identifier：`com.datanexus.industry-custom`
- 深色模式固定（`<html class="dark">`）
- React 组件 `PascalCase.tsx`，hooks `useXxx.ts`，工具 `kebab-case.ts`
- 前端调用统一格式：`invoke("<command>", { ...args })`
- 命令名需与 Rust `#[tauri::command]` 函数名一致
