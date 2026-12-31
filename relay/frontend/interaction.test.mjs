// Run with node --test interaction.test.mjs. No DOM package, network or real dashboard.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Script, createContext } from "node:vm";

const read = name => readFileSync(new URL("../../static/" + name, import.meta.url), "utf8");
const today = "2025-01-01";
const now = Date.parse(today + "T05:00:00Z");
class Clock extends Date {
  constructor(...args) { super(...(args.length ? args : [now])); }
  static now() { return now; }
}
const response = (data, status = 200) => ({ ok: status < 400, status, json: async () => data });
const tick = () => new Promise(resolve => setImmediate(resolve));
const ids = rows => Array.from(rows, item => item.id);
const failures = [];
let count = 0;
async function test(name, run) {
  count++;
  try { await run(); } catch { failures.push(name); }
}

// Only implement the DOM operations used by these event paths. Inspect rendered
// HTML separately. Layout, native tab order and modal containment require a browser.
async function boot(data = {}, preferences = new Map()) {
  const nodes = new Map(), timers = new Map(), requests = [], writes = [];
  let serial = 0, stream;
  let doc;
  class Element {
    dataset = {};
    classList = { toggle() {} };
    events = {};
    attributes = {};
    controls = [];
    rows = [];
    open = false;
    isConnected = true;
    constructor(id = "") { this.id = id; }
    addEventListener(name, fn) { this.events[name] = fn; }
    emit(name, event) { this.events[name](event); }
    setAttribute(name, value) { this.attributes[name] = String(value); }
    getAttribute(name) { return this.attributes[name] ?? null; }
    hasAttribute(name) { return name in this.attributes; }
    removeAttribute(name) { delete this.attributes[name]; }
    set innerHTML(value) { this.html = String(value); this.onRender?.(); }
    get innerHTML() { return this.html || ""; }
    contains(node) { return this === node || this.controls.includes(node); }
    closest(selector) { return selector === "[data-row]" ? this.row : null; }
    querySelectorAll(selector) { return selector === "[data-row]" ? this.rows : this.controls; }
    querySelector(selector) { return this.parts?.[selector] ?? null; }
    focus() { if (!this.disabled) doc.activeElement = this; }
    setSelectionRange(a, b) { this.selectionStart = a; this.selectionEnd = b; }
    showModal() { this.open = true; this.opener = doc.activeElement; }
    close() { this.open = false; if (this.opener?.isConnected) this.opener.focus(); }
    replaceChildren() { this.innerHTML = ""; }
    append() {}
    scrollIntoView() {}
  }
  function node(id) {
    if (!nodes.has(id)) nodes.set(id, new Element(id));
    return nodes.get(id);
  }
  function button(action, value = "", write = false) {
    const el = new Element();
    el.dataset = { action, value };
    if (write) {
      el.setAttribute("data-write", "");
      writes.push(el);
    }
    return el;
  }
  const main = node("main"), sheet = node("sheet");
  sheet.parts = { ".sheet-scroll": new Element(), ".sheet-head button": new Element() };
  doc = Object.assign(new Element(), {
    documentElement: node("html"), body: node("body"), activeElement: node("body"),
    getElementById: id => id === "searchInput" && !main.innerHTML.includes('id="searchInput"') ? null : node(id),
    querySelectorAll: selector => selector === "[data-write]" ? writes : [],
  });
  class Events extends Element { constructor() { super(); stream = this; } }
  const window = Object.assign(new Element(), { matchMedia: () => new Element(), scrollTo() {}, EventSource: Events });
  const location = { hash: "" };
  const mock = {
    clipboard: { async writeText(text) { mock.copied = text; } },
    reply: () => response({ today, ...data }),
    fetch(path, options) { requests.push({ path, method: options.method }); return mock.reply(); },
  };
  const context = createContext({
    document: doc, window, location, URL, Date: Clock, AbortController, navigator: { clipboard: mock.clipboard },
    localStorage: { getItem: k => preferences.get(k), setItem: (k, v) => preferences.set(k, v) },
    EventSource: Events, fetch: mock.fetch, FormData: class { constructor(form) { return Object.entries(form.fields); } },
    setTimeout(fn, delay) { timers.set(++serial, { fn, delay }); return serial; },
    clearTimeout(id) { timers.delete(id); },
  });
  for (const name of ["locale-zh-CN.js", "locale-en.js", "i18n.js", "radar.js", "views.js", "forms.js", "app.js"]) {
    new Script(read(name), { filename: name }).runInContext(context, { timeout: 1000 });
  }
  await tick();
  const api = new Script('({ state, dispatch, api, refreshDashboard, renderPage, renderScan, filterItems, ' +
    'scopeChoices, promoDetail, claimForm, fillProfile, showError, submitSheet, closeSheet, scheduleChange })').runInContext(context);
  assert.ok(api.state.db && !api.state.error);
  requests.length = 0;
  function fire(delay) {
    for (const [key, timer] of timers) {
      if (timer.delay === delay) { timers.delete(key); timer.fn(); }
    }
  }
  return { ...api, node, button, main, sheet, doc, mock, window, location, stream, requests, fire };
}

