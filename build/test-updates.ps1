param([string]$GoExe='go',[string]$OutputDirectory='_temp/online-updates-checks')
# Offline update regression entry: actual HTTP parsing and download code use
# in-memory transports; installers and the user's installed product are not run.
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
$output=[IO.Path]::GetFullPath((Join-Path $root $OutputDirectory))
& (Join-Path $PSScriptRoot 'assert-temporary-path.ps1') -Path $output
New-Item -ItemType Directory -Path $output -Force | Out-Null
$previousTemp=$env:TEMP; $previousTmp=$env:TMP; $previousShots=$env:WINONE_SHOTS
try {
 $env:TEMP=$output; $env:TMP=$output
 Push-Location $root
 try {
  & $GoExe test ./internal/updates ./internal/settings ./internal/configuration ./internal/distribution -count=1
  if($LASTEXITCODE -ne 0){throw 'Update and configuration regressions failed'}
  & $GoExe test ./apps/host -run 'TestUpdate|TestOnlineInstaller|TestApplicationExit' -count=1
  if($LASTEXITCODE -ne 0){throw 'Update Host regressions failed'}
  & $GoExe vet ./internal/updates ./internal/settings ./apps/host
  if($LASTEXITCODE -ne 0){throw 'Update static checks failed'}
 } finally {Pop-Location}
 Push-Location (Join-Path $root 'apps/desktop-mygo')
 try {
  $env:WINONE_SHOTS=$output
  & $GoExe test ./pages/settings ./i18n -count=1
  if($LASTEXITCODE -ne 0){throw 'Update settings regressions failed'}
 } finally {Pop-Location}
} finally {$env:TEMP=$previousTemp;$env:TMP=$previousTmp;$env:WINONE_SHOTS=$previousShots}
