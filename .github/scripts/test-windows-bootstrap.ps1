$ErrorActionPreference = 'Stop'
$Root = Join-Path ([IO.Path]::GetTempPath()) ("repo-knowledge-bootstrap-test-" + [Guid]::NewGuid().ToString('N'))
$OriginalPath = $env:Path
$Installer = Join-Path $PSScriptRoot '../../skills/repository-knowledge/scripts/install-binary.ps1'
$Version = 'v0.9.0'
$Artifact = 'repo-knowledge-windows-amd64.exe'
$Tools = Join-Path $Root 'tools'
$BinDir = Join-Path $Root 'bin'
$Release = Join-Path $Root 'release'

function Invoke-WebRequest($Uri, $OutFile, [switch]$UseBasicParsing) {
    $Name = ([uri]$Uri).Segments[-1]
    Copy-Item -LiteralPath (Join-Path $Release $Name) -Destination $OutFile
}

try {
    New-Item -ItemType Directory -Path $Root, $Tools, $BinDir, $Release | Out-Null
    $Fixture = Join-Path $Root 'fixture.go'
    @'
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	log, err := os.OpenFile(os.Getenv("REPO_BOOTSTRAP_TEST_LOG"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	defer log.Close()

	if filepath.Base(os.Args[0]) == "gh.exe" {
		args := os.Args[1:]
		const flags = "--repo rustedzone/repository-knowledge --source-ref refs/tags/v0.9.0 --signer-workflow rustedzone/repository-knowledge/.github/workflows/release.yml"
		if len(args) != 9 || args[0] != "attestation" || args[1] != "verify" || strings.Join(args[3:], " ") != flags {
			os.Exit(2)
		}
		name := filepath.Base(args[2])
		fmt.Fprintln(log, "verify "+name)
		if name == os.Getenv("REPO_BOOTSTRAP_TEST_REJECT") {
			os.Exit(1)
		}
		return
	}

	if len(os.Args) != 2 || os.Args[1] != "--version" {
		os.Exit(2)
	}
	fmt.Fprintln(log, "version")
	fmt.Println("repo-knowledge 0.9.0")
}
'@ | Set-Content -LiteralPath $Fixture
    $Candidate = Join-Path $Release $Artifact
    go build -o $Candidate $Fixture
    if ($LASTEXITCODE -ne 0) {
        throw 'Could not build the bootstrap test fixture.'
    }
    Copy-Item -LiteralPath $Candidate -Destination (Join-Path $Tools 'gh.exe')
    $env:PATH = "$Tools;$BinDir;$OriginalPath"
    $env:REPO_BOOTSTRAP_TEST_LOG = Join-Path $Root 'trace'
    $Digest = (Get-FileHash -Algorithm SHA256 -LiteralPath $Candidate).Hash
    "$Digest  $Artifact" | Set-Content -LiteralPath (Join-Path $Release 'SHA256SUMS')
    $Destination = Join-Path $BinDir 'repo-knowledge.exe'

    foreach ($Rejected in @('SHA256SUMS', $Artifact, '')) {
        $env:REPO_BOOTSTRAP_TEST_REJECT = $Rejected
        [IO.File]::WriteAllText($env:REPO_BOOTSTRAP_TEST_LOG, '')
        'previous installation' | Set-Content -LiteralPath $Destination
        $Expected = @('verify SHA256SUMS')
        if ($Rejected -ne 'SHA256SUMS') { $Expected += "verify $Artifact" }
        if (-not $Rejected) { $Expected += 'version' }
        $Failure = $null
        try {
            & $Installer -Version $Version -BinDir $BinDir -Yes
        }
        catch {
            $Failure = $_
        }

        $Trace = Get-Content -LiteralPath $env:REPO_BOOTSTRAP_TEST_LOG
        if (($Trace -join ',') -ne ($Expected -join ',')) {
            throw "Unexpected execution order: $($Trace -join ', ')"
        }
        if ($Rejected) {
            if (-not $Failure -or $Failure.Exception.Message -notlike "*attestation for $Rejected*") {
                throw "Expected attestation failure for $Rejected, got $Failure"
            }
            if ((Get-Content -LiteralPath $Destination) -ne 'previous installation') {
                throw 'Failed verification changed the installed binary.'
            }
        }
        elseif ($Failure -or (Get-FileHash -Algorithm SHA256 -LiteralPath $Destination).Hash -ne $Digest) {
            throw "Verified fixture was not installed: $Failure"
        }
    }
}
finally {
    $env:Path = $OriginalPath
    Remove-Item Env:REPO_BOOTSTRAP_TEST_LOG, Env:REPO_BOOTSTRAP_TEST_REJECT -ErrorAction SilentlyContinue
    if (Test-Path $Root) {
        Remove-Item -LiteralPath $Root -Recurse -Force
    }
}