await test("空表与旧版空字段可打开三个页面和管理表单", async () => {
  const ui = await boot({ today: "invalid", periods: { daily: today },
    items: [null], claims: [null], recurring: [null], profile: { cards: [null], notify: null, llm: null, wealth_sync: null } });
  assert.equal(ui.state.db.today, today);
  assert.match(ui.node("showcaseList").innerHTML, /这里暂无线报/);
  ui.state.view = "ledger";
  ui.renderPage();
  assert.match(ui.main.innerHTML, /暂无该周期/);
  ui.state.view = "claims";
  ui.renderPage();
  assert.match(ui.node("claimsList").innerHTML, /本期暂无领取记录/);
  assert.doesNotMatch(ui.main.innerHTML, /NaN|undefined/);
  ui.fillProfile(ui.state.db.profile);
  assert.match(String(ui.claimForm({})), /claimTitle/);
});

await test("多词搜索、银行与平台、分类、金额、领取状态、时效组合筛选", async () => {
  const base = { category: "bank", title: "春日 ABC", suggested_path: "首页 领取", detected_regions: ["西区"],
    detected_banks: ["甲行"], detected_platforms: ["平台"], expires_at: today + "T12:00:00Z", estimated_amount: "12.50" };
  const { state, filterItems, scopeChoices } = await boot({ items: [
    { ...base, id: "yes" }, { ...base, id: "small", estimated_amount: 9 }, { ...base, id: "bad", estimated_amount: "未知" },
    { ...base, id: "past", expires_at: today + "T04:00:00Z" }, { ...base, id: "other", category: "vx" },
    { ...base, id: "logged" }, { ...base, id: "outside", verdict: "unheld" }, { ...base, id: "hidden", verdict: "filtered" },
  ], claims: [{ source_item_id: "logged", record_date: today, status: "pending" }] });
  for (const bank of ["平台", "甲行"]) {
    assert.deepEqual(ids(filterItems(state.db, { scope: "bank", q: " abc  西区 领取 ", bank,
      status: "unclaimed", amount: "10", expiry: "valid" })), ["yes"]);
  }
  assert.equal(state.db.counts.all, 6);
  assert.deepEqual(ids(filterItems(state.db, { scope: "filtered" })), ["hidden"]);
  assert.deepEqual(ids(filterItems(state.db, { scope: "unheld_bank" })), ["outside"]);
  assert.ok(!scopeChoices("filtered").status.matched && !scopeChoices("unheld_bank").status.maybe);
});

