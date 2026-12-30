@echo off
chcp 65001 >nul
set "APP_DIR=%~dp0"
if "%APP_DIR:~-1%"=="\" set "APP_DIR=%APP_DIR:~0,-1%"
set "VBS_PATH=%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\PromoRadarBackground.vbs"

> "%VBS_PATH%" echo Set shell = CreateObject("WScript.Shell")
>> "%VBS_PATH%" echo shell.CurrentDirectory = "%APP_DIR%"
>> "%VBS_PATH%" echo shell.Run """%APP_DIR%\promo-radar.exe""", 0, False

if exist "%VBS_PATH%" (
  start "" "%APP_DIR%\promo-radar.exe"
  echo.
  echo [成功] 已设置开机静默自启（免管理员权限）：%VBS_PATH%
  echo [成功] 已同步拉起后台网页服务 http://127.0.0.1:18765 与内建定时推送（单进程无黑框、零Token消耗）。
) else (
  echo.
  echo [失败] 写入开机启动目录失败：%VBS_PATH%
)
pause
