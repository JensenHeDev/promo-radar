// Run with node metrics.test.mjs. Only synthetic fixtures, case names and counts.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";

const today = "2025-01-01";
const now = Date.parse("2025-01-01T00:30:00+08:00");
class FixedDate extends Date {
  constructor(...args) {
    super(...(args.length ? args : [now]));
  }
  static now() { return now; }
}

// radar.js is a classic browser script. Read its lexical bindings in the same VM,
// without loading the UI, a dashboard file, or a network client.
function loadRadar() {
  try {
    const script = ["locale-zh-CN.js", "locale-en.js", "i18n.js", "radar.js"]
      .map(name => readFileSync(new URL("../../static/" + name, import.meta.url), "utf8")).join("\n");
    return runInNewContext(script + "\n;({ cents, net, buildDashboard, dateRange, periodKeys, " +
      "summarize, filterClaims, progress, claimed, expiryInfo, filterItems })",
      { Date: FixedDate, URL }, { filename: "radar.js", timeout: 1000 });
  } catch {
    console.error("FAIL 无法加载 radar.js 或找不到被测函数");
    process.exit(1);
  }
}
const { cents, net, buildDashboard, dateRange, periodKeys, summarize, filterClaims,
  progress, claimed, expiryInfo, filterItems } = loadRadar();

// Continue after failures, without dumping object contents, source or stack traces.
let total = 0;
const failures = [];
function check(name, run) {
  total++;
  try {
    run();
  } catch (error) {
    failures.push(name + (error instanceof assert.AssertionError ? "" : "（执行异常）"));
  }
}
const ids = rows => Array.from(rows, row => row.id);

check("金额按分计算，兼容旧记录的字符串金额和缺省状态", () => {
  assert.equal(cents("0.29"), 29);
  assert.equal(net({ actual_income_yuan: "0.30", cost_yuan: 0.1 }), 20);
  assert.equal(net({ status: "sold", actual_income_yuan: 0.1, cost_yuan: 0.3 }), -20);
  assert.equal(net({ status: "sold", face_value_yuan: 20 }), 0);
});

// Boundary assumption for inputs with more than two decimals: half a fen rounds up.
check("正金额半分进位，10.075 元应为 1008 分", () => {
  assert.equal(cents(10.075), 1008);
});

check("待核销不提前计收支，作废只扣成本", () => {
  const amounts = { face_value_yuan: 80, actual_income_yuan: 20, cost_yuan: 1.25 };
  assert.equal(net({ ...amounts, status: "pending" }), 0);
  assert.equal(net({ ...amounts, status: "expired" }), -125);
  assert.equal(net({ ...amounts, status: "sold" }), 1875);
});

function ledger() {
  return buildDashboard({
    today: "2025-01-05", // Sunday. The clock and the record creation dates deliberately disagree.
    claims: [
      { id: "mon", record_date: "2024-12-30", bank_or_platform: "甲", status: "sold",
        actual_income_yuan: 12.34, cost_yuan: 2.34, created_at: "2025-01-02T10:00:00+08:00" },
      { id: "future", record_date: "2025-01-06", status: "sold", actual_income_yuan: 90 },
      { id: "old", record_date: "2024-12-29", status: "sold", actual_income_yuan: 2 },
      { id: "open", record_date: "2024-12-31", bank_or_platform: "乙", status: "pending",
        face_value_yuan: 9.99, cost_yuan: 2.5 },
      { id: "loss", record_date: "2025-01-01", status: "expired", cost_yuan: 1.25 },
      { id: "sun", record_date: "2025-01-05", bank_or_platform: "甲", status: "sold",
        actual_income_yuan: 3.1, cost_yuan: 0.1, created_at: "2025-02-01T09:00:00+08:00" },
    ],
  });
}

check("跨年周按服务器周一至周日和 record_date 统计", () => {
  const s = summarize(ledger(), "week");
  assert.deepEqual([s.start, s.end], ["2024-12-30", "2025-01-05"]);
  assert.deepEqual(ids(s.claims), ["sun", "loss", "open", "mon"]);
  assert.deepEqual([s.realized, s.pending, s.pendingCount], [1175, 999, 1]);
  assert.equal(dateRange("2025-01-06", "week").start, "2025-01-06");
});

