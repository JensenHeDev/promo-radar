"use strict";

function formShell(name, content, submit, extra = "") {
  const isFilter = name === "filters";
  return h`<form data-form="${name}" autocomplete="off">
    <div class="sheet-scroll">${content}<p class="form-error" role="alert"></p></div>
    <footer class="sheet-actions">${extra || action("close", "取消")}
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
  return h`<label>银行或平台<input id="${id}" value="${value}" list="bankSuggestions" placeholder="通用"></label>
    <datalist id="bankSuggestions">${choices.map(v => h`<option value="${v}"></option>`)}</datalist>`;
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
      <label class="wide">活动名称<input id="claimTitle" value="${c.title}" placeholder="填写活动名称" required></label>
      <label>领取日期<input type="date" id="claimDate" value="${c.record_date || state.db.today}" max="${state.db.today}" required></label>
      ${bankField("claimBank", c.bank_or_platform)}
      <label>类型<select id="claimWoolType">${selectOptions(TYPES, c.wool_type || "instant_discount")}</select></label>
      <label>状态<select id="claimStatus">${selectOptions(STATUSES, c.status || "sold")}</select></label>
      <label id="claimActualWrap">实际收入（元）${amountInput("claimActualIncome", c.actual_income_yuan)}</label>
      <label>标称面值（元）${amountInput("claimFaceValue", c.face_value_yuan)}</label>
      <label>成本（元）${amountInput("claimCost", c.cost_yuan ?? 0, true)}</label>
      <label class="wide">备注<textarea rows="2" id="claimNote" placeholder="领取条件、核销方式等">${c.note}</textarea></label>
    </div>
    <p class="preview" id="claimPreview" aria-live="polite"></p>
    <p class="help">${sync?.enabled && sync?.auto_sync ? "保存后会自动同步到个人资产管理。" : "保存到本地账本。可在管理中设置资产同步。"}</p>`,
  c.id ? "保存修改" : "保存记录");
}
function previewClaim() {
  const status = $("claimStatus").value;
  $("claimActualWrap").hidden = status !== "sold";
  $("claimActualIncome").disabled = status !== "sold";
  $("claimActualIncome").required = status === "sold";
  $("claimFaceValue").required = status === "pending";
  const value = net({ status, cost_yuan: $("claimCost").value, actual_income_yuan: $("claimActualIncome").value });
  $("claimPreview").textContent = status === "pending" ? `待核销 ${money($("claimFaceValue").value)}，暂不计入收益` : `本笔净收益 ${cash(value)}`;
}
function textInput(id) {
  return $(id).value.trim();
}
function requiredTitle(id) {
  const title = textInput(id);
  if (!title) {
    $(id).focus();
    throw new Error("请填写活动名称");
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
  return formShell("settle", h`<h3>${c.title}</h3><p class="help">面值 ${money(c.face_value_yuan)} · 成本 ${money(c.cost_yuan)}</p>
    <label>核销实际收入（元）${amountInput("settleAmount", c.face_value_yuan, true)}</label>`, "确认核销");
}
function benefitForm(b, promote = false) {
  const cycle = b.cycle || "monthly";
  return formShell(promote ? "promote" : "benefit", h`
    ${promote && h`<h3>${b.title}</h3><p class="help">银行、地区和卡种将从线报中提取。</p>`}
    <div class="fields">
      ${!promote && h`<label class="wide">活动名称<input id="benTitle" value="${b.title}" required></label>
        ${bankField("benBank", b.bank_or_platform)}
        <label>适用地区<input id="benRegion" value="${b.region || "全国"}"></label>
        <label>所需卡种<input id="benTier" value="${b.required_tier || "不限"}"></label>
        <label>领取门槛<input id="benThreshold" value="${b.threshold_desc}"></label>`}
      <label>领取周期<select id="benCycle">${selectOptions(CYCLES, cycle)}</select></label>
      <label>单次估值（元）${amountInput("benValue", b.estimated_value ?? 0, true)}</label>
      <label>刷新时间描述<input id="benRefreshDay" value="${b.refresh_day}" placeholder="按周期自动填写"></label>
      <label id="benMonth">每月提醒日（1–31）<input type="number" id="benDayOfMonth" min="1" max="31" inputmode="numeric" value="${b.reminder_day_of_month || 1}"></label>
      <label id="benWeek">每周提醒日<select id="benWeekday">${selectOptions({ MO: "周一", TU: "周二", WE: "周三", TH: "周四", FR: "周五", SA: "周六", SU: "周日" }, b.reminder_weekday || "MO")}</select></label>
      <label class="wide">领取路径<textarea rows="2" id="benPath" placeholder="App → 首页 → 领取">${b.claim_path}</textarea></label>
      <label class="wide">备注<textarea id="benNotes" rows="2">${b.notes}</textarea></label>
    </div>`, promote ? "加入周期打卡" : "保存活动");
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
  const refresh = { monthly: `每月${day}日`, weekly: `每${week.selectedOptions[0].textContent}`, daily: "每日" };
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
    <label>来源<select id="ingestSource"><option value="qinfeng">清风线报 · 微信记录</option><option value="manual">其他手动导入</option></select></label>
    <label>线报内容<textarea id="ingestTextarea" rows="8" required placeholder="粘贴聊天记录或活动文字"></textarea></label>
    <p class="help">自动拆分消息、去重并按卡包规则分类。</p>
    <p id="ingestResultBox" role="status"></p>`, "导入并分类", action("inbox", "扫描 inbox", "import", "", "", true));
}
function scanSettings() {
  const { scan, db } = state;
  const interval = db.profile.scan_interval_minutes ?? 0;
  return h`<div class="sheet-scroll">
    <h3>${scanLabel(scan)}</h3>
    <p class="help">上次扫描 ${scan.last_scan_at || "暂无记录"} · 抓取 ${scan.fetched_threads || 0} 条 · 新增 ${scan.new_count || 0} 条</p>
    ${list(scan.errors).map(error => h`<p class="warn">${error}</p>`)}
    <label>自动扫描间隔
      <select id="quickIntervalSelect" data-write>${[...new Set([0, 5, 10, 15, 30, 60, interval])].sort((a, b) => a - b)
        .map(n => h`<option value="${n}" ${n === interval && h`selected`}>${n ? `每 ${n} 分钟` : "暂停自动扫描"}</option>`)}</select>
    </label>
    <p class="help">夜间自动降频。可在卡包与规则中填写其他间隔。</p>
    <h3>手动扫描</h3><div class="actions">
      ${action("scan", "全部来源", "scan", "all", "primary", true)}
      ${action("scan", "卡农", "", "kanong", "", true)}
      ${action("scan", "清风", "", "qinfeng", "", true)}
    </div>
    <h3>数据维护</h3><div class="actions">
      ${action("refresh", "刷新数据", "sync")}
      ${action("enrich-all", "补全缺图", "image", "", "", true)}
      ${action("recompute", "重新匹配", "settings", "", "", true)}
    </div>
  </div>`;
}
function shortcuts() {
  return h`<div class="sheet-scroll"><dl>
    <dt><kbd>/</kbd></dt><dd>搜索线报或领取记录</dd>
    <dt><kbd>1</kbd> – <kbd>3</kbd></dt><dd>切换线报、打卡和收益台账</dd>
    ${!state.db.readOnly && h`<dt><kbd>N</kbd></dt><dd>记一笔</dd>`}
    <dt><kbd>?</kbd></dt><dd>查看快捷键</dd>
    <dt><kbd>Esc</kbd></dt><dd>关闭窗口</dd>
  </dl></div>`;
}
function cardFields(card = {}) {
  const tiers = unique(["一类", "二类", "三类", "信用卡", card.tier]);
  const id = card.id || `card-${crypto.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`}`;
  return h`<div class="bank-row" data-card-id="${id}">
    <label>银行<input class="card-bank" value="${card.bank}" required></label>
    <label>开户地区<input class="card-region" value="${card.region}" required></label>
    <label>所属省份<input class="card-province" value="${card.province}"></label>
    <label>账户类型<select class="card-tier">${selectOptions(Object.fromEntries(tiers.map(t => [t, t])), card.tier || "一类")}</select></label>
    <label>备注<input class="card-note" value="${card.note}"></label>
    ${iconButton("remove-card", "移除银行卡", "trash", id, true)}
  </div>`;
}
function profileTab(key) {
  for (const section of $("profileForm").querySelectorAll("[data-panel]")) section.hidden = section.dataset.panel !== key;
  for (const tab of $("manageSubTabs").querySelectorAll("button")) tab.setAttribute("aria-pressed", String(tab.dataset.value === key));
}
function fillProfile(p) {
  const notify = p.notify || {}, llm = p.llm || {}, wealth = p.wealth_sync || {};
  $("profDevice").value = p.device || "iPhone";
  $("profLivingRegions").value = list(p.living_regions).join("，");
  $("profPlatforms").value = list(p.platforms).join("，");
  $("profBlockedKeywords").value = list(p.blocked_keywords).join("，");
  $("profMinAmount").value = p.min_amount ?? 0;
  $("profScanInterval").value = p.scan_interval_minutes ?? 0;
  $("notifyEnabled").checked = Boolean(notify.enabled);
  $("notifyDesktopToast").checked = Boolean(notify.desktop_toast);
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
    $(id).placeholder = configured ? "已配置，留空沿用" : "尚未配置";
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
      throw new Error("请填写每张卡的银行和开户地区");
    }
    return { id: row.dataset.cardId, bank: field("bank"), region: field("region"),
      province: field("province") || field("region"), tier: field("tier"), note: field("note") };
  });
  return {
    device: $("profDevice").value, living_regions: csv("profLivingRegions"), platforms: csv("profPlatforms"),
    blocked_keywords: csv("profBlockedKeywords"), cards,
    min_amount: numeric($("profMinAmount").value), scan_interval_minutes: numeric($("profScanInterval").value),
    notify: {
      enabled: $("notifyEnabled").checked, channel: $("notifyChannel").value,
      desktop_toast: $("notifyDesktopToast").checked, min_push_amount: numeric($("notifyMinAmount").value),
      endpoint_or_key: textInput("notifyKey"),
    },
    llm: { enabled: $("llmEnabled").checked, model: textInput("llmModel"),
      api_key: textInput("llmApiKey"), base_url: textInput("llmBaseUrl") || p.llm?.base_url || "" },
    wealth_sync: readWealth(p),
  };
}
