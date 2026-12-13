// An activity's types (indicator labels) and their settings: whether a type
// is offered on new logs, and whether its amount is in the log's unit, its own
// unit ("bites" for solids) or not recorded. Manage edits them; the log sheet
// and its recent entries follow them.
// Rendering and reading only; type-options-actions.js handles their taps.
import { formatAmount } from "./metrics.js";
import { escapeHTML } from "./utils.js";

// Units offered for a type of its own. Any other unit a type already has stays
// on offer, so editing the activity keeps it.
export const TYPE_UNITS = ["bites", "spoons", "pieces", "g", "tsp", "tbsp", "pouches"];
export const NO_AMOUNT = "none";

export function typeOption(chore, label) {
  return chore?.indicatorOptions?.[label] || {};
}

export function isHiddenType(chore, label) {
  return !!typeOption(chore, label).hidden;
}

// The types a log sheet offers: the activity's, less those it hides. Editing a
// log also shows the log's own types, hidden or since removed, so an edit
// never drops them.
export function sheetTypes(chore, log = null) {
  const own = log?.indicators || [];
  const labels = (chore?.indicatorLabels || []).filter(label => !isHiddenType(chore, label) || own.includes(label));
  for (const label of own) if (!labels.includes(label)) labels.push(label);
  return labels;
}

// How a sheet records a type's amount: { kind: "log" } in the log's unit,
// { kind: "own", unit } in its own, or { kind: "none" }. A log keeps the unit
// it was recorded in, even after the activity's setting changes.
export function typeAmount(chore, label, log = null) {
  const recorded = log?.indicatorAmounts?.[label];
  if (recorded?.unit) return { kind: "own", unit: recorded.unit };
  if (log?.indicatorVolumes && label in log.indicatorVolumes) return { kind: "log" };
  const opt = typeOption(chore, label);
  if (opt.noAmount) return { kind: "none" };
  if (opt.unit) return { kind: "own", unit: opt.unit };
  return { kind: "log" };
}

// ─── Manage ───────────────────────────────────────────────────────────────────

function unitChoices(option) {
  const selected = option.noAmount ? NO_AMOUNT : (option.unit || "");
  const units = [...TYPE_UNITS];
  if (option.unit && !units.includes(option.unit)) units.unshift(option.unit);
  const choices = [["", "Activity's unit"], [NO_AMOUNT, "No amount"], ...units.map(u => [u, u])];
  return choices.map(([value, text]) =>
    `<option value="${escapeHTML(value)}"${value === selected ? " selected" : ""}>${escapeHTML(text)}</option>`).join("");
}

// One type in Manage: its name, whether new logs preselect it ("default") and
// offer it ("show"), and, for an amount activity, its amount's unit.
export function renderTypeRow(label, index, { isDefault = false, option = {}, amountMetric = false } = {}) {
  const shown = !option.hidden;
  const name = label ? ` for ${label}` : "";
  return `<div class="indicator-chip-row indicator-type-row${shown ? "" : " indicator-type-row--hidden"}" data-index="${index}">
      <input type="text" class="indicator-label-input input" data-index="${index}"
        value="${escapeHTML(label)}" placeholder="e.g. 💩 poo" maxlength="30" />
      <label class="indicator-default-toggle" title="Preselect when logging">
        <input type="checkbox" data-action="toggle-indicator-default" data-index="${index}"
          ${isDefault && shown ? " checked" : ""}${shown ? "" : " disabled"} />
        <span class="indicator-default-label">default</span>
      </label>
      <label class="indicator-default-toggle" title="Offer when logging. Logs that used it keep it.">
        <input type="checkbox" class="indicator-shown-toggle" data-action="toggle-type-shown" data-index="${index}"${shown ? " checked" : ""} />
        <span class="indicator-default-label">show</span>
      </label>
      <button type="button" class="indicator-remove-btn"
        data-action="remove-indicator-label" data-index="${index}"
        aria-label="Remove label">×</button>
      <label class="indicator-unit-choice${amountMetric ? "" : " hidden"}">
        <span class="indicator-unit-choice-label">Amount</span>
        <select class="select-input indicator-unit-select" aria-label="Amount${escapeHTML(name)}">${unitChoices(option)}</select>
      </label>
    </div>`;
}

// Manage's type rows as they stand, empty ones included: what the sheet
// renders from while it's open, so a re-render keeps what was changed.
export function readTypeRows(root) {
  return [...root.querySelectorAll("#indicator-labels-list .indicator-chip-row")].map(row => {
    const shown = row.querySelector(".indicator-shown-toggle")?.checked ?? true;
    const unit = row.querySelector(".indicator-unit-select")?.value || "";
    const option = {};
    if (!shown) option.hidden = true;
    if (unit === NO_AMOUNT) option.noAmount = true;
    else if (unit) option.unit = unit;
    return {
      label: row.querySelector(".indicator-label-input")?.value || "",
      isDefault: !!row.querySelector("[data-action='toggle-indicator-default']")?.checked,
      option,
    };
  });
}

// Reads Manage's types for saving: their labels, defaults and settings.
// Settings go only to labels that have any; a shown type in the activity's
// unit has none, and only an amount activity's types have units.
export function collectTypeSettings(root, metricType) {
  const indicatorLabels = [], indicatorDefaults = [], indicatorOptions = {};
  for (const row of readTypeRows(root)) {
    const label = row.label.trim();
    if (!label) continue;
    indicatorLabels.push(label);
    if (!row.option.hidden && row.isDefault) indicatorDefaults.push(label);
    const option = row.option.hidden ? { hidden: true } : {};
    if (metricType === "amount" && row.option.noAmount) option.noAmount = true;
    if (metricType === "amount" && row.option.unit) option.unit = row.option.unit;
    if (Object.keys(option).length) indicatorOptions[label] = option;
  }
  return { indicatorLabels, indicatorDefaults, indicatorOptions };
}

// ─── Log sheet: recent entries ────────────────────────────────────────────────

function entryPart(label, entry, chore, volumeUnit) {
  if (entry.indicatorVolumes?.[label] != null) return `${label} ${formatAmount(entry.indicatorVolumes[label], chore, volumeUnit)}`;
  const own = entry.indicatorAmounts?.[label];
  if (own) return `${label} ${own.amount} ${own.unit}`;
  return label;
}

export function entryText(entry, chore, volumeUnit) {
  return (entry.indicators || []).map(label => entryPart(label, entry, chore, volumeUnit)).join(" + ");
}

// A type activity's recent entries: each sets the sheet's types and amounts
// to one of its latest distinct logs.
export function renderRecentEntries(chore, entries, volumeUnit) {
  if (!entries?.length) return "";
  return `<p class="field-label">Recent</p><div class="chip-list">${entries.map((entry, i) =>
    `<button type="button" class="volume-recent-chip recent-entry-chip" data-action="apply-recent-entry" data-entry="${i}">${escapeHTML(entryText(entry, chore, volumeUnit))}</button>`
  ).join("")}</div>`;
}
