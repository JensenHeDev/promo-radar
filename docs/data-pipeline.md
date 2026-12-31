# Collection and matching

**English** · [简体中文](data-pipeline.zh-CN.md) · [Project home](../README.md) · [Development](development.md)

Follow a deal through [the scan coordinator](../internal/server/scan.go), [source adapter](../internal/crawler/source.go), [rule engine](../internal/filter/filter.go) and [merge logic](../internal/crawler/merge.go). The same eligibility rules are reused for manual imports.

```mermaid
flowchart TD
  Scan --> Lists[Forum lists]
  Lists --> IDs[Skip known thread IDs]
  IDs --> Titles[Evaluate title]
  Titles --> Detail[Optional detail and re-evaluation]
  Paste[Paste or inbox] --> Split[Split chat blocks]
  Split --> Local[Local rules]
  Detail --> AI[Optional AI review]
  Local --> AI
  AI --> Merge[Merge with latest history]
  Merge --> Save[Save changed rows]
```

## Collection budgets

- `kanong` and `qinfeng` run concurrently. Each gets 85 seconds inside a 90-second collection budget. Results are combined in registration order, so network timing cannot choose the primary source. One source may fail while another succeeds. Public progress contains a source ID and a bounded error category or HTTP status.
- A board without history reads its first page. Incremental scans read at most four pages, stopping when an entire page contributes no new posts. An old pinned post alone does not stop the scan. The Qinfeng hot list uses its first 15 entries. Stable original and merged thread IDs both count as known.
- [HTTP handling](../internal/crawler/http.go) uses a 9-second client timeout and a 3 MiB HTML cap. Lists get up to two retries, details one. Temporary failures include 408, 429 and 5xx. A Retry-After beyond eight seconds stops retrying that response. The source context can expire earlier.
- The detail budget is 40 attempts per forum scan across its boards. Same-site candidates must pass preliminary filtering or have a very short title (at most six runes). Details trigger a second evaluation. A later timeout can preserve already collected titles. Manual enrichment runs separately with at most four workers and a 60-second context.

## Input and classification

Pasted messages are split by `SplitChatPaste` unless disabled. Inbox traversal skips symlinks and `_processed`, reads text and Markdown, then moves processed files after the merge/save step. An archive error may occur after a successful save. The text import path can notify on new matches. The inbox handler does not invoke that notification step.

1. Normalize title and body. Detect banks, payment platforms, regions, Android-only requirements, recurring language, possible claim paths and deadlines. [constraints.go](../internal/filter/constraints.go) handles dates and account restrictions.
2. Extract an estimated benefit. In `满100减20`, 100 is spend and 20 is savings. Dates, percentages and transaction thresholds can resemble rewards. Unknown value is distinct from zero. The minimum amount gate requires a known value below the threshold.
3. Apply blocked keywords, device restrictions, discussion/noise detection and shopping-only exclusions. For bank offers, narrow by bank, then region, then eligible account types on the same card. A Shanghai debit card and a Beijing credit card cannot jointly satisfy Shanghai credit eligibility. Explicit exclusions and conflicting requirements matter.
4. Platform offers use enabled platforms and region rules. Generic cash or mobile credit offers have separate handling. Review `reasons`, `warnings` and `unheld_reason_tag` to diagnose decisions.

| Verdict | Meaning |
| --- | --- |
| `matched` | Local evidence supports eligibility, subject to the actual campaign terms. |
| `maybe` | Requires review, e.g. the requested card type is uncertain. |
| `unheld` | No suitable bank or account region in the wallet. |
| `filtered` | Excluded by rules or insufficient promotional evidence. |

Verdict and category are separate. Visible categories include `bank`, `vx`, `cash_alipay` and `other`. The UI separates unheld and filtered entries before category filtering.

## Refinement and commit

When explicitly enabled and configured, AI review skips filtered deals. The prompt includes device, home regions, bank/region/tier descriptions, minimum amount, title and up to 500 body runes. Requests use the configured OpenAI-compatible chat endpoint with a 12-second client timeout. Local restrictions prevent promoting an unheld card or treating unresolved warnings as a definite match. A revised value below the minimum can be filtered. Failures leave the local result available.

Scan commit reloads history and the profile under the write lock. A changed wallet or relevant rules trigger local re-evaluation without another model request. Stable IDs and `also_seen_ids` match across days. Other candidates are bucketed by acquisition day, detected banks, regions, platforms, amount, expiry and title digits. Exact title/body matches can merge. Cross-source normalized headlines also need sufficient length, a bank or platform and compatible extracted terms. A merge can add source labels, images, fuller text and a claim path. New body text can change the decision.

Manual imports get fresh IDs. Replaying identical text can deduplicate within the same bucket, but this is not a universal idempotency guarantee. New matches are checked for expiry, prior notification and minimum value. Successful delivery receipts are merged with current rows to preserve concurrent changes. See [storage](storage.md) and [source regression tests](../internal/crawler/regression_test.go).
