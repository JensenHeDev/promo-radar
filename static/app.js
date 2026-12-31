"use strict";

const main = $("main");
const sheet = $("sheet");
const lightbox = $("lightbox");
const themeKey = "promo_radar_theme";
const themes = ["system", "light", "dark"];
const systemTheme = window.matchMedia("(prefers-color-scheme: dark)");
let theme = document.documentElement.dataset.preference || "system";
let toastTimer, searchTimer, refreshTimer, expiryTimer;
let refreshing = false, refreshQueued = false, version = 0, scanVersion = 0;
let gallery = [], imageIndex = 0, searchAfterNavigation = false;

// Update the open form in place. Recreating it would discard unsaved edits.
function changeLanguage(choice) {
  if (!["auto", "zh-CN", "en"].includes(choice)) return;
  localeChoice = choice;
  try { localStorage.setItem(localeKey, choice); } catch {}
  locale = resolveLocale(choice, navigator.language);
  document.documentElement.lang = locale;
  refreshLabels();
  refreshFilterLabels();
  localize(document);
  applyTheme();
  if (state.db) {
    for (const item of state.db.items) item.expiry = expiryInfo(item, state.db.today);
    $("nav").dataset.view = "";
    renderPage();
  }
  if (state.modal?.name === "profile") {
    $("sheetTitle").textContent = t("settings.title");
    for (const option of sheet.querySelectorAll(".card-tier option")) option.textContent = term(option.value);
    for (const button of sheet.querySelectorAll("button[data-action]")) {
      const action = button.dataset.action;
      if (action !== "remove-card" && !button.classList.contains("icon-button")) continue;
      button.title = t(action === "remove-card" ? "settings.remove" : "general.close");
      button.setAttribute("aria-label", button.title);
    }
    const error = sheet.querySelector(".form-error");
    if (error?.textContent) {
      const key = Object.keys(ZH).find(k => ZH[k] === error.textContent || EN[k] === error.textContent);
      if (key) error.textContent = t(key);
    }
  }
}

function applyTheme() {
  const labels = { system: t("theme.system"), light: t("theme.light"), dark: t("theme.dark") };
  const icons = { system: "monitor", light: "sun", dark: "moon" };
  const button = $("btnThemeToggle");
  button.innerHTML = icon(icons[theme]);
  button.title = t("theme.label", { theme: labels[theme] });
  button.setAttribute("aria-label", button.title);
  document.documentElement.dataset.theme = theme === "system" ? (systemTheme.matches ? "dark" : "light") : theme;
}
function toggleTheme() {
  theme = themes[(themes.indexOf(theme) + 1) % themes.length];
  try { localStorage.setItem(themeKey, theme); } catch {}
  applyTheme();
  toast(t("theme.changed", { theme: t("theme." + theme) }));
}

function toast(text, error = false) {
  const node = $("toast");
  (lightbox.open ? lightbox : sheet.open ? sheet : document.body).append(node);
  node.textContent = text;
  node.classList.toggle("error", error);
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { node.hidden = true; }, error ? 5500 : 3000);
}
function showError(error) {
  const message = error.message || t("notice.failure");
  const banner = sheet.querySelector(".form-error");
  if (sheet.open && banner) {
    banner.textContent = message;
    banner.tabIndex = -1;
    banner.focus();
    banner.scrollIntoView({ block: "nearest" });
  } else toast(message, true);
}

