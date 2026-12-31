import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";

const read = name => readFileSync(new URL("../" + name, import.meta.url), "utf8");
const html = read("static/index.html");
const scripts = [...html.matchAll(/src="\/static\/([\w.-]+\.js)\?/g)].map(m => read("static/" + m[1]));
const source = scripts.slice(0, -1).join("\n");
function boot(language, saved, blocked = false) {
  return runInNewContext(source + "\n;({ ZH, EN, locale, t, explain, term, resolveLocale, scheduleText, " +
    "buildDashboard, state, feedPage, claimsPage, ledgerPage, promoDetail, claimForm, benefitForm, " +
    "readBenefit, readClaim, summarize, revenueCard, money, scanLabel, filterItems })",
  { URL, navigator: { language }, localStorage: { getItem() { if (blocked) throw Error(); return saved; } },
    document: { getElementById(id) { return { value: ({
      benTitle: "示例", benWeekday: "FR", benCycle: "weekly", claimTitle: "示例", claimStatus: "sold",
      claimActualIncome: "18", claimCost: "1", claimFaceValue: "20", claimDate: "2026-07-06",
    })[id] || "" }; } } });
}

test("catalogs, placeholders, markup and API error messages stay aligned", () => {
  const { ZH, EN } = boot("en");
  assert.deepEqual(Object.keys(ZH).sort(), Object.keys(EN).sort());
  const args = s => s.match(/\{\w+\}/g)?.sort() || [];
  for (const key of Object.keys(ZH)) {
    for (const value of [EN[key]].flat()) {
      assert.ok(value.trim() && ZH[key].trim(), key);
      assert.deepEqual(args(value), args(ZH[key]), key);
    }
  }
  for (const match of scripts.join("\n").matchAll(/\bt\("([\w.]+)"[,)]/g)) assert.ok(ZH[match[1]], match[1]);
  for (const match of html.matchAll(/data-(?:aria|placeholder|i18n)="([^"]+)"/g)) assert.ok(ZH[match[1]], match[1]);
  for (const file of ["server", "events", "scan"]) {
    const go = read("internal/server/" + file + ".go");
    for (const [, msg] of go.matchAll(/writeError\(w, [^,]+, "([^"]+)"\)/g)) {
      if (/\p{Script=Han}/u.test(msg)) assert.ok(Object.values(ZH).includes(msg), msg);
    }
  }
});

test("locale detection, storage denial, interpolation and legacy system messages", () => {
  assert.equal(boot("zh-TW").locale, "zh-CN");
  assert.equal(boot("zh", "en").locale, "en");
  assert.equal(boot("en-GB", "zh-CN").locale, "zh-CN");
  assert.equal(boot("fr", "bad", true).locale, "en");
  const ui = boot("en");
  assert.equal(ui.t("deals.count", { count: 1 }), "1 deal");
  assert.equal(ui.t("deals.count", { count: 0 }), "0 deals");
  assert.equal(ui.explain("kanong 已超时"), "kanong · Timed out");
  assert.match(ui.scanLabel({running:true, stage:"qinfeng 完成 · 1/2"}), /complete · 1\/2/);
  assert.match(ui.explain("金额过小: 预估 2 元 < 门槛 5 元"), /CNY 2.*CNY 5/);
  assert.match(ui.term("招商银行(上海·信用卡)"), /CMB.*Credit card/);
  assert.equal(ui.explain("AI精筛: 保留原文"), "AI review: 保留原文");
  assert.equal(ui.explain("自定义文字"), "自定义文字");
});

test("dates, saved values and totals are independent of translated labels", () => {
  const zh = boot("zh-CN"), en = boot("en");
  for (const ui of [zh, en]) {
    ui.state.db = ui.buildDashboard({ today: "2026-07-06", profile: {}, items: [
      { id: "demo", title: "<b>原文</b>", verdict: "matched", category: "bank", reasons: ["命中屏蔽词: <img>"] },
    ], claims: [{ status: "sold", record_date: "2026-07-06", actual_income_yuan: 18, cost_yuan: 1 }] });
    const totals = ui.summarize(ui.state.db, "week");
    assert.equal(totals.realized, 1700);
    assert.match(String(ui.revenueCard(totals)), /data-value="week"[^>]*aria-pressed="true"/);
    const detail = String(ui.promoDetail(ui.state.db.items[0]));
    assert.ok(detail.includes("&lt;b&gt;原文") && detail.includes("&lt;img&gt;"));
    assert.equal(ui.readBenefit({}).refresh_day, "每周五");
    assert.match(String(ui.claimForm({})), /value="pending"/);
    assert.match(String(ui.benefitForm({})), /value="MO"/);
    for (const render of [ui.feedPage, ui.ledgerPage, ui.claimsPage]) assert.doesNotMatch(String(render()), /undefined|NaN/);
  }
  assert.equal(JSON.stringify(zh.readClaim({})), JSON.stringify(en.readClaim({})));
  assert.equal(JSON.stringify(zh.readBenefit({})), JSON.stringify(en.readBenefit({})));
  assert.match(String(en.ledgerPage()), /export\.ics\?lang=en/);
  assert.match(String(zh.ledgerPage()), /export\.ics"/);
  assert.equal(en.money(10.5), "CN¥10.50");
});
