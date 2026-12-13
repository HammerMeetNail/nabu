import Foundation

// MARK: - LocalDate

struct LocalDate: Codable, Hashable, Equatable {
    let value: String

    init(value: String) {
        self.value = value
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        value = try container.decode(String.self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(value)
    }
}

// MARK: - JSON Coding

let apiDecoder: JSONDecoder = {
    let d = JSONDecoder()
    d.dateDecodingStrategy = .custom { decoder in
        let container = try decoder.singleValueContainer()
        let string = try container.decode(String.self)
        if let date = DateFormatting.isoFormatter.date(from: string) {
            return date
        }
        // Fallback: try without fractional seconds
        let basicFormatter = ISO8601DateFormatter()
        basicFormatter.formatOptions = [.withInternetDateTime]
        if let date = basicFormatter.date(from: string) {
            return date
        }
        throw DecodingError.dataCorruptedError(
            in: container,
            debugDescription: "Expected ISO8601 date, got: \(string)"
        )
    }
    d.keyDecodingStrategy = .convertFromSnakeCase
    return d
}()

let apiEncoder: JSONEncoder = {
    let e = JSONEncoder()
    e.dateEncodingStrategy = .iso8601
    // NOTE: Do NOT use .convertToSnakeCase — the Go server uses camelCase JSON tags.
    e.keyEncodingStrategy = .useDefaultKeys
    return e
}()

// MARK: - Null-tolerant arrays

/// Decodes a JSON array that is `null` or missing as `[]`. Go encodes a nil
/// slice as `null`, and Swift will not coerce that to a non-optional array, so
/// one empty list on the server used to fail a whole response (the Stats tab
/// showed "Couldn't load" for every new household on `recap.byCategory`).
/// Structs with a custom `init(from:)` use `decodeIfPresent(…) ?? []` instead.
@propertyWrapper
struct EmptyIfNull<Element: Codable>: Codable {
    var wrappedValue: [Element]

