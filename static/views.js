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
  return safe && h`<a class="button plain" href="${safe}" target="_blank" rel="noopener noreferrer">${icon("link")}原帖</a>`;
}
function empty(title, note, actions = "") {
  return h`<section class="empty surface">${icon("radar")}<h3>${title}</h3><p>${note}</p>${actions}</section>`;
}
function more(count) {
  return count > state.limit && action("more", `再显示 ${Math.min(BATCH, count - state.limit)} 条 · 余 ${count - state.limit} 条`, "plus", "", "load-more");
}
function pageHeading(title, detail, buttons) {
  return h`<div class="page-head split"><div><h1>${title}</h1><span class="caption">${detail}</span></div><div class="actions">${buttons}</div></div>`;
}

function navigationMarkup() {
  const links = [["feed", "radar", "线报"], ["ledger", "calendar", "周期打卡"], ["claims", "wallet", "收益台账"]];
  return h`${links.map(([key, glyph, title]) => h`<a href="#${key}" ${state.view === key && h`aria-current="page"`}>${icon(glyph)}${title}</a>`)}
    <button type="button" data-action="profile" id="btnOpenManage">${icon("settings")}管理</button>`;
}

function scanLabel(info) {
  if (info.running) return info.stage ? `扫描中 · ${info.stage}` : "正在扫描";
  if (info.owner === "windows_task") return "系统计划任务";
  if (info.next_scan_at) return `${info.is_night_mode ? "夜间" : "下次"} ${info.next_scan_at}`;
  if (info.last_scan_at) return `上次 ${String(info.last_scan_at).slice(11, 16) || info.last_scan_at}`;
  return "尚未扫描";
}

const FILTER_CHOICES = {
  status: { "": "全部状态", matched: "已匹配", maybe: "需核实", unread: "未读", read: "已读", unclaimed: "未领", claimed: "已领" },
  amount: { "": "不限金额", "1": "≥ ¥1", "5": "≥ ¥5", "10": "≥ ¥10", "20": "≥ ¥20", "50": "≥ ¥50", "100": "≥ ¥100" },
  expiry: { "": "全部时效", soon: "今起三天内截止", valid: "未到期", expired: "已过期", unknown: "时间未知" },
  order: { new: "最新优先", amount: "金额优先", expiry: "临期优先" },
};
const filterLabels = { bank: "银行或平台", status: "线报状态", amount: "可得金额", expiry: "截止时间", order: "排序方式" };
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
  return { bank: Object.fromEntries([["", "全部银行"], ...banks.map(b => [b, b])]), status };
}
function filterControls(drawer = false) {
  const { filters } = state;
  const choices = { ...(drawer ? { scope: SCOPES } : {}), ...scopeChoices(filters.scope, filters.bank),
    amount: FILTER_CHOICES.amount, expiry: FILTER_CHOICES.expiry, order: FILTER_CHOICES.order };
  return Object.entries(choices).map(([key, values]) => h`<label>
    <span class="${!drawer ? "sr-only" : ""}">${filterLabels[key] || "线报分类"}</span>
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
  const extras = filters.scope === "unheld_bank" && db.unheld.length ? h`<div class="bank-chips rail" aria-label="办卡参考">
    ${db.unheld.map(b => choice("bank", b.bank, `${b.bank} ${b.count} 条 · 约 ${money(b.total_amount)}`, filters.bank === b.bank))}</div>` : "";
  return h`<div class="workspace">
    <section class="stream">
      ${pageHeading("优惠线报", h`<span id="feedCount" aria-live="polite"></span>`, [
        action("import", "导入", "import", "", "", true), action("enrich-all", "补全缺图", "image", "", "desktop-only", true),
      ])}
      <div class="toolbar surface">
        <div class="scope rail" role="group" aria-label="线报分类">${scopes}</div>
        <div class="filters">
          ${searchField("searchInput", "搜索标题、地区、领取路径", filters.q)}
          <div class="desktop-filters">${filterControls()}</div>
          ${action("filters", `筛选${filterCount() ? ` · ${filterCount()}` : ""}`, "filter", "", "mobile-filter")}
          ${filterCount() > 0 && iconButton("reset", "重置筛选", "close", "")}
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
    if (state.filters.q || filterCount()) return empty("没有符合条件的线报", "可尝试其他关键词或扩大筛选范围。", action("reset", "清除筛选", "sync"));
    return empty("这里暂无线报", state.db.readOnly ? "收到新线报后，这里会自动更新。" : "扫描最新活动，或导入复制的线报文字。",
      !state.db.readOnly && action("scan", "立即扫描", "scan", "all", "primary", true));
  }
  return h`${items.slice(0, state.limit).map(item => promoCard(item))}${more(items.length)}`;
}

