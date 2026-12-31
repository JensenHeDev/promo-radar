# Changelog

**English** · [简体中文](CHANGELOG.zh-CN.md) · [Project home](README.md) · [Development](docs/development.md)

## Unreleased

- Added an English and Simplified Chinese interface with browser-local preferences, a separate shared notification language and localized calendar exports. Switching the interface leaves the wallet untouched. Added paired usage, technical and contribution guides.
- Added catalog, business compatibility, embedded asset and documentation checks. The preview accepts an isolated build through `PROMO_RADAR_BIN`.
- Scans continue past pinned older posts and retain collected headlines on later timeouts. Merged thread IDs deduplicate across days. Enrichment and notification receipts preserve concurrent edits.
- Recheck wallet and alert settings at scan commit. Corrected spend thresholds, fractional yuan, percentages, excluded account types, end-of-month dates and chat deadlines.
- Fixed stale Windows caches after same-size, same-time replacements. Dashboard reads share a storage lock. Related writes attempt to restore the first file if the second fails.
- Promoted rewards retain a source reference so they can be added again after deletion. Calendar reminders use Shanghai time and skip missing monthly dates.
- Desktop alerts default to off on fresh installs. Notifications skip expired deals and check service acknowledgements. Remote and local rounding agree. Failed remote auto-deletion retains the local entry.
- Fixed missed initial live updates, delayed responses overwriting scan progress and incorrect new-image counts.

## Performance improvements · 2026-12-31

These are historical measurements from the original development run with synthetic data. They are not performance guarantees.

- Pooled gzip for dashboard JSON and static text skips events and binary images. For 3,000 sample deals, the reported payload fell from 2,568,162 to 85,327 bytes, time from 9.49 to 6.98 ms and allocations from 16.82 MiB / 16,916 to 3.06 MiB / 1,409.
- Added `LoadItemsReadOnly` and refreshed cached rows on save. A subsequent fix removed the directory shortcut and moved dashboard reads to `LoadDashboard`.
- ASCII word and letter boundary comparisons avoid repeated lowercase allocations. Reported memory use during 3,000 re-evaluations fell 19.3%.
- A trimmed and stripped build went from 12,838,912 to 9,083,392 bytes (29.3% smaller). Added [server benchmarks](internal/server/perf_bench_test.go).

## [v1.0.0](https://github.com/JensenHeDev/promo-radar/releases/tag/v1.0.0) · Initial open-source release

Published the Go program, embedded web app, tests and documentation with a Windows x64 binary and `SHA256SUMS.txt`. See the [README](README.md) for current setup.

### Installation and upgrades

- Fresh roots start with no cards, home regions or recurring rewards and a zero scan interval.
- Preserve legacy JSON shapes, IDs, periods and extension fields. Validate before writing and keep the previous valid version. Stop on corrupt or ambiguous data.
- Default listening is on all interfaces. Use `--addr 127.0.0.1:18765` for local access or `--lan-readonly` to restrict writes from other devices.

### Application and engineering

- Reworked deals, details, recurring rewards and earnings. Added mobile filters, themes, keyboard navigation, image previews, read status and batch loading.
- Corrected cent rounding, invalid dates, cross-zone expiry, historical months and redeemed earnings. All months shows pending counts.
- Match regions and types per card. Separate spend from savings. Budget sources, retries and enrichment workers independently.
- Merge current edits during scan commit. Stream an initial scan snapshot and coalesced changes. Limit exposed source diagnostics.
- Added a synthetic preview and browser logic regressions. Integration tests compare embedded assets against build inputs.
