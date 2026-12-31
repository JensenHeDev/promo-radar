# Storage, compatibility and recovery

**English** · [简体中文](storage.zh-CN.md) · [Project home](../README.md) · [Development](development.md)

## Locate the working root

[resolveBaseDir](../cmd/promo-radar/main.go) first honors a nonblank `--dir`, resolving relative paths from the working directory. Otherwise the executable directory wins if it already contains `data` or `static`. The fallback is the process working directory. Moving the executable or starting via a shortcut can change the chosen root. Use an explicit absolute root for a long-lived installation.

[The store](../internal/storage/storage.go) creates `data/` and `inbox/` below this root. Configuration and records are private plaintext. Access control and backups belong to the machine owner. Masking the API key, notification endpoint/key and sync password in API responses does not encrypt the files or hide every account setting.

| Under data/ | Shape and role |
| --- | --- |
| `profile.json` | One object with cards, living regions, platforms, excluded terms, interval and optional integrations. |
| `items.json` | Array of deals with stable IDs, source metadata, detected constraints, verdict, read, push and promotion state. |
| `recurring.json` | Array of recurring rewards with cycle, reminders, estimate and claimed period keys. |
| `claims.json` | Array of entries including date, proceeds, face value, cost and sync state. |
| `cron_status.json` / `cron.log` | Status and log of one-shot runs. These are separate from financial history. |

```mermaid
erDiagram
  UserProfile ||--o{ CardAccount : contains
  PromoItem |o..o{ ClaimRecord : source_item_id
  PromoItem |o..o| RecurringBenefit : source_item_id
  RecurringBenefit ||--o{ PeriodKey : claimed_periods
```

[Go models](../internal/model/types.go) define JSON tags. Links are optional references. Deleting a source deal leaves saved rewards and entries. Promotion retains the source ID. Deleting a linked reward clears the promotion flag when the deal still exists. Earlier unlinked rewards cannot infer that relationship.

## Dates and money

Daily keys use `YYYY-MM-DD`, weekly keys the ISO week year and week (`2026-W01`), monthly keys `YYYY-MM`. Use dashboard `today` and `periods`. The server's local date can differ from the browser's. An expiry is an instant when it includes an offset. Calendar export explicitly uses Shanghai time.

[Money](../internal/model/money.go) rounds each input to cents before subtraction. [Browser calculations](../static/radar.js) likewise convert to cents first. For `sold`, subtract cost from actual proceeds. For `pending`, count face value separately and defer cost. For `expired`, subtract cost alone. A check mark changes the estimated reward total only. Editing a claim date changes the reporting period.

## Read and write contract

- `LoadDashboard` reads a consistent set of files under one store lock. The deal slice shares an immutable cache, validated against open-file identity, size and modification time. Use `LoadItems` for a deep copy before mutation. Replacing a file with a new identity invalidates the cache even at the same size and timestamp.
- [History handling](../internal/storage/history.go) rejects malformed or null history and ambiguous identities. Legacy cards without IDs use their bank, region, province and tier. Existing unknown fields are retained on matching records and nested integration settings. A new install pauses scheduling and desktop alerts. Legacy profiles missing those fields start with compatibility defaults of five minutes and desktop alerts enabled. Check settings before resuming old data.
- For business files, validate the new value and decode any existing primary. When bytes change, replace the sibling `.bak` with the previous valid contents, then replace the primary. Each replacement uses a temporary file, sync, close and rename. A backup failure stops the primary write. A remaining backup with no primary blocks silent initialization.
- A profile change with re-evaluation and a linked reward update may write two files. If the second write fails, the store attempts to restore the first from memory. A crash between replacements can still leave different generations. Remote ledger operations also have no shared transaction with local files.

## Upgrade and recovery

1. Stop the service and scheduled writers. Copy the entire root, including inbox, archived imports and backups, to a private location. Keep the old executable separately.
2. Replace the executable, specify the original root and verify wallet, schedule, record counts and balances. Reverting an executable alone does not restore data.
3. On read failure stop writes, keep untouched copies of both primary and backup, and inspect the last consistent generation in an isolated copy. Restore the appropriate matching files while stopped. Avoid live network integrations during diagnosis. Never attach the files to a public issue.
