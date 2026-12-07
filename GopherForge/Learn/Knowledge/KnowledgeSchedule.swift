import Foundation

/// One rating of one card. The schedule is never stored: it is recomputed from
/// these events, so Undo is deleting an event and a replayed event is a no-op.
struct KnowledgeReviewEvent: Codable, Equatable, Identifiable, Sendable {
    enum Rating: String, Codable, Sendable {
        /// I forgot.
        case again
        /// I remembered. A self-assessment, not a compiler verdict.
        case good
    }

    let id: UUID
    let cardID: String
    let cardRevision: Int
    let rating: Rating
    /// An absolute instant. Days are derived from it with the learner's
    /// calendar when the schedule is computed.
    let at: Date
    /// False for Practice and Explore: free play, kept in the card's history
    /// but never moving its due date.
    let scheduled: Bool
}

/// What the event log says about one card.
struct KnowledgeCardState: Equatable, Sendable {
    /// Index into the interval ladder of the last step earned; -1 before the
    /// first Good.
    var level = -1
    var reviews = 0
    var lapses = 0
    var lastRating: KnowledgeReviewEvent.Rating?
    var lastReviewedAt: Date?
    var firstScheduledAt: Date?
    /// Nil until the card has been rated in Review.
    var dueAt: Date?
    var intervalDays: Int? { level >= 0 ? KnowledgeScheduler.ladderDays[level] : nil }

    var isNew: Bool { firstScheduledAt == nil }
    func isDue(at now: Date) -> Bool { dueAt.map { $0 <= now } ?? false }
}

/// A deliberately transparent schedule: Again / Good, a fixed ladder of
/// intervals, no hidden model. It is a starting heuristic, not an optimized
/// spaced-repetition algorithm, and the app does not claim otherwise.
///
/// - The first Good makes the card due tomorrow; each further Good moves one
///   step up 1 → 3 → 7 → 14 → 30 → 60 days, and stays at 60.
/// - Again makes the card due now (the session shows it again after a few
///   other cards) and drops it two steps, so the next Good earns a shorter
///   interval than the one that was forgotten.
/// - Due dates fall at the start of the learner's local day, computed with
///   calendar arithmetic, so daylight-saving changes never shift a card by an
///   hour into the wrong day.
enum KnowledgeScheduler {
    static let ladderDays = [1, 3, 7, 14, 30, 60]

    static func apply(
        _ event: KnowledgeReviewEvent, to state: KnowledgeCardState, calendar: Calendar
    ) -> KnowledgeCardState {
        var next = state
        next.reviews += 1
        next.lastRating = event.rating
        next.lastReviewedAt = event.at
        guard event.scheduled else { return next }
        if next.firstScheduledAt == nil { next.firstScheduledAt = event.at }
        switch event.rating {
        case .good:
            next.level = min(state.level + 1, ladderDays.count - 1)
            let day = calendar.startOfDay(for: event.at)
            next.dueAt = calendar.date(byAdding: .day, value: ladderDays[next.level], to: day)
        case .again:
            next.lapses += 1
            next.level = max(-1, state.level - 2)
            next.dueAt = event.at
        }
        return next
    }

    /// Folds the log in time order. Duplicate deliveries of one event count once.
    static func states(
        from events: [KnowledgeReviewEvent], calendar: Calendar
    ) -> [String: KnowledgeCardState] {
        var seen = Set<UUID>()
        var result: [String: KnowledgeCardState] = [:]
        let ordered = events.enumerated().sorted {
            $0.element.at == $1.element.at ? $0.offset < $1.offset : $0.element.at < $1.element.at
        }
        for (_, event) in ordered where seen.insert(event.id).inserted {
            result[event.cardID] = apply(event, to: result[event.cardID] ?? KnowledgeCardState(), calendar: calendar)
        }
        return result
    }

    /// Cards whose first scheduled review fell on the learner's current day.
    static func newIntroducedToday(
        _ states: [String: KnowledgeCardState], now: Date, calendar: Calendar
    ) -> Int {
        states.values.count { $0.firstScheduledAt.map { calendar.isDate($0, inSameDayAs: now) } ?? false }
    }
}

/// Builds the queue for a session from the catalog and the schedule.
enum KnowledgeQueue {
    struct Settings: Equatable, Sendable {
        var sessionSize = 10
        var newPerDay = 5
        static let sessionSizes = [5, 10, 20]
        static let newPerDayOptions = [3, 5, 10, 20]
    }

    /// Review: due cards first (concepts with a pending mistake before the
    /// rest, then the longest overdue), then new cards in course order up to
    /// today's allowance. Only eligible cards — learned or added on purpose.
    static func review(
        cards: [KnowledgeCard], eligible: Set<String>, states: [String: KnowledgeCardState],
        pendingConcepts: Set<String>, settings: Settings, now: Date, calendar: Calendar
    ) -> [String] {
        let candidates = cards.filter { eligible.contains($0.id) }
        let due = candidates
            .filter { states[$0.id]?.isDue(at: now) ?? false }
            .sorted { lhs, rhs in
                let lp = pendingConcepts.contains(lhs.conceptId), rp = pendingConcepts.contains(rhs.conceptId)
                if lp != rp { return lp }
                let ld = states[lhs.id]?.dueAt ?? now, rd = states[rhs.id]?.dueAt ?? now
                return ld == rd ? lhs.number < rhs.number : ld < rd
            }
        let allowance = max(0, settings.newPerDay - KnowledgeScheduler.newIntroducedToday(states, now: now, calendar: calendar))
        let fresh = candidates.filter { states[$0.id]?.isNew ?? true }
            .sorted { $0.number < $1.number }
            .prefix(allowance)
        return spread(Array((due + fresh).prefix(settings.sessionSize)))
    }

    /// Practice and Explore: no schedule, least recently seen first.
    static func practice(
        cards: [KnowledgeCard], states: [String: KnowledgeCardState], size: Int
    ) -> [String] {
        let ordered = cards.sorted { lhs, rhs in
            let l = states[lhs.id]?.lastReviewedAt ?? .distantPast
            let r = states[rhs.id]?.lastReviewedAt ?? .distantPast
            return l == r ? lhs.number < rhs.number : l < r
        }
        return spread(Array(ordered.prefix(size)))
    }

    /// Avoids two cards about the same concept back to back where another
    /// card can go between them, so a session is not an avalanche of one idea.
    static func spread(_ cards: [KnowledgeCard]) -> [String] {
        var remaining = cards
        var result: [KnowledgeCard] = []
        while !remaining.isEmpty {
            let index = remaining.firstIndex { $0.conceptId != result.last?.conceptId } ?? 0
            result.append(remaining.remove(at: index))
        }
        return result.map(\.id)
    }

    /// Where a card rated Again comes back: after three other cards, or at the
    /// end of a shorter queue.
    static let againGap = 3
}
