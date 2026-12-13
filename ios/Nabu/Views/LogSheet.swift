import SwiftUI

/// The subject to preselect when opening a *new* log sheet: echo the
/// latest log's subject when it is still one of the chore's subjects
/// (e.g. the previously selected cat on Cat Meds). A subject that was
/// removed from the chore, or a latest log without a subject, preselects
/// nothing. PWA parity with `renderLogSheet`'s `cachedSubject`.
func initialSubjectForNewLog(_ chore: Chore, latestLogs: [Int: ChoreLog]) -> String? {
    guard !chore.subjects.isEmpty else { return nil }
    guard let latest = latestLogs[chore.id], let subject = latest.subject, !subject.isEmpty else { return nil }
    return chore.subjects.contains(subject) ? subject : nil
}

/// The amount to preselect when opening a *new* log sheet for a plain amount
/// chore (one without types, e.g. a medication dose): the latest log's amount,
/// but only when it was recorded in the sheet's unit. Type chores (Feed Baby)
/// echo per-type amounts instead. PWA parity with `renderLogSheet`'s
/// `cachedAmount`.
func initialAmountForNewLog(_ chore: Chore, latestLogs: [Int: ChoreLog], unit: String) -> Int? {
    guard chore.hasVolumeML, chore.indicatorLabels.isEmpty, let latest = latestLogs[chore.id] else { return nil }
    guard latest.metricUnit == nil || latest.metricUnit == unit else { return nil }
    return latest.volumeML
}

