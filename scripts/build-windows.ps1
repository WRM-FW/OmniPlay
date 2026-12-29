#Requires -Version 7.0
<#
.SYNOPSIS
    Build OmniPlay for Windows.

.DESCRIPTION
    Builds OmniPlay.exe with MyGo (go tool mygo build), which embeds the
    scheme-B dark icon from resources/icon.png (the same cut as
    resources/icon.ico) and reads name/identifier/version from mygo.json.
    For a plain Go build without the embedded icon, see README.md:
    GOOS=windows GOARCH=amd64 go build -o OmniPlay.exe .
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
Write-Host "OmniPlay.exe: $(Join-Path $OutDir "windows-$Arch/OmniPlay.exe")"
