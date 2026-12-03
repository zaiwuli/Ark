@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

echo [1/3] Stopping existing preview processes on ports 5656 and 5657...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-NetTCPConnection -LocalPort 5656,5657 -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique | ForEach-Object { Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue }"

set "DATA_DIR=%TEMP%\ark-archiver-ui\data"
if not exist "%DATA_DIR%" mkdir "%DATA_DIR%"

echo [2/3] Starting Ark (port 5656)...
start "Ark-5656" powershell -NoExit -Command "$env:ARK_DATA_DIR='%DATA_DIR%'; $env:ARK_LISTEN_ADDR=':5656'; $env:ARK_NO_AUTH='true'; go run ./cmd/ark"

echo [3/3] Starting Archiver (port 5657)...
start "Archiver-5657" powershell -NoExit -Command "$env:ARCHIVER_DATA_DIR='%DATA_DIR%'; $env:ARCHIVER_LISTEN_ADDR=':5657'; $env:ARCHIVER_ARK_BASE_URL='http://127.0.0.1:5656'; go run ./cmd/archiver"

echo.
echo Preview started!
echo   Ark:      http://127.0.0.1:5656
echo   Archiver: http://127.0.0.1:5657
echo.
timeout /t 3 >nul