function verdict(item) {
  if (item.scope === "filtered") return h`<span class="tag muted">已过滤</span>`;
  if (item.scope === "unheld_bank") return h`<span class="tag amber">${item.unheld_reason_tag || "未持卡"}</span>`;
  return item.verdict === "matched" ? h`<span class="tag mint">${icon("check")}已匹配</span>` : h`<span class="tag amber">需核实</span>`;
}
function expires(item) {
  const { text, status } = item.expiry;
  return h`<span class="expiry ${status}">${icon("clock")}${text}</span>`;
}
function valueText(item) {
  return item.estimated_amount == null ? h`<span class="unknown">金额待核实</span>` : h`<strong class="num amount">${money(item.estimated_amount)}</strong>`;
}
function cardMeta(item) {
  const cards = list(item.matched_cards);
  const regions = list(item.detected_regions);
  return unique([...(cards.length ? cards : [...item.banks, ...regions]), ...list(item.sub_tags)]).join(" · ");
}
function claimTag(item) {
  const claim = state.db.claimsByItem.get(item.id);
  if (!claim) return "";
  if (claim.status === "pending") return h`<span class="tag amber">待核销 ${money(claim.face_value_yuan)}</span>`;
  if (claim.status === "expired") return h`<span class="tag muted">已作废</span>`;
  return h`<span class="tag mint">已领 ${cash(net(claim))}</span>`;
}
function images(item, detail = false) {
  if (!item.images.length) return "";
  return h`<div class="${detail ? "gallery" : "thumb"}">${item.images.slice(0, detail ? item.images.length : 1).map((url, index) =>
    h`<button type="button" data-action="photo" data-value="${item.id}" data-index="${index}" aria-label="放大第 ${index + 1} 张图">
      ${icon("image")}<img src="${url}" alt="活动附图 ${index + 1}" loading="lazy" decoding="async" referrerpolicy="no-referrer">
      ${!detail && item.images.length > 1 && h`<span>${item.images.length} 张</span>`}
    </button>`)}</div>`;
}
function pathLine(path, id, kind = "promo") {
  return path && h`<div class="path-line">${icon("pin")}<span>${path}</span>${action(`copy-${kind}`, "复制路径", "copy", id, "plain")}</div>`;
}
function logClaimAction(item) {
  if (item.scope === "filtered") return "";
  return action("claim-item", state.db.claimsByItem.has(item.id) ? "再记一笔" : "记一笔", "plus", item.id, "soft", true);
}
function promoCard(item) {
  const dim = item.read || state.db.claimsByItem.has(item.id) || item.expiry.status === "expired";
  const warnings = list(item.warnings);
  const reason = warnings[0] || list(item.reasons)[0] || "";
  const source = itemSources(item);
  const time = item.published_at || item.fetched_at || "";
  return h`<article class="promo surface ${dim ? "seen" : ""}" data-row="${item.id}">
    <div class="offer-top">
      <div class="tags">${verdict(item)}${claimTag(item)}${expires(item)}
        ${item.read && h`<span class="caption">已读</span>`}
      </div>
      ${valueText(item)}
    </div>
    <div class="offer-body">
      <div>
        <h2><button type="button" class="item-title" data-action="detail" data-value="${item.id}">${item.title || "未命名线报"}</button></h2>
        ${cardMeta(item) && h`<p class="card-meta">${icon("card")}<span>${cardMeta(item)}</span></p>`}
        ${reason && h`<p class="reason ${warnings.length ? "warn" : ""}">${reason}</p>`}
      </div>
      ${images(item)}
    </div>
    ${pathLine(item.suggested_path, item.id)}
    <div class="split card-foot">
      <span class="origin">${source}${source && time ? " · " : ""}${String(time).replace("T", " ").slice(0, 16)}</span>
      <div class="actions">
        ${iconButton("read", item.read ? "标为未读" : "标为已读", item.read ? "mail" : "check", item.id, true)}
        ${action("detail", "详情", "", item.id, "plain")}
        ${logClaimAction(item)}
      </div>
    </div>
  </article>`;
}

