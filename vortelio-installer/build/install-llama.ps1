# PullAI - llama.cpp auto-installer for Windows
# This script downloads and installs llama.cpp into PullAI's bin/ directory

param(
    [string]$InstallDir = "$env:PROGRAMFILES\PullAI"
)

$BinDir = Join-Path $InstallDir "bin"
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

Write-Host "Ricerca ultima versione di llama.cpp..." -ForegroundColor Cyan

$zipPath = $null
try {
    $ErrorActionPreference = 'Stop'
    $releases = Invoke-RestMethod 'https://api.github.com/repos/ggml-org/llama.cpp/releases?per_page=15'
    $asset = $releases.assets | Where-Object {
        $_.name -match '^llama-b\d+-bin-win-cpu-x64\.zip$'
    } | Sort-Object { [int]($_.name.Split('-')[1].Substring(1)) } -Descending | Select-Object -First 1

    if ($asset) {
        $zipPath = Join-Path $env:TEMP ("llama-" + [guid]::NewGuid().ToString() + ".zip")
        Write-Host "Download: $($asset.name) ($([math]::Round($asset.size/1MB,1)) MB)..." -ForegroundColor Cyan
        
        $wc = New-Object System.Net.WebClient
        try { $wc.DownloadFile($asset.browser_download_url, $zipPath) } finally { $wc.Dispose() }
        if (("sha256:" + (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash) -ne $asset.digest) {
            throw "Checksum SHA-256 non valido."
        }
        
        Write-Host "Estrazione in $BinDir..." -ForegroundColor Cyan
        Expand-Archive -LiteralPath $zipPath -DestinationPath $BinDir -Force

        # Verify llama-cli.exe exists
        $llamaExe = Get-ChildItem -Path $BinDir -Filter "llama-cli.exe" -Recurse | Select-Object -First 1
        if ($llamaExe) {
            # Move to bin root if nested
            if ($llamaExe.Directory.FullName -ne $BinDir) {
                Get-ChildItem -Path $llamaExe.Directory.FullName -Filter "*.exe" | Move-Item -Destination $BinDir -Force
                Get-ChildItem -Path $llamaExe.Directory.FullName -Filter "*.dll" | Move-Item -Destination $BinDir -Force
            }
            Write-Host "llama.cpp installato: $($llamaExe.FullName)" -ForegroundColor Green
        } else {
            throw "llama-cli.exe non trovato."
        }
    } else {
        throw "Nessun archivio Windows compatibile."
    }
} catch {
    Write-Host "Errore download: $_" -ForegroundColor Red
    Write-Host "Installa manualmente da: https://github.com/ggml-org/llama.cpp/releases" -ForegroundColor Yellow
    exit 1
} finally {
    if ($zipPath -and (Test-Path -LiteralPath $zipPath)) { Remove-Item -LiteralPath $zipPath -Force }
}

# Add bin/ to PATH if not already there
$currentPath = [Environment]::GetEnvironmentVariable("Path", "Machine")
if ($currentPath -notlike "*$BinDir*") {
    [Environment]::SetEnvironmentVariable("Path", "$currentPath;$BinDir", "Machine")
    Write-Host "PATH aggiornato: $BinDir aggiunto." -ForegroundColor Green
}

Write-Host "`nDone! Apri un nuovo terminale e prova: llama-cli --version" -ForegroundColor Green
