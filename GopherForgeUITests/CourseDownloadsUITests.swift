import XCTest

@MainActor
final class CourseDownloadsUITests: XCTestCase {
    func testDownloadedDronesShortcutOpensCourseAndFirstUnit() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures"]
        app.launch()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 25))
        area.buttons["Course"].tap()
        XCTAssertTrue(app.buttons["unit.core"].exists, "The Go path is installed")

        let chip = app.buttons["learn.chip.drones"]
        XCTAssertTrue(chip.waitForExistence(timeout: 10))
        XCTAssertTrue(chip.isHittable)
        chip.tap()
        let course = app.navigationBars["Drones with Go"]
        XCTAssertTrue(course.waitForExistence(timeout: 10))
        let unit = app.buttons["unit.drones-foundations"]
        let visible = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in unit.isHittable }, object: nil)
        XCTAssertEqual(XCTWaiter.wait(for: [visible], timeout: 10), .completed, "Drones opens without scrolling the Go path by hand")
        unit.tap()
        XCTAssertTrue(app.buttons["lesson.drones.architecture"].waitForExistence(timeout: 10))
        app.navigationBars.buttons.firstMatch.tap()
        XCTAssertTrue(course.waitForExistence(timeout: 10))
        course.buttons.firstMatch.tap()
        XCTAssertTrue(area.waitForExistence(timeout: 10))
    }

    func testDownloadedCoursesAndActualDevOpsShell() {
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures"]
        app.launch()
        let downloads = app.buttons["learn.downloads"]
        XCTAssertTrue(downloads.waitForExistence(timeout: 25))
        downloads.tap()
        XCTAssertTrue(app.staticTexts["Go: language and services"].waitForExistence(timeout: 10))
        let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "course-downloads"; shot.lifetime = .keepAlways; add(shot)
        app.navigationBars.buttons.element(boundBy: 0).tap()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 10))
        area.buttons["DevOps"].tap()
        let lab = app.buttons["devops.lab.logs-pipeline"]
        XCTAssertTrue(lab.waitForExistence(timeout: 10))
        lab.tap()
        let run = app.buttons["devops.run"]
        if !run.isHittable { app.swipeUp() }
        XCTAssertTrue(run.waitForExistence(timeout: 10))
        run.tap()
        let checks = app.staticTexts["devops.checks"]
        XCTAssertTrue(checks.waitForExistence(timeout: 60))
        let predicate = NSPredicate(format: "label CONTAINS %@", "1 of 1")
        expectation(for: predicate, evaluatedWith: checks)
        waitForExpectations(timeout: 60)
        app.swipeUp()
        let labShot = XCTAttachment(screenshot: app.screenshot()); labShot.name = "devops-pipeline-result"; labShot.lifetime = .keepAlways; add(labShot)
    }
    func testExplicitPublicCourseDownloadAndRemoval() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeEmptyCourses"]
        app.launch()
        XCTAssertTrue(app.buttons["learn.downloads"].waitForExistence(timeout: 25))
        app.buttons["learn.downloads"].tap()
        let manage = app.buttons["courses.manage.devops"]
        let download = app.buttons["courses.download.devops"]
        for _ in 0..<4 where !manage.isHittable && !download.isHittable { app.swipeUp() }
        if manage.exists {
            manage.tap()
            app.buttons["Remove download"].tap()
            app.buttons["Remove DevOps and reliability"].tap()
        }
        XCTAssertTrue(download.waitForExistence(timeout: 10))
        XCTAssertFalse(manage.exists, "Opening the page must not install a course")
        let listed = XCTAttachment(screenshot: app.screenshot())
        listed.name = "course-not-downloaded"; listed.lifetime = .keepAlways; add(listed)
        // A course that is not downloaded is still shown where it lives, with
        // its own Download button.
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.segmentedControls["learn.area"].buttons["DevOps"].tap()
        XCTAssertTrue(download.waitForExistence(timeout: 10))
        download.tap()
        XCTAssertTrue(app.buttons["devops.playground"].waitForExistence(timeout: 90), app.debugDescription)
        app.buttons["learn.downloads"].tap()
        XCTAssertTrue(manage.waitForExistence(timeout: 10))
        let downloaded = XCTAttachment(screenshot: app.screenshot())
        downloaded.name = "public-course-downloaded"; downloaded.lifetime = .keepAlways; add(downloaded)
        app.terminate(); app.launch()
        XCTAssertTrue(app.buttons["learn.downloads"].waitForExistence(timeout: 25))
        app.segmentedControls["learn.area"].buttons["DevOps"].tap()
        XCTAssertTrue(app.buttons["devops.playground"].waitForExistence(timeout: 10))
        app.buttons["devops.playground"].tap()
        let input = app.textFields["devops.terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        input.tap()
        input.typeText("pwd\n")
        XCTAssertTrue(output(in: app, startingWith: "/lab").waitForExistence(timeout: 60), app.debugDescription)
        let terminal = XCTAttachment(screenshot: app.screenshot())
        terminal.name = "terminal-playground-public-course"; terminal.lifetime = .keepAlways; add(terminal)
    }

    /// Reported from TestFlight 1.3.4 (57): after downloading dedicated
    /// courses on Learn, their cards said "Offline" but the course never
    /// became a path, so it could not be opened. Each course is downloaded
    /// from Learn in turn and must open at its first unit right away.
    func testDedicatedCoursesOpenRightAfterDownloadingOnLearn() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeEmptyCourses"]
        app.launch()
        let courses = [("blockchain", "blockchain-foundations", "blockchain.hash-chains"),
                       ("security", "security", "security.identity-authorization"),
                       ("gamedev", "gamedev-loop", "gamedev.fixed-timestep")]
        let titles = ["blockchain": "Blockchain infrastructure in Go", "security": "Secure Go services",
                      "gamedev": "Game development in Go"]
        XCTAssertTrue(app.buttons["learn.downloads"].waitForExistence(timeout: 25))
        app.buttons["learn.downloads"].tap()
        for (id, _, _) in courses {
            let manage = app.buttons["courses.manage.\(id)"]
            let download = app.buttons["courses.download.\(id)"]
            for _ in 0..<6 where !manage.isHittable && !download.isHittable { app.swipeUp() }
            if manage.exists {
                manage.tap()
                app.buttons["courses.remove.\(id)"].tap()
                app.buttons["Remove \(titles[id]!)"].tap()
            }
            XCTAssertTrue(download.waitForExistence(timeout: 10), id)
        }
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.segmentedControls["learn.area"].buttons["Course"].tap()
        for (id, unitID, lessonID) in courses {
            let download = app.buttons["courses.download.\(id)"]
            XCTAssertTrue(app.waitForElement(download, scrollingUpTo: 40, timeout: 2), id)
            download.tap()
            let unit = app.buttons["unit.\(unitID)"]
            XCTAssertTrue(unit.waitForExistence(timeout: 90), "\(id) did not become a path: \(app.debugDescription)")
            XCTAssertFalse(download.exists, "\(id) still offers Download after installing")
            XCTAssertTrue(app.waitForElement(unit, scrollingUpTo: 10, timeout: 1), id)
            let opened = XCTAttachment(screenshot: app.screenshot())
            opened.name = "dedicated-\(id)-path"; opened.lifetime = .keepAlways; add(opened)
            unit.tap()
            let lesson = app.buttons["lesson.\(lessonID)"]
            XCTAssertTrue(app.waitForElement(lesson, scrollingUpTo: 5, timeout: 5), lessonID)
            lesson.tap()
            XCTAssertTrue(app.navigationBars.firstMatch.waitForExistence(timeout: 10))
            app.navigationBars.buttons.firstMatch.tap()
            app.navigationBars.buttons.firstMatch.tap()
            XCTAssertTrue(app.segmentedControls["learn.area"].waitForExistence(timeout: 10))
        }
    }

    /// The playground is a terminal: one prompt, state that carries between
    /// lines, Tab completion, continuation lines and an editor.
    func testTerminalPlaygroundIsAnInteractiveShell() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures"]
        app.launch()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 25))
        area.buttons["DevOps"].tap()
        let playground = app.buttons["devops.playground"]
        XCTAssertTrue(playground.waitForExistence(timeout: 10))
        playground.tap()
        app.buttons["devops.menu"].tap()
        app.buttons["Reset playground…"].tap()
        app.buttons["Reset playground files"].tap()

        let input = app.textFields["devops.terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["devops.suggestion.help"].exists, "a fresh terminal suggests commands to try")
        input.tap()
        input.typeText("cd scr")
        app.buttons["devops.key.tab"].tap()
        XCTAssertEqual(input.value as? String, "cd scripts/")
        input.typeText("\n")
        input.typeText("for i in 1 2; do\n")
        input.typeText("echo item-$i\n")
        input.typeText("done\n")
        XCTAssertTrue(output(in: app, startingWith: "item-1").waitForExistence(timeout: 60), app.debugDescription)

        input.typeText("nano notes.txt\n")
        let editor = app.textViews["devops.editor.text"]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        editor.typeText("deploy ok")
        app.buttons["devops.editor.save"].tap()
        XCTAssertTrue(output(in: app, startingWith: "Saved ~/scripts/notes.txt").waitForExistence(timeout: 10))
        input.tap()
        input.typeText("grep -c ok notes.txt && kubectl get pods\n")
        XCTAssertTrue(output(in: app, startingWith: "The connection to the server").waitForExistence(timeout: 60))
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = "terminal-playground-session"; shot.lifetime = .keepAlways; add(shot)
    }

    /// Reported from TestFlight: the new courses and the cluster terminal
    /// could not be found. On a fresh install the new courses are marked at
    /// the top of Learn, and the terminal runs kubectl before any download.
    func testNewCoursesAndClusterTerminalAreFoundWithoutDownloads() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeEmptyCourses"]
        app.launch()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 25))
        area.buttons["Course"].tap()
        let chip = app.buttons["learn.chip.kubernetes"]
        XCTAssertTrue(chip.waitForExistence(timeout: 10), "the new course is listed at the top of Learn")
        XCTAssertTrue(chip.isHittable)
        XCTAssertTrue(app.buttons["learn.chip.drones"].exists)
        let chips = XCTAttachment(screenshot: app.screenshot()); chips.name = "learn-new-course-chips"; chips.lifetime = .keepAlways; add(chips)
        chip.tap()
        let openedCourse = app.navigationBars["Kubernetes in practice"]
        XCTAssertTrue(openedCourse.waitForExistence(timeout: 10))
        let download = app.buttons["courses.download.kubernetes"]
        XCTAssertTrue(download.waitForExistence(timeout: 10))
        XCTAssertTrue(download.isHittable, "the selected course offers its download")
        let course = XCTAttachment(screenshot: app.screenshot()); course.name = "learn-kubernetes-course"; course.lifetime = .keepAlways; add(course)

        openedCourse.buttons.firstMatch.tap()
        XCTAssertTrue(area.waitForExistence(timeout: 10))
        area.buttons["DevOps"].tap()
        XCTAssertTrue(app.buttons["devops.kubernetes"].waitForExistence(timeout: 10))
        let devops = XCTAttachment(screenshot: app.screenshot()); devops.name = "devops-without-downloads"; devops.lifetime = .keepAlways; add(devops)
        app.buttons["devops.playground"].tap()
        let input = app.textFields["devops.terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        input.tap()
        input.typeText("kind create cluster\n")
        XCTAssertTrue(output(in: app, startingWith: "Creating cluster").waitForExistence(timeout: 60), app.debugDescription)
        input.typeText("kubectl get nodes\n")
        XCTAssertTrue(output(in: app, startingWith: "NAME").waitForExistence(timeout: 60), app.debugDescription)
        let terminal = XCTAttachment(screenshot: app.screenshot()); terminal.name = "terminal-kubectl"; terminal.lifetime = .keepAlways; add(terminal)
    }

    /// Reported from TestFlight 1.3.10 (72): with the course labs installed,
    /// no command answered. Every render of the DevOps list built a session
    /// per lab, and each queued its cluster setup ahead of the learner. A
    /// cluster lab also showed no task at all because it has no checks.
    func testClusterLabAnswersQuicklyAndShowsItsTask() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures"]
        app.launch()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 25))
        area.buttons["DevOps"].tap()
        let cluster = app.buttons["devops.kubernetes"]
        XCTAssertTrue(cluster.waitForExistence(timeout: 10))
        cluster.tap()
        let input = app.textFields["devops.terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["devops.guide"].waitForExistence(timeout: 5), "a lab without checks still shows its task")
        input.tap()
        input.typeText("kubectl get nodes\n")
        XCTAssertTrue(output(in: app, startingWith: "NAME").waitForExistence(timeout: 20), app.debugDescription)
        input.typeText("kbctl\n")
        XCTAssertTrue(output(in: app, startingWith: "kbctl: command not found").waitForExistence(timeout: 10))
        let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "cluster-lab"; shot.lifetime = .keepAlways; add(shot)
        app.buttons["devops.guide"].tap()
        let guide = XCTAttachment(screenshot: app.screenshot()); guide.name = "cluster-lab-guide"; guide.lifetime = .keepAlways; add(guide)
    }

    /// A lab that ships in the app, without any download: it sits in its
    /// track, offers hints and a solution, notices when every check passes,
    /// and leads on to the next lab.
    func testABundledLabGivesHintsCompletesAndLeadsOn() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "learn", "-GopherForgeCourseFixtures", "-devops.labs.completed.v1", "()"]
        app.launch()
        let area = app.segmentedControls["learn.area"]
        XCTAssertTrue(area.waitForExistence(timeout: 25))
        area.buttons["DevOps"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["devops.progress"].waitForExistence(timeout: 10))
        let lab = app.buttons["devops.lab.linux-count-errors"]
        for _ in 0..<10 where !lab.isHittable { app.swipeUp(velocity: .slow) }
        XCTAssertTrue(lab.waitForExistence(timeout: 5))
        let list = XCTAttachment(screenshot: app.screenshot()); list.name = "devops-tracks"; list.lifetime = .keepAlways; add(list)
        lab.tap()

        let input = app.textFields["devops.terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        app.buttons["devops.guide"].tap()
        let hint = app.buttons["devops.hint"]
        sleep(1)
        for _ in 0..<6 where !hint.exists || !hint.isHittable { app.swipeUp(velocity: .slow) }
        XCTAssertTrue(hint.waitForExistence(timeout: 5), app.debugDescription)
        hint.tap()
        let reveal = app.buttons["devops.showSolution"]
        for _ in 0..<4 where !reveal.isHittable { app.swipeUp(velocity: .slow) }
        reveal.tap()
        XCTAssertTrue(app.staticTexts["devops.solution"].waitForExistence(timeout: 5))
        let guide = XCTAttachment(screenshot: app.screenshot()); guide.name = "devops-lab-guide"; guide.lifetime = .keepAlways; add(guide)
        app.buttons["Done"].tap()

        input.tap()
        input.typeText("awk '$9 >= 500' access.log | wc -l > errors.txt\n")
        let complete = app.descendants(matching: .any)["devops.complete"]
        XCTAssertTrue(complete.waitForExistence(timeout: 20), app.debugDescription)
        let done = XCTAttachment(screenshot: app.screenshot()); done.name = "devops-lab-complete"; done.lifetime = .keepAlways; add(done)
        let next = app.buttons["devops.nextLab"]
        XCTAssertTrue(next.exists)
        next.tap()
        XCTAssertTrue(app.navigationBars["Find the noisiest client"].waitForExistence(timeout: 10), app.debugDescription)
    }

    private func output(in app: XCUIApplication, startingWith text: String) -> XCUIElement {
        app.staticTexts.matching(NSPredicate(format: "identifier == %@ AND label BEGINSWITH %@", "devops.output", text)).firstMatch
    }

}
