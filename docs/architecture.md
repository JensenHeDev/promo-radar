# System architecture

**English** · [简体中文](architecture.zh-CN.md) · [Project home](../README.md) · [Development](development.md)

A single process serves the UI, owns the scheduler and coordinates access to a local ledger. All browsers share one wallet. Theme, interface language and transient view state belong to the browser.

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

## Startup and lifecycle

[main.go](../cmd/promo-radar/main.go) parses flags, resolves a data root, creates the store and passes the filesystem from [assets.go](../assets.go) to the server. `--stop` sends a loopback shutdown request before opening a store. `--once` runs the scan gate and exits without serving pages. With `--open`, a responding dashboard on the local port can be reused. Choose a unique port when checking a different build or data root.

In normal operation the process starts the listener, scheduler and optional browser. HTTP has a 5 s header timeout, 15 s read timeout and 90 s idle timeout. Shutdown signals and local shutdown allow up to 5 s for HTTP shutdown. The event stream sets per-write deadlines. The gzip layer skips SSE and common binary assets.

## Request and event paths

[server.go](../internal/server/server.go) registers routes. [events.go](../internal/server/events.go) checks LAN write access using the direct peer, bounds JSON writes at 2 MiB and coordinates mutations. Cross-origin protection and response headers are additional safeguards. There is no authentication or isolation between readers.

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

The diagram shows one possible ordering. Initial fetch and subscription can overlap. A subscriber is registered before the first scan snapshot. Two one-slot channels coalesce scan and data changes independently. `changed` asks for a fresh snapshot, including at server-local midnight. A keepalive comment goes out every 20 s. There is no event replay log. Initial connection and reconnection both schedule a fetch.

The browser coalesces refreshes and defers them while a sheet, image viewer, search field or write is active. A version check prevents older requests from undoing local actions, and a separate scan version protects newer progress. Read and claim toggles reconcile with the server response or undo the optimistic update on failure. Use the [API reference](api.md) for wire formats.

## Concurrency boundaries

| Owner | Scope |
| --- | --- |
| `scanMu` / `enrichMu` | Serialize scan runs and enrichment runs separately. Conflicting manual requests can return 409. |
| `writeMu` | Protect the profile, deal and recurring read-modify-write paths. Network collection and image enrichment acquire it at commit. |
| `claimMu` | Serialize ledger mutations including their sync decisions. |
| `Store.mu` | Protect file operations, cache and the multi-file dashboard snapshot inside this process. |
| `infoMu` / event hub | Publish progress and track subscribers independently from persisted rows. |

These locks do not coordinate separate processes. Run one writer per root. See [storage](storage.md) for partial failure behavior and [collection](data-pipeline.md) for merge semantics.

## Browser modules and translations

[The HTML shell](../static/index.html) loads classic deferred scripts in order. The two catalogs define `ZH` and `EN`. [i18n.js](../static/i18n.js) resolves the preference and formats templates. [radar.js](../static/radar.js) builds indexes, filters, dates and cent totals. [views.js](../static/views.js) escapes interpolated text. [forms.js](../static/forms.js) converts controls into API payloads. [app.js](../static/app.js) dispatches actions, owns dialog focus, requests and live updates. Hash routes are `#feed`, `#ledger` and `#claims`. Lists initially show 30 entries at a time.

Changing the interface refreshes labels, deadlines, navigation and page content. The open settings fields stay mounted so edits survive. The selector sits outside the disabled wallet fieldset. The browser preference `promo_radar_locale` does not trigger a profile PUT. `notify.language` is separate and saved with the shared settings. Calendar language travels on the download URL. System explanations use recognized templates. Source text and unknown legacy messages remain intact.
