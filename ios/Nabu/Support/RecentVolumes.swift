import Foundation

/// Returns up to three distinct recent amounts (in canonical mL) logged for
/// the chore, most-recent-first, drawn from whatever logs are already in
/// state. Powers the recent-value chips (PWA Phase 5.3, `app.js`
/// `recentVolumesForChore`).
func recentVolumes(forChore choreId: Int, latest: ChoreLog?, sources: [ChoreLog]) -> [Int] {
    var logs = sources.filter { $0.choreId == choreId }
    if let latest = latest {
        logs.insert(latest, at: 0)
    }
    logs.sort { $0.completedAt > $1.completedAt }

    var seen = Set<Int>()
    var out: [Int] = []
    for log in logs {
        var vals: [Int] = []
        if let v = log.volumeML {
            vals.append(v)
        }
        if let indicatorVolumes = log.indicatorVolumes {
            // Sorted by label for determinism (JS object order is insertion
            // order; a Swift dictionary has none).
            for (_, v) in indicatorVolumes.sorted(by: { $0.key < $1.key }) where v > 0 {
                vals.append(v)
            }
        }
        for v in vals where v > 0 && !seen.contains(v) {
            seen.insert(v)
            out.append(v)
            if out.count >= 3 { return out }
        }
    }
    return out
}

/// Applies a recent amount without changing the selected indicator types.
func applyRecentVolumeSelection(
    _ ml: Int,
    hasIndicators: Bool,
    selectedIndicators: [String],
    indicatorVolumes: [String: Int],
    volumeML: Int?
) -> (indicatorVolumes: [String: Int], volumeML: Int?) {
    var updatedIndicatorVolumes = indicatorVolumes
    var updatedVolumeML = volumeML
    if !hasIndicators {
        updatedVolumeML = ml
    } else {
        for label in selectedIndicators {
            updatedIndicatorVolumes[label] = ml
        }
    }
    return (updatedIndicatorVolumes, updatedVolumeML)
}

// MARK: - Activity types (PWA `type-options.js`)

/// The types a log sheet offers: the activity's, less those it hides. Editing
/// a log also shows the log's own types, hidden or since removed, so an edit
/// never drops them.
func sheetTypes(_ chore: Chore, log: ChoreLog?) -> [String] {
    let own = log?.indicators ?? []
    var labels = chore.indicatorLabels.filter { !chore.option(for: $0).hidden || own.contains($0) }
    for label in own where !labels.contains(label) { labels.append(label) }
    return labels
}

/// How a sheet records a type's amount.
enum TypeAmount: Equatable {
    /// In the log's unit (mL or oz), kept in `indicatorVolumes`.
    case log
    /// In the type's own unit ("bites"), kept in `indicatorAmounts`.
    case own(String)
    /// Not recorded.
    case none
}

/// A log keeps the unit it was recorded in, even after the activity's
/// setting changes.
func typeAmount(_ chore: Chore, label: String, log: ChoreLog?) -> TypeAmount {
    if let recorded = log?.indicatorAmounts?[label], !recorded.unit.isEmpty { return .own(recorded.unit) }
    if log?.indicatorVolumes?[label] != nil { return .log }
    let option = chore.option(for: label)
    if option.noAmount { return .none }
    if !option.unit.isEmpty { return .own(option.unit) }
    return .log
}

/// A recent entry's chip text: "Formula 120 mL + Solids 3 bites".
func recentEntryText(_ entry: RecentEntry, chore: Chore, volumeUnit: String) -> String {
    entry.indicators.map { label in
        if let ml = entry.indicatorVolumes?[label] {
            return "\(label) \(formatChoreAmount(ml, chore: chore, volumeUnit: volumeUnit))"
        }
        if let own = entry.indicatorAmounts?[label] { return "\(label) \(own.amount) \(own.unit)" }
        return label
    }.joined(separator: " + ")
}

/// What tapping a recent entry sets: its types, and each type's amount as
/// input text. An amount in the log's unit converts to the sheet's unit; one
/// in its own unit is kept only while the type still records in that unit.
/// Every other type's amount is cleared. PWA `apply-recent-entry`.
func applyRecentEntry(_ entry: RecentEntry, chore: Chore, labels: [String], unit: String)
    -> (indicators: [String], volumeTexts: [String: String], ownTexts: [String: String]) {
    let selected = labels.filter { entry.indicators.contains($0) }
    var volumeTexts: [String: String] = [:]
    var ownTexts: [String: String] = [:]
    for label in labels {
        let on = selected.contains(label)
        switch typeAmount(chore, label: label, log: nil) {
        case .log:
            volumeTexts[label] = on ? AmountUnits.inputText(entry.indicatorVolumes?[label], unit: unit) : ""
        case .own(let own):
            if on, let recorded = entry.indicatorAmounts?[label], recorded.unit == own {
                ownTexts[label] = String(recorded.amount)
            } else {
                ownTexts[label] = ""
            }
        case .none:
            break
        }
    }
    return (selected, volumeTexts, ownTexts)
}

/// The units Manage offers a type of its own (PWA `TYPE_UNITS`).
let TYPE_UNITS = ["bites", "spoons", "pieces", "g", "tsp", "tbsp", "pouches"]

/// One of Manage's type rows: its label, whether new logs start with it, and
/// its settings.
struct TypeRow: Equatable {
    var label: String
    var isDefault: Bool
    var option: IndicatorOption

    static func rows(for chore: Chore) -> [TypeRow] {
        chore.indicatorLabels.map {
            TypeRow(label: $0, isDefault: chore.indicatorDefaults.contains($0), option: chore.option(for: $0))
        }
    }
}

/// Manage's types as saved: labels, defaults and settings (PWA
/// `collectTypeSettings`). Empty rows are skipped, a hidden type is never a
/// default, and only an amount activity's types have units.
func collectTypeSettings(_ rows: [TypeRow], metricType: String)
    -> (labels: [String], defaults: [String], options: [String: IndicatorOption]) {
    var labels: [String] = [], defaults: [String] = []
    var options: [String: IndicatorOption] = [:]
    for row in rows {
        let label = row.label.trimmingCharacters(in: .whitespaces)
        guard !label.isEmpty, !labels.contains(label) else { continue }
        labels.append(label)
        if row.isDefault && !row.option.hidden { defaults.append(label) }
        var option = IndicatorOption(hidden: row.option.hidden)
        if metricType == "amount" {
            option.noAmount = row.option.noAmount
            option.unit = row.option.noAmount ? "" : row.option.unit
        }
        if !option.isEmpty { options[label] = option }
    }
    return (labels, defaults, options)
}
