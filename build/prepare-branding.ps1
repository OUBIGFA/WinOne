param([string]$GoExe='go', [string]$ExportDirectory='')
# Both themes are derived from tracked masters; local design files are not
# required on a clean checkout. One entry serves standalone and full builds.
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
if($ExportDirectory){
    $ExportDirectory=[IO.Path]::GetFullPath((Join-Path $root $ExportDirectory))
    & (Join-Path $PSScriptRoot 'assert-temporary-path.ps1') -Path $ExportDirectory -ReusableCache
    & git -C $root check-ignore -q --no-index -- (Join-Path $ExportDirectory 'branding.probe')
    if($LASTEXITCODE-ne 0){throw 'Logo exports must be Git-ignored'}
}
Push-Location $root
try {
    foreach($theme in @('light','dark')){
        $suffix=if($theme-eq 'dark'){'-dark'}else{''}
        $arguments=@('run','./build/icon','-source',"internal/branding/logo$suffix.png",'-out',"internal/branding/icon$suffix.ico",'-native-png',"internal/branding/logo-native$suffix.png")
        if($ExportDirectory){$arguments+=@('-png-dir',(Join-Path $ExportDirectory $theme))}
        & $GoExe @arguments
        if($LASTEXITCODE-ne 0){throw "Logo generation failed: $theme"}
        if($ExportDirectory){Copy-Item -LiteralPath "internal/branding/icon$suffix.ico" -Destination (Join-Path $ExportDirectory "$theme/winone.ico") -Force}
    }
} finally {Pop-Location}
