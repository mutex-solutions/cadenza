# Tests install.ps1 against fake releases served from this computer: no
# network. Runs with PowerShell 7 and with the Windows PowerShell 5.1 that
# comes with Windows, so it uses nothing newer than .NET Framework 4.7.2. The
# releases are signed by a certificate authority made on the spot, which the
# tested copy of install.ps1 trusts in place of Sigstore's.
#   pwsh scripts/test-install.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$t = Join-Path ([IO.Path]::GetTempPath()) ("cadenza-test-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $t | Out-Null
$script:fails = 0
function Fail([string]$what) { Write-Host "FAIL: $what"; $script:fails++ }

$signer = "https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"
$github = "https://token.actions.githubusercontent.com"
$sha256 = [Security.Cryptography.HashAlgorithmName]::SHA256
$made = [DateTimeOffset]::new(2026, 1, 1, 0, 0, 0, [TimeSpan]::Zero)

# New-Authority makes a root and an intermediate, as Sigstore has.
function New-Authority {
  $ca = [Security.Cryptography.X509Certificates.X509BasicConstraintsExtension]::new($true, $false, 0, $true)
  $rootKey = [Security.Cryptography.ECDsa]::Create([Security.Cryptography.ECCurve+NamedCurves]::nistP256)
  $req = [Security.Cryptography.X509Certificates.CertificateRequest]::new("CN=test root", $rootKey, $sha256)
  $req.CertificateExtensions.Add($ca)
  $rootCert = $req.CreateSelfSigned($made, $made.AddYears(10))
  $interKey = [Security.Cryptography.ECDsa]::Create([Security.Cryptography.ECCurve+NamedCurves]::nistP256)
  $req = [Security.Cryptography.X509Certificates.CertificateRequest]::new("CN=test intermediate", $interKey, $sha256)
  $req.CertificateExtensions.Add($ca)
  $interCert = $req.Create($rootCert, $made, $made.AddYears(10), [byte[]](1, 2))
  @{ Root = $rootCert; Inter = [Security.Cryptography.X509Certificates.ECDsaCertificateExtensions]::CopyWithPrivateKey($interCert, $interKey) }
}

function ConvertTo-Pem($cert) {
  "-----BEGIN CERTIFICATE-----`n" + [Convert]::ToBase64String($cert.RawData, 'InsertLineBreaks') + "`n-----END CERTIFICATE-----`n"
}

# ConvertTo-DerSignature writes a signature's two numbers, which .NET gives
# side by side, as the sequence of two integers a signature file holds.
function ConvertTo-DerInteger([byte[]]$n) {
  $i = 0
  while ($i -lt $n.Length - 1 -and $n[$i] -eq 0) { $i++ }
  $digits = @($n[$i..($n.Length - 1)])
  if ($digits[0] -ge 0x80) { $digits = @(0) + $digits }
  @(2, $digits.Length) + $digits
}
function ConvertTo-DerSignature([byte[]]$raw) {
  $half = $raw.Length / 2
  $body = (ConvertTo-DerInteger $raw[0..($half - 1)]) + (ConvertTo-DerInteger $raw[$half..($raw.Length - 1)])
  [byte[]](@(0x30, $body.Length) + $body)
}

# New-Signature returns the signature file for $sums: a certificate for
# $identity that lived ten minutes long ago, as a real one, and its signature.
function New-Signature($authority, [string]$sums, [string]$identity, [string]$issuer = $github) {
  $key = [Security.Cryptography.ECDsa]::Create([Security.Cryptography.ECCurve+NamedCurves]::nistP256)
  $req = [Security.Cryptography.X509Certificates.CertificateRequest]::new("", $key, $sha256)
  $san = [Security.Cryptography.X509Certificates.SubjectAlternativeNameBuilder]::new()
  $san.AddUri([Uri]$identity)
  $req.CertificateExtensions.Add($san.Build($true))
  $req.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509Extension]::new("1.3.6.1.4.1.57264.1.1", [Text.Encoding]::ASCII.GetBytes($issuer), $false))
  $from = $made.AddDays(1)
  $leaf = $req.Create($authority.Inter, $from, $from.AddMinutes(10), [byte[]](3, 4))
  $der = ConvertTo-DerSignature $key.SignData([IO.File]::ReadAllBytes($sums), $sha256)
  @{ mediaType = "application/vnd.dev.sigstore.bundle.v0.3+json"
     verificationMaterial = @{ certificate = @{ rawBytes = [Convert]::ToBase64String($leaf.RawData) } }
     messageSignature = @{ signature = [Convert]::ToBase64String($der) } } | ConvertTo-Json -Depth 5
}

