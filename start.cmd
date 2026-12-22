@echo off
setlocal
cd /d "%~dp0"
set "GAME_ADDR=127.0.0.1:18081"
set "GAME_URL=http://127.0.0.1:18081"
set "WEB_ADDR=127.0.0.1:18080"
if not exist bin\game-server.exe goto build
if not exist bin\web-server.exe goto build
goto launch

:build
go build -o ./bin/ ./cmd/...
if errorlevel 1 (
  pause
  exit /b 1
)

:launch
start "Fleet - game" "bin\game-server.exe"
start "Fleet - web" "bin\web-server.exe"
echo http://127.0.0.1:18080/
