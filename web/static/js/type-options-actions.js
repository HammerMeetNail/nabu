// Taps on an activity's types: Manage's "show" toggle, and the log sheet's
// recent entries and choices (see type-options.js).
import { registerActions } from "./actions.js";
import { state } from "./app-core.js";
import { amountInputValue } from "./metrics.js";
import { setNumberInputEnabled, syncNumberInput } from "./number-input.js";
import { choicesSummary, pickedChoices, renderChoicesField } from "./type-options.js";

registerActions("change", {
  // A hidden type can't be preselected.
  "toggle-type-shown": (_event, el) => {
    const row = el.closest(".indicator-chip-row");
    const defaultBox = row?.querySelector("[data-action='toggle-indicator-default']");
    row?.classList.toggle("indicator-type-row--hidden", !el.checked);
    if (!defaultBox) return;
    defaultBox.disabled = !el.checked;
    if (!el.checked) defaultBox.checked = false;
  },
});

// What is picked in each type's choices on the sheet, so a re-render of the
// open sheet keeps it. A type's select holds its picks, whichever list
// picked them.
function choiceSelection(sheet) {
  const out = {};
  sheet.querySelectorAll(".indicator-choices").forEach(group => {
    const select = group.querySelector(".indicator-choice-select");
    if (select) out[group.dataset.indicator] = [...select.selectedOptions].map(option => option.value);
  });
  return out;
}

// Shows a type's picks in its field and its list, and keeps them in the draft.
function syncChoices(group) {
  const select = group.querySelector(".indicator-choice-select");
  if (!select) return;
  const options = [...select.options];
  const text = group.querySelector(".choice-field-text");
  if (text) text.textContent = choicesSummary(options.map(o => o.value), options.filter(o => o.selected).map(o => o.value));
  group.querySelectorAll('.choice-menu input[type="checkbox"]').forEach(box => {
    box.checked = options.some(o => o.selected && o.value === box.value);
  });
  const sheet = group.closest(".bottom-sheet");
  if (sheet && state.activeSheetData) state.activeSheetData.choiceSelection = choiceSelection(sheet);
}

function setChoicesOpen(group, open) {
  const menu = group?.querySelector(".choice-menu");
  if (!menu) return;
  menu.hidden = !open;
  group.querySelector(".choice-field")?.setAttribute("aria-expanded", String(open));
  if (open) placeChoices(group, menu);
}

// A type's list opens down from its field, or up when the sheet's visible
// part has more room above, and no taller than that room: the sheet scrolls,
// and its Log row stays over its foot.
function placeChoices(group, menu) {
  const sheet = group.closest(".bottom-sheet");
  const field = group.querySelector(".choice-field");
  if (!sheet || !field) return;
  const box = sheet.getBoundingClientRect(), at = field.getBoundingClientRect();
  const actions = sheet.querySelector(".sheet-actions")?.getBoundingClientRect();
  const foot = Math.min(box.bottom, window.innerHeight, actions?.height ? actions.top : Infinity);
  const head = Math.max(box.top, 0);
  const below = foot - at.bottom - 8, above = at.top - head - 8;
  const wanted = Math.min(menu.scrollHeight, 264);
  const up = below < wanted && above > below;
  menu.classList.toggle("choice-menu--up", up);
  menu.style.maxHeight = `${Math.max(120, Math.min(264, up ? above : below))}px`;
}

// A type's list closes on Escape, back on its field, on a press outside it,
// and when Tab takes focus out of it. Escape is caught on the window, ahead of
// the sheet's own (sheets.js, on the document), so it closes the list and
// leaves the sheet open. Safari doesn't focus a checkbox it clicks, so focus
// leaving for nowhere (no relatedTarget) doesn't close it: a tick would land
// on whatever was under the closed list.
if (typeof document !== "undefined") {
  window.addEventListener("keydown", event => {
    if (event.key !== "Escape") return;
    const group = document.querySelector(".choice-menu:not([hidden])")?.closest(".indicator-choices");
    if (!group) return;
    event.preventDefault();
    event.stopPropagation();
    setChoicesOpen(group, false);
    group.querySelector(".choice-field")?.focus();
  }, true);
  document.addEventListener("pointerdown", event => {
    document.querySelectorAll(".choice-menu:not([hidden])").forEach(menu => {
      const group = menu.closest(".indicator-choices");
      if (group && !group.contains(event.target)) setChoicesOpen(group, false);
    });
  }, true);
  document.addEventListener("focusout", event => {
    const group = event.target.closest?.(".indicator-choices");
    if (group && event.relatedTarget && !group.contains(event.relatedTarget)) setChoicesOpen(group, false);
  });
}

