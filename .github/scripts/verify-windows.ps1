# Verify one local package against the candidate core, or exercise both
# generated storage modes separately when called by the core repository.
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string] $Core,
    [string[]] $Package = @(),
    [string[]] $WithPackage = @()
)
$ErrorActionPreference = 'Stop'

function Invoke-Checked([string] $Tool, [string[]] $Arguments) {
    & $Tool @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "$Tool $($Arguments -join ' ') exited with status $LASTEXITCODE"
    }
}

$corePath = (Resolve-Path -LiteralPath $Core).Path
$packagePaths = @($Package | ForEach-Object { (Resolve-Path -LiteralPath $_).Path })
$dependencyPaths = @($WithPackage | ForEach-Object { (Resolve-Path -LiteralPath $_).Path })
if ((go env GOVERSION).Trim() -ne 'go1.26.11') { throw 'Go 1.26.11 is required' }
if ((node --version).Trim() -notmatch '^v22\.') { throw 'Node 22 is required' }
$null = Get-Command tygo -ErrorAction Stop
$work = Join-Path ([System.IO.Path]::GetTempPath()) ("gorazana-windows-" + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $work
$cli = Join-Path $work 'gorazana.exe'
Push-Location -LiteralPath $corePath
try {
    Invoke-Checked go @('build', '-o', $cli, './cmd/gorazana')
    Invoke-Checked go @('test','-count=1','./internal/appinit','./testbench','-run','TestWindowsJunction|TestFailedAppCleanup|TestCleanupRetries|TestBenchRejectsConcurrent|TestMissingCheckout')
} finally { Pop-Location }

Push-Location -LiteralPath $work
try {
    Invoke-Checked $cli @('new','smokeapp','--core',$corePath,'--skip-frontend','--no-interaction')
    if (-not (Test-Path -LiteralPath 'smokeapp/.env' -PathType Leaf)) { throw 'New application is missing its .env' }
    if ($packagePaths.Count -eq 0) {
        foreach ($mode in @('plain','tenant')) {
            $key = "fixture$mode"
            Invoke-Checked $cli @('new-package',$key,'--group','records','--storage',$mode)
            $packagePaths += (Resolve-Path -LiteralPath $key).Path
        }
    }
    foreach ($checkout in $packagePaths) {
        Invoke-Checked $cli @('testbench','init','--core',$corePath)
        Invoke-Checked $cli (@('testbench','add') + $dependencyPaths + @($checkout))
        Invoke-Checked $cli @('testbench','test',$checkout)
        Invoke-Checked $cli @('testbench','reset')
        foreach ($source in (@($checkout) + $dependencyPaths)) {
            if (-not (Test-Path -LiteralPath (Join-Path $source 'module.json'))) { throw "Bench reset removed package source $source" }
        }
    }
} finally {
    Pop-Location
}
# Clean the owned run directory after all checks pass. Failed runs retain it
# for inspection until the runner is recycled.
Remove-Item -LiteralPath $work -Recurse -Force
