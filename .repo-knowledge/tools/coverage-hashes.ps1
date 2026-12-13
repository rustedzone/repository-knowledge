# Hash only files the agent has reviewed. This helper never edits coverage data.
param(
    [Parameter(Mandatory = $true, Position = 0, ValueFromRemainingArguments = $true)]
    [string[]] $Paths
)

$ErrorActionPreference = 'Stop'
$root = (& git rev-parse --show-toplevel).Trim()
if ($LASTEXITCODE -ne 0) { throw 'Run this helper inside a Git repository.' }
$root = [System.IO.Path]::GetFullPath($root).TrimEnd([System.IO.Path]::DirectorySeparatorChar)
$prefix = $root + [System.IO.Path]::DirectorySeparatorChar
$lines = New-Object 'System.Collections.Generic.List[string]'

foreach ($path in $Paths) {
    if ([string]::IsNullOrWhiteSpace($path) -or [System.IO.Path]::IsPathRooted($path) -or $path.Contains("`t") -or $path.Contains("`n")) {
        throw "Unsafe repository-relative path: $path"
    }
    $candidate = [System.IO.Path]::GetFullPath((Join-Path $root $path))
    if (-not $candidate.StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "Path escapes repository: $path"
    }
    $relative = $candidate.Substring($prefix.Length)
    $current = $root
    foreach ($part in ($relative -split '[\\/]')) {
        $current = Join-Path $current $part
        $segment = Get-Item -LiteralPath $current -ErrorAction Stop
        if ($segment.Attributes -band [System.IO.FileAttributes]::ReparsePoint) {
            throw "Path traverses a link or junction: $path"
        }
    }
    $item = Get-Item -LiteralPath $candidate -ErrorAction Stop
    if ($item.PSIsContainer -or ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
        throw "Expected a regular file: $path"
    }
    $digest = (Get-FileHash -Algorithm SHA256 -LiteralPath $candidate).Hash.ToLowerInvariant()
    $lines.Add("$path`t$digest")
}

$lines | ForEach-Object { Write-Output $_ }
