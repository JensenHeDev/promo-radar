# 开发与验证指南

[返回首页](../README.md) · [更新说明](../CHANGELOG.md)

## 目录

| 路径 | 职责 |
| --- | --- |
| `cmd/promo-radar/`、`assets.go` | 启动参数、HTTP 服务、网页资源嵌入 |
| `internal/crawler/`、`internal/filter/` | 采集来源、详情补全、合并、金额和时效解析、持卡条件判断 |
| `internal/storage/`、`internal/model/` | 本地持久化、兼容校验、备份、缓存和数据模型 |
| `internal/server/` | 路由、请求校验、只读限制、调度、并发控制和事件推送 |
| `internal/ics/`、`internal/notify/`、`internal/wealth/` | 日历、通知和可选资产同步 |
| `static/` | HTML、CSS、图标，以及统计、渲染、表单和交互脚本 |
| `relay/frontend/`、`qa/` | 独立 Node 测试、隔离预览和可执行文件集成测试 |

## 联调约定

- `GET /api/dashboard` 提供服务端当天、周期标识、只读状态和当前数据。客户端以服务端日期划分周期，按领取记录的记账日期汇总收益。
- `GET /api/events` 首帧为 `scan`，后续 `scan` 更新进度，`changed` 提示客户端重新获取数据。慢客户端可能收到合并后的事件。首次订阅和断线重连时都要重新读取仪表盘，补齐订阅建立前的变更。
- `PUT /api/items/{item_id}/read` 更新已读状态，`POST /api/recurring/{benefit_id}/toggle-claim` 切换当期打卡，`GET /api/recurring/export.ics` 导出日历。写入失败时以服务端结果为准。
- 仪表盘通过 `LoadDashboard()` 获取一致快照。线报切片复用只读缓存，修改前请用 `LoadItems()` 取得独立副本。卡包或打卡活动与线报联动写入时，第二个文件写入失败会尝试恢复第一个文件的原始内容。进程崩溃或断电时仍需检查主文件和备份。
- 原始来源和图片地址只接受 HTTP 或 HTTPS。渲染外部内容时保留转义，避免将用户配置写入浏览器持久存储。

## 提交前检查

执行 [README 的验证命令](../README.md#开发与验证)。Go 的集成用例使用临时目录和模拟来源。Node 测试直接加载网页脚本或启动新构建的 Windows 程序，使用动态回环端口。

修改并发或存储行为时，可追加以下检查。竞态检测需要本机支持 cgo 并已安装兼容的 C 编译器。

```powershell
go test -count=1 -shuffle=on ./...
go test -count=5 '-cpu=1,4' -run '^TestRelay' ./internal/server
go test -race ./internal/...
```

界面改动请用模拟预览检查桌面与手机横竖屏，覆盖键盘焦点、长标题、筛选、弹窗、打卡、记账、核销与刷新持久化。可用两个标签页观察跨页更新，确认编辑中的表单不会丢失。不要连接真实账户或发送通知。

提交时仅选择源码、测试和说明文档。请勿上传本机的业务文件、配置、导入内容、日志、备份或编译产物。
