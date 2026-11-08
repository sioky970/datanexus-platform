/**
 * 数联千机 Web 客户端 → 服务器 SCP 部署脚本
 *
 * 流程：
 *   1. 从**项目根目录**打 release.tar.gz（只含 web 镜像需要的用户web前端 + Web后端 + Web部署配置）
 *   2. SFTP 上传到 /tmp/datanexus-web-release.tar.gz
 *   3. SSH 远程执行：
 *        - mkdir -p /www/wwwroot/www.namshop.life
 *        - tar 解压到目标目录（保留运营后台/Web后端/data/）
 *        - cd 运营后台/Web部署配置 && docker compose up -d --build
 *
 * 用法（PowerShell，从部署配置目录运行）：
 *   cd 'e:\项目\DataNexus\运营后台\Web部署配置'
 *   npm i --no-save ssh2 ssh2-sftp-client
 *   node deploy.cjs
 *
 * 凭据：从环境变量或脚本顶部 CONFIG 读取
 */
const fs = require("node:fs");
const path = require("node:path");
const { spawnSync } = require("node:child_process");
const { Client } = require("ssh2");
const SftpClient = require("ssh2-sftp-client");

// ─── 配置 ──────────────────────────────────────────────────────
const CONFIG = {
  host: process.env.DEPLOY_HOST || "124.223.90.124",
  port: Number(process.env.DEPLOY_PORT || 22),
  username: process.env.DEPLOY_USER || "root",
  password: process.env.DEPLOY_PASS || "h35ij55*56A",
  remoteDir: process.env.DEPLOY_DIR || "/www/wwwroot/www.namshop.life",
  remoteTmp: "/tmp/datanexus-web-release.tar.gz",
};

const ROOT = path.resolve(__dirname, "..", ".."); // 项目根目录
const DEPLOY_REL = path.posix.join("运营后台", "Web部署配置"); // tar 内部署配置相对路径
const TAR_NAME = "release.tar.gz";
const TAR_PATH = path.join(__dirname, TAR_NAME); // tar 产物仍放在部署配置目录下

// ─── 1. 本地打包 ───────────────────────────────────────────────
function packRelease() {
  console.log("[1/3] 打 release.tar.gz ...");
  if (fs.existsSync(TAR_PATH)) fs.unlinkSync(TAR_PATH);

  const includes = [
    // 部署配置本身
    "运营后台/Web部署配置/Dockerfile",
    "运营后台/Web部署配置/docker-compose.yml",
    "运营后台/Web部署配置/.dockerignore",
    "运营后台/Web部署配置/README.md",
    "运营后台/Web部署配置/deploy",
    // 用户 web 前端源码
    "用户端/用户web前端/package.json",
    "用户端/用户web前端/package-lock.json",
    "用户端/用户web前端/tsconfig.json",
    "用户端/用户web前端/tsconfig.app.json",
    "用户端/用户web前端/tsconfig.node.json",
    "用户端/用户web前端/vite.config.ts",
    "用户端/用户web前端/index.html",
    "用户端/用户web前端/components.json",
    "用户端/用户web前端/eslint.config.js",
    "用户端/用户web前端/auto-imports.d.ts",
    "用户端/用户web前端/src",
    "用户端/用户web前端/public",
    // Web 后端源码
    "运营后台/Web后端/package.json",
    "运营后台/Web后端/package-lock.json",
    "运营后台/Web后端/tsconfig.json",
    "运营后台/Web后端/src",
  ].filter((p) => fs.existsSync(path.join(ROOT, p)));

  // Windows tar.exe 支持 UTF-8。node_modules / dist / data 已被 includes 过滤
  const args = ["-czf", TAR_PATH, ...includes];
  const r = spawnSync("tar", args, { cwd: ROOT, stdio: "inherit", shell: true });
  if (r.status !== 0) throw new Error(`tar 失败: status=${r.status}`);

  const sizeMB = (fs.statSync(TAR_PATH).size / 1024 / 1024).toFixed(2);
  console.log(`     → ${TAR_NAME} (${sizeMB} MB)`);
}

