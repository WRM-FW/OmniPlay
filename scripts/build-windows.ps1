#Requires -Version 7.0
<#
.SYNOPSIS
    Build OmniPlay for Windows.

.DESCRIPTION
    Builds OmniPlay.exe with MyGo (go tool mygo build), which embeds the
    scheme-B light icon from resources/icon.png (the same cut as
    resources/icon.ico) and reads name/identifier/version from mygo.json.
    The exe is a GUI-subsystem binary (no console window at runtime);
    MyGo builds it that way, and this script verifies the PE subsystem
    after building. For a plain Go build without the embedded icon, keep
    the GUI subsystem flag:
    GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o OmniPlay.exe .
#>
param(
    [string]$OutDir,
    [ValidateSet('amd64', 'arm64')]
    [string]$Arch = 'amd64',
    [switch]$SkipInstaller
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path $PSScriptRoot
if (-not $OutDir) { $OutDir = Join-Path $repo 'build.noindex' }
$OutDir = [IO.Path]::GetFullPath($OutDir)
Push-Location $repo
try {
    $buildArgs = @('tool', 'mygo', 'build', '-platform', "windows/$Arch", '-o', $OutDir)
    if ($SkipInstaller) { $buildArgs += '-skip-installer' }
    & go @buildArgs
    if ($LASTEXITCODE -ne 0) { throw 'Windows build failed.' }
} finally { Pop-Location }
$exe = Join-Path $OutDir "windows-$Arch/OmniPlay.exe"
# Verify the PE subsystem is GUI (2), never console (3): no console window.
$bytes = [IO.File]::ReadAllBytes($exe)
$peOff = [BitConverter]::ToInt32($bytes, 0x3C)
$subsystem = [BitConverter]::ToUInt16($bytes, $peOff + 24 + 68)
if ($subsystem -ne 2) { throw "PE subsystem is $subsystem, expected 2 (GUI)" }
Write-Host "OmniPlay.exe: $exe (GUI subsystem verified)"
