# syntax=docker/dockerfile:1.6
#
# 数联千机 Web 客户端 Docker 镜像
# - 多阶段：先 builder 构建前端 dist，再 runtime 跑后端 Express + 静态托管
# - 后端 src/index.ts 通过 path.resolve(__dirname, "../../frontend/dist") 寻址 dist，
#   因此容器内目录结构必须保持 /app/backend 与 /app/frontend/dist 平级
# - **build context = 项目根目录**（详见 docker-compose.yml）；COPY 源路径为仓库实际布局
#

# ─── Stage 1: 构建前端 ────────────────────────────────────────────
FROM node:20-bookworm-slim AS frontend-builder
WORKDIR /app/frontend

# 使用淘宝 npm 镜像加速安装
RUN npm config set registry https://registry.npmmirror.com

COPY 用户端/用户web前端/package*.json ./
RUN npm install --no-audit --no-fund

COPY 用户端/用户web前端 ./
RUN npm run build


# ─── Stage 2: 后端运行时 ──────────────────────────────────────────
FROM node:20-bookworm-slim AS runtime

# better-sqlite3 v11 + Node 20 有官方 prebuild，无需 native 编译工具链
RUN npm config set registry https://registry.npmmirror.com

# prebuild-install 使用以下环境变量选择镜像源（可选）
ENV npm_config_build_from_source=false

WORKDIR /app/backend
COPY 运营后台/Web后端/package*.json ./
RUN npm install --no-audit --no-fund

COPY 运营后台/Web后端 ./

# 引入前端构建产物到 /app/frontend/dist
WORKDIR /app
COPY --from=frontend-builder /app/frontend/dist ./frontend/dist

# 持久化数据目录（SQLite + 上传文件）
RUN mkdir -p /app/backend/data /app/backend/data/uploads
VOLUME ["/app/backend/data"]

ENV NODE_ENV=production \
    PORT=3000 \
    HOST=0.0.0.0
EXPOSE 3000

WORKDIR /app/backend
# tsx 运行 ESM TypeScript，与 npm start 行为一致
CMD ["npx", "--no-install", "tsx", "src/index.ts"]