// ─── 2. 上传 ───────────────────────────────────────────────────
async function upload() {
  console.log(`[2/3] SFTP 上传到 ${CONFIG.host}:${CONFIG.remoteTmp} ...`);
  const sftp = new SftpClient();
  await sftp.connect({
    host: CONFIG.host,
    port: CONFIG.port,
    username: CONFIG.username,
    password: CONFIG.password,
    readyTimeout: 30000,
  });
  let lastPct = -1;
  await sftp.fastPut(TAR_PATH, CONFIG.remoteTmp, {
    step: (transferred, _chunk, total) => {
      const pct = Math.floor((transferred / total) * 100);
      if (pct !== lastPct && pct % 10 === 0) {
        console.log(`     ${pct}%  (${(transferred / 1024 / 1024).toFixed(1)}/${(total / 1024 / 1024).toFixed(1)} MB)`);
        lastPct = pct;
      }
    },
  });
  await sftp.end();
  console.log("     上传完成");
}

// ─── 3. 远程部署 ───────────────────────────────────────────────
function runRemote(cmd) {
  return new Promise((resolve, reject) => {
    const conn = new Client();
    conn
      .on("ready", () => {
        console.log(`[ssh] $ ${cmd}`);
        conn.exec(cmd, { pty: true }, (err, stream) => {
          if (err) {
            conn.end();
            return reject(err);
          }
          let exitCode = 0;
          stream
            .on("close", (code) => {
              conn.end();
              exitCode = code ?? 0;
              if (exitCode === 0) resolve();
              else reject(new Error(`远程命令退出码 ${exitCode}`));
            })
            .on("data", (d) => process.stdout.write(d.toString()))
            .stderr.on("data", (d) => process.stderr.write(d.toString()));
        });
      })
      .on("error", reject)
      .connect({
        host: CONFIG.host,
        port: CONFIG.port,
        username: CONFIG.username,
        password: CONFIG.password,
        readyTimeout: 30000,
      });
  });
}

async function deployRemote() {
  console.log(`[3/3] 远程解压 + docker compose 部署 ...`);
  const remoteDir = CONFIG.remoteDir;
  // 注意：保留 运营后台/Web后端/data/ 避免 SQLite/上传被覆盖
  const script = `#!/bin/bash
set -euo pipefail
REMOTE_DIR="${remoteDir}"
TMP="${CONFIG.remoteTmp}"
DEPLOY_DIR="$REMOTE_DIR/${DEPLOY_REL}"
mkdir -p "$REMOTE_DIR"
cd "$REMOTE_DIR"
echo "== 解压 release 到 $REMOTE_DIR =="
tar -xzf "$TMP" -C "$REMOTE_DIR" --no-same-owner
rm -f "$TMP"
echo "== 进入部署配置目录: $DEPLOY_DIR =="
cd "$DEPLOY_DIR"
echo "== 检查 Docker =="
docker --version
if docker compose version >/dev/null 2>&1; then DC="docker compose"; else DC="docker-compose"; fi
echo "编排命令: $DC"
$DC down || true
$DC up -d --build
$DC ps
echo "== 等待健康检查 =="
for i in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:3000/health >/dev/null 2>&1; then
    echo "✅ 服务已就绪"
    curl -s http://127.0.0.1:3000/health || true
    echo
    echo "部署目录: $REMOTE_DIR"
    exit 0
  fi
  sleep 2
done
echo "❌ 健康检查超时。近期日志："
$DC logs --tail=120
exit 1
`;
  const b64 = Buffer.from(script, "utf-8").toString("base64");
  // -lc 进登录 shell，让 PATH 包含 /usr/local/bin 等 docker 路径
  await runRemote(`bash -lc "echo ${b64} | base64 -d | bash"`);
}

// ─── 主流程 ────────────────────────────────────────────────────
(async () => {
  try {
    packRelease();
    await upload();
    await deployRemote();
    console.log("\n🎉 全部完成。访问 http://www.namshop.life 验证。");
  } catch (e) {
    console.error("\n❌ 部署失败：", e?.message || e);
    process.exit(1);
  } finally {
    if (fs.existsSync(TAR_PATH)) {
      fs.unlinkSync(TAR_PATH);
    }
  }
})();
