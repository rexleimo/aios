param([string]$Target, [ValidateSet('deny','restore')][string]$Mode)
$ErrorActionPreference = 'Stop'
$backup = $Target + '.fixture-dacl'
if ($Mode -eq 'deny') {
  $acl = Get-Acl -LiteralPath $Target
  [System.IO.File]::WriteAllText($backup, $acl.Sddl)
  $sid = [System.Security.Principal.WindowsIdentity]::GetCurrent().User
  $rule = New-Object System.Security.AccessControl.FileSystemAccessRule($sid, [System.Security.AccessControl.FileSystemRights]'WriteData,AppendData', [System.Security.AccessControl.AccessControlType]::Deny)
  $acl.AddAccessRule($rule)
  Set-Acl -LiteralPath $Target -AclObject $acl
} else {
  $acl = Get-Acl -LiteralPath $Target
  $acl.SetSecurityDescriptorSddlForm([System.IO.File]::ReadAllText($backup))
  Set-Acl -LiteralPath $Target -AclObject $acl
  Remove-Item -LiteralPath $backup
}
