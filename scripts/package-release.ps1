param(
  [string]$Out = (Join-Path (Resolve-Path (Join-Path $PSScriptRoot "..")).Path "dist/release")
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path

function Require-Command([string]$Name) {
  if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
    throw "Missing required command: $Name"
  }
}

function Invoke-Checked([string]$Command, [string[]]$Arguments) {
  $previousErrorActionPreference = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    & $Command @Arguments
    $exitCode = $LASTEXITCODE
  } finally {
    $ErrorActionPreference = $previousErrorActionPreference
  }
  if ($null -ne $exitCode -and $exitCode -ne 0) {
    throw ("Command failed with exit code {0}: {1} {2}" -f $exitCode, $Command, ($Arguments -join " "))
  }
}

# 中文注释：Windows 上 PATH 里排第一的通常是 Git Bash 附带的 GNU tar。GNU tar 把
# `C:\...` 当成 `host:path` 远程规格解析，报 "Cannot connect to C: resolve failed"。
# 系统自带的 bsdtar（System32\tar.exe）认盘符，所以 Windows 优先用它；
# 其他平台（含 Linux 上的 PowerShell Core）仍走 PATH。
function Resolve-Tar {
  if ($env:SystemRoot) {
    $systemTar = Join-Path $env:SystemRoot "System32\tar.exe"
    if (Test-Path -LiteralPath $systemTar) { return $systemTar }
  }
  return "tar"
}

Require-Command git
$TarCommand = Resolve-Tar
Require-Command $TarCommand
Require-Command npm
Require-Command node