$ours = New-Authority
$other = New-Authority

# The tested copy trusts the test authority; "theirs" keeps Sigstore's and
# expects GoReleaser's workflow, for the real signature in testdata.
$source = Get-Content -Raw (Join-Path $root "install.ps1")
$pem = (ConvertTo-Pem $ours.Root) + (ConvertTo-Pem $ours.Inter)
$copy = Join-Path $t "install.ps1"
[regex]::Replace($source, "(?s)(\`$SigstoreCA = @'\r?\n).*?(\r?\n'@)", { param($m) $m.Groups[1].Value + $pem.TrimEnd() + $m.Groups[2].Value }) | Set-Content -NoNewline $copy
$theirs = Join-Path $t "theirs.ps1"
$source -replace '(?m)^\$Signer = .*$', '$Signer = "https://github.com/goreleaser/goreleaser/.github/workflows/release.yml"' | Set-Content -NoNewline $theirs
if ((Get-FileHash $copy).Hash -eq (Get-FileHash (Join-Path $root "install.ps1")).Hash) { throw "the copy does not trust the test authority" }

# A release is a folder the web server below serves: the archive and its checksums.
$web = Join-Path $t "web"
function New-Release([string]$v, [string]$program) {
  $rel = Join-Path $web "v$v"
  New-Item -ItemType Directory -Force -Path (Join-Path $rel "pkg") | Out-Null
  Set-Content -Path (Join-Path $rel "pkg/cadenza.exe") -Value $program
  $zip = Join-Path $rel "cadenza_windows_amd64.zip"
  Remove-Item -Force -ErrorAction SilentlyContinue $zip
  Compress-Archive -Path (Join-Path $rel "pkg/cadenza.exe") -DestinationPath $zip
  $hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant()
  [IO.File]::WriteAllText((Join-Path $rel "checksums.txt"), "$hash  cadenza_windows_amd64.zip`n")
  $rel
}
function Set-Signature([string]$rel, [string]$text) { [IO.File]::WriteAllText((Join-Path $rel "checksums.txt.sigstore.json"), $text) }

$old = New-Release "0.2.11" "cadenza 0.2.11"
$rel = New-Release "9.9.9" "cadenza 9.9.9"
$sums = Join-Path $rel "checksums.txt"
$good = New-Signature $ours $sums "$signer@refs/tags/v9.9.9"

$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
$listener.Start()
$port = $listener.LocalEndpoint.Port
$listener.Stop()
$http = [Net.HttpListener]::new()
$http.Prefixes.Add("http://127.0.0.1:$port/")
$http.Start()
# Served from a second runspace of this process: both PowerShells have that.
$serving = [PowerShell]::Create()
[void]$serving.AddScript({
  param($http, $web)
  while ($http.IsListening) {
    try { $c = $http.GetContext() } catch { break }
    $file = Join-Path $web $c.Request.Url.AbsolutePath.TrimStart('/')
    if (Test-Path -PathType Leaf "$file.busy") {
      $c.Response.StatusCode = 503
    } elseif (Test-Path -PathType Leaf $file) {
      $b = [IO.File]::ReadAllBytes($file)
      $c.Response.OutputStream.Write($b, 0, $b.Length)
    } else { $c.Response.StatusCode = 404 }
    $c.Response.Close()
  }
}).AddArgument($http).AddArgument($web)
[void]$serving.BeginInvoke()

