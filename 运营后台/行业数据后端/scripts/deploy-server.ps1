param(
    [string]$HostAlias = "datanexus-server",
    [string]$RemoteRoot = "/www/wwwroot/datanexus-industry-go",
    [string]$ServiceName = "datanexus-industry-go"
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
    param([string]$Title, [scriptblock]$Script)
    Write-Host "==> $Title"
    & $Script
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Split-Path -Parent $scriptDir

Push-Location $projectDir
try {
    Invoke-Step "Sync source files to server" {
        $localFiles = @(
            (Get-ChildItem -Path $projectDir -File -Filter "*.go" | ForEach-Object { $_.FullName })
            (Join-Path $projectDir "go.mod")
            (Join-Path $projectDir "go.sum")
        )
        & scp $localFiles "${HostAlias}:$RemoteRoot/src/"
        Assert-LastExitCode "sync source files to server"
    }

    Invoke-Step "Build backend on server" {
        ssh $HostAlias "cd $RemoteRoot/src && go build -o $RemoteRoot/bin/datanexus-industry-backend ."
        Assert-LastExitCode "build backend on server"
    }

    Invoke-Step "Restart systemd service" {
        ssh $HostAlias "sudo systemctl restart $ServiceName && sudo systemctl is-active $ServiceName"
        Assert-LastExitCode "restart systemd service"
    }

    Invoke-Step "Check health endpoint" {
        # 用单行循环避免 here-string 的 BOM 导致 bash 语法错
        ssh $HostAlias "for i in 1 2 3 4 5; do curl -fsS http://127.0.0.1:8082/health && exit 0; sleep 1; done; exit 1"
        Assert-LastExitCode "check health endpoint"
    }
}
finally {
    Pop-Location
}
