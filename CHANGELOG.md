# 更新说明

## 性能优化 · 2026-12-31

- **HTTP Gzip 压缩**：在 `internal/server/server.go` 中为 `/api/dashboard` 等 JSON 接口与静态文本资源增加基于 `sync.Pool` 的 `gzip` 中间件（跳过 `/api/events` SSE 与二进制图片）。3,000 条模拟线报下，`/api/dashboard` 传输体积由 `2,568,162 B` 降至 `85,327 B`（↓ 96.7%），单次请求耗时由 `9.49 ms` 降至 `6.98 ms`，单次分配由 `16.82 MiB / 16,916 allocs` 降至 `3.06 MiB / 1,409 allocs`。
- **只读缓存热路径**：在 `internal/storage/storage.go` 中为 `EnsureDirs` 增加短路标记，新增 `LoadItemsReadOnly()` 供仪表盘只读读取复用缓存切片，并在 `SaveItems` 后同步更新缓存。
- **零分配规则匹配**：在 `internal/filter/filter.go` 中将 `hasASCIIWord` 与 `hasASCIIAlphaBoundary` 改为字节级大小写无关匹配，消除高频 `strings.ToLower` 分配（3,000 条规则重算内存分配 ↓ 19.3%）。
- **构建体积精简**：使用 `-trimpath -ldflags="-s -w"` 编译，`promo-radar.exe` 体积由 `12,838,912 B`（12.24 MiB）降至 `9,083,392 B`（8.66 MiB，↓ 29.3%）。
- **基准测试**：新增 `internal/server/perf_bench_test.go`（合成孤立数据），`go test ./...` 全包通过。

## [v1.0.0](https://github.com/JensenHeDev/promo-radar/releases/tag/v1.0.0) · 首次开源发布

提供 Windows x64 单文件程序 `promo-radar.exe` 和校验文件 `SHA256SUMS.txt`。本次公开 Go 主程序、嵌入式网页、配套测试与文档。编译和运行步骤见 [README](README.md)。

### 首次使用与升级

- 新建数据目录时，卡包、常住地区和周期活动为空，初始扫描间隔为 0。配置卡包后可按需启用自动扫描。
- 保留历史 JSON 顶层结构、记录 ID、打卡周期和扩展字段。保存前检查记录，保留上一份有效版本。遇到损坏或无法区分的记录时停止覆盖。
- 默认监听全部网络接口。只在本机使用时请指定 `--addr 127.0.0.1:18765`。可用 `--lan-readonly` 限制非回环客户端的写操作。

### 产品与技术变更

- 重做线报、详情、周期打卡和收益台账，加入移动筛选抽屉、主题切换、键盘导航、图片预览、已读标记和分批加载。
- 调整金额舍入、无效日期、跨时区到期、历史月份和已核销收益的处理。全部月份单列待核销笔数。
- 按单张卡判断地区和卡种，区分消费门槛与优惠额。不同来源独立执行，设置请求预算、重试和补图并发上限。
- 在提交扫描结果时合并最新人工操作。SSE 先发送扫描快照，再发送待处理的变更通知。来源错误仅公开类别与必要状态。
- 提供虚构数据预览、前端统计和交互回归测试。集成测试核对可执行文件中的网页与源文件一致。