$bin = Join-Path $t "bin"
# Install runs an installer for release $v and returns what it printed; $ok says whether it went through.
function Install([string]$v = "9.9.9", [string]$script = $copy, [hashtable]$set = @{}) {
  $env:CADENZA_VERSION = "v$v"
  $env:CADENZA_RELEASE_URL = "http://127.0.0.1:$port/v$v"
  $env:CADENZA_INSTALL_DIR = $bin
  $env:CADENZA_SKIP_SIGNATURE = $set.SkipSignature
  $env:SSL_CERT_FILE = $set.Roots
  $env:TEMP = $t
  $env:LOCALAPPDATA = $t
  $env:PROCESSOR_ARCHITECTURE = "AMD64"
  # Through files: Windows PowerShell stops at the first line a program writes to its error output.
  $said = Join-Path $t "said.txt"
  $failed = Join-Path $t "failed.txt"
  $run = Start-Process -FilePath (Get-Process -Id $PID).Path -ArgumentList "-NoLogo", "-NoProfile", "-File", "`"$script`"" `
    -Wait -PassThru -NoNewWindow -RedirectStandardOutput $said -RedirectStandardError $failed
  $script:ok = $run.ExitCode -eq 0
  # Without the colours PowerShell 7 gives an error.
  $out = ((Get-Content -Raw $said) + (Get-Content -Raw $failed)) -replace '\x1b\[[0-9;]*m', ''
  # PowerShell 7 wraps an error over several lines that start with a bar.
  ($out -replace '\r?\n\s*\|\s*', ' ') -replace '[ \t]+', ' '
}
# Says tells whether $out holds $text, wherever a PowerShell broke its lines.
function Says([string]$out, [string]$text) { ($out -replace '\s+', '').Contains(($text -replace '\s+', '')) }
function Installed { if (Test-Path (Join-Path $bin "cadenza.exe")) { (Get-Content -Raw (Join-Path $bin "cadenza.exe")).Trim() } }
# Refused installs 9.9.9 over 0.2.11, which must stop saying $says and leave 0.2.11.
function Refused([string]$what, [string]$says) {
  $out = Install
  if ($script:ok) { Fail "$what was installed" }
  if (-not (Says $out $says)) { Fail "$what`: the output lacks: $says`n$out" }
  if ((Installed) -ne "cadenza 0.2.11") { Fail "$what changed the binary" }
}

