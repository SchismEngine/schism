# Schism installer for Windows.
#   & ([scriptblock]::Create((irm https://schismengine.com/install.ps1)))
# To install from a copy of the site elsewhere, add its address at the end.
# Set SCHISM_HOME to install somewhere other than %LOCALAPPDATA%\Schism.
param([string]$Base = 'https://schismengine.com')

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$Base = $Base.TrimEnd('/')
$home_ = if ($env:SCHISM_HOME) { $env:SCHISM_HOME } else { Join-Path $env:LOCALAPPDATA 'Schism' }
$dir = Join-Path $home_ 'bin'

# PROCESSOR_ARCHITEW6432 is set when a 32-bit shell runs on a 64-bit system.
$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($cpu) {
    'AMD64' { 'x64' }
    'ARM64' { 'arm64' }
    default { throw "schism: $cpu belongs to neither denomination (x86-64 or ARM64)." }
}

$file = "schism-windows-$arch.zip"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "Fetching $file"
    Invoke-WebRequest -UseBasicParsing "$Base/dist/$file" -OutFile (Join-Path $tmp $file)
    Invoke-WebRequest -UseBasicParsing "$Base/dist/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS')

    $line = Get-Content (Join-Path $tmp 'SHA256SUMS') | Where-Object { ($_ -split '\s+')[1] -eq $file }
    $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $file)).Hash
    if (-not $line -or ($line -split '\s+')[0] -ne $got) {
        throw "schism: checksum mismatch on $file. Nothing was installed."
    }

    Expand-Archive -Path (Join-Path $tmp $file) -DestinationPath $tmp
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    Move-Item -Force (Join-Path $tmp 'schism.exe') (Join-Path $dir 'schism.exe')
} finally {
    Remove-Item -Recurse -Force $tmp
}

# Edit the stored PATH itself, so that entries such as %USERPROFILE%\bin survive.
$key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
try {
    $path = $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    if (($path -split ';') -notcontains $dir) {
        $kind = if ($path) { $key.GetValueKind('Path') } else { 'ExpandString' }
        $new = if ($path) { $path.TrimEnd(';') + ';' + $dir } else { $dir }
        $key.SetValue('Path', $new, $kind)
        # setting any variable the usual way tells open programs to look again
        [Environment]::SetEnvironmentVariable('SCHISM_INSTALLING', '1', 'User')
        [Environment]::SetEnvironmentVariable('SCHISM_INSTALLING', $null, 'User')
        Write-Host "Added $dir to your PATH."
    }
} finally {
    $key.Close()
}
if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }

Write-Host "Installed $(& (Join-Path $dir 'schism.exe') version)"
Write-Host 'Begin with: schism new mygame'
