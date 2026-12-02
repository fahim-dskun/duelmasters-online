[CmdletBinding()]
param(
  [switch]$SkipTests
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$sim = Join-Path $root "sim"
$web = Join-Path $root "web"
$interface = Join-Path $root "packages\duel-interface"
$dist = Join-Path $root "dist"

function Ensure-NodeModules {
  param([string]$Directory)

  if (Test-Path (Join-Path $Directory "node_modules")) {
    return
  }

  Write-Host "Installing dependencies in $Directory"
  Push-Location $Directory
  try {
    if (Test-Path (Join-Path $Directory "package-lock.json")) {
      npm ci --no-fund --no-audit
      if ($LASTEXITCODE -ne 0) { throw "npm ci failed in $Directory" }
    } else {
      npm install --no-fund --no-audit
      if ($LASTEXITCODE -ne 0) { throw "npm install failed in $Directory" }
    }
  } finally {
    Pop-Location
  }
}

Write-Host "== Building the shared duel interface =="
Ensure-NodeModules $interface
Push-Location $interface
try {
  npm run build
  if ($LASTEXITCODE -ne 0) { throw "Frontend build failed in $(Get-Location)" }
} finally {
  Pop-Location
}

Write-Host "== Building the browser app =="
Ensure-NodeModules $web
Push-Location $web
try {
  npm run build
  if ($LASTEXITCODE -ne 0) { throw "Frontend build failed in $(Get-Location)" }
} finally {
  Pop-Location
}

Write-Host "== Embedding the browser app in the Go server =="
$webTarget = Join-Path $sim "api\webdist"
New-Item -ItemType Directory -Force -Path $webTarget | Out-Null
Get-ChildItem $webTarget -Force | Where-Object { $_.Name -ne ".gitkeep" } | Remove-Item -Recurse -Force
Copy-Item (Join-Path $web "dist\*") $webTarget -Recurse -Force

if (-not $SkipTests) {
  Write-Host "== Running the Go test suite =="
  Push-Location $sim
  try {
    go test ./... -count=1 -timeout 180s
    if ($LASTEXITCODE -ne 0) { throw "Go test suite failed" }
  } finally {
    Pop-Location
  }
}

Write-Host "== Building the single executable =="
New-Item -ItemType Directory -Force -Path $dist | Out-Null
$exeName = if ($env:OS -eq "Windows_NT") { "duel-masters.exe" } else { "duel-masters" }
$exePath = Join-Path $dist $exeName
Push-Location $sim
try {
  $previousCgo = $env:CGO_ENABLED
  $env:CGO_ENABLED = "0"
  try {
    go build -trimpath -ldflags="-s -w" -o $exePath ./cmd/duel-masters
    if ($LASTEXITCODE -ne 0) { throw "Go executable build failed" }
  } finally {
    $env:CGO_ENABLED = $previousCgo
  }
} finally {
  Pop-Location
}

Write-Host ""
Write-Host "Built $exePath"
Write-Host "Run it with: powershell -ExecutionPolicy Bypass -File scripts/run.ps1"
Write-Host "Share it with: powershell -ExecutionPolicy Bypass -File scripts/share.ps1"
