"use strict";

function formShell(name, content, submit, extra = "") {
  const isFilter = name === "filters";
  return h`<form data-form="${name}" autocomplete="off">
    <div class="sheet-scroll">${content}<p class="form-error" role="alert"></p></div>
    <footer class="sheet-actions">${extra || action("close", t("general.cancel"))}
      <button class="primary" type="submit" ${!isFilter && h`data-write`}>${submit}</button>
    </footer>
  </form>`;
}
function amountInput(id, value, required = false) {
  return h`<input type="number" id="${id}" value="${value}" step=".01" min="0" inputmode="decimal" placeholder="0.00" ${required && h`required`}>`;
}
function bankField(id, value) {
  const choices = unique([...records(state.db.profile.cards).map(c => c.bank), ...state.db.claims.map(c => c.bank_or_platform),
    "工商银行", "农业银行", "建设银行", "中国银行", "交通银行", "招商银行", "邮储银行", "中信银行", "微信立减金", "支付宝", "云闪付", "中国移动", "其他"]);
  return h`<label>${t("general.bank")}<input id="${id}" value="${value}" list="bankSuggestions" placeholder="${t("general.generic")}"></label>
    <datalist id="bankSuggestions">${choices.map(v => h`<option value="${v}" label="${term(v)}"></option>`)}</datalist>`;
}
function itemDefaults(item) {
  return {
    source_item_id: item.id, source_url: item.url, category: item.category, title: item.title,
    bank_or_platform: item.banks[0] || "通用", face_value_yuan: item.estimated_amount, actual_income_yuan: item.estimated_amount,
    wool_type: labelFor({ cash_alipay: "cashback", other: "coupon" }, item.category, "instant_discount"),
    note: list(item.matched_cards)[0] || "",
  };
}
function benefitDefaults(b) {
  return {
    source_url: b.source_url, title: b.title, bank_or_platform: b.bank_or_platform,
    face_value_yuan: b.estimated_value, actual_income_yuan: b.estimated_value, note: b.region === "全国" ? "" : b.region,
  };
}
function claimForm(c) {
  const sync = state.db.profile.wealth_sync;
  return formShell("claim", h`
    <div class="fields">
      <label class="wide">${t("claim.title")}<input id="claimTitle" value="${c.title}" placeholder="${t("claim.name")}" required></label>
      <label>${t("claim.date")}<input type="date" id="claimDate" value="${c.record_date || state.db.today}" max="${state.db.today}" required></label>
      ${bankField("claimBank", c.bank_or_platform)}
      <label>${t("claim.type")}<select id="claimWoolType">${selectOptions(TYPES, c.wool_type || "instant_discount")}</select></label>
      <label>${t("claim.status")}<select id="claimStatus">${selectOptions(STATUSES, c.status || "sold")}</select></label>
      <label id="claimActualWrap">${t("claim.income")}${amountInput("claimActualIncome", c.actual_income_yuan)}</label>
      <label>${t("claim.value")}${amountInput("claimFaceValue", c.face_value_yuan)}</label>
      <label>${t("claim.expense")}${amountInput("claimCost", c.cost_yuan ?? 0, true)}</label>
      <label class="wide">${t("general.note")}<textarea rows="2" id="claimNote" placeholder="${t("claim.note")}">${c.note}</textarea></label>
    </div>
    <p class="preview" id="claimPreview" aria-live="polite"></p>
    <p class="help">${sync?.enabled && sync?.auto_sync ? t("claim.remote") : t("claim.local")}</p>`,
  c.id ? t("claim.change") : t("claim.save"));
}
function previewClaim() {
  const status = $("claimStatus").value;
  $("claimActualWrap").hidden = status !== "sold";
  $("claimActualIncome").disabled = status !== "sold";
  $("claimActualIncome").required = status === "sold";
  $("claimFaceValue").required = status === "pending";
  const value = net({ status, cost_yuan: $("claimCost").value, actual_income_yuan: $("claimActualIncome").value });
  $("claimPreview").textContent = status === "pending" ? t("claim.pending", { value: money($("claimFaceValue").value) }) : t("claim.net", { value: cash(value) });
}
function textInput(id) {
  return $(id).value.trim();
}
function requiredTitle(id) {
  const title = textInput(id);
  if (!title) {
    $(id).focus();
    throw new Error(t("claim.require"));
  }
  return title;
}
function readClaim(c) {
  const status = $("claimStatus").value;
  const actual = status === "sold" ? numeric($("claimActualIncome").value) : 0;
  return {
    id: c.id || "", category: c.category || "bank", source_item_id: c.source_item_id || "", source_url: httpURL(c.source_url),
    title: requiredTitle("claimTitle"), bank_or_platform: textInput("claimBank") || "通用",
    record_date: $("claimDate").value, wool_type: $("claimWoolType").value, status,
    cost_yuan: numeric($("claimCost").value), actual_income_yuan: actual,
    face_value_yuan: $("claimFaceValue").value === "" ? actual : numeric($("claimFaceValue").value),
    note: textInput("claimNote"),
  };
}
function settleForm(c) {
  return formShell("settle", h`<h3>${c.title}</h3><p class="help">${t("claim.face")} ${money(c.face_value_yuan)} · ${t("claim.cost")} ${money(c.cost_yuan)}</p>
    <label>${t("claim.amount")}${amountInput("settleAmount", c.face_value_yuan, true)}</label>`, t("claim.confirm"));
}
function benefitForm(b, promote = false) {
  const cycle = b.cycle || "monthly";
  return formShell(promote ? "promote" : "benefit", h`
    ${promote && h`<h3>${b.title}</h3><p class="help">${t("recurring.auto")}</p>`}
    <div class="fields">
      ${!promote && h`<label class="wide">${t("claim.title")}<input id="benTitle" value="${b.title}" required></label>
        ${bankField("benBank", b.bank_or_platform)}
        <label>${t("deals.region")}<input id="benRegion" value="${b.region || "全国"}"></label>
        <label>${t("recurring.tier")}<input id="benTier" value="${b.required_tier || "不限"}"></label>
        <label>${t("recurring.threshold")}<input id="benThreshold" value="${b.threshold_desc}"></label>`}
      <label>${t("recurring.cycle")}<select id="benCycle">${selectOptions(CYCLES, cycle)}</select></label>
      <label>${t("recurring.value")}${amountInput("benValue", b.estimated_value ?? 0, true)}</label>
      <label>${t("recurring.reset")}<input id="benRefreshDay" value="${b.refresh_day}" placeholder="${t("recurring.default")}"></label>
      <label id="benMonth">${t("recurring.month")}<input type="number" id="benDayOfMonth" min="1" max="31" inputmode="numeric" value="${b.reminder_day_of_month || 1}"></label>
      <label id="benWeek">${t("recurring.weekday")}<select id="benWeekday">${selectOptions({ MO: t("day.MO"), TU: t("day.TU"), WE: t("day.WE"), TH: t("day.TH"), FR: t("day.FR"), SA: t("day.SA"), SU: t("day.SU") }, b.reminder_weekday || "MO")}</select></label>
      <label class="wide">${t("deals.path")}<textarea rows="2" id="benPath" placeholder="${t("recurring.path")}">${b.claim_path}</textarea></label>
      <label class="wide">${t("general.note")}<textarea id="benNotes" rows="2">${b.notes}</textarea></label>
    </div>`, promote ? t("deals.promote") : t("recurring.save"));
}
function showCycleFields() {
  const cycle = $("benCycle").value;
  $("benMonth").hidden = $("benDayOfMonth").disabled = cycle !== "monthly";
  $("benWeek").hidden = $("benWeekday").disabled = cycle !== "weekly";
}
function readBenefit(b, promote = false) {
  const cycle = $("benCycle").value;
  const day = numeric($("benDayOfMonth").value) || 1;
  const week = $("benWeekday");
  const refresh = { monthly: `每月${day}日`, weekly: `每${ZH["day." + week.value]}`, daily: "每日" };
  const fields = {
    cycle, refresh_day: textInput("benRefreshDay") || refresh[cycle],
    reminder_day_of_month: cycle === "monthly" ? day : null, reminder_weekday: cycle === "weekly" ? week.value : null,
    estimated_value: numeric($("benValue").value), claim_path: textInput("benPath"), notes: textInput("benNotes"),
  };
  if (promote) return fields;
  return {
    ...fields, id: b.id || "", title: requiredTitle("benTitle"), bank_or_platform: textInput("benBank") || "通用",
    region: textInput("benRegion") || "全国", required_tier: textInput("benTier") || "不限", threshold_desc: textInput("benThreshold"),
    claimed_periods: list(b.claimed_periods), status: b.status || "active", source_url: httpURL(b.source_url), last_verified: b.last_verified || "",
  };
}