    init(wrappedValue: [Element]) {
        self.wrappedValue = wrappedValue
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        wrappedValue = container.decodeNil() ? [] : try container.decode([Element].self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

extension EmptyIfNull: Equatable where Element: Equatable {}

extension KeyedDecodingContainer {
    func decode<Element>(_ type: EmptyIfNull<Element>.Type, forKey key: Key) throws -> EmptyIfNull<Element> {
        try decodeIfPresent(type, forKey: key) ?? EmptyIfNull(wrappedValue: [])
    }
}

// MARK: - User

struct User: Codable, Identifiable, Equatable {
    let id: Int
    let householdId: Int?
    let email: String
    let displayName: String
    let avatarColor: String
    let emailVerified: Bool
    let role: String
    let createdAt: Date
    var hasPassword: Bool? = nil
}

// MARK: - Household

struct Household: Codable, Identifiable, Equatable {
    let id: Int
    let name: String
    let initials: String
    let inviteCode: String?
    let createdAt: Date
}

struct HouseholdWithRole: Codable, Identifiable, Equatable {
    let id: Int
    let name: String
    let initials: String
    let role: String
}

// MARK: - Member

struct Member: Codable, Identifiable, Equatable {
    let userId: Int
    let email: String
    let displayName: String
    let avatarColor: String
    let emailVerified: Bool
    let role: String
    // Disabled members keep their membership but have no household access or
    // notifications until an owner/admin re-enables them.
    let suspended: Bool

    var id: Int { userId }

    init(userId: Int, email: String, displayName: String, avatarColor: String,
         emailVerified: Bool, role: String, suspended: Bool = false) {
        self.userId = userId
        self.email = email
        self.displayName = displayName
        self.avatarColor = avatarColor
        self.emailVerified = emailVerified
        self.role = role
        self.suspended = suspended
    }

    enum CodingKeys: String, CodingKey {
        case userId, email, displayName, avatarColor, emailVerified, role, suspended
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        userId = try container.decode(Int.self, forKey: .userId)
        email = try container.decode(String.self, forKey: .email)
        displayName = try container.decode(String.self, forKey: .displayName)
        avatarColor = try container.decode(String.self, forKey: .avatarColor)
        emailVerified = try container.decode(Bool.self, forKey: .emailVerified)
        role = try container.decode(String.self, forKey: .role)
        suspended = try container.decodeIfPresent(Bool.self, forKey: .suspended) ?? false
    }
}

struct HistoricalMember: Codable, Identifiable, Equatable {
    let userId: Int
    let displayName: String
    let avatarColor: String

    var id: Int { userId }
}

// MARK: - Invite

struct Invite: Codable, Identifiable, Equatable {
    let id: Int
    let householdId: Int
    let code: String
    let createdBy: Int
    let maxUses: Int
    let usedCount: Int
    let expiresAt: Date?
    let createdAt: Date
}

/// What an invite link shows before sign-in (`GET /api/household/join/preview`):
/// the household and, when known, who sent the invite.
struct InvitePreview: Decodable, Equatable {
    struct Household: Decodable, Equatable {
        let name: String
        let initials: String
    }
    struct Person: Decodable, Equatable {
        let displayName: String
        let avatarColor: String
    }
    let household: Household
    let inviter: Person?
}

enum InvitePreviewStatus: Equatable {
    case ready(InvitePreview)
    /// Unknown, used up or expired: the server can't tell them apart.
    case invalid
}

// MARK: - Chore

struct Chore: Codable, Identifiable, Equatable {
    let id: Int
    let householdId: Int
    let name: String
    let icon: String
    let color: String
    let sortOrder: Int
    let category: String
    let isPredefined: Bool
    let predefinedKey: String?
    let createdBy: Int?
    let createdAt: Date
    let indicatorLabels: [String]
    let indicatorDefaults: [String]
    let hasVolumeML: Bool
    let followUpEnabled: Bool
    let lastFollowUpMinutes: Int
    let hasRating: Bool
    /// Generalized metric config (migration 036): "none" | "amount" | "rating" | "duration".
    /// Source of truth going forward; hasVolumeML/hasRating are kept in sync server-side.
    let metricType: String
    /// Display unit label for "amount" metrics (e.g. "mL", "oz", "g", "min").
    let metricUnit: String
    /// Optional subject tags (migration 039), e.g. twin names for Feed Baby.
    let subjects: [String]
    /// Visibility: "household" (default) or "admins" (private household tasks, migration 042).
    let visibility: String
    /// The template the activity started from (migration 062): a pack's
    /// "Feed Ada" sends "Feed Baby", as a predefined activity sends its key.
    let templateKey: String
    /// Whom a pack made its own activity for ("Ada" for "Feed Ada"), which a
    /// rename keeps. Stats gives each baby a card.
    let namedFor: String
    /// Per-type settings keyed by type (indicator label): whether new logs
    /// offer it, and whether its amount is in the log's unit, its own unit
    /// ("bites" for solids) or not recorded. A type without settings is absent.
    let indicatorOptions: [String: IndicatorOption]

    func option(for label: String) -> IndicatorOption { indicatorOptions[label] ?? IndicatorOption() }

    /// The template the activity started from, or nil for one a member made.
    /// Older answers carry only the predefined key.
    var template: String? {
        if !templateKey.isEmpty { return templateKey }
        if let predefinedKey, !predefinedKey.isEmpty { return predefinedKey }
        return nil
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int.self, forKey: .id)
        householdId = try container.decode(Int.self, forKey: .householdId)
        name = try container.decode(String.self, forKey: .name)
        icon = try container.decode(String.self, forKey: .icon)
        color = try container.decode(String.self, forKey: .color)
        sortOrder = try container.decode(Int.self, forKey: .sortOrder)
        category = try container.decode(String.self, forKey: .category)
        isPredefined = try container.decode(Bool.self, forKey: .isPredefined)
        predefinedKey = try container.decodeIfPresent(String.self, forKey: .predefinedKey)
        createdBy = try container.decodeIfPresent(Int.self, forKey: .createdBy)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        indicatorLabels = try container.decodeIfPresent([String].self, forKey: .indicatorLabels) ?? []
        indicatorDefaults = try container.decodeIfPresent([String].self, forKey: .indicatorDefaults) ?? []
        hasVolumeML = try container.decode(Bool.self, forKey: .hasVolumeML)
        followUpEnabled = try container.decodeIfPresent(Bool.self, forKey: .followUpEnabled) ?? true
        lastFollowUpMinutes = try container.decodeIfPresent(Int.self, forKey: .lastFollowUpMinutes) ?? 0
        hasRating = try container.decodeIfPresent(Bool.self, forKey: .hasRating) ?? false
        metricType = try container.decodeIfPresent(String.self, forKey: .metricType) ?? "none"
        metricUnit = try container.decodeIfPresent(String.self, forKey: .metricUnit) ?? ""
        subjects = try container.decodeIfPresent([String].self, forKey: .subjects) ?? []
        visibility = try container.decodeIfPresent(String.self, forKey: .visibility) ?? "household"
        templateKey = try container.decodeIfPresent(String.self, forKey: .templateKey) ?? ""
        namedFor = try container.decodeIfPresent(String.self, forKey: .namedFor) ?? ""
        indicatorOptions = try container.decodeIfPresent([String: IndicatorOption].self, forKey: .indicatorOptions) ?? [:]
    }

    init(id: Int, householdId: Int, name: String, icon: String, color: String, sortOrder: Int, category: String, isPredefined: Bool, predefinedKey: String?, createdBy: Int?, createdAt: Date, indicatorLabels: [String], indicatorDefaults: [String], hasVolumeML: Bool, hasRating: Bool = false, metricType: String = "none", metricUnit: String = "", subjects: [String] = [], visibility: String = "household", templateKey: String = "", namedFor: String = "", indicatorOptions: [String: IndicatorOption] = [:]) {
        self.id = id
        self.householdId = householdId
        self.name = name
        self.icon = icon
        self.color = color
        self.sortOrder = sortOrder
        self.category = category
        self.isPredefined = isPredefined
        self.predefinedKey = predefinedKey
        self.createdBy = createdBy
        self.createdAt = createdAt
        self.indicatorLabels = indicatorLabels
        self.indicatorDefaults = indicatorDefaults
        self.hasVolumeML = hasVolumeML
        self.followUpEnabled = true
        self.lastFollowUpMinutes = 0
        self.hasRating = hasRating
        self.metricType = metricType
        self.metricUnit = metricUnit
        self.subjects = subjects
        self.visibility = visibility
        self.templateKey = templateKey
        self.namedFor = namedFor
        self.indicatorOptions = indicatorOptions
    }

    enum CodingKeys: String, CodingKey {
        case id, householdId, name, icon, color, sortOrder, category
        case isPredefined, predefinedKey, createdBy, createdAt
        case indicatorLabels, indicatorDefaults, hasVolumeML
        case followUpEnabled, lastFollowUpMinutes
        case hasRating, metricType, metricUnit, subjects, visibility
        case templateKey, namedFor, indicatorOptions
    }
}

/// One type's settings (PWA `type-options.js`). `hidden` leaves the type off
/// new logs; logs that used it keep it, and editing one still shows it.
/// `unit` gives the type its own unit, whose amounts a log keeps in
/// `indicatorAmounts`; empty means the log's unit. `noAmount` records none.
/// `choices` is a list to pick one from when logging the type (the foods a
/// baby eats as solids), which a log keeps in `indicatorChoices`.
struct IndicatorOption: Codable, Equatable {
    var hidden = false
    var unit = ""
    var noAmount = false
    var choices: [String] = []

    init(hidden: Bool = false, unit: String = "", noAmount: Bool = false, choices: [String] = []) {
        self.hidden = hidden
        self.unit = unit
        self.noAmount = noAmount
        self.choices = choices
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        hidden = try container.decodeIfPresent(Bool.self, forKey: .hidden) ?? false
        unit = try container.decodeIfPresent(String.self, forKey: .unit) ?? ""
        noAmount = try container.decodeIfPresent(Bool.self, forKey: .noAmount) ?? false
        choices = try container.decodeIfPresent([String].self, forKey: .choices) ?? []
    }

    /// Sends only what is set, as the server stores it.
    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        if hidden { try container.encode(true, forKey: .hidden) }
        if !unit.isEmpty { try container.encode(unit, forKey: .unit) }
        if noAmount { try container.encode(true, forKey: .noAmount) }
        if !choices.isEmpty { try container.encode(choices, forKey: .choices) }
    }

    var isEmpty: Bool { !hidden && unit.isEmpty && !noAmount && choices.isEmpty }

    enum CodingKeys: String, CodingKey { case hidden, unit, noAmount, choices }
}

/// An amount in its own unit ("4 bites").
struct TypedAmount: Codable, Equatable, Hashable {
    let amount: Int
    let unit: String
}

// MARK: - ChoreLog

struct ChoreLog: Codable, Identifiable, Equatable {
    let metricUnit: String?
    let id: Int
    let householdId: Int
    let userId: Int
    let choreId: Int
    let completedAt: Date
    let note: String
    @EmptyIfNull var indicators: [String]
    let slotHour: Int?
    let createdAt: Date
    let volumeML: Int?
    let indicatorVolumes: [String: Int]?
    /// Amounts of types with their own unit; never added to indicatorVolumes.
    let indicatorAmounts: [String: TypedAmount]?
    /// What was picked from each type's choices as one text per type
    /// ("carrot, chicken"), as servers before lists give it; read
    /// `choiceLists` instead.
    let indicatorChoices: [String: String]?
    /// What was picked from each type's choices: carrot and chicken for
    /// solids (absent from servers before a type could have several).
    let indicatorChoiceLists: [String: [String]]?
    let title: String?
    let rating: Int?
    /// Elapsed seconds for duration-metric chores (migration 036). nil = no duration.
    let durationSeconds: Int?
    /// Subject tag (migration 039), e.g. which twin this log is about. nil = untagged.
    let subject: String?

