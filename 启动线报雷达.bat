@echo off
chcp 65001 >nul
cd /d "%~dp0"
echo 正在启动 线报雷达 ^& 月度立减金台账 (本机: http://127.0.0.1:18765 ，同局域网设备也可通过电脑局域网IP:18765访问) ...
start "" "%~dp0promo-radar.exe" --open
