# Promo Radar

**English** · [简体中文](README.zh-CN.md) · [Development](docs/development.md)

![Promo Radar finds bank offers and tracks realised rewards](docs/assets/pr-hero-banner-en.jpg)

Find Chinese bank and payment offers that match your cards, track recurring rewards, and record what you actually earn. The Go service embeds a bilingual web app. Your phone and desktop can use the same local ledger.

**English and 简体中文** are available under **Settings → Language**. The built-in sources and eligibility rules focus on mainland China. Original posts stay in their source language, and amounts are in CNY. No account, Node.js, Python or database server is required to run the app.

## Run the current code

Use Git and Go 1.27.5 or a compatible newer toolchain ([go.mod](go.mod)). From PowerShell on Windows, run the following commands in a writable directory.

```powershell
git clone https://github.com/JensenHeDev/promo-radar.git
cd promo-radar
go build -trimpath -ldflags="-s -w" -o promo-radar.exe ./cmd/promo-radar
.\promo-radar.exe --addr 127.0.0.1:18765 --dir ./local --open
```

Open [the dashboard](http://127.0.0.1:18765) if the browser does not open. The command keeps records under `local/data/` and imports under `local/inbox/`. Keep using the same `--dir` after upgrades. For Unix shells and an isolated test build, see [Development](docs/development.md).

### Windows x64 releases

[Download the EXE](https://github.com/JensenHeDev/promo-radar/releases/latest/download/promo-radar.exe) · [SHA256SUMS.txt](https://github.com/JensenHeDev/promo-radar/releases/latest/download/SHA256SUMS.txt) · [Release notes](https://github.com/JensenHeDev/promo-radar/releases/latest)

Put the EXE in a writable folder. Run `Get-FileHash .\promo-radar.exe -Algorithm SHA256` and compare it with the checksum from the **same release** before starting it with the last command above. The v1.0.0 binary predates this bilingual interface. Build from source for [unreleased changes](CHANGELOG.md).

## Try a deal without scanning

1. Open **Settings → Cards & Rules**. Add a sample card with bank `招商银行`, account region `上海` and type **Credit card**. Save settings. Never enter a card number, PIN or bank password.
2. Choose **Import → Other pasted text**, paste `上海招行信用卡满100元减20元，明天截止` and import. This means “Spend CNY 100 with a Shanghai CMB credit card and save CNY 20 by tomorrow.” The estimated benefit is **20**, not the spending threshold. Check **Card not held** if the card is absent.
3. Open **Details** to check requirements and the original wording. For a repeating offer, choose **Add to recurring rewards**. Marking it claimed tracks completion separately from money received.
4. Choose **Log entry**. A voucher with a face value of 20 and cost of 1 contributes 20 to pending face value until redeemed. Receiving 18 produces **17 CNY net earnings**. Voiding it instead would deduct the cost of 1.

## Privacy and network access

**The default bind address is `:18765` on all interfaces. There is no user login.** Prefer the loopback command above. Double-clicking the EXE and the included Windows launch helpers use the default. On a trusted LAN, `--lan-readonly` prevents non-loopback clients from writing. They can still read the ledger and export calendars. Keep this service off the public internet, port forwards and public reverse proxies.

New installations start with automatic scans and external integrations disabled. Opening remote images or scanning contacts the relevant sites. Optional AI review, notifications and ledger sync send data to the configured services. Only process authorized material. Keep the working directory, backups and exported calendars private.

## Documentation

| If you want to… | Read |
| --- | --- |
| Use filters, schedules, reminders and the ledger | [User guide](docs/user-guide.md) |
| Understand the server, browser state and live updates | [Architecture](docs/architecture.md) |
| Extend a source or check why a deal was filtered | [Collection and matching](docs/data-pipeline.md) |
| Move, upgrade or recover a ledger | [Storage and recovery](docs/storage.md) |
| Build a client | [HTTP API and events](docs/api.md) |
| Run tests and produce a single executable | [Development](docs/development.md) |
| Propose changes or translations | [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) |

Project visuals are kept in [`docs/assets/`](docs/assets/), including this English [hero banner](docs/assets/pr-hero-banner-en.jpg), English [social preview](docs/assets/pr-social-preview-en.png), and their [Chinese counterparts](README.zh-CN.md).

Released under the [MIT License](LICENSE).
