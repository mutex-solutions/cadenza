# cadenza installer for Windows (PowerShell).
#
#   irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex
#
# Run it again to update, unless the cadenza already installed is newer.
#
# Env overrides:
#   $env:CADENZA_VERSION = "v0.1.0"   install this tag, also over a newer one (default: latest)
#   $env:CADENZA_INSTALL_DIR = "..."  where to put the binary
#   $env:CADENZA_SKIP_CHECKSUM = "1"  install without verifying checksums.txt or its signature (not recommended)
#   $env:CADENZA_SKIP_SIGNATURE = "1" install without checking who signed the release (not recommended)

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
$base = $env:CADENZA_RELEASE_URL
if (-not $base) { $base = "https://github.com/$Repo/releases/download/$version" }
$url = "$base/$archive"
$checksumsUrl = "$base/checksums.txt"

# From $FirstSigned on, the release workflow signs checksums.txt (SECURITY.md,
# "Supply chain"); an older release is installed only when CADENZA_VERSION names it.
$FirstSigned = [version]"0.3.5"
$Signer = "https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"
$Issuer = "https://token.actions.githubusercontent.com"
$Report = "Report it at https://github.com/mutex-solutions/cadenza/issues"
# Sigstore's certificate authority: its root, then its intermediate. Both end
# in October 2031.
$SigstoreCA = @'
-----BEGIN CERTIFICATE-----
MIIB9zCCAXygAwIBAgIUALZNAPFdxHPwjeDloDwyYChAO/4wCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MTEwMDcxMzU2NTlaFw0zMTEwMDUxMzU2NThaMCoxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjERMA8GA1UEAxMIc2lnc3RvcmUwdjAQBgcqhkjOPQIBBgUrgQQAIgNiAAT7
XeFT4rb3PQGwS4IajtLk3/OlnpgangaBclYpsYBr5i+4ynB07ceb3LP0OIOZdxex
X69c5iVuyJRQ+Hz05yi+UF3uBWAlHpiS5sh0+H2GHE7SXrk1EC5m1Tr19L9gg92j
YzBhMA4GA1UdDwEB/wQEAwIBBjAPBgNVHRMBAf8EBTADAQH/MB0GA1UdDgQWBBRY
wB5fkUWlZql6zJChkyLQKsXF+jAfBgNVHSMEGDAWgBRYwB5fkUWlZql6zJChkyLQ
KsXF+jAKBggqhkjOPQQDAwNpADBmAjEAj1nHeXZp+13NWBNa+EDsDP8G1WWg1tCM
WP/WHPqpaVo0jhsweNFZgSs0eE7wYI4qAjEA2WB9ot98sIkoF3vZYdd3/VtWB5b9
TNMea7Ix/stJ5TfcLLeABLE4BNJOsQ4vnBHJ
-----END CERTIFICATE-----
-----BEGIN CERTIFICATE-----
MIICGjCCAaGgAwIBAgIUALnViVfnU0brJasmRkHrn/UnfaQwCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MjA0MTMyMDA2MTVaFw0zMTEwMDUxMzU2NThaMDcxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjEeMBwGA1UEAxMVc2lnc3RvcmUtaW50ZXJtZWRpYXRlMHYwEAYHKoZIzj0C
AQYFK4EEACIDYgAE8RVS/ysH+NOvuDZyPIZtilgUF9NlarYpAd9HP1vBBH1U5CV7
7LSS7s0ZiH4nE7Hv7ptS6LvvR/STk798LVgMzLlJ4HeIfF3tHSaexLcYpSASr1kS
0N/RgBJz/9jWCiXno3sweTAOBgNVHQ8BAf8EBAMCAQYwEwYDVR0lBAwwCgYIKwYB
BQUHAwMwEgYDVR0TAQH/BAgwBgEB/wIBADAdBgNVHQ4EFgQU39Ppz1YkEZb5qNjp
KFWixi4YZD8wHwYDVR0jBBgwFoAUWMAeX5FFpWapesyQoZMi0CrFxfowCgYIKoZI
zj0EAwMDZwAwZAIwPCsQK4DYiZYDPIaDi5HFKnfxXx6ASSVmERfsynYBiX2X6SJR
nZU84/9DZdnFvvxmAjBOt6QpBlc4J/0DxvkTCqpclvziL6BCCPnjdlIB3Pu3BxsP
mygUY7Ii2zbdCdliiow=
-----END CERTIFICATE-----
'@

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

function Stop-BadSignature([string]$why) {
  throw "the signature of release $version is wrong ($why), so it is not installed. $Report"
}

# DerLength is how DER writes the length of $n bytes.
function Get-DerLength([int]$n) {
  if ($n -lt 128) { return ,[byte[]]@($n) }
  if ($n -lt 256) { return ,[byte[]]@(0x81, $n) }
  return ,[byte[]]@(0x82, ($n -shr 8), ($n -band 255))
}

# ConvertTo-FixedSignature turns an ECDSA signature from DER, as Sigstore
# writes it, into the two fixed-size numbers .NET reads.
function ConvertTo-FixedSignature([byte[]]$der, [int]$size) {
  $i = 2
  if ($der[1] -band 0x80) { $i = 2 + ($der[1] -band 0x7f) }
  $out = New-Object byte[] (2 * $size)
  foreach ($part in 0, 1) {
    if ($der[$i] -ne 2) { throw "not a signature" }
    $n = [int]$der[$i + 1]
    $start = $i + 2
    $i = $start + $n
    while ($n -gt $size -and $der[$start] -eq 0) { $start++; $n-- }
    if ($n -gt $size) { throw "not a signature" }
    [Array]::Copy($der, $start, $out, $part * $size + $size - $n, $n)
  }
  return ,$out
}

