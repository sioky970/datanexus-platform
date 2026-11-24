#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "请使用 root 运行：sudo CLOUD_BASE_URL=https://api.example.com $0" >&2
  exit 1
fi

CLOUD_BASE_URL="${CLOUD_BASE_URL:-${1:-}}"
if [[ -z "${CLOUD_BASE_URL}" ]]; then
  echo "缺少云端地址。示例：sudo CLOUD_BASE_URL=https://api.datanexus-agent.com $0" >&2
  exit 1
fi

SRC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_SRC="${BIN_SRC:-${SRC_ROOT}/browser-agent-linux}"
INSTALL_DIR=/opt/browser-agent
CONFIG_DIR=/etc/browser-agent
DATA_DIR=/var/lib/browser-agent
SERVICE_USER=browser-agent
DSH_HOME="/home/${SERVICE_USER}/.dsh"

log() { printf '\n[%s] %s\n' "$(date +%H:%M:%S)" "$*"; }

log "check docker"
if ! command -v docker >/dev/null 2>&1; then
  apt-get update
  apt-get install -y docker.io
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "需要 Docker Compose v2（docker compose）" >&2
  exit 1
fi
systemctl enable --now docker

log "check Node.js 24+"
NODE_MAJOR="$(node -v 2>/dev/null | sed 's/^v//;s/\..*//' || true)"
if [[ -z "${NODE_MAJOR}" || "${NODE_MAJOR}" -lt 24 ]]; then
  V="$(curl -fsSL https://nodejs.org/dist/index.json | python3 -c 'import sys,json; d=json.load(sys.stdin); print(next(x["version"] for x in d if x["version"].startswith("v24.")))')"
  curl -fsSL "https://nodejs.org/dist/${V}/node-${V}-linux-x64.tar.gz" -o /tmp/node.tar.gz
  mkdir -p /usr/local/lib/nodejs
  tar -xzf /tmp/node.tar.gz -C /usr/local/lib/nodejs
  for b in node npm npx; do
    ln -sfn "/usr/local/lib/nodejs/node-${V}-linux-x64/bin/${b}" "/usr/local/bin/${b}"
  done
  rm -f /tmp/node.tar.gz
fi

log "install dsh and playwright-mcp"
npm install -g @deepseek-ai/dsh @playwright/mcp
GLOBAL_BIN="$(npm prefix -g)/bin"
for b in dsh playwright-mcp; do
  if [[ -x "${GLOBAL_BIN}/${b}" ]]; then
    ln -sfn "${GLOBAL_BIN}/${b}" "/usr/local/bin/${b}"
  fi
done

log "create service user"
id -u "${SERVICE_USER}" >/dev/null 2>&1 || useradd -m -s /bin/bash "${SERVICE_USER}"
usermod -aG docker "${SERVICE_USER}"

log "install files"
install -d -m 0755 "${INSTALL_DIR}"/{bin,web,deploy,browser}
install -d -m 0750 -o "${SERVICE_USER}" -g "${SERVICE_USER}" "${CONFIG_DIR}"
install -d -m 0750 -o "${SERVICE_USER}" -g "${SERVICE_USER}" "${DATA_DIR}"/{results,artifacts,workspace}

if [[ ! -f "${BIN_SRC}" ]]; then
  echo "缺少 Linux 二进制：${BIN_SRC}" >&2
  echo "请先执行：GOOS=linux GOARCH=amd64 go build -o browser-agent-linux ./cmd/browser-agent" >&2
  exit 1
fi
install -m 0755 "${BIN_SRC}" "${INSTALL_DIR}/bin/browser-agent"
if [[ -f "${SRC_ROOT}/web/dist/index.html" ]]; then
  cp -a "${SRC_ROOT}/web/dist/." "${INSTALL_DIR}/web/"
else
  cp -a "${SRC_ROOT}/web/." "${INSTALL_DIR}/web/"
fi
cp -a "${SRC_ROOT}/browser/." "${INSTALL_DIR}/browser/"
install -m 0644 "${SRC_ROOT}/deploy/docker-compose.yml" "${INSTALL_DIR}/deploy/docker-compose.yml"
install -m 0644 "${SRC_ROOT}/deploy/dsh-headless.patch.yml" "${INSTALL_DIR}/deploy/dsh-headless.patch.yml"
install -m 0644 "${SRC_ROOT}/deploy/browser-agent.service" /etc/systemd/system/browser-agent.service

if [[ ! -f "${CONFIG_DIR}/config.yaml" ]]; then
  sed "s|cloud_base_url: .*|cloud_base_url: \"${CLOUD_BASE_URL}\"|" "${SRC_ROOT}/config.example.yaml" > "${CONFIG_DIR}/config.yaml"
  chown "${SERVICE_USER}:${SERVICE_USER}" "${CONFIG_DIR}/config.yaml"
  chmod 0640 "${CONFIG_DIR}/config.yaml"
fi

log "install model credential"
install -d -m 0750 -o "${SERVICE_USER}" -g "${SERVICE_USER}" "${DSH_HOME}"
if [[ -n "${SILICONFLOW_API_KEY:-}" ]]; then
  cat > "${DSH_HOME}/.credentials.yaml" <<EOF
version: 1
refs:
  SILICONFLOW_API_KEY: "${SILICONFLOW_API_KEY}"
EOF
  chown "${SERVICE_USER}:${SERVICE_USER}" "${DSH_HOME}/.credentials.yaml"
  chmod 0600 "${DSH_HOME}/.credentials.yaml"
else
  echo "未提供 SILICONFLOW_API_KEY，任务将无法调用模型" >&2
fi

log "build browser images"
(cd "${INSTALL_DIR}/deploy" && docker compose build)

log "start services"
(cd "${INSTALL_DIR}/deploy" && docker compose up -d)
systemctl daemon-reload
systemctl enable --now browser-agent.service

log "done"
echo "本地管理入口：http://<设备IP>:8088/"
echo "用户浏览器：http://127.0.0.1:6080/"
echo "Agent CDP：http://127.0.0.1:9222/json/version"
echo "查看服务：systemctl status browser-agent"
