import Foundation

/// A Connect the Rules board: conditions on the left, consequences on the
/// right, each pair grounded in one card.
///
/// It plays on the existing matching engine. Pairs keep stable IDs, so a
/// shuffle, a rotation or a relaunch never changes which tile is right. Every
/// board has exactly one solution: `scripts/knowledge.py` rejects a board where
/// a right tile could honestly answer two left tiles, and the board is rewritten.
struct RuleBoard: Codable, Equatable, Identifiable, Sendable {
    struct Pair: Codable, Equatable, Identifiable, Sendable {
        let id: String
        let left: String
        let leftIsCode: Bool?
        let right: String
        let cardId: String
        /// Shown after the pair is connected: the exact reason, briefly.
        let why: String
    }

    let id: String
    let title: String
    let summary: String
    let pairs: [Pair]

    /// The matching engine's form of this board, limited to `pairIDs`.
    func drill(in bundle: KnowledgeBundle, keeping pairIDs: Set<String>? = nil) -> MatchingDrill {
        let kept = pairs.filter { pairIDs?.contains($0.id) ?? true }
        return MatchingDrill(
            id: "rules.\(id)",
            title: title,
            subtitle: summary,
            unitID: kept.first.flatMap { bundle.card(id: $0.cardId)?.unitId } ?? "core",
            pairs: kept.map { pair in
                let card = bundle.card(id: pair.cardId)
                return MatchingPair(
                    id: pair.id, prompt: pair.left, answer: pair.right,
                    conceptTag: card?.conceptId ?? "", requiredLessonID: card?.primaryLessonId,
                    promptIsCode: pair.leftIsCode ?? false
                )
            }
        )
    }
}

/// Which boards and pairs a learner can play.
enum RuleBoardCatalog {
    /// Fewer pairs than this and a board becomes a guessing game.
    static let minimumPairs = 3

    /// In Review, only pairs whose card the learner has learned; a board with
    /// fewer than three such pairs is not offered. Explore plays every board.
    static func playable(
        _ bundle: KnowledgeBundle, eligibleCards: Set<String>, explore: Bool
    ) -> [(board: RuleBoard, pairIDs: Set<String>)] {
        bundle.boards.compactMap { board in
            let ids = Set(board.pairs.filter { explore || eligibleCards.contains($0.cardId) }.map(\.id))
            return ids.count >= minimumPairs ? (board, ids) : nil
        }
    }
}

/// What one board run proved, kept apart from mere completion: a board can be
/// finished by elimination, which is not the same as knowing every pair.
struct RuleBoardResult: Codable, Equatable, Sendable {
    let boardID: String
    let completedAt: Date
    let pairIDs: [String]
    /// Pairs connected without any wrong connection involving them.
    let firstTry: [String]
    /// Pairs involved in at least one wrong connection.
    let missed: [String]
    let explore: Bool

    var firstTryCount: Int { firstTry.count }
}
