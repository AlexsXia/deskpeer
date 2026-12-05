param(
    [ValidateSet("x64", "ARM64")]
    [string]$Platform = "x64",
    [string]$Configuration = "Release",
    [string]$OutputZip = "",
    [string]$CertBase64 = $env:WINDOWS_VDD_CERT_BASE64,
    [string]$CertPassword = $env:WINDOWS_VDD_CERT_PASSWORD
)

$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest

$repoRoot = Split-Path -Parent $PSScriptRoot
$driverDir = Join-Path $repoRoot "drivers\windows\deskpeer-idd"
$projectPath = Join-Path $driverDir "DeskPeerIddDriver.vcxproj"
if (-not (Test-Path -LiteralPath $projectPath)) {
    throw "Driver project not found: $projectPath"
}

if ([string]::IsNullOrWhiteSpace($OutputZip)) {
    $archSuffix = if ($Platform -eq "ARM64") { "winarm64" } else { "win64" }
    $OutputZip = Join-Path $repoRoot "build\deskpeer-vdd-$archSuffix.zip"
}

function Find-WindowsKitTool {
    param([string]$ToolName)
    $kitsRoot = "${env:ProgramFiles(x86)}\Windows Kits\10\bin"
    if (Test-Path -LiteralPath $kitsRoot) {
        $matches = Get-ChildItem -Path $kitsRoot -Recurse -Filter $ToolName -ErrorAction SilentlyContinue |
            Where-Object { $_.FullName -match '\\x64\\' -or $_.FullName -match '\\x86\\' } |
            Sort-Object FullName -Descending
        if ($matches) {
            return $matches[0].FullName
        }
    }
    $cmd = Get-Command $ToolName -ErrorAction SilentlyContinue
    if ($cmd) {
        return $cmd.Source
    }
    throw "Required Windows Kit tool not found: $ToolName"
}

$msbuildPath = ""
$vswhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
if (Test-Path -LiteralPath $vswhere) {
    # Prefer 64-bit MSBuild so WDK 10.0.26100 InfVerif loads x64\InfVerif.dll instead of missing x86\InfVerif.dll.
    $found64 = & $vswhere -latest -requires Microsoft.Component.MSBuild -find "MSBuild\**\Bin\amd64\MSBuild.exe" | Select-Object -First 1
    if ($found64) {
        $msbuildPath = $found64
    }
}
if ([string]::IsNullOrWhiteSpace($msbuildPath)) {
    $msbuild = Get-Command msbuild.exe -ErrorAction SilentlyContinue
    if ($msbuild) {
        $cand = $msbuild.Source
        $amd64Cand = Join-Path (Split-Path -Parent $cand) "amd64\MSBuild.exe"
        if (Test-Path -LiteralPath $amd64Cand) {
            $msbuildPath = $amd64Cand
        } else {
            $msbuildPath = $cand
        }
    } elseif (Test-Path -LiteralPath $vswhere) {
        $found = & $vswhere -latest -requires Microsoft.Component.MSBuild -find "MSBuild\**\Bin\MSBuild.exe" | Select-Object -First 1
        if ($found) {
            $msbuildPath = $found
        }
    }
}
if ([string]::IsNullOrWhiteSpace($msbuildPath)) {
    throw "MSBuild.exe not found; run on windows-2022 or setup MSBuild first."
}

Write-Host "==> Building DeskPeerIddDriver ($Configuration|$Platform) via $msbuildPath"
& $msbuildPath $projectPath `
    "/p:Configuration=$Configuration" `
    "/p:Platform=$Platform" `
    "/p:TargetVersion=Windows10" `
    "/p:SignMode=Off" `
    "/p:EnableInf2cat=false" `
    "/p:Inf2CatUseLocalTime=true" `
    "/m" `
    "/v:minimal"
if ($LASTEXITCODE -ne 0) {
    throw "MSBuild failed with exit code $LASTEXITCODE"
}

$outRoot = Join-Path $driverDir "$Platform\$Configuration"
$pkgDir = Join-Path $outRoot "DeskPeerIddDriver"
if (-not (Test-Path -LiteralPath $pkgDir)) {
    $pkgDir = $outRoot
}

$dllSrc = Join-Path $pkgDir "DeskPeerIddDriver.dll"
if (-not (Test-Path -LiteralPath $dllSrc)) {
    $dllSrc = Join-Path $outRoot "DeskPeerIddDriver.dll"
}
$infSrc = Join-Path $pkgDir "DeskPeerIddDriver.inf"
if (-not (Test-Path -LiteralPath $infSrc)) {
    $infSrc = Join-Path $outRoot "DeskPeerIddDriver.inf"
}
if (-not (Test-Path -LiteralPath $dllSrc)) { throw "Missing built DeskPeerIddDriver.dll under $outRoot" }
if (-not (Test-Path -LiteralPath $infSrc)) { throw "Missing stamped DeskPeerIddDriver.inf under $outRoot" }

