# Contributing to Promo Radar

**English** · [简体中文](CONTRIBUTING.zh-CN.md) · [Project home](README.md) · [Development](docs/development.md)

## Start with a reproducible case

Use a clean branch and a disposable working root. Follow [Development](docs/development.md) to establish a baseline. In an issue, provide the commit, platform, browser, language, steps and expected versus actual behavior. Use a short invented example. Omit personal data, private source settings, credentials, cookies, logs and backups.

## Extend the project

- **Translations** — Add the same semantic key to [English](static/locale-en.js) and [Simplified Chinese](static/locale-zh-CN.js). Use identical named placeholders. English arrays are ordered singular, plural. Use `t("deals.count", { count: n })` for counts. Keep UI labels separate from option values. Interpolate via the escaped `h` template or `textContent`. Never turn a translated or external string into raw markup. For another locale, update resolution, preference validation, the selector, formatting, script order, VM loaders and tests.
- **Sources** — Implement [Source](internal/crawler/source.go) with a stable name and cooperative cancellation. Register it in `Sources()`, cover its list/detail parsers with synthetic HTML and review same-site handling, ID prefixes, enrichment and source controls. Preserve partial results and keep diagnostics generic. Do not commit real captures or site-specific secrets.
- **Rules** — Start with a minimal positive and negative case under [internal/filter](internal/filter). Check amount, region, exclusions and warning behavior. Keep eligibility on one account. Update English explanations for new generated messages. Re-run [pipeline tests](internal/crawler/regression_test.go) after changing deduplication.
- **Persistence and API** — Preserve IDs, old JSON shapes and extension fields. Add a round-trip fixture, failure path and corresponding [API documentation](docs/api.md). Use the storage methods appropriate for read-only and mutable data.

## Before opening a pull request

Run the checks and fresh binary integration test from the development guide. For UI changes include both languages and narrow screens. Update both versions of affected documents and the unreleased changelog. Review `git diff --cached`, run `git diff --cached --check` and include only relevant files. Describe what you verified, what remains untested and any migration implications. Contributions are distributed under the [MIT License](LICENSE).
