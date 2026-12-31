"use strict";

// Locale is a browser preference. Never serialize it as part of the shared wallet.
const localeKey = "promo_radar_locale";
function preference() {
  try { return localStorage.getItem(localeKey); } catch { return null; }
}
function resolveLocale(choice, language) {
  if (choice === "en" || choice === "zh-CN") return choice;
  return !language || /^zh(?:-|$)/i.test(language) ? "zh-CN" : "en";
}
let localeChoice = preference();
if (!["zh-CN", "en"].includes(localeChoice)) localeChoice = "auto";
let locale = resolveLocale(localeChoice, globalThis.navigator?.language);
function t(key, args = {}) {
  let value = (locale === "en" ? EN[key] : ZH[key]) ?? ZH[key] ?? key;
  if (Array.isArray(value)) value = value[Number(args.count) === 1 ? 0 : 1];
  return value.replace(/\{(\w+)\}/g, (_, name) => args[name] ?? "");
}

// Only look up known domain values and messages. Never translate arbitrary DOM
// text, post bodies, notes, or free-form values that are sent back to the API.
const domainKeys = new Map(Object.keys(ZH)
  .filter(k => /^(term|server|rule|day|cycle)\./.test(k)).map(k => [ZH[k], k]));
function term(value) {
  if (locale !== "en" || typeof value !== "string") return value;
  const card = /^([^()]+)\(([^·()]*)·([^()]+)\)$/.exec(value);
  if (card) return term(card[1]) + " (" + card[2] + " · " + term(card[3]) + ")";
  const key = domainKeys.get(value);
  return key ? t(key) : value;
}
const joinList = values => values.map(term).join(locale === "en" ? ", " : "、");
function scheduleText(value) {
  if (locale !== "en" || !value) return value;
  const month = /^每月\s*(\d+)\s*日$/.exec(value);
  if (month) return t("pattern.monthly", { value: month[1] });
  if (/^每周[一二三四五六日]$/.test(value)) return t("pattern.weekly", { value: term(value.slice(1)) });
  return term(value);
}

// Legacy records and SSE frames carry generated Chinese explanations. Recognize
// only complete templates and keep unrecognized messages and AI text intact.
const explanations = [
  ["done", /^(\w+) 完成 · (\d+\/\d+)$/, "source", "progress"],
  ["block", /^命中屏蔽词: (.+)$/],
  ["device", /^设备不符: 限安卓\/特定机型 \((.+)\)，当前设备为 (.+)$/, "model", "device"],
  ["min", /^金额过小: 预估 (.+) 元 < 门槛 (.+) 元$/, "amount", "min"],
  ["bank", /^未持卡银行（办卡参考）: (.+)$/],
  ["away", /^异地银行活动（补卡参考）: 活动限「(.+)」，你当前持有 (.+)$/, "region", "cards"],
  ["region", /^地区匹配: (.+)$/],
  ["matched", /^持卡命中：(.+)$/],
  ["off", /^未开启平台: (.+)$/],
  ["limit", /^平台地区不符: 限「(.+)」$/],
  ["both", /^平台与地区匹配: (.+) \((.+)\)$/, "platform", "region"],
  ["platform", /^常用平台匹配: (.+)$/],
  ["area", /^地区不符: 限「(.+)」$/],
  ["ai", /^AI精筛: (.+)$/s],
  ["exclude", /^活动排除(.+)户，请核实$/],
  ["requires", /^活动可能限(.+)，该地区持卡类型不符，请核实$/],
  ["inbox", /^收件箱:(.+)$/],
];
function explain(value) {
  if (locale !== "en" || typeof value !== "string" || !value) return value;
  if (domainKeys.has(value)) return term(value);
  const source = /^(kanong|qinfeng) (.+)$/.exec(value);
  if (source && domainKeys.has(source[2])) return source[1] + " · " + term(source[2]);
  for (const [key, re, a = "value", b] of explanations) {
    const match = re.exec(value);
    if (!match) continue;
    const first = ["requires", "exclude"].includes(key)
      ? match[1].replace(/户$/, "").split("/").map(term).join(" / ")
      : ["bank", "matched", "off", "both", "platform"].includes(key)
        ? match[1].split(/、|, /).map(term).join(", ") : match[1];
    const second = key === "away" ? match[2].split(", ").map(term).join(", ") : match[2];
    return t("pattern." + key, { [a]: first, [b]: second });
  }
  return value;
}

function localize(root) {
  for (const el of root.querySelectorAll("[data-i18n]")) el.textContent = t(el.dataset.i18n);
  for (const el of root.querySelectorAll("[data-aria]")) el.setAttribute("aria-label", t(el.dataset.aria));
  for (const el of root.querySelectorAll("[data-placeholder]")) el.placeholder = t(el.dataset.placeholder);
}