struct LogSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    let state: AppState
    let chore: Chore
    let log: ChoreLog?
    let logStore: LogStore
    /// Called after a new log is created on the server, so the presenter can
    /// show the undo toast. Queued (offline) logs have no server ID to undo.
    var onLogged: ((ChoreLog) -> Void)?

    @State private var selectedUnit = ""
    @State private var note = ""
    @State private var submissionKey = UUID().uuidString
    @State private var submissionStarted = false
    @State private var recentAmounts: [Int] = []
    @State private var recentEntries: [RecentEntry] = []
    /// Amounts of types with their own unit ("bites"), as typed.
    @State private var ownAmountTexts: [String: String] = [:]
    /// What's picked from each type's choices: carrot and chicken for solids.
    @State private var choiceSelections: [String: [String]] = [:]
    @FocusState private var focusedAmount: String?
    @State private var amountText = ""
    @State private var indicatorAmountTexts: [String: String] = [:]
    @State private var durationSeconds: Int?
    @State private var didInitialize = false
    @State private var title = ""
    @State private var rating: Int = 0
    @State private var selectedIndicators: [String] = []
    @State private var indicatorVolumes: [String: Int] = [:]
    @State private var volumeML: Int? = nil
    @State private var selectedSubject: String? = nil
    @State private var selectedUserId: Int?
    @State private var whenDate: Date = TestHooks.reviewDate ?? Date()
    @State private var isSaving = false
    @State private var errorMessage: String?
    @State private var followUpDays: Int = 0
    @State private var followUpHours: Int = 0
    @State private var followUpMins: Int = 0

    private var isEditing: Bool { log != nil }
    private var volumeUnit: String { selectedUnit.lowercased() == "oz" ? "oz" : "ml" }
    private var isVolume: Bool { chore.hasVolumeML && ["", "ml", "oz"].contains(selectedUnit.lowercased()) }
    private var amountLabel: String { "Amount" }

    var body: some View {
        NavigationStack {
            Form {
                Group {
                if hasWhenPicker {
                    Section {
                        DatePicker("When", selection: $whenDate)
                            .datePickerStyle(.compact)
                            .accessibilityIdentifier("when-picker")
                    }
                }

                if !chore.subjects.isEmpty {
                    Section("Who") {
                        subjectChips
                    }
                }

                if chore.hasVolumeML {
                    Picker("Unit", selection: $selectedUnit) {
                        ForEach(AmountUnits.options(selectedUnit), id: \.self) { unit in Text(unit).tag(unit) }
                    }.pickerStyle(.menu).accessibilityIdentifier("log-unit-picker")
                }
                // A type activity (Feed Baby) offers whole recent feeds, types
                // and amounts together; any other amount activity, amounts.
                if chore.hasVolumeML && hasIndicators && !recentEntries.isEmpty {
                    Section("Recent") {
                        recentEntryChips
                    }
                } else if chore.hasVolumeML && !hasIndicators && !recentVolumeValues.isEmpty {
                    Section("Recent") {
                        recentVolumeChips
                    }
                }

                if hasIndicators && chore.hasVolumeML && !sheetLabels.isEmpty {
                    Section("Type") {
                        ForEach(sheetLabels, id: \.self) { label in
                            let isOn = selectedIndicators.contains(label)
                            if stacksRows {
                                typeRow(label, isOn: isOn, stacked: true)
                            } else {
                                // Beside its amount only where the type's name
                                // fits on one line there; otherwise a long word
                                // ("supplementation" at the largest standard
                                // size) was broken mid-word (PWA
                                // `fitIndicatorRows`).
                                ViewThatFits(in: .horizontal) {
                                    typeRow(label, isOn: isOn, stacked: false)
                                    typeRow(label, isOn: isOn, stacked: true)
                                }
                            }
                        }
                    }
                } else if hasIndicators && !sheetLabels.isEmpty {
                    Section("How did it go?") {
                        chipGrid
                    }
                }

                // Volume-only chores (no indicators, but hasVolumeML)
                if chore.hasVolumeML && !hasIndicators {
                    Section(amountLabel) {
                        volumePicker()
                    }
                }

                if chore.metricType == "duration" {
                    Section("Duration (seconds)") {
                        HStack {
                            TextField("Optional", value: $durationSeconds, format: .number)
                                .keyboardType(.numberPad)
                                .focused($focusedAmount, equals: "duration")
                                .accessibilityIdentifier("duration-seconds")
                            NumberChoiceButton(text: Binding(
                                get: { durationSeconds.map(String.init) ?? "" },
                                set: { durationSeconds = Int($0) }
                            ), title: "Choose duration", kind: .duration) { focusedAmount = nil }
                        }
                    }
                }
                if !isEditing && chore.metricType == "duration" {
                    Section {
                        Button {
                            startTimer()
                        } label: {
                            Label("Start timer", systemImage: "play.fill")
                                .frame(maxWidth: .infinity)
                                .fontWeight(.semibold)
                        }
                        .accessibilityIdentifier("start-timer-button")
                    } footer: {
                        Text("Records elapsed time. Stop from the timer chip up top.")
                    }
                }

                if chore.hasRating {
                    Section("Title") {
                        TextField("Enter a title...", text: $title)
                    }
                    Section("Rating") {
                        let layout = rowLayout()
                        layout {
                            // The stars grow with the text up to the first
                            // accessibility size; past that five don't fit a row.
                            StarRatingView(rating: $rating)
                                .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                            if !stacksRows { Spacer() }
                            if rating > 0 {
                                Button("clear") { rating = 0 }
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .buttonStyle(.plain)
                            }
                        }
                    }
                }

                if state.members.count > 1 {
                    Section("Done by") {
                        Picker("Done by", selection: Binding(
                            get: { selectedUserId ?? state.user?.id },
                            set: { selectedUserId = $0 }
                        )) {
                            ForEach(state.members) { member in
                                Text(member.displayName.isEmpty ? member.email : member.displayName)
                                    .tag(Optional(member.userId))
                            }
                        }
                        .pickerStyle(.menu)
                    }
                }

                if !isEditing && chore.followUpEnabled {
                    Section("Follow-up in") {
                        let layout = rowLayout(spacing: 6)
                        layout {
                            Picker("Days", selection: $followUpDays) {
                                ForEach(0..<15, id: \.self) { d in Text("\(d)d").tag(d) }
                            }
                            .pickerStyle(.menu)
                            Picker("Hours", selection: $followUpHours) {
                                ForEach(0..<24, id: \.self) { h in Text("\(h)h").tag(h) }
                            }
                            .pickerStyle(.menu)
                            Picker("Mins", selection: $followUpMins) {
                                ForEach([0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55], id: \.self) { m in
                                    Text("\(m)m").tag(m)
                                }
                            }
                            .pickerStyle(.menu)
                        }
                    }
                }

                Section("Note") {
                    TextField("Add a note...", text: $note, axis: .vertical)
                        .lineLimit(2...4)
                }

                }
                .disabled(isSaving || submissionStarted)

                if isEditing, let logId = log?.id {
                    Section {
                        Button("Remove log", role: .destructive) {
                            removeLog(logId)
                        }
                        .disabled(isSaving)
                        .accessibilityIdentifier("remove-log-button")
                    }
                }
            }
            .scrollDismissesKeyboard(.interactively)
            // The primary action is pinned above the safe area so it is
            // reachable at every detent and Dynamic Type size; inside the
            // Form it scrolled below the fold at the medium detent.
            .safeAreaInset(edge: .bottom, spacing: 0) {
                saveBar
            }
            .navigationTitle("\(chore.icon) \(chore.name)")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItemGroup(placement: .keyboard) {
                    if focusedAmount != nil {
                        Spacer()
                        Button("Done") { focusedAmount = nil }
                            .accessibilityIdentifier("amount-keyboard-done")
                    }
                }
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        .onAppear {
            if !didInitialize { setupFromLog(); didInitialize = true }
        }
        .task(id: selectedUnit) {
            guard !selectedUnit.isEmpty, chore.hasVolumeML else { return }
            let unit = selectedUnit
            let cached = state.recentAmountUnits[chore.id] == unit
            recentAmounts = cached ? (state.recentAmounts[chore.id] ?? []) : []
            recentEntries = cached ? (state.recentEntries[chore.id] ?? []) : []
            if let amounts = await logStore.loadRecentAmounts(choreId: chore.id, state: state, unit: unit), !Task.isCancelled, unit == selectedUnit {
                recentAmounts = amounts
                recentEntries = state.recentEntries[chore.id] ?? []
            }
        }
    }

    private var hasWhenPicker: Bool { true }
    private var hasIndicators: Bool { !chore.indicatorLabels.isEmpty }
    /// The types this sheet offers: hidden ones only on a log that used them.
    private var sheetLabels: [String] { sheetTypes(chore, log: log) }

    private var recentVolumeValues: [Int] { recentAmounts }

    /// At accessibility text sizes a row's parts go one under another, as the
    /// PWA's do at 200% zoom: side by side they only fit by wrapping mid-word.
    private var stacksRows: Bool { dynamicTypeSize.isAccessibilitySize }

    /// A type's chip and, when it's on, its amount, side by side or the amount
    /// under the chip, then its choices if it has any.
    private func typeRow(_ label: String, isOn: Bool, stacked: Bool) -> some View {
        let choices = typeChoices(chore, label: label, log: log)
        return VStack(alignment: .leading, spacing: 8) {
            typeAmountRow(label, isOn: isOn, stacked: stacked)
            if isOn && !choices.isEmpty {
                choicePicker(label, choices: choices)
            }
        }
    }

    /// A type's choices, a button each that a tap turns on or off, so a feed
    /// can be carrot and chicken; they wrap onto as many lines as they need
    /// (PWA `.indicator-choices`).
    private func choicePicker(_ label: String, choices: [String]) -> some View {
        let picked = choiceSelections[label] ?? []
        return ChoiceFlowLayout(spacing: 6) {
            ForEach(choices, id: \.self) { choice in
                let isOn = picked.contains(choice)
                Button {
                    toggleChoice(choice, label: label, offered: choices)
                } label: {
                    Text(verbatim: choice)
                        .font(.subheadline)
                        .multilineTextAlignment(.leading)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .frame(minHeight: 36)
                        .background(isOn ? Color.accentColor : DesignColors.surfaceSecondary)
                        .foregroundColor(isOn ? .white : .primary)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(Text(verbatim: choice))
                .accessibilityAddTraits(isOn ? .isSelected : [])
                .accessibilityIdentifier("indicator-choice-\(choice)")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text("\(label) choices"))
        .accessibilityIdentifier("indicator-choices")
    }

    /// Turns a choice on or off, keeping the picks in the order the type
    /// offers them, as the PWA saves them.
    private func toggleChoice(_ choice: String, label: String, offered: [String]) {
        var picked = Set(choiceSelections[label] ?? [])
        if picked.contains(choice) { picked.remove(choice) } else { picked.insert(choice) }
        let ordered = offered.filter { picked.contains($0) }
        choiceSelections[label] = ordered.isEmpty ? nil : ordered
    }

    private func typeAmountRow(_ label: String, isOn: Bool, stacked: Bool) -> some View {
        let layout = stacked ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
        return layout {
            Button {
                toggleIndicator(label)
            } label: {
                Text(label)
                    .font(.subheadline)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .frame(minHeight: 36)
                    .background(isOn ? Color.accentColor : DesignColors.surfaceSecondary)
                    .foregroundColor(isOn ? .white : .primary)
                    .clipShape(Capsule())
            }
            .buttonStyle(.plain)

            switch typeAmount(chore, label: label, log: log) {
            case .none:
                // A type without an amount is just its chip.
                EmptyView()
            case .own(let unit) where isOn:
                ownAmountField(label, unit: unit)
                    .frame(maxWidth: stacked ? .infinity : 140)
            case .log where isOn:
                volumePicker(id: label)
                    .frame(maxWidth: stacked ? .infinity : 140)
            default:
                if !stacked { Spacer().frame(width: 140) }
            }
        }
    }

    private func rowLayout(spacing: CGFloat? = nil) -> AnyLayout {
        stacksRows
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(spacing: spacing))
    }

    private func volumePicker(id: String = "plain") -> some View {
        let text = Binding(
            get: { hasIndicators ? (indicatorAmountTexts[id] ?? "") : amountText },
            set: { if hasIndicators { indicatorAmountTexts[id] = $0 } else { amountText = $0 } }
        )
        return HStack(spacing: 4) {
            TextField("Amount", text: text)
                .keyboardType(.decimalPad)
                .focused($focusedAmount, equals: id)
                .accessibilityLabel("Amount")
                .accessibilityIdentifier(hasIndicators ? "indicator-amount-input" : "amount-input")
            NumberChoiceButton(text: text, title: hasIndicators ? "Choose \(id) amount" : "Choose amount",
                               unit: selectedUnit) { focusedAmount = nil }
        }
    }

    /// A type's amount in its own unit: a whole number, then the unit.
    private func ownAmountField(_ label: String, unit: String) -> some View {
        let text = Binding(get: { ownAmountTexts[label] ?? "" }, set: { ownAmountTexts[label] = $0 })
        return HStack(spacing: 4) {
            TextField("Amount", text: text)
                .keyboardType(.numberPad)
                .focused($focusedAmount, equals: "own:\(label)")
                .accessibilityLabel("\(label) amount in \(unit)")
                .accessibilityIdentifier("indicator-own-amount-input")
            Text(unit)
                .font(.subheadline)
                .foregroundColor(.secondary)
                .accessibilityHidden(true)
            NumberChoiceButton(text: text, title: "Choose \(label) amount", unit: unit) { focusedAmount = nil }
        }
    }

    private func loadAmountTexts() {
        amountText = AmountUnits.inputText(volumeML, unit: selectedUnit)
        indicatorAmountTexts = indicatorVolumes.mapValues { AmountUnits.inputText($0, unit: selectedUnit) }
    }

    private var subjectChips: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 80), spacing: 8)], spacing: 8) {
            ForEach(chore.subjects, id: \.self) { subject in
                let isOn = selectedSubject == subject
                Button {
                    // Single-select: tapping the active chip deselects it.
                    selectedSubject = isOn ? nil : subject
                } label: {
                    Text(subject)
                        .font(.subheadline)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(isOn ? Color.accentColor : DesignColors.surfaceSecondary)
                        .foregroundColor(isOn ? .white : .primary)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
    }

    private var recentEntryChips: some View {
        // One row that scrolls sideways, as tall as the amount chips were, so
        // the types' amounts stay in view at the sheet's medium height.
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(Array(recentEntries.enumerated()), id: \.offset) { _, entry in
                    Button {
                        applyEntry(entry)
                    } label: {
                        Text(recentEntryText(entry, chore: chore, volumeUnit: volumeUnit))
                            .font(.subheadline)
                            .lineLimit(1)
                            .fixedSize()
                            .padding(.horizontal, 12)
                            .padding(.vertical, 6)
                            .background(DesignColors.surfaceSecondary)
                            .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("recent-entry-chip")
                }
            }
        }
    }

    /// Sets the sheet's types and amounts to a recent feed's (PWA
    /// `apply-recent-entry`).
    private func applyEntry(_ entry: RecentEntry) {
        let applied = applyRecentEntry(entry, chore: chore, labels: sheetLabels, unit: selectedUnit)
        selectedIndicators = applied.indicators
        indicatorAmountTexts.merge(applied.volumeTexts) { _, new in new }
        ownAmountTexts.merge(applied.ownTexts) { _, new in new }
        choiceSelections = applied.choices
    }

    private var recentVolumeChips: some View {
        HStack(spacing: 8) {
            ForEach(recentVolumeValues, id: \.self) { ml in
                Button {
                    applyRecentVolume(ml)
                } label: {
                    Text(isVolume ? VolumeUnits.formatVolume(ml, unit: volumeUnit) : "\(ml) \(selectedUnit)")
                        .font(.subheadline)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(DesignColors.surfaceSecondary)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
    }

    /// Fills the volume input(s) with a recent amount without changing the
    /// selected indicator types — PWA `set-recent-volume` behavior.
    private func applyRecentVolume(_ ml: Int) {
        let selection = applyRecentVolumeSelection(
            ml,
            hasIndicators: hasIndicators,
            selectedIndicators: selectedIndicators,
            indicatorVolumes: indicatorVolumes,
            volumeML: volumeML
        )
        indicatorVolumes = selection.indicatorVolumes
        volumeML = selection.volumeML
        let text = AmountUnits.inputText(ml, unit: selectedUnit)
        if hasIndicators {
            for label in selectedIndicators { indicatorAmountTexts[label] = text }
        } else {
            amountText = text
        }
    }

    private func startTimer() {
        guard let origin = logStore.api.identity.snapshot.origin else { return }
        guard state.activeTimer == nil else { errorMessage = "Finish the existing timer first."; return }
        let timer = ActiveTimer(
            choreId: chore.id, choreName: chore.name,
            choreIcon: chore.icon, startedAt: Date(), origin: origin
        )
        guard DurationTimer.save(timer) else { errorMessage = APIError.saveNotDurable.errorDescription; return }
        state.activeTimer = timer
        dismiss()
    }

    private var chipGrid: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 80), spacing: 8)], spacing: 8) {
            ForEach(sheetLabels, id: \.self) { label in
                Button {
                    toggleIndicator(label)
                } label: {
                    Text(label)
                        .font(.subheadline)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(selectedIndicators.contains(label) ? Color.accentColor : DesignColors.surfaceSecondary)
                        .foregroundColor(selectedIndicators.contains(label) ? .white : .primary)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
    }

    private func toggleIndicator(_ label: String) {
        if let idx = selectedIndicators.firstIndex(of: label) {
            selectedIndicators.remove(at: idx)
        } else {
            selectedIndicators.append(label)
        }
    }

    private func setupFromLog() {
        selectedUnit = log?.metricUnit ?? (["", "ml", "oz"].contains(chore.metricUnit.lowercased()) ? (state.volumeUnit == "oz" ? "oz" : "mL") : chore.metricUnit)
        if let log = log {
            note = log.note
            title = log.title ?? ""
            rating = log.rating ?? 0
            selectedIndicators = log.indicators
            indicatorVolumes = log.indicatorVolumes ?? [:]
            ownAmountTexts = (log.indicatorAmounts ?? [:]).mapValues { String($0.amount) }
            choiceSelections = log.choiceLists
            volumeML = log.volumeML
            durationSeconds = log.durationSeconds
            selectedSubject = log.subject
            selectedUserId = log.userId
            whenDate = log.completedAt
        } else {
            // Echo the latest log's own indicator selection (type) so the
            // sheet matches what the user last selected — PWA parity. Only
            // volume-metric indicator chores (Feed Baby pattern) get this;
            // plain chip chores (e.g. Laundry) always start from their chore
            // defaults. Volumes are only rendered/submitted for selected
            // indicators, so stray cached volumes for unselected types never
            // appear.
            if chore.hasVolumeML && hasIndicators, let latestLog = state.latestLogs[chore.id] {
                // Only the types the sheet still offers.
                selectedIndicators = latestLog.indicators.filter { sheetLabels.contains($0) }
                volumeML = latestLog.metricUnit == nil || latestLog.metricUnit == selectedUnit ? latestLog.volumeML : nil
                // Only keep volumes for the types actually selected in the
                // previous log; a cached volume for any other label must
                // never surface when its chip is toggled on.
                indicatorVolumes = (latestLog.indicatorVolumes ?? [:]).filter {
                    (latestLog.metricUnit == nil || latestLog.metricUnit == selectedUnit) && selectedIndicators.contains($0.key)
                }
                // An own-unit amount starts from the previous feed's while the
                // type keeps that unit.
                var own: [String: String] = [:]
                for (label, recorded) in latestLog.indicatorAmounts ?? [:] where selectedIndicators.contains(label) {
                    if typeAmount(chore, label: label, log: nil) == .own(recorded.unit) { own[label] = String(recorded.amount) }
                }
                ownAmountTexts = own
                // So do its choices that the type still offers.
                var picks: [String: [String]] = [:]
                for (label, picked) in latestLog.choiceLists where selectedIndicators.contains(label) {
                    let offered = chore.option(for: label).choices.filter { picked.contains($0) }
                    if !offered.isEmpty { picks[label] = offered }
                }
                choiceSelections = picks
            } else {
                selectedIndicators = chore.indicatorDefaults.filter { sheetLabels.contains($0) }
                volumeML = initialAmountForNewLog(chore, latestLogs: state.latestLogs, unit: selectedUnit)
            }
            // Echo the latest log's subject (e.g. the previously selected
            // cat) so the next entry starts with it preselected — PWA parity.
            selectedSubject = initialSubjectForNewLog(chore, latestLogs: state.latestLogs)
            let totalMins = chore.lastFollowUpMinutes
            followUpDays = totalMins / 1440
            followUpHours = (totalMins % 1440) / 60
            followUpMins = ((totalMins % 60) / 5) * 5
        }
        loadAmountTexts()
    }

    private var saveBar: some View {
        VStack(spacing: 8) {
            if submissionStarted {
                Text("This saved request is fixed for safe retry. You can retry it here or manage it in Pending saves.")
                    .font(.caption)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            if let error = errorMessage {
                Text(error)
                    .foregroundColor(.red)
                    .font(.subheadline)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            Button {
                saveLog()
            } label: {
                Group {
                    if isSaving {
                        ProgressView()
                    } else {
                        Text(isEditing ? "Update" : (submissionStarted ? "Retry save" : "Log"))
                            .fontWeight(.semibold)
                    }
                }
                .frame(maxWidth: .infinity, minHeight: 44)
            }
            .buttonStyle(.borderedProminent)
            .disabled(isSaving)
            .accessibilityIdentifier("save-log-button")
        }
        .padding(.horizontal)
        .padding(.top, 8)
        .padding(.bottom, 8)
        .background(.bar)
        // Make the bar occlude what scrolls beneath it for accessibility hit
        // testing too, so VoiceOver touch exploration and UI automation do not
        // target form rows hidden under it.
        .accessibilityElement(children: .contain)
    }

    private func removeLog(_ logId: Int) {
        guard !isSaving else { return }
        let owner = state.revision
        isSaving = true
        errorMessage = nil
        Task {
            do {
                let response = try await logStore.deleteLog(logId: logId)
                guard state.revision == owner else { return }
                state.todayLogs.removeAll { $0.id == logId }
                if response.reportsLatest {
                    state.applyLatestLog(response.latest, choreId: chore.id)
                } else {
                    await LogDataLoader(api: logStore.api, state: state).loadLatestLogsData()
                }
                guard state.revision == owner else { return }
                dismiss()
            } catch {
                guard state.revision == owner else { return }
                errorMessage = error.localizedDescription
                isSaving = false
            }
        }
    }

    private func saveLog() {
        guard !isSaving else { return }
        // Each selected type's amount goes where its kind says: the log's
        // unit, its own unit, or nowhere.
        let kinds = Dictionary(selectedIndicators.map { ($0, typeAmount(chore, label: $0, log: log)) }, uniquingKeysWith: { first, _ in first })
        let logTypes = selectedIndicators.filter { kinds[$0] == .log }
        let texts = hasIndicators ? logTypes.map { indicatorAmountTexts[$0] ?? "" } : [amountText]
        let ownTexts = selectedIndicators.compactMap { label -> (String, String, String)? in
            guard case .own(let unit) = kinds[label] else { return nil }
            let text = (ownAmountTexts[label] ?? "").trimmingCharacters(in: .whitespaces)
            return text.isEmpty ? nil : (label, text, unit)
        }
        guard texts.allSatisfy({ $0.isEmpty || AmountUnits.storedAmount($0, unit: selectedUnit) != nil }),
              ownTexts.allSatisfy({ Int($0.1) != nil }) else {
            errorMessage = "Enter a valid amount."
            return
        }
        let volumeML = AmountUnits.storedAmount(amountText, unit: selectedUnit)
        let indicatorVolumes = indicatorAmountTexts.filter { logTypes.contains($0.key) }.compactMapValues { AmountUnits.storedAmount($0, unit: selectedUnit) }
        var ownAmounts: [String: TypedAmount] = [:]
        for (label, text, unit) in ownTexts { ownAmounts[label] = TypedAmount(amount: Int(text) ?? 0, unit: unit) }
        // A choice goes only with a selected type.
        let choices = choiceSelections.filter { selectedIndicators.contains($0.key) && !$0.value.isEmpty }
        let amounts = Array(indicatorVolumes.values) + [volumeML].compactMap { $0 } + ownAmounts.values.map(\.amount)
        guard amounts.allSatisfy({ (0...100000).contains($0) }), durationSeconds.map({ (0...86400).contains($0) }) ?? true else {
            errorMessage = "Amount must be 0–100000; duration must be 0–86400 seconds."
            return
        }
        let owner = state.revision
        isSaving = true
        errorMessage = nil

        let isoFormatter = ISO8601DateFormatter()
        let dateFormatter = DateFormatter()
        dateFormatter.locale = Locale(identifier: "en_US_POSIX")
        dateFormatter.calendar = Calendar(identifier: .gregorian)
        dateFormatter.dateFormat = "yyyy-MM-dd"

        let completedAtISO = isoFormatter.string(from: whenDate)
        let dateStr = dateFormatter.string(from: whenDate)
        let hour = Calendar.current.component(.hour, from: whenDate)

        // Indicators are optional: a volume chore may be logged with every
        // indicator deselected (e.g. "Cat Meds" when no med was given today).
        // Unselected indicators are simply omitted from the saved log.

        // Only send volumes for selected indicators
        let activeVolumes: [String: Int] = indicatorVolumes.filter { k, _ in
            selectedIndicators.contains(k)
        }

        let trimmedTitle = title.trimmingCharacters(in: .whitespaces)

        if !isEditing { submissionStarted = true }
        Task {
            do {
                if let logId = log?.id {
                    let changedWhen = whenDate != log?.completedAt
                    let response = try await logStore.updateLog(
                        logId: logId, note: note, indicators: selectedIndicators,
                        volumeML: chore.hasVolumeML ? .some(volumeML) : nil, userId: selectedUserId,
                        completedAt: changedWhen ? completedAtISO : nil, hour: changedWhen ? hour : nil,
                        date: changedWhen ? dateStr : nil,
                        indicatorVolumes: chore.hasVolumeML && hasIndicators ? activeVolumes : nil,
                        rating: chore.hasRating ? .some(rating > 0 ? rating : nil) : nil,
                        title: chore.hasRating ? .some(trimmedTitle.isEmpty ? nil : trimmedTitle) : nil,
                        durationSeconds: chore.metricType == "duration" ? .some(durationSeconds) : nil,
                        subject: chore.subjects.isEmpty ? nil : .some(selectedSubject),
                        metricUnit: chore.hasVolumeML ? selectedUnit : nil,
                        indicatorAmounts: chore.hasVolumeML && hasIndicators ? ownAmounts : nil,
                        indicatorChoiceLists: chore.hasVolumeML && hasIndicators ? choices : nil
                    )
                    guard state.revision == owner else { return }
                    let loader = LogDataLoader(api: logStore.api, state: state)
                    if response.reportsLatest { state.applyLatestLog(response.latest, choreId: chore.id) }
                    await loader.loadTodayData()
                    // An older server doesn't report the chore's latest log.
                    // Either way the sheet closes below.
                    if !response.reportsLatest {
                        guard state.revision == owner else { return }
                        await loader.loadLatestLogsData()
                    }
                } else {
                    let followUpMinutes = followUpDays * 1440 + followUpHours * 60 + followUpMins
                    let followUpTime: String? = {
                        if followUpMinutes > 0 {
                            let fu = whenDate.addingTimeInterval(TimeInterval(followUpMinutes * 60))
                            let f = DateFormatter()
                            f.dateFormat = "yyyy-MM-dd'T'HH:mm"
                            return f.string(from: fu)
                        }
                        return nil
                    }()
                    let outcome = try await logStore.createLog(
                        choreId: chore.id, note: note, date: dateStr,
                        indicators: selectedIndicators, slotHour: hour,
                        completedAt: completedAtISO, volumeML: volumeML,
                        userId: selectedUserId,
                        indicatorVolumes: activeVolumes.isEmpty ? nil : activeVolumes,
                        followUpMinutes: followUpMinutes > 0 ? followUpMinutes : nil,
                        followUpTime: followUpTime,
                        rating: rating > 0 ? rating : nil,
                        title: trimmedTitle.isEmpty ? nil : trimmedTitle,
                        durationSeconds: durationSeconds, subject: selectedSubject,
                        idempotencyKey: submissionKey, metricUnit: chore.hasVolumeML ? selectedUnit : nil,
                        indicatorAmounts: ownAmounts.isEmpty ? nil : ownAmounts,
                        indicatorChoiceLists: choices.isEmpty ? nil : choices
                    )
                    guard state.revision == owner else { return }
                    switch outcome {
                    case .created(let response):
                        state.todayLogs.insert(response.log, at: 0)
                        state.applyLatestLog(state.latestAfterSave(response, choreId: chore.id), choreId: chore.id)
                        onLogged?(response.log)
                    case .queued(let pending):
                        var row = pending
                        if row.userId == nil { row.userId = state.user?.id }
                        state.pendingLogs.insert(row, at: 0)
                    }
                }
                guard state.revision == owner else { return }
                dismiss()
            } catch {
                guard state.revision == owner else { return }
                errorMessage = error.localizedDescription
                isSaving = false
                refreshChores()
            }
        }
    }

    private func refreshChores() {
        let owner = state.revision
        Task {
            do {
                let data: ChoresResponse = try await logStore.api.get("/api/chores")
                guard state.revision == owner else { return }
                state.chores = data.chores
            } catch {
                Log.loading.failure("Load activities", error)
            }
        }
    }
}

// MARK: - Star rating

private struct NumberChoiceButton: View {
    @Binding var text: String
    let title: String
    var unit = ""
    var kind: ActivityNumberChoices.Kind = .amount
    let onOpen: () -> Void
    @State private var isPresented = false
    @State private var selection = ""

    var body: some View {
        Button {
            onOpen()
            selection = ActivityNumberChoices.selection(for: text, unit: unit, kind: kind)
            isPresented = true
        } label: {
            Image(systemName: "chevron.down")
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel(title)
        .sheet(isPresented: $isPresented) {
            NavigationStack {
                Picker(title, selection: $selection) {
                    ForEach(ActivityNumberChoices.options(unit: unit, kind: kind, currentText: text), id: \.value) { option in
                        Text(option.label).tag(option.value)
                    }
                }
                .pickerStyle(.wheel)
                .accessibilityIdentifier("number-choice-wheel")
                .padding(.horizontal)
                .navigationTitle(title)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { isPresented = false }
                            .accessibilityIdentifier("number-choice-cancel")
                    }
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Done") {
                            text = selection
                            isPresented = false
                        }
                        .accessibilityIdentifier("number-choice-done")
                    }
                }
            }
            .presentationDetents([.height(320)])
            .presentationDragIndicator(.visible)
        }
    }
}

