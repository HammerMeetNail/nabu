import XCTest
@testable import Nabu

/// Mirrors the PWA's `recentVolumesForChore` (app.js): up to three distinct
/// recent amounts in canonical mL, most-recent-first, from logs already in
/// state.
final class RecentVolumesTests: XCTestCase {

    private func log(id: Int, choreId: Int = 1, minutesAgo: Double,
                     volumeML: Int? = nil,
                     indicatorVolumes: [String: Int]? = nil) -> ChoreLog {
        let at = Date().addingTimeInterval(-minutesAgo * 60)
        return ChoreLog(
            id: id, householdId: 1, userId: 1, choreId: choreId,
            completedAt: at, note: "", indicators: [], slotHour: nil,
            createdAt: at, volumeML: volumeML, indicatorVolumes: indicatorVolumes
        )
    }

    func testNewestFirstDistinctCappedAtThree() {
        let sources = [
            log(id: 1, minutesAgo: 10, volumeML: 120),
            log(id: 2, minutesAgo: 20, volumeML: 90),
            log(id: 3, minutesAgo: 30, volumeML: 120), // duplicate, skipped
            log(id: 4, minutesAgo: 40, volumeML: 60),
            log(id: 5, minutesAgo: 50, volumeML: 45),  // beyond cap
        ]
        XCTAssertEqual(recentVolumes(forChore: 1, latest: nil, sources: sources), [120, 90, 60])
    }

    func testFiltersByChore() {
        let sources = [
            log(id: 1, choreId: 1, minutesAgo: 10, volumeML: 120),
            log(id: 2, choreId: 2, minutesAgo: 5, volumeML: 999),
        ]
        XCTAssertEqual(recentVolumes(forChore: 1, latest: nil, sources: sources), [120])
    }

    func testIncludesIndicatorVolumes() {
        let sources = [
            log(id: 1, minutesAgo: 10, indicatorVolumes: ["🍼 formula": 90, "🤱 breast": 0]),
        ]
        XCTAssertEqual(recentVolumes(forChore: 1, latest: nil, sources: sources), [90])
    }

    func testExcludesZeroAndNil() {
        let sources = [
            log(id: 1, minutesAgo: 10, volumeML: 0),
            log(id: 2, minutesAgo: 20),
        ]
        XCTAssertEqual(recentVolumes(forChore: 1, latest: nil, sources: sources), [])
    }

    func testLatestLogIncluded() {
        let latest = log(id: 9, minutesAgo: 1, volumeML: 150)
        let sources = [log(id: 1, minutesAgo: 10, volumeML: 120)]
        XCTAssertEqual(recentVolumes(forChore: 1, latest: latest, sources: sources), [150, 120])
    }

    func testEmptyState() {
        XCTAssertEqual(recentVolumes(forChore: 1, latest: nil, sources: []), [])
    }

    func testApplyingRecentVolumeOnlyUpdatesSelectedIndicator() {
        let selection = applyRecentVolumeSelection(
            150,
            hasIndicators: true,
            selectedIndicators: ["🍼 formula"],
            indicatorVolumes: [:],
            volumeML: nil
        )

        XCTAssertEqual(selection.indicatorVolumes, ["🍼 formula": 150])
        XCTAssertNil(selection.volumeML)
    }

    func testApplyingRecentVolumeFillsPlainVolumeForIndicatorFreeChore() {
        let selection = applyRecentVolumeSelection(
            150,
            hasIndicators: false,
            selectedIndicators: [],
            indicatorVolumes: [:],
            volumeML: nil
        )

        XCTAssertEqual(selection.volumeML, 150)
        XCTAssertTrue(selection.indicatorVolumes.isEmpty)
    }
}

/// Mirrors the PWA's `type-options.js`: hidden types, own units, no amount,
/// recent feeds and Manage's settings.
final class ActivityTypeTests: XCTestCase {
    private let formula = "🍼 formula", breast = "🤱 breast", solids = "🥣 solids", snack = "🍪 snack"

