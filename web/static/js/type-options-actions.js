// Taps on an activity's types: Manage's "show" toggle and the log sheet's
// recent entries (see type-options.js).
import { registerActions } from "./actions.js";
import { state } from "./app-core.js";
import { amountInputValue } from "./metrics.js";
import { setNumberInputEnabled, syncNumberInput } from "./number-input.js";
import { renderChoicesField } from "./type-options.js";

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
      const choice = row?.querySelector(".indicator-choice-select");
      if (choice) {
        const picked = entry.indicatorChoices?.[label];
        choice.value = on && [...choice.options].some(o => o.value === picked) ? picked : "";
        choice.disabled = choice.hidden = !on;
      }
    });
    sheet.querySelectorAll(".recent-entry-chip").forEach(chip => chip.classList.toggle("volume-recent-chip--active", chip === el));
    if (draft) draft.indicatorSelection = [...selected];
  },
});
