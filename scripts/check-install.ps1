# Installs Schism from a built site the way a visitor would, plays The Peak, and
# opens The Third Bourbon in a real window.
#   scripts/check-install.ps1 -Site site -Arch arm64,x64
param([Parameter(Mandatory = $true)][string]$Site, [Parameter(Mandatory = $true)][string[]]$Arch)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$url = 'http://127.0.0.1:8765'
$work = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory $work | Out-Null
$full = (Resolve-Path $Site).Path
$server = Start-Process python -ArgumentList '-m', 'http.server', '8765', '--bind', '127.0.0.1', '--directory', "`"$full`"" -PassThru -WindowStyle Hidden
try {
    for ($i = 0; ; $i++) {
        try { $installer = Invoke-RestMethod "$url/install.ps1"; break } catch { if ($i -ge 20) { throw }; Start-Sleep 1 }
    }
    $env:SCHISM_HOME = Join-Path $work 'home'
    & ([scriptblock]::Create($installer)) $url
    Set-Location $work
    foreach ($a in $Arch) {
        schism new "peak-$a" --arch $a
        $out = '50' | schism run "peak-$a\game.$a.asm" | Out-String
        $out
        if ($LASTEXITCODE -ne 0 -or $out -notmatch 'THE PEAK') { throw "The Peak failed on $a" }

        schism new "miracle-$a" --bourbon --arch $a
        schism build "miracle-$a\game.$a.asm"
        if ($LASTEXITCODE -ne 0) { throw "The Third Bourbon did not build for $a" }
        $game = Start-Process "$work\miracle-$a\game.exe" -PassThru
        $null = $game.Handle # keeps the exit code readable
        for ($i = 0; $i -lt 100 -and -not $game.HasExited -and $game.MainWindowTitle -ne 'The Third Bourbon'; $i++) {
            Start-Sleep -Milliseconds 100
            $game.Refresh()
        }
        Start-Sleep 2
        if ($game.HasExited) { throw "The Third Bourbon quit early on $a, code $($game.ExitCode)" }
        $opened = $game.MainWindowTitle -eq 'The Third Bourbon'
        $null = $game.CloseMainWindow()
        if (-not $game.WaitForExit(5000)) { $game.Kill(); throw "The Third Bourbon did not close on $a (window found: $opened)" }
        if (-not $opened -or $game.ExitCode -ne 0) { throw "The Third Bourbon failed on $a (window found: $opened, code $($game.ExitCode))" }
        Write-Host "The Third Bourbon opened and closed on $a."
    }
} finally {
    Set-Location $PSScriptRoot
    $server.Kill()
}
