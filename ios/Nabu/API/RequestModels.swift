import Foundation

// MARK: - Auth

struct RegisterRequest: Codable {
    let email: String
    let password: String
}

struct LoginRequest: Codable {
    let email: String
    let password: String
}

struct MagicLinkRequest: Codable {
    let email: String
}

struct ForgotPasswordRequest: Codable {
    let email: String
}

struct ResetPasswordRequest: Codable {
    let token: String
    let password: String
}

struct ChangePasswordRequest: Codable {
    let currentPassword: String
    let newPassword: String

    enum CodingKeys: String, CodingKey {
        case currentPassword = "current_password"
        case newPassword = "new_password"
    }
}

// MARK: - Household

struct CreateHouseholdRequest: Codable {
    let name: String
    let initials: String
}

struct UpdateHouseholdRequest: Codable {
    let name: String
    let initials: String
}

struct JoinHouseholdRequest: Codable {
    let inviteCode: String
}

/// A chosen activity pack and the names it applies to. No names: the field
/// is left out.
struct PackPick: Codable, Equatable {
    let key: String
    var names: [String]? = nil
}

struct AddPacksRequest: Codable, Equatable {
    let packs: [PackPick]
}

struct UpdateMemberRoleRequest: Codable {
    let role: String
}

struct UpdateMemberAccessRequest: Codable {
    let suspended: Bool
}

struct TransferOwnershipRequest: Codable {
    let newOwnerId: Int
}

// MARK: - Chores

struct CreateChoreRequest: Codable {
    let name: String
    let icon: String?
    let color: String?
    let category: String?
    let indicatorLabels: [String]?
    let indicatorDefaults: [String]?
    let followUpEnabled: Bool?
    let metricType: String?   // none | amount | rating | duration
    let metricUnit: String?   // unit label for amount metrics (mL/oz/g/min/custom)
    let subjects: [String]?
    let visibility: String?   // household | admins
    /// Per-type settings (see IndicatorOption); nil sends none.
    let indicatorOptions: [String: IndicatorOption]?

    init(name: String, icon: String?, color: String?, category: String?, indicatorLabels: [String]?, indicatorDefaults: [String]?, followUpEnabled: Bool?, metricType: String? = nil, metricUnit: String? = nil, subjects: [String]? = nil, visibility: String? = nil, indicatorOptions: [String: IndicatorOption]? = nil) {
        self.indicatorOptions = indicatorOptions
        self.name = name
        self.icon = icon
        self.color = color
        self.category = category
        self.indicatorLabels = indicatorLabels
        self.indicatorDefaults = indicatorDefaults
        self.followUpEnabled = followUpEnabled
        self.metricType = metricType
        self.metricUnit = metricUnit
        self.subjects = subjects
        self.visibility = visibility
    }

    enum CodingKeys: String, CodingKey {
        case name, icon, color, category
        case indicatorLabels, indicatorDefaults
        case followUpEnabled
        case metricType, metricUnit, subjects, visibility
        case indicatorOptions
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(name, forKey: .name)
        try container.encodeIfPresent(icon, forKey: .icon)
        try container.encodeIfPresent(color, forKey: .color)
        try container.encodeIfPresent(category, forKey: .category)
        try container.encodeIfPresent(indicatorLabels, forKey: .indicatorLabels)
        try container.encodeIfPresent(indicatorDefaults, forKey: .indicatorDefaults)
        try container.encodeIfPresent(followUpEnabled, forKey: .followUpEnabled)
        try container.encodeIfPresent(metricType, forKey: .metricType)
        try container.encodeIfPresent(metricUnit, forKey: .metricUnit)
        try container.encodeIfPresent(subjects, forKey: .subjects)
        try container.encodeIfPresent(visibility, forKey: .visibility)
        try container.encodeIfPresent(indicatorOptions, forKey: .indicatorOptions)
    }
}

struct PatchChoreRequest: Codable {
    let name: String?
    let icon: String?
    let color: String?
    let category: String?
    let indicatorLabels: [String]?
    let indicatorDefaults: [String]?
    let followUpEnabled: Bool?
    let metricType: String?
    let metricUnit: String?
    let subjects: [String]?
    let visibility: String?
    /// Replaces the per-type settings when set; nil leaves them.
    var indicatorOptions: [String: IndicatorOption]? = nil
}