function setAmount(input, value, enabled) {
  setNumberInputEnabled(input, enabled);
  input.value = value;
  syncNumberInput(input);
}

registerActions("click", {
  // Opens a type's choices field in Manage.
  "show-type-choices": (event, el) => {
    event.preventDefault();
    const add = el.closest(".indicator-choices-add");
    const row = add?.closest(".indicator-chip-row");
    if (!add || !row) return;
    const label = row.querySelector(".indicator-label-input")?.value.trim() || "";
    add.outerHTML = renderChoicesField(label, { open: true });
    row.querySelector(".indicator-choices-input")?.focus();
  },
  // A recent entry sets the sheet's types to its own, and each type's amount
  // and choice to the entry's (an own-unit amount only while the type keeps
  // that unit).
  "apply-recent-entry": (event, el) => {
    event.preventDefault();
    const sheet = el.closest(".bottom-sheet");
    const draft = state.activeSheetData;
    const entry = state.recentEntries?.[draft?.choreId]?.[Number(el.dataset.entry)];
    if (!sheet || !entry) return;
    const logUnit = sheet.querySelector("#log-metric-unit")?.value || "mL";
    const selected = new Set(entry.indicators || []);
    sheet.querySelectorAll(".sheet-indicator-row [data-action='toggle-indicator']").forEach(chip => {
      const label = chip.dataset.label;
      const on = selected.has(label);
      chip.classList.toggle("log-chip--on", on);
      chip.setAttribute("aria-pressed", String(on));
      const row = chip.closest(".indicator-row");
      const volume = row?.querySelector(".indicator-volume-select");
      if (volume) setAmount(volume, on ? amountInputValue(entry.indicatorVolumes?.[label] ?? null, logUnit) : "", on);
      const own = row?.querySelector(".indicator-own-amount");
      if (own) {
        const recorded = entry.indicatorAmounts?.[label];
        const unit = own.closest(".indicator-own-field")?.dataset.unit;
        setAmount(own, on && recorded?.unit === unit ? String(recorded.amount) : "", on);
      }
      const choices = row?.querySelector(".indicator-choices");
      if (choices) {
        const picked = new Set(on ? pickedChoices(entry, label) : []);
        choices.querySelectorAll(".indicator-choice-select option").forEach(option => { option.selected = picked.has(option.value); });
        syncChoices(choices);
        setChoicesOpen(choices, false);
        choices.hidden = !on;
      }
    });
    sheet.querySelectorAll(".recent-entry-chip").forEach(chip => chip.classList.toggle("volume-recent-chip--active", chip === el));
    if (draft) {
      draft.indicatorSelection = [...selected];
      draft.choiceSelection = choiceSelection(sheet);
    }
  },
  // A type's choices field opens its list under it, or closes it.
  "open-choices": (event, el) => {
    event.preventDefault();
    const group = el.closest(".indicator-choices");
    const menu = group?.querySelector(".choice-menu");
    if (!menu) {
      // The phone's own list: the select over the field takes the tap.
      group?.querySelector(".indicator-choice-select")?.showPicker?.();
      return;
    }
    setChoicesOpen(group, menu.hidden);
    if (!menu.hidden) menu.querySelector("input")?.focus();
  },
});

registerActions("change", {
  // The phone's own list picked a type's choices: carrot and chicken.
  "pick-choices": (_event, el) => {
    const group = el.closest(".indicator-choices");
    if (group) syncChoices(group);
  },
  // A tick in a type's list turns a choice on or off.
  "tick-choice": (_event, el) => {
    const group = el.closest(".indicator-choices");
    const option = [...(group?.querySelector(".indicator-choice-select")?.options || [])].find(o => o.value === el.value);
    if (!option) return;
    option.selected = el.checked;
    syncChoices(group);
  },
});