$rexHarnessRoot = Join-Path $RootDir "rex-harness"
foreach ($required in @(
  (Join-Path $rexHarnessRoot "src/index.mjs"),
  (Join-Path $rexHarnessRoot "bin/rex-harness.mjs"),
  (Join-Path $rexHarnessRoot "skill-sources/rex-workflow/SKILL.md")
)) {
  if (-not (Test-Path -LiteralPath $required)) {
    throw "Missing required rex-harness runtime: $required. Initialize the submodule first: git -C `"$RootDir`" submodule update --init --recursive -- rex-harness"
  }
}

New-Item -Path $Out -ItemType Directory -Force | Out-Null

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("aios-release-" + [guid]::NewGuid().ToString("n"))
New-Item -Path $tmp -ItemType Directory -Force | Out-Null

try {
  $paths = @(
    "AGENTS.md",
    "CHANGELOG.md",
    "VERSION",
    "MOTION.md",
    "DESIGN.md",
    "vendor",
    ".nvmrc",
    ".node-version",
    ".npmrc",
    "package.json",
    "package-lock.json",
    "README.md",
    "README-zh.md",
    "skills-lock.json",
    "client-sources",
    "agent-sources",
    "skill-sources",
    "rex-harness",
    "config",
    "scripts",
    "mcp-server",
    "packages/debug-hub",
    "src",
    "apps/shell/README.md",
    "apps/shell/ui",
    ".claude/agents",
    ".codex/agents",
    ".opencode/agents",
    ".gemini/commands"
  )

  $archivePaths = @()
  foreach ($relPath in $paths) {
    $gitMatches = & git -C $RootDir ls-tree -r --name-only HEAD -- $relPath
    if ($LASTEXITCODE -ne 0) {
      throw "git ls-tree failed for release path: $relPath"
    }
    if ($gitMatches) {
      $archivePaths += $relPath
    }
  }

  $installSh = Join-Path $RootDir "scripts/aios-install.sh"
  $installPs1 = Join-Path $RootDir "scripts/aios-install.ps1"
  if (-not (Test-Path -LiteralPath $installSh)) { throw "Missing installer script: $installSh" }
  if (-not (Test-Path -LiteralPath $installPs1)) { throw "Missing installer script: $installPs1" }

  Copy-Item -LiteralPath $installSh -Destination (Join-Path $Out "aios-install.sh") -Force
  Copy-Item -LiteralPath $installPs1 -Destination (Join-Path $Out "aios-install.ps1") -Force

  $debugHubRoot = Join-Path $RootDir "packages/debug-hub"
  if (-not (Test-Path -LiteralPath (Join-Path $debugHubRoot "package.json"))) {
    throw "Missing required debug-hub package: $(Join-Path $debugHubRoot 'package.json')"
  }
  Write-Host "+ build debug-hub"
  Invoke-Checked -Command "npm" -Arguments @("--prefix", $debugHubRoot, "run", "build")

  $tarGz = Join-Path $Out "aios.tar.gz"
  $zip = Join-Path $Out "aios.zip"

  $tarPath = Join-Path $tmp "rex-cli.tar"
  $extractDir = Join-Path $tmp "extract"
  New-Item -Path $extractDir -ItemType Directory -Force | Out-Null

  Write-Host "+ git archive (tar) -> $tarPath"
  Invoke-Checked -Command "git" -Arguments (@("-C", $RootDir, "archive", "--format=tar", "--prefix=aios/", "-o", $tarPath, "HEAD") + $archivePaths)

  Write-Host "+ extract tar -> $extractDir"
  Invoke-Checked -Command $TarCommand -Arguments @("-xf", $tarPath, "-C", $extractDir)

  # 中文注释：git archive 不会展开 gitlink，单独物化 submodule 的固定提交。
  # Materialize the pinned submodule because git archive stores only a gitlink.
  $rexArchiveRoot = Join-Path $extractDir "aios/rex-harness"
  $rexGitDir = Join-Path $rexHarnessRoot ".git"
  if (Test-Path -LiteralPath $rexGitDir) {
    if (Test-Path -LiteralPath $rexArchiveRoot -PathType Leaf) {
      Remove-Item -LiteralPath $rexArchiveRoot -Force
    }
    $rexTarPath = Join-Path $tmp "rex-harness.tar"
    Invoke-Checked -Command "git" -Arguments @("-C", $rexHarnessRoot, "archive", "--format=tar", "--prefix=aios/rex-harness/", "-o", $rexTarPath, "HEAD")
    Invoke-Checked -Command $TarCommand -Arguments @("-xf", $rexTarPath, "-C", $extractDir)
  } else {
    New-Item -Path $rexArchiveRoot -ItemType Directory -Force | Out-Null
    Get-ChildItem -LiteralPath $rexHarnessRoot -Force |
      Where-Object { $_.Name -notin @('.git', 'node_modules', '.rex-harness') } |
      ForEach-Object { Copy-Item -LiteralPath $_.FullName -Destination $rexArchiveRoot -Recurse -Force }
  }
  if (-not (Test-Path -LiteralPath (Join-Path $extractDir "aios/rex-harness/src/index.mjs"))) {
    throw "Release archive did not materialize rex-harness/src/index.mjs"
  }

  Write-Host "+ stage verified native distribution and Go sources"
  Invoke-Checked -Command "node" -Arguments @((Join-Path $RootDir "scripts/prepare-native-release.mjs"), "--stage", (Join-Path $extractDir "aios"))

  # mcp-server/dist is generated output and must not be shipped in releases.
  $mcpDistArchive = Join-Path $extractDir "aios/mcp-server/dist"
  if (Test-Path -LiteralPath $mcpDistArchive) {
    Remove-Item -LiteralPath $mcpDistArchive -Recurse -Force
  }

  # Console UI build output is generated at install time, never shipped. The real
  # worktree ignores it, but a fixture or a forced add can still put it in git.
  $uiNextArchive = Join-Path $extractDir "aios/apps/shell/ui/.next"
  if (Test-Path -LiteralPath $uiNextArchive) {
    Remove-Item -LiteralPath $uiNextArchive -Recurse -Force
  }
  $uiTsbuildInfoArchive = Join-Path $extractDir "aios/apps/shell/ui/tsconfig.tsbuildinfo"
  if (Test-Path -LiteralPath $uiTsbuildInfoArchive) {
    Remove-Item -LiteralPath $uiTsbuildInfoArchive -Force
  }

  # Generated client projections and retired workflow code are materialized at install time.
  $legacySuperpowersArchive = Join-Path $extractDir "aios/scripts/lib/tooling/components/superpowers"
  if (Test-Path -LiteralPath $legacySuperpowersArchive) {
    Remove-Item -LiteralPath $legacySuperpowersArchive -Recurse -Force
  }

  # git archive omits ignored build output; materialize the bundled debug-hub dist.
  $debugArchiveRoot = Join-Path $extractDir "aios/packages/debug-hub"
  $debugDist = Join-Path $debugHubRoot "dist"
  if (-not (Test-Path -LiteralPath $debugDist)) {
    throw "debug-hub build did not produce: $debugDist"
  }
  New-Item -Path $debugArchiveRoot -ItemType Directory -Force | Out-Null
  Copy-Item -LiteralPath $debugDist -Destination $debugArchiveRoot -Recurse -Force
  foreach ($requiredDebugFile in @("dist/cli.js", "dist/server.js", "dist/ui.html")) {
    if (-not (Test-Path -LiteralPath (Join-Path $debugArchiveRoot $requiredDebugFile))) {
      throw "Release archive did not materialize packages/debug-hub/$requiredDebugFile"
    }
  }

  Write-Host "+ tar.gz -> $tarGz"
  Invoke-Checked -Command "node" -Arguments @((Join-Path $RootDir "scripts/write-release-archive.mjs"), "--tree", (Join-Path $extractDir "aios"), "--out", $tarGz, "--format", "tar.gz")

  Write-Host "+ zip -> $zip"
  # 中文注释：ready 输出只能由 archive writer 在完整校验后原子替换；失败时旧包必须原样保留。
  Invoke-Checked -Command "node" -Arguments @((Join-Path $RootDir "scripts/write-release-archive.mjs"), "--tree", (Join-Path $extractDir "aios"), "--out", $zip, "--format", "zip")

  $zipExtract = Join-Path $tmp "zip-check"
  # Windows PowerShell 5.1's Expand-Archive asks for the .NET 6 three-argument
  # overload and fails before extraction. The two-argument API is available on
  # the supported Windows PowerShell runtime and this destination is unique per run.
  Add-Type -AssemblyName System.IO.Compression.FileSystem
  [System.IO.Compression.ZipFile]::ExtractToDirectory($zip, $zipExtract)
  if (-not (Test-Path -LiteralPath (Join-Path $zipExtract "aios/rex-harness/src/index.mjs"))) {
    throw "Release ZIP did not materialize rex-harness/src/index.mjs"
  }

  Write-Host ""
  Write-Host "Done. Assets:"
  Get-ChildItem -LiteralPath $Out | Format-Table -AutoSize
}
finally {
  Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