async function api(path, method = "GET", data) {
  if (method !== "GET" && (!state.db || state.db.readOnly)) throw new Error(t("notice.readonly"));
  const options = { method, cache: "no-store", credentials: "same-origin" };
  if (data !== undefined) {
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify(data);
  }
  const controller = new AbortController();
  options.signal = controller.signal;
  const timer = setTimeout(() => controller.abort(), method === "GET" ? 25000 : 180000);
  try {
    const response = await fetch(path, options);
    const result = await response.json().catch(() => null);
    if (!response.ok) throw new Error(explain(result?.detail) || t("notice.request", { status: response.status }));
    if (!result) throw new Error(t("notice.parse"));
    return result;
  } catch (error) {
    if (error.name === "AbortError") throw new Error(t("notice.timeout"));
    if (error instanceof TypeError) throw new Error(t("notice.network"));
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

function renderNotice() {
  const note = state.error || (!state.online ? t("notice.offline") : "");
  $("notice").innerHTML = h`
    ${state.db?.readOnly && h`<p>${icon("info")}${t("notice.mode")}</p>`}
    ${note && h`<p class="warn">${icon("info")}${note}${action("refresh", t("general.retry"), "sync", "", "plain")}</p>`}`;
}
function renderScan() {
  const status = $("scanStatusText");
  status.disabled = !state.db;
  status.classList.toggle("running", Boolean(state.scan.running || state.busy.has("scan")));
  status.classList.toggle("problem", !state.online || list(state.scan.errors).length > 0);
  const label = !state.db ? t("scan.connect") : !state.online ? t("scan.disconnected") : scanLabel(state.scan);
  status.title = `${t("scan.settings")} · ${label}`;
  status.setAttribute("aria-label", status.title);
  status.innerHTML = h`<i></i><span>${label}</span>${icon("settings")}`;
  const scanning = state.scan.running || state.busy.has("scan");
  $("btnScanAll").innerHTML = h`${icon("scan")}<span>${scanning ? t("scan.busy") : t("scan.now")}</span>`;
  for (const el of document.querySelectorAll("[data-write]")) {
    const { action, value } = el.dataset;
    // Keep the active row button focusable while its optimistic change is pending.
    if (state.busy.has(`${action}-${value}`)) el.setAttribute("aria-disabled", "true");
    else el.removeAttribute("aria-disabled");
    el.disabled = !state.db || state.db.readOnly || state.busy.has(action) ||
      (el.id === "quickIntervalSelect" && state.busy.has("schedule")) ||
      (el.dataset.action === "scan" && Boolean(scanning));
  }
  if (state.modal?.saving) {
    sheet.querySelectorAll("button, input, select, textarea").forEach(el => { el.disabled = true; });
    sheet.setAttribute("aria-busy", "true");
  } else sheet.setAttribute("aria-busy", "false");
}

function renderResults() {
  if (!state.db) return;
  if (state.view === "feed") {
    const items = filterItems(state.db, state.filters);
    $("feedCount").textContent = t("deals.count", { count: items.length });
    $("showcaseList").innerHTML = feedResults(items);
  } else if (state.view === "claims") {
    const records = filterClaims(summarize(state.db, state.range), state.claimFilters);
    $("claimsCount").textContent = t("revenue.count", { count: records.length });
    $("claimsList").innerHTML = claimResults(records);
  }
}
function focusRow(row) {
  row.tabIndex = -1;
  row.focus();
}

// A full list render can remove both the focused control and a native dialog's opener.
function rememberFocus(root) {
  const target = document.activeElement;
  if (!root.contains(target)) return;
  const row = target.closest("[data-row]");
  const rowIndex = row ? [...root.querySelectorAll("[data-row]")].indexOf(row) : -1;
  const selection = target.type === "search" && [target.selectionStart, target.selectionEnd];
  return () => {
    if (target.isConnected) return;
    const { action, value, filter, index } = target.dataset;
    const href = target.getAttribute("href");
    const matches = [...root.querySelectorAll("[data-action], [data-filter], a[href]")].filter(el =>
      (filter && el.dataset.filter === filter) || (href && el.getAttribute("href") === href) ||
      (action && el.dataset.action === action && el.dataset.value === value && el.dataset.index === index));
    const replacement = target.id ? $(target.id) :
      matches.find(el => el.className === target.className) || matches[0];
    if (replacement && !replacement.disabled) {
      replacement.focus({ preventScroll: true });
      if (selection) replacement.setSelectionRange(...selection);
      return;
    }
    const rows = root.querySelectorAll("[data-row]");
    if (rowIndex >= 0 && rows.length) focusRow(rows[Math.min(rowIndex, rows.length - 1)]);
    else (root === sheet ? $("sheetTitle") : main).focus();
  };
}

function renderPage() {
  if (!state.db) return;
  clearTimeout(searchTimer);
  const restore = rememberFocus(main);
  const previousScroll = main.querySelector(".scope")?.scrollLeft || 0;
  if ($("nav").dataset.view !== state.view) {
    $("nav").innerHTML = navigationMarkup();
    $("nav").dataset.view = state.view;
  }
  main.innerHTML = state.view === "ledger" ? ledgerPage() : state.view === "claims" ? claimsPage() : feedPage();
  main.setAttribute("aria-busy", "false");
  renderResults();
  renderNotice();
  renderScan();
  const scope = main.querySelector(".scope");
  if (scope) scope.scrollLeft = previousScroll;
  restore?.();
}

function scheduleRefresh(delay = 180) {
  refreshQueued = true;
  clearTimeout(refreshTimer);
  refreshTimer = setTimeout(flushRefresh, delay);
}
function blockedRefresh() {
  return refreshing || sheet.open || lightbox.open || state.busy.size || document.activeElement?.type === "search";
}
function flushRefresh() {
  if (refreshQueued && !blockedRefresh()) refreshDashboard();
}
function scheduleExpiryCheck() {
  clearTimeout(expiryTimer);
  const now = Date.now();
  const deadline = state.db.items.reduce((next, it) => it.expiry.time > now ? Math.min(next, it.expiry.time) : next, Infinity);
  if (!Number.isFinite(deadline)) return;
  expiryTimer = setTimeout(() => {
    if (blockedRefresh()) scheduleRefresh();
    else {
      for (const item of state.db.items) item.expiry = expiryInfo(item, state.db.today);
      if (state.view === "feed") renderPage();
      scheduleExpiryCheck();
    }
  }, Math.min(2147483647, deadline - now + 100));
}
async function refreshDashboard() {
  if (blockedRefresh()) {
    refreshQueued = true;
    return;
  }
  refreshing = true;
  refreshQueued = false;
  const start = version;
  const scanAtStart = scanVersion;
  try {
    const payload = await api("/api/dashboard");
    if (version !== start || sheet.open || lightbox.open || document.activeElement?.type === "search") {
      refreshQueued = true;
      return;
    }
    if (typeof payload !== "object" || Array.isArray(payload)) throw new Error(t("notice.parse"));
    state.db = buildDashboard(payload);
    if (scanAtStart === scanVersion) state.scan = payload.scan_info || {};
    state.error = "";
    renderPage();
    scheduleExpiryCheck();
    return true;
  } catch (error) {
    state.error = error.message;
    if (!state.db) {
      main.setAttribute("aria-busy", "false");
      main.innerHTML = empty(t("notice.load"), state.error, action("refresh", t("general.reload"), "sync", "", "primary"));
    } else renderNotice();
  } finally {
    refreshing = false;
    if (refreshQueued && !blockedRefresh()) scheduleRefresh();
  }
}
function connectEvents() {
  if (!window.EventSource) {
    state.online = false;
    renderNotice();
    return;
  }
  const events = new EventSource("/api/events");
  events.onopen = () => {
    // The first dashboard request may predate the server-side subscription.
    // Reconcile that gap on initial connection as well as on reconnect.
    scheduleRefresh();
    state.online = true;
    renderScan();
    renderNotice();
  };
  events.onerror = () => {
    state.online = false;
    renderScan();
    renderNotice();
  };
  events.addEventListener("changed", () => scheduleRefresh());
  events.addEventListener("scan", event => {
    let scan;
    try { scan = JSON.parse(event.data); } catch { return; }
    if (!scan || typeof scan !== "object") return;
    const wasRunning = state.scan.running;
    state.scan = scan;
    scanVersion++;
    renderScan();
    if ((wasRunning && !scan.running) || ["done", "complete", "finished"].includes(scan.stage)) scheduleRefresh();
  });
}

function openSheet(name, title, body, record = null) {
  const alreadyOpen = sheet.open;
  const restoreOpener = alreadyOpen ? state.modal.restoreOpener : rememberFocus(main);
  const repaint = alreadyOpen && name === "detail" && state.modal.record === record;
  const restoreDetail = repaint && rememberFocus(sheet);
  const scrollTop = repaint && sheet.querySelector(".sheet-scroll").scrollTop;
  const toastNode = $("toast");
  document.body.append(toastNode);
  toastNode.hidden = true;
  state.modal = { name, record, saving: false, restoreOpener };
  sheet.dataset.kind = name;
  sheet.innerHTML = h`<header class="sheet-head"><h2 id="sheetTitle" tabindex="-1">${title}</h2>${iconButton("close", t("general.close"), "close")}</header>${body}`;
  if (!alreadyOpen) sheet.showModal();
  if (name === "profile") fillProfile(state.db.profile);
  if (name === "claim") previewClaim();
  if (["benefit", "promote"].includes(name)) showCycleFields();
  renderScan();
  if (repaint) sheet.querySelector(".sheet-scroll").scrollTop = scrollTop;
  if (restoreDetail) restoreDetail();
  else if (!lightbox.open) $("sheetTitle").focus({ preventScroll: true });
}
function closeSheet() {
  if (!sheet.open) return;
  document.body.append($("toast"));
  sheet.close();
  sheet.replaceChildren();
  const restore = state.modal?.restoreOpener;
  state.modal = null;
  restore?.();
  flushRefresh();
}
function openPhoto(item, index) {
  gallery = item.images;
  if (!gallery.length) return;
  imageIndex = index;
  displayPhoto();
  lightbox.showModal();
}
function displayPhoto() {
  document.body.append($("toast"));
  lightbox.innerHTML = h`<div class="photo-frame">
    <img alt="${t("deals.image", { n: imageIndex + 1 })}" referrerpolicy="no-referrer" src="${gallery[imageIndex]}">
    <div class="photo-nav">
      ${gallery.length > 1 && iconButton("previous", t("deals.prev"), "left")}
      <span class="num">${imageIndex + 1} / ${gallery.length}</span>
      ${gallery.length > 1 && iconButton("next", t("deals.next"), "right")}
      ${iconButton("close-photo", t("deals.close"), "close")}
    </div></div>`;
}
function movePhoto(step) {
  if (gallery.length < 2) return;
  imageIndex = (imageIndex + gallery.length + step) % gallery.length;
  displayPhoto();
  lightbox.querySelector(`[data-action="${step === 1 ? "next" : "previous"}"]`)?.focus();
}
async function copyPath(value) {
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    const node = document.createElement("textarea");
    node.className = "copy-buffer";
    node.value = value;
    (sheet.open ? sheet : document.body).append(node);
    const previous = document.activeElement;
    node.select();
    node.setSelectionRange(0, value.length);
    let success = false;
    try { success = document.execCommand("copy"); } catch {}
    node.remove();
    previous?.focus({ preventScroll: true });
    if (!success) {
      openSheet("copy", t("deals.copyHelp"), h`<div class="sheet-scroll"><textarea readonly rows="5" aria-label="${t("deals.path")}">${value}</textarea></div>`);
      sheet.querySelector("textarea").select();
      return;
    }
  }
  toast(t("deals.copied"));
}

function requireRecord(collection, id) {
  const row = state.db[collection].find(item => item.id != null && String(item.id) === id);
  if (!row) throw new Error(t("notice.changed"));
  return row;
}
const itemById = id => requireRecord("items", id);
const benefitById = id => requireRecord("recurring", id);
const claimById = id => requireRecord("claims", id);
const itemRoute = id => `/api/items/${encodeURIComponent(id)}`;
const benefitRoute = id => `/api/recurring/${encodeURIComponent(id)}`;
const claimRoute = id => `/api/claims/${encodeURIComponent(id)}`;

async function mutate(key, operation, reload = true) {
  if (state.db.readOnly) throw new Error(t("notice.readonly"));
  if (state.busy.has(key)) return;
  state.busy.add(key);
  version++;
  renderScan();
  try {
    await operation();
    if (reload) scheduleRefresh(60);
  } finally {
    state.busy.delete(key);
    renderScan();
    if (refreshQueued) scheduleRefresh();
  }
}
function repaintItem(item) {
  if (state.view === "feed") renderPage();
  if (state.modal?.name === "detail" && state.modal.record.id === item.id) openSheet("detail", t("deals.detail"), promoDetail(item), item);
}
function toggleRead(item) {
  return mutate(`read-${item.id}`, async () => {
    const before = item.read;
    item.read = !before;
    repaintItem(item);
    try {
      const result = await api(`${itemRoute(item.id)}/read`, "PUT", { read: item.read });
      if (typeof result.read !== "boolean") throw new Error(t("notice.read"));
      if (result.read !== item.read) {
        item.read = result.read;
        repaintItem(item);
      }
    } catch (error) {
      if (before === undefined) delete item.read;
      else item.read = before;
      repaintItem(item);
      throw error;
    }
  }, false);
}
function updatePeriod(history, period, done) {
  const periods = list(history);
  if (periods.includes(period) === done) return periods;
  return done ? [...periods, period] : periods.filter(p => p !== period);
}
function toggleBenefit(b) {
  return mutate(`toggle-${b.id}`, async () => {
    const before = b.claimed_periods;
    const period = state.db.periods[b.cycle || "monthly"];
    b.claimed_periods = updatePeriod(before, period, !claimed(b));
    renderPage();
    try {
      const result = await api(`${benefitRoute(b.id)}/toggle-claim`, "POST");
      const { benefit, claimed: done } = result;
      if (!benefit || typeof benefit !== "object" || Array.isArray(benefit) || typeof done !== "boolean") {
        throw new Error(t("notice.claim"));
      }
      // A partial response must not keep an optimistic change that the server reversed.
      const history = updatePeriod(benefit.claimed_periods ?? before, result.period || period, done);
      Object.assign(b, benefit, { claimed_periods: history });
      renderPage();
      toast(result.claimed ? t("recurring.mark") : t("recurring.unmark"));
    } catch (error) {
      if (before === undefined) delete b.claimed_periods;
      else b.claimed_periods = before;
      renderPage();
      throw error;
    }
  });
}
function openClaim(c = {}) {
  openSheet("claim", c.id ? t("claim.edit") : t("claim.log"), claimForm(c), c);
}
function openBenefit(b = {}) {
  openSheet("benefit", b.id ? t("recurring.editTitle") : t("recurring.addTitle"), benefitForm(b), b);
}
function openDelete(kind, id) {
  const metadata = {
    item: [itemRoute, itemById], benefit: [benefitRoute, benefitById], claim: [claimRoute, claimById],
  };
  const [route, lookup] = metadata[kind];
  const note = kind === "benefit" ? t("delete.history") :
    kind === "claim" ? t("delete.sync") : t("delete.retain");
  openSheet("delete", t("delete." + kind), formShell("delete", h`<h3>${lookup(id).title}</h3><p class="help">${note} ${t("delete.irreversible")}</p>`, t("delete.confirm")), route(id));
}
function finishClaim(response) {
  const sync = response.claim?.wealth_sync_status;
  closeSheet();
  toast(sync === "synced" ? t("sync.saved") : sync === "failed" ? t("sync.partial") : t("claim.saved"), sync === "failed");
}
async function submitSheet(form) {
  const modal = state.modal;
  if (!modal || modal.saving) return;
  if (modal.name === "filters") {
    Object.assign(state.filters, Object.fromEntries(new FormData(form)));
    normalizeScope();
    closeSheet();
    updateView();
    main.querySelector(".scope [aria-pressed=true]")?.scrollIntoView({ block: "nearest", inline: "nearest" });
    return;
  }
  const record = modal.record;
  modal.saving = true;
  form.querySelector(".form-error").textContent = "";
  const enabled = [...form.querySelectorAll("input:enabled, textarea:enabled, button:enabled, select:enabled")];
  try {
    await mutate("form", async () => {
      switch (modal.name) {
        case "claim": {
          const data = readClaim(record);
          finishClaim(await api(record.id ? claimRoute(record.id) : "/api/claims", record.id ? "PUT" : "POST", data));
          break;
        }
        case "settle":
          finishClaim(await api(`${claimRoute(record.id)}/settle`, "POST", { actual_income_yuan: numeric($("settleAmount").value) }));
          break;
        case "benefit":
          await api(record.id ? benefitRoute(record.id) : "/api/recurring", record.id ? "PUT" : "POST", readBenefit(record));
          closeSheet();
          toast(t("recurring.saved"));
          break;
        case "promote":
          await api(`${itemRoute(record.id)}/promote`, "POST", readBenefit(record, true));
          closeSheet();
          toast(t("deals.promoted"));
          break;
        case "delete":
          await api(record, "DELETE");
          closeSheet();
          toast(t("delete.done"));
          break;
        case "profile": {
          const response = await api("/api/profile", "PUT", readProfile(state.db.profile));
          closeSheet();
          toast(response.recompute ? t("notice.recompute", { count: response.recompute.total }) : t("notice.saved"));
          break;
        }
        case "import": {
          const text = textInput("ingestTextarea");
          if (!text) throw new Error(t("import.require"));
          const source = $("ingestSource").value;
          const data = { text, source, source_label: source === "qinfeng" ? "清风线报" : "手动投喂", split_messages: true };
          const result = await api("/api/ingest", "POST", data);
          $("ingestTextarea").value = "";
          $("ingestResultBox").textContent = t("import.result", {
            parsed: result.parsed_blocks, added: result.added_count, matched: numeric(result.matched) + numeric(result.maybe),
            filtered: result.filtered, dupes: result.skipped_dup,
          });
          const warnings = list(result.warnings);
          toast(warnings.length ? t("import.warning", { warning: warnings.map(explain).join(" · ") }) : t("import.done"), !!warnings.length);
          break;
        }
      }
    });
  } finally {
    if (state.modal === modal) {
      modal.saving = false;
      enabled.forEach(el => { el.disabled = false; });
      sheet.querySelector(".sheet-head button").disabled = false;
      renderScan();
    }
  }
}

function scanNow(source) {
  return mutate("scan", async () => {
    if (state.modal?.name === "scan") closeSheet();
    const result = await api(`/api/scan/${source}`, "POST");
    toast(t("scan.finished", { count: result.new_count ?? 0 }) + (list(result.errors).length ? t("scan.partial") : ""));
  });
}
function syncClaims() {
  return mutate("sync", async () => {
    toast(t("sync.saving"));
    const result = await api("/api/claims/sync-all", "POST");
    toast(t("sync.summary", { ok: result.synced, failed: result.failed }), !!result.failed);
  });
}
async function scheduleChange(select) {
  const prev = state.db.profile.scan_interval_minutes ?? 0;
  const value = Number(select.value);
  select.disabled = true;
  try {
    await mutate("schedule", async () => {
      const scanAtStart = scanVersion;
      const result = await api("/api/schedule", "POST", { interval_minutes: value });
      state.db.profile.scan_interval_minutes = value;
      if (result.scan_info && scanAtStart === scanVersion) state.scan = result.scan_info;
      toast(value ? t("scan.scheduled", { count: value }) : t("scan.paused"));
    });
  } catch (e) {
    select.value = String(prev);
    throw e;
  } finally {
    select.disabled = state.db.readOnly;
  }
}
function updateView() {
  state.limit = BATCH;
  renderPage();
}
function changeRange(value) {
  state.range = value;
  state.claimFilters.bank = "";
  updateView();
}
function normalizeScope() {
  if (["unheld_bank", "filtered"].includes(state.filters.scope) &&
      ["matched", "maybe"].includes(state.filters.status)) state.filters.status = "";
}
function resetFilters() {
  state.filters = { ...FILTERS, scope: state.filters.scope };
  updateView();
}
function navigate() {
  const view = location.hash.slice(1);
  state.view = ["ledger", "claims"].includes(view) ? view : "feed";
  if (lightbox.open) lightbox.close();
  if (sheet.open && !state.modal?.saving) closeSheet();
  if (state.db && !sheet.open) main.focus({ preventScroll: true });
  updateView();
  window.scrollTo(0, 0);
  if (searchAfterNavigation) {
    searchAfterNavigation = false;
    $("searchInput")?.focus();
  }
}
async function dispatch(button) {
  const { action: name, value } = button.dataset;
  if (name === "theme") return toggleTheme();
  if (name === "refresh") {
    if (state.modal?.name === "scan") closeSheet();
    if (await refreshDashboard()) toast(t("general.reloaded"));
    return;
  }
  if (!state.db || state.modal?.saving || button.disabled || button.getAttribute("aria-disabled") === "true") return;
  if (button.hasAttribute("data-write") && state.db.readOnly) return;
  switch (name) {
    case "scope":
      state.filters.scope = value;
      state.filters.bank = "";
      normalizeScope();
      updateView();
      main.querySelector(".scope [aria-pressed=true]")?.scrollIntoView({ block: "nearest", inline: "nearest" });
      break;
    case "bank":
      state.filters.bank = state.filters.bank === value ? "" : value;
      updateView();
      break;
    case "reset": resetFilters(); break;
    case "filters":
      openSheet("filters", t("filters.title"), formShell("filters", h`<div class="fields">${filterControls(true)}</div>`,
        t("filters.apply"), action("reset-drawer", t("filters.default"))));
      break;
    case "reset-drawer":
      closeSheet();
      resetFilters();
      break;
    case "more": {
      const firstNew = state.limit;
      state.limit += BATCH;
      renderPage();
      const row = main.querySelectorAll("[data-row]")[firstNew];
      if (row) focusRow(row);
      break;
    }
    case "keys": openSheet("keys", t("keys.title"), shortcuts()); break;
    case "close": closeSheet(); break;
    case "scan-settings": openSheet("scan", t("scan.title"), scanSettings()); break;
    case "scan": return scanNow(value);
    case "enrich-all": return mutate(name, async () => {
      toast(t("scan.images"));
      const result = await api("/api/items/enrich-missing", "POST");
      toast(t("scan.result", { total: result.checked, updated: result.enriched, images: result.new_images }));
    });
    case "recompute": return mutate(name, async () => {
      await api("/api/items/recompute", "POST");
      toast(t("scan.recomputed"));
    });
    case "detail": {
      const item = itemById(value);
      openSheet("detail", t("deals.detail"), promoDetail(item), item);
      if (!item.read && !state.db.readOnly) return toggleRead(item);
      break;
    }
    case "photo": return openPhoto(itemById(value), Number(button.dataset.index));
    case "close-photo": lightbox.close(); break;
    case "previous": movePhoto(-1); break;
    case "next": movePhoto(1); break;
    case "read": return toggleRead(itemById(value));
    case "copy-promo": return copyPath(itemById(value).suggested_path);
    case "copy-benefit": return copyPath(benefitById(value).claim_path);
    case "enrich": return mutate(`${name}-${value}`, async () => {
      const item = itemById(value);
      toast(t("scan.detail"));
      const result = await api(`${itemRoute(value)}/enrich`, "POST");
      if (result.item) {
        const updated = buildDashboard({ items: [result.item], today: state.db.today }).items[0];
        Object.assign(item, updated);
        repaintItem(item);
      }
      if (result.enriched === false) toast(t("scan.same"));
      else toast(result.new_images ? t("scan.added", { count: result.new_images }) : t("scan.updated"));
    });
    case "promote": {
      const item = itemById(value);
      const cycle = Object.hasOwn(CYCLES, item.recurrence) ? item.recurrence : "monthly";
      const prefill = { title: item.title, cycle, estimated_value: item.estimated_amount, claim_path: item.suggested_path };
      openSheet("promote", t("deals.promote"), benefitForm(prefill, true), item);
      break;
    }
    case "delete-item": openDelete("item", value); break;
    case "cycle": state.cycle = value; updateView(); break;
    case "todo-only": state.todoOnly = !state.todoOnly; updateView(); break;
    case "add-benefit": openBenefit(); break;
    case "edit-benefit": openBenefit(benefitById(value)); break;
    case "delete-benefit": openDelete("benefit", value); break;
    case "toggle": return toggleBenefit(benefitById(value));
    case "range": changeRange(value); break;
    case "claim-bank":
      state.claimFilters.bank = state.claimFilters.bank === value ? "" : value;
      updateView();
      break;
    case "claim-status": state.claimFilters.status = value; updateView(); break;
    case "reset-claims": state.claimFilters = { ...CLAIM_FILTERS }; updateView(); break;
    case "claim-item": openClaim(itemDefaults(itemById(value))); break;
    case "claim-benefit": openClaim(benefitDefaults(benefitById(value))); break;
    case "add-claim": openClaim(); break;
    case "edit-claim": openClaim(claimById(value)); break;
    case "delete-claim": openDelete("claim", value); break;
    case "settle": openSheet("settle", t("claim.settle"), settleForm(claimById(value)), claimById(value)); break;
    case "import": openSheet("import", t("import.title"), importForm()); break;
    case "inbox": return mutate(name, async () => {
      const modal = state.modal;
      const result = await api("/api/ingest/inbox", "POST");
      const message = result.files_scanned ? t("import.files", { files: result.files_scanned, added: result.added_count }) : explain(result.message) || t("import.empty");
      if (modal === state.modal) $("ingestResultBox").textContent = message;
      toast(message);
    });
    case "profile":
      openSheet("profile", t("settings.title"), new Markup($("profileTemplate").innerHTML));
      break;
    case "profile-tab": profileTab(value); break;
    case "add-card":
      $("cardsTableBody").insertAdjacentHTML("beforeend", String(cardFields()));
      $("cardsTableBody").lastElementChild.querySelector("input").focus();
      break;
    case "remove-card": {
      const row = button.closest(".bank-row");
      const next = row.nextElementSibling || row.previousElementSibling;
      row.remove();
      (next?.querySelector("input") || sheet.querySelector("[data-action=add-card]")).focus();
      break;
    }
    case "sync": return syncClaims();
    case "test-notify": return mutate(name, async () => {
      const res = await api("/api/notify/test", "POST");
      toast(res.ok ? t("notice.sent") : t("notice.error"), !res.ok);
    }, false);
    case "test-wealth": return mutate(name, async () => {
      const { base_url, username, password } = readWealth(state.db.profile);
      const res = await api("/api/wealth-sync/test", "POST", { base_url, username, password });
      toast(res.ok ? t("sync.ok") : t("sync.error"), !res.ok);
    }, false);
  }
}

function bindEvents() {
  document.addEventListener("click", event => {
    if (event.target.closest(".skip")) {
      event.preventDefault();
      main.focus();
      main.scrollIntoView({ block: "start" });
      return;
    }
    const button = event.target.closest("button[data-action]");
    if (button) dispatch(button).catch(showError);
    else if (event.target === lightbox) lightbox.close();
    else if (event.target === sheet && !state.modal?.saving && !sheet.querySelector("form")) {
      const box = sheet.getBoundingClientRect();
      if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) closeSheet();
    }
  });
  document.addEventListener("input", event => {
    const input = event.target;
    if (input.id === "searchInput" || input.id === "claimsSearchInput") {
      const filters = input.id === "searchInput" ? state.filters : state.claimFilters;
      filters.q = input.value;
      state.limit = BATCH;
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => {
        const restore = rememberFocus(main);
        renderResults();
        renderScan();
        restore?.();
      }, 120);
    }
    if (state.modal?.name === "claim") previewClaim();
  });
  document.addEventListener("change", event => {
    const input = event.target;
    if (input.id === "uiLanguage") changeLanguage(input.value);
    if (input.dataset.filter && !sheet.open) {
      state.filters[input.dataset.filter] = input.value;
      updateView();
    }
    if (input.dataset.filter === "scope" && state.modal?.name === "filters") {
      const choices = scopeChoices(input.value);
      const status = sheet.querySelector("[name=status]");
      sheet.querySelector("[name=bank]").innerHTML = h`${selectOptions(choices.bank, "")}`;
      status.innerHTML = h`${selectOptions(choices.status, status.value)}`;
    }
    if (input.id === "quickIntervalSelect") scheduleChange(input).catch(showError);
    if (input.id === "claimsMonthSelect") {
      if (input.value) changeRange(input.value === state.db.today.slice(0, 7) ? "month" : input.value);
      else if (!["week", "month"].includes(state.range)) input.value = state.range;
    }
    if (input.id === "benCycle") {
      $("benRefreshDay").value = "";
      showCycleFields();
    }
  });
  sheet.addEventListener("submit", event => {
    event.preventDefault();
    submitSheet(event.target).catch(showError);
  });
  sheet.addEventListener("invalid", event => {
    const section = event.target.closest("[data-panel]");
    if (section?.hidden) profileTab(section.dataset.panel);
  }, true);
  sheet.addEventListener("cancel", event => {
    event.preventDefault();
    if (!state.modal?.saving) closeSheet();
  });
  lightbox.addEventListener("close", () => {
    document.body.append($("toast"));
    lightbox.replaceChildren();
    gallery = [];
    flushRefresh();
  });
  document.addEventListener("error", event => {
    if (event.target.tagName !== "IMG") return;
    event.target.hidden = true;
    if (lightbox.contains(event.target)) toast(t("deals.imageError"), true);
  }, true);
  document.addEventListener("focusout", event => {
    if (event.target.type === "search") setTimeout(flushRefresh, 100);
  });
  document.addEventListener("keydown", event => {
    if (event.isComposing || event.altKey || event.ctrlKey || event.metaKey || !state.db) return;
    if (lightbox.open) {
      if (event.key === "ArrowLeft") movePhoto(-1);
      if (event.key === "ArrowRight") movePhoto(1);
      return;
    }
    if (sheet.open || event.target.closest("input, textarea, select, [contenteditable]")) return;
    if (event.key === "/") {
      event.preventDefault();
      if (state.view === "ledger") {
        searchAfterNavigation = true;
        location.hash = "feed";
      } else ($("searchInput") || $("claimsSearchInput"))?.focus();
    } else if (event.key === "?") openSheet("keys", t("keys.title"), shortcuts());
    else if (event.key.toLowerCase() === "n" && !state.db.readOnly) openClaim();
    else if (["1", "2", "3"].includes(event.key)) location.hash = ["feed", "ledger", "claims"][Number(event.key) - 1];
  });
  window.addEventListener("hashchange", navigate);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") scheduleRefresh();
  });
  window.addEventListener("online", () => scheduleRefresh());
}
function start() {
  document.documentElement.lang = locale;
  localize(document);
  applyTheme();
  renderScan();
  systemTheme.addEventListener("change", applyTheme);
  bindEvents();
  navigate();
  $("nav").innerHTML = navigationMarkup();
  $("nav").dataset.view = state.view;
  refreshDashboard();
  connectEvents();
}
start();
