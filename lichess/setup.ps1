# Installs lichess-bot next to this repository and gives it the current Vajra.
# Run it again to update Vajra or the settings. Needs Go and Python 3.11 or later.
$ErrorActionPreference = 'Stop'

$repo = Split-Path $PSScriptRoot -Parent
$bot = Join-Path (Split-Path $repo -Parent) 'lichess-bot'
$python = Join-Path $bot 'venv\Scripts\python.exe'

if (-not (Test-Path $python)) {
    if (-not (Get-Command py -ErrorAction SilentlyContinue)) {
        throw 'Python is missing. Install it with "winget install Python.Python.3.13", open a new terminal and try again.'
    }

    py -3 -c 'import sys; sys.exit(sys.version_info < (3, 11))'
    if ($LASTEXITCODE -ne 0) { throw 'lichess-bot needs Python 3.11 or later.' }
}

if (-not (Test-Path (Join-Path $bot 'lichess-bot.py'))) {
    if (Test-Path $bot) { throw "$bot exists but does not hold lichess-bot. Move it away first." }

    Write-Host 'Downloading lichess-bot'
    $temp = Join-Path $env:TEMP ('lichess-bot-' + [guid]::NewGuid())
    New-Item -ItemType Directory $temp | Out-Null
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes downloads very slow
    Invoke-WebRequest 'https://github.com/lichess-bot-devs/lichess-bot/archive/refs/heads/master.zip' -OutFile "$temp\bot.zip" -UseBasicParsing
    Expand-Archive "$temp\bot.zip" $temp
    Move-Item "$temp\lichess-bot-master" $bot
    Remove-Item $temp -Recurse
}

if (-not (Test-Path $python)) {
    py -3 -m venv (Join-Path $bot 'venv')
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the Python environment.' }
}

Write-Host 'Installing the Python packages of lichess-bot'
& $python -m pip install --quiet -r (Join-Path $bot 'requirements.txt')
if ($LASTEXITCODE -ne 0) { throw 'Could not install the Python packages.' }

Write-Host 'Building Vajra'
New-Item -ItemType Directory -Force (Join-Path $bot 'engines') | Out-Null
Push-Location $repo
try {
    go build -o (Join-Path $bot 'engines\vajra.exe') ./cmd/uci
    if ($LASTEXITCODE -ne 0) { throw 'Could not build Vajra. If the bot is running, stop it first.' }
} finally {
    Pop-Location
}

Copy-Item (Join-Path $PSScriptRoot 'config.yml') (Join-Path $bot 'config.yml')

Write-Host "Done. Start the bot with lichess\start.ps1"