function importForm() {
  return formShell("import", h`
    <label>${t("deals.source")}<select id="ingestSource"><option value="qinfeng">${t("import.qinfeng")}</option><option value="manual">${t("import.manual")}</option></select></label>
    <label>${t("import.content")}<textarea id="ingestTextarea" rows="8" required placeholder="${t("import.paste")}"></textarea></label>
    <p class="help">${t("import.help")}</p>
    <p id="ingestResultBox" role="status"></p>`, t("import.submit"), action("inbox", t("import.inbox"), "import", "", "", true));
}
function scanSettings() {
  const { scan, db } = state;
  const interval = db.profile.scan_interval_minutes ?? 0;
  return h`<div class="sheet-scroll">
    <h3>${scanLabel(scan)}</h3>
    <p class="help">${t("scan.previous")} ${scan.last_scan_at || t("scan.empty")} · ${t("scan.stats", { total: scan.fetched_threads || 0, added: scan.new_count || 0 })}</p>
    ${list(scan.errors).map(error => h`<p class="warn">${explain(error)}</p>`)}
    <label>${t("scan.interval")}
      <select id="quickIntervalSelect" data-write>${[...new Set([0, 5, 10, 15, 30, 60, interval])].sort((a, b) => a - b)
        .map(n => h`<option value="${n}" ${n === interval && h`selected`}>${n ? t("scan.every", { count: n }) : t("scan.pause")}</option>`)}</select>
    </label>
    <p class="help">${t("scan.help")}</p>
    <h3>${t("scan.manual")}</h3><div class="actions">
      ${action("scan", t("scan.all"), "scan", "all", "primary", true)}
      ${action("scan", t("scan.kanong"), "", "kanong", "", true)}
      ${action("scan", t("scan.qinfeng"), "", "qinfeng", "", true)}
    </div>
    <h3>${t("scan.maintenance")}</h3><div class="actions">
      ${action("refresh", t("general.refresh"), "sync")}
      ${action("enrich-all", t("deals.images"), "image", "", "", true)}
      ${action("recompute", t("scan.recompute"), "settings", "", "", true)}
    </div>
  </div>`;
}
function shortcuts() {
  return h`<div class="sheet-scroll"><dl>
    <dt><kbd>/</kbd></dt><dd>${t("keys.search")}</dd>
    <dt><kbd>1</kbd> – <kbd>3</kbd></dt><dd>${t("keys.switch")}</dd>
    ${!state.db.readOnly && h`<dt><kbd>N</kbd></dt><dd>${t("claim.log")}</dd>`}
    <dt><kbd>?</kbd></dt><dd>${t("keys.help")}</dd>
    <dt><kbd>Esc</kbd></dt><dd>${t("keys.close")}</dd>
  </dl></div>`;
}
function cardFields(card = {}) {
  const tiers = unique(["一类", "二类", "三类", "信用卡", card.tier]);
  const id = card.id || `card-${crypto.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`}`;
  return h`<div class="bank-row" data-card-id="${id}">
    <label><span data-i18n="settings.bank">${t("settings.bank")}</span><input class="card-bank" value="${card.bank}" required></label>
    <label><span data-i18n="settings.region">${t("settings.region")}</span><input class="card-region" value="${card.region}" required></label>
    <label><span data-i18n="settings.province">${t("settings.province")}</span><input class="card-province" value="${card.province}"></label>
    <label><span data-i18n="settings.tier">${t("settings.tier")}</span><select class="card-tier">${selectOptions(Object.fromEntries(tiers.map(value => [value, term(value)])), card.tier || "一类")}</select></label>
    <label><span data-i18n="general.note">${t("general.note")}</span><input class="card-note" value="${card.note}"></label>
    ${iconButton("remove-card", t("settings.remove"), "trash", id, true)}
  </div>`;
}
function profileTab(key) {
  for (const section of $("profileForm").querySelectorAll("[data-panel]")) section.hidden = section.dataset.panel !== key;
  for (const tab of $("manageSubTabs").querySelectorAll("button")) tab.setAttribute("aria-pressed", String(tab.dataset.value === key));
}
function fillProfile(p) {
  localize(sheet);
  $("uiLanguage").value = localeChoice;
  const notify = p.notify || {}, llm = p.llm || {}, wealth = p.wealth_sync || {};
  $("profDevice").value = p.device || "iPhone";
  $("profLivingRegions").value = list(p.living_regions).join("，");
  $("profPlatforms").value = list(p.platforms).join("，");
  $("profBlockedKeywords").value = list(p.blocked_keywords).join("，");
  $("profMinAmount").value = p.min_amount ?? 0;
  $("profScanInterval").value = p.scan_interval_minutes ?? 0;
  $("notifyEnabled").checked = Boolean(notify.enabled);
  $("notifyDesktopToast").checked = Boolean(notify.desktop_toast);
  $("notifyLanguage").value = notify.language === "en" ? "en" : "zh-CN";
  $("notifyChannel").value = notify.channel || "none";
  $("notifyMinAmount").value = notify.min_push_amount ?? 5;
  $("llmEnabled").checked = Boolean(llm.enabled);
  $("llmModel").value = llm.model || "";
  $("wealthEnabled").checked = Boolean(wealth.enabled);
  $("wealthAutoSync").checked = wealth.auto_sync !== false;
  const privateFields = {
    notifyKey: notify.endpoint_or_key, llmApiKey: llm.api_key, llmBaseUrl: llm.base_url,
    wealthUsername: wealth.username, wealthPassword: wealth.password, wealthBaseUrl: wealth.base_url,
  };
  for (const [id, configured] of Object.entries(privateFields)) {
    $(id).value = "";
    $(id).dataset.placeholder = configured ? "settings.configured" : "settings.missing";
    $(id).placeholder = t($(id).dataset.placeholder);
  }
  $("cardsTableBody").innerHTML = h`${records(p.cards).map(cardFields)}`;
  $("profileFields").disabled = state.db.readOnly;
  profileTab("cards");
}
function readWealth(p) {
  return {
    enabled: $("wealthEnabled").checked, auto_sync: $("wealthAutoSync").checked,
    base_url: textInput("wealthBaseUrl").replace(/\/+$/, "") || p.wealth_sync?.base_url || "",
    username: textInput("wealthUsername") || p.wealth_sync?.username || "",
    password: $("wealthPassword").value,
  };
}
function readProfile(p) {
  const csv = id => textInput(id).split(/[，,]/).map(s => s.trim()).filter(Boolean);
  const cards = Array.from($("cardsTableBody").children).map(row => {
    const field = name => row.querySelector(`.card-${name}`).value.trim();
    if (!field("bank") || !field("region")) {
      profileTab("cards");
      throw new Error(t("settings.requireBank"));
    }
    return { id: row.dataset.cardId, bank: field("bank"), region: field("region"),
      province: field("province"), tier: field("tier"), note: field("note") };
  });
  return {
    device: $("profDevice").value, living_regions: csv("profLivingRegions"), platforms: csv("profPlatforms"),
    blocked_keywords: csv("profBlockedKeywords"), cards,
    min_amount: numeric($("profMinAmount").value), scan_interval_minutes: numeric($("profScanInterval").value),
    notify: {
      enabled: $("notifyEnabled").checked, channel: $("notifyChannel").value, language: $("notifyLanguage").value,
      desktop_toast: $("notifyDesktopToast").checked, min_push_amount: numeric($("notifyMinAmount").value),
      endpoint_or_key: textInput("notifyKey"),
    },
    llm: { enabled: $("llmEnabled").checked, model: textInput("llmModel"),
      api_key: textInput("llmApiKey"), base_url: textInput("llmBaseUrl") || p.llm?.base_url || "" },
    wealth_sync: readWealth(p),
  };
}
