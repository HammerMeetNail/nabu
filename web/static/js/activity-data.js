import { loadHistory, loadMoreHistory } from "./today.js";
import { captureScope } from "./request-scope.js";
import { localDateStr } from "./utils.js";
import { registerActions } from "./actions.js";
import { state as appState, rerender } from "./app-core.js";

const FILTER_SECTIONS = ["people", "chores"];
// Folds or unfolds one section of the Activity filter panel. Only the panel's
// layout changes: the selections in a folded section still apply.
export function toggleActivityFilterSection(state, section) {
  if (!FILTER_SECTIONS.includes(section)) return;
  const sections = { people: false, chores: true, ...(state.historyFilterSections || {}) };
  state.historyFilterSections = { ...sections, [section]: !sections[section] };
}

registerActions("click", {
  "toggle-history-filter-section"(event, el) {
    event.preventDefault();
    toggleActivityFilterSection(appState, el.dataset.section);
    rerender();
  },
});

function query(state) {
  return [(state.historySearch || "").trim(), [...(state.historyChoreFilter || [])].sort(), [...(state.historyUserFilter || [])].sort()];
}
export function setActivityChoreFilter(state, filter) { return setActivityFilters(state, { chores: filter }); }
export function setActivityUserFilter(state, filter) { return setActivityFilters(state, { users: filter }); }
export function setActivityFilters(state, { chores = state.historyChoreFilter, users = state.historyUserFilter } = {}) {
  const reload = state.historyLoading && !state.historyBefore;
  state.historyChoreFilter = chores;
  state.historyUserFilter = users;
  captureScope(state, "activity");
  // Chore and member selection filter the loaded rows locally. Keep the page boundary,
  // but release loading state owned by any now-obsolete request.
  state.historyQuery = JSON.stringify(query(state));
  state.historyLoading = false;
  state._historyLoadingMore = false;
  state.historyError = null;
  return reload;
}
export function prepareActivity(state) {
  const key = JSON.stringify(query(state));
  if (state.historyQuery === key) return false;
  captureScope(state, "activity"); // invalidate an in-flight older query now, before debounce
  state.historyQuery = key;
  state.historyLogs = [];
  state.historyBefore = null;
  state.historyHasMore = false;
  state.historyError = null;
  state.historyLoading = true;
  state._historyLoadingMore = false;
  return true;
}
export async function loadActivity(state, { append = false, preservePages = false } = {}) {
  if (prepareActivity(state)) append = false;
  const search = (state.historySearch || "").trim();
  if (append && (search || !state.historyBefore || state._historyLoadingMore)) return;
  const before = state.historyBefore, previous = state.historyLogs || [], hadMore = state.historyHasMore;
  const scope = captureScope(state, "activity", () => query(state));
  state.historyError = null;
  state.historyLoading = !append;
  state._historyLoadingMore = append;
  try {
    const data = append ? await loadMoreHistory(before) : await loadHistory(search);
    if (!scope.current()) return;
    if (!data || !Array.isArray(data.logs)) throw new Error("Could not read Activity. Please retry.");
    let logs = data.logs, nextBefore = data.start || null, hasMore = !!data.hasMore;
    if (append) {
      const ids = new Set(previous.map(log => log.id));
      logs = [...previous, ...logs.filter(log => !ids.has(log.id))];
    } else if (preservePages && !search && before && nextBefore && before < nextBefore) {
      const ids = new Set(logs.map(log => log.id));
      logs = [...logs, ...previous.filter(log => {
        const date = log.logDate?.slice(0,10) || (log.completedAt ? localDateStr(new Date(log.completedAt)) : "");
        return date && date < nextBefore && !ids.has(log.id);
      })];
      nextBefore = before; hasMore = hadMore;
    }
    state.historyLogs = logs;
    state.historyBefore = nextBefore;
    state.historyHasMore = hasMore;
  } catch (err) {
    if (scope.current()) state.historyError = err.message || "Could not load Activity. Please retry.";
  } finally {
    if (scope.current()) { state.historyLoading = false; state._historyLoadingMore = false; }
  }
}