await test("搜索防抖重置分页，抽屉切换分类清除不适用的银行和状态", async () => {
  const ui = await boot({ items: [
    ...Array.from({ length: 31 }, (_, i) => ({ id: String(i), title: "活动" + i, detected_banks: ["甲行"] })),
    { id: "x", verdict: "filtered", detected_banks: ["乙行"] },
  ] });
  assert.equal(ui.node("showcaseList").innerHTML.match(/data-row=/g).length, 30);
  ui.main.rows = Array.from({ length: 31 }, () => ui.button("row"));
  await ui.dispatch(ui.button("more"));
  assert.equal(ui.doc.activeElement, ui.main.rows[30]);
  assert.equal(ui.node("showcaseList").innerHTML.match(/data-row=/g).length, 31);
  const search = ui.node("searchInput");
  search.value = "活动30";
  ui.doc.emit("input", { target: search });
  ui.fire(120);
  assert.equal(ui.state.limit, 30);
  assert.equal(ui.node("feedCount").textContent, "1 条");
  await ui.dispatch(ui.button("filters"));
  const status = ui.node("status"), bank = ui.node("bank");
  Object.assign(ui.sheet.parts, { "[name=status]": status, "[name=bank]": bank });
  status.value = "matched";
  ui.doc.emit("change", { target: { dataset: { filter: "scope" }, value: "filtered" } });
  assert.match(bank.innerHTML, /乙行/);
  assert.doesNotMatch(bank.innerHTML, /甲行/);
  assert.doesNotMatch(status.innerHTML, /已匹配|需核实/);
  await ui.submitSheet({ fields: { scope: "filtered", bank: "乙行", status: "" } });
  assert.equal(ui.state.filters.q, "活动30");
  assert.match(ui.node("showcaseList").innerHTML, /清除筛选/);
  await ui.dispatch(ui.button("reset"));
  assert.equal(ui.node("feedCount").textContent, "1 条");
});

await test("历史月份、机构、状态与多词搜索共同限定领取明细，空日期不生成月份选项", async () => {
  const entry = { title: "活动", note: "周末", bank_or_platform: "甲行", record_date: "2024-11-30", status: "pending" };
  const ui = await boot({ claims: [
    { ...entry, id: "yes" }, { ...entry, id: "wrong-date", record_date: today },
    { ...entry, id: "wrong-bank", bank_or_platform: "乙行" }, { ...entry, id: "wrong-status", status: "sold" },
    { ...entry, id: "wrong-note", note: "" }, { ...entry, id: "bad", record_date: "2024-02-31" },
    { ...entry, id: "missing", record_date: "" },
  ] });
  ui.state.view = "claims";
  ui.renderPage();
  assert.doesNotMatch(ui.main.innerHTML, /2024-02/);
  const month = ui.node("claimsMonthSelect");
  month.value = "2024-11";
  ui.doc.emit("change", { target: month });
  await ui.dispatch(ui.button("claim-bank", "甲行"));
  await ui.dispatch(ui.button("claim-status", "pending"));
  const search = ui.node("claimsSearchInput");
  search.value = "活动 周末";
  ui.doc.emit("input", { target: search });
  ui.fire(120);
  assert.equal(ui.node("claimsCount").textContent, "1 笔");
  assert.match(ui.node("claimsList").innerHTML, /data-row="yes"/);
});

await test("长标题、路径与来源按文本展示，详情保存完整路径和安全附图", async () => {
  const path = "甲".repeat(4096) + "<标记>";
  const ui = await boot({ items: [{ id: "x", title: "<标题>".repeat(100), suggested_path: path,
    url: "file:///mock", images: ["data:,mock", "https://example.invalid/mock.png"], also_seen: ["A&B"] }] });
  const detail = String(ui.promoDetail(ui.state.db.items[0]));
  assert.ok(detail.includes("甲".repeat(4096) + "&lt;标记&gt;"));
  assert.match(detail, /&lt;标题&gt;/);
  assert.match(detail, /A&amp;B/);
  assert.match(detail, /loading="lazy"/);
  assert.doesNotMatch(detail, /file:|data:,mock|<标题>|<标记>/);
});

