param([string]$Installer, [string]$InstallDir, [string]$Asset, [string]$Scenario, [switch]$OneLiner)
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$OutputEncoding = [Console]::OutputEncoding
$ErrorActionPreference = 'Stop'
$global:S7Install = $InstallDir
$global:S7Scenario = $Scenario
$global:S7Faulted = $false
# No real process or profile inspection. The installer still executes its public flow.
function global:Get-CimInstance { param([string]$ClassName) return @() }
function global:Stop-Process { throw 'Unexpected holder termination' }
function Test-S7Restore([string]$Source) {
  return $Source.StartsWith($global:S7Install + '.retired-', [StringComparison]::OrdinalIgnoreCase) -and
    (($Source -replace '\\','/') -match '/\.browser-profiles$')
}
function Invoke-S7Fault([string]$Source, [string]$Destination) {
  if (-not (Test-S7Restore $Source)) { return $false }
  if ($global:S7Scenario -eq 'partial-copy') {
    Microsoft.PowerShell.Management\New-Item -Path $Destination -ItemType Directory -Force | Out-Null
    [IO.File]::WriteAllText((Join-Path $Destination 'user.txt'), 'partial')
    $global:S7Faulted = $true
    throw 'synthetic restore copy failure after earlier item'
  }
  return $false
}
function global:Copy-Item {
  [CmdletBinding(SupportsShouldProcess=$true)]param([string]$LiteralPath, [string]$Destination, [switch]$Recurse, [switch]$Force)
  Invoke-S7Fault $LiteralPath $Destination | Out-Null
  Microsoft.PowerShell.Management\Copy-Item @PSBoundParameters
  if ((Test-S7Restore $LiteralPath) -and $global:S7Scenario -eq 'readback-mismatch') {
    [IO.File]::WriteAllText((Join-Path $Destination 'user.txt'), 'tampered-same-length')
    $global:S7Faulted = $true
  }
}
function global:Move-Item {
  [CmdletBinding(SupportsShouldProcess=$true)]param([string]$LiteralPath, [string]$Destination, [switch]$Force)
  Invoke-S7Fault $LiteralPath $Destination | Out-Null
  Microsoft.PowerShell.Management\Move-Item @PSBoundParameters
  if ((Test-S7Restore $LiteralPath) -and $global:S7Scenario -eq 'readback-mismatch') {
    [IO.File]::WriteAllText((Join-Path $Destination 'user.txt'), 'tampered-same-length')
    $global:S7Faulted = $true
  }
}
function global:Get-FileHash {
  [CmdletBinding()]param([string]$LiteralPath, [string]$Algorithm)
  if ($global:S7Scenario -eq 'inventory-error' -and $LiteralPath -eq (Join-Path $global:S7Install '.browser-profiles/user.txt')) {
    $global:S7Faulted = $true
    throw 'synthetic readback inventory denied'
  }
  Microsoft.PowerShell.Utility\Get-FileHash @PSBoundParameters
}
function global:New-Item {
  [CmdletBinding(SupportsShouldProcess=$true)]param([string]$Path, [Alias('Type')][string]$ItemType, [switch]$Force)
  if ($global:S7Scenario -eq 'parent-error' -and $Path -eq (Join-Path $global:S7Install 'mcp-server')) {
    $global:S7Faulted = $true
    throw 'synthetic restore parent denied'
  }
  Microsoft.PowerShell.Management\New-Item @PSBoundParameters
}
function global:Remove-Item {
  [CmdletBinding(SupportsShouldProcess=$true)]param([Alias('Path')][string]$LiteralPath, [switch]$Recurse, [switch]$Force)
  if ($global:S7Scenario -eq 'cleanup-warning' -and $LiteralPath.StartsWith($global:S7Install + '.retired-')) {
    $global:S7Faulted = $true
    throw 'synthetic retired cleanup denied'
  }
  Microsoft.PowerShell.Management\Remove-Item @PSBoundParameters
}
try {
  if ($OneLiner) {
    $env:AIOS_INSTALL_DIR = $InstallDir
    $env:AIOS_ASSET_URL = $Asset
    $env:AIOS_WRAP_MODE = 'off'
    Get-Content -LiteralPath $Installer -Raw -Encoding UTF8 | Invoke-Expression
  } else {
    & $Installer -InstallDir $InstallDir -AssetUrl $Asset -WrapMode off
  }
} finally {
  Write-Host ('S7_FIXTURE_FAULT=' + $global:S7Faulted)
}
