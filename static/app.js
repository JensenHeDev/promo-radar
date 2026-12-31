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

function applyTheme() {
  const labels = { system: "跟随系统", light: "浅色", dark: "深色" };
  const icons = { system: "monitor", light: "sun", dark: "moon" };
  const button = $("btnThemeToggle");
  button.innerHTML = icon(icons[theme]);
  button.title = `当前${labels[theme]}，切换主题`;
  button.setAttribute("aria-label", button.title);
  document.documentElement.dataset.theme = theme === "system" ? (systemTheme.matches ? "dark" : "light") : theme;
}
function toggleTheme() {
  theme = themes[(themes.indexOf(theme) + 1) % themes.length];
  try { localStorage.setItem(themeKey, theme); } catch {}
  applyTheme();
  toast(`主题已切换为${{ system: "跟随系统", light: "浅色", dark: "深色" }[theme]}`);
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
  const message = error.message || "操作失败，请重试";
  const banner = sheet.querySelector(".form-error");
  if (sheet.open && banner) {
    banner.textContent = message;
    banner.tabIndex = -1;
    banner.focus();
    banner.scrollIntoView({ block: "nearest" });
  } else toast(message, true);
}

async function api(path, method = "GET", data) {
  if (method !== "GET" && (!state.db || state.db.readOnly)) throw new Error("当前设备为只读模式");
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
    if (!response.ok) throw new Error(result?.detail || `请求失败（${response.status}）`);
    if (!result) throw new Error("服务返回的数据无法解析");
    return result;
  } catch (error) {
    if (error.name === "AbortError") throw new Error("请求超时，请刷新数据核对结果");
    if (error instanceof TypeError) throw new Error("无法连接服务，请检查网络后重试");
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

function renderNotice() {
  const note = state.error || (!state.online ? "实时更新已断开，可手动刷新数据。" : "");
  $("notice").innerHTML = h`
    ${state.db?.readOnly && h`<p>${icon("info")}只读模式 · 可查看、筛选、复制和导出日历</p>`}
    ${note && h`<p class="warn">${icon("info")}${note}${action("refresh", "重试", "sync", "", "plain")}</p>`}`;
}
function renderScan() {
  const status = $("scanStatusText");
  status.disabled = !state.db;
  status.classList.toggle("running", Boolean(state.scan.running || state.busy.has("scan")));
  status.classList.toggle("problem", !state.online || list(state.scan.errors).length > 0);
  const label = !state.db ? "正在连接" : !state.online ? "更新中断" : scanLabel(state.scan);
  status.title = `扫描设置 · ${label}`;
  status.setAttribute("aria-label", status.title);
  status.innerHTML = h`<i></i><span>${label}</span>${icon("settings")}`;
  const scanning = state.scan.running || state.busy.has("scan");
  $("btnScanAll").innerHTML = h`${icon("scan")}<span>${scanning ? "扫描中" : "立即扫描"}</span>`;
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
    $("feedCount").textContent = `${items.length} 条`;
    $("showcaseList").innerHTML = feedResults(items);
  } else if (state.view === "claims") {
    const records = filterClaims(summarize(state.db, state.range), state.claimFilters);
    $("claimsCount").textContent = `${records.length} 笔`;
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
    if (typeof payload !== "object" || Array.isArray(payload)) throw new Error("服务返回的数据无法解析");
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
      main.innerHTML = empty("无法载入优惠雷达", state.error, action("refresh", "重新加载", "sync", "", "primary"));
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
  sheet.innerHTML = h`<header class="sheet-head"><h2 id="sheetTitle" tabindex="-1">${title}</h2>${iconButton("close", "关闭", "close")}</header>${body}`;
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
    <img alt="活动附图 ${imageIndex + 1}" referrerpolicy="no-referrer" src="${gallery[imageIndex]}">
    <div class="photo-nav">
      ${gallery.length > 1 && iconButton("previous", "上一张", "left")}
      <span class="num">${imageIndex + 1} / ${gallery.length}</span>
      ${gallery.length > 1 && iconButton("next", "下一张", "right")}
      ${iconButton("close-photo", "关闭图片", "close")}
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
      openSheet("copy", "请长按或全选复制", h`<div class="sheet-scroll"><textarea readonly rows="5" aria-label="领取路径">${value}</textarea></div>`);
      sheet.querySelector("textarea").select();
      return;
    }
  }
  toast("已复制领取路径");
}

