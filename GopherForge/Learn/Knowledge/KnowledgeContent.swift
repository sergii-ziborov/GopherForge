import Foundation

/// Cards, boards and traces for one course, shipped inside that course's
/// package so they install, update and work offline with it.
///
/// The authored source is `GopherForge/Resources/Knowledge/<Course>`;
/// `scripts/knowledge.py assemble` validates it, runs every fixture, and writes
/// the document the package exporter and the website both read.
struct KnowledgeBundle: Codable, Equatable, Sendable {
    let schemaVersion: Int
    let courseId: String
    let revision: String
    let toolchain: String
    let decks: [KnowledgeDeck]
    let cards: [KnowledgeCard]
    let boards: [RuleBoard]
    let traces: [TraceScenario]

    func card(id: String) -> KnowledgeCard? { cards.first { $0.id == id } }
    func cards(inDeck deckID: String) -> [KnowledgeCard] { cards.filter { $0.deckId == deckID } }
}

struct KnowledgeDeck: Codable, Equatable, Identifiable, Sendable {
    let id: String
    let number: Int
    let title: String
    let summary: String
    let references: [String]
}

/// One observable rule, asked once.
///
/// The ID never changes. A wording fix raises `revision` and keeps the review
/// history; nothing about a card's identity depends on its text.
struct KnowledgeCard: Codable, Equatable, Identifiable, Sendable {
    enum Kind: String, Codable, Sendable {
        case predict, explain, debug, contract

        var label: String {
            switch self {
            case .predict: "Predict"
            case .explain: "Explain"
            case .debug: "Find the bug"
            case .contract: "Contract"
            }
        }

        var symbol: String {
            switch self {
            case .predict: "text.magnifyingglass"
            case .explain: "text.bubble"
            case .debug: "ladybug"
            case .contract: "doc.text"
            }
        }
    }

    enum Difficulty: String, Codable, Sendable {
        case foundation, intermediate, advanced
    }

    struct Front: Codable, Equatable, Sendable {
        let prompt: String
        let code: String?
    }

    struct Back: Codable, Equatable, Sendable {
        let answer: String
        let why: String
        let fix: String?
        let diagram: KnowledgeDiagram?
    }

    let id: String
    let revision: Int
    let deckId: String
    let title: String
    let conceptId: String
    let courseId: String
    let unitId: String
    let primaryLessonId: String
    let relatedLessonIds: [String]
    let kind: Kind
    let difficulty: Difficulty
    let front: Front
    let back: Back
    let compare: [String]
    let references: [String]
    /// run, compile-error, panic, race or explain.
    let executionMode: String
    /// PASS_NATIVE, EXPECTED_COMPILE_FAILURE, EXPECTED_RUNTIME_PANIC,
    /// EXPECTED_RACE_REPORT or EXPLAIN_ONLY: what the native fixture showed.
    let verification: String
    let moduleGo: String
    /// run: Try in Playground is offered; native-only: the program needs the
    /// race detector or an OS facility the app does not have; none: explain.
    let app: String
    let nativeOnlyReason: String?
    let explainReason: String?
    let versionNote: String?
    /// The complete fixture program, for Try in Playground.
    let program: String?
    let expectedOutput: String?
    let acceptedOutputs: [String]?

    /// The number shown in the catalog, from the stable ID.
    var number: Int { Int(id.split(separator: ".").last ?? "") ?? 0 }

    var offersPlayground: Bool { app == "run" && program != nil }
}

/// A small, structured picture of program state.
///
/// Drawn natively, never as an image, and always with `summary` as its text
/// equivalent. Cards and Trace the Code share it, so a slice looks the same in
/// a card's answer and in the trace that steps through it.
struct KnowledgeDiagram: Codable, Equatable, Sendable {
    struct Cell: Codable, Equatable, Sendable {
        let value: String
        let was: String?
        let highlight: Bool?
        let label: String?
    }

    struct Span: Codable, Equatable, Sendable {
        let label: String
        let from: Int
        let to: Int
        let cap: Int?
    }

    struct Row: Codable, Equatable, Sendable {
        let label: String
        let values: [String]
        let highlight: Bool?
    }

    struct Item: Codable, Equatable, Sendable {
        let text: String
        let note: String?
        let level: Int?
        let highlight: Bool?
    }

    /// cells, table, stack, sequence or queue. An unknown kind from a newer
    /// package falls back to the summary text.
    let kind: String
    let caption: String?
    let summary: String
    let cells: [Cell]?
    let spans: [Span]?
    let columns: [String]?
    let rows: [Row]?
    let items: [Item]?
    let capacity: Int?
    let closed: Bool?
}

extension KnowledgeBundle {
    /// Problems that make a bundle unsafe to show. A package that fails this is
    /// rejected whole, like any other incomplete course document.
    func validationProblems(lessonIDs: Set<String>) -> [String] {
        var problems: [String] = []
        let ids = cards.map(\.id)
        if Set(ids).count != ids.count { problems.append("duplicate card IDs") }
        let deckIDs = Set(decks.map(\.id))
        for card in cards {
            if !deckIDs.contains(card.deckId) { problems.append("\(card.id): unknown deck") }
            if !lessonIDs.contains(card.primaryLessonId) { problems.append("\(card.id): unknown lesson \(card.primaryLessonId)") }
            if card.relatedLessonIds.contains(where: { !lessonIDs.contains($0) }) { problems.append("\(card.id): unknown related lesson") }
        }
        let cardIDs = Set(ids)
        let pairIDs = boards.flatMap(\.pairs).map(\.id)
        if Set(pairIDs).count != pairIDs.count { problems.append("duplicate pair IDs") }
        for pair in boards.flatMap(\.pairs) where !cardIDs.contains(pair.cardId) {
            problems.append("\(pair.id): unknown card")
        }
        for trace in traces {
            if !lessonIDs.contains(trace.primaryLessonId) { problems.append("\(trace.id): unknown lesson") }
            if trace.inputs.isEmpty { problems.append("\(trace.id): no inputs") }
        }
        return problems
    }
}