    private var feed: Chore {
        Chore(id: 1, householdId: 1, name: "Feed Baby", icon: "🍼", color: "#EC4899", sortOrder: 0,
              category: "feeding", isPredefined: true, predefinedKey: "Feed Baby", createdBy: nil,
              createdAt: Date(), indicatorLabels: [formula, breast, solids, snack],
              indicatorDefaults: [formula], hasVolumeML: true, metricType: "amount", metricUnit: "mL",
              indicatorOptions: [breast: IndicatorOption(hidden: true),
                                 solids: IndicatorOption(unit: "bites"),
                                 snack: IndicatorOption(noAmount: true)])
    }

    private func log(_ indicators: [String], volumes: [String: Int]? = nil,
                     amounts: [String: TypedAmount]? = nil) -> ChoreLog {
        ChoreLog(id: 1, householdId: 1, userId: 1, choreId: 1, completedAt: Date(), note: "",
                 indicators: indicators, slotHour: nil, createdAt: Date(), volumeML: nil,
                 indicatorVolumes: volumes, metricUnit: "mL", indicatorAmounts: amounts)
    }

    func testNewLogsLeaveHiddenTypesOff() {
        XCTAssertEqual(sheetTypes(feed, log: nil), [formula, solids, snack])
    }

    func testEditingALogKeepsItsHiddenAndRemovedTypes() {
        let old = log([breast, "🥛 cow"], volumes: [breast: 60, "🥛 cow": 30])
        XCTAssertEqual(sheetTypes(feed, log: old), [formula, breast, solids, snack, "🥛 cow"])
    }

    func testEachTypeRecordsItsAmountItsOwnWay() {
        XCTAssertEqual(typeAmount(feed, label: formula, log: nil), .log)
        XCTAssertEqual(typeAmount(feed, label: solids, log: nil), .own("bites"))
        XCTAssertEqual(typeAmount(feed, label: snack, log: nil), .none)
    }

    func testALogKeepsTheUnitItWasRecordedIn() {
        // Solids was logged in mL before it had a unit; snack in spoons.
        let old = log([solids, snack], volumes: [solids: 20], amounts: [snack: TypedAmount(amount: 2, unit: "spoons")])
        XCTAssertEqual(typeAmount(feed, label: solids, log: old), .log)
        XCTAssertEqual(typeAmount(feed, label: snack, log: old), .own("spoons"))
    }

    func testRecentEntryTextJoinsItsTypes() {
        let entry = RecentEntry(indicators: [formula, solids, snack], indicatorVolumes: [formula: 90],
                                indicatorAmounts: [solids: TypedAmount(amount: 3, unit: "bites")])
        XCTAssertEqual(recentEntryText(entry, chore: feed, volumeUnit: "ml"), "\(formula) 90 mL + \(solids) 3 bites + \(snack)")
    }

    func testApplyingARecentEntrySetsTypesAndAmounts() {
        let entry = RecentEntry(indicators: [formula, solids], indicatorVolumes: [formula: 90],
                                indicatorAmounts: [solids: TypedAmount(amount: 3, unit: "bites")])
        let applied = applyRecentEntry(entry, chore: feed, labels: sheetTypes(feed, log: nil), unit: "mL")
        XCTAssertEqual(applied.indicators, [formula, solids])
        XCTAssertEqual(applied.volumeTexts, [formula: "90"])
        XCTAssertEqual(applied.ownTexts, [solids: "3"])
    }

    func testARecentAmountInAnOldUnitIsNotApplied() {
        let entry = RecentEntry(indicators: [solids], indicatorVolumes: nil,
                                indicatorAmounts: [solids: TypedAmount(amount: 2, unit: "spoons")])
        let applied = applyRecentEntry(entry, chore: feed, labels: sheetTypes(feed, log: nil), unit: "mL")
        XCTAssertEqual(applied.indicators, [solids])
        XCTAssertEqual(applied.ownTexts[solids], "")
    }

    func testManageSavesSettingsOnlyWhereTheyApply() {
        var rows = TypeRow.rows(for: feed)
        rows[0].isDefault = true
        rows[1].isDefault = true // hidden: never a default
        rows.append(TypeRow(label: "  ", isDefault: false, option: IndicatorOption()))
        let amount = collectTypeSettings(rows, metricType: "amount")
        XCTAssertEqual(amount.labels, [formula, breast, solids, snack])
        XCTAssertEqual(amount.defaults, [formula])
        XCTAssertEqual(amount.options, [breast: IndicatorOption(hidden: true),
                                        solids: IndicatorOption(unit: "bites"),
                                        snack: IndicatorOption(noAmount: true)])
        // Without an amount, only "hidden" means anything.
        XCTAssertEqual(collectTypeSettings(rows, metricType: "none").options, [breast: IndicatorOption(hidden: true)])
    }

