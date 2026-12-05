[CmdletBinding()]
param(
    [string]$GoExe='go',
    [string]$OutputDirectory='_temp/installer-cleanup-tests',
    [string]$Tests='TestCurrentInstaller|TestInstallerHistory|TestInstallerCleanup',
    [string]$NsisExe,
    [string]$HostExe
)
$ErrorActionPreference='Stop'
$output=[IO.Path]::GetFullPath($OutputDirectory)
& (Join-Path $PSScriptRoot 'assert-temporary-path.ps1') -Path $output
[IO.Directory]::CreateDirectory($output)|Out-Null
. (Join-Path $PSScriptRoot 'private-test-desktop.ps1')
if(-not [WinOnePrivateTestDesktop]::CurrentName().StartsWith('WinOne-Test-')) {
    $arguments=foreach($entry in $PSBoundParameters.GetEnumerator()) {'-'+$entry.Key; "'"+([string]$entry.Value).Replace("'","''")+"'"}
    $runner=Join-Path $output 'run-private.ps1'
    $log=Join-Path $output 'tests.log'
    $script="`$ErrorActionPreference='Stop'`ntry { & '"+$PSCommandPath.Replace("'","''")+"' "+($arguments -join ' ')+" *> '"+$log.Replace("'","''")+"'; exit 0 } catch { `$_ | Out-String | Add-Content -LiteralPath '"+$log.Replace("'","''")+"'; exit 1 }`n"
    [IO.File]::WriteAllText($runner,$script,[Text.UTF8Encoding]::new($false))
    $desktop=New-Object WinOnePrivateTestDesktop
    try {
        $process=$desktop.Start((Get-Command pwsh.exe -ErrorAction Stop).Source,('-NoProfile -NonInteractive -File "'+$runner+'"'),(Split-Path -Parent $PSScriptRoot))
        while(-not $process.WaitForExit(1000)){}
        Get-Content -LiteralPath $log -Encoding UTF8
        if($process.ExitCode -ne 0){throw "Private installer regression failed: $log"}
    } finally {$desktop.Dispose()}
    return
}
$prior=@{}
foreach($name in @('TEMP','TMP','LOCALAPPDATA','WINONE_REGISTRY_LIVE_TEST','WINONE_NSIS_EXE','WINONE_HOST_EXE')){$prior[$name]=[Environment]::GetEnvironmentVariable($name)}
try {
    $env:TEMP=$output; $env:TMP=$output
    $env:LOCALAPPDATA=Join-Path $output 'localappdata'
    # Test fixtures use disposable HKCU keys and repository-local directories.
    $env:WINONE_REGISTRY_LIVE_TEST='1'
    $env:WINONE_NSIS_EXE=$NsisExe; $env:WINONE_HOST_EXE=$HostExe
    $packages=@('./internal/distribution','./internal/maintenance','./internal/installguard','./internal/updates','./build/installer-update','./build/installer-maintenance','./tests/integration')
    & $GoExe test -p 2 -count=1 -timeout 15m -run $Tests @packages
    if($LASTEXITCODE -ne 0){throw 'Installer cleanup regression failed'}
    & $GoExe vet @packages
    if($LASTEXITCODE -ne 0){throw 'Installer static verification failed'}
} finally {
    foreach($name in $prior.Keys){[Environment]::SetEnvironmentVariable($name,$prior[$name])}
}
