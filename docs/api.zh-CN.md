# HTTP API 与事件

[English](api.md) · **简体中文** · [项目首页](../README.zh-CN.md) · [开发指南](development.zh-CN.md)

本地接口由[路由注册表](../internal/server/server.go)、[请求检查](../internal/server/events.go)及 [JSON 类型](../internal/model/types.go)定义。推荐监听回环地址 `http://127.0.0.1:18765`。服务没有账号认证，切勿对公网暴露。各 ID 单独进行 URL 编码。请求正文用 JSON，除 SSE 与日历下载外通常返回 JSON。

| HTTP 方法与路径 | 输入及结果 |
| --- | --- |
| `GET /api/dashboard` | 仪表盘快照，含 today、periods、read_only、profile、items、recurring、claims、claims_summary、unheld_bank_stats、stats 和 scan_info。 |
| `GET /api/events` | 实时事件流，见下文。 |
| `PUT /api/items/{item_id}/read` | read 必须为布尔值，返回 id 与确认后的 read。 |
| `POST /api/scan/{source}` | 来源填 all、kanong 或 qinfeng，返回计数与 errors，部分失败仍可成功。 |
| `POST /api/schedule` | 提交 0–1440 的 interval_minutes，返回 scan_info 与 scan_interval_minutes。 |
| `POST /api/items/enrich-missing` | 可选 ?limit=25（1–60），返回 checked、enriched、new_images 计数。 |
| `POST /api/items/{item_id}/enrich` | 返回 item、images_count、new_images 和布尔值 enriched。 |
| `POST /api/ingest` | 提交 text，可选 source、source_label、author 和 split_messages，返回 items、计数和 warnings。 |
| `POST /api/ingest/inbox` | 处理收件箱文件，查看 files_scanned 和 added_count。 |
| `POST /api/items/recompute` | 重新执行本地规则，返回 total、matched、maybe、filtered。 |
| `POST /api/items/{item_id}/promote` | 可选 cycle、提醒字段、estimated_value、refresh_day、notes 和 claim_path，返回 benefit。 |
| `DELETE /api/items/{item_id}` | 删除一条线报，返回 ok。 |
| `GET /api/profile` | 读取已掩码的共享配置。 |
| `PUT /api/profile` | 合并提交的设置并重算，返回 profile 和 recompute。 |
| `GET /api/recurring` | 返回周期活动数组。 |
| `POST /api/recurring` | 提交活动，直接返回新对象。 |
| `PUT /api/recurring/{benefit_id}` | 提交完整活动对象，直接返回更新后的对象。 |
| `DELETE /api/recurring/{benefit_id}` | 删除活动并清除对应来源标记，返回 ok。 |
| `POST /api/recurring/{benefit_id}/toggle-claim` | 切换本期状态，返回 benefit、period 和 claimed。避免盲目重试。 |
| `GET /api/recurring/export.ics` | 日历附件。加 ?lang=en 使用英文标签，默认中文。 |
| `POST /api/notify/test` | 用已保存的推送设置实际发送测试，检查 ok。 |
| `GET /api/claims` | 可选 ?month=YYYY-MM 或 ?month=all，默认本月，返回 claims 和 summary。 |
| `POST /api/claims` | 新建记录，返回 claim 与 summary。 |
| `PUT /api/claims/{claim_id}` | 按 ID 更新完整记录，返回 claim 与 summary。 |
| `POST /api/claims/{claim_id}/settle` | 可选 actual_income_yuan，默认使用已有正实收或面值。返回 claim 和 summary。 |
| `DELETE /api/claims/{claim_id}` | 删除并按需同步，返回 ok 与 summary。 |
| `POST /api/claims/sync-all` | 重试未同步记录，检查 ok、synced、failed 及 errors。 |
| `POST /api/wealth-sync/test` | 测试远端连接，返回 ok 和 message。 |

## 客户端示例

使用隔离空目录并关闭外部集成，将下面的对象 POST 到 `/api/ingest`。

```json
{"source":"manual","source_label":"Example","text":"上海招行信用卡满100元减20元，明天截止","split_messages":false}
```

读取 `items[0].id` 前先检查 `added_count`。重复导入可能没有新增。向该条目的 read 路由 PUT `{"read":true}`。如需每周活动，向 promote 路由 POST `{"cycle":"weekly","reminder_weekday":"MO","refresh_day":"每周一"}`。后续使用返回的 `benefit.id`。

向 `/api/claims` POST 以下内容。再向返回记录的 settle 路由 POST `{"actual_income_yuan":18}`。此时 `claim.status` 为 `sold`。空账本当月净收益增加 17 元。

```json
{"title":"Example voucher","status":"pending","face_value_yuan":20,"cost_yuan":1}
```

## 约束与失败处理

- 金额为 0 到 1,000,000,000 之间的人民币数值。领取状态为 `sold`、`pending`、`expired`，日期使用有效的 `YYYY-MM-DD`。创建时省略日期默认为当天。活动周期为 `daily`、`weekly`、`monthly`，星期代码 MO 至 SU，提醒日 1–31。
- 更新配置时省略 cards 会保留原卡包，空数组会清空。敏感字段留空可沿用原值。更换服务、同步账号或启用的推送通道时可能要求重新提供凭据。共享通知用 `notify.language` 的 `en` 或 `zh-CN`。浏览器界面语言无需提交。
- API 写入正文上限为 2 MiB。典型错误为 `{"code":"bad_request","detail":"无效的 JSON 请求"}`。客户端依据 HTTP 状态与稳定字段分支，同一 code 可能对应多种具体错误。400 表示输入错误，403 禁止写入，404 资源缺失，405 方法不支持，409 冲突，413 超限，5xx 返回脱敏提示。HTTP 200 仍需核对送达或同步结果。
- `GET /api/events` 首帧为 `event: scan` 和扫描快照。后续 `scan` 更新进度。收到含 `{"kind":"dashboard"}` 或 `{"kind":"day"}` 的 `changed` 时刷新数据。首次连接与重连均需补读仪表盘，中间事件可能合并。
- `POST /internal/shutdown` 是 `--stop` 使用的仅限回环地址的控制路由，独立于上述 API。
