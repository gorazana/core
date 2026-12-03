param([Parameter(Mandatory = $true)][string]$LiteralPath)

$ErrorActionPreference = 'Stop'
$item = Get-Item -LiteralPath $LiteralPath -Force -ErrorAction Stop
[Console]::Out.Write($item.LinkType)
