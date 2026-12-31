"use strict";

// Calendar keys are civil dates on the server. UTC here is just for date arithmetic.
let CATEGORIES, SCOPES, CYCLES, TYPES, STATUSES;
function refreshLabels() {
  CATEGORIES = { bank: t("scope.bank"), vx: t("scope.wechat"), cash_alipay: t("scope.cash"), other: t("general.other") };
  SCOPES = { all: t("scope.all"), ...CATEGORIES, unheld_bank: t("scope.unheld"), filtered: t("scope.filtered") };
  CYCLES = { monthly: t("cycle.monthly"), weekly: t("cycle.weekly"), daily: t("cycle.daily") };
  TYPES = { instant_discount: t("type.discount"), cashback: t("type.cashback"), coupon: t("type.coupon"), resale: t("type.resale"), other: t("general.other") };
  STATUSES = { sold: t("status.sold"), pending: t("status.pending"), expired: t("status.expired") };
}
refreshLabels();
const FILTERS = { scope: "all", q: "", bank: "", status: "", amount: "", expiry: "", order: "new" };
const CLAIM_FILTERS = { bank: "", status: "", q: "" };
const BATCH = 30;
const state = {
  db: null, view: "feed", filters: { ...FILTERS }, range: "month",
  claimFilters: { ...CLAIM_FILTERS }, cycle: "", todoOnly: false, limit: BATCH,
  scan: {}, online: true, error: "", busy: new Set(), modal: null,
};

const list = value => Array.isArray(value) ? value : [];
const records = value => list(value).filter(row => row && typeof row === "object" && !Array.isArray(row));
const unique = values => Array.from(new Set(values.filter(Boolean)));
const labelFor = (dict, key, fallback = "") => Object.hasOwn(dict, key) ? dict[key] : fallback;
const numeric = val => Number.isFinite(Number(val)) ? Number(val) : 0;
function cents(val) {
  // Shift decimal digits before rounding so 10.075 doesn't become 1007.499… in binary.
  const value = numeric(val);
  const [digits, exponent = 0] = String(Math.abs(value)).split("e");
  return Math.sign(value) * Math.round(Number(`${digits}e${Number(exponent) + 2}`));
}
const yuanFormats = Object.fromEntries(["zh-CN", "en"].map(lang =>
  [lang, new Intl.NumberFormat(lang, { minimumFractionDigits: 2, maximumFractionDigits: 2 })]));
const money = n => `${n < 0 ? "−" : ""}${locale === "en" ? "CN¥" : "¥"}${yuanFormats[locale].format(Math.abs(numeric(n)))}`;
const cash = value => money(value / 100);
const isoDate = date => date.toISOString().slice(0, 10);
const offsetDate = (day, count) => isoDate(new Date(Date.parse(day) + count * 86400000));
const monday = day => offsetDate(day, -((new Date(day).getUTCDay() + 6) % 7));

function validDay(day) {
  if (typeof day !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(day)) return false;
  const date = new Date(day);
  return Number.isFinite(+date) && isoDate(date) === day;
}

function todayLocal() {
  const now = new Date();
  return isoDate(new Date(+now - now.getTimezoneOffset() * 60000));
}

function periodKeys(today, periods = {}) {
  const thursday = offsetDate(monday(today), 3);
  const year = thursday.slice(0, 4);
  const week = 1 + Math.floor((Date.parse(thursday) - Date.parse(`${year}-01-01`)) / 604800000);
  return {
    daily: validDay(periods?.daily) ? periods.daily : today,
    weekly: periods?.weekly || `${year}-W${String(week).padStart(2, "0")}`,
    monthly: periods?.monthly || today.slice(0, 7),
  };
}

