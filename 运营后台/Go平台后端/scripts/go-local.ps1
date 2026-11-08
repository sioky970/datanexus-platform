param(
    [ValidateSet("version", "env", "build", "run", "fmt", "test", "gopls")]
    [string]$Action = "build"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Get-GoBinary {
    $command = Get-Command go -ErrorAction SilentlyContinue
    if ($command -and $command.Source) {
        return $command.Source
    }

    $fallback = 'C:\Program Files\Go\bin\go.exe'
    if (Test-Path $fallback) {
        return $fallback
    }

    throw 'Go toolchain not found. Install Go first or verify C:\Program Files\Go\bin\go.exe exists.'
}

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Split-Path -Parent $scriptDir
$go = Get-GoBinary

$goBinDir = 'C:\Program Files\Go\bin'
if (-not (($env:Path -split ';') -contains $goBinDir)) {
    $env:Path = ('{0};{1}' -f $goBinDir, $env:Path)
}
if (-not $env:GOPATH) {
    $env:GOPATH = Join-Path $env:USERPROFILE 'go'
}
$gobin = Join-Path $env:GOPATH 'bin'
if (-not (($env:Path -split ';') -contains $gobin)) {
    $env:Path = ('{0};{1}' -f $gobin, $env:Path)
}

Push-Location $projectDir
try {
    switch ($Action) {
        "version" {
            & $go version
        }
        "env" {
            & $go env GOPATH GOROOT GOMODCACHE GOCACHE
        }
        "build" {
            & $go build ./...
        }
        "run" {
            & $go run .
        }
        "fmt" {
            & $go fmt ./...
        }
        "test" {
            & $go test ./...
        }
        "gopls" {
            & $go install golang.org/x/tools/gopls@latest
            & (Join-Path $gobin 'gopls.exe') version
        }
    }
}
finally {
    Pop-Location
}
