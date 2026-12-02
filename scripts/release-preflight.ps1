param(
  [string]$Tag = ""
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$VersionFile = Join-Path $RootDir "VERSION"
$ChangelogFile = Join-Path $RootDir "CHANGELOG.md"

function Show-Usage() {
  Write-Host @"
Usage:
  scripts/release-preflight.ps1 -Tag vX.Y.Z

Validates:
  - tag format is vX.Y.Z
  - VERSION matches X.Y.Z
  - CHANGELOG.md contains ## [X.Y.Z] - YYYY-MM-DD
  - root and MCP-server test/build checks pass
  - changed Skills have reproducible, committed training evidence
  - generated skill roots materialize from skill-sources via scripts/check-skills-sync.mjs
  - generated native outputs materialize from client-sources/native-base via scripts/check-native-sync.mjs
  - the rex-harness submodule checkout matches the recorded gitlink and its HEAD exists on the submodule remote
  - the recorded rex-harness gitlink is a published release on the submodule remote (tagged);
    untagged or unprovable blocks the host release, because the archive bundles that work tree
"@
}

function Invoke-NodeCheck([string]$ScriptPath, [string]$FailureMessage, [string[]]$Arguments = @()) {
  $stdoutFile = Join-Path $RootDir (".release-preflight-" + [guid]::NewGuid().ToString("n") + ".out")
  $stderrFile = Join-Path $RootDir (".release-preflight-" + [guid]::NewGuid().ToString("n") + ".err")
  try {
    $nodeExitCode = 1
    $previousErrorActionPreference = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
      & node $ScriptPath @Arguments > $stdoutFile 2> $stderrFile
      $nodeExitCode = $LASTEXITCODE
    } finally {
      $ErrorActionPreference = $previousErrorActionPreference
    }
    if ($nodeExitCode -ne 0) {
      # 失败时门自己的 JSON 带着每个 blocked Skill 的 reason/remedy；丢弃它就等于把
      # 操作者面对一句没有指向的报错（.sh 分支是直接透传 stdout 的）。
      foreach ($captured in @($stdoutFile, $stderrFile)) {
        if (Test-Path -LiteralPath $captured) {
          Get-Content -LiteralPath $captured | ForEach-Object { Write-Host $_ }
        }
      }
      throw $FailureMessage
    }
  } finally {
    Remove-Item -LiteralPath $stdoutFile -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $stderrFile -Force -ErrorAction SilentlyContinue
  }
}

function Invoke-NpmCheck([string]$WorkingDirectory, [string[]]$Arguments, [string]$FailureMessage) {
  Push-Location $WorkingDirectory
  try {
    & npm @Arguments
    if ($LASTEXITCODE -ne 0) {
      throw $FailureMessage
    }
  } finally {
    Pop-Location
  }
}

function Invoke-GitQuietDiff([string]$PathSpec) {
  $previousErrorActionPreference = $ErrorActionPreference
  try {
    $ErrorActionPreference = 'Continue'
    & git -C $RootDir diff --quiet -- $PathSpec 2>$null
    return $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $previousErrorActionPreference
  }
}

if (-not $Tag) {
  Show-Usage
  throw "-Tag is required"
}

if ($Tag -notmatch '^v([0-9]+)\.([0-9]+)\.([0-9]+)$') {
  throw "tag must match vX.Y.Z: $Tag"
}

if (-not (Test-Path -LiteralPath $VersionFile)) {
  throw "missing VERSION file: $VersionFile"
}
if (-not (Test-Path -LiteralPath $ChangelogFile)) {
  throw "missing CHANGELOG file: $ChangelogFile"
}

$Version = (Get-Content -LiteralPath $VersionFile -Raw).Trim()
$ExpectedVersion = $Tag.Substring(1)

if ($Version -ne $ExpectedVersion) {
  throw "VERSION mismatch: tag=$Tag VERSION=$Version"
}

