# cadenza installer for Windows (PowerShell).
#
#   irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex
#
# Run it again to update, unless the cadenza already installed is newer.
#
# Env overrides:
#   $env:CADENZA_VERSION = "v0.1.0"   install this tag, also over a newer one (default: latest)
#   $env:CADENZA_INSTALL_DIR = "..."  where to put the binary
#   $env:CADENZA_SKIP_CHECKSUM = "1"  install without verifying checksums.txt (not recommended)

$ErrorActionPreference = "Stop"
$Repo = "mutex-solutions/cadenza"

# --- Detect arch ---
$arch = if ([Environment]::Is64BitOperatingSystem) {
  if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
} else { throw "unsupported architecture" }

# --- Resolve version ---
$version = $env:CADENZA_VERSION
if (-not $version) {
  Write-Host "  Finding the latest release..."
  $rel = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest" -Headers @{ "User-Agent" = "cadenza-installer" }
  $version = $rel.tag_name
}
if (-not $version) { throw "could not determine latest version" }

$archive = "cadenza_windows_$arch.zip"
$url = "https://github.com/$Repo/releases/download/$version/$archive"
$checksumsUrl = "https://github.com/$Repo/releases/download/$version/checksums.txt"

# --- Install dir ---
$installDir = $env:CADENZA_INSTALL_DIR
if (-not $installDir) { $installDir = Join-Path $env:LOCALAPPDATA "Programs\cadenza" }
New-Item -ItemType Directory -Force -Path $installDir | Out-Null

# Get-InstalledVersion is the version the cadenza at $path reports, or nothing.
function Get-InstalledVersion([string]$path) {
  if (-not (Test-Path $path)) { return }
  $guide = $env:CADENZA_NO_GUIDE_REFRESH
  $env:CADENZA_NO_GUIDE_REFRESH = "1"
  try {
    $text = (& $path version 2>$null) -join "`n"
    if ($text -match '\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?') { return $Matches[0] }
  } catch {
    return # it doesn't run: replace it
  } finally {
    $env:CADENZA_NO_GUIDE_REFRESH = $guide
  }
}

# Test-Older says whether version $a comes before $b in semantic versioning
# order: 0.9.0 before 0.10.0, and 1.0.0-rc.2 before 1.0.0-rc.10 before 1.0.0.
function Test-Older([string]$a, [string]$b) {
  $aCore, $aPre = ($a -replace '^v|\+.*$') -split '-', 2
  $bCore, $bPre = ($b -replace '^v|\+.*$') -split '-', 2
  if ([version]$aCore -ne [version]$bCore) { return [version]$aCore -lt [version]$bCore }
  if (-not $aPre -or -not $bPre) { return [bool]$aPre -and -not $bPre }
  $x = $aPre -split '\.'
  $y = $bPre -split '\.'
  for ($i = 0; $i -lt [Math]::Min($x.Length, $y.Length); $i++) {
    if ($x[$i] -ceq $y[$i]) { continue }
    $xNumber = $x[$i] -match '^\d+$'
    $yNumber = $y[$i] -match '^\d+$'
    if ($xNumber -and $yNumber) { return [long]$x[$i] -lt [long]$y[$i] }
    if ($xNumber -ne $yNumber) { return $xNumber }
    return [string]::CompareOrdinal($x[$i], $y[$i]) -lt 0
  }
  return $x.Length -lt $y.Length
}

if (-not $env:CADENZA_VERSION) {
  $old = Get-InstalledVersion (Join-Path $installDir "cadenza.exe")
  if ($old -and (Test-Older $version $old)) {
    Write-Host "  Kept cadenza v${old}: it is newer than the latest release, $version."
    Write-Host "  To install $version anyway, set `$env:CADENZA_VERSION = `"$version`" and run this again."
    return
  }
}

function Assert-Checksum([string]$archivePath, [string]$archiveName, [string]$tmpDir) {
  if ($env:CADENZA_SKIP_CHECKSUM -eq "1") {
    Write-Host "  Checksum verification skipped (CADENZA_SKIP_CHECKSUM=1)."
    return
  }
  $sums = Join-Path $tmpDir "checksums.txt"
  try {
    Invoke-WebRequest -Uri $checksumsUrl -OutFile $sums -Headers @{ "User-Agent" = "cadenza-installer" }
  } catch {
    throw "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  }
  $expected = $null
  foreach ($line in Get-Content -Path $sums) {
    $parts = $line.Trim() -split '\s+', 2
    if ($parts.Length -ne 2) { continue }
    $name = $parts[1].Trim()
    if ($name.StartsWith("*")) { $name = $name.Substring(1) }
    if ($name -eq $archiveName) {
      $expected = $parts[0].Trim().ToLowerInvariant()
      break
    }
  }
  if (-not $expected) { throw "no checksum for $archiveName in checksums.txt" }
  $actual = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($actual -ne $expected) {
    throw "checksum mismatch for $archiveName`: expected $expected, got $actual"
  }
  Write-Host "  Checksum verified."
}

# --- Download + extract ---
$tmp = New-Item -ItemType Directory -Force -Path (Join-Path $env:TEMP ("cadenza-" + [guid]::NewGuid()))
try {
  Write-Host "  Downloading cadenza $version (windows/$arch)..."
  $zip = Join-Path $tmp $archive
  Invoke-WebRequest -Uri $url -OutFile $zip -Headers @{ "User-Agent" = "cadenza-installer" }
  Assert-Checksum $zip $archive $tmp
  Expand-Archive -Path $zip -DestinationPath $tmp -Force
  Copy-Item -Path (Join-Path $tmp "cadenza.exe") -Destination (Join-Path $installDir "cadenza.exe") -Force
  Write-Host "  Installed to $installDir\cadenza.exe"

  # --- PATH hint ---
  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($userPath -notlike "*$installDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$installDir", "User")
    Write-Host "  Added $installDir to your user PATH (restart your shell)."
  }
  Write-Host ""
  Write-Host '  Next: pair this CLI.'
  Write-Host '    cadenza login cadenza.mutex.solutions    with Cadenza Hosted'
  Write-Host '    cadenza login <address>                  with your own server (it prints its address when it starts)'
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
