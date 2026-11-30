# scripts/test-install.ps1
# Deterministic offline unit & integration tests for install.ps1

$ErrorActionPreference = "Stop"

$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$InstallPs1 = (Resolve-Path (Join-Path $RepoRoot "install.ps1")).Path

Write-Host "=================================================" -ForegroundColor Cyan
Write-Host " OpenLeet install.ps1 Test Suite" -ForegroundColor Cyan
Write-Host "=================================================" -ForegroundColor Cyan

$passed = 0
$failed = 0

function Assert-Test {
    param(
        [string]$Name,
        [scriptblock]$Block
    )
    Write-Host -NoNewline "[TEST] $Name ... "
    try {
        & $Block
        Write-Host "PASS" -ForegroundColor Green
        $script:passed++
    } catch {
        Write-Host "FAIL" -ForegroundColor Red
        Write-Host "       Error: $($_.Exception.Message)" -ForegroundColor Red
        $script:failed++
    }
}

# 1. Parse check install.ps1
Assert-Test "Parse-check install.ps1 for syntax errors" {
    $tokens = $null
    $errors = $null
    $ast = [System.Management.Automation.Language.Parser]::ParseFile($InstallPs1, [ref]$tokens, [ref]$errors)
    if ($errors -and $errors.Count -gt 0) {
        throw "Syntax errors found: $($errors -join '; ')"
    }
}

# Helper to run install.ps1 in an isolated child process
function Invoke-InstallScript {
    param(
        [hashtable]$EnvOverrides
    )
    $psExe = if (Get-Command pwsh -ErrorAction SilentlyContinue) { "pwsh" } else { "powershell" }

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = (Get-Command $psExe).Source
    $psi.Arguments = "-NoProfile -ExecutionPolicy Bypass -File `"$InstallPs1`""
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true

    foreach ($k in $EnvOverrides.Keys) {
        $psi.EnvironmentVariables[$k] = [string]$EnvOverrides[$k]
    }

    $proc = [System.Diagnostics.Process]::Start($psi)
    $outTask = $proc.StandardOutput.ReadToEndAsync()
    $errTask = $proc.StandardError.ReadToEndAsync()
    $proc.WaitForExit()

    return [PSCustomObject]@{
        ExitCode = $proc.ExitCode
        Output = ($outTask.Result + "`n" + $errTask.Result)
    }
}

