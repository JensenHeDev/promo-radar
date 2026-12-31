# Development and verification

**English** · [简体中文](development.zh-CN.md) · [Project home](../README.md)

## Reproduce a build

Start at the root of a clean clone. Use Git, Go 1.27.5 or a compatible newer toolchain, and Node.js 22 for test and preview scripts. Go resolves [modules](../go.mod) using [go.sum](../go.sum). There is no npm install step. The first build may download dependencies. The app itself only needs the resulting executable and a writable working root.

```powershell
go version
node --version
go test -count=1 ./...
go vet ./...
go test -count=1 -shuffle=on ./...
node relay/frontend/verify.mjs
node --test relay/frontend/metrics.test.mjs relay/frontend/interaction.test.mjs qa/i18n.test.mjs qa/docs.test.mjs
```

The Go suite covers mock sources, rule constraints, calendar dates, persistence, concurrency and integration clients. The two `relay/frontend` scripts run browser logic in a VM. `qa/i18n.test.mjs` checks translations and business invariants. `qa/docs.test.mjs` compares paired files, local links and registered API routes. VM tests cannot validate layout or native focus behavior.

### Windows PowerShell

```powershell
$env:PROMO_RADAR_BIN = Join-Path (Get-Location) 'build/i18n-qa/promo-radar.exe'
go build -trimpath -ldflags="-s -w" -o $env:PROMO_RADAR_BIN ./cmd/promo-radar
node --test qa/embedded.test.mjs
node qa/preview.mjs
```

The absolute `PROMO_RADAR_BIN` points the QA harness at your fresh build. Without it the harness looks for `promo-radar.exe` at the repository root. Use the URL printed by the preview. Stop it with Ctrl+C. Run `node qa/preview.mjs --empty` to exercise empty lists. Each preview uses temporary fixtures, a random loopback port and disabled integrations. The process stops after 30 minutes. Avoid manual scans and external tests. The embedded test starts its own preview, compares served assets byte for byte, then exercises SSE, imports, toggles, settlement and calendar export.

### Unix shells

```sh
export PROMO_RADAR_BIN="$PWD/build/promo-radar"
go build -trimpath -ldflags="-s -w" -o "$PROMO_RADAR_BIN" ./cmd/promo-radar
node --test qa/embedded.test.mjs
"$PROMO_RADAR_BIN" --addr 127.0.0.1:18765 --dir "$PWD/local"
```

Visit [the dashboard](http://127.0.0.1:18765) manually. Windows helper scripts and desktop notifications require Windows. The browser opener uses `xdg-open` outside Windows, so automatic launch depends on the system. Cross-compilation alone does not verify runtime behavior.

### What is inside the binary?

[assets.go](../assets.go) embeds `static/*` at compile time. Rebuild after changing HTML, styles, translations or JavaScript. No asset directory needs to accompany the executable. `-trimpath` removes build paths, and `-s -w` omits symbol and debug information. Omit the linker flags for debugging. Keep generated executables and private roots out of commits.

## CLI reference

| Flag | Behavior |
| --- | --- |
| `--addr` | Listen address. Default `:18765` on all interfaces. Prefer `127.0.0.1:18765`. |
| `--dir` | Root containing data and inbox. See [resolution rules](storage.md). |
| `--open` | Open or reuse a local dashboard. Use another port when testing a second isolated build. |
| `--lan-readonly` | Deny writes by non-loopback peers. Read access remains. |
| `--once` | Run one scheduling decision and exit. A skipped run can return success. |
| `--force` | Bypass the one-shot interval/night gate. This can contact real sources. |
| `--stop` | Ask the loopback service on the selected port to shut down. |

The resident scheduler sleeps for the configured interval, uses 30 minutes at night when enabled and wakes for schedule changes. The one-shot gate instead allows night runs during the first five minutes of each half-hour. Zero pauses both unless forced. A manual scan can still run.

## Optional diagnostics

```sh
go test -count=5 -cpu=1,4 -run '^TestRelay' ./internal/server
go test -race ./internal/...
go test -run '^$' -bench . -benchmem ./internal/server
```

Race detection requires cgo and a compatible C compiler. Benchmark results depend on hardware and toolchain. For interactive checks, exercise keyboard focus, both themes and languages, phone portrait/landscape, a read-only client, language changes with unsaved fields and two tabs receiving live updates. Confirm a claim in one tab, check the other after closing a draft, refresh and compare saved totals.

See [architecture](architecture.md), [API](api.md) and [contribution recipes](../CONTRIBUTING.md).