    init(id: Int, householdId: Int, userId: Int, choreId: Int, completedAt: Date, note: String, indicators: [String], slotHour: Int?, createdAt: Date, volumeML: Int?, indicatorVolumes: [String: Int]?, title: String? = nil, rating: Int? = nil, durationSeconds: Int? = nil, subject: String? = nil, metricUnit: String? = nil, indicatorAmounts: [String: TypedAmount]? = nil, indicatorChoices: [String: String]? = nil, indicatorChoiceLists: [String: [String]]? = nil) {
        self.metricUnit = metricUnit
        self.indicatorAmounts = indicatorAmounts
        self.indicatorChoices = indicatorChoices
        self.indicatorChoiceLists = indicatorChoiceLists
        self.id = id
        self.householdId = householdId
        self.userId = userId
        self.choreId = choreId
        self.completedAt = completedAt
        self.note = note
        self.indicators = indicators
        self.slotHour = slotHour
        self.createdAt = createdAt
        self.volumeML = volumeML
        self.indicatorVolumes = indicatorVolumes
        self.title = title
        self.rating = rating
        self.durationSeconds = durationSeconds
        self.subject = subject
    }
}

/// What a log or recent entry picked from each type's choices: its lists, or,
/// from a log or server before a type could have several, its one choice per
/// type. Where there are lists (an edit can leave them empty), the one-per-
/// type field is only their words. PWA `choiceLists`.
func pickedChoiceLists(lists: [String: [String]]?, single: [String: String]?) -> [String: [String]] {
    if let lists { return lists.mapValues { $0.filter { !$0.isEmpty } } }
    return (single ?? [:]).filter { !$0.value.isEmpty }.mapValues { [$0] }
}

extension ChoreLog {
    var choiceLists: [String: [String]] { pickedChoiceLists(lists: indicatorChoiceLists, single: indicatorChoices) }
}

// MARK: - DailySummary

struct DailySummary: Codable, Equatable {
    let date: String
    let totalChores: Int
    let choresDone: Int
    let byUser: [String: Int]
    let byCategory: [String: Int]
}

// MARK: - ChoreSchedule

struct ChoreSchedule: Codable, Identifiable, Equatable {
    let id: Int
    let householdId: Int
    let choreId: Int
    let frequencyType: String
    let timePeriod: String
    let specificTime: String?
    let timesOfDay: [String]
    let daysOfWeek: [Int]
    let intervalDays: Int
    let dayOfMonth: Int
    let monthWeekday: MonthWeekday?
    let monthOfYear: Int
    let recurrenceEnd: Date?
    let startDate: String?
    let targetCount: Int
    let isActive: Bool
    let isFollowUp: Bool
    let assignedUserId: Int?
    let createdAt: Date
    let updatedAt: Date

