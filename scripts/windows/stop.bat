@echo off
setlocal
cd /d "%~dp0" || exit /b 1
".\sinkcast.exe" stop
if errorlevel 1 (
    pause
    exit /b 1
)