function promoDetail(item) {
  const reasons = list(item.reasons);
  const warns = list(item.warnings);
  const groups = [
    ["来源", itemSources(item)], ["发布时间", item.published_at], ["采集时间", item.fetched_at],
    ["银行 / 平台", unique([...item.banks, ...list(item.detected_platforms)]).join("、")],
    ["适用地区", list(item.detected_regions).join("、")], ["匹配卡种", list(item.matched_cards).join("、")],
    ["截止时间", item.expires_at ? String(item.expires_at).replace("T", " ") : ""],
    [item.scope === "filtered" ? "过滤依据" : "判断依据", reasons.join("；")],
    ["需要核实", warns.join("；")],
  ];
  return h`<div class="sheet-scroll detail">
    <div class="offer-top"><div class="tags">${verdict(item)}${claimTag(item)}${expires(item)}</div>${valueText(item)}</div>
    <h2>${item.title || "未命名线报"}</h2>
    ${pathLine(item.suggested_path, item.id)}
    <dl>${groups.filter(([, v]) => v).map(([k, v]) => h`<dt>${k}</dt><dd class="${k === "需要核实" ? "warn" : ""}">${v}</dd>`)}</dl>
    ${item.body && item.body !== item.title && h`<h3>活动原文</h3><p class="prose">${item.body}</p>`}
    ${images(item, true)}
    <div class="actions">
      ${original(item.url)}
      ${item.url && action("enrich", "补抓详情与图片", "image", item.id, "", true)}
      ${item.scope !== "filtered" && (item.promoted_to_recurring ? h`<span class="tag mint">已加入打卡</span>` :
        action("promote", "加入周期打卡", "pin", item.id, "", true))}
    </div>
  </div>
  <footer class="sheet-actions">${action("delete-item", "删除", "trash", item.id, "danger plain", true)}
    ${action("read", item.read ? "标为未读" : "标为已读", "mail", item.id, "", true)}${logClaimAction(item)}</footer>`;
}

function rangeToggle(range) {
  return h`<div class="switches range" role="group" aria-label="收益周期">
    ${choice("range", "week", "本周", range === "week")}${choice("range", "month", "本月", range === "month")}</div>`;
}

function revenueCard(summary) {
  const range = summary.label === "本周" ? "week" : "month";
  return h`<section class="revenue">
    <div class="split"><h2>${summary.label}净收益</h2>${rangeToggle(range)}</div>
    <strong class="num balance">${cash(summary.realized)}</strong>
    <div class="revenue-facts">
      <div><span>待核销面值</span><b class="num">${cash(summary.pending)}</b></div>
      <div><span>领取记录</span><b class="num">${summary.claims.length} 笔</b></div>
    </div>
    <a class="summary-link" href="#claims">查看收益台账${icon("arrow")}</a>
  </section>`;
}