    init(id: Int, householdId: Int, choreId: Int, frequencyType: String, timePeriod: String, specificTime: String?, timesOfDay: [String], daysOfWeek: [Int], intervalDays: Int, dayOfMonth: Int, monthWeekday: MonthWeekday?, monthOfYear: Int, recurrenceEnd: Date?, startDate: String?, targetCount: Int, isActive: Bool, isFollowUp: Bool, assignedUserId: Int?, createdAt: Date, updatedAt: Date) {
        self.id = id
        self.householdId = householdId
        self.choreId = choreId
        self.frequencyType = frequencyType
        self.timePeriod = timePeriod
        self.specificTime = specificTime
        self.timesOfDay = timesOfDay
        self.daysOfWeek = daysOfWeek
        self.intervalDays = intervalDays
        self.dayOfMonth = dayOfMonth
        self.monthWeekday = monthWeekday
        self.monthOfYear = monthOfYear
        self.recurrenceEnd = recurrenceEnd
        self.startDate = startDate
        self.targetCount = targetCount
        self.isActive = isActive
        self.isFollowUp = isFollowUp
        self.assignedUserId = assignedUserId
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int.self, forKey: .id)
        householdId = try container.decode(Int.self, forKey: .householdId)
        choreId = try container.decode(Int.self, forKey: .choreId)
        frequencyType = try container.decode(String.self, forKey: .frequencyType)
        timePeriod = try container.decode(String.self, forKey: .timePeriod)
        specificTime = try container.decodeIfPresent(String.self, forKey: .specificTime)
        timesOfDay = try container.decodeIfPresent([String].self, forKey: .timesOfDay) ?? []
        daysOfWeek = try container.decodeIfPresent([Int].self, forKey: .daysOfWeek) ?? []
        intervalDays = try container.decode(Int.self, forKey: .intervalDays)
        dayOfMonth = try container.decodeIfPresent(Int.self, forKey: .dayOfMonth) ?? 0
        monthWeekday = try container.decodeIfPresent(MonthWeekday.self, forKey: .monthWeekday)
        monthOfYear = try container.decodeIfPresent(Int.self, forKey: .monthOfYear) ?? 0
        recurrenceEnd = try container.decodeIfPresent(Date.self, forKey: .recurrenceEnd)
        startDate = try container.decodeIfPresent(String.self, forKey: .startDate)
        targetCount = try container.decode(Int.self, forKey: .targetCount)
        isActive = try container.decode(Bool.self, forKey: .isActive)
        isFollowUp = try container.decode(Bool.self, forKey: .isFollowUp)
        assignedUserId = try container.decodeIfPresent(Int.self, forKey: .assignedUserId)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
    }

