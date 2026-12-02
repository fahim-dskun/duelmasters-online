[CmdletBinding()]
param(
  [switch]$NoInstall
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$sim = Join-Path $root "sim"
$web = Join-Path $root "web"
$interface = Join-Path $root "packages\duel-interface"
$dev = Join-Path $root ".dev"

function Ensure-NodeModules {
  param([string]$Directory)

  if (Test-Path (Join-Path $Directory "node_modules")) { return }
  if ($NoInstall) { throw "Missing node_modules in $Directory (run without -NoInstall)." }

  Push-Location $Directory
  try {
    npm ci --no-fund --no-audit
    if ($LASTEXITCODE -ne 0) { throw "npm ci failed in $Directory" }
  } finally {
    Pop-Location
  }
}

Ensure-NodeModules $interface
Ensure-NodeModules $dev

Push-Location $interface
try {
  npm run build
  if ($LASTEXITCODE -ne 0) { throw "Shared UI build failed" }
} finally {
  Pop-Location
}

$existing = $null
try { $existing = Invoke-RestMethod "http://127.0.0.1:3001/api/health" -TimeoutSec 2 } catch { }
if ($existing) { throw "Port 3001 already has a game server. Stop it before starting the simulator." }
$devSecret = [Guid]::NewGuid().ToString("N") + [Guid]::NewGuid().ToString("N")
$previousSecret = $env:VITE_DUEL_SECRET
$previousURL = $env:VITE_DUEL_WS_URL
$env:VITE_DUEL_SECRET = $devSecret
$env:VITE_DUEL_WS_URL = "ws://127.0.0.1:3001"
$server = Start-Job -ScriptBlock {
  param($Directory, $DevSecret)
  Set-Location $Directory
  $env:secret = $DevSecret
  $env:local_dev = "true"
  go run ./cmd/duel-masters -open=false -port=3001
} -ArgumentList $sim, $devSecret

try {
  Write-Host "Waiting for the Go server..."
  $ready = $false
  for ($attempt = 0; $attempt -lt 40; $attempt += 1) {
    Start-Sleep -Milliseconds 500
    try {
      Invoke-RestMethod "http://127.0.0.1:3001/api/health" -TimeoutSec 2 | Out-Null
      $ready = $true
      break
    } catch {
      # Keep waiting.
    }
  }
  if (-not $ready) {
    throw "The Go server did not start. Check the job output with: Receive-Job -Id $($server.Id)"
  }

  Write-Host ""
  Write-Host "Development harness: http://127.0.0.1:5173/"
  Write-Host "Build the web app separately with: npm run build (inside web/)"
  Write-Host "Press Ctrl+C to stop both servers."
  Write-Host ""

  Push-Location $dev
  try {
    npm run dev
  } finally {
    Pop-Location
  }
} finally {
  Stop-Job $server -ErrorAction SilentlyContinue
  Remove-Job $server -Force -ErrorAction SilentlyContinue
  $env:VITE_DUEL_SECRET = $previousSecret
  $env:VITE_DUEL_WS_URL = $previousURL
}
