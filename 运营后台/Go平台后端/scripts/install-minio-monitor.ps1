param(
    [string]$HostAlias = "datanexus-server",
    [string]$RemoteScriptPath = "/usr/local/bin/datanexus-minio-monitor.sh",
    [string]$BackupRoot = "/data/backups/minio",
    [string]$DataMount = "/data",
    [string]$MinioDataDir = "/data/minio",
    [int]$BackupMaxAgeHours = 30,
    [int]$DataUsageWarnPercent = 80,
    [int]$DataUsageCritPercent = 90,
    [string]$MinioService = "minio-datanexus",
    [string]$MinioEndpoint = "127.0.0.1:9000",
    [string]$MinioUseSSL = "false",
    [string]$TimerOnCalendar = "*-*-* *:00:00",
    [switch]$RunNow
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Invoke-Step {
    param(
        [string]$Title,
        [scriptblock]$Script
    )

    Write-Host "==> $Title"
    & $Script
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$localMonitorScript = Join-Path $scriptDir "minio-monitor.sh"

if (-not (Test-Path $localMonitorScript)) {
    throw "Missing file: $localMonitorScript"
}

Invoke-Step "Upload monitor script" {
    scp $localMonitorScript "${HostAlias}:/tmp/datanexus-minio-monitor.sh"
}

$runNowValue = if ($RunNow.IsPresent) { "1" } else { "0" }

$remoteScript = @"
set -e
sudo install -o root -g root -m 750 /tmp/datanexus-minio-monitor.sh $RemoteScriptPath
sudo mkdir -p $BackupRoot/state
sudo tee /etc/default/datanexus-minio-monitor >/dev/null <<'EOF'
MINIO_SERVICE=$MinioService
MINIO_ENDPOINT=$MinioEndpoint
MINIO_USE_SSL=$MinioUseSSL
DATA_MOUNT=$DataMount
MINIO_DATA_DIR=$MinioDataDir
BACKUP_ROOT=$BackupRoot
BACKUP_STATE_DIR=$BackupRoot/state
BACKUP_MAX_AGE_HOURS=$BackupMaxAgeHours
DATA_USAGE_WARN_PERCENT=$DataUsageWarnPercent
DATA_USAGE_CRIT_PERCENT=$DataUsageCritPercent
BACKUP_TIMER_NAME=datanexus-minio-backup.timer
EOF
sudo chmod 600 /etc/default/datanexus-minio-monitor
sudo tee /etc/systemd/system/datanexus-minio-monitor.service >/dev/null <<'EOF'
[Unit]
Description=DataNexus MinIO Runtime Monitor
After=network-online.target $MinioService.service
Wants=network-online.target

[Service]
Type=oneshot
User=root
Group=root
EnvironmentFile=/etc/default/datanexus-minio-monitor
ExecStart=$RemoteScriptPath
EOF
sudo tee /etc/systemd/system/datanexus-minio-monitor.timer >/dev/null <<'EOF'
[Unit]
Description=Run DataNexus MinIO runtime monitor hourly

[Timer]
OnCalendar=$TimerOnCalendar
Persistent=true
RandomizedDelaySec=180
Unit=datanexus-minio-monitor.service

[Install]
WantedBy=timers.target
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now datanexus-minio-monitor.timer
if [ "$runNowValue" = "1" ]; then
  sudo systemctl start datanexus-minio-monitor.service
fi
sudo systemctl status datanexus-minio-monitor.timer --no-pager -l | head -n 20
sudo test -f $BackupRoot/state/monitor-last-report.txt && sudo tail -n 40 $BackupRoot/state/monitor-last-report.txt || true
"@

Invoke-Step "Install systemd service and timer" {
    $remoteScript | ssh $HostAlias "bash -s"
}