function httpURL(value) {
  if (typeof value !== "string" || !/^https?:\/\//i.test(value.trim())) return "";
  try {
    const url = new URL(value.trim());
    return !url.username && !url.password && ["https:", "http:"].includes(url.protocol) ? url.href : "";
  } catch {
    return "";
  }
}

function itemScope(item) {
  if (item.verdict === "filtered") return "filtered";
  if (item.verdict === "unheld" || item.category === "unheld_bank") return "unheld_bank";
  return Object.hasOwn(CATEGORIES, item.category) ? item.category : "other";
}

function itemBanks(item) {
  const banks = unique(list(item.detected_banks));
  if (!banks.length && itemScope(item) === "unheld_bank") banks.push("其他银行");
  return unique([...banks, ...list(item.detected_platforms)]);
}

function itemSources(item) {
  return unique([item.source_label || item.source, ...list(item.also_seen)]).map(explain).join(" · ");
}

function expiryInfo(item, today, now = Date.now()) {
  const date = String(item.expires_at || "");
  const time = Date.parse(date);
  const day = date.slice(0, 10);
  if (!Number.isFinite(time) || !validDay(day)) return { time: Infinity, text: t("expiry.unknown"), status: "unknown" };
  const hour = date.slice(11, 16);
  const expired = time <= now;
  const soon = !expired && day <= offsetDate(today, 2);
  const when = day === today ? t("expiry.today") : day === offsetDate(today, 1) ? t("expiry.tomorrow") : day.slice(5).replace("-", "/");
  const text = expired ? t("expiry.expired") : t("expiry.when", { day: when, time: hour });
  return { time, text, status: expired ? "expired" : soon ? "soon" : "later" };
}

function searchText(...values) {
  return values.flat().filter(Boolean).join(" ").toLocaleLowerCase();
}

function matchesText(text, q = "") {
  return q.trim().toLocaleLowerCase().split(/\s+/).every(word => text.includes(word));
}

function buildDashboard(payload) {
  const today = [payload.today, payload.periods?.daily].find(validDay) || todayLocal();
  const claims = records(payload.claims).sort((a, b) =>
    String(b.record_date).localeCompare(String(a.record_date)) || String(b.created_at).localeCompare(String(a.created_at)));
  const claimsByItem = new Map();
  for (const claim of claims) {
    if (claim.source_item_id && !claimsByItem.has(claim.source_item_id)) claimsByItem.set(claim.source_item_id, claim);
  }
  const counts = Object.fromEntries(Object.keys(SCOPES).map(key => [key, 0]));
  const items = records(payload.items).map(item => {
    const scope = itemScope(item);
    counts[scope]++;
    if (Object.hasOwn(CATEGORIES, scope)) counts.all++;
    const banks = itemBanks(item);
    const amount = item.estimated_amount;
    const hasAmount = typeof amount === "number" || (typeof amount === "string" && amount.trim() !== "");
    const haystack = searchText(item.title, item.body, item.suggested_path, item.source_label, item.source, list(item.also_seen), banks, banks.map(bank => EN[domainKeys.get(bank)]),
      item.detected_regions, item.detected_platforms, item.matched_cards, item.sub_tags,
      item.reasons, item.warnings, item.unheld_reason_tag);
    return {
      ...item, scope, banks, haystack, expiry: expiryInfo(item, today),
      estimated_amount: hasAmount && Number.isFinite(Number(amount)) ? Number(amount) : null,
      images: unique(list(item.images).map(httpURL)), url: httpURL(item.url),
      stamp: Date.parse(String(item.fetched_at || item.published_at || "").replace(" ", "T")) || 0,
    };
  }).sort((a, b) => b.stamp - a.stamp);
  return {
    today, periods: periodKeys(today, payload.periods), readOnly: Boolean(payload.read_only),
    items, counts, claims, claimsByItem, recurring: records(payload.recurring), profile: payload.profile || {},
    unheld: records(payload.unheld_bank_stats),
  };
}

function inScope(item, scope) {
  return scope === "all" ? Object.hasOwn(CATEGORIES, item.scope) : scope === item.scope;
}

function filterItems(db, filters) {
  const { q, scope, bank, amount, status, expiry, order } = filters;
  const items = db.items.filter(item => {
    if (!inScope(item, scope) || (bank && !item.banks.includes(bank))) return false;
    if (amount && (item.estimated_amount == null || item.estimated_amount < Number(amount))) return false;
    const claimed = db.claimsByItem.has(item.id);
    if (status === "unread" && item.read) return false;
    if (status === "read" && !item.read) return false;
    if (status === "claimed" && !claimed) return false;
    if (status === "unclaimed" && claimed) return false;
    if (["matched", "maybe"].includes(status) && (item.verdict || "maybe") !== status) return false;
    if (expiry === "valid" && !["soon", "later"].includes(item.expiry.status)) return false;
    if (expiry && expiry !== "valid" && item.expiry.status !== expiry) return false;
    return !q || matchesText(item.haystack, q);
  });
  if (order === "amount") items.sort((a, b) => (b.estimated_amount ?? -1) - (a.estimated_amount ?? -1));
  if (order === "expiry") {
    const until = it => it.expiry.status === "expired" ? Infinity : it.expiry.time;
    items.sort((a, b) => until(a) - until(b));
  }
  return items;
}

function claimed(benefit, db = state.db) {
  return list(benefit.claimed_periods).includes(db.periods[benefit.cycle || "monthly"]);
}

function progress(db) {
  const active = db.recurring.filter(b => !b.status || b.status === "active");
  const pending = active.filter(b => !claimed(b, db));
  const done = active.length - pending.length;
  const total = active.reduce((n, b) => n + cents(b.estimated_value), 0);
  const remaining = pending.reduce((n, b) => n + cents(b.estimated_value), 0);
  return { pending, done, count: active.length, total, remaining, earned: total - remaining };
}

function net(claim) {
  if (claim.status === "expired") return -cents(claim.cost_yuan);
  if (claim.status === "pending") return 0;
  return cents(claim.actual_income_yuan) - cents(claim.cost_yuan);
}

function dateRange(today, range) {
  if (range === "week") return { range: "week", start: monday(today), end: today, label: t("revenue.week") };
  if (range === "month" || range === today.slice(0, 7)) return { range: "month", start: `${today.slice(0, 7)}-01`, end: today, label: t("revenue.month") };
  if (range === "all") return { range, start: "", end: today, label: t("revenue.all") };
  const [year, month] = range.split("-").map(Number);
  return { range, start: `${range}-01`, end: isoDate(new Date(Date.UTC(year, month, 0))), label: range };
}

function summarize(db, range) {
  const period = dateRange(db.today, range);
  const claims = db.claims.filter(c => validDay(c.record_date) && c.record_date >= period.start && c.record_date <= period.end);
  const groups = new Map();
  const days = new Map();
  let realized = 0, pending = 0, pendingCount = 0;
  for (const c of claims) {
    const bank = c.bank_or_platform || "通用";
    const income = net(c);
    const face = c.status === "pending" ? cents(c.face_value_yuan) : 0;
    realized += income;
    pending += face;
    if (c.status === "pending") pendingCount++;
    const entry = groups.get(bank) || { bank, count: 0, realized: 0, pending: 0 };
    entry.count++;
    entry.realized += income;
    entry.pending += face;
    groups.set(bank, entry);
    days.set(c.record_date, (days.get(c.record_date) || 0) + income);
  }
  const banks = [...groups.values()].sort((a, b) => b.realized - a.realized || b.count - a.count);
  return { ...period, claims, banks, realized, pending, pendingCount, days };
}

function filterClaims(summary, filters) {
  return summary.claims.filter(c => (!filters.bank || filters.bank === (c.bank_or_platform || "通用")) &&
    (!filters.status || filters.status === (c.status || "sold")) &&
    matchesText(searchText(c.title, c.bank_or_platform || "通用", c.note, c.record_date, labelFor(TYPES, c.wool_type)), filters.q));
}