    enum CodingKeys: String, CodingKey {
        case id, householdId, choreId, frequencyType, timePeriod
        case specificTime, timesOfDay, daysOfWeek, intervalDays
        case dayOfMonth, monthWeekday, monthOfYear
        case recurrenceEnd, startDate, targetCount
        case isActive, isFollowUp, assignedUserId
        case createdAt, updatedAt
    }
}

struct MonthWeekday: Codable, Equatable {
    let week: Int
    let day: Int
}

// MARK: - Notifications

struct AppNotification: Codable, Identifiable, Equatable {
    let id: Int
    let userId: Int
    let type: String
    let title: String
    let body: String
    let isRead: Bool
    let createdAt: Date
}

struct NotificationTypeInfo: Codable, Identifiable, Equatable {
    let type: String
    let label: String
    let description: String

    var id: String { type }
}

// MARK: - Preferences

struct ReminderPreference: Codable, Equatable {
    let userId: Int
    let pushEnabled: Bool
    let emailEnabled: Bool
    let quietHoursStart: String
    let quietHoursEnd: String
    let timezone: String
    @EmptyIfNull var enabledPushTypes: [String]
    let defaultReminderLeadMinutes: Int
}

struct ChoreReminderPref: Codable, Equatable {
    let userId: Int
    let choreId: Int
    let enabled: Bool
    let leadMinutes: Int
}

struct ChoreReminderPrefsResponse: Codable {
    @EmptyIfNull var prefs: [ChoreReminderPref]
}

struct ChoreReminderPrefResponse: Codable {
    let pref: ChoreReminderPref
}

struct UserPreferences: Codable, Equatable {
    let choreOrder: [Int]
    let hiddenHomeChoreIds: [Int]
    let timezone: String
    /// "ml" (canonical, default) or "oz". Volumes are stored in mL; this is display-only.
    let volumeUnit: String
    let statsSectionOrder: [String]
    let statsSectionHidden: [String]
    let statsWidgets: [StatsWidget]
    /// Hides the in-app unread notifications badge; notifications still
    /// accumulate. Server default is false.
    let hideNotificationBadge: Bool

    init(choreOrder: [Int], hiddenHomeChoreIds: [Int], timezone: String, volumeUnit: String = "ml", statsSectionOrder: [String] = [], statsSectionHidden: [String] = [], statsWidgets: [StatsWidget] = [], hideNotificationBadge: Bool = false) {
        self.choreOrder = choreOrder
        self.hiddenHomeChoreIds = hiddenHomeChoreIds
        self.timezone = timezone
        self.volumeUnit = volumeUnit
        self.statsSectionOrder = statsSectionOrder
        self.statsSectionHidden = statsSectionHidden
        self.statsWidgets = statsWidgets
        self.hideNotificationBadge = hideNotificationBadge
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        choreOrder = try container.decodeIfPresent([Int].self, forKey: .choreOrder) ?? []
        hiddenHomeChoreIds = try container.decodeIfPresent([Int].self, forKey: .hiddenHomeChoreIds) ?? []
        timezone = try container.decodeIfPresent(String.self, forKey: .timezone) ?? ""
        volumeUnit = try container.decodeIfPresent(String.self, forKey: .volumeUnit) ?? "ml"
        statsSectionOrder = try container.decodeIfPresent([String].self, forKey: .statsSectionOrder) ?? []
        statsSectionHidden = try container.decodeIfPresent([String].self, forKey: .statsSectionHidden) ?? []
        statsWidgets = try container.decodeIfPresent([StatsWidget].self, forKey: .statsWidgets) ?? []
        hideNotificationBadge = try container.decodeIfPresent(Bool.self, forKey: .hideNotificationBadge) ?? false
    }

