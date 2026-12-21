param(
    [string]$ServerUrl,
    [string]$Token,
    [switch]$Msi,
    [switch]$UpdateOnly,
    [switch]$Release,
    [switch]$SkipAutopilotPublish,
    [string]$AutopilotDir
)

$ErrorActionPreference = "Stop"

if ($Release -and ($UpdateOnly -or $Msi)) {
    throw '-Release includes both MSI packages. Use it without -Msi or -UpdateOnly.'
}
if ($Release -and -not $ServerUrl) { throw '-Release requires -ServerUrl.' }
if ($Release -and -not $Token) {
    $secret = Read-Host 'Organization enrollment token (Windows > Add device)' -AsSecureString
    $Token = [System.Net.NetworkCredential]::new('', $secret).Password.Trim()
    $secret.Dispose()
}
$buildMsi = $Release -or $Msi -or $UpdateOnly -or ($ServerUrl -and $Token)
if ($buildMsi -and (-not $ServerUrl -or (-not $UpdateOnly -and -not $Token))) {
    throw 'MSI build requires -ServerUrl and either -Token or -UpdateOnly.'
}
if ($UpdateOnly -and $Token) {
    throw '-UpdateOnly cannot be combined with -Token.'
}

$agentRoot = $PSScriptRoot
$installerDir = Join-Path $agentRoot "installer"
$stagingDir = Join-Path $installerDir "staging"
$stagingExe = Join-Path $stagingDir "singularity-agent.exe"
$version = & (Join-Path $agentRoot 'scripts\get-agent-version.ps1')

New-Item -ItemType Directory -Force -Path $stagingDir | Out-Null

& (Join-Path $agentRoot "scripts\ensure-icon-resource.ps1") -AgentRoot $agentRoot

Write-Host "Building singularity-agent.exe (shared binary for Autopilot EXE and MSI) ..."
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

$builder = Join-Path $installerDir 'build-msi.ps1'
if ($Release) {
    $outDir = "dist\$version"
    $releaseDir = Join-Path $installerDir $outDir
    $options = @{ ServerUrl = $ServerUrl; OutDir = $outDir; Versioned = $true; SkipBuild = $true }
    & $builder @options -Token $Token
    & $builder @options -UpdateOnly
    $uploadExe = Join-Path $releaseDir "singularity-agent-$version.exe"
    Copy-Item -LiteralPath $stagingExe -Destination $uploadExe -Force
    Write-Host "Autopilot upload: $uploadExe"
} elseif ($buildMsi) {
    & $builder -ServerUrl $ServerUrl -Token $Token -UpdateOnly:$UpdateOnly -SkipBuild
}

if ($AutopilotDir -and -not $SkipAutopilotPublish) {
    New-Item -ItemType Directory -Force -Path $AutopilotDir | Out-Null
    $autopilotExe = Join-Path $AutopilotDir "singularity-agent.exe"
    Copy-Item -Force $stagingExe $autopilotExe
    Write-Host "Local Autopilot copy: $autopilotExe"
}
