[CmdletBinding()]
param(
  [switch]$NoOpen,
  [int]$Port = 3001
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$sim = Join-Path $root "sim"
$exeName = if ($env:OS -eq "Windows_NT") { "duel-masters.exe" } else { "duel-masters" }
$exe = Join-Path $root "dist\$exeName"
$startedServer = $null
$tunnel = $null

function Find-Cloudflared {
  $command = Get-Command cloudflared -ErrorAction SilentlyContinue
  if ($command) { return $command.Source }

  $candidates = @(
    (Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Links\cloudflared.exe"),
    (Join-Path $env:ProgramFiles "cloudflared\cloudflared.exe"),
    (Join-Path ${env:ProgramFiles(x86)} "cloudflared\cloudflared.exe")
  )
  foreach ($candidate in $candidates) {
    if ($candidate -and (Test-Path $candidate)) { return $candidate }
  }
  return $null
}

try {
  $alreadyRunning = $false
  try {
    $health = Invoke-RestMethod "http://localhost:$Port/api/health" -TimeoutSec 2
    $alreadyRunning = $true
    Write-Host "Using the server already listening on port $Port ($($health.cards) cards)."
  } catch {
    $alreadyRunning = $false
  }

  if ($alreadyRunning -and $health.localDev) {
    throw "Stop the local development server before sharing a public tunnel."
  }

  if (-not $alreadyRunning) {
    if (-not (Test-Path $exe)) {
      Write-Host "No build found. Building first..."
      & (Join-Path $PSScriptRoot "build.ps1")
    }

    $serverLog = Join-Path $env:TEMP "duel-masters-server.log"
    $serverErr = Join-Path $env:TEMP "duel-masters-server.err.log"
    Remove-Item $serverLog, $serverErr -ErrorAction SilentlyContinue

    Write-Host "Starting the Duel Masters server on port $Port..."
    $startedServer = Start-Process -FilePath $exe `
      -ArgumentList @("-open=false", "-port=$Port") `
      -WorkingDirectory $sim `
      -RedirectStandardOutput $serverLog `
      -RedirectStandardError $serverErr `
      -WindowStyle Hidden `
      -PassThru

    $ready = $false
    for ($attempt = 0; $attempt -lt 40; $attempt += 1) {
      Start-Sleep -Milliseconds 500
      if ($startedServer.HasExited) { break }
      try {
        $health = Invoke-RestMethod "http://localhost:$Port/api/health" -TimeoutSec 2
        $ready = $true
        break
      } catch {
        # Keep waiting for the Go server to finish registering cards.
      }
    }

    if ($ready -and $health.localDev) { throw "Development mode cannot be shared publicly. Remove sim/.env or set local_dev=false and use a strong secret." }
    if (-not $ready) {
      throw "The server did not become healthy. See $serverLog and $serverErr."
    }
  }

  $cloudflared = Find-Cloudflared
  if (-not $cloudflared) {
    throw "cloudflared was not found. Install it with: winget install --id Cloudflare.cloudflared -e"
  }

  $tunnelOut = Join-Path $env:TEMP "duel-masters-tunnel.out.log"
  $tunnelErr = Join-Path $env:TEMP "duel-masters-tunnel.err.log"

  $publicUrl = $null
  $lastTunnelLog = ""
  for ($attempt = 1; $attempt -le 3; $attempt += 1) {
    if ($tunnel -and -not $tunnel.HasExited) {
      Stop-Process -Id $tunnel.Id -Force -ErrorAction SilentlyContinue
    }
    Remove-Item $tunnelOut, $tunnelErr -ErrorAction SilentlyContinue

    Write-Host "Opening a Cloudflare quick tunnel to http://localhost:$Port (attempt $attempt of 3) ..."
    $tunnel = Start-Process -FilePath $cloudflared `
      -ArgumentList @("tunnel", "--no-autoupdate", "--url", "http://localhost:$Port") `
      -RedirectStandardOutput $tunnelOut `
      -RedirectStandardError $tunnelErr `
      -WindowStyle Hidden `
      -PassThru

    for ($wait = 0; $wait -lt 100; $wait += 1) {
      Start-Sleep -Milliseconds 500
      $text = ""
      if (Test-Path $tunnelOut) { $text += Get-Content $tunnelOut -Raw }
      if (Test-Path $tunnelErr) { $text += Get-Content $tunnelErr -Raw }
      $match = [regex]::Match($text, "https://[a-z0-9-]+\.trycloudflare\.com")
      if ($match.Success) {
        $publicUrl = $match.Value
        break
      }
      if ($tunnel.HasExited) { break }
    }

    if ($publicUrl) { break }

    $lastTunnelLog = ""
    if (Test-Path $tunnelOut) { $lastTunnelLog += Get-Content $tunnelOut -Raw }
    if (Test-Path $tunnelErr) { $lastTunnelLog += Get-Content $tunnelErr -Raw }
    if ($attempt -lt 3) {
      if ($lastTunnelLog -match "429") {
        Write-Host "Cloudflare is rate-limiting new quick tunnels right now. Retrying in 8 seconds..."
      } else {
        Write-Host "No public URL yet. Retrying in 8 seconds..."
      }
      Start-Sleep -Seconds 8
    }
  }

  if (-not $publicUrl) {
    if ($lastTunnelLog) {
      Write-Host "Last cloudflared output:" -ForegroundColor DarkGray
      Write-Host $lastTunnelLog.Trim() -ForegroundColor DarkGray
    }
    throw "Cloudflare did not return a public URL. This is usually a temporary quick-tunnel rate limit; wait a few minutes and run this script again, or use a named tunnel. Logs: $tunnelOut and $tunnelErr."
  }

  Write-Host ""
  Write-Host "============================================================"
  Write-Host " Public URL: $publicUrl"
  Write-Host "============================================================"
  Write-Host "1. Open the URL and create a room."
  Write-Host "2. Copy the invite link (it looks like $publicUrl/room/ABC123)."
  Write-Host "3. Send it to three friends."
  Write-Host ""
  Write-Host "This quick-tunnel URL changes every time you restart the script."
  Write-Host "Keep this window open while you play. Press Enter to stop."

  if (-not $NoOpen) {
    Start-Process $publicUrl
  }

  Read-Host | Out-Null
} finally {
  if ($tunnel -and -not $tunnel.HasExited) {
    Write-Host "Stopping the tunnel..."
    Stop-Process -Id $tunnel.Id -Force -ErrorAction SilentlyContinue
  }
  if ($startedServer -and -not $startedServer.HasExited) {
    Write-Host "Stopping the server..."
    Stop-Process -Id $startedServer.Id -Force -ErrorAction SilentlyContinue
  }
}
