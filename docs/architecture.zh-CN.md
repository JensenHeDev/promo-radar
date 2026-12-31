# 系统架构

[English](architecture.md) · **简体中文** · [项目首页](../README.zh-CN.md) · [开发指南](development.zh-CN.md)

单个进程提供网页、运行调度器，并协调对本地账本的访问。各浏览器共用一个卡包。主题、界面语言及当前视图状态由浏览器管理。

```mermaid
flowchart LR
  CLI[cmd/promo-radar] --> HTTP[internal/server]
  FS[assets.go] --> HTTP
  Browser[Web UI] -->|HTTP JSON| HTTP
  HTTP -->|SSE| Browser
  HTTP --> C[internal/crawler]
  C --> F[internal/filter]
  HTTP --> F
  HTTP --> S[internal/storage]
  S --> Disk[(Local JSON)]
  HTTP --> I[ICS / notify / wealth]
```

## 启动与生命周期

[main.go](../cmd/promo-radar/main.go) 解析参数、确定根目录、创建存储对象，将 [assets.go](../assets.go) 提供的文件系统交给服务。`--stop` 在打开存储前发起回环关闭请求。`--once` 执行一次调度判断并退出，不提供网页。使用 `--open` 时可能复用本机同端口已有的仪表盘。验证不同构建或数据目录时请选独立端口。

常驻模式启动监听、调度器和可选的浏览器。HTTP 请求头超时 5 秒，读取超时 15 秒，空闲超时 90 秒。终止信号和本机关闭请求均给 HTTP 服务最多 5 秒退出。事件流单独设置写入时限。gzip 层跳过 SSE 和常见二进制资源。

## 请求与事件

[server.go](../internal/server/server.go) 注册路由。[events.go](../internal/server/events.go) 根据直连地址限制局域网写入，校验 JSON，将 API 写请求限制在 2 MiB 内，并协调并发修改。跨源保护与响应头提供额外防护。服务没有用户认证，读取者之间不隔离。

```mermaid
sequenceDiagram
  participant UI
  participant API
  participant Store
  UI->>API: GET /api/dashboard
  API->>Store: LoadDashboard()
  Store-->>UI: Snapshot via API
  UI->>API: GET /api/events
  API-->>UI: scan
  UI->>API: GET /api/dashboard
  UI->>API: PUT /api/items/{item_id}/read
  API->>Store: LoadItems + SaveItems
  API-->>UI: changed
  UI->>API: GET /api/dashboard
```

图中为一种可能顺序。首次请求和事件订阅可以重叠。服务先注册订阅者，再发送扫描快照。两个容量为 1 的通道分别合并进度和数据变化。`changed` 提示重新获取快照，服务器本地跨日时也会触发。每 20 秒发送保活注释。服务不保存事件回放日志，首次连接和重连都应补读仪表盘。

浏览器合并刷新请求，弹窗、图片预览、搜索编辑或写操作进行时延后刷新。版本号防止旧请求覆盖本地操作，扫描版本号独立保护最新进度。已读和打卡先更新界面，再按服务端确认结果校正，失败则回滚。报文格式见 [API 文档](api.zh-CN.md)。

## 并发边界

| 持有者 | 作用范围 |
| --- | --- |
| `scanMu` / `enrichMu` | 分别串行化扫描和补抓，同类手动任务冲突可返回 409。 |
| `writeMu` | 保护配置、线报和周期活动的读改写。网络扫描、补图在提交阶段获取。 |
| `claimMu` | 串行化领取记录修改及相关同步决策。 |
| `Store.mu` | 在当前进程内保护文件操作、缓存和仪表盘的多文件快照。 |
| `infoMu` / 事件中心 | 独立发布进度和管理订阅者。 |

上述锁不协调多个进程。同一根目录只运行一个写入实例。部分失败行为见[存储](storage.zh-CN.md)，合并规则见[采集](data-pipeline.zh-CN.md)。

## 浏览器模块和翻译

[HTML 入口](../static/index.html) 顺序加载延迟执行的经典脚本。两套词典定义 `ZH` 与 `EN`。[i18n.js](../static/i18n.js) 解析语言偏好并格式化模板。[radar.js](../static/radar.js) 构建索引、执行筛选、日期和分位金额计算。[views.js](../static/views.js) 负责插值转义。[forms.js](../static/forms.js) 将控件值转换为请求。[app.js](../static/app.js) 分发动作，管理弹窗焦点、请求与实时更新。三个路由为 `#feed`、`#ledger`、`#claims`，列表初始每批展示 30 条。

切换语言刷新标签、截止时间、导航和页面内容。设置输入控件保留在原处，避免丢失草稿。语言选择器位于只读模式禁用的卡包区域之外。浏览器偏好 `promo_radar_locale` 不会触发配置 PUT。`notify.language` 随共享设置单独保存。日历语言通过下载地址传递。系统说明按已识别的模板翻译，原帖和未知历史说明保留。