    enum CodingKeys: String, CodingKey {
        case choreOrder, hiddenHomeChoreIds, timezone, volumeUnit
        case statsSectionOrder, statsSectionHidden, statsWidgets
        case hideNotificationBadge
    }
}

/// A user-defined stats widget (migration 037). Server-validated closed schema:
/// every field is an enum/allowlist server-side; `title` is data — render it
/// only as plain Text, never as attributed/markdown content.
struct StatsWidget: Codable, Identifiable, Equatable {
    let id: String
    let type: String     // timeseries | total | last-done | interval | member-split | top-list
    let choreIds: [Int]
    let metric: String   // count | amount | rating | duration
    let agg: String      // sum | avg | min | max
    let period: String   // day | week | month | all
    let grain: String    // daily | weekly | monthly
    let title: String

    init(id: String, type: String, choreIds: [Int], metric: String, agg: String, period: String, grain: String, title: String) {
        self.id = id
        self.type = type
        self.choreIds = choreIds
        self.metric = metric
        self.agg = agg
        self.period = period
        self.grain = grain
        self.title = title
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        type = try container.decode(String.self, forKey: .type)
        choreIds = try container.decodeIfPresent([Int].self, forKey: .choreIds) ?? []
        metric = try container.decodeIfPresent(String.self, forKey: .metric) ?? ""
        agg = try container.decodeIfPresent(String.self, forKey: .agg) ?? ""
        period = try container.decodeIfPresent(String.self, forKey: .period) ?? ""
        grain = try container.decodeIfPresent(String.self, forKey: .grain) ?? ""
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
    }
}

// MARK: - Day Notes

/// One shared free-text diary note per household+date (migration 038).
struct DayNote: Codable, Equatable {
    let date: String // YYYY-MM-DD
    let note: String
    let updatedBy: Int?
    let updatedAt: Date
}

// MARK: - Stats DTOs

struct LeaderboardEntry: Codable, Equatable {
    let userId: Int
    let count: Int
}

struct Streaks: Codable, Equatable {
    let current: Int
    let longest: Int
}

struct HeatmapEntry: Codable, Equatable {
    let date: String
    let count: Int
}

struct BreakdownEntry: Codable, Equatable {
    let category: String
    let count: Int
}

struct RecapTopPerformer: Codable, Equatable {
    let userId: Int
    let count: Int
}

struct Recap: Codable, Equatable {
    let totalChores: Int
    let topPerformer: RecapTopPerformer?
    let mostActiveDay: String
    @EmptyIfNull var byCategory: [BreakdownEntry]
}

struct StatsOverview: Codable, Equatable {
    @EmptyIfNull var leaderboard: [LeaderboardEntry]
    let streaks: Streaks
    @EmptyIfNull var breakdown: [BreakdownEntry]
    let recap: Recap
}

struct BusyHour: Codable, Equatable {
    let hour: Int
    let count: Int
}

struct TopChore: Codable, Equatable {
    let choreId: Int
    let choreName: String
    let choreIcon: String
    let count: Int
}

struct ChoreStat: Codable, Equatable {
    let choreId: Int
    let choreName: String
    let choreIcon: String
    let totalThisWeek: Int
    let totalThisMonth: Int
    /// Count within the requested range/period (`?period=day|week|month`).
    /// The PWA's Chores section renders this; defaults 0 for old fixtures.
    let totalInRange: Int
    let indicatorCounts: [String: Int]?
    let volumeHistory: [VolumePoint]?
    let avgVolume: Double?
    let hasVolume: Bool
    let hasIndicators: Bool

