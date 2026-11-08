param(
    [string]$HostAlias = "datanexus-server",
    [string]$RemoteRoot = "/www/wwwroot/datanexus-platform-go",
    [string]$ServiceName = "datanexus-platform-go"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Assert-LastExitCode {
    param([string]$Action)

    if ($LASTEXITCODE -ne 0) {
        throw "$Action failed with exit code $LASTEXITCODE"
    }
}

function Invoke-Step {
    param(
        [string]$Title,
        [scriptblock]$Script
    )

    Write-Host "==> $Title"
    & $Script
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Split-Path -Parent $scriptDir

Push-Location $projectDir
try {
    Invoke-Step "Sync files to server" {
        $localFiles = @(
            (Get-ChildItem -Path $projectDir -File -Filter "*.go" | ForEach-Object { $_.FullName })
            (Join-Path $projectDir "go.mod")
            (Join-Path $projectDir "go.sum")
            (Join-Path $projectDir "README.md")
        )
        & scp @localFiles "${HostAlias}:$RemoteRoot/src/"
        Assert-LastExitCode "sync root files to server"

        $internalDir = Join-Path $projectDir "internal"
        if (Test-Path $internalDir) {
            & ssh $HostAlias "mkdir -p $RemoteRoot/src/internal"
            Assert-LastExitCode "create remote internal directory"

            & scp -r $internalDir "${HostAlias}:$RemoteRoot/src/"
            Assert-LastExitCode "sync internal directory to server"
        }
    }

    Invoke-Step "Build backend on server" {
        ssh $HostAlias "cd $RemoteRoot/src && go build -o $RemoteRoot/bin/datanexus-platform-backend ."
        Assert-LastExitCode "build backend on server"
    }

    Invoke-Step "Restart systemd service" {
        ssh $HostAlias "sudo systemctl restart $ServiceName && sudo systemctl is-active $ServiceName"
        Assert-LastExitCode "restart systemd service"
    }

    Invoke-Step "Check health endpoint" {
        # 单行命令直接传递，避免 PowerShell 管道编码把 BOM 带进 bash
        ssh $HostAlias "for i in 1 2 3 4 5; do curl -fsS http://127.0.0.1:8080/health && exit 0; sleep 1; done; exit 1"
        Assert-LastExitCode "check health endpoint"
    }
}
finally {
    Pop-Location
}