@echo off
chcp 65001 >nul
setlocal EnableExtensions

net session >nul 2>&1
if errorlevel 1 (
  echo [ERROR] Please right-click this file and select "Run as administrator".
  echo.
  pause
  exit /b 1
)

echo === Allow LAN access to RSS-LLM-TTS frontend (port 3000 only) ===
echo.
echo Backend 3001 is proxied by Vite on this PC, no need to expose it to LAN.

netsh advfirewall firewall delete rule name="RSS-LLM-TTS Frontend 3000 (LAN)" >nul 2>&1
netsh advfirewall firewall add rule name="RSS-LLM-TTS Frontend 3000 (LAN)" dir=in action=allow protocol=TCP localport=3000 profile=private,domain,public
if errorlevel 1 goto fail

echo.
echo [OK] Firewall rules added.
echo.
echo Open on your phone / other PC in the same LAN:
for /f "tokens=2 delims=:" %%a in ('ipconfig ^| findstr /c:"IPv4 Address"') do (
  set "IP=%%a"
  call :trim "%%a"
)
goto done

:trim
set "CLEAN=%~1"
set "CLEAN=%CLEAN: =%"
echo   http://%CLEAN%:3000
exit /b 0

:fail
echo [ERROR] Failed to add firewall rules.
pause
exit /b 1

:done
echo.
echo If it still fails, check Wi-Fi AP isolation on the router.
pause
exit /b 0
