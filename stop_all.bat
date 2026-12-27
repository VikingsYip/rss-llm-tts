@echo off
setlocal EnableExtensions
rem Stop RSS-LLM-TTS stack (frontend 3000, backend 3001, image API 8189)
rem Does NOT stop MySQL84 or v2rayN proxy.

for %%P in (3000 3001 8189) do (
  for /f "tokens=5" %%I in ('netstat -ano ^| findstr /C:":%%P " ^| findstr /I "LISTENING"') do (
    echo Stopping PID %%I on port %%P
    taskkill /PID %%I /F >nul 2>&1
  )
)
echo Done.
