# OpenLeet Windows Installer
# Usage: irm https://raw.githubusercontent.com/srikar-up/openleet/main/install.ps1 | iex
# Or run locally from a clone: .\install.ps1

$ErrorActionPreference = "Stop"

$Repo = "srikar-up/openleet"
$InstallDir = if ($env:OPENLEET_INSTALL_DIR) { $env:OPENLEET_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "openleet\bin" }

Write-Host @"
  ___                    _                 _
 / _ \ _ __   ___ _ __ | |    ___  ___  _| |_
| | | | '_ \ / _ \ '_ \| |   / _ \/ _ \/ _   _|
| |_| | |_) |  __/ | | | |__|  __/  __/ (_| |_
 \___/| .__/ \___|_| |_|_____\___|\___|\__|\__|
      |_|
  Distraction-free offline DSA practice
"@ -ForegroundColor Cyan

if (-not (Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
}

Write-Host "Installing OpenLeet to: $InstallDir" -ForegroundColor Gray

$TargetExe = Join-Path $InstallDir "openleet.exe"
$SourceExe = $null

# Prefer a local build so contributors can install without a release, unless explicitly testing/forcing download.
$preferLocal = -not $env:OPENLEET_FORCE_DOWNLOAD -and -not $env:OPENLEET_FEED_URL
if ($preferLocal -and $PSScriptRoot) {
    $candidate = Join-Path $PSScriptRoot "bin\openleet.exe"
    if (Test-Path $candidate) { $SourceExe = $candidate }
}

if ($preferLocal -and -not $SourceExe) {
    $repoRoot = $PSScriptRoot
    if (-not $repoRoot -or -not (Test-Path (Join-Path $repoRoot "cmd\openleet\main.go"))) {
        if (Test-Path ".\cmd\openleet\main.go") { $repoRoot = (Get-Location).Path } else { $repoRoot = $null }
    }
    if ($repoRoot -and (Get-Command go -ErrorAction SilentlyContinue)) {
        Write-Host "Building OpenLeet with the local Go toolchain..." -ForegroundColor Yellow
        Push-Location $repoRoot
        try {
            go build -o $TargetExe ./cmd/openleet
        } finally {
            Pop-Location
        }
        $SourceExe = $TargetExe
    }
}

function Get-FeedData {
    param(
        [Parameter(Mandatory=$true)] [string] $Url,
        [hashtable] $Headers = @{}
    )
    if ($Url -like "file://*" -or (Test-Path $Url -ErrorAction SilentlyContinue)) {
        $path = if ($Url -like "file://*") { [System.Uri]$Url | Select-Object -ExpandProperty LocalPath } else { $Url }
        return (Get-Content -Raw -Path $path -Encoding UTF8 | ConvertFrom-Json)
    }
    return (Invoke-RestMethod -Uri $Url -Headers $Headers -TimeoutSec 15)
}

function Download-AssetFile {
    param(
        [Parameter(Mandatory=$true)] $Asset,
        [Parameter(Mandatory=$true)] [string] $Destination,
        [hashtable] $Headers = @{}
    )
    $url = $Asset.browser_download_url
    $apiUrl = if ($Asset.apiUrl) { $Asset.apiUrl } else { $Asset.url }

    if ($url -like "file://*" -or (Test-Path $url -ErrorAction SilentlyContinue)) {
        $path = if ($url -like "file://*") { [System.Uri]$url | Select-Object -ExpandProperty LocalPath } else { $url }
        Copy-Item -Path $path -Destination $Destination -Force
        return
    }

    $downloaded = $false
    if ($url) {
        try {
            Invoke-WebRequest -Uri $url -Headers $Headers -OutFile $Destination -UseBasicParsing
            $downloaded = $true
        } catch {
            if (-not $apiUrl -or $apiUrl -eq $url) {
                throw $_
            }
            Write-Host "Direct download failed; retrying through the GitHub API..." -ForegroundColor Yellow
        }
    }

    if (-not $downloaded) {
        if (-not $apiUrl) {
            throw "Download failed and no API URL available for $($Asset.name)."
        }
        $apiHeaders = @{}
        foreach ($k in $Headers.Keys) { $apiHeaders[$k] = $Headers[$k] }
        $apiHeaders["Accept"] = "application/octet-stream"
        Invoke-WebRequest -Uri $apiUrl -Headers $apiHeaders -OutFile $Destination -UseBasicParsing
    }
}

if (-not $SourceExe) {
    Write-Host "Downloading the latest Windows release..." -ForegroundColor Yellow

    $headers = @{ "User-Agent" = "openleet-installer" }
    $release = $null

    $feedUrl = if ($env:OPENLEET_FEED_URL) { $env:OPENLEET_FEED_URL } else { "https://raw.githubusercontent.com/$Repo/main/version.json" }

    if (-not $env:OPENLEET_VERSION) {
        try {
            Write-Host "Reading version feed: $feedUrl" -ForegroundColor Gray
            $feed = Get-FeedData -Url $feedUrl -Headers $headers
            if ($feed -and $feed.latest -and $feed.downloads -and $feed.downloads.windows) {
                $assets = @()
                foreach ($prop in $feed.downloads.windows.PSObject.Properties) {
                    $item = $prop.Value
                    if ($item -and $item.name) {
                        $assets += [PSCustomObject]@{
                            name = $item.name
                            browser_download_url = $item.url
                            apiUrl = $item.apiUrl
                            url = $item.apiUrl
                            sha256 = $item.sha256
                        }
                    }
                }
                if ($feed.latest.checksumsUrl) {
                    $assets += [PSCustomObject]@{
                        name = "checksums.txt"
                        browser_download_url = $feed.latest.checksumsUrl
                        apiUrl = $null
                        url = $null
                    }
                }
                $release = [PSCustomObject]@{
                    tag_name = $feed.latest.tag
                    assets = $assets
                }
            }
        } catch {
            Write-Host "Feed retrieval failed: $($_.Exception.Message); falling back to GitHub API..." -ForegroundColor Yellow
        }
    }

    if (-not $release) {
        Write-Host "Querying GitHub API..." -ForegroundColor Gray
        if ($env:OPENLEET_VERSION) {
            $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/tags/$($env:OPENLEET_VERSION)" -Headers $headers
        } else {
            $releases = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases?per_page=1" -Headers $headers
            $release = $releases | Select-Object -First 1
        }
        if (-not $release) {
            throw "No OpenLeet release found. Install Go and run this script from a clone instead."
        }
    }

    $rawArch = if ($env:OPENLEET_ARCH) { $env:OPENLEET_ARCH } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch -Regex ($rawArch) {
        "^(ARM64|aarch64)$" { "arm64" }
        "^(AMD64|x86_64|x64)$" { "x86_64" }
        default {
            throw "Unsupported architecture: $rawArch"
        }
    }

    $assetName = "openleet_Windows_$arch.zip"
    $asset = $release.assets | Where-Object { $_.name -eq $assetName } | Select-Object -First 1
    if (-not $asset) {
        $available = ($release.assets | ForEach-Object { $_.name }) -join ", "
        if (-not $available) { $available = "(none)" }
        throw "No asset found for Windows/$arch ($assetName) in release $($release.tag_name). Available assets: $available"
    }

    $checksumAsset = $release.assets | Where-Object { $_.name -eq "checksums.txt" } | Select-Object -First 1
    if (-not $checksumAsset -or -not $checksumAsset.browser_download_url) {
        throw "Mandatory checksums.txt asset is missing from release $($release.tag_name)."
    }

    $tempDir = Join-Path $env:TEMP ("openleet-" + [guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Path $tempDir -Force | Out-Null
    try {
        $checksumPath = Join-Path $tempDir "checksums.txt"
        Write-Host "Downloading checksums.txt..." -ForegroundColor Gray
        Download-AssetFile -Asset $checksumAsset -Destination $checksumPath -Headers $headers
        if (-not (Test-Path $checksumPath) -or (Get-Item $checksumPath).Length -eq 0) {
            throw "Downloaded checksums.txt is empty."
        }

        $expected = $null
        foreach ($line in (Get-Content $checksumPath)) {
            $trimmed = $line.Trim()
            if (-not $trimmed -or $trimmed.StartsWith("#")) { continue }
            $parts = $trimmed -split '\s+'
            if ($parts.Count -ge 2) {
                $filename = $parts[1].TrimStart('*')
                if ($filename -eq $asset.name -or $parts[-1].TrimStart('*') -eq $asset.name) {
                    $expected = $parts[0].ToLowerInvariant()
                    break
                }
            }
        }
        if (-not $expected) {
            throw "checksums.txt has no entry for $($asset.name)."
        }

        $zipPath = Join-Path $tempDir $asset.name
        Write-Host "Downloading $($asset.name)..." -ForegroundColor Yellow
        Download-AssetFile -Asset $asset -Destination $zipPath -Headers $headers
        if (-not (Test-Path $zipPath) -or (Get-Item $zipPath).Length -eq 0) {
            throw "Downloaded archive is empty: $($asset.name)"
        }

        $actual = (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actual -ne $expected) {
            throw "SHA-256 mismatch for $($asset.name) (expected $expected, got $actual)."
        }
        Write-Host "SHA-256 verified for $($asset.name)." -ForegroundColor Green

        Expand-Archive -Path $zipPath -DestinationPath $tempDir -Force
        $extracted = Get-ChildItem $tempDir -Recurse -Filter "openleet.exe" | Select-Object -First 1
        if (-not $extracted) { throw "The release archive did not contain openleet.exe." }
        Copy-Item $extracted.FullName $TargetExe -Force
        $SourceExe = $TargetExe
    } finally {
        if ($tempDir -and (Test-Path $tempDir)) {
            Remove-Item $tempDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

if ($SourceExe -and $SourceExe -ne $TargetExe) {
    Copy-Item $SourceExe $TargetExe -Force
}

$shouldUpdateUserPath = -not $env:OPENLEET_NO_PATH_UPDATE -and -not $env:OPENLEET_INSTALL_DIR
if ($shouldUpdateUserPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", [EnvironmentVariableTarget]::User)
    if (-not $userPath) { $userPath = "" }
    if ($userPath -split ";" -notcontains $InstallDir) {
        Write-Host "Adding $InstallDir to the user PATH..." -ForegroundColor Green
        $newPath = if ($userPath) { "$InstallDir;$userPath" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable("Path", $newPath, [EnvironmentVariableTarget]::User)
        $env:Path = "$InstallDir;$env:Path"
    } else {
        Write-Host "$InstallDir is already on the user PATH." -ForegroundColor Gray
    }
} else {
    $env:Path = "$InstallDir;$env:Path"
}

Write-Host @"

========================================================================
 OpenLeet installed successfully.
========================================================================
 Run:
   openleet

 Try:
   openleet --view roadmap
   openleet --list-themes

 Documentation: https://github.com/$Repo#readme
========================================================================
"@ -ForegroundColor Green
