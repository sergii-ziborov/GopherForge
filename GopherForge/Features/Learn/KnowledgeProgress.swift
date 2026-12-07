import Foundation

/// The learner's card schedule and game history, observable by every screen.
///
/// Eligibility is computed from `LearnProgress.completed` at the moment it is
/// asked, so finishing a lesson unlocks its cards everywhere at once.
@MainActor
@Observable
final class KnowledgeProgress {
    static let shared = KnowledgeProgress()

    private(set) var stored = KnowledgeReviewStore.State()
    private(set) var states: [String: KnowledgeCardState] = [:]
    private(set) var loadError: String?
    var calendar: Calendar
    var clock: @Sendable () -> Date
    let store: KnowledgeReviewStore
    private let defaults: UserDefaults

    var settings: KnowledgeQueue.Settings {
        didSet {
            defaults.set(settings.sessionSize, forKey: "knowledge.sessionSize.v1")
            defaults.set(settings.newPerDay, forKey: "knowledge.newPerDay.v1")
        }
    }

    init(
        store: KnowledgeReviewStore = .shared, defaults: UserDefaults = .standard,
        calendar: Calendar = .autoupdatingCurrent, clock: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.store = store
        self.defaults = defaults
        self.calendar = calendar
        self.clock = clock
        let size = defaults.integer(forKey: "knowledge.sessionSize.v1")
        let fresh = defaults.integer(forKey: "knowledge.newPerDay.v1")
        settings = KnowledgeQueue.Settings(
            sessionSize: KnowledgeQueue.Settings.sessionSizes.contains(size) ? size : 10,
            newPerDay: KnowledgeQueue.Settings.newPerDayOptions.contains(fresh) ? fresh : 5
        )
    }

    func refresh() async {
        do {
            stored = try await store.state()
            loadError = nil
        } catch {
            loadError = "Card history could not be read. Nothing was changed."
        }
        states = KnowledgeScheduler.states(from: stored.events, calendar: calendar)
    }

    var optIns: Set<String> { Set(stored.optIns.keys) }
    var bookmarks: Set<String> { Set(stored.bookmarks) }

    func eligible(completed: Set<String>, cards: [KnowledgeCard] = KnowledgeCatalog.cards) -> Set<String> {
        KnowledgeCatalog.eligible(cards, completed: completed, optIns: optIns)
    }

    func context(completed: Set<String>, pendingConcepts: [String]) -> KnowledgeCatalog.Context {
        KnowledgeCatalog.Context(
            eligible: eligible(completed: completed), states: states,
            pendingConcepts: Set(pendingConcepts), bookmarks: bookmarks, now: clock()
        )
    }

    func reviewQueue(completed: Set<String>, pendingConcepts: [String], cards: [KnowledgeCard] = KnowledgeCatalog.cards) -> [String] {
        KnowledgeQueue.review(
            cards: cards, eligible: eligible(completed: completed, cards: cards), states: states,
            pendingConcepts: Set(pendingConcepts), settings: settings, now: clock(), calendar: calendar
        )
    }

    /// Cards due now among learned ones, without the new-card allowance.
    func dueCount(completed: Set<String>) -> Int {
        let now = clock()
        return eligible(completed: completed).count { states[$0]?.isDue(at: now) ?? false }
    }

    func newAvailableToday(completed: Set<String>) -> Int {
        let now = clock()
        let allowance = max(0, settings.newPerDay - KnowledgeScheduler.newIntroducedToday(states, now: now, calendar: calendar))
        return min(allowance, eligible(completed: completed).count { states[$0]?.isNew ?? true })
    }

    func setOptIn(_ cardID: String, _ isOn: Bool) async {
        try? await store.setOptIn(cardID, isOn, at: clock())
        await refresh()
    }

    func setBookmark(_ cardID: String, _ isOn: Bool) async {
        try? await store.setBookmark(cardID, isOn)
        await refresh()
    }

    /// A board's wrong connections join the same mistake queue as a failed
    /// compile, and only for concepts Fix mistakes can actually ask about.
    func record(_ result: RuleBoardResult, conceptTags: [String], progress: LearnProgress) async {
        try? await store.record(result)
        await progress.recordMistakes(conceptTags: conceptTags)
        await refresh()
    }

    func record(_ result: TraceResult, conceptTags: [String], progress: LearnProgress) async {
        try? await store.record(result)
        await progress.recordMistakes(conceptTags: conceptTags)
        await refresh()
    }

    func boardResults(_ boardID: String) -> [RuleBoardResult] {
        (stored.boards ?? []).filter { $0.boardID == boardID }
    }

    func traceResults(_ scenarioID: String) -> [TraceResult] {
        (stored.traces ?? []).filter { $0.scenarioID == scenarioID }
    }

    // MARK: - Sessions

    func save(checkpoint: KnowledgeSessionCheckpoint?) async {
        try? await store.save(checkpoint: checkpoint)
        await refresh()
    }

    func rate(
        _ cardID: String, revision: Int, rating: KnowledgeReviewEvent.Rating,
        scheduled: Bool, checkpoint: KnowledgeSessionCheckpoint?, eventID: UUID
    ) async -> Bool {
        let event = KnowledgeReviewEvent(
            id: eventID, cardID: cardID, cardRevision: revision, rating: rating, at: clock(), scheduled: scheduled
        )
        do {
            try await store.record(event, checkpoint: checkpoint)
            await refresh()
            return true
        } catch {
            return false
        }
    }

    func undo(eventID: UUID, checkpoint: KnowledgeSessionCheckpoint?) async {
        try? await store.undo(eventID: eventID, checkpoint: checkpoint)
        await refresh()
    }
}
