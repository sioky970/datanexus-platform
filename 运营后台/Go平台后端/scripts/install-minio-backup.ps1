param(
    [string]$HostAlias = "datanexus-server",
    [string]$RemoteScriptPath = "/usr/local/bin/datanexus-minio-backup.sh",
    [string]$BackupRoot = "/data/backups/minio",
    [int]$KeepSnapshots = 7,
    [string]$MinioEndpoint = "127.0.0.1:9000",
    [string]$MinioUseSSL = "false",
    [string]$TimerOnCalendar = "*-*-* 03:20:00",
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
$localBackupScript = Join-Path $scriptDir "minio-backup.sh"

if (-not (Test-Path $localBackupScript)) {
    throw "Missing file: $localBackupScript"
}

Invoke-Step "Upload backup script" {
    scp $localBackupScript "${HostAlias}:/tmp/datanexus-minio-backup.sh"
}

$runNowValue = if ($RunNow.IsPresent) { "1" } else { "0" }

$remoteScript = @"
set -e
sudo install -o root -g root -m 750 /tmp/datanexus-minio-backup.sh $RemoteScriptPath
sudo mkdir -p $BackupRoot/snapshots
sudo tee /etc/default/datanexus-minio-backup >/dev/null <<'EOF'
MINIO_ENV_FILE=/opt/datanexus/env/minio.env
BACKUP_ROOT=$BackupRoot
KEEP_SNAPSHOTS=$KeepSnapshots
MINIO_BUCKET=datanexus-files
MINIO_ALIAS=datanexus-local
MINIO_ENDPOINT=$MinioEndpoint
MINIO_USE_SSL=$MinioUseSSL
EOF
sudo chmod 600 /etc/default/datanexus-minio-backup
sudo tee /etc/systemd/system/datanexus-minio-backup.service >/dev/null <<'EOF'
[Unit]
Description=DataNexus MinIO Backup
After=network-online.target minio-datanexus.service
Wants=network-online.target

[Service]
Type=oneshot
User=root
Group=root
EnvironmentFile=/etc/default/datanexus-minio-backup
ExecStart=$RemoteScriptPath
EOF
sudo tee /etc/systemd/system/datanexus-minio-backup.timer >/dev/null <<'EOF'
[Unit]
Description=Run DataNexus MinIO backup daily

[Timer]
OnCalendar=$TimerOnCalendar
Persistent=true
RandomizedDelaySec=300
Unit=datanexus-minio-backup.service

[Install]
WantedBy=timers.target
EOF
sudo systemctl daemon-reload
sudo systemctl enable --now datanexus-minio-backup.timer
if [ "$runNowValue" = "1" ]; then
  sudo systemctl start datanexus-minio-backup.service
fi
sudo systemctl status datanexus-minio-backup.timer --no-pager -l | head -n 20
sudo find $BackupRoot -maxdepth 2 -mindepth 1 | sort || true
"@

Invoke-Step "Install systemd service and timer" {
    $remoteScript | ssh $HostAlias "bash -s"
}