$staging = Join-Path ([System.IO.Path]::GetTempPath()) ("deskpeer-vdd-stage-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $staging -Force | Out-Null
$tempPfx = ""
$createdStoreThumbprint = ""

try {
    Copy-Item -LiteralPath $dllSrc -Destination (Join-Path $staging "DeskPeerIddDriver.dll") -Force
    Copy-Item -LiteralPath $infSrc -Destination (Join-Path $staging "DeskPeerIddDriver.inf") -Force

    # Generate Windows 10/11 catalog file matching NT$ARCH$.10.0...17134
    # (10_RS4_X64 = Win10 1803 Build 17134, 10_RS5_X64 = Win10 1809/LTSC 2019 Build 17763+)
    # before adding non-INF notice/license files so inf2cat only hashes INF-referenced files.
    $catPath = Join-Path $staging "DeskPeerIddDriver.cat"
    $inf2cat = Find-WindowsKitTool "inf2cat.exe"
    $inf2catOS = if ($Platform -eq "ARM64") { "10_RS5_ARM64" } else { "10_RS4_X64,10_RS5_X64" }
    Write-Host "==> Generating catalog with $inf2cat (/os:$inf2catOS)"
    & $inf2cat "/driver:$staging" "/os:$inf2catOS" "/uselocaltime"
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $catPath)) {
        throw "inf2cat failed (exit=$LASTEXITCODE)"
    }

    Copy-Item -LiteralPath (Join-Path $driverDir "LICENSE") -Destination (Join-Path $staging "LICENSE.MS-PL.txt") -Force
    Copy-Item -LiteralPath (Join-Path $driverDir "NOTICE.md") -Destination (Join-Path $staging "NOTICE.md") -Force

    $signtool = Find-WindowsKitTool "signtool.exe"
    $cerOut = Join-Path $staging "DeskPeerIddDriver.cer"

    if (-not [string]::IsNullOrWhiteSpace($CertBase64)) {
        Write-Host "==> Signing driver with configured WINDOWS_VDD_CERT_BASE64"
        $tempPfx = Join-Path ([System.IO.Path]::GetTempPath()) ("deskpeer-vdd-cert-" + [Guid]::NewGuid().ToString("N") + ".pfx")
        [IO.File]::WriteAllBytes($tempPfx, [Convert]::FromBase64String($CertBase64.Trim()))
        $pfxPass = if ($null -eq $CertPassword) { "" } else { $CertPassword }
        $x509 = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2
        $x509.Import($tempPfx, $pfxPass, [System.Security.Cryptography.X509Certificates.X509KeyStorageFlags]::DefaultKeySet)
        [IO.File]::WriteAllBytes($cerOut, $x509.Export([System.Security.Cryptography.X509Certificates.X509ContentType]::Cert))
        $x509.Dispose()

        $signArgs = @("sign", "/fd", "SHA256", "/f", $tempPfx)
        if ($pfxPass -ne "") {
            $signArgs += @("/p", $pfxPass)
        }
        & $signtool @($signArgs + @((Join-Path $staging "DeskPeerIddDriver.dll"), $catPath))
        if ($LASTEXITCODE -ne 0) { throw "signtool sign failed with configured cert (exit=$LASTEXITCODE)" }
    } else {
        Write-Host "==> Generating ephemeral SHA-256 code-signing certificate for UMDF driver"
        $cert = New-SelfSignedCertificate `
            -Type CodeSigningCert `
            -Subject "CN=DeskPeer Virtual Display Driver" `
            -FriendlyName "DeskPeer Virtual Display Driver" `
            -HashAlgorithm SHA256 `
            -KeyAlgorithm RSA `
            -KeyLength 2048 `
            -NotAfter (Get-Date).AddYears(10) `
            -CertStoreLocation "Cert:\CurrentUser\My"
        $createdStoreThumbprint = $cert.Thumbprint
        Export-Certificate -Cert $cert -FilePath $cerOut -Type CERT | Out-Null

        & $signtool sign /fd SHA256 /s My /sha1 $createdStoreThumbprint (Join-Path $staging "DeskPeerIddDriver.dll") $catPath
        if ($LASTEXITCODE -ne 0) { throw "signtool sign failed with generated cert (exit=$LASTEXITCODE)" }
    }

    # Verify both signed files have a valid Authenticode signature block.
    foreach ($signedFile in @((Join-Path $staging "DeskPeerIddDriver.dll"), $catPath)) {
        $sig = Get-AuthenticodeSignature -FilePath $signedFile
        if ($null -eq $sig.SignerCertificate) {
            throw "Missing Authenticode signer certificate on $signedFile"
        }
        Write-Host ("    Signed {0} (Subject={1}, Thumbprint={2})" -f (Split-Path -Leaf $signedFile), $sig.SignerCertificate.Subject, $sig.SignerCertificate.Thumbprint)
    }

    $outDir = Split-Path -Parent $OutputZip
    if (-not [string]::IsNullOrWhiteSpace($outDir)) {
        New-Item -ItemType Directory -Path $outDir -Force | Out-Null
    }
    if (Test-Path -LiteralPath $OutputZip) {
        Remove-Item -LiteralPath $OutputZip -Force
    }
    Compress-Archive -Path (Join-Path $staging "*") -DestinationPath $OutputZip -CompressionLevel Optimal

    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $OutputZip).Hash.ToLowerInvariant()
    $shaPath = $OutputZip + ".sha256"
    "$hash  $(Split-Path -Leaf $OutputZip)`n" | Set-Content -LiteralPath $shaPath -NoNewline -Encoding ascii
    Write-Host "==> Driver archive ready: $OutputZip (sha256=$hash)"
} finally {
    if ($tempPfx -ne "" -and (Test-Path -LiteralPath $tempPfx)) {
        Remove-Item -LiteralPath $tempPfx -Force -ErrorAction SilentlyContinue
    }
    if ($createdStoreThumbprint -ne "") {
        Remove-Item -LiteralPath "Cert:\CurrentUser\My\$createdStoreThumbprint" -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path -LiteralPath $staging) {
        Remove-Item -LiteralPath $staging -Recurse -Force -ErrorAction SilentlyContinue
    }
}
