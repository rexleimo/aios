param([Parameter(Mandatory=$true)][int]$Port)
$ErrorActionPreference='Stop'
$connection=Get-NetTCPConnection -State Listen -LocalPort $Port | Where-Object { $_.LocalAddress -eq '127.0.0.1' }
$rows=@()
foreach($socketEntry in $connection){
  $ownerNumber=[int]$socketEntry.OwningProcess
  $ownerProcess=Get-CimInstance Win32_Process -Filter "ProcessId = $ownerNumber"
  $rows+=@{pid=$ownerNumber;parent=[int]$ownerProcess.ParentProcessId;executable=$ownerProcess.ExecutablePath;created=$ownerProcess.CreationDate.ToUniversalTime().ToString('O')}
}
ConvertTo-Json -InputObject @($rows) -Compress
