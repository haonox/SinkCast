@echo off
setlocal
cd /d "%~dp0" || exit /b 1
".\sinkcast.exe" start --phone %*
if errorlevel 1 (
    echo.
    echo Check README.txt for setup and troubleshooting.
    pause
    exit /b 1
)
