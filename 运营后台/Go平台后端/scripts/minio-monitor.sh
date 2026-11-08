#!/usr/bin/env bash
set -euo pipefail

MINIO_SERVICE="${MINIO_SERVICE:-minio-datanexus}"
MINIO_ENDPOINT="${MINIO_ENDPOINT:-127.0.0.1:9000}"
MINIO_USE_SSL="${MINIO_USE_SSL:-false}"
DATA_MOUNT="${DATA_MOUNT:-/data}"
MINIO_DATA_DIR="${MINIO_DATA_DIR:-/data/minio}"
BACKUP_ROOT="${BACKUP_ROOT:-/data/backups/minio}"
BACKUP_STATE_DIR="${BACKUP_STATE_DIR:-${BACKUP_ROOT}/state}"
BACKUP_MAX_AGE_HOURS="${BACKUP_MAX_AGE_HOURS:-30}"
DATA_USAGE_WARN_PERCENT="${DATA_USAGE_WARN_PERCENT:-80}"
DATA_USAGE_CRIT_PERCENT="${DATA_USAGE_CRIT_PERCENT:-90}"
BACKUP_TIMER_NAME="${BACKUP_TIMER_NAME:-datanexus-minio-backup.timer}"
BACKUP_CURRENT_LINK="${BACKUP_CURRENT_LINK:-${BACKUP_ROOT}/current}"
BACKUP_SUCCESS_FILE="${BACKUP_SUCCESS_FILE:-${BACKUP_STATE_DIR}/last-success.txt}"
BACKUP_SUCCESS_PATH_FILE="${BACKUP_SUCCESS_PATH_FILE:-${BACKUP_STATE_DIR}/last-success-path.txt}"
REPORT_FILE="${REPORT_FILE:-${BACKUP_STATE_DIR}/monitor-last-report.txt}"
STATUS_FILE="${STATUS_FILE:-${BACKUP_STATE_DIR}/monitor-last-status.txt}"

require_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1" >&2
    exit 1
  }
}

normalize_path() {
  local raw_path="$1"
  if [[ -z "$raw_path" ]]; then
    return 0
  fi
  readlink -f "$raw_path" 2>/dev/null || printf '%s\n' "$raw_path"
}

timestamp_to_epoch() {
  local raw_ts="$1"
  if [[ "$raw_ts" =~ ^([0-9]{4})([0-9]{2})([0-9]{2})T([0-9]{2})([0-9]{2})([0-9]{2})Z$ ]]; then
    date -u -d "${BASH_REMATCH[1]}-${BASH_REMATCH[2]}-${BASH_REMATCH[3]} ${BASH_REMATCH[4]}:${BASH_REMATCH[5]}:${BASH_REMATCH[6]} UTC" +%s
    return 0
  fi
  date -u -d "$raw_ts" +%s
}

append_issue() {
  local level="$1"
  local message="$2"
  issues+=("${level}: ${message}")
  case "$level" in
    CRITICAL)
      status="critical"
      ;;
    WARN)
      if [[ "$status" == "ok" ]]; then
        status="warn"
      fi
      ;;
  esac
}

require_cmd systemctl
require_cmd curl
require_cmd date
require_cmd df
require_cmd awk
require_cmd readlink

issues=()
status="ok"

mkdir -p "$BACKUP_STATE_DIR"
chmod 700 "$BACKUP_STATE_DIR"

scheme="http"
if [[ "$MINIO_USE_SSL" == "true" ]]; then
  scheme="https"
fi
health_url="${scheme}://${MINIO_ENDPOINT}/minio/health/live"
now_iso="$(date -u +%Y%m%dT%H%M%SZ)"
now_epoch="$(date -u +%s)"

service_state="$(systemctl is-active "$MINIO_SERVICE" 2>/dev/null || true)"
if [[ "$service_state" != "active" ]]; then
  append_issue "CRITICAL" "MinIO service ${MINIO_SERVICE} is ${service_state:-unknown}"
fi

health_code="$(curl -fsS -o /dev/null -w '%{http_code}' --max-time 5 "$health_url" || true)"
if [[ "$health_code" != "200" ]]; then
  append_issue "CRITICAL" "Health endpoint check failed for ${health_url} (http=${health_code:-curl_error})"
fi

if [[ ! -d "$DATA_MOUNT" ]]; then
  append_issue "CRITICAL" "Data mount ${DATA_MOUNT} does not exist"
fi

if [[ ! -d "$MINIO_DATA_DIR" ]]; then
  append_issue "CRITICAL" "MinIO data directory ${MINIO_DATA_DIR} does not exist"
fi

data_usage_percent=""
if [[ -d "$DATA_MOUNT" ]]; then
  data_usage_percent="$(df -P "$DATA_MOUNT" | awk 'NR==2 {gsub(/%/, "", $5); print $5}')"
  if [[ -z "$data_usage_percent" ]]; then
    append_issue "CRITICAL" "Cannot read disk usage for ${DATA_MOUNT}"
  elif (( data_usage_percent >= DATA_USAGE_CRIT_PERCENT )); then
    append_issue "CRITICAL" "Disk usage ${data_usage_percent}% on ${DATA_MOUNT} exceeds critical threshold ${DATA_USAGE_CRIT_PERCENT}%"
  elif (( data_usage_percent >= DATA_USAGE_WARN_PERCENT )); then
    append_issue "WARN" "Disk usage ${data_usage_percent}% on ${DATA_MOUNT} exceeds warning threshold ${DATA_USAGE_WARN_PERCENT}%"
  fi
