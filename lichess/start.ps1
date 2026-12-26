# Starts the Lichess bot. The token is asked for each time and never saved.
$ErrorActionPreference = 'Stop'

$bot = Join-Path (Split-Path (Split-Path $PSScriptRoot -Parent) -Parent) 'lichess-bot'
$python = Join-Path $bot 'venv\Scripts\python.exe'

if (-not (Test-Path $python)) { throw 'Run lichess\setup.ps1 first.' }

if (-not $env:LICHESS_BOT_TOKEN) {
    $secret = Read-Host 'Lichess token (hidden while you paste it)' -AsSecureString
    $env:LICHESS_BOT_TOKEN = (New-Object Net.NetworkCredential('', $secret)).Password.Trim()
}

Push-Location $bot
try {
    & $python lichess-bot.py
} finally {
    Pop-Location
    Remove-Item Env:LICHESS_BOT_TOKEN
}
