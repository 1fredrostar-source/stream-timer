<#
.SYNOPSIS
    Build stream-timer.exe for Windows

.DESCRIPTION
    Compiles the Go application into a single standalone .exe with embedded web assets.
    Requires Go 1.21+ installed.

.EXAMPLE
    .\build.ps1
    .\build.ps1 -Version "1.2.3" -Output "dist\stream-timer.exe"
#>

param(
    [string]$Version = "1.0.0",
    [string]$Output = "stream-timer.exe",
    [switch]$RaceDetector,
    [switch]$TrimPath
)

$ErrorActionPreference = "Stop"

# Check Go version
$goVersion = go version
Write-Host "Using $goVersion" -ForegroundColor Cyan

# Build flags
$ldflags = @(
    "-s",           # strip symbols
    "-w",           # strip DWARF
    "-X main.version=$Version",
    "-X main.buildTime=$((Get-Date).ToString('yyyy-MM-dd HH:mm:ss'))"
) -join " "

$tags = "netgo"
$buildMode = "exe"

if ($RaceDetector) {
    $ldflags += " -race"
    Write-Host "Race detector enabled" -ForegroundColor Yellow
}

if ($TrimPath) {
    $ldflags += " -trimpath"
}

# Ensure output directory exists
$outDir = Split-Path $Output -Parent
if ($outDir -and -not (Test-Path $outDir)) {
    New-Item -ItemType Directory -Path $outDir | Out-Null
}

# Download dependencies
Write-Host "Downloading dependencies..." -ForegroundColor Cyan
go mod download
go mod verify

# Build
Write-Host "Building $Output..." -ForegroundColor Cyan
$startTime = Get-Date

$buildArgs = @(
    "build"
    "-ldflags", $ldflags
    "-tags", $tags
    "-o", $Output
    "."
)

if ($RaceDetector) {
    $buildArgs = @(
        "build"
        "-race"
        "-ldflags", $ldflags
        "-tags", $tags
        "-o", $Output
        "."
    )
}

go $buildArgs

$elapsed = (Get-Date) - $startTime
$size = (Get-Item $Output).Length / 1MB

Write-Host "Build completed in $($elapsed.TotalSeconds.ToString('F1'))s" -ForegroundColor Green
Write-Host "Output: $(Resolve-Path $Output) ($($size.ToString('F1')) MB)" -ForegroundColor Green

# Verify
Write-Host "`nVerifying binary..." -ForegroundColor Cyan
& $Output -version