fi

backup_timer_state="$(systemctl is-active "$BACKUP_TIMER_NAME" 2>/dev/null || true)"
if [[ "$backup_timer_state" != "active" ]]; then
  append_issue "WARN" "Backup timer ${BACKUP_TIMER_NAME} is ${backup_timer_state:-unknown}"
fi

backup_timer_enabled="$(systemctl is-enabled "$BACKUP_TIMER_NAME" 2>/dev/null || true)"
if [[ "$backup_timer_enabled" != "enabled" ]]; then
  append_issue "WARN" "Backup timer ${BACKUP_TIMER_NAME} enabled state is ${backup_timer_enabled:-unknown}"
fi

last_backup_iso=""
last_backup_epoch=""
backup_age_hours=""
if [[ ! -f "$BACKUP_SUCCESS_FILE" ]]; then
  append_issue "CRITICAL" "Backup success marker is missing: ${BACKUP_SUCCESS_FILE}"
else
  last_backup_iso="$(tr -d '\r\n' < "$BACKUP_SUCCESS_FILE")"
  last_backup_epoch="$(timestamp_to_epoch "$last_backup_iso" 2>/dev/null || true)"
  if [[ -z "$last_backup_epoch" ]]; then
    append_issue "CRITICAL" "Backup success marker is invalid: ${last_backup_iso}"
  else
    backup_age_hours="$(( (now_epoch - last_backup_epoch) / 3600 ))"
    if (( backup_age_hours > BACKUP_MAX_AGE_HOURS )); then
      append_issue "CRITICAL" "Last successful backup is ${backup_age_hours}h old, over ${BACKUP_MAX_AGE_HOURS}h"
    fi
  fi
fi

last_success_path=""
last_success_real=""
if [[ ! -f "$BACKUP_SUCCESS_PATH_FILE" ]]; then
  append_issue "CRITICAL" "Backup success path marker is missing: ${BACKUP_SUCCESS_PATH_FILE}"
else
  last_success_path="$(tr -d '\r\n' < "$BACKUP_SUCCESS_PATH_FILE")"
  if [[ -z "$last_success_path" ]]; then
    append_issue "CRITICAL" "Backup success path marker is empty"
  elif [[ ! -d "$last_success_path" ]]; then
    append_issue "CRITICAL" "Last successful snapshot directory does not exist: ${last_success_path}"
  else
    last_success_real="$(normalize_path "$last_success_path")"
  fi
fi

current_link_target=""
current_link_real=""
if [[ ! -L "$BACKUP_CURRENT_LINK" ]]; then
  append_issue "WARN" "Current backup symlink is missing: ${BACKUP_CURRENT_LINK}"
else
  current_link_target="$(readlink "$BACKUP_CURRENT_LINK" 2>/dev/null || true)"
  current_link_real="$(normalize_path "$BACKUP_CURRENT_LINK")"
  if [[ -n "$last_success_real" && -n "$current_link_real" && "$last_success_real" != "$current_link_real" ]]; then
    append_issue "WARN" "Current backup symlink target does not match last successful snapshot"
  fi
fi

{
  printf 'timestamp=%s\n' "$now_iso"
  printf 'status=%s\n' "$status"
  printf 'minio_service=%s\n' "$MINIO_SERVICE"
  printf 'minio_service_state=%s\n' "${service_state:-unknown}"
  printf 'health_url=%s\n' "$health_url"
  printf 'health_http_code=%s\n' "${health_code:-curl_error}"
  printf 'data_mount=%s\n' "$DATA_MOUNT"
  printf 'data_usage_percent=%s\n' "${data_usage_percent:-unknown}"
  printf 'minio_data_dir=%s\n' "$MINIO_DATA_DIR"
  printf 'backup_root=%s\n' "$BACKUP_ROOT"
  printf 'backup_timer=%s\n' "$BACKUP_TIMER_NAME"
  printf 'backup_timer_state=%s\n' "${backup_timer_state:-unknown}"
  printf 'backup_timer_enabled=%s\n' "${backup_timer_enabled:-unknown}"
  printf 'backup_max_age_hours=%s\n' "$BACKUP_MAX_AGE_HOURS"
  printf 'last_backup_timestamp=%s\n' "${last_backup_iso:-missing}"
  printf 'last_backup_age_hours=%s\n' "${backup_age_hours:-unknown}"
  printf 'last_success_path=%s\n' "${last_success_path:-missing}"
  printf 'last_success_path_real=%s\n' "${last_success_real:-missing}"
  printf 'current_backup_target=%s\n' "${current_link_target:-missing}"
  printf 'current_backup_target_real=%s\n' "${current_link_real:-missing}"
  if (( ${#issues[@]} == 0 )); then
    printf 'issues=none\n'
  else
    printf 'issues_begin\n'
    for issue in "${issues[@]}"; do
      printf '%s\n' "$issue"
    done
    printf 'issues_end\n'
  fi
} | tee "$REPORT_FILE"

printf '%s\n' "$status" > "$STATUS_FILE"

if [[ "$status" == "critical" ]]; then
  exit 1
fi
