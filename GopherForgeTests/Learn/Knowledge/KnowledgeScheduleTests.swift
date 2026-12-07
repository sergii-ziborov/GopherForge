import XCTest
@testable import GopherForge

/// The card schedule, queue and judging rules, with an injected clock and
/// calendar so every date in here is exact.
final class KnowledgeScheduleTests: XCTestCase {
    private func calendar(_ zone: String = "Europe/Kyiv") -> Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: zone)!
        return calendar
    }

    private func date(_ text: String, _ zone: String = "Europe/Kyiv") -> Date {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.timeZone = TimeZone(identifier: zone)
        formatter.dateFormat = "yyyy-MM-dd HH:mm"
        return formatter.date(from: text)!
    }

    private func event(_ card: String, _ rating: KnowledgeReviewEvent.Rating, _ at: Date, scheduled: Bool = true, id: UUID = UUID()) -> KnowledgeReviewEvent {
        KnowledgeReviewEvent(id: id, cardID: card, cardRevision: 1, rating: rating, at: at, scheduled: scheduled)
    }

    func testGoodClimbsTheLadderFromTheStartOfTheLocalDayAndStopsAtSixty() {
        let cal = calendar()
        var events: [KnowledgeReviewEvent] = []
        var at = date("2026-12-07 21:40")
        var dueDays: [Int] = []
        for _ in 0..<8 {
            events.append(event("c", .good, at))
            let state = KnowledgeScheduler.states(from: events, calendar: cal)["c"]!
            let due = state.dueAt!
            XCTAssertEqual(cal.component(.hour, from: due), 0, "due dates fall at local midnight")
            dueDays.append(cal.dateComponents([.day], from: cal.startOfDay(for: at), to: due).day!)
            at = due.addingTimeInterval(9 * 3600)
        }
        XCTAssertEqual(dueDays, [1, 3, 7, 14, 30, 60, 60, 60])
    }

    func testAgainIsDueNowAndShortensTheNextInterval() {
        let cal = calendar()
        let start = date("2026-12-01 09:00")
        var events = (0..<5).map { event("c", .good, start.addingTimeInterval(Double($0) * 86_400 * 40)) }
        XCTAssertEqual(KnowledgeScheduler.states(from: events, calendar: cal)["c"]?.intervalDays, 30)
        let forgotAt = start.addingTimeInterval(86_400 * 300)
        events.append(event("c", .again, forgotAt))
        let afterAgain = KnowledgeScheduler.states(from: events, calendar: cal)["c"]!
        XCTAssertEqual(afterAgain.dueAt, forgotAt)
        XCTAssertTrue(afterAgain.isDue(at: forgotAt))
        XCTAssertEqual(afterAgain.lapses, 1)
        events.append(event("c", .good, forgotAt.addingTimeInterval(60)))
        XCTAssertEqual(KnowledgeScheduler.states(from: events, calendar: cal)["c"]?.intervalDays, 14,
                       "forgetting a 30-day card earns 14 days next, not 60")
    }

    func testDaylightSavingDoesNotMoveADueDateOffMidnight() {
        let cal = calendar("America/New_York")
        // The night of 7–8 March 2027 has 23 hours in New York.
        let review = date("2027-03-07 10:00", "America/New_York")
        let state = KnowledgeScheduler.states(from: [event("c", .good, review)], calendar: cal)["c"]!
        XCTAssertEqual(cal.component(.day, from: state.dueAt!), 8)
        XCTAssertEqual(cal.component(.hour, from: state.dueAt!), 0)
    }

    func testARedeliveredEventCountsOnceAndUndoRestoresTheSchedule() {
        let cal = calendar()
        let id = UUID()
        let first = event("c", .good, date("2026-12-07 10:00"))
        let second = event("c", .good, date("2026-12-08 10:00"), id: id)
        let once = KnowledgeScheduler.states(from: [first, second], calendar: cal)
        let twice = KnowledgeScheduler.states(from: [first, second, second], calendar: cal)
        XCTAssertEqual(once, twice)
        let undone = KnowledgeScheduler.states(from: [first], calendar: cal)
        XCTAssertEqual(undone["c"]?.intervalDays, 1)
    }

    func testPracticeIsHistoryWithoutMovingTheDueDate() {
        let cal = calendar()
        let scheduled = event("c", .good, date("2026-12-07 10:00"))
        let practice = event("c", .again, date("2026-12-07 11:00"), scheduled: false)
        let state = KnowledgeScheduler.states(from: [scheduled, practice], calendar: cal)["c"]!
        XCTAssertEqual(state.intervalDays, 1)
        XCTAssertEqual(state.lastRating, .again)
        XCTAssertFalse(state.isDue(at: date("2026-12-07 12:00")))
        XCTAssertTrue(KnowledgeScheduler.states(from: [practice], calendar: cal)["c"]!.isNew)
    }

    // MARK: - Queue

    private func card(_ number: Int, concept: String? = nil, lesson: String? = nil) -> KnowledgeCard {
        KnowledgeCard(
            id: String(format: "go.semantics.%03d", number), revision: 1, deckId: "d", title: "Card \(number)",
            conceptId: concept ?? "concept.\(number)", courseId: "go", unitId: "core",
            primaryLessonId: lesson ?? "lesson.\(number)", relatedLessonIds: [], kind: .predict, difficulty: .foundation,
            front: .init(prompt: "?", code: nil), back: .init(answer: "!", why: "because", fix: nil, diagram: nil),
            compare: [], references: [], executionMode: "explain", verification: "EXPLAIN_ONLY", moduleGo: "1.27",
            app: "none", nativeOnlyReason: nil, explainReason: "x", versionNote: nil, program: nil,
            expectedOutput: nil, acceptedOutputs: nil
        )
    }

    func testOnlyACompletedLessonOrAnExplicitOptInMakesACardEligible() {
        let cards = [card(1, lesson: "a"), card(2, lesson: "b"), card(3, lesson: "c")]
        XCTAssertEqual(KnowledgeCatalog.eligible(cards, completed: [], optIns: []), [])
        XCTAssertEqual(KnowledgeCatalog.eligible(cards, completed: ["a"], optIns: ["go.semantics.003"]),
                       ["go.semantics.001", "go.semantics.003"])
    }

    func testReviewPutsDueCardsFirstThenLimitsNewCardsPerDay() {
        let cal = calendar()
        let now = date("2026-12-10 09:00")
        let cards = (1...12).map { card($0) }
        let eligible = Set(cards.map(\.id))
        // Card 5 was reviewed long ago and is due; card 9 is due and its concept has a pending mistake.
        let states = KnowledgeScheduler.states(from: [
            event("go.semantics.005", .good, date("2026-12-01 09:00")),
            event("go.semantics.009", .good, date("2026-12-08 09:00")),
            event("go.semantics.010", .good, date("2026-12-09 22:00")),
        ], calendar: cal)
        let queue = KnowledgeQueue.review(
            cards: cards, eligible: eligible, states: states, pendingConcepts: ["concept.9"],
            settings: .init(sessionSize: 10, newPerDay: 3), now: now, calendar: cal
        )
        // Card 10 was rated Good late last night: due at the start of today, not 24 hours later.
        XCTAssertEqual(queue, ["go.semantics.009", "go.semantics.005", "go.semantics.010",
                               "go.semantics.001", "go.semantics.002", "go.semantics.003"])
    }

    func testNewCardsAlreadyIntroducedTodayCountAgainstTheAllowance() {
        let cal = calendar()
        let now = date("2026-12-10 18:00")
        let cards = (1...8).map { card($0) }
        let states = KnowledgeScheduler.states(from: [
            event("go.semantics.001", .good, date("2026-12-10 08:00")),
            event("go.semantics.002", .again, date("2026-12-10 08:01")),
        ], calendar: cal)
        let queue = KnowledgeQueue.review(
            cards: cards, eligible: Set(cards.map(\.id)), states: states, pendingConcepts: [],
            settings: .init(sessionSize: 10, newPerDay: 5), now: now, calendar: cal
        )
        XCTAssertEqual(queue, ["go.semantics.002", "go.semantics.003", "go.semantics.004", "go.semantics.005"])
    }

    func testASessionDoesNotStackOneConceptBackToBack() {
        let cards = [card(1, concept: "x"), card(2, concept: "x"), card(3, concept: "y"), card(4, concept: "x")]
        let order = KnowledgeQueue.spread(cards)
        let concepts = order.compactMap { id in cards.first { $0.id == id }?.conceptId }
        XCTAssertEqual(concepts, ["x", "y", "x", "x"])
        XCTAssertEqual(Set(order).count, 4)
    }

    // MARK: - Judging traces

    private func orderCheckpoint() -> TraceScenario.Checkpoint {
        TraceScenario.Checkpoint(
            id: "c", afterStep: 0, prompt: "Order", kind: "order", options: nil, correct: nil,
            tokens: [.init(id: "w", text: "x = 42"), .init(id: "s", text: "send"), .init(id: "r", text: "receive"),
                     .init(id: "o", text: "other work")],
            constraints: [.init(before: "w", after: "s", reason: "write before send"),
                          .init(before: "s", after: "r", reason: "a receive completes after its send")],
            explanation: ""
        )
    }

    func testEveryValidLinearizationIsAcceptedAndAViolationSaysWhy() {
        let checkpoint = orderCheckpoint()
        for valid in [["w", "s", "r", "o"], ["o", "w", "s", "r"], ["w", "o", "s", "r"]] {
            XCTAssertEqual(TraceJudge.judge(order: valid, at: checkpoint), .correct, "\(valid)")
        }
        XCTAssertEqual(TraceJudge.judge(order: ["s", "w", "r", "o"], at: checkpoint), .wrong(reason: "write before send"))
        XCTAssertEqual(TraceJudge.judge(order: ["w", "s", "r"], at: checkpoint), .wrong(reason: "Place every event exactly once."))
    }

    func testAChoiceWithTwoCorrectAnswersAcceptsBoth() {
        let checkpoint = TraceScenario.Checkpoint(
            id: "c", afterStep: 0, prompt: "Which case runs?", kind: "choice",
            options: [.init(id: "a", text: "a", whyNot: nil), .init(id: "b", text: "b", whyNot: nil),
                      .init(id: "first", text: "Always the first", whyNot: "Order is not priority.")],
            correct: ["a", "b"], tokens: nil, constraints: nil, explanation: ""
        )
        XCTAssertEqual(TraceJudge.judge(choice: "a", at: checkpoint), .correct)
        XCTAssertEqual(TraceJudge.judge(choice: "b", at: checkpoint), .correct)
        XCTAssertEqual(TraceJudge.judge(choice: "first", at: checkpoint), .wrong(reason: "Order is not priority."))
    }
}
