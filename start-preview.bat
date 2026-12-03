@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

echo [1/3] Stopping existing preview processes on ports 6656 and 6657...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-NetTCPConnection -LocalPort 6656,6657 -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique | ForEach-Object { Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue }"

set "DATA_DIR=%TEMP%\ark-archiver-ui\data"
if not exist "%DATA_DIR%" mkdir "%DATA_DIR%"

echo [2/3] Starting Ark (port 6656)...
start "Ark-6656" powershell -NoExit -Command "$env:ARK_DATA_DIR='%DATA_DIR%'; $env:ARK_LISTEN_ADDR=':6656'; $env:ARK_NO_AUTH='true'; go run ./cmd/ark"

echo [3/3] Starting Archiver (port 6657)...
start "Archiver-6657" powershell -NoExit -Command "$env:ARCHIVER_DATA_DIR='%DATA_DIR%'; $env:ARCHIVER_LISTEN_ADDR=':6657'; $env:ARCHIVER_ARK_BASE_URL='http://127.0.0.1:6656'; go run ./cmd/archiver"

echo.
echo Preview started!
echo   Ark:      http://127.0.0.1:6656
echo   Archiver: http://127.0.0.1:6657
echo.
timeout /t 3 >nul