$HeadingPattern = "^## \[$([regex]::Escape($ExpectedVersion))\] - [0-9]{4}-[0-9]{2}-[0-9]{2}$"
if (-not (Select-String -LiteralPath $ChangelogFile -Pattern $HeadingPattern -Quiet)) {
  throw "changelog missing matching release heading for $ExpectedVersion"
}

if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
  throw "missing required command: node"
}

foreach ($rexFile in @(
  (Join-Path $RootDir "rex-harness/package.json"),
  (Join-Path $RootDir "rex-harness/src/index.mjs"),
  (Join-Path $RootDir "rex-harness/bin/rex-harness.mjs"),
  (Join-Path $RootDir "rex-harness/skill-sources/rex-workflow/SKILL.md")
)) {
  if (-not (Test-Path -LiteralPath $rexFile)) {
    throw "missing required rex-harness release file: $rexFile. Initialize the submodule with: git -C `"$RootDir`" submodule update --init --recursive -- rex-harness"
  }
}

# 中文注释：与 sh 版一致——子模块 checkout 必须等于主仓 gitlink，且 HEAD 在远端可达。
if (Get-Command git -ErrorAction SilentlyContinue) {
  $subStatus = (& git -C $RootDir submodule status -- rex-harness 2>$null | Select-Object -First 1)
  if ($subStatus) {
    if ($subStatus -match '^[+\-U]') {
      throw "rex-harness submodule checkout does not match the recorded gitlink; sync it with: git -C `"$RootDir`" submodule update --init --recursive -- rex-harness"
    }
    $rexRoot = Join-Path $RootDir "rex-harness"
    $subHead = (& git -C $rexRoot rev-parse HEAD 2>$null)
    if ($LASTEXITCODE -eq 0 -and $subHead) {
      $subHead = "$subHead".Trim()
      $remoteRefs = & git -C $rexRoot ls-remote origin 2>$null
      if ($LASTEXITCODE -eq 0 -and $remoteRefs) {
        if (-not ($remoteRefs | Where-Object { "$_".Contains($subHead) })) {
          throw "rex-harness HEAD ($subHead) is not present on the submodule remote; push rex-harness before releasing"
        }
      } else {
        Write-Warning "cannot reach the rex-harness remote (offline?); skipping the pushed-commit gate"
      }
    }
    # 中文注释：与 sh 版一致——gitlink 必须命中子模块远端的一个 tag（已发布版本），
    # 证不了就拦下；宿主 release 打包的是子模块工作树内容。
    $subGitlink = (& git -C $RootDir rev-parse HEAD:rex-harness 2>$null)
    if ($LASTEXITCODE -eq 0 -and $subGitlink) {
      $subGitlink = "$subGitlink".Trim()
      $tagRefs = & git -C $rexRoot ls-remote --tags origin 2>$null
      if ($LASTEXITCODE -eq 0 -and $tagRefs) {
        $gateInput = ($tagRefs -join "`n")
        $tmpTags = New-TemporaryFile
        Set-Content -Path $tmpTags -Value $gateInput -Encoding utf8
        & node (Join-Path $RootDir "scripts/check-release-submodule.mjs") --commit $subGitlink --tags-file $tmpTags 2>$null | Out-Null
        $gateRc = $LASTEXITCODE
        Remove-Item $tmpTags -ErrorAction SilentlyContinue
        if ($gateRc -ne 0) {
          throw "rex-harness gitlink ($subGitlink) is not a published release on the submodule remote (or cannot be proven); tag + release rex-harness first, then cut the host release"
        }
      } else {
        Write-Warning "cannot reach the rex-harness remote for tags (offline?); skipping the published-release gate"
      }
    }
  }
}

