@echo off
setlocal EnableExtensions

rem ============================================================
rem  RSS-LLM-TTS stack auto-start script
rem  Starts: v2rayN proxy (10809), Go backend (3001, direct/no proxy),
rem          local image API passthrough (8189), Vite frontend (3000)
rem  Idempotent: skips any service whose port is already listening.
rem ============================================================

set "ROOT=C:\Users\china\WorkBuddy\Claw\rss-llm-tts"
set "BACKEND=%ROOT%\backend-go"
set "FRONTEND=%ROOT%\frontend"
set "WORKSPACE=C:\Users\china\WorkBuddy\2026-12-26-15-04-45"
set "PY=C:\Users\china\AppData\Local\Programs\Python\Python311\python.exe"
set "V2RAYN=C:\Users\china\Downloads\v2rayN-windows-64-desktop\v2rayN-windows-64\v2rayN.exe"
set "LOGDIR=%ROOT%\logs"
if not exist "%LOGDIR%" mkdir "%LOGDIR%"

echo [%date% %time%] === start_all.bat begin === >> "%LOGDIR%\startup.log"

rem 1) MySQL84 should be started automatically as a Windows service.
call :waitport 3306 60
if errorlevel 1 (
  echo [%date% %time%] MySQL 3306 not ready, trying net start MySQL84 >> "%LOGDIR%\startup.log"
  net start MySQL84 >> "%LOGDIR%\startup.log" 2>&1
  call :waitport 3306 60
  if errorlevel 1 echo [%date% %time%] WARNING: MySQL still not listening on 3306 >> "%LOGDIR%\startup.log"
)

rem 2) Proxy (v2rayN / xray on 10809) - required for overseas RSS feeds
call :portup 10809
if errorlevel 1 (
  echo [%date% %time%] Starting v2rayN proxy 10809 >> "%LOGDIR%\startup.log"
  if exist "%V2RAYN%" (
    start "v2rayN" /MIN "%V2RAYN%"
    call :waitport 10809 40
    if errorlevel 1 echo [%date% %time%] WARNING: proxy 10809 did not come up >> "%LOGDIR%\startup.log"
  ) else (
    echo [%date% %time%] WARNING: v2rayN.exe not found: %V2RAYN% >> "%LOGDIR%\startup.log"
  )
) else (
  echo [%date% %time%] Proxy 10809 already running >> "%LOGDIR%\startup.log"
)

rem 3) Go backend on 3001 - MUST start without HTTP_PROXY env vars
rem    so WeChat MP API uses the direct whitelisted IP.
call :portup 3001
if errorlevel 1 (
  echo [%date% %time%] Starting Go backend 3001 direct >> "%LOGDIR%\startup.log"
  pushd "%BACKEND%"
  set "HTTP_PROXY="
  set "HTTPS_PROXY="
  set "ALL_PROXY="
  set "http_proxy="
  set "https_proxy="
  set "all_proxy="
  start "rss-backend" /B cmd /c ""%BACKEND%\rss-llm-tts-server.exe" >> "%LOGDIR%\backend.log" 2>&1"
  popd
  call :waitport 3001 60
  if errorlevel 1 echo [%date% %time%] WARNING: backend 3001 did not come up >> "%LOGDIR%\startup.log"
) else (
  echo [%date% %time%] Backend 3001 already running >> "%LOGDIR%\startup.log"
)

rem 4) Local image API passthrough on 8189
call :portup 8189
if errorlevel 1 (
  echo [%date% %time%] Starting image API 8189 passthrough >> "%LOGDIR%\startup.log"
  start "image-api" /B cmd /c ""%PY%" "%WORKSPACE%\image_api_server.py" --port 8189 --api-key lan-proxy-1225 --backend passthrough --upstream http://192.168.1.49:8181/v1 >> "%LOGDIR%\image_api.log" 2>&1"
  call :waitport 8189 40
  if errorlevel 1 echo [%date% %time%] WARNING: image API 8189 did not come up >> "%LOGDIR%\startup.log"
) else (
  echo [%date% %time%] Image API 8189 already running >> "%LOGDIR%\startup.log"
)

rem 5) Vite frontend on 3000
call :portup 3000
if errorlevel 1 (
  echo [%date% %time%] Starting frontend 3000 >> "%LOGDIR%\startup.log"
  pushd "%FRONTEND%"
  start "rss-frontend" /B cmd /c "npm run dev >> "%LOGDIR%\frontend.log" 2>&1"
  popd
  call :waitport 3000 60
  if errorlevel 1 echo [%date% %time%] WARNING: frontend 3000 did not come up >> "%LOGDIR%\startup.log"
) else (
  echo [%date% %time%] Frontend 3000 already running >> "%LOGDIR%\startup.log"
)

echo [%date% %time%] === start_all.bat done === >> "%LOGDIR%\startup.log"
exit /b 0

:portup
netstat -ano | findstr /C:":%~1 " | findstr /I "LISTENING" >nul
exit /b %errorlevel%

:waitport
set /a "_tries=%~2"
:waitport_loop
call :portup %~1
if errorlevel 1 goto waitport_retry
rem Confirm the port stays up (avoid false positive from a dying process)
ping -n 2 127.0.0.1 >nul
call :portup %~1
if not errorlevel 1 exit /b 0
:waitport_retry
set /a "_tries-=1"
if %_tries% LEQ 0 exit /b 1
ping -n 2 127.0.0.1 >nul
goto waitport_loop