check("银行、每日净收益与待核销明细各用自己的金额口径", () => {
  const s = summarize(ledger(), "week");
  assert.deepEqual(structuredClone(s.banks), [
    { bank: "甲", count: 2, realized: 1300, pending: 0 },
    { bank: "乙", count: 1, realized: 0, pending: 999 },
    { bank: "通用", count: 1, realized: -125, pending: 0 },
  ]);
  assert.equal(s.days.get("2025-01-01"), -125);
  assert.equal(s.days.get("2024-12-31"), 0);
  assert.deepEqual(ids(filterClaims(s, { bank: "乙", status: "pending", q: "" })), ["open"]);
});

check("本月、显式当前月和累计都截止到服务端当天", () => {
  const db = ledger();
  for (const range of ["month", "2025-01"]) {
    const s = summarize(db, range);
    assert.deepEqual([s.start, s.end, s.realized, s.pending], ["2025-01-01", "2025-01-05", 175, 0]);
    assert.deepEqual(ids(s.claims), ["sun", "loss"]);
  }
  assert.equal(summarize(db, "all").realized, 1375);
});

check("历史月含月末，二月区分平年和闰年", () => {
  const s = summarize(ledger(), "2024-12");
  assert.deepEqual([s.start, s.end, s.realized, s.pending], ["2024-12-01", "2024-12-31", 1200, 999]);
  assert.equal(dateRange(today, "2024-02").end, "2024-02-29");
  assert.equal(dateRange(today, "2023-02").end, "2023-02-28");
});

check("累计不计入空白记账日期", () => {
  const db = buildDashboard({ today, claims: [
    { record_date: "", status: "sold", actual_income_yuan: 12 },
    { record_date: today, status: "sold", actual_income_yuan: 1 },
  ] });
  assert.equal(summarize(db, "all").realized, 100);
});

check("跨月周只计真实日历日期，排除 2 月 30 日", () => {
  const db = buildDashboard({ today: "2024-03-03", claims: [
    { id: "leap", record_date: "2024-02-29", status: "pending", face_value_yuan: 2 },
    { id: "invalid", record_date: "2024-02-30", status: "pending", face_value_yuan: 8 },
  ] });
  assert.deepEqual(ids(summarize(db, "week").claims), ["leap"]);
});

check("ISO 周编号跨年可属于前一年的第 53 周或下一年的第 1 周", () => {
  assert.equal(periodKeys("2021-01-01").weekly, "2020-W53");
  assert.equal(periodKeys("2021-01-04").weekly, "2021-W01");
  assert.equal(periodKeys("2024-12-30").weekly, "2025-W01");
  assert.equal(periodKeys("2025-01-06").weekly, "2025-W02");
});

check("缺 today 时以服务端日键为准，保留周键，补齐月键", () => {
  const db = buildDashboard({ periods: { daily: "2024-12-30", weekly: "mock-week" } });
  assert.equal(db.today, "2024-12-30");
  assert.deepEqual({ ...db.periods }, { daily: "2024-12-30", weekly: "mock-week", monthly: "2024-12" });
});

function rewards() {
  return buildDashboard({
    today,
    items: [{ id: "offer" }, { id: "other" }],
    claims: [
      { id: "paid", title: "周优惠", record_date: today, status: "sold",
        actual_income_yuan: 8, cost_yuan: 1 },
      { id: "waiting", title: "月优惠", record_date: today, status: "pending",
        source_item_id: "offer", face_value_yuan: 5, cost_yuan: 0.5 },
    ],
    recurring: [
      { id: "week", title: "周优惠", cycle: "weekly", estimated_value: 12,
        claimed_periods: ["2024-W52", "2025-W01", "2025-W01"] },
      { id: "month", title: "月优惠", cycle: "monthly", estimated_value: 5,
        claimed_periods: ["2025-01"] },
      { id: "day", cycle: "daily", status: "active", estimated_value: 2.5,
        claimed_periods: ["2024-12-31"] },
      { id: "off", cycle: "daily", status: "paused", estimated_value: 100 },
    ],
  });
}

