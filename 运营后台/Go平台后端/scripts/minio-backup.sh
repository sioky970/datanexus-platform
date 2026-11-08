#!/usr/bin/env bash
set -euo pipefail

MINIO_ENV_FILE="${MINIO_ENV_FILE:-/opt/datanexus/env/minio.env}"
BACKUP_ROOT="${BACKUP_ROOT:-/data/backups/minio}"
KEEP_SNAPSHOTS="${KEEP_SNAPSHOTS:-7}"
MINIO_BUCKET="${MINIO_BUCKET:-datanexus-files}"
MINIO_ALIAS="${MINIO_ALIAS:-datanexus-local}"
MINIO_ENDPOINT="${MINIO_ENDPOINT:-}"
MINIO_USE_SSL="${MINIO_USE_SSL:-false}"

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1" >&2
    exit 1
  }
}

require_cmd mc
require_cmd date
require_cmd find

if [[ ! -f "$MINIO_ENV_FILE" ]]; then
  echo "minio env file not found: $MINIO_ENV_FILE" >&2
  exit 1
fi

# shellcheck disable=SC1090
source "$MINIO_ENV_FILE"

if [[ -z "${MINIO_ROOT_USER:-}" || -z "${MINIO_ROOT_PASSWORD:-}" || -z "${MINIO_ENDPOINT:-}" ]]; then
  echo "minio credentials or endpoint missing" >&2
  exit 1
fi

scheme="http"
if [[ "${MINIO_USE_SSL:-false}" == "true" ]]; then
  scheme="https"
fi

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
snapshot_dir="${BACKUP_ROOT}/snapshots/${timestamp}"
meta_dir="${snapshot_dir}/_meta"
mc_config_dir="${BACKUP_ROOT}/.mc"
state_dir="${BACKUP_ROOT}/state"

mkdir -p "$meta_dir" "$mc_config_dir" "$state_dir"
chmod 700 "$BACKUP_ROOT" "$mc_config_dir" "$state_dir"

export MC_CONFIG_DIR="$mc_config_dir"
mc alias set "$MINIO_ALIAS" "${scheme}://${MINIO_ENDPOINT}" "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null
mc mirror --overwrite "${MINIO_ALIAS}/${MINIO_BUCKET}" "${snapshot_dir}/${MINIO_BUCKET}"

cp "$MINIO_ENV_FILE" "${meta_dir}/minio.env"
cp /etc/systemd/system/minio-datanexus.service "${meta_dir}/minio-datanexus.service"
mc admin info "$MINIO_ALIAS" > "${meta_dir}/admin-info.txt" || true
mc ls --recursive --summarize "${MINIO_ALIAS}/${MINIO_BUCKET}" > "${meta_dir}/object-list.txt" || true

printf '%s\n' "$timestamp" > "${state_dir}/last-success.txt"
printf '%s\n' "$snapshot_dir" > "${state_dir}/last-success-path.txt"

ln -sfn "$snapshot_dir" "${BACKUP_ROOT}/current"

mapfile -t snapshots < <(find "${BACKUP_ROOT}/snapshots" -mindepth 1 -maxdepth 1 -type d | sort)
if (( ${#snapshots[@]} > KEEP_SNAPSHOTS )); then
  delete_count=$(( ${#snapshots[@]} - KEEP_SNAPSHOTS ))
  for ((i = 0; i < delete_count; i++)); do
    rm -rf "${snapshots[$i]}"
  done
fi

echo "backup completed: ${snapshot_dir}"
