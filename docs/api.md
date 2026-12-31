# HTTP API and events

**English** · [简体中文](api.zh-CN.md) · [Project home](../README.md) · [Development](development.md)

The [route table](../internal/server/server.go), [request checks](../internal/server/events.go) and [JSON types](../internal/model/types.go) define the local API. Use `http://127.0.0.1:18765` with loopback binding. There is no account authentication. Keep this endpoint private. URL-encode each ID. Use JSON for request bodies and expect JSON responses except SSE and calendar downloads.

| HTTP method and path | Input and result |
| --- | --- |
| `GET /api/dashboard` | Snapshot with today, periods, read_only, profile, items, recurring, claims, claims_summary, unheld_bank_stats, stats and scan_info. |
| `GET /api/events` | Server-sent events. See below. |
| `PUT /api/items/{item_id}/read` | Require a boolean read. Returns id and confirmed read. |
| `POST /api/scan/{source}` | Use all, kanong or qinfeng. Returns counts and errors. A partial scan can succeed. |
| `POST /api/schedule` | Send interval_minutes from 0 to 1440. Returns scan_info and scan_interval_minutes. |
| `POST /api/items/enrich-missing` | Optional ?limit=25 (1–60). Returns checked, enriched and new_images counts. |
| `POST /api/items/{item_id}/enrich` | Returns item, images_count, new_images and boolean enriched. |
| `POST /api/ingest` | Send text, optional source, source_label, author and split_messages. Returns items, counts and warnings. |
| `POST /api/ingest/inbox` | Process inbox files. Check files_scanned and added_count. |
| `POST /api/items/recompute` | Reapply local rules. Returns total, matched, maybe and filtered. |
| `POST /api/items/{item_id}/promote` | Optional cycle, reminder fields, estimated_value, refresh_day, notes and claim_path. Returns benefit. |
| `DELETE /api/items/{item_id}` | Delete one deal. Returns ok. |
| `GET /api/profile` | Read the masked shared profile. |
| `PUT /api/profile` | Merge supplied settings and re-evaluate. Returns profile and recompute. |
| `GET /api/recurring` | Array of recurring benefits. |
| `POST /api/recurring` | Send a benefit. Returns the created object directly. |
| `PUT /api/recurring/{benefit_id}` | Send edited benefit fields as a full object. Returns the updated benefit. |
| `DELETE /api/recurring/{benefit_id}` | Remove reward and linked promotion flag. Returns ok. |
| `POST /api/recurring/{benefit_id}/toggle-claim` | Toggle this period. Returns benefit, period and claimed. Do not retry blindly. |
| `GET /api/recurring/export.ics` | Calendar attachment. Append ?lang=en for English labels. Defaults to Chinese. |
| `POST /api/notify/test` | Sends a real test using saved notification settings. Check ok. |
| `GET /api/claims` | Optional ?month=YYYY-MM or ?month=all. Defaults to current month. Returns claims and summary. |
| `POST /api/claims` | Create an entry. Returns claim and summary. |
| `PUT /api/claims/{claim_id}` | Replace an entry by ID. Returns claim and summary. |
| `POST /api/claims/{claim_id}/settle` | Optional actual_income_yuan. Otherwise positive existing proceeds or face value. Returns claim and summary. |
| `DELETE /api/claims/{claim_id}` | Delete and optionally sync removal. Returns ok and summary. |
| `POST /api/claims/sync-all` | Retry unsynced entries. Check ok, synced, failed and errors. |
| `POST /api/wealth-sync/test` | Test the configured remote connection. Returns ok and message. |

## Example client flow

With an isolated empty root and integrations disabled, POST this object to `/api/ingest`.

```json
{"source":"manual","source_label":"Example","text":"上海招行信用卡满100元减20元，明天截止","split_messages":false}
```

Check `added_count` before reading `items[0].id`. A duplicate can add zero rows. PUT `{"read":true}` to that item's read route. For a weekly reward, POST `{"cycle":"weekly","reminder_weekday":"MO","refresh_day":"每周一"}` to its promote route. Use the returned `benefit.id` for later calls.

POST the following to `/api/claims`. Then POST `{"actual_income_yuan":18}` to the returned claim's settle route. The resulting `claim.status` is `sold`. In an empty ledger that adds 17 CNY to current monthly net earnings.

```json
{"title":"Example voucher","status":"pending","face_value_yuan":20,"cost_yuan":1}
```

## Contracts and errors

- Money fields are numeric CNY between 0 and 1,000,000,000. Claims use `sold`, `pending` or `expired` and a real `YYYY-MM-DD` date. Omitted create dates default to today. Benefits use `daily`, `weekly` or `monthly`, weekday codes MO through SU and reminder days 1–31.
- Profile updates preserve omitted cards. An empty array clears them. Blank secret fields can retain existing values. Changing a service, sync account or active channel can require new credentials. Use `notify.language` of `en` or `zh-CN` for shared alerts. The browser language is never required in a profile request.
- API writes have a 2 MiB body limit. Typical failures carry `{"code":"bad_request","detail":"无效的 JSON 请求"}`. Branch on HTTP status and stable response fields. Several errors share one code. Expect 400 for invalid input, 403 for forbidden writes, 404 for missing resources, 405 for unsupported methods, 409 for conflicts, 413 for excess size and sanitized 5xx failures. HTTP 200 alone does not confirm delivery or sync.
- `GET /api/events` starts with `event: scan` and a scan snapshot. Later `scan` events replace progress. `changed` with `{"kind":"dashboard"}` or `{"kind":"day"}` invalidates cached data. Fetch the dashboard on connection and reconnection. Intermediate events can coalesce.
- `POST /internal/shutdown` is a loopback-only control route used by `--stop`. It is outside the public API table.
