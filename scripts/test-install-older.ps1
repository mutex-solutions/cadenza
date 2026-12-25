# Tests install.ps1 with stand-in downloads: no network. Runs on Linux too
# (the CI runner), where a script can stand in for cadenza.exe.
#   pwsh -NoProfile -File scripts/test-install-older.ps1
$ErrorActionPreference = "Stop"
$installer = Join-Path (Split-Path $PSScriptRoot) "install.ps1"
$root = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ("cadenza-test-" + [guid]::NewGuid()))
$env:TEMP = $root.FullName
$env:CADENZA_INSTALL_DIR = Join-Path $root "bin"
$env:CADENZA_SKIP_CHECKSUM = "1"
$exe = Join-Path $env:CADENZA_INSTALL_DIR "cadenza.exe"
$fails = 0

# What the stand-in downloads give is global: they run in the installer's scope.
# A function wins over the cmdlet of the same name, also inside the installer.
function Invoke-RestMethod { @{ tag_name = $global:latest } }
function Invoke-WebRequest($Uri, $OutFile, $Headers) { Copy-Item $global:zip $OutFile }

function Set-Cadenza([string]$path, [string]$version) {
  Set-Content -Path $path -Value "#!/bin/sh`necho 'cadenza $version'"
  chmod +x $path
}

# Test-Install runs the installer over a cadenza $installed ("" for none) and checks
# which version is there afterwards.
function Test-Install([string]$installed, [string]$release, [string]$want, [string]$asked) {
  Remove-Item -Recurse -Force $env:CADENZA_INSTALL_DIR -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Path $env:CADENZA_INSTALL_DIR | Out-Null
  if ($installed) { Set-Cadenza $exe $installed }
  $new = Join-Path $root "new"
  New-Item -ItemType Directory -Force -Path $new | Out-Null
  Set-Cadenza (Join-Path $new "cadenza.exe") $release
  $global:zip = Join-Path $root "cadenza.zip"
  Compress-Archive -Force -Path (Join-Path $new "cadenza.exe") -DestinationPath $global:zip
  $global:latest = "v$release"
  $env:CADENZA_VERSION = $asked
  $out = (& $installer 6>&1) -join "`n"
  $kept = $out.Contains("Kept cadenza v${installed}: it is newer than the latest release, v$release.")
  if (-not (Get-Content -Raw $exe).Contains("'cadenza $want'") -or $kept -ne ($want -ne $release)) {
    Write-Host "FAIL: installed '$installed', release $release, asked '$asked': want $want`n$out"
    $script:fails++
  }
}

try {
  Test-Install "" "0.3.4" "0.3.4"
  # An older release never replaces a newer cadenza.
  Test-Install "0.10.0" "0.9.0" "0.10.0"
  Test-Install "0.3.4" "0.3.4-rc.1" "0.3.4"
  Test-Install "0.3.5-rc.1" "0.3.4" "0.3.5-rc.1"
  Test-Install "0.3.4-rc.10" "0.3.4-rc.2" "0.3.4-rc.10"
  # An older one is updated.
  Test-Install "0.9.0" "0.10.0" "0.10.0"
  Test-Install "0.3.4-rc.1" "0.3.4" "0.3.4"
  Test-Install "0.3.4-rc.2" "0.3.4-rc.10" "0.3.4-rc.10"
  # Asked for by name, an older one is installed.
  Test-Install "0.10.0" "0.9.0" "0.9.0" "v0.9.0"
} finally {
  Remove-Item -Recurse -Force $root
}
if ($fails) { throw "$fails install.ps1 test(s) failed" }
Write-Host "install.ps1: all tests pass"
