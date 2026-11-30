[CmdletBinding()]
param(
    [string]$Repo = 'Syngnat/deskpeer',
    [string]$KeystorePath = "$env:APPDATA\DeskPeer\release\android\deskpeer-release.jks",
    [string]$PropertiesPath = "$env:APPDATA\DeskPeer\release\android\keystore.properties"
)

$ErrorActionPreference = 'Stop'

function Assert-File {
    param([string]$Path, [string]$Label)
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "$Label not found: $Path"
    }
}

function Read-Properties {
    param([string]$Path)
    $values = @{}
    foreach ($line in Get-Content -LiteralPath $Path) {
        $trimmed = $line.Trim()
        if ($trimmed.Length -eq 0 -or $trimmed.StartsWith('#')) {
            continue
        }
        $index = $trimmed.IndexOf('=')
        if ($index -le 0) {
            continue
        }
        $values[$trimmed.Substring(0, $index).Trim()] = $trimmed.Substring($index + 1).Trim()
    }
    return $values
}

function Set-Secret {
    param([string]$Name, [string]$Value)
    if ([string]::IsNullOrWhiteSpace($Value)) {
        throw "Secret source value is empty: $Name"
    }
    $Value | gh secret set $Name --repo $Repo
    if ($LASTEXITCODE -ne 0) {
        throw "gh secret set failed: $Name"
    }
    Write-Host "Updated GitHub secret: $Name"
}

Assert-File $KeystorePath 'Android keystore'
Assert-File $PropertiesPath 'Android keystore properties'

$properties = Read-Properties $PropertiesPath
$storePassword = $properties['storePassword']
$keyAlias = $properties['keyAlias']
$keyPassword = $properties['keyPassword']

foreach ($item in @(
    @{ Name = 'storePassword'; Value = $storePassword },
    @{ Name = 'keyAlias'; Value = $keyAlias },
    @{ Name = 'keyPassword'; Value = $keyPassword }
)) {
    if ([string]::IsNullOrWhiteSpace($item.Value)) {
        throw "Missing $($item.Name) in $PropertiesPath"
    }
}

$keystoreBase64 = [Convert]::ToBase64String([IO.File]::ReadAllBytes($KeystorePath))
Set-Secret 'ANDROID_KEYSTORE_BASE64' $keystoreBase64
Set-Secret 'ANDROID_KEYSTORE_PASSWORD' $storePassword
Set-Secret 'ANDROID_KEY_ALIAS' $keyAlias
Set-Secret 'ANDROID_KEY_PASSWORD' $keyPassword

Write-Host "Android signing secrets are ready for $Repo. No secret value was written to disk."
