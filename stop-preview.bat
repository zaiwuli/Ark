@echo off
chcp 65001 >nul
setlocal

echo Stopping preview processes on ports 5656 and 5657...
powershell -NoProfile -ExecutionPolicy Bypass -Command "$pids = Get-NetTCPConnection -LocalPort 5656,5657 -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique; if ($pids) { $pids | ForEach-Object { Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue; Write-Host ('Stopped PID ' + $_) } } else { Write-Host 'No process listening on 5656 or 5657.' }"
echo Done.
timeout /t 2 >nul
