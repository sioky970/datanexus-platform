# BrowserAgent Ubuntu 客户端

客户自有 Ubuntu 硬件上的客户端，提供：

- 内网 Web 管理界面
- 用户与 Agent 共享一个 Chromium 容器和 profile
- noVNC + x11vnc 远程操作，纯画面 + 鼠标键盘映射
- DSH + Playwright MCP 执行云端下发的自然语言任务
- 任务结果本地留存 3 天，并同步云端

## 当前阶段

- P0：代码骨架、noVNC 共享浏览器镜像、本地服务健康检查
- P1（本机部分）：本地 API 获取/启停浏览器、noVNC 反向代理、Vue 3 + Arco 管理界面骨架
- 云端注册、扫码绑定、登录与任务下发最后接入

## 前端

```bash
cd web
npm install
npm run build
```

生产部署时 `web/dist` 会被复制到 `/opt/browser-agent/web/`。本地开发可用 `npm run dev`，Vite 会把 `/api` 代理到 `127.0.0.1:8088`。

## 构建

```bash
go build ./cmd/browser-agent
```

交叉编译到 Linux：

```powershell
$env:GOOS='linux'; $env:GOARCH='amd64'; go build -o browser-agent-linux ./cmd/browser-agent
```

## 本地运行

```bash
./browser-agent -config ./config.example.yaml
```

访问 `http://127.0.0.1:8088/healthz`。

## 目录

```text
cmd/browser-agent/     本地服务入口
internal/config/       配置加载
internal/localapi/     本地 Web/API
browser/               KasmVNC + Chromium 镜像
deploy/                Compose、systemd、install.sh
skills/browser-agent/  Agent 技能约定
web/                   前端静态资源（P1 替换为 Vue 构建产物）
```
