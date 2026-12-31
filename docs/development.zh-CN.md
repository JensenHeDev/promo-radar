# 开发与验证指南

[English](development.md) · **简体中文** · [项目首页](../README.zh-CN.md)

## 复现构建

从干净克隆的根目录开始。准备 Git、Go 1.27.5 或兼容的更新工具链，以及运行测试和预览脚本所需的 Node.js 22。Go 根据[模块配置](../go.mod)和 [go.sum](../go.sum) 解析依赖。无需安装 npm 包。首次构建可能需要下载依赖。运行应用只需生成的程序和可写的数据根目录。

```powershell
go version
node --version
go test -count=1 ./...
go vet ./...
go test -count=1 -shuffle=on ./...
node relay/frontend/verify.mjs
node --test relay/frontend/metrics.test.mjs relay/frontend/interaction.test.mjs qa/i18n.test.mjs qa/docs.test.mjs
```

Go 测试覆盖模拟来源、规则约束、日历日期、持久化、并发与集成客户端。`relay/frontend` 的两个测试脚本在 VM 中执行浏览器逻辑。`qa/i18n.test.mjs` 检查翻译和业务不变量。`qa/docs.test.mjs` 检查双语配对、本地链接和实际注册的 API 路由。布局和原生焦点行为需要浏览器验证。

### Windows PowerShell

```powershell
$env:PROMO_RADAR_BIN = Join-Path (Get-Location) 'build/i18n-qa/promo-radar.exe'
go build -trimpath -ldflags="-s -w" -o $env:PROMO_RADAR_BIN ./cmd/promo-radar
node --test qa/embedded.test.mjs
node qa/preview.mjs
```

`PROMO_RADAR_BIN` 使用绝对路径，使测试脚本运行新构建的程序。未设置时默认使用仓库根目录的 `promo-radar.exe`。打开预览输出的地址，按 Ctrl+C 停止。执行 `node qa/preview.mjs --empty` 可检查空列表。每个实例使用临时模拟数据、随机回环端口并关闭集成，最长运行 30 分钟。请勿手动扫描或测试外部服务。嵌入测试自行启动预览，逐字节比较服务资源和源码，再检查 SSE、导入、打卡、核销和日历导出。

### Unix shell

```sh
export PROMO_RADAR_BIN="$PWD/build/promo-radar"
go build -trimpath -ldflags="-s -w" -o "$PROMO_RADAR_BIN" ./cmd/promo-radar
node --test qa/embedded.test.mjs
"$PROMO_RADAR_BIN" --addr 127.0.0.1:18765 --dir "$PWD/local"
```

手动访问[仪表盘](http://127.0.0.1:18765)。快捷脚本和桌面提醒依赖 Windows。非 Windows 平台使用 `xdg-open` 尝试打开浏览器，自动打开能力取决于系统。交叉编译只能确认可构建，运行效果需要在目标平台验证。

### 单文件里包含什么

[assets.go](../assets.go) 在编译时嵌入 `static/*`。修改 HTML、样式、翻译或 JavaScript 后需重新构建。交付时无需附带静态目录。`-trimpath` 移除构建路径，`-s -w` 省略符号与调试信息。调试时可去掉链接器选项。不要提交生成的程序或私人数据根目录。

## 命令行参数

| 参数 | 行为 |
| --- | --- |
| `--addr` | 默认 `:18765` 监听全部网络接口，推荐 `127.0.0.1:18765`。 |
| `--dir` | 包含 data 和 inbox 的根目录，见[解析规则](storage.zh-CN.md)。 |
| `--open` | 打开或复用本机仪表盘。并行测试隔离构建时使用其他端口。 |
| `--lan-readonly` | 阻止非回环客户端写入，仍可读取。 |
| `--once` | 执行一次调度判断后退出。跳过执行也可能返回成功。 |
| `--force` | 绕过单次运行的间隔和夜间判断，可能访问真实来源。 |
| `--stop` | 请求所选端口的本机回环服务退出。 |

内置调度器按设定间隔等待，启用时夜间使用 30 分钟，收到调度变更后重新计算。单次运行的夜间判断则允许每半小时的前五分钟执行。间隔为零时两者均暂停，强制执行除外。手动扫描仍可用。

## 可选诊断

```sh
go test -count=5 -cpu=1,4 -run '^TestRelay' ./internal/server
go test -race ./internal/...
go test -run '^$' -bench . -benchmem ./internal/server
```

竞态检测依赖 cgo 和兼容的 C 编译器。基准数据取决于硬件与工具链。交互验证请覆盖键盘焦点、双色主题、两种语言、手机横竖屏、只读客户端、未保存时切换语言和双标签实时更新。在一个页面确认打卡，另一个页面关闭草稿后检查更新，刷新核对持久化结果。

另见[系统架构](architecture.zh-CN.md)、[API](api.zh-CN.md)与[贡献指南](../CONTRIBUTING.zh-CN.md)。
