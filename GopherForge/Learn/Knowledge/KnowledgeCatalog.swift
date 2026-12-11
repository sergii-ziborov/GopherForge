import Foundation

/// The installed knowledge content, and the rules for what a learner sees.
enum KnowledgeCatalog {
    /// Every installed course's bundle. Today only the Go course has one;
    /// other courses join the same mechanism by shipping their own.
    static var bundles: [KnowledgeBundle] {
        CourseLibrary.shared.packages.compactMap(\.knowledge)
    }

    static var go: KnowledgeBundle? { bundles.first { $0.courseId == "go" } }

    static var cards: [KnowledgeCard] { bundles.flatMap(\.cards) }

    /// Learned means the card's own lesson is complete — opening it is not
    /// enough — or the learner added the card to Review on purpose.
    static func eligible(
        _ cards: [KnowledgeCard], completed: Set<String>, optIns: Set<String>
    ) -> Set<String> {
        Set(cards.filter { completed.contains($0.primaryLessonId) || optIns.contains($0.id) }.map(\.id))
    }

    /// Cards a finished lesson unlocks, for its Review this lesson action.
    static func cards(forLesson lessonID: String) -> [KnowledgeCard] {
        cards.filter { $0.primaryLessonId == lessonID }
    }

    static func boards(forLesson lessonID: String) -> [RuleBoard] {
        guard let go else { return [] }
        let ids = Set(cards(forLesson: lessonID).map(\.id))
        return go.boards.filter { board in board.pairs.contains { ids.contains($0.cardId) } }
    }

    static func traces(forLesson lessonID: String) -> [TraceScenario] {
        bundles.flatMap(\.traces).filter { $0.primaryLessonId == lessonID || ($0.relatedLessonIds ?? []).contains(lessonID) }
    }

    /// The catalog's views of one set of cards. Each is a filter, never a copy.
    enum Filter: Hashable, Sendable {
        case learned, due, new, mistakes, bookmarked, all
        /// Interview questions: the hard-questions deck and every advanced
        /// card, learned or not.
        case interview
        case deck(String)
        case course(String)

        var title: String {
            switch self {
            case .learned: "All learned"
            case .due: "Due"
            case .new: "New"
            case .mistakes: "Mistakes"
            case .bookmarked: "Bookmarked"
            case .all: "All Go cards"
            case .interview: "Interview"
            case let .deck(id): KnowledgeCatalog.go?.decks.first { $0.id == id }?.title ?? "Deck"
            case let .course(id): id == "go" ? "Go" : id.capitalized
            }
        }
    }

    static let interviewDeckID = "go.deck.hard"

    struct Context: Sendable {
        var eligible: Set<String>
        var states: [String: KnowledgeCardState]
        var pendingConcepts: Set<String>
        var bookmarks: Set<String>
        var now: Date
    }

    static func cards(_ cards: [KnowledgeCard], matching filter: Filter, in context: Context) -> [KnowledgeCard] {
        cards.filter { card in
            let state = context.states[card.id]
            switch filter {
            case .learned: return context.eligible.contains(card.id)
            case .due: return context.eligible.contains(card.id) && (state?.isDue(at: context.now) ?? false)
            case .new: return context.eligible.contains(card.id) && (state?.isNew ?? true)
            case .mistakes:
                return context.pendingConcepts.contains(card.conceptId) || state?.lastRating == .again
            case .bookmarked: return context.bookmarks.contains(card.id)
            case .all: return true
            case .interview: return card.deckId == KnowledgeCatalog.interviewDeckID || card.difficulty == .advanced
            case let .deck(id): return card.deckId == id
            case let .course(id): return card.courseId == id
            }
        }
    }
}
