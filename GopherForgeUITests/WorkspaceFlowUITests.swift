import XCTest

/// Drives the real app in the Simulator.
///
/// These cover what a unit test cannot: that a tap on a template actually lands
/// the user in the editor, that typing reaches the buffer, that the dock
/// switches, and that nothing offers an action the toolchain cannot honour.
/// Every element is addressed by identifier rather than by visible text.
final class WorkspaceFlowUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// Launched with an empty library on purpose. The landing screen only
    /// introduces the product when there is nothing to show instead, and every
    /// other test in this suite opens a project — so without the argument this
    /// asserts that it ran first.
    func testLandingIntroducesTheProductAndOffersAWayIn() {
        app.launchArguments = [
            "-GopherForgeSection", Section.projects.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()

        XCTAssertTrue(
            app.otherElements[AccessibilityIdentifier.welcomeCard].waitForExistence(timeout: 10)
                || app.staticTexts["Forge real Go, anywhere."].exists,
            "the landing screen should introduce the product"
        )
        XCTAssertTrue(
            app.buttons[AccessibilityIdentifier.newProject].waitForExistence(timeout: 5),
            "the landing screen should offer a way to start something"
        )
        XCTAssertFalse(
            app.buttons[AccessibilityIdentifier.packagesEntry].exists,
            "Add packages belongs inside a project, not on the all-projects list"
        )
        XCTAssertTrue(
            app.buttons[AccessibilityIdentifier.openFromCloud].waitForExistence(timeout: 5),
            "the landing screen should open a project from iCloud or Files"
        )
        XCTAssertTrue(
            app.buttons[AccessibilityIdentifier.keepLibraryInCloud].exists,
            "the landing screen should offer to keep the library in iCloud"
        )
        let library = app.buttons[AccessibilityIdentifier.libraryEntry]
        XCTAssertTrue(
            library.exists,
            "Project library should be a separate destination even before the first project exists"
        )
        library.tap()
        XCTAssertTrue(
            app.navigationBars["Project library"].waitForExistence(timeout: 5),
            "Projects should lead to a dedicated library screen"
        )
        attachScreenshot(named: "01-projects")
    }

    func testSiteExampleOpensAnInteractiveLocalPreview() {
        app.launchArguments = [
            "-GopherForgeSection", Section.projects.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()

        let examples = app.buttons[AccessibilityIdentifier.projectsExamples]
        XCTAssertTrue(examples.waitForExistence(timeout: 10))
        examples.tap()
        let cafe = app.buttons["example.site.cafe"]
        for _ in 0..<6 where !cafe.isHittable { app.swipeUp() }
        XCTAssertTrue(cafe.waitForExistence(timeout: 10))
        cafe.tap()

        let open = app.buttons[AccessibilityIdentifier.exampleOpen]
        XCTAssertTrue(open.waitForExistence(timeout: 5))
        open.tap()

        let run = app.buttons["phase.run"]
        XCTAssertTrue(run.waitForExistence(timeout: 10))
        let ready = XCTNSPredicateExpectation(
            predicate: NSPredicate(format: "enabled == true"), object: run
        )
        XCTAssertEqual(XCTWaiter.wait(for: [ready], timeout: 20), .completed)
        run.tap()

        let output = app.buttons["pane.output"]
        XCTAssertTrue(output.waitForExistence(timeout: 10))
        output.tap()
        XCTAssertTrue(
            app.staticTexts[AccessibilityIdentifier.outputSite].waitForExistence(timeout: 10),
            "a site should publish its localhost URL as soon as the project opens: "
                + app.debugDescription
        )
        XCTAssertTrue(app.buttons["Open full screen"].exists)
    }

    func testOfflineReactExampleBuildsFromTerminalAndOpensFullScreen() {
        app.launchArguments = ["-GopherForgeSection", Section.projects.rawValue, "-GopherForgeEmptyLibrary"]
        app.launch()
        let examples = app.buttons[AccessibilityIdentifier.projectsExamples]
        XCTAssertTrue(examples.waitForExistence(timeout: 10))
        examples.tap()
        let board = app.buttons["example.site.react-offline"]
        for _ in 0..<8 where !board.isHittable { app.swipeUp() }
        XCTAssertTrue(board.exists && board.isHittable)
        board.tap()
        let open = app.buttons[AccessibilityIdentifier.exampleOpen]
        XCTAssertTrue(open.waitForExistence(timeout: 10))
        open.tap()
        XCTAssertTrue(app.selectWorkspacePane("terminal"))
        let input = app.textFields["terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 10))
        if app.frame.width >= 700 {
            app.buttons["terminal.quick.npm install --offline"].tap()
        } else {
            send("npm install --offline", to: input)
        }
        let lock = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'Offline frontend lock ready'")).firstMatch
        XCTAssertTrue(lock.waitForExistence(timeout: 20))
        if app.frame.width >= 700 {
            app.buttons["terminal.quick.npm run build"].tap()
        } else {
            send("npm run build", to: input)
        }
        let ready = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'Offline preview ready in Output'")).firstMatch
        XCTAssertTrue(ready.waitForExistence(timeout: 90), app.debugDescription)
        if app.buttons["terminal.hideKeyboard"].isHittable { app.buttons["terminal.hideKeyboard"].tap() }
        XCTAssertTrue(app.selectWorkspacePane("output"))
        let heading = app.webViews.staticTexts.containing(NSPredicate(format: "label CONTAINS 'understanding.'")).firstMatch
        XCTAssertTrue(heading.waitForExistence(timeout: 20), app.debugDescription)
        attachScreenshot(named: "offline-react-output")
        app.buttons["Open full screen"].tap()
        XCTAssertTrue(app.buttons["Done"].waitForExistence(timeout: 20))
        let addTask = app.webViews.buttons["Add task"].firstMatch
        let visible = XCTNSPredicateExpectation(
            predicate: NSPredicate(format: "hittable == true"), object: addTask
        )
        XCTAssertEqual(XCTWaiter.wait(for: [visible], timeout: 20), .completed)
        // Wait for the new WebKit surface to paint after its sheet transition.
        RunLoop.current.run(until: Date().addingTimeInterval(1))
        attachScreenshot(named: "offline-react-fullscreen")
        app.buttons["Done"].tap()
    }

    func testGutterBreakpointRunsTheRealSourceDebugger() {
        app.launchArguments = ["-GopherForgeSection", Section.projects.rawValue, "-GopherForgeEmptyLibrary"]
        app.launch()
        XCTAssertTrue(app.buttons[AccessibilityIdentifier.projectsExamples].waitForExistence(timeout: 15))
        app.buttons[AccessibilityIdentifier.projectsExamples].tap()
        let example = app.buttons["example.project.debugger-walkthrough"]
        for _ in 0..<10 where !example.isHittable { app.swipeUp() }
        XCTAssertTrue(example.isHittable)
        example.tap()
        app.buttons[AccessibilityIdentifier.exampleOpen].tap()
        let point = app.buttons["breakpoint.line.12"]
        XCTAssertTrue(point.waitForExistence(timeout: 15), app.debugDescription)
        point.tap()
        let run = app.buttons["phase.run"]
        let enabled = XCTNSPredicateExpectation(predicate: NSPredicate(format: "enabled == true"), object: run)
        XCTAssertEqual(XCTWaiter.wait(for: [enabled], timeout: 30), .completed)
        run.tap()
        XCTAssertTrue(app.buttons["debug.stepInto"].firstMatch.waitForExistence(timeout: 150), app.debugDescription)
        XCTAssertTrue(app.staticTexts["debug.local.start"].firstMatch.label.contains("3"))
        app.buttons["debug.stepInto"].firstMatch.tap()
        let inside = app.staticTexts["debug.local.n"].firstMatch
        let reachedInside = inside.waitForExistence(timeout: 15)
        if !reachedInside { attachScreenshot(named: "debugger-step-into-diagnostic") }
        XCTAssertTrue(reachedInside, app.debugDescription)
        guard reachedInside else { return }
        XCTAssertTrue(inside.label.contains("3"))
        app.buttons["debug.stepOver"].firstMatch.tap()
        XCTAssertTrue(app.staticTexts["debug.local.value"].firstMatch.waitForExistence(timeout: 15))
        app.buttons["debug.stepOut"].firstMatch.tap()
        XCTAssertTrue(app.staticTexts["debug.local.result"].firstMatch.waitForExistence(timeout: 15))
        attachScreenshot(named: "source-debugger-paused")
        app.buttons["debug.continue"].firstMatch.tap()
        XCTAssertTrue(app.buttons["debug.continue"].firstMatch.waitForNonExistence(timeout: 20))
    }

    /// The Files tree on a phone is a drawer. A left-to-right swipe from the
    /// leading edge has to open it — the toolbar button is not the only way in.
    func testALeadingSwipeOpensFilesOnThePhone() throws {
        launch(section: .build)
        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        if search.waitForExistence(timeout: 3) {
            throw XCTSkip("iPad shows the tree; the swipe is a phone gesture")
        }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10), "the workspace should show the editor")

        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.45))
        let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.45))
        start.press(forDuration: 0.05, thenDragTo: end)

        XCTAssertTrue(
            search.waitForExistence(timeout: 4),
            "a left-to-right swipe should open the Files drawer"
        )
    }

    /// Starting a project is one decision, so the landing screen asks it once
    /// rather than listing every template inline — but every template must
    /// still be reachable behind that one row.
    func testEveryTemplateIsOfferedBehindCreateNewProject() {
        launch(section: .projects)
        openNewProject()

        for template in ["cli", "report", "worker-pool", "tested-package"] {
            XCTAssertTrue(
                app.buttons["template.\(template)"].waitForExistence(timeout: 5),
                "template \(template) should be offered"
            )
        }
        XCTAssertTrue(
            app.buttons[AccessibilityIdentifier.githubImportEntry].exists,
            "importing from GitHub should be offered alongside the templates"
        )
        attachScreenshot(named: "01b-new-project")
    }

    /// Uses the existing screenshot library: recent projects must not make the
    /// examples destination unreachable below the visible part of the list.
    func testProjectsExamplesRemainReachableAfterScrolling() {
        launch(section: .projects)
        XCTAssertTrue(app.buttons[AccessibilityIdentifier.newProject].waitForExistence(timeout: 30))
        let examples = app.buttons[AccessibilityIdentifier.projectsExamples]
        let list: XCUIElement = app.collectionViews.firstMatch.exists
            ? app.collectionViews.firstMatch
            : (app.tables.firstMatch.exists ? app.tables.firstMatch : app!)
        for _ in 0..<12 {
            if examples.exists && examples.isHittable { break }
            list.swipeUp(velocity: .slow)
        }
        XCTAssertTrue(examples.exists && examples.isHittable,
                      "Examples should remain reachable by scrolling Projects")
        attachScreenshot(named: "projects-examples-link-after-scroll")
        examples.tap()
        XCTAssertTrue(app.navigationBars["Examples"].waitForExistence(timeout: 30))
        XCTAssertTrue(app.buttons["example.site.notes"].waitForExistence(timeout: 30))
        attachScreenshot(named: "projects-to-examples")
    }

    /// The defect that made this suite worth writing: opening a project used to
    /// change state the user could not see.
    func testOpeningATemplateLandsInTheEditor() {
        launch(section: .projects)

        openNewProject()

        let template = app.buttons["template.worker-pool"]
        XCTAssertTrue(template.waitForExistence(timeout: 10))
        template.tap()

        let create = app.buttons[AccessibilityIdentifier.newProjectCreate]
        XCTAssertTrue(
            create.waitForExistence(timeout: 5),
            "a template should open the name screen, not create immediately"
        )
        create.tap()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10), "opening a template should show the editor")
        XCTAssertTrue(editor.value as? String ?? "" != "", "the editor should hold the template's source")
        attachScreenshot(named: "02-editor")
    }

    func testOpeningAnotherProjectReturnsToCodeWithEmptyOutput() {
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()

        let output = app.buttons["pane.output"]
        XCTAssertTrue(output.waitForExistence(timeout: 10))
        output.tap()

        let projects = app.tabBars.buttons["Projects"]
        XCTAssertTrue(projects.waitForExistence(timeout: 5))
        projects.tap()
        openNewProject()
        let template = app.buttons["template.cli"]
        XCTAssertTrue(template.waitForExistence(timeout: 5))
        template.tap()
        app.buttons[AccessibilityIdentifier.newProjectCreate].tap()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        XCTAssertTrue((editor.value as? String ?? "").contains("package main"))
        XCTAssertTrue(app.buttons["pane.code"].isSelected)
        output.tap()
        XCTAssertTrue(app.staticTexts["Nothing has run yet"].waitForExistence(timeout: 5))
    }

    func testProjectLibraryDuplicatesWithAVisibleNewName() {
        app.launchArguments = [
            "-GopherForgeSection", Section.projects.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()

        openNewProject()
        let template = app.buttons["template.cli"]
        XCTAssertTrue(template.waitForExistence(timeout: 5))
        template.tap()
        app.buttons[AccessibilityIdentifier.newProjectCreate].tap()

        let projects = app.tabBars.buttons["Projects"]
        XCTAssertTrue(projects.waitForExistence(timeout: 10))
        projects.tap()
        let library = app.buttons[AccessibilityIdentifier.libraryEntry]
        XCTAssertTrue(library.waitForExistence(timeout: 5))
        library.tap()

        let actions = app.buttons["Project actions for Command-line tool"]
        XCTAssertTrue(
            actions.waitForExistence(timeout: 5),
            "each library row should expose an obvious actions menu"
        )
        actions.tap()
        app.buttons["Duplicate…"].tap()

        let name = app.textFields[AccessibilityIdentifier.projectDuplicateName]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        XCTAssertEqual(name.value as? String, "Command-line tool copy")
        app.buttons[AccessibilityIdentifier.projectDuplicateCreate].tap()

        XCTAssertTrue(app.textViews[AccessibilityIdentifier.editor].waitForExistence(timeout: 10))
        projects.tap()
        XCTAssertTrue(
            app.staticTexts["Command-line tool copy"].waitForExistence(timeout: 5),
            "the copy should appear as a separate, clearly named project"
        )
    }

    func testTypingReachesTheBuffer() {
        launch(section: .build)

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        let before = editor.value as? String ?? ""

        editor.tap()
        editor.typeText("\n// forged by a UI test\n")

        let after = editor.value as? String ?? ""
        XCTAssertNotEqual(after, before, "typing should change the buffer")
        XCTAssertTrue(after.contains("forged by a UI test"))
        attachScreenshot(named: "03-typed")
    }

    /// Reported from a real phone: without this the keyboard covers half the
    /// file and nothing on screen puts it away.
    func testKeyboardCanBeDismissedFromItsOwnRow() {
        launch(section: .build)

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        editor.tap()

        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(hide.waitForExistence(timeout: 5), "the accessory row should offer a way out")

        hide.tap()
        // The row belongs to the keyboard, so its disappearance is the signal
        // that works whether or not a hardware keyboard is attached.
        XCTAssertTrue(
            hide.waitForNonExistence(timeout: 5),
            "tapping hide should put the keyboard away"
        )
        attachScreenshot(named: "06-keyboard-dismissed")
    }

    /// The editor must reach the accessory row, including after the system
    /// hides the phone tab bar and the caret scrolls to the end of the file.
    func testPhoneEditorMeetsKeyboardAccessoryAtEndOfFile() throws {
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
        app.launch()
        guard !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check requires the compact phone layout")
        }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 20))
        editor.tap()
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(hide.waitForExistence(timeout: 10))
        editor.swipeUp()
        editor.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.9)).tap()
        editor.typeText(String(repeating: "\n", count: 40))
        XCTAssertTrue(app.descendants(matching: .any)["Unsaved changes"].waitForNonExistence(timeout: 10))
        let gap = hide.frame.minY - editor.frame.maxY
        print("PHONE_KEYBOARD_GAP editor=\(editor.frame) helper=\(hide.frame) gap=\(gap)")
        attachScreenshot(named: "phone-editor-keyboard-at-eof")
        XCTAssertGreaterThanOrEqual(gap, 0, "the editor must not extend under keyboard controls")
        XCTAssertLessThanOrEqual(gap, 12, "there must be no blank reserved tab-bar space above the accessory")
        hide.tap()
        XCTAssertTrue(hide.waitForNonExistence(timeout: 10))
        XCTAssertTrue(app.tabBars.buttons["Projects"].waitForExistence(timeout: 10))
        editor.tap()
        XCTAssertTrue(hide.waitForExistence(timeout: 10))
        XCTAssertLessThanOrEqual(hide.frame.minY - editor.frame.maxY, 12,
                                 "reopening the keyboard must not restore the blank strip")
        XCTAssertFalse(app.tabBars.buttons["Projects"].isHittable)
    }

    /// With the keyboard down, code continues beneath the floating tab bar
    /// instead of ending in a hard line above it, and the end of a long file
    /// still scrolls clear of the bar.
    func testPhoneEditorRunsUnderFloatingTabBar() throws {
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
        app.launch()
        guard !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check requires the compact phone layout")
        }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 20))
        editor.tap()
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(hide.waitForExistence(timeout: 10))
        editor.swipeUp()
        editor.coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.9)).tap()
        editor.typeText(String(repeating: "\n", count: 60) + "// end of file")
        hide.tap()
        XCTAssertTrue(hide.waitForNonExistence(timeout: 10))
        let projects = app.tabBars.buttons["Projects"]
        XCTAssertTrue(projects.waitForExistence(timeout: 10))
        print("PHONE_TAB_BAR editor=\(editor.frame) projects=\(projects.frame)")
        XCTAssertGreaterThanOrEqual(editor.frame.maxY, projects.frame.maxY,
                                    "code must continue beneath the floating tab bar, not stop above it")
        for _ in 0..<4 { editor.swipeUp() }
        attachScreenshot(named: "phone-editor-under-tab-bar-at-eof")
    }

    @MainActor
    func testPhoneLandscapeFilesCanCloseAndReturn() throws {
        XCUIDevice.shared.orientation = .portrait
        app.launchArguments = ["-GopherForgeSection", Section.build.rawValue, "-GopherForgeEmptyLibrary"]
        app.launch()
        XCUIDevice.shared.orientation = .portrait
        guard !app.buttons["workspace.projectsBack"].exists,
              !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check is for a conventional phone")
        }
        defer { XCUIDevice.shared.orientation = .portrait }
        for orientation in [UIDeviceOrientation.landscapeLeft, .landscapeRight] {
            XCUIDevice.shared.orientation = orientation
            let files = app.buttons[AccessibilityIdentifier.filesToggle]
            let search = app.textFields[AccessibilityIdentifier.fileSearch]
            XCTAssertTrue(files.waitForExistence(timeout: 5))
            if !search.waitForExistence(timeout: 2) { files.tap() }
            XCTAssertTrue(search.waitForExistence(timeout: 5))
            let editor = app.textViews[AccessibilityIdentifier.editor]
            attachScreenshot(named: "phone-landscape-files-column")
            files.tap()
            XCTAssertTrue(search.waitForNonExistence(timeout: 5))
            XCTAssertTrue(editor.isHittable)
            XCTAssertGreaterThan(editor.frame.width, app.windows.firstMatch.frame.width * 0.6)
            let projects = app.buttons["landscape.section.projects"]
            XCTAssertTrue(projects.isHittable)
            XCTAssertGreaterThan(editor.frame.maxX, projects.frame.maxX,
                                 "the floating section rail must overlay code instead of reserving a column")
            XCTAssertEqual(editor.frame.maxX, app.windows.firstMatch.frame.maxX, accuracy: 2,
                           "landscape code must reach the trailing edge of the display")
            attachScreenshot(named: "phone-landscape-code")
            files.tap()
            XCTAssertTrue(search.waitForExistence(timeout: 5))
        }
    }

    @MainActor
    func testPhoneLandscapeKeyboardOverlaysSectionRailWithoutMovingIt() throws {
        XCUIDevice.shared.orientation = .portrait
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
        app.launch()
        guard !app.buttons["workspace.projectsBack"].exists,
              !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check is for a conventional phone")
        }
        defer { XCUIDevice.shared.orientation = .portrait }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        let hideKeyboard = app.buttons[AccessibilityIdentifier.hideKeyboard]
        let projects = app.buttons["landscape.section.projects"]
        let settings = app.buttons["landscape.section.settings"]
        // The project loads asynchronously. Rotate only once the editor has
        // appeared, so this checks the layout rather than launch timing.
        XCTAssertTrue(editor.waitForExistence(timeout: 20))

        for orientation in [UIDeviceOrientation.landscapeLeft, .landscapeRight] {
            XCUIDevice.shared.orientation = orientation
            XCTAssertTrue(projects.waitForExistence(timeout: 10))
            let files = app.textFields[AccessibilityIdentifier.fileSearch]
            if files.exists { app.buttons[AccessibilityIdentifier.filesToggle].tap() }
            XCTAssertTrue(editor.isHittable)
            XCTAssertTrue(settings.isHittable)
            let projectsFrame = projects.frame
            let settingsFrame = settings.frame

            editor.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.4)).tap()
            XCTAssertTrue(hideKeyboard.waitForExistence(timeout: 10))
            XCTAssertTrue(app.keyboards.firstMatch.isHittable)
            print("LANDSCAPE_RAIL keyboard=\(app.keyboards.firstMatch.frame) projectsBefore=\(projectsFrame) projectsAfter=\(projects.frame) settingsBefore=\(settingsFrame) settingsAfter=\(settings.frame)")
            XCTAssertEqual(projects.frame.minY, projectsFrame.minY, accuracy: 2,
                           "the keyboard must cover the section rail instead of pushing it upwards")
            XCTAssertEqual(settings.frame.minY, settingsFrame.minY, accuracy: 2,
                           "the section rail must keep its full-height position behind the keyboard")
            XCTAssertLessThanOrEqual(editor.frame.maxY, hideKeyboard.frame.minY + 1,
                                     "the editor must still avoid the keyboard accessory")
            attachScreenshot(named: "phone-landscape-keyboard-over-section-rail")

            hideKeyboard.tap()
            XCTAssertTrue(hideKeyboard.waitForNonExistence(timeout: 10))
            XCTAssertTrue(settings.isHittable)
            XCTAssertEqual(projects.frame.minY, projectsFrame.minY, accuracy: 2)
            XCTAssertEqual(settings.frame.minY, settingsFrame.minY, accuracy: 2)
        }
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.tabBars.buttons["Projects"].waitForExistence(timeout: 10))
        XCTAssertFalse(projects.exists)
    }

    @MainActor
    func testPhoneLandscapeDownloadLeavesCodeVisibleAndRestoresPortraitNavigation() throws {
        XCUIDevice.shared.orientation = .portrait
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary",
                               "-GopherForgeDownloadLayoutUITest"]
        app.launch()
        XCUIDevice.shared.orientation = .portrait
        guard !app.buttons["workspace.projectsBack"].exists,
              !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check requires a conventional phone")
        }
        XCUIDevice.shared.orientation = .landscapeLeft
        defer { XCUIDevice.shared.orientation = .portrait }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        let banner = app.buttons["download.banner"]
        XCTAssertTrue(editor.waitForExistence(timeout: 15))
        XCTAssertTrue(banner.waitForExistence(timeout: 5))
        if app.textFields[AccessibilityIdentifier.fileSearch].exists {
            app.buttons[AccessibilityIdentifier.filesToggle].tap()
        }
        XCTAssertTrue(app.buttons["pane.more"].isHittable)
        XCTAssertTrue(app.buttons["pane.more"].staticTexts["Code"].exists)
        XCTAssertFalse(app.buttons["pane.code"].exists)
        XCTAssertFalse(app.tabBars.buttons["Projects"].isHittable)
        XCTAssertTrue(app.buttons["landscape.section.projects"].isHittable)
        XCTAssertTrue(app.buttons["landscape.section.learn"].isHittable)
        XCTAssertGreaterThan(editor.frame.height, app.windows.firstMatch.frame.height * 0.6,
                             "landscape code must take most of the display")
        XCTAssertLessThanOrEqual(editor.frame.maxY, banner.frame.minY + 1,
                                 "package progress must not cover code")
        XCTAssertTrue(app.selectWorkspacePane("terminal"))
        XCTAssertTrue(app.textFields["terminal.input"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.selectWorkspacePane("code"))
        let hideKeyboard = app.buttons[AccessibilityIdentifier.hideKeyboard]
        if hideKeyboard.exists { hideKeyboard.tap() }
        for section in ["projects", "build", "learn", "settings"] {
            XCTAssertTrue(app.buttons["landscape.section.\(section)"].isHittable)
        }
        attachScreenshot(named: "phone-landscape-download-code")
        if ProcessInfo.processInfo.environment["GF_CAPTURE_NATIVE"] == "1" {
            print("GF_NATIVE_FRAME_READY: iphone-landscape-download-code")
            fflush(stdout)
            Thread.sleep(forTimeInterval: 30)
        }
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.tabBars.buttons["Projects"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["pane.code"].waitForExistence(timeout: 5))
    }

    @MainActor
    func testPhoneTerminalToCodeKeepsKeyboardAccessoryAgainstEditor() throws {
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
        app.launch()
        guard !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
            throw XCTSkip("This check requires the compact phone layout")
        }
        let terminalTab = app.buttons["pane.terminal"]
        XCTAssertTrue(terminalTab.waitForExistence(timeout: 10))
        terminalTab.tap()
        let command = app.textFields["terminal.input"]
        XCTAssertTrue(command.waitForExistence(timeout: 10))
        command.tap()
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 10))
        // Use the visible chips directly. The pane menu dismisses the
        // keyboard and would accidentally exercise the reported workaround.
        app.buttons["pane.code"].tap()
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 20))
        // Tap an existing source line, rather than the blank space below EOF.
        editor.coordinate(withNormalizedOffset: .zero)
            .withOffset(CGVector(dx: 90, dy: 140)).tap()
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(hide.waitForExistence(timeout: 10))
        let gap = hide.frame.minY - editor.frame.maxY
        print("PHONE_TERMINAL_TO_CODE_GAP editor=\(editor.frame) helper=\(hide.frame) gap=\(gap)")
        attachScreenshot(named: "phone-editor-keyboard-after-terminal")
        XCTAssertGreaterThanOrEqual(gap, 0)
        XCTAssertLessThanOrEqual(gap, 12, "tapping inside code must not leave a blank keyboard strip")
        editor.typeText(" ")
        XCTAssertTrue(app.descendants(matching: .any)["Unsaved changes"].waitForNonExistence(timeout: 10))
        XCTAssertLessThanOrEqual(hide.frame.minY - editor.frame.maxY, 12)
        hide.tap()
        XCTAssertTrue(hide.waitForNonExistence(timeout: 10))
        XCTAssertTrue(app.tabBars.buttons["Projects"].waitForExistence(timeout: 10))
        // The same pane switch must remain clean after dismissing and showing
        // both responders again, rather than working only on first launch.
        terminalTab.tap()
        XCTAssertTrue(command.waitForExistence(timeout: 10))
        command.tap()
        let terminalHide = app.buttons["terminal.hideKeyboard"]
        XCTAssertTrue(terminalHide.waitForExistence(timeout: 10))
        command.typeText("help\n")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "go build")).firstMatch
            .waitForExistence(timeout: 10), "Return should submit the terminal command")
        terminalHide.tap()
        XCTAssertTrue(terminalHide.waitForNonExistence(timeout: 10))
        command.tap()
        XCTAssertTrue(terminalHide.waitForExistence(timeout: 10))
        app.buttons["pane.code"].tap()
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        editor.coordinate(withNormalizedOffset: .zero)
            .withOffset(CGVector(dx: 90, dy: 140)).tap()
        XCTAssertTrue(hide.waitForExistence(timeout: 10))
        let repeatedGap = hide.frame.minY - editor.frame.maxY
        XCTAssertGreaterThanOrEqual(repeatedGap, 0)
        XCTAssertLessThanOrEqual(repeatedGap, 12)
        attachScreenshot(named: "phone-editor-keyboard-after-repeated-terminal")
    }

    func testAccessoryRowOffersGoSymbols() {
        launch(section: .build)

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        editor.tap()

        // The two Go needs most and iOS buries deepest.
        for symbol in [":=", "<-"] {
            XCTAssertTrue(
                app.buttons[symbol].waitForExistence(timeout: 5),
                "the accessory row should offer \(symbol)"
            )
        }

        let before = editor.value as? String ?? ""
        app.buttons[":="].tap()
        XCTAssertEqual(
            (editor.value as? String ?? "").count,
            before.count + 2,
            "tapping a symbol should insert it"
        )
    }

    func testEveryPaneCanBeSelected() {
        launch(section: .build)

        // Chips in a scrolling row, not a segmented control: six segments on a
        // phone are unreadable and the last two are unreachable.
        for pane in ["output", "tests", "idioms", "terminal", "problems"] {
            let chip = app.buttons["pane.\(pane)"]
            XCTAssertTrue(app.selectWorkspacePane(pane), "\(pane) should be reachable")
            // Selection animates, so wait for it rather than asking the instant
            // after the tap — under a full suite the app is slower than it is
            // running one test alone, and that difference is not a defect.
            XCTAssertTrue(
                app.waitForSelection(of: chip),
                "\(pane) should become the selected pane"
            )
        }
        attachScreenshot(named: "04-panes")
    }

    /// Files must give space back to the editor, and the divider must follow
    /// a finger in screen coordinates even while its own position changes.
    @MainActor
    func testWideFilesCanResizeCollapseAndReturn() throws {
        app.launchArguments = [
            "-GopherForgeSection", "build", "-GopherForgeEmptyLibrary",
        ]
        app.launch()
        let handle = app.otherElements["workspace.navigatorResize"]
        let files = app.buttons[AccessibilityIdentifier.filesToggle]
        if !handle.waitForExistence(timeout: 3), files.exists,
           !app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists {
            files.tap()
        }
        guard handle.waitForExistence(timeout: 10) else {
            throw XCTSkip("This check requires a wide layout with a side navigator")
        }
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        // A previous run may have saved the maximum width. Leave room for
        // this run's expansion without clearing the user's other preferences.
        if handle.frame.midX > 300 {
            let normalization = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            normalization.press(forDuration: 0.25, thenDragTo: normalization.withOffset(CGVector(dx: -140, dy: 0)))
        }
        let originalX = handle.frame.midX
        print("NAVIGATOR_RESIZE_BEFORE handle=\(handle.frame) value=\(String(describing: handle.value)) editor=\(editor.frame)")
        attachScreenshot(named: "wide-files-before-resize")
        let start = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        start.press(forDuration: 0.25, thenDragTo: start.withOffset(CGVector(dx: 80, dy: 0)))
        print("NAVIGATOR_RESIZE_AFTER handle=\(handle.frame) value=\(String(describing: handle.value)) editor=\(editor.frame)")
        attachScreenshot(named: "wide-files-after-resize")
        XCTAssertGreaterThan(handle.frame.midX - originalX, 50)
        XCTAssertLessThan(handle.frame.midX - originalX, 100)

        let resizedEditorWidth = editor.frame.width
        XCTAssertTrue(files.waitForExistence(timeout: 5))
        files.tap()
        XCTAssertTrue(handle.waitForNonExistence(timeout: 5))
        XCTAssertGreaterThan(editor.frame.width, resizedEditorWidth + 150)
        files.tap()
        XCTAssertTrue(handle.waitForExistence(timeout: 5))
        XCTAssertEqual(editor.frame.width, resizedEditorWidth, accuracy: 4)

        let edge = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        edge.press(forDuration: 0.1, thenDragTo: edge.withOffset(CGVector(dx: -250, dy: 0)))
        XCTAssertTrue(handle.waitForNonExistence(timeout: 5), "dragging Files aside must collapse it")
        files.tap()
        XCTAssertTrue(handle.waitForExistence(timeout: 5))
        XCTAssertTrue(editor.isHittable)
        attachScreenshot(named: "wide-files-resized-and-restored")
    }

    /// On a half-open Duo the editor and terminal belong above the hinge.
    /// A result tab dismisses the keyboard and fills the lower display; going
    /// back to a work tab restores its keyboard helpers.
    func testLaptopTabsSwapKeyboardForResults() throws {
        guard #available(iOS 27.1, *), UIDevice.current.userInterfaceIdiom == .phone else {
            throw XCTSkip("A native expanded Duo is required: a forced iPad layout cannot reposition the system keyboard")
        }
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeDuoLaptopUITest",
        ]
        app.launch()
        guard app.windows.firstMatch.frame.width >= 600 else {
            throw XCTSkip("The outer Duo display cannot represent a laptop keyboard viewport")
        }
        assertLaptopTabsSwapKeyboardForResults()
    }

    @MainActor
    func testDuoHeaderControlsRemainAbovePanelsAfterColdLaunchAndRotation() throws {
        defer { XCUIDevice.shared.orientation = .portrait }
        for orientation in [UIDeviceOrientation.portrait, .landscapeLeft, .portrait] {
            XCUIDevice.shared.orientation = orientation
            app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
            app.launch()
            let files = app.buttons[AccessibilityIdentifier.filesToggle]
            XCTAssertTrue(files.waitForExistence(timeout: 15))
            guard app.buttons["workspace.projectsBack"].exists
                    || app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists else {
                throw XCTSkip("The native Duo header is required")
            }
            let panels = app.buttons["pane.more"]
            XCTAssertTrue(panels.waitForExistence(timeout: 10))
            for button in [files, app.buttons["phase.run"], app.buttons[AccessibilityIdentifier.projectMenu]] {
                XCTAssertTrue(button.isHittable, "Duo header controls must remain visible and usable")
                XCTAssertGreaterThanOrEqual(button.frame.height, 40)
                XCTAssertLessThanOrEqual(button.frame.maxY, panels.frame.minY + 1,
                                         "Panel tabs must not cover the header controls")
            }
            let search = app.textFields[AccessibilityIdentifier.fileSearch]
            let filesWereVisible = search.exists
            files.tap()
            XCTAssertTrue(filesWereVisible ? search.waitForNonExistence(timeout: 5)
                          : search.waitForExistence(timeout: 5))
            files.tap()
            XCTAssertTrue(filesWereVisible ? search.waitForExistence(timeout: 5)
                          : search.waitForNonExistence(timeout: 5))
            attachScreenshot(named: "duo-header-after-cold-launch-and-rotation")
        }
    }

    @MainActor
    func testDuoWorkspaceSurvivesPortraitLandscapeRoundTrip() throws {
        XCUIDevice.shared.orientation = .portrait
        defer { XCUIDevice.shared.orientation = .portrait }
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary"]
        app.launch()
        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 20))
        let laptop = app.buttons[AccessibilityIdentifier.laptopProjectsBack]
        let wasLaptop = laptop.waitForExistence(timeout: 3)
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        if hide.exists { hide.tap() }
        XCUIDevice.shared.orientation = .landscapeLeft
        XCTAssertTrue(app.buttons[AccessibilityIdentifier.filesToggle].waitForExistence(timeout: 5))
        XCTAssertTrue(editor.isHittable)
        XCTAssertTrue(app.buttons["pane.more"].isHittable)
        XCTAssertGreaterThan(editor.frame.width, 250)
        if app.windows.firstMatch.frame.width < 800 {
            for section in ["Projects", "Build", "Learn", "Settings"] {
                XCTAssertTrue(app.sectionButton(section).isHittable,
                              "closed Duo keeps its vertical section tabs")
            }
        }
        attachScreenshot(named: "duo-existing-landscape-layout")
        holdNativeFrame("duo-landscape")
        XCUIDevice.shared.orientation = .portrait
        if wasLaptop {
            XCTAssertTrue(laptop.waitForExistence(timeout: 5))
            XCTAssertTrue(hide.waitForExistence(timeout: 5))
            XCTAssertTrue(app.keyboards.firstMatch.isHittable)
        } else {
            XCTAssertFalse(laptop.exists)
            XCTAssertTrue(app.sectionButton("Projects").waitForExistence(timeout: 5))
        }
        XCTAssertTrue(editor.isHittable)
        if wasLaptop {
            let keyboard = app.keyboards.firstMatch
            XCTAssertLessThan(abs(keyboard.frame.minY - hide.frame.maxY), 40,
                              "returning to portrait must not leave a gap above the keys")
        }
        attachScreenshot(named: "duo-existing-portrait-layout")
        holdNativeFrame("duo-portrait")
    }

    private func holdNativeFrame(_ name: String) {
        if ProcessInfo.processInfo.environment["GF_CAPTURE_NATIVE"] == "1" {
            print("GF_NATIVE_FRAME_READY: \(name)")
            fflush(stdout)
            Thread.sleep(forTimeInterval: 40)
        }
    }

    @MainActor
    func testPadRotationsKeepEditorAndKeyboardUsable() throws {
        app.launchArguments = ["-GopherForgeSection", "build", "-GopherForgeEmptyLibrary",
                               "-GopherForgeDownloadLayoutUITest"]
        app.launch()
        guard app.windows.firstMatch.frame.width >= 700 else { throw XCTSkip("iPad check") }
        defer { XCUIDevice.shared.orientation = .portrait }
        for orientation in [UIDeviceOrientation.landscapeLeft, .portrait] {
            XCUIDevice.shared.orientation = orientation
            let editor = app.textViews[AccessibilityIdentifier.editor]
            XCTAssertTrue(editor.waitForExistence(timeout: 15))
            XCTAssertTrue(editor.isHittable)
            editor.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.3)).tap()
            let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
            XCTAssertTrue(hide.waitForExistence(timeout: 10))
            XCTAssertGreaterThan(editor.frame.height, 120)
            let keyboard = app.keyboards.firstMatch
            XCTAssertTrue(keyboard.isHittable)
            XCTAssertLessThanOrEqual(editor.frame.maxY, keyboard.frame.minY)
            hide.tap()
            XCTAssertTrue(hide.waitForNonExistence(timeout: 5))
            holdNativeFrame(orientation == .portrait ? "ipad-portrait" : "ipad-landscape")
        }
    }

    /// Runs against a simulator whose Duo hinge is actually horizontal. It
    /// skips ordinary phones so the same suite remains useful elsewhere.
    func testDetectedLaptopPostureOnDuo() throws {
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()
        guard app.buttons[AccessibilityIdentifier.laptopProjectsBack].waitForExistence(timeout: 5) else {
            throw XCTSkip("No horizontal Duo division region is active")
        }

        assertLaptopTabsSwapKeyboardForResults()
    }

    /// The section bar is hidden in laptop posture. Projects must remain
    /// reachable while the software keyboard fills the lower display.
    func testLaptopProjectsBackWorksWithKeyboardOpen() throws {
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()
        guard app.buttons[AccessibilityIdentifier.laptopProjectsBack].waitForExistence(timeout: 5) else {
            throw XCTSkip("No horizontal Duo division region is active")
        }

        let back = app.buttons[AccessibilityIdentifier.laptopProjectsBack]
        XCTAssertTrue(back.waitForExistence(timeout: 5))
        XCTAssertTrue(back.isHittable)
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 5))
        XCTAssertTrue(app.keyboards.firstMatch.isHittable)
        back.tap()

        XCTAssertTrue(app.buttons[AccessibilityIdentifier.libraryEntry].waitForExistence(timeout: 10))
        XCTAssertFalse(back.exists)
        let build = app.sectionButton("Build")
        XCTAssertTrue(build.waitForExistence(timeout: 5))
        build.tap()
        XCTAssertTrue(back.waitForExistence(timeout: 5))
    }

    func testProjectsBackIsAbsentOutsideLaptopPosture() throws {
        app.launchArguments = ["-GopherForgeSection", Section.build.rawValue]
        app.launch()
        guard !app.buttons[AccessibilityIdentifier.laptopProjectsBack].waitForExistence(timeout: 3) else {
            throw XCTSkip("Laptop posture is active")
        }

        XCTAssertFalse(app.buttons[AccessibilityIdentifier.laptopProjectsBack].exists)
        XCTAssertTrue(app.sectionButton("Projects").waitForExistence(timeout: 5))
    }

    func testDetectedLaptopTerminalKeyboard() throws {
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()
        guard app.buttons[AccessibilityIdentifier.laptopProjectsBack].waitForExistence(timeout: 5) else {
            throw XCTSkip("No horizontal Duo division region is active")
        }

        XCTAssertTrue(app.selectWorkspacePane("terminal"))
        XCTAssertTrue(app.textFields["terminal.input"].waitForExistence(timeout: 5))
        let keyboard = app.keyboards.firstMatch
        let helper = app.buttons["terminal.quick.help"]
        XCTAssertTrue(keyboard.waitForExistence(timeout: 5))
        XCTAssertTrue(keyboard.isHittable)
        XCTAssertTrue(helper.waitForExistence(timeout: 5))
        XCTAssertLessThanOrEqual(helper.frame.maxY, keyboard.frame.minY)
        XCTAssertLessThan(keyboard.frame.minY - helper.frame.maxY, 40)
        attachScreenshot(named: "duo-terminal-keyboard-direct")
        app.buttons["terminal.hideKeyboard"].tap()
        XCTAssertTrue(helper.waitForNonExistence(timeout: 5))
        XCTAssertFalse(keyboard.isHittable)
        app.textFields["terminal.input"].tap()
        XCTAssertTrue(helper.waitForExistence(timeout: 5))
    }

    /// Hiding the touch keyboard must reclaim the lower half for Code, with
    /// no leftover helper strip. Hardware-keyboard presentation uses the same
    /// layout boundary; its connection is checked separately in Device Hub.
    func testDuoCodeReclaimsDisplayWhenTouchKeyboardIsHidden() throws {
        app.launchArguments = [
            "-GopherForgeSection", Section.build.rawValue,
            "-GopherForgeEmptyLibrary",
        ]
        app.launch()
        guard app.buttons[AccessibilityIdentifier.laptopProjectsBack].waitForExistence(timeout: 5) else {
            throw XCTSkip("No inner portrait Duo workspace is active")
        }
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(hide.waitForExistence(timeout: 5))
        hide.tap()
        XCTAssertTrue(hide.waitForNonExistence(timeout: 5))
        let editor = app.textViews[AccessibilityIdentifier.editor]
        let tabs = app.buttons["pane.more"]
        let window = app.windows.firstMatch.frame
        XCTAssertGreaterThan(editor.frame.height, window.height * 0.7,
                             "Code must reclaim the unused lower display")
        XCTAssertLessThan(abs(window.maxY - tabs.frame.maxY), 4,
                          "a hidden keyboard must not leave a blank bottom shelf")
        XCTAssertFalse(app.keyboards.firstMatch.isHittable)
        attachScreenshot(named: "duo-code-full-height-without-touch-keyboard")
        editor.tap()
        XCTAssertTrue(hide.waitForExistence(timeout: 5))
        XCTAssertTrue(app.keyboards.firstMatch.isHittable)
    }

    private func assertLaptopTabsSwapKeyboardForResults() {
        let filesTab = app.buttons["pane.more"]
        XCTAssertTrue(filesTab.waitForExistence(timeout: 5))

        let editor = app.textViews[AccessibilityIdentifier.editor]
        let hideKeyboard = app.buttons[AccessibilityIdentifier.hideKeyboard]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        let keyboard = app.keyboards.firstMatch
        XCTAssertTrue(keyboard.waitForExistence(timeout: 5))
        XCTAssertTrue(keyboard.isHittable)
        XCTAssertTrue(hideKeyboard.waitForExistence(timeout: 5))
        XCTAssertLessThan(editor.frame.maxY, filesTab.frame.maxY)
        let codeTabY = filesTab.frame.minY
        XCTAssertLessThan(abs(keyboard.frame.minY - hideKeyboard.frame.maxY), 40,
                          "keyboard helpers should sit immediately above the keys")
        XCTAssertLessThanOrEqual(hideKeyboard.frame.maxY, keyboard.frame.minY,
                                 "keyboard helpers must remain visible above the keys")
        attachScreenshot(named: "duo-code-keyboard")

        for (pane, emptyTitle) in [
            ("problems", "No problems"),
            ("output", "Nothing has run yet"),
            ("tests", "No tests have run"),
            ("idioms", "Nothing to suggest"),
        ] {
            XCTAssertTrue(app.selectWorkspacePane(pane))
            XCTAssertTrue(app.waitForSelection(of: app.buttons["pane.\(pane)"]))
            XCTAssertTrue(editor.exists, "code should remain on the upper display")
            XCTAssertTrue(hideKeyboard.waitForNonExistence(timeout: 5))
            let result = app.staticTexts[emptyTitle]
            XCTAssertTrue(result.waitForExistence(timeout: 5))
            XCTAssertGreaterThan(result.frame.midY, filesTab.frame.midY,
                                 "\(pane) should replace the lower keyboard")
            XCTAssertEqual(filesTab.frame.minY, codeTabY, accuracy: 30,
                           "switching to results must not move the tabs away from the hinge")
            if pane == "idioms" { attachScreenshot(named: "duo-idioms-result") }
        }

        XCTAssertTrue(app.selectWorkspacePane("code"))
        XCTAssertTrue(hideKeyboard.waitForExistence(timeout: 5))
        hideKeyboard.tap()
        XCTAssertTrue(hideKeyboard.waitForNonExistence(timeout: 5))
        editor.tap()
        XCTAssertTrue(hideKeyboard.waitForExistence(timeout: 5))

        XCTAssertTrue(app.selectWorkspacePane("terminal"))
        XCTAssertTrue(app.textFields["terminal.input"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["terminal.quick.help"].waitForExistence(timeout: 5))
        attachScreenshot(named: "duo-terminal-keyboard")

        XCTAssertTrue(app.selectWorkspacePane("problems"))
        XCTAssertTrue(app.textFields["terminal.input"].exists,
                      "terminal should remain on the upper display")
        XCTAssertTrue(app.buttons["terminal.quick.help"].waitForNonExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["No problems"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.selectWorkspacePane("terminal"))
        XCTAssertTrue(app.buttons["terminal.quick.help"].waitForExistence(timeout: 5))
    }

    /// The console is app-scoped: it must answer questions it can answer from
    /// the project alone, and it must never claim to have run something the
    /// toolchain cannot.
    func testTerminalAnswersFromTheProjectAndNeverInvents() {
        launch(section: .build)

        XCTAssertTrue(app.selectWorkspacePane("terminal"))

        let input = app.textFields["terminal.input"]
        XCTAssertTrue(input.waitForExistence(timeout: 5), "the console should offer a prompt")

        // Submitting resigns focus, so each command taps the field again
        // rather than assuming the caret stayed put.
        send("pwd", to: input)
        XCTAssertTrue(
            app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'playground'")).element
                .waitForExistence(timeout: 5),
            "pwd should print the module path"
        )

        // `ls` is answered from the open project, so it holds whether or not a
        // compiler is staged — which is what makes it the right thing to assert
        // in a UI test. Whether `go build` compiles or refuses is the compiler
        // gate's question, and it is asked there.
        let listFiles = app.buttons["terminal.quick.ls"]
        XCTAssertTrue(listFiles.waitForExistence(timeout: 5), "common commands should be one tap away")
        listFiles.tap()
        XCTAssertTrue(
            app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'main.go'")).element
                .waitForExistence(timeout: 5),
            "ls should list the project's own files"
        )

        send("nonsense", to: input)
        XCTAssertTrue(
            app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'not something this console runs'"))
                .element.waitForExistence(timeout: 5),
            "an unknown command should be refused rather than guessed at"
        )
        attachScreenshot(named: "07-terminal")
    }

    /// A diagnostic is a link to its line, and on a phone that means leaving
    /// the Problems tab for the editor. Without this the row only described
    /// where the error was and left finding it to the person.
    func testTappingADiagnosticOpensItsLine() throws {
        launch(section: .build)

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))
        let run = app.buttons["phase.run"]
        XCTAssertTrue(run.waitForExistence(timeout: 10))
        guard run.isEnabled else {
            throw XCTSkip("no toolchain staged; the diagnostic needs a real build")
        }

        // Break the file: Go's best-known error, which every build reports.
        editor.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.9)).tap()
        editor.typeText("\n\nfunc unusedExample() {\n    unusedTotal := 0\n}\n")
        let hide = app.buttons[AccessibilityIdentifier.hideKeyboard]
        if hide.waitForExistence(timeout: 5) { hide.tap() }

        tapCompileCheck()
        let deadline = Date().addingTimeInterval(600)
        while Date() < deadline, !run.isEnabled { _ = run.waitForExistence(timeout: 1) }
        XCTAssertTrue(run.isEnabled, "the build did not finish")

        // The failure opened Problems on its own; the row is the link.
        let row = app.buttons.matching(
            NSPredicate(format: "identifier BEGINSWITH 'diagnostic.'")
        ).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 30), "a failed build should list a diagnostic")
        XCTAssertTrue(row.isEnabled, "a diagnostic in a project file should be openable")
        row.tap()

        // On a phone the editor had left the screen for the Problems tab;
        // it being back is the proof the tap navigated.
        XCTAssertTrue(editor.waitForExistence(timeout: 10), "tapping a diagnostic should show the editor")
        attachScreenshot(named: "08-diagnostic-opened")
    }

    /// The seam between editor and dock moves, and where it was put is where
    /// it stays. iPad only: the phone stacks its panes and has no dock.
    func testTheDockResizesAndRemembersItsHeight() throws {
        launch(section: .build)

        let handle = app.otherElements[AccessibilityIdentifier.dockResizeHandle]
        guard handle.waitForExistence(timeout: 10) else {
            throw XCTSkip("no dock on this layout; the phone stacks its panes")
        }
        // The dock's top edge is where its pane picker sits.
        let dockTop = app.buttons["pane.output"]
        XCTAssertTrue(dockTop.waitForExistence(timeout: 5), "the dock should show its picker")

        // The height is remembered between launches, so a simulator that ran
        // this before may already be at the ceiling, where an upward drag can
        // do nothing. Push it down first so there is room to grow into.
        let seat = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        seat.press(
            forDuration: 0.3,
            thenDragTo: seat.withOffset(CGVector(dx: 0, dy: 250)),
            withVelocity: .slow,
            thenHoldForDuration: 0.3
        )
        _ = handle.waitForExistence(timeout: 1)
        let before = dockTop.frame.minY

        // Slowly, with a hold at each end. The plain press-then-drag moves in
        // one jump with no events between, and a gesture that wants to see
        // the finger travel never gets to.
        let lift: CGFloat = 150
        let start = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        start.press(
            forDuration: 0.3,
            thenDragTo: start.withOffset(CGVector(dx: 0, dy: -lift)),
            withVelocity: .slow,
            thenHoldForDuration: 0.3
        )

        // Read once at once, then again until it stops moving: a frame taken
        // the instant the finger lifts can be the layout mid-way.
        let immediate = dockTop.frame.minY
        var after = immediate
        for _ in 0..<12 {
            _ = handle.waitForExistence(timeout: 0.25)
            let now = dockTop.frame.minY
            if now == after { break }
            after = now
        }
        print("DOCK before=\(before) immediate=\(immediate) settled=\(after) lift=\(lift) value=\(handle.value ?? "nil")")
        XCTAssertLessThan(after, before - lift + 40, "dragging the seam up should make the dock taller")
        attachScreenshot(named: "09-dock-resized")

        // Remembered: the height survives the app being relaunched.
        launch(section: .build)
        XCTAssertTrue(dockTop.waitForExistence(timeout: 10))
        XCTAssertEqual(
            dockTop.frame.minY, after, accuracy: 4,
            "the dock should come back at the height it was left at"
        )
    }

    /// The invariant, not a snapshot of one configuration: an action that needs
    /// the compiler is offered exactly when the compiler is there, and never
    /// offered as a button that can only fail.
    ///
    /// This has to be written as an invariant because both states are real. A
    /// checkout with `scripts/build_toolchain.sh` run has a compiler; a CI
    /// machine with no Go does not, and the app must be honest in both.
    func testBuildActionsAreOfferedExactlyWhenTheToolchainIsThere() {
        launch(section: .build)

        let run = app.buttons["phase.run"]
        XCTAssertTrue(run.waitForExistence(timeout: 10), "Run should always be on the bar")
        let isMissing = app.staticTexts["Toolchain missing"].exists

        for phase in ["format", "test", "run"] {
            let button = app.buttons["phase.\(phase)"]
            XCTAssertTrue(button.exists, "the \(phase) button should be present either way")
            XCTAssertEqual(
                button.isEnabled, !isMissing,
                "the \(phase) button should be enabled exactly when a toolchain is staged"
            )
        }
        XCTAssertTrue(
            app.buttons[AccessibilityIdentifier.projectMenu].exists,
            "compile-check lives in the project menu"
        )
        app.buttons[AccessibilityIdentifier.projectMenu].tap()
        let build = app.buttons["phase.build"]
        XCTAssertTrue(build.waitForExistence(timeout: 3), "compile-check should be in the project menu")
        XCTAssertEqual(build.isEnabled, !isMissing)

        // A working compiler is not news, and a phone has no line to spare for
        // it: the strip above the editor exists only when something is wrong or
        // something is happening.
        XCTAssertEqual(
            app.element(withIdentifier: AccessibilityIdentifier.toolchainBanner).exists,
            isMissing,
            "the status strip should appear only when there is something to say"
        )
    }

    /// Reachable on both layouts. iPad shows the tree beside the editor; iPhone
    /// has no room for it and puts it behind the Files control, so the test
    /// opens it the way a person on that device would rather than assuming the
    /// wide layout.
    // MARK: - Helpers

    private enum Section: String {
        case projects
        case build
        case learn
        case settings
    }

    /// Pushes the screen where a project actually begins.
    private func openNewProject() {
        let entry = app.buttons[AccessibilityIdentifier.newProject]
        XCTAssertTrue(entry.waitForExistence(timeout: 10), "the way in should be on the landing screen")
        entry.tap()
    }

    private func launch(section: Section) {
        app.launchArguments = ["-GopherForgeSection", section.rawValue]
        app.launch()
    }

    /// Compile-check is in the project ⋯ menu, not on the bar.
    private func tapCompileCheck() {
        let menu = app.buttons[AccessibilityIdentifier.projectMenu]
        XCTAssertTrue(menu.waitForExistence(timeout: 5), "the project menu should be on the bar")
        menu.tap()
        let build = app.buttons["phase.build"]
        XCTAssertTrue(build.waitForExistence(timeout: 3), "compile-check should be in the project menu")
        build.tap()
    }

    /// iPad shows the navigator beside the editor; iPhone keeps it behind the
    /// Files control. Open it whichever way this device offers.
    private func openNavigator() {
        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        guard !search.waitForExistence(timeout: 6) else { return }

        let files = app.buttons[AccessibilityIdentifier.filesToggle]
        XCTAssertTrue(
            files.waitForExistence(timeout: 5),
            "a layout with no visible navigator must offer a way to open one"
        )
        files.tap()
        // The drawer slides in; the tree is not there until it has.
        XCTAssertTrue(
            search.waitForExistence(timeout: 5),
            "opening the navigator should show its search field"
        )
    }

    private func clear(_ field: XCUIElement) {
        field.tap()
        let existing = (field.value as? String) ?? ""
        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: existing.count))
    }

    private func send(_ command: String, to field: XCUIElement) {
        field.tap()
        field.typeText(command + "\n")
    }

    private func attachScreenshot(named name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}