/// 0–50 rating ("tenths of stars", half-star resolution) matching the PWA's
/// star-rating slider. Tap or drag across the stars to set the value. Like the
/// PWA's, the view is the stars' own size: it grows with Dynamic Type, and a
/// tap is measured across the stars, so the last one's right edge is five.
struct StarRatingView: View {
    @Binding var rating: Int

    var body: some View {
        ZStack(alignment: .leading) {
            Text("☆☆☆☆☆")
                .foregroundColor(.secondary)
            Text("★★★★★")
                .foregroundColor(.yellow)
                .mask(alignment: .leading) {
                    GeometryReader { geo in
                        Rectangle().frame(width: geo.size.width * CGFloat(rating) / 50)
                    }
                }
        }
        .font(.title2)
        .fixedSize()
        .overlay {
            GeometryReader { geo in
                Color.clear
                    .contentShape(Rectangle())
                    .gesture(
                        DragGesture(minimumDistance: 0)
                            .onChanged { value in rating = Self.rating(at: value.location.x, of: geo.size.width) }
                    )
            }
        }
        .accessibilityElement()
        .accessibilityIdentifier("star-rating")
        .accessibilityLabel("Rating")
        .accessibilityValue(String(format: "%.1f stars", Double(rating) / 10))
        .accessibilityAdjustableAction { rating = Self.rating(rating, adjusted: $0) }
    }