function progressCard(data, compact = false) {
  const { done, count, earned, pending, remaining } = data;
  return h`<section class="surface side-block">
    <div class="split"><h2>本期待领</h2><span class="num"><b>${done}</b> / ${count} 已打卡</span></div>
    <progress aria-label="本期打卡进度" max="${count || 1}" value="${done}"></progress>
    <div class="split caption"><span>已打卡估值 ${cash(earned)}</span><span>待领 ${cash(remaining)}</span></div>
    ${compact ? h`<div class="todo-list">${pending.slice(0, 4).map(b => h`<a href="#ledger">
        <span class="period">${labelFor(CYCLES, b.cycle, "每月")}</span><span>${b.title}</span><b class="num">${money(b.estimated_value)}</b></a>`)}</div>
      <a class="summary-link" href="#ledger">${!count ? (state.db.readOnly ? "查看周期活动" : "添加周期活动") : !pending.length ? "本期已全部打卡" : `查看 ${pending.length} 个待领活动`}${icon("right")}</a>` :
      h`<p class="help">按每日、每周和每月分别计算本期进度。打卡估值单列，实际收益以记账为准。</p>`}
  </section>`;
}
function scanSummary() {
  const scan = state.scan;
  return h`<section class="surface side-block scanner">
    <div class="split"><h2>扫描状态</h2>${iconButton("scan-settings", "扫描设置", "settings", "")}</div>
    <dl><dt>上次扫描</dt><dd>${scan.last_scan_at || "暂无记录"}</dd>
    <dt>下次扫描</dt><dd>${scan.owner === "windows_task" ? "由系统安排" : scan.next_scan_at || "手动扫描"}</dd>
    ${scan.last_scan_at && h`<dt>最近一次</dt><dd>抓取 ${scan.fetched_threads || 0} · 新增 ${scan.new_count || 0}</dd>`}</dl>
    ${list(scan.errors).length > 0 && action("scan-settings", `${scan.errors.length} 个来源异常`, "info", "", "danger plain")}
    <div class="actions">${action("refresh", "刷新数据", "sync", "", "plain")}${action("keys", "快捷键", "", "", "plain")}</div>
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
  const controls = Object.entries({ "": "全部周期", ...CYCLES }).map(([key, label]) => choice("cycle", key, label, key === cycle));
  return h`<section class="ledger">
    ${pageHeading("周期打卡", `${db.today} · 周一开始新的一周`, [
      h`<a class="button" href="/api/recurring/export.ics" download>${icon("import")}导出日历</a>`,
      action("add-benefit", "新增活动", "plus", "", "primary", true),
    ])}
    ${progressCard(progress(db))}
    <div class="split ledger-controls"><div class="switches rail">${controls}</div>
      ${choice("todo-only", "", "只看待领", todoOnly)}</div>
    ${entries.length ? h`<div class="benefits">${entries.slice(0, state.limit).map(benefitCard)}</div>${more(entries.length)}` :
      empty(todoOnly ? "没有待领活动" : "暂无该周期的活动", db.readOnly ? "可切换周期或查看最新线报。" : "可以从线报详情加入周期打卡。", h`<a class="button" href="#feed">查看线报</a>`)}
  </section>`;
}
function benefitCard(b) {
  const done = claimed(b);
  const active = !b.status || b.status === "active";
  return h`<article class="surface benefit ${done || !active ? "seen" : ""}" data-row="${b.id}">
    <div class="offer-top">
      <div class="tags"><span class="tag ${done ? "mint" : "muted"}">${labelFor(CYCLES, b.cycle, "每月")} · ${!active ? "已停用" : done ? "已领取" : "待领取"}</span>
      <span class="caption">${b.refresh_day}</span></div>
      <strong class="num amount">${money(b.estimated_value)}</strong>
    </div>
    <h2>${b.title}</h2>
    <p class="card-meta">${icon("card")}${unique([b.bank_or_platform, b.region, b.required_tier]).join(" · ")}</p>
    ${pathLine(b.claim_path, b.id, "benefit")}
    ${b.threshold_desc && h`<p class="warn">${b.threshold_desc}</p>`}
    ${b.notes && h`<p class="prose">${b.notes}</p>`}
    <div class="benefit-tail">
      <div class="split caption"><span>上次核实 ${b.last_verified || "未知"}</span>${original(b.source_url)}</div>
      <div class="actions">
        ${active && action("toggle", done ? "撤销打卡" : "本期打卡", "check", b.id, done ? "" : "primary", true)}
        ${action("claim-benefit", "记一笔", "plus", b.id, "", true)}
        ${iconButton("edit-benefit", "编辑活动", "edit", b.id, true)}
        ${iconButton("delete-benefit", "删除活动", "trash", b.id, true)}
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
    [`${summary.label}净收益`, cash(summary.realized)], ["待核销面值", cash(summary.pending)],
    ["领取记录", `${summary.claims.length} 笔`],
    range === "all" ? ["待核销笔数", `${total.pendingCount} 笔`] : ["累计净收益", cash(total.realized)],
  ];
  return h`<section class="claims">
    ${pageHeading("收益台账", summary.start ? `${summary.start} 至 ${summary.end}` : `全部记录 · 截至 ${summary.end}`, [
      action("sync", `补同步${unsynced ? ` · ${unsynced}` : ""}`, "sync", "", "", true),
      action("add-claim", "记一笔", "plus", "", "primary", true),
    ])}
    <div class="period-select">${rangeToggle(range)}
      <select id="claimsMonthSelect" aria-label="历史月份">
        ${selectOptions({ "": "历史月份", ...monthsDict, all: "全部月份" }, ["week", "month"].includes(range) ? "" : range)}
      </select>
    </div>
    <div class="stat-grid surface">${stats.map(([title, value]) => h`<div><span>${title}</span><strong class="num">${value}</strong></div>`)}</div>
    <p class="help">按领取日期统计。净收益扣除已兑现和作废记录的成本，待核销面值与打卡估值单列。</p>
    <div class="workspace">
      <section class="stream">
        <div class="split"><h2>领取明细 <span class="caption" id="claimsCount" aria-live="polite"></span></h2>
        ${claimFilters.bank && action("claim-bank", claimFilters.bank, "close", claimFilters.bank, "soft")}</div>
        <div class="claim-filters">
          <div class="switches rail">${Object.entries({ "": "全部", ...STATUSES }).map(([key, label]) =>
            choice("claim-status", key, label, key === claimFilters.status))}</div>
          ${searchField("claimsSearchInput", "搜索活动、银行、备注", claimFilters.q)}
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
    <div class="split"><h2>银行与平台分布</h2><span class="caption">净收益</span></div>
    ${!summary.banks.length && h`<p class="help">本期暂无领取记录。</p>`}
    ${summary.banks.map(b => choice("claim-bank", b.bank, h`
      <span class="split"><b>${b.bank}</b><b class="num">${cash(b.realized)}</b></span>
      <progress class="${b.realized < 0 ? "loss" : ""}" value="${Math.abs(b.realized)}" max="${max}" aria-label="${b.bank}净收益绝对值"></progress>
      <span class="caption">${b.count} 笔 · 待核销 ${cash(b.pending)}</span>`, active === b.bank))}
  </section>`;
}
function claimResults(claims) {
  if (!claims.length && !Object.values(state.claimFilters).some(Boolean)) {
    return empty("本期暂无领取记录", "可切换月份查看其他记录。",
      !state.db.readOnly && action("add-claim", "记一笔", "plus", "", "primary", true));
  }
  if (!claims.length) return empty("没有符合条件的记录", "更换月份或清除筛选后重试。", action("reset-claims", "清除筛选", "sync"));
  return h`${claims.slice(0, state.limit).map(c => {
    const pending = c.status === "pending";
    const sync = labelFor({ synced: "已同步", failed: "同步失败" }, c.wealth_sync_status, "未同步");
    return h`<article class="surface claim" data-row="${c.id}">
      <div class="offer-top">
        <div class="tags"><span class="tag ${pending ? "amber" : c.status === "expired" ? "muted" : "mint"}">${labelFor(STATUSES, c.status, "已兑现")}</span>
          <span class="caption">${c.record_date} · ${c.bank_or_platform || "通用"}</span></div>
        <strong class="num ${pending ? "warn" : net(c) < 0 ? "negative" : "amount"}">${pending ? `面值 ${money(c.face_value_yuan)}` : cash(net(c))}</strong>
      </div>
      <h3>${c.title}</h3>
      <p class="reason">${labelFor(TYPES, c.wool_type, "其他")} · 成本 ${money(c.cost_yuan)} · 面值 ${money(c.face_value_yuan)}
        ${!pending && c.status !== "expired" && ` · 实收 ${money(c.actual_income_yuan)}`}</p>
      ${c.note && h`<p class="prose">${c.note}</p>`}
      <div class="split card-foot"><span class="caption ${c.wealth_sync_status === "failed" ? "warn" : ""}">${sync}</span>
        <div class="actions">${original(c.source_url)}
          ${pending && action("settle", "核销", "check", c.id, "soft", true)}
          ${action("edit-claim", "编辑", "edit", c.id, "plain", true)}
          ${iconButton("delete-claim", "删除记录", "trash", c.id, true)}
        </div>
      </div>
    </article>`;
  })}${more(claims.length)}`;
}