await test("只读模式允许详情、筛选和日历，阻止快捷记账、扫描和写请求", async () => {
  const ui = await boot({ read_only: true, items: [{ id: "a", suggested_path: "路径" }] });
  const scan = ui.button("scan", "all", true);
  ui.renderScan();
  assert.equal(scan.disabled, true);
  await ui.dispatch(scan);
  await ui.dispatch(ui.button("detail", "a"));
  assert.match(ui.sheet.innerHTML, /data-action="copy-promo"/);
  await ui.dispatch(ui.button("copy-promo", "a"));
  assert.equal(ui.mock.copied, "路径");
  assert.equal(ui.state.db.items[0].read, undefined);
  ui.closeSheet();
  ui.doc.emit("keydown", { target: ui.main, key: "n" });
  assert.equal(ui.sheet.open, false);
  await assert.rejects(ui.api("/mock", "PUT"), /只读模式/);
  await ui.dispatch(ui.button("filters"));
  await ui.submitSheet({ fields: { status: "unread" } });
  assert.equal(ui.state.filters.status, "unread");
  ui.state.view = "ledger";
  ui.renderPage();
  assert.match(ui.main.innerHTML, /export\.ics" download/);
  assert.equal(ui.requests.length, 0);
});

await test("已读和打卡重复点击只发一次，错误或无效确认回滚并恢复可操作状态", async () => {
  for (const kind of ["read", "toggle"]) {
    const ui = await boot({ items: [{ id: "a", read: false }],
      recurring: [{ id: "a", claimed_periods: ["2024-12"] }] });
    const changed = () => kind === "read" ? ui.state.db.items[0].read :
      ui.state.db.recurring[0].claimed_periods.includes("2025-01");
    if (kind === "toggle") ui.state.view = "ledger";
    const trigger = ui.button(kind, "a", true);
    let release;
    ui.mock.reply = () => new Promise(resolve => { release = resolve; });
    const pending = ui.dispatch(trigger);
    assert.equal(changed(), true);
    assert.equal(trigger.getAttribute("aria-disabled"), "true");
    await ui.dispatch(trigger);
    assert.equal(ui.requests.length, 1);
    release(response({ detail: "模拟写入失败" }, 409));
    await assert.rejects(pending, /模拟写入失败/);
    assert.equal(changed(), false);
    assert.equal(trigger.getAttribute("aria-disabled"), null);
    ui.mock.reply = () => response({});
    await assert.rejects(ui.dispatch(trigger), /未确认/);
    assert.equal(changed(), false);
    assert.equal(ui.state.busy.size, 0);
    assert.deepEqual(Array.from(ui.state.db.recurring[0].claimed_periods), ["2024-12"]);
  }
});

await test("以服务器的已读和打卡确认结果为准，缺少历史数组时保留旧周期", async () => {
  const ui = await boot({ items: [{ id: "a", read: false }], recurring: [{ id: "b", claimed_periods: ["2024-12"] }] });
  ui.mock.reply = () => response({ id: "a", read: false });
  await ui.dispatch(ui.button("read", "a"));
  assert.equal(ui.state.db.items[0].read, false);
  ui.mock.reply = () => response({ benefit: { id: "b" }, claimed: false, period: "2025-01" });
  await ui.dispatch(ui.button("toggle", "b"));
  assert.deepEqual(Array.from(ui.state.db.recurring[0].claimed_periods), ["2024-12"]);
});

await test("只看未读时详情原行消失，关闭后聚焦下一条可见记录", async () => {
  const ui = await boot({ items: [{ id: "a" }, { id: "b" }] });
  ui.state.filters.status = "unread";
  const old = ui.button("detail", "a"), next = ui.node("next");
  old.row = ui.node("previous");
  ui.main.rows = [old.row, next];
  ui.main.controls = [old];
  old.focus();
  ui.main.onRender = () => {
    old.isConnected = false;
    ui.main.controls = [];
    ui.main.rows = [next];
  };
  ui.mock.reply = () => response({ read: true });
  await ui.dispatch(old);
  ui.closeSheet();
  assert.equal(ui.node("feedCount").textContent, "1 条");
  assert.equal(ui.doc.activeElement, next);
});

await test("自动已读重绘后关闭详情，焦点回到同一行的原操作", async () => {
  const ui = await boot({ items: [{ id: "a" }] });
  const old = ui.button("detail", "a"), title = ui.button("detail", "a"), replacement = ui.button("detail", "a");
  title.className = "item-title";
  old.className = replacement.className = "plain";
  ui.main.controls = [old];
  old.focus();
  ui.main.onRender = () => { old.isConnected = false; ui.main.controls = [title, replacement]; };
  ui.mock.reply = () => response({ read: true });
  await ui.dispatch(old);
  assert.equal(ui.doc.activeElement, ui.node("sheetTitle"));
  ui.sheet.emit("cancel", { preventDefault() {} });
  assert.equal(ui.doc.activeElement, replacement);
  assert.equal(ui.state.db.items[0].read, true);
});

await test("跳过导航不改变台账，打卡页按斜杠聚焦线报搜索，输入中禁用快捷键", async () => {
  const ui = await boot();
  ui.location.hash = "#ledger";
  ui.window.emit("hashchange");
  let stopped = false;
  ui.doc.emit("click", { target: { closest: s => s === ".skip" }, preventDefault() { stopped = true; } });
  assert.ok(stopped && ui.doc.activeElement === ui.main && ui.state.view === "ledger");
  ui.doc.emit("keydown", { key: "/", target: ui.main, preventDefault() {} });
  assert.equal(ui.location.hash, "feed");
  ui.location.hash = "#feed";
  ui.window.emit("hashchange");
  assert.equal(ui.doc.activeElement, ui.node("searchInput"));
  ui.doc.emit("keydown", { key: "n", target: { closest: () => true } });
  assert.equal(ui.sheet.open, false);
});

await test("弹窗或搜索编辑中合并更新，延迟刷新不提前报告成功", async () => {
  const ui = await boot();
  await ui.dispatch(ui.button("filters"));
  ui.stream.emit("changed");
  ui.stream.emit("changed");
  ui.fire(180);
  assert.equal(ui.requests.length, 0);
  ui.closeSheet();
  await tick();
  assert.equal(ui.requests.length, 1);
  const input = ui.node("searchInput");
  input.type = "search";
  input.focus();
  await ui.dispatch(ui.button("refresh"));
  assert.notEqual(ui.node("toast").textContent, "数据已刷新");
  ui.doc.body.focus();
  ui.doc.emit("focusout", { target: input });
  ui.fire(100);
  await tick();
  assert.equal(ui.requests.length, 2);
});

await test("刷新失败保留列表，表单错误可聚焦，扫描间隔写入失败复原", async () => {
  const ui = await boot({ items: [{ id: "x" }], profile: { scan_interval_minutes: 15 } });
  const original = ui.state.db;
  ui.mock.reply = () => response({ detail: "模拟失败<提示>" }, 503);
  await ui.refreshDashboard();
  assert.equal(ui.state.db, original);
  assert.match(ui.node("notice").innerHTML, /模拟失败&lt;提示&gt;/);
  const interval = ui.node("quickIntervalSelect");
  interval.value = "30";
  await assert.rejects(ui.scheduleChange(interval), /模拟失败/);
  assert.equal(interval.value, "15");
  assert.equal(interval.disabled, false);
  await ui.dispatch(ui.button("import"));
  const error = ui.node("error");
  const form = ui.node("form");
  form.parts = ui.sheet.parts;
  form.parts[".form-error"] = error;
  ui.node("ingestTextarea").value = "示例活动";
  await ui.submitSheet(form).catch(ui.showError);
  assert.equal(ui.node("ingestTextarea").value, "示例活动");
  assert.equal(ui.doc.activeElement, error);
  assert.equal(error.textContent, "模拟失败<提示>");
  assert.ok(ui.sheet.open && !ui.state.modal.saving);
});

await test("首次订阅与断线重连都补读订阅前的变更，编辑期间仅排队", async () => {
  const ui = await boot();
  ui.mock.reply = () => response({today, items:[{id:"after-open"}]});
  ui.stream.onopen();
  ui.fire(180);
  await tick();
  assert.deepEqual(ids(ui.state.db.items), ["after-open"]);
  await ui.dispatch(ui.button("filters"));
  ui.stream.onerror();
  ui.stream.onopen();
  ui.fire(180);
  assert.equal(ui.requests.length, 1);
  ui.closeSheet();
  await tick();
  assert.equal(ui.requests.length, 2);
});

await test("补抓无更新时不能把已有图片当作本次新增", async () => {
  const item = {id:"a", title:"模拟", images:["https://example.invalid/old"]};
  const ui = await boot({items:[item]});
  ui.mock.reply = () => response({item,images_count:1,enriched:false,new_images:0});
  await ui.dispatch(ui.button("enrich","a",true));
  assert.match(ui.node("toast").textContent, /未获取到新内容/);
});

await test("保存间隔时迟到的响应不能覆盖较新的实时扫描状态", async () => {
  const ui = await boot();
  let finish;
  ui.mock.reply = () => new Promise(resolve => {finish=resolve});
  const select = ui.node("quickIntervalSelect");
  select.value = "15";
  const pending = ui.scheduleChange(select);
  ui.stream.emit("scan", {data:JSON.stringify({stage:"抓取中",running:true})});
  finish(response({scan_info:{stage:"抓取完成",running:false}}));
  await pending;
  assert.equal(ui.state.scan.running,true);
  assert.equal(ui.state.db.profile.scan_interval_minutes,15);
});

await test("内联脚本语法、页面入口、主题、引用策略和设置选项", () => {
  const html = read("index.html");
  const scripts = [...html.matchAll(/<script>([\s\S]*?)<\/script>/g)];
  assert.equal(scripts.length, 1);
  new Script(scripts[0][1]);
  assert.match(html, /name="referrer" content="no-referrer"/);
  assert.match(html, /value="wxpusher"/);
  assert.doesNotMatch(html, /\son(?:click|input|change|load|error)=/i);
  for (const name of ["locale-zh-CN.js", "locale-en.js", "i18n.js", "radar.js", "views.js", "forms.js", "app.js", "styles.css"]) {
    assert.ok(html.includes("/static/" + name + "?v="));
  }
});

await test("Language switching keeps drafts, filters and read-only permissions without a write", async () => {
  const preferences = new Map();
  const ui = await boot({ read_only: true }, preferences);
  await ui.dispatch(ui.button("profile"));
  ui.node("profLivingRegions").value = "示例地区";
  ui.state.filters.q = "draft";
  const input = ui.node("uiLanguage");
  input.value = "en";
  ui.doc.emit("change", { target: input });
  assert.equal(ui.doc.documentElement.lang, "en");
  assert.equal(ui.node("profLivingRegions").value, "示例地区");
  assert.equal(ui.node("profileFields").disabled, true);
  assert.equal(ui.state.filters.q, "draft");
  assert.equal(ui.requests.length, 0);
  assert.deepEqual([...preferences.entries()], [["promo_radar_locale", "en"]]);
  const next = await boot({}, preferences);
  assert.match(next.node("nav").innerHTML, /Earnings Ledger/);
  input.value = "zh-CN";
  ui.doc.emit("change", { target: input });
  assert.match(ui.node("nav").innerHTML, /收益台账/);
});

for (const name of failures) console.error("FAIL " + name);
console.log("interaction: " + count + " cases, " + (count - failures.length) + " passed, " + failures.length + " failed");
if (failures.length) process.exitCode = 1;