Invoke-NodeCheck `
  -ScriptPath (Join-Path $RootDir "scripts/check-skills-sync.mjs") `
  -Arguments @("--materialize-temp") `
  -FailureMessage "skills sync drift detected; run: node scripts/sync-skills.mjs"

Invoke-NodeCheck `
  -ScriptPath (Join-Path $RootDir "scripts/check-native-sync.mjs") `
  -Arguments @("--materialize-temp") `
  -FailureMessage "native sync drift detected; run: node scripts/sync-native.mjs"

Invoke-NpmCheck `
  -WorkingDirectory $RootDir `
  -Arguments @("run", "test:scripts") `
  -FailureMessage "root release test suite failed: npm run test:scripts"

$NativeGoMod = Join-Path $RootDir "packages/aios-native/go.mod"
$NativeBrowserDir = Join-Path $RootDir "packages/aios-native/internal/transport/browser"
if ((Test-Path -LiteralPath $NativeGoMod) -and (Test-Path -LiteralPath $NativeBrowserDir)) {
  $NativeDir = Join-Path $RootDir "packages/aios-native"
  Push-Location $NativeDir
  $previousErrorActionPreference = $ErrorActionPreference
  $prevCgo = $env:CGO_ENABLED
  try {
    $ErrorActionPreference = "Continue"
    $env:CGO_ENABLED = "0"
    & go test -count=1 ./internal/transport/browser/...
    $goExit = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $previousErrorActionPreference
    if ($null -eq $prevCgo) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $prevCgo }
    Pop-Location
  }
  if ($goExit -ne 0) {
    throw "Pure-Go browser MCP verification failed: go test ./internal/transport/browser/..."
  }
}

& git -C $RootDir rev-parse --verify --quiet HEAD^ *> $null
if ($LASTEXITCODE -ne 0) {
  throw "release training verification requires a parent commit"
}
$trainingBase = (& git -C $RootDir describe --tags --abbrev=0 --match "v[0-9]*" HEAD^ 2>$null).Trim()
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($trainingBase)) {
  $trainingBase = "HEAD^"
}
Invoke-NodeCheck `
  -ScriptPath (Join-Path $RootDir "scripts/aios.mjs") `
  -Arguments @("skill", "verify-training", "--changed", "--base", $trainingBase, "--json") `
  -FailureMessage "changed Skills lack reproducible training evidence validated against base: $trainingBase - re-certify each blocked Skill at that base (see its remedy field above): node scripts/aios.mjs skill certify --skill <id> --base $trainingBase"

$AgentManifest = Join-Path $RootDir "agent-sources/manifest.json"
$HasAgentManifest = Test-Path -LiteralPath $AgentManifest
if ($HasAgentManifest) {
  if ((Invoke-GitQuietDiff "scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json") -ne 0) {
    throw "agent export drift detected; run: node scripts/generate-orchestrator-agents.mjs --export-only and commit scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json"
  }
  Invoke-NodeCheck `
    -ScriptPath (Join-Path $RootDir "scripts/generate-orchestrator-agents.mjs") `
    -Arguments @("--export-only") `
    -FailureMessage "agent export regeneration failed; run: node scripts/generate-orchestrator-agents.mjs --export-only"
  if ((Invoke-GitQuietDiff "scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json") -ne 0) {
    throw "agent export drift detected; run: node scripts/generate-orchestrator-agents.mjs --export-only and commit scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json"
  }
}

Write-Host "[ok] release preflight passed for $Tag"
Write-Host "  VERSION:   $Version"
Write-Host "  CHANGELOG: has ## [$ExpectedVersion] - YYYY-MM-DD"
Write-Host "  SKILLS:    generated roots match skill-sources/"
Write-Host "  NATIVE:    generated native outputs match client-sources/native-base/"
Write-Host "  REX:       rex-harness planning kernel is materialized"
Write-Host "  TESTS:     root and MCP-server verification passed"
Write-Host "  TRAINING:  changed Skill evidence recomputed since $trainingBase"
if ($HasAgentManifest) {
  Write-Host "  AGENTS:    export-only regeneration passed"
}
