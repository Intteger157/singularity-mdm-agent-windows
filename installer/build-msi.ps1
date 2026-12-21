param(
    [Parameter(Mandatory = $true)]
    [string]$ServerUrl,

    [string]$Token,

    [switch]$UpdateOnly,
    [switch]$Versioned,
    [string]$OutDir = "dist",
    [switch]$SkipBuild
)

$ErrorActionPreference = "Stop"

if ($UpdateOnly -and $Token) {
    throw '-UpdateOnly cannot be combined with -Token.'
}
if (-not $UpdateOnly -and [string]::IsNullOrWhiteSpace($Token)) {
    throw 'Provide -Token for enrollment or -UpdateOnly for already enrolled devices.'
}

$installerDir = $PSScriptRoot
$agentRoot = Split-Path -Parent $installerDir
$version = & (Join-Path $agentRoot 'scripts\get-agent-version.ps1')
$stagingDir = Join-Path $installerDir "staging"
$outputDir = Join-Path $installerDir $OutDir
$stagingExe = Join-Path $stagingDir "singularity-agent.exe"
$msiName = if ($UpdateOnly) { 'singularity-agent-update.msi' } else { 'singularity-agent.msi' }
if ($Versioned) {
    $kind = if ($UpdateOnly) { 'update' } else { 'enrollment' }
    $msiName = "singularity-agent-$version-$kind.msi"
}
$outputMsi = Join-Path $outputDir $msiName

New-Item -ItemType Directory -Force -Path $stagingDir, $outputDir | Out-Null

if (-not $SkipBuild) {
    & (Join-Path $agentRoot "scripts\ensure-icon-resource.ps1") -AgentRoot $agentRoot

    Write-Host "Building singularity-agent.exe ..."
    Push-Location $agentRoot
    try {
        $env:GOOS = "windows"
        $env:GOARCH = "amd64"
        $env:CGO_ENABLED = "0"
        go build -trimpath "-ldflags=-s -w -H windowsgui" -o $stagingExe .
        if ($LASTEXITCODE -ne 0) { throw "Go build failed with exit code $LASTEXITCODE" }
    }
    finally {
        Pop-Location
    }
} elseif (-not (Test-Path $stagingExe)) {
    throw "Staging binary not found: $stagingExe. Run build-agent.ps1 first or omit -SkipBuild."
}

if (-not (Get-Command wix -ErrorAction SilentlyContinue)) {
    throw @"
WiX v4 is required on Windows to build MSI packages.

Install once:
  dotnet tool install --global wix

Then restart PowerShell and rerun this script.

Note: WiX cannot build MSI inside a Linux Docker container.
"@
}

Write-Host "Building $msiName with WiX ..."
Push-Location $installerDir
$previousToken = $env:MDM_MSI_ENROLLMENT
try {
    # Keep the secret out of the WiX command line and debug database.
    $env:MDM_MSI_ENROLLMENT = $null
    $packageType = 'update'
    if (-not $UpdateOnly) {
        $env:MDM_MSI_ENROLLMENT = $Token
        $packageType = 'enrollment'
    }
    wix build Package.wxs `
        -arch x64 `
        -d "ServerUrl=$ServerUrl" `
        -d "AgentVersion=$version" `
        -d "PackageType=$packageType" `
        -d "AgentBinary=staging/singularity-agent.exe" `
        -pdbtype none `
        -o "$OutDir/$msiName"

    if ($LASTEXITCODE -ne 0) {
        throw "wix build failed with exit code $LASTEXITCODE"
    }
}
finally {
    $env:MDM_MSI_ENROLLMENT = $previousToken
    Pop-Location
}

if (-not (Test-Path $outputMsi)) {
    throw "MSI was not created: $outputMsi"
}

Write-Host "Done: $outputMsi"
