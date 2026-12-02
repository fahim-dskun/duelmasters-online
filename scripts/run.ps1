[CmdletBinding()]
param(
  [switch]$NoOpen,
  [int]$Port = 0
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$sim = Join-Path $root "sim"
$exeName = if ($env:OS -eq "Windows_NT") { "duel-masters.exe" } else { "duel-masters" }
$exe = Join-Path $root "dist\$exeName"

if (-not (Test-Path $exe)) {
  Write-Host "No build found. Building first..."
  & (Join-Path $PSScriptRoot "build.ps1")
}

Push-Location $sim
try {
  $arguments = @()
  if ($NoOpen) { $arguments += "-open=false" }
  if ($Port -gt 0) { $arguments += "-port=$Port" }

  Write-Host "Starting Duel Masters from $sim"
  & $exe @arguments
} finally {
  Pop-Location
}