    /// A VoiceOver adjustment: half a star at a time, as the PWA's arrow keys
    /// step its slider.
    static func rating(_ rating: Int, adjusted direction: AccessibilityAdjustmentDirection) -> Int {
        switch direction {
        case .increment: min(rating + 5, 50)
        case .decrement: max(rating - 5, 0)
        @unknown default: rating
        }
    }

    /// The rating at `x` across stars `width` wide: the nearest half star (a
    /// multiple of 5), as the PWA rounds a tap.
    static func rating(at x: CGFloat, of width: CGFloat) -> Int {
        let pct = min(max(x / width, 0), 1)
        return Int((pct * 50 / 5).rounded()) * 5
    }
}

/// Lays its views out left to right, wrapping onto a new line where the next
/// doesn't fit: a type's choices on the log sheet.
private struct ChoiceFlowLayout: Layout {
    var spacing: CGFloat = 6

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let rows = arrange(width: proposal.width ?? .infinity, subviews: subviews)
        let width = rows.map { $0.width }.max() ?? 0
        let height = rows.map(\.height).reduce(0, +) + spacing * CGFloat(max(rows.count - 1, 0))
        return CGSize(width: proposal.width ?? width, height: height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var y = bounds.minY
        for row in arrange(width: bounds.width, subviews: subviews) {
            var x = bounds.minX
            for index in row.indices {
                let size = subviews[index].sizeThatFits(ProposedViewSize(width: bounds.width, height: nil))
                subviews[index].place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(width: min(size.width, bounds.width), height: size.height))
                x += min(size.width, bounds.width) + spacing
            }
            y += row.height + spacing
        }
    }

    private struct Row { var indices: [Int] = []; var width: CGFloat = 0; var height: CGFloat = 0 }

    private func arrange(width: CGFloat, subviews: Subviews) -> [Row] {
        var rows: [Row] = []
        var row = Row()
        for index in subviews.indices {
            let size = subviews[index].sizeThatFits(ProposedViewSize(width: width, height: nil))
            let itemWidth = min(size.width, width)
            if !row.indices.isEmpty && row.width + spacing + itemWidth > width {
                rows.append(row)
                row = Row()
            }
            row.width += (row.indices.isEmpty ? 0 : spacing) + itemWidth
            row.height = max(row.height, size.height)
            row.indices.append(index)
        }
        if !row.indices.isEmpty { rows.append(row) }
        return rows
    }
}
