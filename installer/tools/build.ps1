# Build and test the single-file distribution. Run after prepare.py.
[CmdletBinding()]
param([switch]$Standard)
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $assets = Get-Content -Raw -LiteralPath 'assets/hashes.json' | ConvertFrom-Json
    $stock = $assets.'engine.zip' -eq 'f1b2fedb1bc3c916c766a7bbaa4231d81cb006fdcf1738dff6376988aae7fc40'
    if ($stock -ne $Standard.IsPresent) { throw 'Wrong KJK build for this package' }
    $name = if ($Standard) { 'Test-Only-Stock.exe' } else { 'Spire-Light-Setup-1.5.0-preview.2-x64.exe' }
    $out = New-Item -ItemType Directory -Force -Path 'out'
    $env:SPIRE_SETUP_EXE = Join-Path $out.FullName $name
    $env:CGO_ENABLED = '0'
    go run -buildvcs=false ./resources
    if ($LASTEXITCODE) { throw 'Windows resources failed' }
    go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o $env:SPIRE_SETUP_EXE .
    if ($LASTEXITCODE) { throw 'Setup build failed' }
    $file = Get-Item -LiteralPath $env:SPIRE_SETUP_EXE
    if ($file.VersionInfo.ProductName -ne 'Spire Light' -or $file.VersionInfo.FileMajorPart -ne 1) {
        throw 'Missing version resources'
    }
    if (!$Standard -and ($file.VersionInfo.OriginalFilename -cne $name -or
        $file.VersionInfo.FileVersion -cne '1.5.0-preview.2' -or
        $file.VersionInfo.ProductVersion -cne $file.VersionInfo.FileVersion -or
        $file.VersionInfo.FileMinorPart -ne 5 -or $file.VersionInfo.FileBuildPart -ne 0 -or
        $file.VersionInfo.FilePrivatePart -ne 2)) {
        throw 'Setup name and Windows version metadata must agree'
    }
    go test -count=1 -v -run '^(TestSetupEXE|TestUpgradeSetupEXE|TestSteamSessionEXE)$' .
    if ($LASTEXITCODE) { throw 'Setup UI test failed' }
    if (!$Standard) {
        $hash = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
        $line = "$hash  $name"
        [IO.File]::WriteAllText((Join-Path $out.FullName 'SHA256SUMS'), $line + [char]10, [Text.Encoding]::ASCII)
        Write-Output $line
    }
} finally {
    Remove-Item Env:SPIRE_SETUP_EXE -ErrorAction SilentlyContinue
    Pop-Location
}
