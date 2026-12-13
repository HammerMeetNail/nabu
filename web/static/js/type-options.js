// An activity's types (indicator labels) and their settings: whether a type
// is offered on new logs, whether its amount is in the log's unit, its own
// unit ("bites" for solids) or not recorded, and a list to pick from when
// logging it (the foods a baby eats as solids). Manage edits them; the log sheet
// and its recent entries follow them.
// Rendering and reading only; type-options-actions.js handles their taps.
import { formatAmount } from "./metrics.js";
import { escapeHTML } from "./utils.js";

// Units offered for a type of its own. Any other unit a type already has stays
// on offer, so editing the activity keeps it.
export const TYPE_UNITS = ["bites", "spoons", "pieces", "g", "tsp", "tbsp", "pouches"];
export const NO_AMOUNT = "none";

// A type's choices: at most MAX_CHOICES, each at most MAX_CHOICE_LENGTH
// characters (as the server checks).
export const MAX_CHOICES = 30;
export const MAX_CHOICE_LENGTH = 30;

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

// What a log or recent entry picked from each type's choices: its lists
// (indicatorChoiceLists, "carrot" and "chicken"), or, in a log from before a
// type could have several, its one choice per type (indicatorChoices). Where
// a log has lists (an edit can leave them empty), its one-per-type field is
// only their words for older apps.
export function choiceLists(entry) {
  const out = {};
  const lists = entry?.indicatorChoiceLists;
  if (lists && typeof lists === "object") {
    for (const [label, picked] of Object.entries(lists)) {
      if (Array.isArray(picked)) out[label] = picked.filter(choice => typeof choice === "string" && choice);
    }
    return out;
  }
  for (const [label, choice] of Object.entries(entry?.indicatorChoices || {})) {
    if (typeof choice === "string" && choice) out[label] = [choice];
  }
  return out;
}

export function pickedChoices(entry, label) {
  return choiceLists(entry)[label] || [];
}

// A type's picks as words: "carrot, chicken".
export function choicesText(entry, label) {
  return pickedChoices(entry, label).join(", ");
}

// What a type's choices field shows: the picks, in the order the type offers
// them, or "Choose…" while there are none.
export function choicesSummary(choices, picked) {
  const chosen = new Set(picked);
  const shown = choices.filter(choice => chosen.has(choice));
  return shown.length ? shown.join(", ") : "Choose…";
}

// A touch screen picks a type's choices in the phone's own list (iOS's wheel
// with checkmarks, Android's dialog); a mouse in a list under the field.
export function usesNativeChoicePicker() {
  return typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
}

// The choices a sheet offers for a type: the activity's, and the log's own
// picks the type no longer offers, so an edit never drops them.
export function typeChoices(chore, label, log = null) {
  const choices = [...(typeOption(chore, label).choices || [])];
  for (const picked of pickedChoices(log, label)) {
    if (!choices.includes(picked)) choices.push(picked);
  }
  return choices;
}

// Manage edits a type's choices as text separated by commas (or lines):
// trimmed, without empty or repeated ones, within the server's limits.
export function parseChoices(text) {
  const out = [], seen = new Set();
  for (const part of String(text || "").split(/[,\n]/)) {
    const choice = [...part.trim()].slice(0, MAX_CHOICE_LENGTH).join("").trim();
    if (!choice || seen.has(choice.toLowerCase())) continue;
    seen.add(choice.toLowerCase());
    out.push(choice);
  }
  return out.slice(0, MAX_CHOICES);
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

// A type's choices in Manage: a field once it has some or they're being
// added, otherwise a button that opens it, so types without choices stay short.
export function renderChoicesField(label, { open = false, text = "", hidden = false } = {}) {
  const name = label ? ` for ${label}` : "";
  if (!open) {
    return `<div class="indicator-unit-choice indicator-choices-add${hidden ? " hidden" : ""}">
        <button type="button" class="indicator-choices-add-btn" data-action="show-type-choices" aria-label="Add choices${escapeHTML(name)}">+ Add choices</button>
      </div>`;
  }
  return `<label class="indicator-unit-choice indicator-choices-choice${hidden ? " hidden" : ""}">
        <span class="indicator-unit-choice-label">Choices</span>
        <textarea class="input indicator-choices-input" rows="2" aria-label="Choices${escapeHTML(name)}, separated by commas"
          placeholder="e.g. banana, avocado, oatmeal" maxlength="1000">${escapeHTML(text)}</textarea>
      </label>`;
}

// One type in Manage: its name, whether new logs preselect it ("default") and
// offer it ("show"), and, for an amount activity, its amount's unit and its
// choices. choicesText is the choices as typed and choicesOpen whether their
// field is open, which a re-render keeps.
export function renderTypeRow(label, index, { isDefault = false, option = {}, amountMetric = false, choicesText = null, choicesOpen = false } = {}) {
  const text = choicesText ?? (option.choices || []).join(", ");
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
      ${renderChoicesField(label, { open: choicesOpen || !!text, text, hidden: !amountMetric })}
    </div>`;
}

// Manage's type rows as they stand, empty ones included: what the sheet
// renders from while it's open, so a re-render keeps what was changed.
export function readTypeRows(root) {
  return [...root.querySelectorAll("#indicator-labels-list .indicator-chip-row")].map(row => {
    const shown = row.querySelector(".indicator-shown-toggle")?.checked ?? true;
    const unit = row.querySelector(".indicator-unit-select")?.value || "";
    const choicesInput = row.querySelector(".indicator-choices-input");
    const choicesText = choicesInput?.value || "";
    const option = {};
    if (!shown) option.hidden = true;
    if (unit === NO_AMOUNT) option.noAmount = true;
    else if (unit) option.unit = unit;
    const choices = parseChoices(choicesText);
    if (choices.length) option.choices = choices;
    return {
      label: row.querySelector(".indicator-label-input")?.value || "",
      isDefault: !!row.querySelector("[data-action='toggle-indicator-default']")?.checked,
      option,
      choicesText,
      choicesOpen: !!choicesInput,
    };
  });
}

// Reads Manage's types for saving: their labels, defaults and settings.
// Settings go only to labels that have any; a shown type in the activity's
// unit has none, and only an amount activity's types have units and choices.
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
    if (metricType === "amount" && row.option.choices) option.choices = row.option.choices;
    if (Object.keys(option).length) indicatorOptions[label] = option;
  }
  return { indicatorLabels, indicatorDefaults, indicatorOptions };
}

// ─── Log sheet: recent entries ────────────────────────────────────────────────

function entryPart(label, entry, chore, volumeUnit) {
  const choice = choicesText(entry, label);
  const name = choice ? `${label} ${choice}` : label;
  if (entry.indicatorVolumes?.[label] != null) return `${name} ${formatAmount(entry.indicatorVolumes[label], chore, volumeUnit)}`;
  const own = entry.indicatorAmounts?.[label];
  if (own) return `${name} ${own.amount} ${own.unit}`;
  return name;
}

export function entryText(entry, chore, volumeUnit) {
  return (entry.indicators || []).map(label => entryPart(label, entry, chore, volumeUnit)).join(" + ");
}

// A type activity's recent entries: each sets the sheet's types, amounts and
// choices to one of its latest distinct logs.
export function renderRecentEntries(chore, entries, volumeUnit) {
  if (!entries?.length) return "";
  return `<p class="field-label">Recent</p><div class="chip-list">${entries.map((entry, i) =>
    `<button type="button" class="volume-recent-chip recent-entry-chip" data-action="apply-recent-entry" data-entry="${i}">${escapeHTML(entryText(entry, chore, volumeUnit))}</button>`
  ).join("")}</div>`;
}