# Assert-Signature checks that checksums.txt.sigstore.json is the release
# workflow's signature of checksums.txt: its certificate comes from Sigstore,
# names the workflow at this version's tag, and its key signed this file. The
# certificate lives ten minutes, so it is checked at the moment it was made.
function Assert-Signature([string]$sums, [string]$tmpDir) {
  if ($env:CADENZA_SKIP_SIGNATURE -eq "1") {
    Write-Host "  Signature check skipped (CADENZA_SKIP_SIGNATURE=1)."
    return
  }
  $number = ($version -replace '^v', '') -replace '-.*$', ''
  if ($number -match '^\d+\.\d+\.\d+$' -and [version]$number -lt $FirstSigned) {
    if (-not $env:CADENZA_VERSION) {
      throw "the latest release, $version, has no signature: releases are signed from v$FirstSigned on. To install it anyway, name it: `$env:CADENZA_VERSION = `"$version`""
    }
    Write-Host "  $version is from before releases were signed: only its checksum is checked."
    return
  }
  $bundlePath = Join-Path $tmpDir "checksums.txt.sigstore.json"
  try {
    Invoke-WebRequest -Uri "$base/checksums.txt.sigstore.json" -OutFile $bundlePath -Headers @{ "User-Agent" = "cadenza-installer" }
  } catch {
    # Only "not found" means unsigned; a busy server or a broken connection does not.
    if ($_.Exception.Response -and [int]$_.Exception.Response.StatusCode -eq 404) {
      throw "release $version has no signature (checksums.txt.sigstore.json), so it is not installed. $Report"
    }
    throw "could not download the signature of release $version (checksums.txt.sigstore.json), so it is not installed. Try again later ($($_.Exception.Message))"
  }
  $leaf = $null
  try {
    $bundle = Get-Content -Raw -Path $bundlePath | ConvertFrom-Json
    $leaf = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2 (, [Convert]::FromBase64String($bundle.verificationMaterial.certificate.rawBytes))
    $signature = [Convert]::FromBase64String($bundle.messageSignature.signature)
  } catch { }
  if (-not $leaf -or -not $signature) { Stop-BadSignature "it holds no certificate" }

  $cas = @([regex]::Matches($SigstoreCA, '(?s)-----BEGIN CERTIFICATE-----(.+?)-----END CERTIFICATE-----') | ForEach-Object {
    New-Object System.Security.Cryptography.X509Certificates.X509Certificate2 (, [Convert]::FromBase64String(($_.Groups[1].Value -replace '\s', '')))
  })
  $chain = New-Object System.Security.Cryptography.X509Certificates.X509Chain
  $chain.ChainPolicy.RevocationMode = 'NoCheck'
  # The root is not in the computer's store: the chain must end in it, checked below.
  $chain.ChainPolicy.VerificationFlags = 'AllowUnknownCertificateAuthority'
  $chain.ChainPolicy.VerificationTime = $leaf.NotBefore
  foreach ($ca in $cas) { [void]$chain.ChainPolicy.ExtraStore.Add($ca) }
  $built = $chain.Build($leaf)
  $top = $chain.ChainElements[$chain.ChainElements.Count - 1].Certificate
  if (-not $built -or $chain.ChainElements.Count -lt 2 -or
      [Convert]::ToBase64String($top.RawData) -ne [Convert]::ToBase64String($cas[0].RawData)) {
    Stop-BadSignature "its certificate is not from Sigstore"
  }

  # The certificate's only name must be the workflow at this version's tag.
  $uri = [Text.Encoding]::ASCII.GetBytes("$Signer@refs/tags/v$($version -replace '^v', '')")
  $name = [byte[]](@(0x86) + (Get-DerLength $uri.Length) + $uri)
  $names = [byte[]](@(0x30) + (Get-DerLength $name.Length) + $name)
  $san = $leaf.Extensions | Where-Object { $_.Oid.Value -eq '2.5.29.17' }
  if (-not $san -or [Convert]::ToBase64String($san.RawData) -ne [Convert]::ToBase64String($names)) {
    Stop-BadSignature "it was not made by the release workflow for $version"
  }
  $vouches = $leaf.Extensions | Where-Object { $_.Oid.Value -eq '1.3.6.1.4.1.57264.1.1' }
  if (-not $vouches -or [Text.Encoding]::ASCII.GetString($vouches.RawData) -ne $Issuer) {
    Stop-BadSignature "GitHub does not vouch for its signer"
  }

  $signed = $false
  try {
    $key = [System.Security.Cryptography.X509Certificates.ECDsaCertificateExtensions]::GetECDsaPublicKey($leaf)
    $fixed = ConvertTo-FixedSignature $signature ([int][Math]::Ceiling($key.KeySize / 8))
    $signed = $key.VerifyData([IO.File]::ReadAllBytes($sums), $fixed, [Security.Cryptography.HashAlgorithmName]::SHA256)
  } catch { }
  if (-not $signed) { Stop-BadSignature "checksums.txt is not the file that was signed" }
  Write-Host "  Signature verified: the release workflow made $version."
}

function Assert-Checksum([string]$archivePath, [string]$archiveName, [string]$tmpDir) {
  if ($env:CADENZA_SKIP_CHECKSUM -eq "1") {
    Write-Host "  Checksum and signature checks skipped (CADENZA_SKIP_CHECKSUM=1)."
    return
  }
  $sums = Join-Path $tmpDir "checksums.txt"
  try {
    Invoke-WebRequest -Uri $checksumsUrl -OutFile $sums -Headers @{ "User-Agent" = "cadenza-installer" }
  } catch {
    throw "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  }
  Assert-Signature $sums $tmpDir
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