struct ReorderChoresRequest: Codable {
    let choreIds: [Int]
}

// MARK: - Logs

struct CreateLogRequest: Codable, Equatable {
    let choreId: Int
    let metricUnit: String?
    let note: String?
    let indicators: [String]?
    let date: String?
    let hour: Int?
    let completedAt: String?
    let volumeML: Int?
    let userId: Int?
    let indicatorVolumes: [String: Int]?
    /// Amounts of types with their own unit ("4 bites" of solids).
    let indicatorAmounts: [String: TypedAmount]?
    /// One choice per type, as this app sent before a type could have
    /// several; a log queued then still has it.
    let indicatorChoices: [String: String]?
    /// What was picked from each type's choices: carrot and chicken.
    let indicatorChoiceLists: [String: [String]]?
    let followUpMinutes: Int?
    let followUpTime: String?
    let rating: Int?
    let title: String?
    let durationSeconds: Int?
    let subject: String?
    /// Client-generated token (≤64 chars) so offline replays de-dup server-side.
    let idempotencyKey: String?

    init(choreId: Int, note: String?, indicators: [String]?, date: String?, hour: Int?, completedAt: String?, volumeML: Int?, userId: Int?, indicatorVolumes: [String: Int]?, followUpMinutes: Int?, followUpTime: String?, rating: Int? = nil, title: String? = nil, durationSeconds: Int? = nil, subject: String? = nil, idempotencyKey: String? = nil, metricUnit: String? = nil, indicatorAmounts: [String: TypedAmount]? = nil, indicatorChoices: [String: String]? = nil, indicatorChoiceLists: [String: [String]]? = nil) {
        self.choreId = choreId
        self.indicatorAmounts = indicatorAmounts
        self.indicatorChoices = indicatorChoices
        self.indicatorChoiceLists = indicatorChoiceLists
        self.metricUnit = metricUnit
        self.note = note
        self.indicators = indicators
        self.date = date
        self.hour = hour
        self.completedAt = completedAt
        self.volumeML = volumeML
        self.userId = userId
        self.indicatorVolumes = indicatorVolumes
        self.followUpMinutes = followUpMinutes
        self.followUpTime = followUpTime
        self.rating = rating
        self.title = title
        self.durationSeconds = durationSeconds
        self.subject = subject
        self.idempotencyKey = idempotencyKey
    }

    enum CodingKeys: String, CodingKey {
        case choreId, note, indicators, date, hour, completedAt
        case volumeML = "volumeML"
        case userId
        case indicatorVolumes, indicatorAmounts, indicatorChoices, indicatorChoiceLists
        case followUpMinutes
        case followUpTime
        case metricUnit, rating, title, durationSeconds, subject, idempotencyKey
    }
}

struct UpdateLogRequest: Codable {
    let metricUnit: String?
    let note: String?
    let indicators: [String]?
    let volumeML: Int??
    let userId: Int?
    let completedAt: String?
    let hour: Int?
    let date: String?
    let indicatorVolumes: [String: Int]?
    /// Replaces the own-unit amounts when set; nil leaves them (the server
    /// still drops the amount of a type the update takes off).
    let indicatorAmounts: [String: TypedAmount]?
    /// Replaces the choices when set; nil leaves them (the server still drops
    /// the choices of a type the update takes off).
    let indicatorChoiceLists: [String: [String]]?
    let rating: Int??
    let title: String??
    let durationSeconds: Int??
    /// Double-optional: outer nil omits the key (no change); `.some(nil)`
    /// sends an explicit JSON null (clears the subject), matching the PWA.
    let subject: String??

    init(note: String?, indicators: [String]?, volumeML: Int??, userId: Int?, completedAt: String?, hour: Int?, date: String?, indicatorVolumes: [String: Int]?, rating: Int?? = nil, title: String?? = nil, durationSeconds: Int?? = nil, subject: String?? = nil, metricUnit: String? = nil, indicatorAmounts: [String: TypedAmount]? = nil, indicatorChoiceLists: [String: [String]]? = nil) {
        self.metricUnit = metricUnit
        self.indicatorAmounts = indicatorAmounts
        self.indicatorChoiceLists = indicatorChoiceLists
        self.note = note
        self.indicators = indicators
        self.volumeML = volumeML
        self.userId = userId
        self.completedAt = completedAt
        self.hour = hour
        self.date = date
        self.indicatorVolumes = indicatorVolumes
        self.rating = rating
        self.title = title
        self.durationSeconds = durationSeconds
        self.subject = subject
    }

