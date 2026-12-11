import XCTest

/// Cards, boards and traces as a learner meets them, with the gestures the
/// card session promises: Again and Good by swipe from either side, Undo, and
/// the lesson and back to the same card.
final class KnowledgeCardsUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures", "-learning.lastArea.v1", "0"]
        app.launch()
    }

    private func reveal(_ element: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        let scroll = app.scrollViews.firstMatch
        for _ in 0..<8 where !element.isHittable {
            scroll.swipeUp(velocity: .slow)
        }
        XCTAssertTrue(element.waitForExistence(timeout: 5), "missing \(element)", file: file, line: line)
    }

    private func openAllCards() {
        let cards = app.buttons["learn.cards"]
        XCTAssertTrue(app.waitForElement(cards, scrollingUpTo: 12, timeout: 15), "learn.cards is reachable from Learn")
        cards.tap()
        let all = app.buttons["knowledge.filter.All Go cards"]
        XCTAssertTrue(all.waitForExistence(timeout: 10))
        snapshot("catalog")
        all.tap()
        let start = app.buttons["knowledge.filter.start"]
        XCTAssertTrue(start.waitForExistence(timeout: 5))
        start.tap()
    }

    private func snapshot(_ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    /// Ratings and Undo are saved before the screen moves on, so the
    /// position label changes a moment after the tap: wait for it. The total
    /// follows the installed corpus, so only "Card N of" is compared.
    private func expectPosition(_ text: String, file: StaticString = #filePath, line: UInt = #line) {
        let label = app.staticTexts["knowledge.session.position"]
        let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label BEGINSWITH %@", text + " "), object: label)
        if XCTWaiter().wait(for: [changed], timeout: 5) != .completed {
            XCTFail("position is \(label.exists ? label.label : "missing"), expected \(text)", file: file, line: line)
        }
    }

    private var position: String {
        let label = app.staticTexts["knowledge.session.position"]
        XCTAssertTrue(label.waitForExistence(timeout: 5))
        return label.label
    }

    func testTheCardSessionFlipsRatesUndoesAndReturnsFromTheLesson() {
        openAllCards()
        expectPosition("Card 1 of")
        let card = app.descendants(matching: .any)["knowledge.card"]
        XCTAssertTrue(card.waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["knowledge.card.answer"].exists, "the answer stays hidden until the flip")
        snapshot("card-front")

        // A swipe on the question side rates the card: Good, without a flip.
        card.swipeRight()
        expectPosition("Card 2 of")
        XCTAssertFalse(app.staticTexts["knowledge.card.answer"].exists, "the next card starts on its question")

        app.buttons["knowledge.flip"].tap()
        XCTAssertTrue(app.staticTexts["knowledge.card.answer"].waitForExistence(timeout: 3))
        snapshot("card-back")

        // Again: the card goes back into the queue, nothing counts as reviewed.
        card.swipeLeft()
        expectPosition("Card 2 of")
        XCTAssertFalse(app.staticTexts["knowledge.card.answer"].waitForExistence(timeout: 1), "the next card starts on its question")

        app.buttons["knowledge.flip"].tap()
        // A swipe that starts on the link inside the card rates the card; it
        // must not also open the link.
        let more = app.buttons["knowledge.card.more"]
        let start = more.waitForExistence(timeout: 2) ? more.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            : card.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5))
        start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 260, dy: 0)))
        expectPosition("Card 3 of")
        XCTAssertFalse(app.buttons["Done"].waitForExistence(timeout: 1), "the swipe must not open the card's details")

        app.buttons["knowledge.undo"].tap()
        expectPosition("Card 2 of")
        XCTAssertTrue(app.staticTexts["knowledge.card.answer"].waitForExistence(timeout: 3), "undo returns to the answer side")

        // Read lesson, then back to the same card, side and position.
        app.buttons["knowledge.lesson"].tap()
        XCTAssertFalse(app.staticTexts["knowledge.session.position"].waitForExistence(timeout: 2))
        app.navigationBars.buttons.element(boundBy: 0).tap()
        expectPosition("Card 2 of")
        XCTAssertTrue(app.staticTexts["knowledge.card.answer"].waitForExistence(timeout: 3))

        // The visible buttons do everything the gestures do.
        app.buttons["knowledge.good"].tap()
        expectPosition("Card 3 of")
    }

    func testAnUnfinishedSessionResumesAfterRelaunch() {
        openAllCards()
        app.buttons["knowledge.flip"].tap()
        app.buttons["knowledge.good"].tap()
        expectPosition("Card 2 of")
        app.terminate()
        app.launch()
        let cards = app.buttons["learn.cards"]
        XCTAssertTrue(app.waitForElement(cards, scrollingUpTo: 12, timeout: 15), "learn.cards is reachable from Learn")
        cards.tap()
        let resume = app.buttons["knowledge.resume"]
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        resume.tap()
        expectPosition("Card 2 of")
    }

    func testABoardLocksCorrectPairsAndReportsFirstTryApartFromCompletion() {
        let entry = app.buttons["learn.connectRules"]
        XCTAssertTrue(app.waitForElement(entry, scrollingUpTo: 12, timeout: 15), "learn.connectRules is reachable from Learn")
        entry.tap()
        app.segmentedControls["rules.mode"].buttons["Explore all"].tap()
        let board = app.buttons["rules.board.M01"]
        XCTAssertTrue(board.waitForExistence(timeout: 5))
        board.tap()

        let prompts = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'rules.tile.' AND identifier ENDSWITH '#prompt'"))
        XCTAssertTrue(prompts.firstMatch.waitForExistence(timeout: 5))
        let pairIDs = prompts.allElementsBoundByIndex.map {
            $0.identifier.replacingOccurrences(of: "rules.tile.", with: "").replacingOccurrences(of: "#prompt", with: "")
        }
        XCTAssertEqual(pairIDs.count, 5)

        // One deliberate wrong connection, then every pair correctly.
        app.buttons["rules.tile.\(pairIDs[0])#prompt"].tap()
        app.buttons["rules.tile.\(pairIDs[1])#answer"].tap()
        XCTAssertEqual(app.buttons["rules.tile.\(pairIDs[0])#prompt"].value as? String, "not a pair")
        for id in pairIDs {
            app.buttons["rules.tile.\(id)#prompt"].tap()
            app.buttons["rules.tile.\(id)#answer"].tap()
        }
        snapshot("board-complete")
        let summary = app.staticTexts["rules.summary"]
        reveal(summary)
        XCTAssertTrue(summary.label.hasPrefix("3 of 5 first try"), summary.label)
    }

    func testATraceHoldsTheNextStepUntilItsCheckpointIsAnswered() {
        let entry = app.buttons["learn.traceCode"]
        XCTAssertTrue(app.waitForElement(entry, scrollingUpTo: 12, timeout: 15), "learn.traceCode is reachable from Learn")
        entry.tap()
        app.segmentedControls["trace.mode"].buttons["Explore all"].tap()
        let scenario = app.buttons["trace.scenario.T01"]
        XCTAssertTrue(scenario.waitForExistence(timeout: 5))
        scenario.tap()
        XCTAssertTrue(app.staticTexts["trace.step"].waitForExistence(timeout: 5))
        let next = app.buttons["trace.next"]
        var guardSteps = 0
        while next.isEnabled, guardSteps < 20 {
            next.tap()
            guardSteps += 1
        }
        snapshot("trace-checkpoint")
        XCTAssertTrue(app.descendants(matching: .any)["trace.checkpoint"].exists, "a checkpoint stops the trace before it is answered")
    }
}