check("同周期重复打卡只算一次，昨日打卡和停用项不算今日完成", () => {
  const db = rewards();
  const p = progress(db);
  assert.deepEqual([p.count, p.done, p.total, p.earned, p.remaining], [3, 2, 1950, 1700, 250]);
  assert.deepEqual(ids(p.pending), ["day"]);
  assert.equal(claimed(db.recurring[0], buildDashboard({ today: "2025-01-06" })), false);
  assert.equal(claimed(db.recurring[1], buildDashboard({ today: "2025-02-01" })), false);
});

check("已打卡估值不叠加到实收、每日净额或待核销面值", () => {
  const db = rewards();
  assert.equal(progress(db).earned, 1700);
  const s = summarize(db, "month");
  assert.deepEqual([s.realized, s.days.get(today), s.pending, s.pendingCount], [700, 700, 500, 1]);
});

check("待核销已关联线报，仍不算已兑现", () => {
  const db = rewards();
  assert.deepEqual(ids(filterItems(db, { scope: "all", status: "claimed" })), ["offer"]);
  assert.deepEqual(ids(filterItems(db, { scope: "all", status: "unclaimed" })), ["other"]);
  assert.deepEqual(ids(filterClaims(summarize(db, "week"), { status: "sold", q: "" })), ["paid"]);
});

check("时间线按采集时刻排序，缺失时使用发布时刻", () => {
  const db = buildDashboard({ today, items: [
    { id: "older", fetched_at: "2025-01-01T00:05:00+08:00", published_at: "2025-01-01T00:25:00+08:00" },
    { id: "missing" },
    { id: "newer", published_at: "2024-12-31T16:10:00Z" },
  ] });
  assert.deepEqual(ids(db.items), ["newer", "older", "missing"]);
});

check("截止前一毫秒仍可用，截止瞬间及之后均过期", () => {
  const item = { expires_at: "2025-01-01T00:30:00+08:00" };
  assert.equal(expiryInfo(item, today, now - 1).status, "soon");
  assert.equal(expiryInfo(item, today, now).status, "expired");
  assert.equal(expiryInfo(item, today, now + 1).status, "expired");
});

check("截止筛选按自然日区分后天与第三天，排除未知和过期并按时间升序", () => {
  const db = buildDashboard({ today, items: [
    { id: "late", expires_at: "2025-01-04T00:00:00+08:00" },
    { id: "unknown" },
    { id: "soon", expires_at: "2025-01-03T23:59:59+08:00" },
    { id: "past", expires_at: "2025-01-01T00:29:59+08:00" },
    { id: "next", expires_at: "2025-01-02T00:00:00+08:00" },
    { id: "bad", expires_at: "invalid" },
  ] });
  const select = expiry => ids(filterItems(db, { scope: "all", expiry, order: "expiry" }));
  assert.deepEqual(select("valid"), ["next", "soon", "late"]);
  assert.deepEqual(select("soon"), ["next", "soon"]);
  assert.deepEqual(select("expired"), ["past"]);
  assert.deepEqual(select("unknown"), ["unknown", "bad"]);
});

check("同一未来时刻用 UTC 表达落在前一天，仍应有效", () => {
  const db = buildDashboard({ today, items: [
    { id: "local", expires_at: "2025-01-01T00:30:01+08:00" },
    { id: "utc", expires_at: "2024-12-31T16:30:01Z" },
  ] });
  assert.deepEqual(ids(filterItems(db, { scope: "all", expiry: "valid" })), ["local", "utc"]);
});

check("已过的时刻在另一时区写成次日，仍应过期", () => {
  const late = Date.parse("2025-01-01T23:30:00+08:00");
  const item = { expires_at: "2025-01-02T00:00:00+09:00" };
  assert.equal(expiryInfo(item, today, late).status, "expired");
});

check("无效截止日期应为未知，不能把平年 2 月 29 日顺延到 3 月", () => {
  assert.equal(expiryInfo({ expires_at: "2025-02-29T12:00:00+08:00" }, today).status, "unknown");
});

for (const name of failures) console.error("FAIL " + name);
console.log("metrics: " + total + " cases, " + (total - failures.length) + " passed, " + failures.length + " failed");
if (failures.length) process.exitCode = 1;