function requireRecord(collection, id) {
  const row = state.db[collection].find(item => item.id != null && String(item.id) === id);
  if (!row) throw new Error("记录已变更，请刷新数据");
  return row;
}
const itemById = id => requireRecord("items", id);
const benefitById = id => requireRecord("recurring", id);
const claimById = id => requireRecord("claims", id);
const itemRoute = id => `/api/items/${encodeURIComponent(id)}`;
const benefitRoute = id => `/api/recurring/${encodeURIComponent(id)}`;
const claimRoute = id => `/api/claims/${encodeURIComponent(id)}`;

async function mutate(key, operation, reload = true) {
  if (state.db.readOnly) throw new Error("当前设备为只读模式");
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
  if (state.modal?.name === "detail" && state.modal.record.id === item.id) openSheet("detail", "线报详情", promoDetail(item), item);
}
function toggleRead(item) {
  return mutate(`read-${item.id}`, async () => {
    const before = item.read;
    item.read = !before;
    repaintItem(item);
    try {
      const result = await api(`${itemRoute(item.id)}/read`, "PUT", { read: item.read });
      if (typeof result.read !== "boolean") throw new Error("未确认已读状态，请刷新后重试");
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
        throw new Error("未确认打卡状态，请刷新后重试");
      }
      // A partial response must not keep an optimistic change that the server reversed.
      const history = updatePeriod(benefit.claimed_periods ?? before, result.period || period, done);
      Object.assign(b, benefit, { claimed_periods: history });
      renderPage();
      toast(result.claimed ? "本期已打卡，实际收益可另记一笔" : "已撤销本期打卡");
    } catch (error) {
      if (before === undefined) delete b.claimed_periods;
      else b.claimed_periods = before;
      renderPage();
      throw error;
    }
  });
}
function openClaim(c = {}) {
  openSheet("claim", c.id ? "编辑领取记录" : "记一笔", claimForm(c), c);
}
function openBenefit(b = {}) {
  openSheet("benefit", b.id ? "编辑打卡活动" : "新增打卡活动", benefitForm(b), b);
}
function openDelete(kind, id) {
  const metadata = {
    item: ["线报", itemRoute, itemById], benefit: ["打卡活动", benefitRoute, benefitById], claim: ["领取记录", claimRoute, claimById],
  };
  const [noun, route, lookup] = metadata[kind];
  const note = kind === "benefit" ? "同时移除该活动的打卡历史，已记账的收益保留。" :
    kind === "claim" ? "收益统计将随之更新，已开启的自动同步也会执行删除。" : "已保存的领取记录和打卡活动会保留。";
  openSheet("delete", `删除${noun}？`, formShell("delete", h`<h3>${lookup(id).title}</h3><p class="help">${note}删除后无法恢复。</p>`, "确认删除"), route(id));
}
function finishClaim(response) {
  const sync = response.claim?.wealth_sync_status;
  closeSheet();
  toast(sync === "synced" ? "记录已保存并同步" : sync === "failed" ? "记录已保存，云端同步失败" : "领取记录已保存", sync === "failed");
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
          toast("打卡活动已保存");
          break;
        case "promote":
          await api(`${itemRoute(record.id)}/promote`, "POST", readBenefit(record, true));
          closeSheet();
          toast("已加入周期打卡");
          break;
        case "delete":
          await api(record, "DELETE");
          closeSheet();
          toast("已删除");
          break;
        case "profile": {
          const response = await api("/api/profile", "PUT", readProfile(state.db.profile));
          closeSheet();
          toast(response.recompute ? `已保存设置，重新匹配 ${response.recompute.total} 条线报` : "已保存设置");
          break;
        }
        case "import": {
          const text = textInput("ingestTextarea");
          if (!text) throw new Error("请粘贴线报内容");
          const source = $("ingestSource").value;
          const data = { text, source, source_label: source === "qinfeng" ? "清风线报" : "手动投喂", split_messages: true };
          const result = await api("/api/ingest", "POST", data);
          $("ingestTextarea").value = "";
          $("ingestResultBox").textContent = `解析 ${result.parsed_blocks} 条，新增 ${result.added_count} 条，匹配或待核实 ${numeric(result.matched) + numeric(result.maybe)} 条，过滤 ${result.filtered} 条，跳过重复 ${result.skipped_dup} 条。`;
          const warnings = list(result.warnings);
          toast(warnings.length ? "已导入，" + warnings.join("，") : "导入完成", !!warnings.length);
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
    toast(`扫描完成，新增 ${result.new_count ?? 0} 条线报${list(result.errors).length ? "，部分来源异常" : ""}`);
  });
}
function syncClaims() {
  return mutate("sync", async () => {
    toast("正在同步未同步记录…");
    const result = await api("/api/claims/sync-all", "POST");
    toast(`同步成功 ${result.synced} 笔，失败 ${result.failed} 笔`, !!result.failed);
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
      toast(value ? `已设为每 ${value} 分钟扫描` : "自动扫描已暂停");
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
    if (await refreshDashboard()) toast("数据已刷新");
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
      openSheet("filters", "筛选与排序", formShell("filters", h`<div class="fields">${filterControls(true)}</div>`,
        "应用筛选", action("reset-drawer", "重置")));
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
    case "keys": openSheet("keys", "快捷键", shortcuts()); break;
    case "close": closeSheet(); break;
    case "scan-settings": openSheet("scan", "扫描与维护", scanSettings()); break;
    case "scan": return scanNow(value);
    case "enrich-all": return mutate(name, async () => {
      toast("正在补全缺失图片…");
      const result = await api("/api/items/enrich-missing", "POST");
      toast(`检查 ${result.checked} 条，补全 ${result.enriched} 条，新增 ${result.new_images} 张图片`);
    });
    case "recompute": return mutate(name, async () => {
      await api("/api/items/recompute", "POST");
      toast("已按卡包规则重新匹配");
    });
    case "detail": {
      const item = itemById(value);
      openSheet("detail", "线报详情", promoDetail(item), item);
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
      toast("正在补抓详情…");
      const result = await api(`${itemRoute(value)}/enrich`, "POST");
      if (result.item) {
        const updated = buildDashboard({ items: [result.item], today: state.db.today }).items[0];
        Object.assign(item, updated);
        repaintItem(item);
      }
      if (result.enriched === false) toast("未获取到新内容，可稍后重试");
      else toast(result.new_images ? `已补全详情，新增 ${result.new_images} 张图片` : "已更新详情");
    });
    case "promote": {
      const item = itemById(value);
      const cycle = Object.hasOwn(CYCLES, item.recurrence) ? item.recurrence : "monthly";
      const prefill = { title: item.title, cycle, estimated_value: item.estimated_amount, claim_path: item.suggested_path };
      openSheet("promote", "加入周期打卡", benefitForm(prefill, true), item);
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
    case "settle": openSheet("settle", "核销领取记录", settleForm(claimById(value)), claimById(value)); break;
    case "import": openSheet("import", "导入线报", importForm()); break;
    case "inbox": return mutate(name, async () => {
      const modal = state.modal;
      const result = await api("/api/ingest/inbox", "POST");
      const message = result.files_scanned ? `扫描 ${result.files_scanned} 个文件，新增 ${result.added_count} 条` : result.message || "没有待导入文件";
      if (modal === state.modal) $("ingestResultBox").textContent = message;
      toast(message);
    });
    case "profile":
      openSheet("profile", "管理与设置", new Markup($("profileTemplate").innerHTML));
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
      toast(res.ok ? "测试通知已发送" : "推送失败，请检查已保存的设置", !res.ok);
    }, false);
    case "test-wealth": return mutate(name, async () => {
      const { base_url, username, password } = readWealth(state.db.profile);
      const res = await api("/api/wealth-sync/test", "POST", { base_url, username, password });
      toast(res.ok ? "云端连接成功" : "连接失败，请检查云端地址与账号设置", !res.ok);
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
    if (lightbox.contains(event.target)) toast("图片无法加载", true);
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
    } else if (event.key === "?") openSheet("keys", "快捷键", shortcuts());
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
  applyTheme();
  systemTheme.addEventListener("change", applyTheme);
  bindEvents();
  navigate();
  $("nav").innerHTML = navigationMarkup();
  $("nav").dataset.view = state.view;
  refreshDashboard();
  connectEvents();
}
start();
