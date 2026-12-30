@echo off
chcp 65001 >nul
cd /d "%~dp0"
echo 正在后台静默启动 线报雷达 网页服务与内建定时推送...
start "" "%~dp0promo-radar.exe"
timeout /t 2 /nobreak >nul
powershell -NoProfile -Command "try { $r = Invoke-RestMethod -Uri 'http://127.0.0.1:18765/api/dashboard' -TimeoutSec 3; Write-Host ('[成功] 网页服务已就绪: http://127.0.0.1:18765 (条目数: ' + $r.stats.total_items + ')') } catch { Write-Host '[提示] 后台进程已拉起，请稍等2秒刷新 http://127.0.0.1:18765' }"
echo [提示] 局域网手机可通过电脑局域网 IP:18765 访问，每5分钟自动扫描并推送（单进程无黑框）。
pause
