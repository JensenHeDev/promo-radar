# Promo Radar · 优惠雷达

[English](README.md) · **简体中文** · [开发指南](docs/development.zh-CN.md)

![优惠雷达筛选银行优惠并记录实际收益](docs/assets/pr-hero-banner-zh.jpg)

按银行、地区和卡种筛选中文优惠线报，跟踪能反复领取的活动，按实际到账金额核算收益。Go 服务内嵌双语网页，电脑和手机可共用一份本地账本。

在 **管理 → 界面语言** 中切换简体中文与 English。内置来源和资格规则主要面向中国大陆，线报原文保留来源语言，金额均为人民币。运行无需注册账号、安装 Node.js、Python 或独立数据库。

## 从当前源码启动

准备 Git 和 Go 1.27.5 或与 [go.mod](go.mod) 兼容的更新版本。在有写入权限的目录打开 Windows PowerShell。

```powershell
git clone https://github.com/JensenHeDev/promo-radar.git
cd promo-radar
go build -trimpath -ldflags="-s -w" -o promo-radar.exe ./cmd/promo-radar
.\promo-radar.exe --addr 127.0.0.1:18765 --dir ./local --open
```

浏览器未打开时可手动访问[本机首页](http://127.0.0.1:18765)。此命令将记录放在 `local/data/`，导入目录为 `local/inbox/`。升级时继续使用原来的 `--dir`。Unix 命令与隔离测试构建请看[开发指南](docs/development.zh-CN.md)。

### Windows x64 正式版

[下载 EXE](https://github.com/JensenHeDev/promo-radar/releases/latest/download/promo-radar.exe) · [SHA256SUMS.txt](https://github.com/JensenHeDev/promo-radar/releases/latest/download/SHA256SUMS.txt) · [版本说明](https://github.com/JensenHeDev/promo-radar/releases/latest)

把 EXE 放在可写目录。运行 `Get-FileHash .\promo-radar.exe -Algorithm SHA256`，与**同一版本**的校验文件核对后，再用上面最后一行命令启动。v1.0.0 发布时尚无本次双语界面。需要[未发布功能](CHANGELOG.zh-CN.md)时请从源码构建。

## 不联网扫描也能体验

1. 在 **管理 → 卡包与规则** 添加示例卡。银行填 `招商银行`，开户地区填 `上海`，账户类型选 **信用卡**，保存设置。请勿填写卡号、验证码或网银密码。
2. 点击 **导入 → 其他手动导入**，粘贴 `上海招行信用卡满100元减20元，明天截止` 并导入。预估优惠是 **20 元**，100 元为消费门槛。没有对应卡时请查看 **未持卡**。
3. 打开 **详情** 核对适用条件和原文。对于重复领取的项目，可选 **加入周期打卡**。打卡只跟踪进度，实际到账另行记账。
4. 点击 **记一笔**。面值 20 元、成本 1 元的券待核销时计入 20 元待核销面值。以 18 元核销后，**净收益增加 17 元**。如果作废则扣除 1 元成本。

## 隐私与网络访问

**程序默认监听所有网络接口的 `:18765`，没有用户登录认证。** 推荐使用上面的回环地址。双击 EXE 和附带的 Windows 快捷启动脚本均使用默认监听方式。可信局域网内可用 `--lan-readonly` 限制非回环客户端写入，但仍可查看账本、导出日历。请勿公开到互联网、映射公网端口或通过本机反向代理对外提供服务。

全新安装默认关闭自动扫描与外部集成。加载远程图片和扫描会访问相应站点。可选的 AI 精筛、通知与账本同步会向所配置的服务发送数据。仅处理有权使用的内容，妥善保管工作目录、备份和导出的日历。

## 文档导航

| 目标 | 对应文档 |
| --- | --- |
| 使用筛选、调度、提醒与台账 | [使用指南](docs/user-guide.zh-CN.md) |
| 理解服务、前端状态和实时更新 | [系统架构](docs/architecture.zh-CN.md) |
| 扩展来源、排查过滤原因 | [采集与筛选](docs/data-pipeline.zh-CN.md) |
| 迁移、升级和恢复账本 | [存储与恢复](docs/storage.zh-CN.md) |
| 开发客户端 | [HTTP API 与事件](docs/api.zh-CN.md) |
| 运行测试、构建单文件程序 | [开发指南](docs/development.zh-CN.md) |
| 贡献功能或翻译 | [贡献指南](CONTRIBUTING.zh-CN.md) · [更新说明](CHANGELOG.zh-CN.md) |

项目视觉资源集中在 [`docs/assets/`](docs/assets/)，包含本页的[中文主视觉横幅](docs/assets/pr-hero-banner-zh.jpg)、[中文 Social Preview](docs/assets/pr-social-preview-zh.png)以及对应的[英文资源](README.md)。

本项目使用 [MIT 许可证](LICENSE)。
