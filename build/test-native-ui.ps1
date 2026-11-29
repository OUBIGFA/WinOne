param(
    [ValidateSet('desktop-mygo','result-ui','nativeui')][string[]]$Modules=@('desktop-mygo','result-ui','nativeui'),
    [string[]]$Packages=@('./...'),
    [string]$Run='.',
    [string]$GoExe='dist/resources/tools/go-1.27.3/bin/go.exe'
)
# Targeted native regression entry; production builds still run the full suite.
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
$goPath=if([IO.Path]::IsPathRooted($GoExe)){$GoExe}else{Join-Path $root $GoExe}
$go=(Get-Command $goPath).Source
$priorRoot=$env:GOROOT; $priorCache=$env:GOCACHE
try {
    $env:GOROOT=Split-Path -Parent (Split-Path -Parent $go)
    $env:GOCACHE=Join-Path $root 'dist/resources/cache/go'
    & (Join-Path $PSScriptRoot 'prepare-branding.ps1') -GoExe $go
    & (Join-Path $PSScriptRoot 'prepare-mygo-filedrop.ps1') -GoExe $go
    foreach($module in $Modules) {
        # Nested Go modules are not included by their consumers' ./... tests.
        $relative=if($module -eq 'nativeui'){'modules/nativeui'}else{'apps/'+$module}
        Push-Location (Join-Path $root $relative)
        try {
            # PowerShell 5 turns redirected compiler stderr into errors. Keep
            # the real diagnostics, then fail on Go's exit code as other gates do.
            $previousErrorPreference=$ErrorActionPreference
            try {
                $ErrorActionPreference='Continue'
                & $go test $Packages -run $Run -count=1 -timeout 180s 2>&1 | ForEach-Object { $_.ToString() }
                $testExitCode=$LASTEXITCODE
            } finally { $ErrorActionPreference=$previousErrorPreference }
            if($testExitCode -ne 0){throw "$module tests failed"}
        } finally { Pop-Location }
    }
} finally { $env:GOROOT=$priorRoot; $env:GOCACHE=$priorCache }