try {
  # 1. A release from before signing installs when named, on its checksum.
  $out = Install "0.2.11"
  if (-not $script:ok -or (Installed) -ne "cadenza 0.2.11") { Fail "install 0.2.11`n$out" }
  if (-not (Says $out "v0.2.11 is from before releases were signed: only its checksum is checked.")) { Fail "0.2.11 does not say it is unsigned`n$out" }

  # 2. A release that should be signed and has no signature is not installed.
  Refused "a release without a signature" "release v9.9.9 has no signature (checksums.txt.sigstore.json), so it is not installed."
  # One that could not be fetched is no unsigned release: try again.
  $busy = Join-Path $rel "checksums.txt.sigstore.json.busy"
  Set-Content -Path $busy -Value ""
  Refused "a signature that could not be fetched" "could not download the signature of release v9.9.9 (checksums.txt.sigstore.json), so it is not installed. Try again later ("
  Remove-Item $busy

  # 3. CADENZA_SKIP_SIGNATURE=1 installs it on its checksum alone, and says so.
  $out = Install -set @{ SkipSignature = "1" }
  if (-not $script:ok -or (Installed) -ne "cadenza 9.9.9") { Fail "install without the signature check`n$out" }
  if (-not (Says $out "Signature check skipped (CADENZA_SKIP_SIGNATURE=1).")) { Fail "the skipped check is not said`n$out" }
  Install "0.2.11" | Out-Null

  # 4. Nor is a release signed by anyone but the release workflow for that version.
  Set-Signature $rel (New-Signature $ours $sums "$signer@refs/tags/v9.9.8")
  Refused "the signature of another version" "the signature of release v9.9.9 is wrong (it was not made by the release workflow for v9.9.9)"
  Set-Signature $rel (New-Signature $ours $sums "$signer@refs/heads/v9.9.9")
  Refused "the signature of a branch" "it was not made by the release workflow for v9.9.9"
  Set-Signature $rel (New-Signature $ours $sums "https://github.com/someone/cadenza/.github/workflows/release.yml@refs/tags/v9.9.9")
  Refused "another repository's signature" "it was not made by the release workflow for v9.9.9"
  Set-Signature $rel (New-Signature $ours $sums "$signer@refs/tags/v9.9.9" "https://accounts.example.com")
  Refused "a signer GitHub does not vouch for" "the signature of release v9.9.9 is wrong (GitHub does not vouch for its signer)"

  # 5. Nor one whose certificate is not from the authority install.ps1 knows.
  Set-Signature $rel (New-Signature $other $sums "$signer@refs/tags/v9.9.9")
  Refused "another authority's certificate" "the signature of release v9.9.9 is wrong (its certificate is not from Sigstore)"
  # Not even when the computer itself trusts that authority.
  $trusted = Join-Path $t "roots.pem"
  [IO.File]::WriteAllText($trusted, (ConvertTo-Pem $other.Root) + (ConvertTo-Pem $other.Inter))
  $out = Install -set @{ Roots = $trusted }
  if ($script:ok -or -not (Says $out "its certificate is not from Sigstore")) { Fail "a certificate from an authority the computer trusts`n$out" }
  Set-Signature $rel "<html>Not Found</html>"
  Refused "a file that is no signature" "the signature of release v9.9.9 is wrong (it holds no certificate)"

  # 6. Files changed after signing are not installed, even with matching checksums.
  Set-Signature $rel $good
  New-Release "9.9.9" "changed" | Out-Null
  Refused "a release changed after signing" "the signature of release v9.9.9 is wrong (checksums.txt is not the file that was signed)"

  # 7. The right signature installs it.
  Set-Signature $rel (New-Signature $ours $sums "$signer@refs/tags/v9.9.9")
  $out = Install
  if (-not $script:ok -or (Installed) -ne "changed") { Fail "install a signed release`n$out" }
  if (-not (Says $out "Signature verified: the release workflow made v9.9.9.")) { Fail "the checked signature is not said`n$out" }

  # 8. A wrong checksum under a right signature stops it too.
  Install "0.2.11" | Out-Null
  Copy-Item (Join-Path $old "cadenza_windows_amd64.zip") (Join-Path $rel "cadenza_windows_amd64.zip") -Force
  Refused "a bad checksum" "checksum mismatch"

  # 9. install.ps1 as it ships checks a real keyless signature against
  # Sigstore's real certificates: GoReleaser's v2.20.7, signed the way
  # Cadenza's releases are. Their checksums do not name our archive.
  $real = New-Release "2.20.7" "theirs"
  Copy-Item (Join-Path $root "internal/selfupdate/testdata/goreleaser-checksums.txt") (Join-Path $real "checksums.txt") -Force
  Copy-Item (Join-Path $root "internal/selfupdate/testdata/goreleaser-checksums.txt.sigstore.json") (Join-Path $real "checksums.txt.sigstore.json")
  $out = Install "2.20.7" $theirs
  if ($script:ok -or -not (Says $out "Signature verified: the release workflow made v2.20.7.") -or -not (Says $out "no checksum for cadenza_windows_amd64.zip")) { Fail "a real signature`n$out" }
  $out = Install "2.20.7" (Join-Path $root "install.ps1")
  if ($script:ok -or -not (Says $out "it was not made by the release workflow for v2.20.7")) { Fail "their signature passed as ours`n$out" }
  Add-Content -Path (Join-Path $real "checksums.txt") -Value ""
  $out = Install "2.20.7" $theirs
  if ($script:ok -or -not (Says $out "checksums.txt is not the file that was signed")) { Fail "a real signature of a changed file`n$out" }
} finally {
  $http.Stop()
  $serving.Dispose()
  Remove-Item -Recurse -Force $t -ErrorAction SilentlyContinue
}

if ($script:fails -gt 0) {
  Write-Host "$($script:fails) install.ps1 test(s) failed"
  exit 1
}
Write-Host "install.ps1: all tests pass"
