"use strict";

// Only tagged templates create markup. Values from the API are always text.
class Markup {
  constructor(text) { this.text = text; }
  toString() { return this.text; }
}
function escapeValue(value) {
  if (value instanceof Markup) return value.text;
  if (value == null || value === false) return "";
  if (Array.isArray(value)) return value.map(escapeValue).join("");
  return String(value).replace(/[&<>"']/g, c => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[c]);
}
function h(parts, ...values) {
  return new Markup(parts.reduce((out, part, i) => out + part + escapeValue(values[i]), ""));
}

const $ = id => document.getElementById(id);
const paths = {
  radar: "M21 12a9 9 0 1 1-9-9M17 12a5 5 0 1 1-5-5m0 5 8-8M12 12h.01",
  calendar: "M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM7 3v4m10-4v4M3 10h18M9 15l2 2 4-4",
  wallet: "M20 8H6a2.5 2.5 0 1 1 0-5h12v5M3.5 5.5V18A2.5 2.5 0 0 0 6 20.5h14V8m1 4h-5a2 2 0 0 0 0 4h5Z",
  settings: "M4 6h8m4 0h4M4 12h3m4 0h9M4 18h10m4 0h2M12 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0M7 12a2 2 0 1 0 4 0 2 2 0 1 0-4 0m7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0",
  sun: "M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5",
  moon: "M21 13A9 9 0 1 1 11 3a7.5 7.5 0 0 0 10 10Z",
  monitor: "M4 4h16a1 1 0 0 1 1 1v11H3V5a1 1 0 0 1 1-1ZM8 20h8m-4-4v4",
  scan: "M3 8V5a2 2 0 0 1 2-2h3m8 0h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3m8 0h3a2 2 0 0 0 2-2v-3M2 12h20",
  sync: "M4 11a8 8 0 0 1 14-4l2 2m0-5v5h-5m5 4a8 8 0 0 1-14 4l-2-2m0 5v-5h5",
  image: "M3 3h18v18H3ZM3 17l6-6 5 5 3-3 4 4M15 8a1.5 1.5 0 1 0 3 0 1.5 1.5 0 1 0-3 0",
  plus: "M5 12h14M12 5v14",
  search: "M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0Zm-2 5 6 6",
  import: "M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5",
  clock: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2",
  check: "m4 12 5 5L20 6",
  close: "M5 5l14 14M5 19 19 5",
  copy: "M9 9h11v12H9ZM5 16H3V3h11v2",
  trash: "M3 6h18M9 6V3h6v3m-10 0 1 15h12l1-15m-9 4v7m4-7v7",
  link: "M14 4h6v6m0-6L10 14m0-9H4v15h15v-6",
  right: "m9 5 7 7-7 7",
  left: "m15 5-7 7 7 7",
  arrow: "M4 12h16m-6-6 6 6-6 6",
  filter: "M3 5h18l-7 8v6l-4 2v-8Z",
  info: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 11v5m0-9v.25",
  edit: "M4 16 16 4l4 4L8 20H4Zm9-9 4 4",
  pin: "M8 3h8v7l3 4v1H5v-1l3-4Zm4 12v6",
  mail: "M3 5h18v14H3Zm1 1 8 7 8-7",
  card: "M3 5h18v14H3Zm0 5h18M7 15h3",
  dot: "M12 12h.01",
};

function icon(name) {
  return h`<svg aria-hidden="true" class="icon" viewBox="0 0 24 24"><path d="${paths[name]}"/></svg>`;
}
function action(name, label, glyph, value = "", style = "", write = false) {
  return h`<button type="button" class="${style}" data-action="${name}" data-value="${value}"
    ${write && h`data-write ${state.db?.readOnly && h`disabled`}`}>${glyph && icon(glyph)}${label}</button>`;
}
function iconButton(name, title, glyph, value, write = false) {
  return h`<button type="button" class="icon-button" data-action="${name}" data-value="${value}"
    title="${title}" aria-label="${title}" ${write && h`data-write ${state.db?.readOnly && h`disabled`}`}>${icon(glyph)}</button>`;
}
function selectOptions(values, selected) {
  const entries = Object.entries(values).sort(([a], [b]) => Number(!b) - Number(!a));
  return entries.map(([value, label]) =>
    h`<option value="${value}" ${String(selected) === value && h`selected`}>${label}</option>`);
}
function choice(actionName, value, label, active) {
  return h`<button type="button" data-action="${actionName}" data-value="${value}" aria-pressed="${String(active)}">${label}</button>`;
}
function original(url) {
  const safe = httpURL(url);
  return safe && h`<a class="button plain" href="${safe}" target="_blank" rel="noopener noreferrer">${icon("link")}${t("deals.original")}</a>`;
}
function empty(title, note, actions = "") {
  return h`<section class="empty surface">${icon("radar")}<h3>${title}</h3><p>${note}</p>${actions}</section>`;
}
function more(count) {
  return count > state.limit && action("more", t("deals.more", { n: Math.min(BATCH, count - state.limit), left: count - state.limit }), "plus", "", "load-more");
}
function pageHeading(title, detail, buttons) {
  return h`<div class="page-head split"><div><h1>${title}</h1><span class="caption">${detail}</span></div><div class="actions">${buttons}</div></div>`;
}

function navigationMarkup() {
  const links = [["feed", "radar", t("nav.feed")], ["ledger", "calendar", t("nav.recurring")], ["claims", "wallet", t("nav.earnings")]];
  return h`${links.map(([key, glyph, title]) => h`<a href="#${key}" ${state.view === key && h`aria-current="page"`}>${icon(glyph)}${title}</a>`)}
    <button type="button" data-action="profile" id="btnOpenManage">${icon("settings")}${t("nav.settings")}</button>`;
}

function scanLabel(info) {
  if (info.running) return info.stage ? `${t("scan.busy")} · ${explain(info.stage)}` : t("scan.running");
  if (info.owner === "windows_task") return t("scan.task");
  if (info.next_scan_at) return `${info.is_night_mode ? t("scan.night") : t("scan.next")} ${info.next_scan_at}`;
  if (info.last_scan_at) return `${t("scan.last")} ${String(info.last_scan_at).slice(11, 16) || info.last_scan_at}`;
  return t("scan.never");
}

let FILTER_CHOICES, filterLabels;
function refreshFilterLabels() {
  FILTER_CHOICES = {
    status: { "": t("filters.allStatus"), matched: t("status.matched"), maybe: t("status.maybe"), unread: t("status.unread"), read: t("status.read"), unclaimed: t("status.unclaimed"), claimed: t("status.claimed") },
    amount: { "": t("filters.anyAmount"), "1": "≥ ¥1", "5": "≥ ¥5", "10": "≥ ¥10", "20": "≥ ¥20", "50": "≥ ¥50", "100": "≥ ¥100" },
    expiry: { "": t("filters.anyExpiry"), soon: t("filters.soon"), valid: t("filters.valid"), expired: t("expiry.expired"), unknown: t("filters.unknown") },
    order: { new: t("filters.latest"), amount: t("filters.highest"), expiry: t("filters.earliest") },
  };
  filterLabels = { bank: t("general.bank"), status: t("filters.status"), amount: t("filters.amount"), expiry: t("filters.expiry"), order: t("filters.order") };
}
refreshFilterLabels();
function filterCount() {
  return Object.keys(filterLabels).filter(k => state.filters[k] !== FILTERS[k]).length;
}
function scopeChoices(scope, bank) {
  const banks = unique([bank, ...state.db.items.filter(i => inScope(i, scope)).flatMap(i => i.banks)]);
  const status = { ...FILTER_CHOICES.status };
  if (["unheld_bank", "filtered"].includes(scope)) {
    delete status.matched;
    delete status.maybe;
  }
  return { bank: Object.fromEntries([["", t("filters.banks")], ...banks.map(b => [b, term(b)])]), status };
}
function filterControls(drawer = false) {
  const { filters } = state;
  const choices = { ...(drawer ? { scope: SCOPES } : {}), ...scopeChoices(filters.scope, filters.bank),
    amount: FILTER_CHOICES.amount, expiry: FILTER_CHOICES.expiry, order: FILTER_CHOICES.order };
  return Object.entries(choices).map(([key, values]) => h`<label>
    <span class="${!drawer ? "sr-only" : ""}">${filterLabels[key] || t("filters.category")}</span>
    <select name="${key}" data-filter="${key}" class="${filters[key] !== FILTERS[key] ? "selected" : ""}">
      ${selectOptions(values, filters[key])}
    </select></label>`);
}

function searchField(id, text, value) {
  return h`<label class="search">${icon("search")}<input id="${id}" type="search" enterkeyhint="search"
    placeholder="${text}" aria-label="${text}" value="${value}" autocomplete="off"><kbd>/</kbd></label>`;
}

function feedPage() {
  const { db, filters } = state;
  const scopes = Object.entries(SCOPES).map(([key, label]) => choice("scope", key,
    h`${label}<span class="tab-count">${db.counts[key]}</span>`, filters.scope === key));
  const extras = filters.scope === "unheld_bank" && db.unheld.length ? h`<div class="bank-chips rail" aria-label="${t("filters.reference")}">
    ${db.unheld.map(b => choice("bank", b.bank, t("deals.bankCount", { bank: term(b.bank), count: b.count, amount: money(b.total_amount) }), filters.bank === b.bank))}</div>` : "";
  return h`<div class="workspace">
    <section class="stream">
      ${pageHeading(t("deals.title"), h`<span id="feedCount" aria-live="polite"></span>`, [
        action("import", t("deals.import"), "import", "", "", true), action("enrich-all", t("deals.images"), "image", "", "desktop-only", true),
      ])}
      <div class="toolbar surface">
        <div class="scope rail" role="group" aria-label="${t("filters.category")}">${scopes}</div>
        <div class="filters">
          ${searchField("searchInput", t("filters.search"), filters.q)}
          <div class="desktop-filters">${filterControls()}</div>
          ${action("filters", `${t("filters.short")}${filterCount() ? ` · ${filterCount()}` : ""}`, "filter", "", "mobile-filter")}
          ${filterCount() > 0 && iconButton("reset", t("filters.reset"), "close", "")}
        </div>
        ${extras}
      </div>
      <div id="showcaseList" class="stack"></div>
    </section>
    <aside id="summary">${summaryAside()}</aside>
  </div>`;
}

function feedResults(items) {
  if (!items.length) {
    if (state.filters.q || filterCount()) return empty(t("deals.noMatches"), t("deals.try"), action("reset", t("filters.clear"), "sync"));
    return empty(t("deals.empty"), state.db.readOnly ? t("deals.wait") : t("deals.start"),
      !state.db.readOnly && action("scan", t("scan.now"), "scan", "all", "primary", true));
  }
  return h`${items.slice(0, state.limit).map(item => promoCard(item))}${more(items.length)}`;
}

function verdict(item) {
  if (item.scope === "filtered") return h`<span class="tag muted">${t("scope.filtered")}</span>`;
  if (item.scope === "unheld_bank") return h`<span class="tag amber">${term(item.unheld_reason_tag) || t("scope.unheld")}</span>`;
  return item.verdict === "matched" ? h`<span class="tag mint">${icon("check")}${t("status.matched")}</span>` : h`<span class="tag amber">${t("status.maybe")}</span>`;
}
function expires(item) {
  const { text, status } = item.expiry;
  return h`<span class="expiry ${status}">${icon("clock")}${text}</span>`;
}
function valueText(item) {
  return item.estimated_amount == null ? h`<span class="unknown">${t("deals.amount")}</span>` : h`<strong class="num amount">${money(item.estimated_amount)}</strong>`;
}
function cardMeta(item) {
  const cards = list(item.matched_cards);
  const regions = list(item.detected_regions);
  return unique([...(cards.length ? cards : [...item.banks, ...regions]), ...list(item.sub_tags)]).map(term).join(" · ");
}
function claimTag(item) {
  const claim = state.db.claimsByItem.get(item.id);
  if (!claim) return "";
  if (claim.status === "pending") return h`<span class="tag amber">${t("status.pending")} ${money(claim.face_value_yuan)}</span>`;
  if (claim.status === "expired") return h`<span class="tag muted">${t("status.expired")}</span>`;
  return h`<span class="tag mint">${t("status.claimed")} ${cash(net(claim))}</span>`;
}
function images(item, detail = false) {
  if (!item.images.length) return "";
  return h`<div class="${detail ? "gallery" : "thumb"}">${item.images.slice(0, detail ? item.images.length : 1).map((url, index) =>
    h`<button type="button" data-action="photo" data-value="${item.id}" data-index="${index}" aria-label="${t("deals.zoom", { n: index + 1 })}">
      ${icon("image")}<img src="${url}" alt="${t("deals.image", { n: index + 1 })}" loading="lazy" decoding="async" referrerpolicy="no-referrer">
      ${!detail && item.images.length > 1 && h`<span>${t("deals.pictures", { count: item.images.length })}</span>`}
    </button>`)}</div>`;
}
function pathLine(path, id, kind = "promo") {
  return path && h`<div class="path-line">${icon("pin")}<span>${path}</span>${action(`copy-${kind}`, t("deals.copy"), "copy", id, "plain")}</div>`;
}
function logClaimAction(item) {
  if (item.scope === "filtered") return "";
  return action("claim-item", state.db.claimsByItem.has(item.id) ? t("deals.another") : t("claim.log"), "plus", item.id, "soft", true);
}
function promoCard(item) {
  const dim = item.read || state.db.claimsByItem.has(item.id) || item.expiry.status === "expired";
  const warnings = list(item.warnings);
  const reason = explain(warnings[0] || list(item.reasons)[0] || "");
  const source = itemSources(item);
  const time = item.published_at || item.fetched_at || "";
  return h`<article class="promo surface ${dim ? "seen" : ""}" data-row="${item.id}">
    <div class="offer-top">
      <div class="tags">${verdict(item)}${claimTag(item)}${expires(item)}
        ${item.read && h`<span class="caption">${t("status.read")}</span>`}
      </div>
      ${valueText(item)}
    </div>
    <div class="offer-body">
      <div>
        <h2><button type="button" class="item-title" data-action="detail" data-value="${item.id}">${item.title || t("deals.untitled")}</button></h2>
        ${cardMeta(item) && h`<p class="card-meta">${icon("card")}<span>${cardMeta(item)}</span></p>`}
        ${reason && h`<p class="reason ${warnings.length ? "warn" : ""}">${reason}</p>`}
      </div>
      ${images(item)}
    </div>
    ${pathLine(item.suggested_path, item.id)}
    <div class="split card-foot">
      <span class="origin">${source}${source && time ? " · " : ""}${String(time).replace("T", " ").slice(0, 16)}</span>
      <div class="actions">
        ${iconButton("read", item.read ? t("deals.unread") : t("deals.read"), item.read ? "mail" : "check", item.id, true)}
        ${action("detail", t("deals.details"), "", item.id, "plain")}
        ${logClaimAction(item)}
      </div>
    </div>
  </article>`;
}

function promoDetail(item) {
  const reasons = list(item.reasons).map(explain);
  const warns = list(item.warnings).map(explain);
  const groups = [
    [t("deals.source"), itemSources(item)], [t("deals.published"), item.published_at], [t("deals.fetched"), item.fetched_at],
    [t("deals.platform"), joinList(unique([...item.banks, ...list(item.detected_platforms)]))],
    [t("deals.region"), joinList(list(item.detected_regions))], [t("deals.cards"), joinList(list(item.matched_cards))],
    [t("filters.expiry"), item.expires_at ? String(item.expires_at).replace("T", " ") : ""],
    [item.scope === "filtered" ? t("deals.exclusion") : t("deals.reason"), reasons.join(locale === "en" ? ". " : "；")],
    [t("deals.review"), warns.join(locale === "en" ? " " : "；"), "warn"],
  ];
  return h`<div class="sheet-scroll detail">
    <div class="offer-top"><div class="tags">${verdict(item)}${claimTag(item)}${expires(item)}</div>${valueText(item)}</div>
    <h2>${item.title || t("deals.untitled")}</h2>
    ${pathLine(item.suggested_path, item.id)}
    <dl>${groups.filter(([, v]) => v).map(([k, v, style]) => h`<dt>${k}</dt><dd class="${style || ""}">${v}</dd>`)}</dl>
    ${item.body && item.body !== item.title && h`<h3>${t("deals.text")}</h3><p class="prose">${item.body}</p>`}
    ${images(item, true)}
    <div class="actions">
      ${original(item.url)}
      ${item.url && action("enrich", t("deals.fetch"), "image", item.id, "", true)}
      ${item.scope !== "filtered" && (item.promoted_to_recurring ? h`<span class="tag mint">${t("deals.promoted")}</span>` :
        action("promote", t("deals.promote"), "pin", item.id, "", true))}
    </div>
  </div>
  <footer class="sheet-actions">${action("delete-item", t("general.delete"), "trash", item.id, "danger plain", true)}
    ${action("read", item.read ? t("deals.unread") : t("deals.read"), "mail", item.id, "", true)}${logClaimAction(item)}</footer>`;
}

function rangeToggle(range) {
  return h`<div class="switches range" role="group" aria-label="${t("revenue.period")}">
    ${choice("range", "week", t("revenue.week"), range === "week")}${choice("range", "month", t("revenue.month"), range === "month")}</div>`;
}

function revenueCard(summary) {
  const range = summary.range;
  return h`<section class="revenue">
    <div class="split"><h2>${t("revenue.heading", { period: summary.label })}</h2>${rangeToggle(range)}</div>
    <strong class="num balance">${cash(summary.realized)}</strong>
    <div class="revenue-facts">
      <div><span>${t("revenue.pending")}</span><b class="num">${cash(summary.pending)}</b></div>
      <div><span>${t("revenue.records")}</span><b class="num">${t("revenue.count", { count: summary.claims.length })}</b></div>
    </div>
    <a class="summary-link" href="#claims">${t("revenue.open")}${icon("arrow")}</a>
  </section>`;
}

function progressCard(data, compact = false) {
  const { done, count, earned, pending, remaining } = data;
  return h`<section class="surface side-block">
    <div class="split"><h2>${t("recurring.thisPeriod")}</h2><span class="num"><b>${done}</b> / ${count} ${t("recurring.done")}</span></div>
    <progress aria-label="${t("recurring.progress")}" max="${count || 1}" value="${done}"></progress>
    <div class="split caption"><span>${t("recurring.estimate")} ${cash(earned)}</span><span>${t("recurring.remaining")} ${cash(remaining)}</span></div>
    ${compact ? h`<div class="todo-list">${pending.slice(0, 4).map(b => h`<a href="#ledger">
        <span class="period">${labelFor(CYCLES, b.cycle, t("cycle.monthly"))}</span><span>${b.title}</span><b class="num">${money(b.estimated_value)}</b></a>`)}</div>
      <a class="summary-link" href="#ledger">${!count ? (state.db.readOnly ? t("recurring.view") : t("recurring.add")) : !pending.length ? t("recurring.completed") : t("recurring.pending", { count: pending.length })}${icon("right")}</a>` :
      h`<p class="help">${t("recurring.help")}</p>`}
  </section>`;
}
function scanSummary() {
  const scan = state.scan;
  return h`<section class="surface side-block scanner">
    <div class="split"><h2>${t("scan.status")}</h2>${iconButton("scan-settings", t("scan.settings"), "settings", "")}</div>
    <dl><dt>${t("scan.previous")}</dt><dd>${scan.last_scan_at || t("scan.empty")}</dd>
    <dt>${t("scan.upcoming")}</dt><dd>${scan.owner === "windows_task" ? t("scan.system") : scan.next_scan_at || t("scan.manual")}</dd>
    ${scan.last_scan_at && h`<dt>${t("scan.latest")}</dt><dd>${t("scan.stats", { total: scan.fetched_threads || 0, added: scan.new_count || 0 })}</dd>`}</dl>
    ${list(scan.errors).length > 0 && action("scan-settings", t("scan.issues", { count: scan.errors.length }), "info", "", "danger plain")}
    <div class="actions">${action("refresh", t("general.refresh"), "sync", "", "plain")}${action("keys", t("keys.title"), "", "", "plain")}</div>
  </section>`;
}
function summaryAside() {
  return h`${revenueCard(summarize(state.db, state.range === "week" ? "week" : "month"))}
    ${progressCard(progress(state.db), true)}${scanSummary()}`;
}

function ledgerPage() {
  const { db, cycle, todoOnly } = state;
  const todo = b => (!b.status || b.status === "active") && !claimed(b);
  const entries = db.recurring.filter(b => (!cycle || (b.cycle || "monthly") === cycle) && (!todoOnly || todo(b)));
  const controls = Object.entries({ "": t("recurring.all"), ...CYCLES }).map(([key, label]) => choice("cycle", key, label, key === cycle));
  return h`<section class="ledger">
    ${pageHeading(t("nav.recurring"), `${db.today} · ${t("recurring.week")}`, [
      h`<a class="button" href="/api/recurring/export.ics${locale === "en" ? "?lang=en" : ""}" download>${icon("import")}${t("recurring.export")}</a>`,
      action("add-benefit", t("recurring.new"), "plus", "", "primary", true),
    ])}
    ${progressCard(progress(db))}
    <div class="split ledger-controls"><div class="switches rail">${controls}</div>
      ${choice("todo-only", "", t("recurring.todo"), todoOnly)}</div>
    ${entries.length ? h`<div class="benefits">${entries.slice(0, state.limit).map(benefitCard)}</div>${more(entries.length)}` :
      empty(todoOnly ? t("recurring.none") : t("recurring.empty"), db.readOnly ? t("recurring.switch") : t("recurring.hint"), h`<a class="button" href="#feed">${t("recurring.browse")}</a>`)}
  </section>`;
}
function benefitCard(b) {
  const done = claimed(b);
  const active = !b.status || b.status === "active";
  return h`<article class="surface benefit ${done || !active ? "seen" : ""}" data-row="${b.id}">
    <div class="offer-top">
      <div class="tags"><span class="tag ${done ? "mint" : "muted"}">${labelFor(CYCLES, b.cycle, t("cycle.monthly"))} · ${!active ? t("recurring.inactive") : done ? t("recurring.claimed") : t("recurring.due")}</span>
      <span class="caption">${scheduleText(b.refresh_day)}</span></div>
      <strong class="num amount">${money(b.estimated_value)}</strong>
    </div>
    <h2>${b.title}</h2>
    <p class="card-meta">${icon("card")}${unique([b.bank_or_platform, b.region, b.required_tier]).map(term).join(" · ")}</p>
    ${pathLine(b.claim_path, b.id, "benefit")}
    ${b.threshold_desc && h`<p class="warn">${b.threshold_desc}</p>`}
    ${b.notes && h`<p class="prose">${b.notes}</p>`}
    <div class="benefit-tail">
      <div class="split caption"><span>${t("recurring.verified")} ${b.last_verified || t("general.unknown")}</span>${original(b.source_url)}</div>
      <div class="actions">
        ${active && action("toggle", done ? t("recurring.undo") : t("recurring.claim"), "check", b.id, done ? "" : "primary", true)}
        ${action("claim-benefit", t("claim.log"), "plus", b.id, "", true)}
        ${iconButton("edit-benefit", t("recurring.edit"), "edit", b.id, true)}
        ${iconButton("delete-benefit", t("recurring.delete"), "trash", b.id, true)}
      </div>
    </div>
  </article>`;
}

function claimsPage() {
  const { db, range, claimFilters } = state;
  const summary = summarize(db, range);
  const total = range === "all" ? summary : summarize(db, "all");
  const months = unique([db.today.slice(0, 7), ...total.claims.map(c => c.record_date.slice(0, 7))])
    .filter(m => /^\d{4}-(0[1-9]|1[0-2])$/.test(m) && m <= db.today.slice(0, 7)).sort().reverse();
  const monthsDict = Object.fromEntries(months.map(m => [m, m]));
  const unsynced = db.claims.filter(c => c.wealth_sync_status !== "synced").length;
  const stats = [
    [t("revenue.heading", { period: summary.label }), cash(summary.realized)], [t("revenue.pending"), cash(summary.pending)],
    [t("revenue.records"), t("revenue.count", { count: summary.claims.length })],
    range === "all" ? [t("revenue.pendingCount"), t("revenue.count", { count: total.pendingCount })] : [t("revenue.total"), cash(total.realized)],
  ];
  return h`<section class="claims">
    ${pageHeading(t("nav.earnings"), summary.start ? t("revenue.dates", summary) : t("revenue.until", summary), [
      action("sync", `${t("sync.action")}${unsynced ? ` · ${unsynced}` : ""}`, "sync", "", "", true),
      action("add-claim", t("claim.log"), "plus", "", "primary", true),
    ])}
    <div class="period-select">${rangeToggle(range)}
      <select id="claimsMonthSelect" aria-label="${t("revenue.history")}">
        ${selectOptions({ "": t("revenue.history"), ...monthsDict, all: t("revenue.months") }, ["week", "month"].includes(range) ? "" : range)}
      </select>
    </div>
    <div class="stat-grid surface">${stats.map(([title, value]) => h`<div><span>${title}</span><strong class="num">${value}</strong></div>`)}</div>
    <p class="help">${t("revenue.help")}</p>
    <div class="workspace">
      <section class="stream">
        <div class="split"><h2>${t("revenue.list")} <span class="caption" id="claimsCount" aria-live="polite"></span></h2>
        ${claimFilters.bank && action("claim-bank", term(claimFilters.bank), "close", claimFilters.bank, "soft")}</div>
        <div class="claim-filters">
          <div class="switches rail">${Object.entries({ "": t("general.all"), ...STATUSES }).map(([key, label]) =>
            choice("claim-status", key, label, key === claimFilters.status))}</div>
          ${searchField("claimsSearchInput", t("revenue.search"), claimFilters.q)}
        </div>
        <div id="claimsList" class="stack"></div>
      </section>
      <aside>${breakdown(summary)}${progressCard(progress(db), true)}</aside>
    </div>
  </section>`;
}
function breakdown(summary) {
  const max = summary.banks.reduce((peak, b) => Math.max(peak, Math.abs(b.realized)), 1);
  const active = state.claimFilters.bank;
  return h`<section class="surface side-block breakdown">
    <div class="split"><h2>${t("revenue.breakdown")}</h2><span class="caption">${t("revenue.net")}</span></div>
    ${!summary.banks.length && h`<p class="help">${t("revenue.none")}</p>`}
    ${summary.banks.map(b => choice("claim-bank", b.bank, h`
      <span class="split"><b>${term(b.bank)}</b><b class="num">${cash(b.realized)}</b></span>
      <progress class="${b.realized < 0 ? "loss" : ""}" value="${Math.abs(b.realized)}" max="${max}" aria-label="${t("revenue.absolute", { bank: term(b.bank) })}"></progress>
      <span class="caption">${t("revenue.balance", { count: b.count, amount: cash(b.pending) })}</span>`, active === b.bank))}
  </section>`;
}
function claimResults(claims) {
  if (!claims.length && !Object.values(state.claimFilters).some(Boolean)) {
    return empty(t("revenue.empty"), t("revenue.try"),
      !state.db.readOnly && action("add-claim", t("claim.log"), "plus", "", "primary", true));
  }
  if (!claims.length) return empty(t("revenue.noMatches"), t("revenue.clear"), action("reset-claims", t("filters.clear"), "sync"));
  return h`${claims.slice(0, state.limit).map(c => {
    const pending = c.status === "pending";
    const sync = labelFor({ synced: t("sync.synced"), failed: t("sync.failed") }, c.wealth_sync_status, t("sync.missing"));
    return h`<article class="surface claim" data-row="${c.id}">
      <div class="offer-top">
        <div class="tags"><span class="tag ${pending ? "amber" : c.status === "expired" ? "muted" : "mint"}">${labelFor(STATUSES, c.status, t("status.sold"))}</span>
          <span class="caption">${c.record_date} · ${term(c.bank_or_platform) || t("general.generic")}</span></div>
        <strong class="num ${pending ? "warn" : net(c) < 0 ? "negative" : "amount"}">${pending ? `${t("claim.face")} ${money(c.face_value_yuan)}` : cash(net(c))}</strong>
      </div>
      <h3>${c.title}</h3>
      <p class="reason">${labelFor(TYPES, c.wool_type, t("general.other"))} · ${t("claim.cost")} ${money(c.cost_yuan)} · ${t("claim.face")} ${money(c.face_value_yuan)}
        ${!pending && c.status !== "expired" && ` · ${t("claim.actual")} ${money(c.actual_income_yuan)}`}</p>
      ${c.note && h`<p class="prose">${c.note}</p>`}
      <div class="split card-foot"><span class="caption ${c.wealth_sync_status === "failed" ? "warn" : ""}">${sync}</span>
        <div class="actions">${original(c.source_url)}
          ${pending && action("settle", t("claim.redeem"), "check", c.id, "soft", true)}
          ${action("edit-claim", t("general.edit"), "edit", c.id, "plain", true)}
          ${iconButton("delete-claim", t("claim.delete"), "trash", c.id, true)}
        </div>
      </div>
    </article>`;
  })}${more(claims.length)}`;
}
