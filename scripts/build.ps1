# 构建带控制台的 Hub 二进制。
$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
& (Join-Path $PSScriptRoot "build-console.ps1")

Push-Location $root
try {
    New-Item -ItemType Directory -Force -Path "bin" | Out-Null
    go build -o bin/hub.exe ./cmd/hub
    Write-Host "已生成 bin/hub.exe"
} finally {
    Pop-Location
}