/// Mirrors the app's identifiers. UI tests cannot import the app target, so the
/// strings are duplicated here deliberately and kept in one place so a rename
/// breaks compilation in exactly one file.
enum AccessibilityIdentifier {
    static let welcomeCard = "projects.welcome"
    static let projectsExamples = "projects.examples"
    static let libraryEntry = "projects.library"
    static let projectDuplicateName = "library.duplicate.name"
    static let projectDuplicateCreate = "library.duplicate.create"
    static let newProject = "projects.new"
    static let newProjectCreate = "projects.new.create"
    static let exampleOpen = "example.open"
    static let outputSite = "output.site"
    static let packagesEntry = "projects.packages"
    static let openFromCloud = "projects.openCloud"
    static let addPackage = "package.add"
    static let githubImportEntry = "projects.github"
    static let editor = "workspace.editor"
    static let dockPicker = "workspace.dockPicker"
    static let toolchainBanner = "workspace.toolchainBanner"
    static let labScenarioPicker = "lab.scenarioPicker"
    static func labScenario(_ id: String) -> String { "lab.scenario.\(id)" }
    static let labRun = "lab.run"
    static let labTimeline = "lab.timeline"
    static let labPrediction = "lab.prediction"
    static let reviewEntry = "learn.review"
    static let labEntry = "learn.lab"
    static let settingsToolchainStatus = "settings.toolchainStatus"
    static let hideKeyboard = "editor.hideKeyboard"
    static let settingsAppearance = "settings.appearance"
    static let fileSearch = "files.search"
    static let filesToggle = "workspace.filesToggle"
    static let laptopProjectsBack = "laptop.projectsBack"
    static let projectMenu = "workspace.projectMenu"
    static let keepLibraryInCloud = "projects.keepInCloud"
    static let drillBoard = "drill.board"
    static let quizEntry = "unit.quiz"
    static let quizContinue = "quiz.continue"
    static let quizSummary = "quiz.summary"
    static let quizRestart = "quiz.restart"
    static let lessonCheck = "lesson.check"
    static let lessonComplete = "lesson.complete"
    static let lessonCompleted = "lesson.completed"
    static let lessonUncomplete = "lesson.uncomplete"
    static let lessonVerified = "lesson.verified"
    static let dockResizeHandle = "workspace.dockResize"
}