    init(choreId: Int, choreName: String, choreIcon: String, totalThisWeek: Int, totalThisMonth: Int, totalInRange: Int = 0, indicatorCounts: [String: Int]? = nil, volumeHistory: [VolumePoint]? = nil, avgVolume: Double? = nil, hasVolume: Bool = false, hasIndicators: Bool = false) {
        self.choreId = choreId
        self.choreName = choreName
        self.choreIcon = choreIcon
        self.totalThisWeek = totalThisWeek
        self.totalThisMonth = totalThisMonth
        self.totalInRange = totalInRange
        self.indicatorCounts = indicatorCounts
        self.volumeHistory = volumeHistory
        self.avgVolume = avgVolume
        self.hasVolume = hasVolume
        self.hasIndicators = hasIndicators
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        choreId = try container.decode(Int.self, forKey: .choreId)
        choreName = try container.decode(String.self, forKey: .choreName)
        choreIcon = try container.decodeIfPresent(String.self, forKey: .choreIcon) ?? ""
        totalThisWeek = try container.decodeIfPresent(Int.self, forKey: .totalThisWeek) ?? 0
        totalThisMonth = try container.decodeIfPresent(Int.self, forKey: .totalThisMonth) ?? 0
        totalInRange = try container.decodeIfPresent(Int.self, forKey: .totalInRange) ?? 0
        indicatorCounts = try container.decodeIfPresent([String: Int].self, forKey: .indicatorCounts)
        volumeHistory = try container.decodeIfPresent([VolumePoint].self, forKey: .volumeHistory)
        avgVolume = try container.decodeIfPresent(Double.self, forKey: .avgVolume)
        hasVolume = try container.decodeIfPresent(Bool.self, forKey: .hasVolume) ?? false
        hasIndicators = try container.decodeIfPresent(Bool.self, forKey: .hasIndicators) ?? false
    }
}

struct VolumePoint: Codable, Equatable {
    let date: String
    let totalML: Int
}

struct TimeSeriesPeriod: Codable, Equatable {
    var amountsByUnit: [String: Int]? = nil
    let start: String
    let end: String
    let count: Int
    let totalML: Int?
    let totalDuration: Int?
    let indicators: [String: Int]?
    let volumeByIndicator: [String: Int]?
}

struct TimeSeriesByMember: Codable, Equatable {
    let userId: Int
    let count: Int
}

struct ChoreTimeSeries: Codable, Equatable {
    let choreId: Int
    let choreName: String
    let choreIcon: String
    let metricType: String?
    let metricUnit: String?
    @EmptyIfNull var byMember: [TimeSeriesByMember]
    @EmptyIfNull var periods: [TimeSeriesPeriod]
}

/// One inter-feed gap from `GET /api/stats/feeding-gaps` (cluster-feeding
/// analysis; `?choreId=` generalizes it to any chore).
struct FeedingGap: Codable, Equatable {
    let hour: Int
    let gapMinutes: Int
    let precedingVolume: Int
    let followUpVolume: Int
    let date: String
}

/// Period-scoped aggregate for one chore (`GET /api/stats/chores/{id}/summary`).
/// Backs the total / member-split widget types.
struct ChoreSummary: Codable, Equatable {
    var amountsByUnit: [String: Int]? = nil
    let choreId: Int
    let count: Int
    let totalML: Int
    let totalDuration: Int
    @EmptyIfNull var byMember: [LeaderboardEntry]
    let metricType: String?
    let metricUnit: String?
}

// MARK: - Response Wrappers

struct UserResponse: Codable {
    let user: User?
}

struct HouseholdResponse: Codable {
    let household: Household
    let members: [Member]
    let historicalMembers: [HistoricalMember]
    let invites: [Invite]

    enum CodingKeys: String, CodingKey {
        case household, members, historicalMembers, invites
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        household = try container.decode(Household.self, forKey: .household)
        members = try container.decodeIfPresent([Member].self, forKey: .members) ?? []
        historicalMembers = try container.decodeIfPresent([HistoricalMember].self, forKey: .historicalMembers) ?? []
        invites = try container.decodeIfPresent([Invite].self, forKey: .invites) ?? []
    }
}

struct HouseholdOnlyResponse: Codable {
    let household: Household
}

struct HouseholdsResponse: Codable {
    @EmptyIfNull var households: [HouseholdWithRole]
}

struct InvitesResponse: Codable {
    @EmptyIfNull var invites: [Invite]
}

struct InviteResponse: Codable {
    let invite: Invite
}

struct ChoresResponse: Codable {
    @EmptyIfNull var chores: [Chore]
}

struct ChoreResponse: Codable {
    let chore: Chore
}

struct DefaultsResponse: Codable {
    @EmptyIfNull var defaults: [Chore]
}

/// An activity pack offered during setup and in Manage (`GET /api/packs`).
struct ActivityPack: Codable, Identifiable, Equatable {
    let key: String
    let version: Int
    let title: String
    let icon: String
    let summary: String
    /// Set for a pack that takes names (a baby, pets): the label for one name.
    let nameLabel: String?
    var id: String { key }
}

struct ActivityPacksResponse: Codable {
    @EmptyIfNull var packs: [ActivityPack]
}

/// The activities `POST /api/chores/packs` added; ones the household already
/// had are left out.
struct AddPacksResponse: Codable {
    @EmptyIfNull var added: [Chore]
}

struct LogResponse: Codable {
    let log: ChoreLog
    /// The chore's latest log after this save (another log when this one was
    /// backdated). nil when the server did not report it.
    var latest: ChoreLog? = nil
}

/// A log edit's or delete's answer. `reportsLatest` with a nil `latest` means
/// the chore has no logs left; without `reportsLatest` (an older server) the
/// client reloads latest-per-chore instead.
struct LogChangeResponse: Decodable {
    let status: String
    let latest: ChoreLog?
    let reportsLatest: Bool

