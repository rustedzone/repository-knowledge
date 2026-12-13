[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$')]
    [string]$Version,

    [ValidatePattern('^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$')]
    [string]$Repository = 'rustedzone/repository-knowledge',

    [string]$BinDir,
    [switch]$AddToPath,
    [switch]$Yes,
    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'

if (-not [Environment]::Is64BitOperatingSystem) {
    throw 'Only 64-bit Windows release binaries are available.'
}
if ($env:PROCESSOR_ARCHITECTURE -ne 'AMD64') {
    throw "Unsupported Windows architecture: $($env:PROCESSOR_ARCHITECTURE)"
}

if ([string]::IsNullOrWhiteSpace($BinDir)) {
    $BinDir = Join-Path $env:LOCALAPPDATA 'Programs\repo-knowledge\bin'
}
$BinDir = [IO.Path]::GetFullPath($BinDir)
$Destination = Join-Path $BinDir 'repo-knowledge.exe'
$Artifact = 'repo-knowledge-windows-amd64.exe'
$ReleaseUrl = "https://github.com/$Repository/releases/download/$Version"
$PathEntries = @($env:Path -split ';' | ForEach-Object { $_.TrimEnd('\') })
$DestinationOnPath = $PathEntries -contains $BinDir.TrimEnd('\')

if (-not $DestinationOnPath -and -not $AddToPath) {
    throw "Destination is not on PATH: $BinDir. Rerun with -AddToPath after obtaining permission to change the user PATH, or pass -BinDir with a user-owned directory already on PATH."
}

Write-Host "Pinned release: $Version"
Write-Host "Source:         https://github.com/$Repository"
Write-Host "Artifact:       $Artifact"
Write-Host "Destination:    $Destination"
Write-Host 'Integrity:      GitHub attestations for SHA256SUMS and the binary are required'
if ($AddToPath -and -not $DestinationOnPath) {
    Write-Host "PATH change:    add $BinDir to the current user's PATH"
}

if ($DryRun) {
    return
}
if (-not $Yes) {
    $Answer = Read-Host 'Install or replace this executable? [y/N]'
    if ($Answer -notmatch '^(?i:y|yes)$') {
        throw 'Installation cancelled.'
    }
}

$Gh = Get-Command gh -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $Gh) {
    throw 'GitHub CLI (gh) is required to verify release attestations.'
}

function Confirm-ReleaseAttestation($Path) {
    & $Gh.Source attestation verify $Path --repo $Repository --source-ref "refs/tags/$Version" `
        --signer-workflow "$Repository/.github/workflows/release.yml" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        $Name = Split-Path -Leaf $Path
        throw "Could not verify the GitHub attestation for $Name. Check GitHub CLI support, authentication, and release provenance."
    }
}

$TemporaryDir = Join-Path ([IO.Path]::GetTempPath()) ("repo-knowledge-install-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $TemporaryDir | Out-Null
try {
    $ArtifactPath = Join-Path $TemporaryDir $Artifact
    $ChecksumsPath = Join-Path $TemporaryDir 'SHA256SUMS'
    Invoke-WebRequest -Uri "$ReleaseUrl/$Artifact" -OutFile $ArtifactPath -UseBasicParsing
    Invoke-WebRequest -Uri "$ReleaseUrl/SHA256SUMS" -OutFile $ChecksumsPath -UseBasicParsing

    Confirm-ReleaseAttestation $ChecksumsPath
    $ChecksumLines = @(Get-Content $ChecksumsPath | Where-Object { $_ -cmatch "^\S+\s+\*?$([regex]::Escape($Artifact))\s*$" })
    if ($ChecksumLines.Count -ne 1 -or $ChecksumLines[0] -notmatch '^[0-9a-fA-F]{64}\s') {
        throw "SHA256SUMS must have one valid SHA-256 entry for $Artifact"
    }
    $Expected = ($ChecksumLines[0] -split '\s+')[0].ToLowerInvariant()
    $Actual = (Get-FileHash -Algorithm SHA256 -Path $ArtifactPath).Hash.ToLowerInvariant()
    if ($Actual -ne $Expected) {
        throw "Checksum mismatch for $Artifact"
    }
    Confirm-ReleaseAttestation $ArtifactPath
    Write-Host "Verified GitHub attestations for SHA256SUMS and $Artifact."

    $ReportedVersion = & $ArtifactPath --version
    if ($LASTEXITCODE -ne 0 -or "$ReportedVersion".Trim() -cne "repo-knowledge $($Version.TrimStart('v'))") {
        throw "Downloaded artifact did not report the pinned version $Version."
    }

    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
    Copy-Item -Force -Path $ArtifactPath -Destination $Destination

    if ($AddToPath -and -not $DestinationOnPath) {
        $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $NewUserPath = if ([string]::IsNullOrWhiteSpace($UserPath)) { $BinDir } else { "$UserPath;$BinDir" }
        [Environment]::SetEnvironmentVariable('Path', $NewUserPath, 'User')
        $env:Path = "$env:Path;$BinDir"
    }

    Write-Host "Installed repo-knowledge at $Destination (available as repo-knowledge on PATH; open terminals may need to be restarted)."
}
finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $TemporaryDir
}
