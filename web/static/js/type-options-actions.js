// Taps on an activity's types: Manage's "show" toggle, and the log sheet's
// recent entries and choices (see type-options.js).
import { registerActions } from "./actions.js";
import { state } from "./app-core.js";
import { amountInputValue } from "./metrics.js";
import { setNumberInputEnabled, syncNumberInput } from "./number-input.js";
import { pickedChoices, renderChoicesField } from "./type-options.js";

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
// open sheet keeps it.
function choiceSelection(sheet) {
  const out = {};
  sheet.querySelectorAll(".indicator-choices").forEach(group => {
    out[group.dataset.indicator] = [...group.querySelectorAll('.choice-chip[aria-pressed="true"]')].map(chip => chip.dataset.choice);
  });
  return out;
}

function pressChoice(chip, on) {
  chip.classList.toggle("choice-chip--on", on);
  chip.setAttribute("aria-pressed", String(on));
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
        choices.querySelectorAll(".choice-chip").forEach(chip => pressChoice(chip, picked.has(chip.dataset.choice)));
        choices.hidden = !on;
      }
    });
    sheet.querySelectorAll(".recent-entry-chip").forEach(chip => chip.classList.toggle("volume-recent-chip--active", chip === el));
    if (draft) {
      draft.indicatorSelection = [...selected];
      draft.choiceSelection = choiceSelection(sheet);
    }
  },
  // A type's choice on the log sheet: each is on or off, so a feed can be
  // carrot and chicken.
  "toggle-choice": (event, el) => {
    event.preventDefault();
    pressChoice(el, el.getAttribute("aria-pressed") !== "true");
    const sheet = el.closest(".bottom-sheet");
    if (sheet && state.activeSheetData) state.activeSheetData.choiceSelection = choiceSelection(sheet);
  },
});