    enum CodingKeys: String, CodingKey { case status, latest }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        status = try container.decodeIfPresent(String.self, forKey: .status) ?? ""
        reportsLatest = container.contains(.latest)
        latest = try container.decodeIfPresent(ChoreLog.self, forKey: .latest)
    }
}

struct LogsResponse: Codable {
    @EmptyIfNull var logs: [ChoreLog]
}

struct TodayResponse: Codable {
    @EmptyIfNull var logs: [ChoreLog]
    let summary: DailySummary
    let date: String
}

struct HistoryResponse: Codable {
    @EmptyIfNull var logs: [ChoreLog]
    let hasMore: Bool
    // Absent on text-search responses (`?q=`), which are a flat, capped,
    // newest-first list rather than a paginated window.
    let start: String?
    let end: String?
}

struct LatestLogsResponse: Codable {
    let latestLogs: [String: ChoreLog]
}

struct SchedulesResponse: Codable {
    @EmptyIfNull var schedules: [ChoreSchedule]
}

struct ScheduleResponse: Codable {
    let schedule: ChoreSchedule
}

struct ScheduleForDateResponse: Codable {
    @EmptyIfNull var schedules: [ChoreSchedule]
    let date: String
}

struct NotificationsResponse: Codable {
    @EmptyIfNull var notifications: [AppNotification]
    let unreadCount: Int
    var nextCursor: String? = nil
}

struct NotificationPrefsResponse: Codable {
    let preferences: ReminderPreference
    @EmptyIfNull var availableTypes: [NotificationTypeInfo]
}

struct UserPreferencesResponse: Codable {
    let preferences: UserPreferences
}

struct StatusResponse: Codable {
    let status: String
}

struct LeaderboardResponse: Codable {
    @EmptyIfNull var leaderboard: [LeaderboardEntry]
    let start: String?
    let end: String?
}

struct StreaksResponse: Codable {
    let streaks: Streaks
}

struct HeatmapResponse: Codable {
    @EmptyIfNull var heatmap: [HeatmapEntry]
}

struct BreakdownResponse: Codable {
    @EmptyIfNull var breakdown: [BreakdownEntry]
    let start: String
    let end: String
}

struct RecapResponse: Codable {
    let recap: Recap
}

struct OverviewResponse: Codable {
    let overview: StatsOverview
}

struct BusyHoursResponse: Codable {
    @EmptyIfNull var busyHours: [BusyHour]
    let start: String
    let end: String
}

struct TopChoresResponse: Codable {
    @EmptyIfNull var topChores: [TopChore]
}

struct ChoreStatsResponse: Codable {
    @EmptyIfNull var choreStats: [ChoreStat]
    let start: String
    let end: String
}

struct SingleChoreStatsResponse: Codable {
    let choreStats: ChoreStat
}

struct TimeSeriesResponse: Codable {
    let timeSeries: ChoreTimeSeries
}

struct ChoreSummaryResponse: Codable {
    let summary: ChoreSummary
}

struct FeedingGapsResponse: Codable {
    @EmptyIfNull var feedingGaps: [FeedingGap]
}

struct DayNotesResponse: Codable {
    @EmptyIfNull var notes: [DayNote]
}

struct DayNoteResponse: Codable {
    let note: DayNote
}

struct RecentAmountsResponse: Codable {
    @EmptyIfNull var amounts: [Int]
    /// A type activity's latest distinct logs, types and amounts together
    /// (absent from servers before own units).
    @EmptyIfNull var entries: [RecentEntry] = []
}

/// One recent log of a type activity, as the log sheet offers it again.
struct RecentEntry: Codable, Equatable {
    @EmptyIfNull var indicators: [String]
    let indicatorVolumes: [String: Int]?
    let indicatorAmounts: [String: TypedAmount]?
    /// Each type's choices as one text (absent from servers before choices).
    var indicatorChoices: [String: String]? = nil
    /// Each type's choices (absent from servers before lists).
    var indicatorChoiceLists: [String: [String]]? = nil

    var choiceLists: [String: [String]] { pickedChoiceLists(lists: indicatorChoiceLists, single: indicatorChoices) }
}
