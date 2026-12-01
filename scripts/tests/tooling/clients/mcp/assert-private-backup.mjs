import assert from 'node:assert/strict';
import fs from 'node:fs';
import { execFileSync } from 'node:child_process';

// Independent platform oracle: actual file DACL, never the writer's own claim.
export function assertPrivateBackup(file) {
  if (process.platform !== 'win32') {
    assert.equal(fs.statSync(file).mode & 0o777, 0o600);
    return;
  }
  const script = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$current = [System.Security.Principal.WindowsIdentity]::GetCurrent().User
$acl = Get-Acl -LiteralPath $env:AIOS_PRIVATE_BACKUP_TEST_FILE
$owner = $acl.GetOwner([System.Security.Principal.SecurityIdentifier])
$rules = @($acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier]))
$full = [System.Security.AccessControl.FileSystemRights]::FullControl
[pscustomobject]@{
  protected = [bool]$acl.AreAccessRulesProtected
  ownerIsCurrentUser = [bool]($owner.Value -eq $current.Value)
  ruleCount = $rules.Count
  allRulesCurrentUser = (@($rules | Where-Object { $_.IdentityReference.Value -ne $current.Value }).Count -eq 0)
  allRulesExplicit = (@($rules | Where-Object { $_.IsInherited }).Count -eq 0)
  allRulesFullControlAllow = (@($rules | Where-Object { $_.AccessControlType -ne 'Allow' -or $_.FileSystemRights -ne $full }).Count -eq 0)
} | ConvertTo-Json -Compress
`;
  const output = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')], {
    env: { ...process.env, AIOS_PRIVATE_BACKUP_TEST_FILE: file }, encoding: 'utf8', windowsHide: true, timeout: 15000,
  });
  assert.deepEqual(JSON.parse(output.replace(/^\uFEFF/u, '')), { protected: true, ownerIsCurrentUser: true, ruleCount: 1,
    allRulesCurrentUser: true, allRulesExplicit: true, allRulesFullControlAllow: true }, 'backup requires protected owner-only Windows DACL');
}
