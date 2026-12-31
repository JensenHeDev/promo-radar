# Using Promo Radar

**English** · [简体中文](user-guide.zh-CN.md) · [Project home](../README.md) · [Development](development.md)

## Set up your browser and wallet

**Settings → Language** takes effect immediately. Choose Browser default, 简体中文 or English. A Chinese browser locale selects Simplified Chinese, other reported locales select English. Each browser origin remembers its own choice, so a phone can use another language. A blocked local store limits your choice to the current page. You may switch while editing a card without saving it. **Cancel** discards the form, but the language stays.

In **Cards & Rules**, enter the Chinese bank name used by the rules (e.g. `招商银行` for China Merchants Bank) and the account opening region (e.g. `上海` for Shanghai). Add the province if useful. Class I, II and III are Chinese bank account classes. Choose Credit card separately. Home regions help with location-based offers. Use commas to separate platforms, regions and blocked keywords. A fresh wallet has no cards or home regions, but does include default platforms and blocked words. Saving settings re-evaluates the feed.

## Get and review deals

- **Import** accepts copied Chinese messages. Choose the source, paste a message or chat and select **Import and classify**. To import files, put UTF-8 `.txt` or `.md` files under `inbox/` in your chosen root and use **Scan inbox**. Successfully processed files move to `inbox/_processed/`. Keep a separate original.
- **Scan now** contacts the built-in sources. Check each site's access rules first. Open the scan status for a single source, interval, missing images or local re-evaluation. Set the interval to 0 to pause scheduling. Overnight scheduling uses 30 minutes from 23:30 to 08:00 server time when enabled.
- **All deals** excludes the separate **Card not held** and **Filtered out** tabs. A region mismatch may put an offer in Card not held. **Needs review** means eligibility is uncertain. Search several terms together, then narrow by bank, status, benefit or deadline. Mobile users can open **Filters**. Read the original post before acting.
- **Details** shows the reason, warnings, source, images and any claim steps. **Copy steps** copies the original text. **Fetch details and images** may contact the source. Estimates, deadlines and eligibility can be wrong.

## Track rewards and money

Add an offer from its details or create a reward manually. Pick daily, weekly or monthly and choose the reminder day. Each period has its own check mark. Undoing a claim only changes that period. Removing a linked reward clears the deal's promotion flag, but older records without a source ID cannot clear it automatically. Ledger entries survive.

**Export calendar** downloads a snapshot in your display language. Import the file into your calendar and check reminders at 09:55 Shanghai time. A monthly day of 29–31 skips shorter months. Export again after schedule changes. Titles, notes and claim paths stay in their original language.

**Log entry** records a claim date and amounts in CNY. Use **Pending** until proceeds are known, then **Redeem**. Redeemed net equals actual proceeds minus cost. Voided entries deduct only cost. Pending entries contribute face value separately. Week starts Monday. The ledger uses the server's date and the entry's claim date. Select a previous month or All months, then select a bank to narrow the list.

## Optional connections

**Alerts & AI** contains a separate shared notification language. Save before sending a test notification. Automatic alerts target unexpired new matches that meet the configured minimum or have unknown value. A Windows desktop alert can be enabled separately. AI review may send device, regions, card descriptions, minimum value and deal text to your model service.

In **Ledger Sync**, test only a trusted deployment. The connection test uses the form settings, including saved values for blank fields where applicable. Server or account changes can require fresh credentials. Saving with automatic sync enabled can create, update or delete remote entries. **Sync outstanding** retries records without a successful sync. If remote deletion fails during automatic sync, the local entry is retained.

## Navigation and troubleshooting

`1`, `2` and `3` switch pages. `/` searches, `N` logs an entry when writable, `?` shows shortcuts and `Esc` closes a dialog. The theme button cycles through system, light and dark.

If live updates disconnect, finish editing and refresh. After a timeout check the ledger before submitting again. A read-only LAN device can filter, copy, change its own language and export calendars. Make ledger changes on the host. See [recovery](storage.md) for data errors and [matching](data-pipeline.md) for missed deals.
