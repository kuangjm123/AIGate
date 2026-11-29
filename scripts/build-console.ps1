# 构建控制台并复制到 Hub 的嵌入目录。
# 之后 go build / go run ./cmd/hub 就会带上控制台。

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$web = Join-Path $root "web"
$assets = Join-Path $root "internal/hub/consoleweb/assets"

Push-Location $web
try {
    if (Test-Path "package-lock.json") {
        npm ci
    } else {
        npm install
    }
    npm run build
} finally {
    Pop-Location
}

New-Item -ItemType Directory -Force -Path $assets | Out-Null
Get-ChildItem -LiteralPath $assets -Force |
    Where-Object { $_.Name -ne ".gitkeep" } |
    Remove-Item -Recurse -Force

Copy-Item -Path (Join-Path $web "dist/*") -Destination $assets -Recurse -Force

Write-Host "控制台已复制到 $assets"
Write-Host "现在运行: go run ./cmd/hub --role=control ..."