    // MARK: Choices

    private var withFoods: Chore {
        var options = feed.indicatorOptions
        options[solids] = IndicatorOption(unit: "bites", choices: ["banana", "avocado"])
        return Chore(id: feed.id, householdId: feed.householdId, name: feed.name, icon: feed.icon, color: feed.color,
                     sortOrder: 0, category: "", isPredefined: false, predefinedKey: nil, createdBy: nil, createdAt: Date(),
                     indicatorLabels: feed.indicatorLabels, indicatorDefaults: feed.indicatorDefaults, hasVolumeML: true,
                     metricType: "amount", metricUnit: "mL", indicatorOptions: options)
    }

    func testChoicesParseLikeThePWA() {
        XCTAssertEqual(parseChoices(" banana, avocado,, Banana ,oatmeal \npear"), ["banana", "avocado", "oatmeal", "pear"])
        XCTAssertEqual(parseChoices((0..<40).map { "f\($0)" }.joined(separator: ",")).count, 30)
        XCTAssertEqual(parseChoices(String(repeating: "x", count: 40)), [String(repeating: "x", count: 30)])
    }

    private func foodLog(single: [String: String]? = nil, lists: [String: [String]]? = nil) -> ChoreLog {
        ChoreLog(id: 1, householdId: 1, userId: 1, choreId: feed.id, completedAt: Date(), note: "", indicators: [solids],
                 slotHour: nil, createdAt: Date(), volumeML: nil, indicatorVolumes: nil, indicatorChoices: single, indicatorChoiceLists: lists)
    }

    func testEditingALogKeepsChoicesTheTypeNoLongerOffers() {
        XCTAssertEqual(typeChoices(withFoods, label: solids, log: nil), ["banana", "avocado"])
        // A log from before a type could have several has one choice.
        let old = foodLog(single: [solids: "kiwi"])
        XCTAssertEqual(typeChoices(withFoods, label: solids, log: old), ["banana", "avocado", "kiwi"])
        XCTAssertEqual(typeShortName(solids, log: old), "🥣 kiwi")
        XCTAssertEqual(typeShortName(formula, log: old), "🍼")
        let several = foodLog(single: [solids: "kiwi, banana"], lists: [solids: ["kiwi", "banana"]])
        XCTAssertEqual(typeChoices(withFoods, label: solids, log: several), ["banana", "avocado", "kiwi"])
        XCTAssertEqual(typeShortName(solids, log: several), "🥣 kiwi, banana")
    }

    /// A log's lists win over its one-per-type words, even emptied by an edit.
    func testChoiceListsWinOverTheirWords() {
        XCTAssertEqual(foodLog(single: [solids: "carrot, chicken"], lists: [solids: ["carrot", "chicken"]]).choiceLists, [solids: ["carrot", "chicken"]])
        XCTAssertEqual(foodLog(single: [solids: "banana"], lists: [:]).choiceLists, [:])
        XCTAssertEqual(foodLog(single: [solids: "banana", formula: ""]).choiceLists, [solids: ["banana"]])
        XCTAssertEqual(foodLog().choiceLists, [:])
    }

