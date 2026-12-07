import XCTest
@testable import GopherForge

/// Persistence, sessions, package compatibility and the shipped content.
final class KnowledgeStoreAndPackageTests: XCTestCase {
    private var root: URL!

    override func setUpWithError() throws {
        root = FileManager.default.temporaryDirectory.appending(path: "knowledge-\(UUID().uuidString)", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        try? FileManager.default.removeItem(at: root)
    }

    private func event(_ card: String = "go.semantics.001", _ rating: KnowledgeReviewEvent.Rating = .good, id: UUID = UUID()) -> KnowledgeReviewEvent {
        KnowledgeReviewEvent(id: id, cardID: card, cardRevision: 1, rating: rating, at: Date(), scheduled: true)
    }

    func testEventsCheckpointsAndOptInsSurviveARelaunchAndADuplicateIsIgnored() async throws {
        let url = root.appending(path: "knowledge-review.json")
        let store = KnowledgeReviewStore(storageURL: url)
        let id = UUID()
        let checkpoint = KnowledgeSessionCheckpoint(id: UUID(), mode: .review, scope: "Review", startedAt: Date(), queue: ["a", "b"])
        try await store.record(event(id: id), checkpoint: checkpoint)
        try await store.record(event(id: id), checkpoint: checkpoint)
        try await store.setOptIn("go.semantics.050", true)
        try await store.setBookmark("go.semantics.013", true)

        let reopened = try await KnowledgeReviewStore(storageURL: url).state()
        XCTAssertEqual(reopened.events.map(\.id), [id])
        XCTAssertEqual(reopened.checkpoint?.queue, ["a", "b"])
        XCTAssertEqual(Set(reopened.optIns.keys), ["go.semantics.050"])
        XCTAssertEqual(reopened.bookmarks, ["go.semantics.013"])

        try await store.undo(eventID: id, checkpoint: nil)
        let undone = try await KnowledgeReviewStore(storageURL: url).state()
        XCTAssertTrue(undone.events.isEmpty)
        XCTAssertNil(undone.checkpoint)
    }

    @MainActor
    func testASessionIgnoresRatingsBeforeTheFlipRequeuesAgainAndUndoesExactly() async throws {
        let store = KnowledgeReviewStore(storageURL: root.appending(path: "k.json"))
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "knowledge-\(UUID().uuidString)"))
        let progress = KnowledgeProgress(store: store, defaults: defaults)
        let cards = (1...5).map { number in Self.card(number) }
        let session = KnowledgeSession.start(mode: .review, scope: "Review", queue: cards.map(\.id), cards: cards, progress: progress)

        let refused = await session.rate(.good)
        XCTAssertFalse(refused, "a swipe on the question side records nothing")
        XCTAssertTrue(progress.stored.events.isEmpty)

        session.flip()
        let forgot = await session.rate(.again)
        XCTAssertTrue(forgot)
        XCTAssertEqual(session.checkpoint.queue, ["go.semantics.002", "go.semantics.003", "go.semantics.004",
                                                 "go.semantics.001", "go.semantics.005"],
                       "Again returns after three other cards")
        XCTAssertFalse(session.isFlipped)
        XCTAssertEqual(progress.stored.events.count, 1)
        XCTAssertEqual(progress.stored.checkpoint?.queue.first, "go.semantics.002", "the position is saved with the rating")

        session.flip()
        _ = await session.rate(.good)
        XCTAssertEqual(progress.states["go.semantics.002"]?.intervalDays, 1)
        await session.undo()
        XCTAssertNil(progress.states["go.semantics.002"], "undo removes the rating and its due date")
        XCTAssertEqual(session.current?.id, "go.semantics.002")
        XCTAssertTrue(session.isFlipped, "undo returns to the answer side the rating was given on")

