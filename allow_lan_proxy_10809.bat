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

echo === Allow LAN access to local HTTP proxy 10809 ===
echo.

netsh advfirewall firewall delete rule name="RSS-LLM-TTS Proxy 10809 (LAN)" >nul 2>&1
netsh advfirewall firewall add rule name="RSS-LLM-TTS Proxy 10809 (LAN)" dir=in action=allow protocol=TCP localport=10809 profile=private,domain,public remoteip=localsubnet
if errorlevel 1 goto fail

echo.
echo [OK] Firewall rule added: TCP 10809 (LocalSubnet, Private/Domain/Public).
echo.
echo Configure on phone / other PC in the same LAN:
echo   HTTP proxy host: 192.168.1.47
echo   HTTP proxy port: 10809
echo.
echo Test from another device:
echo   curl -x http://192.168.1.47:10809 https://api.ipify.org
goto done

:fail
echo [ERROR] Failed to add firewall rule.
pause
exit /b 1

:done
echo.
echo Warning: anyone on the same LAN can use this proxy after it is opened.
pause
exit /b 0
