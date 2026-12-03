@echo off
chcp 65001 >nul
setlocal

echo Stopping preview processes on ports 6656 and 6657...
powershell -NoProfile -ExecutionPolicy Bypass -Command "$pids = Get-NetTCPConnection -LocalPort 6656,6657 -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique; if ($pids) { $pids | ForEach-Object { Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue; Write-Host ('Stopped PID ' + $_) } } else { Write-Host 'No process listening on 6656 or 6657.' }"
echo Done.
timeout /t 2 >nul