        let resumed = KnowledgeSession(checkpoint: try XCTUnwrap(progress.stored.checkpoint), cards: cards, progress: progress)
        XCTAssertEqual(resumed.current?.id, "go.semantics.002")
    }

    @MainActor
    func testPracticeAndExploreNeverMoveADueDate() async throws {
        let progress = KnowledgeProgress(store: KnowledgeReviewStore(storageURL: root.appending(path: "k.json")),
                                         defaults: try XCTUnwrap(UserDefaults(suiteName: "knowledge-\(UUID().uuidString)")))
        let cards = [Self.card(1)]
        let session = KnowledgeSession.start(mode: .explore, scope: "All", queue: [cards[0].id], cards: cards, progress: progress)
        session.flip()
        _ = await session.rate(.good)
        XCTAssertEqual(progress.stored.events.first?.scheduled, false)
        XCTAssertTrue(progress.states[cards[0].id]?.isNew ?? true)
        XCTAssertTrue(session.isFinished)
    }

    // MARK: - Packages

    private static var repository: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent().deletingLastPathComponent()
    }

    func testAPackagePublishedBeforeCardsStillDecodesAndValidates() throws {
        let file = Self.repository.appending(path: "website/public/downloads/courses/go-2026-12-06.1.gfcourse.json")
        let data = try Data(contentsOf: file)
        let package = try JSONDecoder().decode(CoursePackage.self, from: data)
        XCTAssertNil(package.knowledge)
        XCTAssertEqual(package.revision, "2026-12-06.1")
        // Re-encoding an old document must not invent a knowledge field.
        let encoded = try JSONEncoder().encode(package)
        XCTAssertFalse(String(decoding: encoded, as: UTF8.self).contains("\"knowledge\""))
    }

    func testTheShippedGoPackageCarriesAValidKnowledgeBundle() throws {
        let descriptor = try XCTUnwrap(CourseLibrary.shared.catalog.first { $0.id == "go" })
        let url = try XCTUnwrap(Bundle.main.url(forResource: descriptor.fileName, withExtension: nil, subdirectory: "CourseFixtures"))
        let package = try CourseLibrary.validate(try Data(contentsOf: url), against: descriptor)
        let bundle = try XCTUnwrap(package.knowledge)
        let lessons = Set(package.units.flatMap(\.lessons).map(\.id))
        XCTAssertEqual(bundle.validationProblems(lessonIDs: lessons), [])
        XCTAssertEqual(bundle.decks.count, 10)
        XCTAssertEqual(bundle.cards.count, 100)
        XCTAssertEqual(bundle.cards.map(\.id), (1...100).map { String(format: "go.semantics.%03d", $0) })
        for deck in bundle.decks {
            XCTAssertEqual(bundle.cards(inDeck: deck.id).count, 10, deck.id)
        }
        XCTAssertEqual(bundle.boards.count, 12)
        XCTAssertEqual(bundle.boards.flatMap(\.pairs).count, 60)
        XCTAssertEqual(bundle.traces.count, 10)
        for card in bundle.cards {
            XCTAssertFalse(card.references.isEmpty, card.id)
            XCTAssertNotEqual(card.verification, "FAIL", card.id)
            if card.offersPlayground { XCTAssertNotNil(card.program, card.id) }
        }
        for trace in bundle.traces {
            XCTAssertGreaterThanOrEqual(trace.inputs.count, 2, trace.id)
            for input in trace.inputs {
                XCTAssertTrue((2...4).contains(input.checkpoints.count), "\(trace.id)/\(input.id)")
                XCTAssertTrue(input.steps.allSatisfy { (1...trace.code(for: input).count).contains($0.line) })
            }
        }
        // Other courses are unchanged: no knowledge in their documents.
        for other in CourseLibrary.shared.catalog where other.id != "go" {
            let otherURL = try XCTUnwrap(Bundle.main.url(forResource: other.fileName, withExtension: nil, subdirectory: "CourseFixtures"))
            XCTAssertNil(try CourseLibrary.validate(try Data(contentsOf: otherURL), against: other).knowledge, other.id)
        }
    }

    @MainActor
    func testEveryBoardHasOneSolutionUnderAnyShuffle() throws {
        let bundle = try XCTUnwrap(KnowledgeCatalog.go)
        for board in bundle.boards {
            let drill = board.drill(in: bundle)
            XCTAssertEqual(Set(drill.pairs.map(\.answer)).count, drill.pairs.count, board.id)
            XCTAssertEqual(Set(drill.pairs.map(\.prompt)).count, drill.pairs.count, board.id)
            for seed in 0..<5 {
                var generator = SeededGenerator(seed: UInt64(seed))
                let session = MatchingDrillSession(drill: drill) { $0.shuffled(using: &generator) }
                for prompt in session.prompts {
                    let answer = try XCTUnwrap(session.answers.first { $0.pairID == prompt.pairID })
                    session.select(prompt)
                    session.select(answer)
                }
                XCTAssertTrue(session.isComplete, board.id)
                XCTAssertEqual(session.firstTryPairs.count, drill.pairs.count)
            }
        }
    }

    func testABoardInReviewOffersOnlyLearnedPairsAndNeedsThree() throws {
        let bundle = try XCTUnwrap(KnowledgeCatalog.go)
        XCTAssertTrue(RuleBoardCatalog.playable(bundle, eligibleCards: [], explore: false).isEmpty)
        XCTAssertEqual(RuleBoardCatalog.playable(bundle, eligibleCards: [], explore: true).count, 12)
        let board = bundle.boards[0]
        let two = Set(board.pairs.prefix(2).map(\.cardId))
        XCTAssertFalse(RuleBoardCatalog.playable(bundle, eligibleCards: two, explore: false).contains { $0.board.id == board.id })
        let three = Set(board.pairs.prefix(3).map(\.cardId))
        let playable = try XCTUnwrap(RuleBoardCatalog.playable(bundle, eligibleCards: three, explore: false).first { $0.board.id == board.id })
        XCTAssertEqual(playable.pairIDs, Set(board.pairs.prefix(3).map(\.id)))
    }

    func testEveryKnowledgeConceptCanBeClearedInFixMistakes() throws {
        let bundle = try XCTUnwrap(KnowledgeCatalog.go)
        let answerable = Set(MistakeReviewCatalog.all.map(\.question.conceptTag))
        for board in bundle.boards {
            for pair in board.pairs {
                let concept = try XCTUnwrap(bundle.card(id: pair.cardId)?.conceptId)
                XCTAssertTrue(answerable.contains(concept), "\(pair.id): \(concept) has no Fix mistakes question")
            }
        }
    }

    static func card(_ number: Int) -> KnowledgeCard {
        KnowledgeCard(
            id: String(format: "go.semantics.%03d", number), revision: 1, deckId: "d", title: "Card \(number)",
            conceptId: "concept.\(number)", courseId: "go", unitId: "core", primaryLessonId: "core.zero-values",
            relatedLessonIds: [], kind: .predict, difficulty: .foundation,
            front: .init(prompt: "?", code: nil), back: .init(answer: "!", why: "because", fix: nil, diagram: nil),
            compare: [], references: [], executionMode: "explain", verification: "EXPLAIN_ONLY", moduleGo: "1.27",
            app: "none", nativeOnlyReason: nil, explainReason: "x", versionNote: nil, program: nil,
            expectedOutput: nil, acceptedOutputs: nil
        )
    }
}

struct SeededGenerator: RandomNumberGenerator {
    private var state: UInt64
    init(seed: UInt64) { state = seed &+ 0x9E37_79B9_7F4A_7C15 }
    mutating func next() -> UInt64 {
        state &+= 0x9E37_79B9_7F4A_7C15
        var z = state
        z = (z ^ (z >> 30)) &* 0xBF58_476D_1CE4_E5B9
        z = (z ^ (z >> 27)) &* 0x94D0_49BB_1331_11EB
        return z ^ (z >> 31)
    }
}