    enum CodingKeys: String, CodingKey {
        case note, indicators, date, hour, completedAt
        case volumeML = "volumeML"
        case userId
        case indicatorVolumes, indicatorAmounts, indicatorChoiceLists
        case metricUnit, rating, title, durationSeconds, subject
    }
}

// MARK: - Schedules

struct CreateScheduleRequest: Codable {
    let choreId: Int
    let frequencyType: String?
    let timePeriod: String?
    let specificTime: String?
    let daysOfWeek: [Int]?
    let intervalDays: Int?
    let dayOfMonth: Int?
    let monthWeekday: MonthWeekday?
    let monthOfYear: Int?
    let startDate: String?
    let recurrenceEnd: String?
    let targetCount: Int?
    let isActive: Bool?
    let assignedUserId: Int?
}

struct PatchScheduleRequest: Codable {
    let choreId: Int?
    let timePeriod: String?
    let specificTime: String??
    let frequencyType: String?
    let isActive: Bool?
    let daysOfWeek: [Int]?
    let intervalDays: Int?
    let dayOfMonth: Int?
    let monthOfYear: Int?
    let startDate: String??
    let recurrenceEnd: String??

    enum CodingKeys: String, CodingKey {
        case choreId, timePeriod, specificTime, frequencyType
        case isActive, daysOfWeek, intervalDays, dayOfMonth
        case monthOfYear, startDate, recurrenceEnd
    }
}

// MARK: - Preferences

struct PatchNotificationPrefsRequest: Codable {
    let pushEnabled: Bool?
    let emailEnabled: Bool?
    let enabledPushTypes: [String]?
    let defaultReminderLeadMinutes: Int?
}

struct PatchUserPreferencesRequest: Codable {
    var choreOrder: [Int]? = nil
    var hiddenHomeChoreIds: [Int]? = nil
    var timezone: String? = nil
    var volumeUnit: String? = nil
    var statsSectionOrder: [String]? = nil
    var statsSectionHidden: [String]? = nil
    var statsWidgets: [StatsWidget]? = nil
    var hideNotificationBadge: Bool? = nil
}

// MARK: - Day notes

/// Body of `PUT /api/day-notes/{date}`. An empty note clears the day's entry.
struct SetDayNoteRequest: Codable {
    let note: String
}

// MARK: - Account

/// Body of `DELETE /api/me`. The server requires the literal string "DELETE"
/// so the account cannot be destroyed by a single stray request. By default
/// the user's logs in shared households stay, shown as "Former member";
/// `deleteLogs` / `deleteNotes` opt in to removing them or their notes.
/// `PATCH /api/me`: the name and color the household sees. A nil color
/// keeps the current one.
struct UpdateProfileRequest: Codable, Equatable {
    let displayName: String
    var avatarColor: String?
}

struct DeleteAccountRequest: Codable {
    let confirm: String
    var deleteLogs = false
    var deleteNotes = false
}

// MARK: - Push

struct PushSubscribeRequest: Codable {
    let subscription: PushSubscription
}

struct PushSubscription: Codable {
    let endpoint: String
    let keys: PushKeys
}

struct PushKeys: Codable {
    let p256dh: String
    let auth: String
}

struct PushUnsubscribeRequest: Codable {
    let endpoint: String
}

// MARK: - Reminders

/// Body of `POST /api/reminders/snooze` — sent by the notification
/// "Snooze 30m" action (parity with the PWA service worker).
struct ReminderSnoozeRequest: Codable {
    let choreId: Int
    let minutes: Int
}

// MARK: - Sign in with Apple

/// Body of `POST /api/auth/apple/native`: the identity token from
/// ASAuthorizationController plus the nonce the app set on the request
/// (the server verifies Apple echoed it into the token).
struct AppleNativeAuthRequest: Codable {
    let identityToken: String
    let nonce: String
}

// MARK: - APNs

struct APNsRegisterRequest: Codable {
    let token: String
    let environment: String
    let bundleId: String
    let deviceName: String
}

struct APNsUnregisterRequest: Codable {
    let token: String
}
