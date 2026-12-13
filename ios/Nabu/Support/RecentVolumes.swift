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

/// The choices a sheet offers for a type: the activity's, and the log's own
/// picks the type no longer offers, so an edit never drops them. PWA
/// `typeChoices`.
func typeChoices(_ chore: Chore, label: String, log: ChoreLog?) -> [String] {
    var choices = chore.option(for: label).choices
    for picked in log?.choiceLists[label] ?? [] where !choices.contains(picked) { choices.append(picked) }
    return choices
}

/// A type's choices at most (PWA `MAX_CHOICES`), each at most
/// `maxChoiceLength` characters, as the server checks.
let maxTypeChoices = 30
let maxChoiceLength = 30

/// Manage edits a type's choices as text separated by commas (or lines):
/// trimmed, without empty or repeated ones, within the server's limits. PWA
/// `parseChoices`.
func parseChoices(_ text: String) -> [String] {
    var out: [String] = []
    var seen = Set<String>()
    for part in text.split(whereSeparator: { $0 == "," || $0 == "\n" }) {
        let choice = String(part.trimmingCharacters(in: .whitespaces).prefix(maxChoiceLength))
            .trimmingCharacters(in: .whitespaces)
        guard !choice.isEmpty, !seen.contains(choice.lowercased()) else { continue }
        seen.insert(choice.lowercased())
        out.append(choice)
    }
    return Array(out.prefix(maxTypeChoices))
}

/// A type as Activity names it: its icon, and its choices if the log has any
/// ("🥣 carrot, chicken").
func typeShortName(_ label: String, log: ChoreLog) -> String {
    let icon = label.split(separator: " ").first.map(String.init) ?? ""
    let choices = (log.choiceLists[label] ?? []).joined(separator: ", ")
    return choices.isEmpty ? icon : "\(icon) \(choices)"
}

/// A recent entry's chip text: "Formula 120 mL + Solids banana 3 bites".
func recentEntryText(_ entry: RecentEntry, chore: Chore, volumeUnit: String) -> String {
    entry.indicators.map { label in
        let choices = (entry.choiceLists[label] ?? []).joined(separator: ", ")
        let name = choices.isEmpty ? label : "\(label) \(choices)"
        if let ml = entry.indicatorVolumes?[label] {
            return "\(name) \(formatChoreAmount(ml, chore: chore, volumeUnit: volumeUnit))"
        }
        if let own = entry.indicatorAmounts?[label] { return "\(name) \(own.amount) \(own.unit)" }
        return name
    }.joined(separator: " + ")
}

/// What tapping a recent entry sets: its types, and each type's amount as
/// input text. An amount in the log's unit converts to the sheet's unit; one
/// in its own unit is kept only while the type still records in that unit,
/// and a choice only while the type still offers it. Every other type's
/// amount and choices are cleared. PWA `apply-recent-entry`.
func applyRecentEntry(_ entry: RecentEntry, chore: Chore, labels: [String], unit: String)
    -> (indicators: [String], volumeTexts: [String: String], ownTexts: [String: String], choices: [String: [String]]) {
    let selected = labels.filter { entry.indicators.contains($0) }
    var volumeTexts: [String: String] = [:]
    var ownTexts: [String: String] = [:]
    var choices: [String: [String]] = [:]
    for label in labels {
        let on = selected.contains(label)
        let offered = chore.option(for: label).choices
        let picked = on ? offered.filter { (entry.choiceLists[label] ?? []).contains($0) } : []
        if !picked.isEmpty { choices[label] = picked }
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
    return (selected, volumeTexts, ownTexts, choices)
}

/// The units Manage offers a type of its own (PWA `TYPE_UNITS`).
let TYPE_UNITS = ["bites", "spoons", "pieces", "g", "tsp", "tbsp", "pouches"]

/// One of Manage's type rows: its label, whether new logs start with it, its
/// settings, and its choices as typed (`choicesText`, read by
/// collectTypeSettings) with whether their field is open.
struct TypeRow: Equatable {
    var label: String
    var isDefault: Bool
    var option: IndicatorOption
    var choicesText: String = ""
    var choicesOpen = false

    init(label: String, isDefault: Bool, option: IndicatorOption) {
        self.label = label
        self.isDefault = isDefault
        self.option = option
        choicesText = option.choices.joined(separator: ", ")
        choicesOpen = !option.choices.isEmpty
    }

    static func rows(for chore: Chore) -> [TypeRow] {
        chore.indicatorLabels.map {
            TypeRow(label: $0, isDefault: chore.indicatorDefaults.contains($0), option: chore.option(for: $0))
        }
    }
}

/// Manage's types as saved: labels, defaults and settings (PWA
/// `collectTypeSettings`). Empty rows are skipped, a hidden type is never a
/// default, and only an amount activity's types have units and choices.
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
            option.choices = parseChoices(row.choicesText)
        }
        if !option.isEmpty { options[label] = option }
    }
    return (labels, defaults, options)
}