    func testRecentEntriesNameAndApplyChoices() {
        let entry = RecentEntry(indicators: [formula, solids], indicatorVolumes: [formula: 90],
                                indicatorAmounts: [solids: TypedAmount(amount: 3, unit: "bites")],
                                indicatorChoices: [solids: "avocado, banana"], indicatorChoiceLists: [solids: ["avocado", "banana"]])
        XCTAssertEqual(recentEntryText(entry, chore: withFoods, volumeUnit: "ml"), "\(formula) 90 mL + \(solids) avocado, banana 3 bites")
        // Picked in the order the type offers them.
        XCTAssertEqual(applyRecentEntry(entry, chore: withFoods, labels: sheetTypes(withFoods, log: nil), unit: "mL").choices, [solids: ["banana", "avocado"]])
        // A food the type no longer offers isn't picked; the rest are.
        let gone = RecentEntry(indicators: [solids], indicatorVolumes: nil, indicatorAmounts: nil, indicatorChoiceLists: [solids: ["kiwi", "avocado"]])
        XCTAssertEqual(applyRecentEntry(gone, chore: withFoods, labels: sheetTypes(withFoods, log: nil), unit: "mL").choices, [solids: ["avocado"]])
        let none = RecentEntry(indicators: [solids], indicatorVolumes: nil, indicatorAmounts: nil, indicatorChoices: [solids: "kiwi"])
        XCTAssertEqual(applyRecentEntry(none, chore: withFoods, labels: sheetTypes(withFoods, log: nil), unit: "mL").choices, [:])
        // A recent entry from a server before lists names its one choice.
        let before = RecentEntry(indicators: [solids], indicatorVolumes: nil, indicatorAmounts: nil, indicatorChoices: [solids: "banana"])
        XCTAssertEqual(recentEntryText(before, chore: withFoods, volumeUnit: "ml"), "\(solids) banana")
    }

    /// A log queued before lists shows its one choice while it waits.
    func testAQueuedLogKeepsItsChoices() {
        let old = CreateLogRequest(choreId: feed.id, note: nil, indicators: [solids], date: nil, hour: nil, completedAt: nil, volumeML: nil,
                                   userId: nil, indicatorVolumes: nil, followUpMinutes: nil, followUpTime: nil, indicatorChoices: [solids: "pear"])
        XCTAssertEqual(PendingLog(body: old, fallbackUserId: 1).indicatorChoiceLists, [solids: ["pear"]])
        let new = CreateLogRequest(choreId: feed.id, note: nil, indicators: [solids], date: nil, hour: nil, completedAt: nil, volumeML: nil,
                                   userId: nil, indicatorVolumes: nil, followUpMinutes: nil, followUpTime: nil, indicatorChoiceLists: [solids: ["carrot", "chicken"]])
        XCTAssertEqual(PendingLog(body: new, fallbackUserId: 1).indicatorChoiceLists, [solids: ["carrot", "chicken"]])
    }

    func testManageSavesChoicesOnlyForAnAmountActivity() {
        var rows = TypeRow.rows(for: withFoods)
        XCTAssertEqual(rows[2].choicesText, "banana, avocado")
        XCTAssertTrue(rows[2].choicesOpen)
        XCTAssertFalse(rows[0].choicesOpen, "a type without choices offers to add them")
        rows[2].choicesText = "banana, avocado, oatmeal, "
        rows[0].choicesText = "Brand A"
        let amount = collectTypeSettings(rows, metricType: "amount").options
        XCTAssertEqual(amount[solids], IndicatorOption(unit: "bites", choices: ["banana", "avocado", "oatmeal"]))
        XCTAssertEqual(amount[formula], IndicatorOption(choices: ["Brand A"]))
        XCTAssertNil(collectTypeSettings(rows, metricType: "none").options[solids])
        let data = try? JSONEncoder().encode(IndicatorOption(choices: ["pear"]))
        XCTAssertEqual(data.flatMap { String(data: $0, encoding: .utf8) }, #"{"choices":["pear"]}"#)
    }

    func testOptionsEncodeOnlyWhatIsSet() throws {
        let data = try JSONEncoder().encode([solids: IndicatorOption(unit: "bites"), breast: IndicatorOption(hidden: true)])
        let json = try JSONSerialization.jsonObject(with: data) as? [String: [String: Any]]
        XCTAssertEqual(json?[solids]?.keys.sorted(), ["unit"])
        XCTAssertEqual(json?[breast]?.keys.sorted(), ["hidden"])
    }

    func testAnOlderServerAnswerDecodes() throws {
        let chore = try apiDecoder.decode(Chore.self, from: Data("""
        {"id":1,"householdId":1,"name":"Feed Baby","icon":"🍼","color":"#EC4899","sortOrder":0,"category":"feeding",
         "isPredefined":true,"createdAt":"2026-01-02T03:04:05Z","hasVolumeML":true}
        """.utf8))
        XCTAssertTrue(chore.indicatorOptions.isEmpty)
        let recent = try apiDecoder.decode(RecentAmountsResponse.self, from: Data(#"{"amounts":[90]}"#.utf8))
        XCTAssertEqual(recent.entries, [])
    }
}