# Temporary fixture directory
$fixtureDir = Join-Path $env:TEMP ("openleet-ps1-test-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $fixtureDir -Force | Out-Null

try {
    # Create mock openleet.exe and zip archive
    $stageDir = Join-Path $fixtureDir "stage"
    New-Item -ItemType Directory -Path $stageDir -Force | Out-Null
    $mockExe = Join-Path $stageDir "openleet.exe"
    Set-Content -Path $mockExe -Value "MZ-mock-openleet-binary-for-installer-test"

    $zipX64 = Join-Path $fixtureDir "openleet_Windows_x86_64.zip"
    Compress-Archive -Path $mockExe -DestinationPath $zipX64 -Force
    $hashX64 = (Get-FileHash -Path $zipX64 -Algorithm SHA256).Hash.ToLowerInvariant()

    # 2. Test: Missing arm64 asset does not fall back to amd64
    Assert-Test "Missing arm64 asset fails and does not fall back to x86_64" {
        $testDir = Join-Path $fixtureDir "t_arm64_missing"
        $installDir = Join-Path $testDir "bin"
        New-Item -ItemType Directory -Path $testDir -Force | Out-Null

        $checksumFile = Join-Path $testDir "checksums.txt"
        "$hashX64  openleet_Windows_x86_64.zip" | Out-File -FilePath $checksumFile -Encoding ASCII

        # Feed has ONLY x86_64
        $feed = @{
            latest = @{
                tag = "v0.5.0-beta"
                checksumsUrl = $checksumFile
            }
            downloads = @{
                windows = @{
                    x86_64 = @{
                        name = "openleet_Windows_x86_64.zip"
                        url = $zipX64
                        apiUrl = $null
                        sha256 = $hashX64
                    }
                }
            }
        }
        $feedFile = Join-Path $testDir "version.json"
        ($feed | ConvertTo-Json -Depth 5) | Out-File -FilePath $feedFile -Encoding UTF8

        $res = Invoke-InstallScript -EnvOverrides @{
            OPENLEET_INSTALL_DIR = $installDir
            OPENLEET_FEED_URL = $feedFile
            OPENLEET_ARCH = "arm64"
            OPENLEET_FORCE_DOWNLOAD = "1"
            OPENLEET_NO_PATH_UPDATE = "1"
        }

        if ($res.ExitCode -eq 0) {
            throw "Expected non-zero exit code, got 0"
        }
        if ($res.Output -notmatch "No asset found for Windows/arm64") {
            throw "Output did not indicate missing asset: $($res.Output)"
        }
        if ($res.Output -notmatch "Available assets:") {
            throw "Output did not list available assets: $($res.Output)"
        }
        $installed = Join-Path $installDir "openleet.exe"
        if (Test-Path $installed) {
            throw "openleet.exe was installed despite missing architecture asset"
        }
    }

    # 3. Test: Missing checksums.txt asset fails
    Assert-Test "Missing checksums.txt asset is fatal before install" {
        $testDir = Join-Path $fixtureDir "t_missing_checksums_asset"
        $installDir = Join-Path $testDir "bin"
        New-Item -ItemType Directory -Path $testDir -Force | Out-Null

        $feed = @{
            latest = @{
                tag = "v0.5.0-beta"
                checksumsUrl = ""
            }
            downloads = @{
                windows = @{
                    x86_64 = @{
                        name = "openleet_Windows_x86_64.zip"
                        url = $zipX64
                        apiUrl = $null
                        sha256 = $hashX64
                    }
                }
            }
        }
        $feedFile = Join-Path $testDir "version.json"
        ($feed | ConvertTo-Json -Depth 5) | Out-File -FilePath $feedFile -Encoding UTF8

        $res = Invoke-InstallScript -EnvOverrides @{
            OPENLEET_INSTALL_DIR = $installDir
            OPENLEET_FEED_URL = $feedFile
            OPENLEET_ARCH = "x86_64"
            OPENLEET_FORCE_DOWNLOAD = "1"
            OPENLEET_NO_PATH_UPDATE = "1"
        }

        if ($res.ExitCode -eq 0) {
            throw "Expected non-zero exit code when checksums.txt asset is missing"
        }
        if ($res.Output -notmatch "checksums\.txt") {
            throw "Error message did not mention checksums.txt: $($res.Output)"
        }
        $installed = Join-Path $installDir "openleet.exe"
        if (Test-Path $installed) {
            throw "openleet.exe was installed despite missing checksums.txt"
        }
    }

    # 4. Test: Missing checksum entry in checksums.txt fails
    Assert-Test "Missing checksum entry for target asset fails" {
        $testDir = Join-Path $fixtureDir "t_missing_entry"
        $installDir = Join-Path $testDir "bin"
        New-Item -ItemType Directory -Path $testDir -Force | Out-Null

        $checksumFile = Join-Path $testDir "checksums.txt"
        "$hashX64  openleet_Linux_x86_64.tar.gz" | Out-File -FilePath $checksumFile -Encoding ASCII

        $feed = @{
            latest = @{
                tag = "v0.5.0-beta"
                checksumsUrl = $checksumFile
            }
            downloads = @{
                windows = @{
                    x86_64 = @{
                        name = "openleet_Windows_x86_64.zip"
                        url = $zipX64
                        apiUrl = $null
                        sha256 = $hashX64
                    }
                }
            }
        }
        $feedFile = Join-Path $testDir "version.json"
        ($feed | ConvertTo-Json -Depth 5) | Out-File -FilePath $feedFile -Encoding UTF8

        $res = Invoke-InstallScript -EnvOverrides @{
            OPENLEET_INSTALL_DIR = $installDir
            OPENLEET_FEED_URL = $feedFile
            OPENLEET_ARCH = "x86_64"
            OPENLEET_FORCE_DOWNLOAD = "1"
            OPENLEET_NO_PATH_UPDATE = "1"
        }

        if ($res.ExitCode -eq 0) {
            throw "Expected non-zero exit code when checksum entry is missing"
        }
        if ($res.Output -notmatch "has no entry for openleet_Windows_x86_64\.zip") {
            throw "Output did not indicate missing entry: $($res.Output)"
        }
        $installed = Join-Path $installDir "openleet.exe"
        if (Test-Path $installed) {
            throw "openleet.exe was installed despite missing checksum entry"
        }
    }

    # 5. Test: Checksum mismatch fails
    Assert-Test "SHA-256 hash mismatch is fatal" {
        $testDir = Join-Path $fixtureDir "t_mismatch"
        $installDir = Join-Path $testDir "bin"
        New-Item -ItemType Directory -Path $testDir -Force | Out-Null

        $checksumFile = Join-Path $testDir "checksums.txt"
        "0000000000000000000000000000000000000000000000000000000000000000  openleet_Windows_x86_64.zip" | Out-File -FilePath $checksumFile -Encoding ASCII

        $feed = @{
            latest = @{
                tag = "v0.5.0-beta"
                checksumsUrl = $checksumFile
            }
            downloads = @{
                windows = @{
                    x86_64 = @{
                        name = "openleet_Windows_x86_64.zip"
                        url = $zipX64
                        apiUrl = $null
                        sha256 = $hashX64
                    }
                }
            }
        }
        $feedFile = Join-Path $testDir "version.json"
        ($feed | ConvertTo-Json -Depth 5) | Out-File -FilePath $feedFile -Encoding UTF8

        $res = Invoke-InstallScript -EnvOverrides @{
            OPENLEET_INSTALL_DIR = $installDir
            OPENLEET_FEED_URL = $feedFile
            OPENLEET_ARCH = "x86_64"
            OPENLEET_FORCE_DOWNLOAD = "1"
            OPENLEET_NO_PATH_UPDATE = "1"
        }

        if ($res.ExitCode -eq 0) {
            throw "Expected non-zero exit code on checksum mismatch"
        }
        if ($res.Output -notmatch "SHA-256 mismatch") {
            throw "Output did not indicate SHA-256 mismatch: $($res.Output)"
        }
        $installed = Join-Path $installDir "openleet.exe"
        if (Test-Path $installed) {
            throw "openleet.exe was installed despite checksum mismatch"
        }
    }

    # 6. Test: Successful installation
    Assert-Test "Successful install verifies SHA-256 and extracts openleet.exe" {
        $testDir = Join-Path $fixtureDir "t_success"
        $installDir = Join-Path $testDir "bin"
        New-Item -ItemType Directory -Path $testDir -Force | Out-Null

        $checksumFile = Join-Path $testDir "checksums.txt"
        "$hashX64  openleet_Windows_x86_64.zip" | Out-File -FilePath $checksumFile -Encoding ASCII

        $feed = @{
            latest = @{
                tag = "v0.5.0-beta"
                checksumsUrl = $checksumFile
            }
            downloads = @{
                windows = @{
                    x86_64 = @{
                        name = "openleet_Windows_x86_64.zip"
                        url = $zipX64
                        apiUrl = $null
                        sha256 = $hashX64
                    }
                }
            }
        }
        $feedFile = Join-Path $testDir "version.json"
        ($feed | ConvertTo-Json -Depth 5) | Out-File -FilePath $feedFile -Encoding UTF8

        $res = Invoke-InstallScript -EnvOverrides @{
            OPENLEET_INSTALL_DIR = $installDir
            OPENLEET_FEED_URL = $feedFile
            OPENLEET_ARCH = "x86_64"
            OPENLEET_FORCE_DOWNLOAD = "1"
            OPENLEET_NO_PATH_UPDATE = "1"
        }

        if ($res.ExitCode -ne 0) {
            throw "Expected 0 exit code, got $($res.ExitCode). Output: $($res.Output)"
        }
        if ($res.Output -notmatch "SHA-256 verified") {
            throw "Output did not contain 'SHA-256 verified': $($res.Output)"
        }
        $installed = Join-Path $installDir "openleet.exe"
        if (-not (Test-Path $installed)) {
            throw "openleet.exe was not installed in $installDir"
        }
    }
} finally {
    if (Test-Path $fixtureDir) {
        Remove-Item $fixtureDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Write-Host "=================================================" -ForegroundColor Cyan
if ($failed -eq 0) {
    Write-Host " ALL POWERSHELL INSTALLER TESTS PASSED ($passed passed)" -ForegroundColor Green
    exit 0
} else {
    Write-Host " FAILED ($passed passed, $failed failed)" -ForegroundColor Red
    exit 1
}
