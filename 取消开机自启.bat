@echo off
set "VBS_NEW=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\PromoRadarBackground.vbs"
set "VBS_OLD=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\PromoRadarDaemon.vbs"
set "FOUND=0"

if exist "%VBS_NEW%" (
  del /f /q "%VBS_NEW%"
  echo [已移除] 开机自启脚本：%VBS_NEW%
  set "FOUND=1"
)
if exist "%VBS_OLD%" (
  del /f /q "%VBS_OLD%"
  echo [已移除] 旧版开机自启脚本：%VBS_OLD%
  set "FOUND=1"
)
schtasks /delete /tn "PromoRadarAutoStart" /f >nul 2>nul
if %errorlevel%==0 (
  echo [已移除] 旧版计划任务：PromoRadarAutoStart
  set "FOUND=1"
)
if "%FOUND%"=="0" (
  echo [提示] 未发现已注册的开机自启项。
)
pause
