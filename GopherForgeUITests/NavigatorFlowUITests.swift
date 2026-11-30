import UIKit
import XCTest

/// The file navigator: a column on iPad, a drawer on iPhone, and a search that
/// looks inside files as well as at their names.
///
/// Separate from the workspace's own flows because it answers a different
/// question — how you find the file you want — and because the workspace file
/// was long enough that adding to it made both harder to read.
final class NavigatorFlowUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    /// The navigator searches, by file name and by what is inside a file.
    ///
    /// Both halves matter: a name search that misses a content hit is only half
    /// a search, and a content hit that does not carry its line number is a
    /// result you still have to go and find.
    func testTheNavigatorSearchesNamesAndContents() {
        launch()
        openNavigator()

        let field = app.textFields[AccessibilityIdentifier.fileSearch]
        XCTAssertTrue(field.waitForExistence(timeout: 10), "the navigator should offer a search field")

        // A real project can have enough files to place Packages below the
        // viewport. SwiftUI's lazy list exposes its button after scrolling.
        let addPackage = app.buttons[AccessibilityIdentifier.addPackage]
        for _ in 0..<6 {
            if addPackage.exists && addPackage.isHittable { break }
            app.collectionViews.firstMatch.swipeUp(velocity: .slow)
        }
        XCTAssertTrue(
            addPackage.exists && addPackage.isHittable,
            "the navigator should offer to add a package without listing vendor files"
        )

        field.tap()
        field.typeText("go.mod")
        XCTAssertTrue(
            app.buttons.matching(
                NSPredicate(format: "identifier BEGINSWITH 'search.name:'")
            ).firstMatch.waitForExistence(timeout: 5),
            "searching a file name should find the file"
        )

        clear(field)
        field.typeText("func main")
        XCTAssertTrue(
            app.buttons.matching(
                NSPredicate(format: "identifier BEGINSWITH 'search.line:'")
            ).firstMatch.waitForExistence(timeout: 5),
            "searching a line of code should find the line"
        )
        attachScreenshot(named: "21-search")
    }

    func testCreateFolderAndFileFromTheNavigator() {
        launch()
        openNavigator()

        let add = app.buttons["files.add"]
        XCTAssertTrue(add.waitForExistence(timeout: 5))
        add.tap()
        let folderAction = app.buttons["files.newFolder"]
        XCTAssertTrue(folderAction.waitForExistence(timeout: 5))
        folderAction.tap()
        let name = app.alerts.textFields["Name"]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        name.tap()
        name.typeText("helpers")
        app.alerts.buttons["Create"].tap()

        add.tap()
        let fileAction = app.buttons["files.newFile"]
        XCTAssertTrue(fileAction.waitForExistence(timeout: 5))
        fileAction.tap()
        let fileName = app.alerts.textFields["Name"]
        XCTAssertTrue(fileName.waitForExistence(timeout: 5))
        fileName.tap()
        fileName.typeText("extra.go")
        app.alerts.buttons["Create"].tap()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 5))
        XCTAssertTrue((editor.value as? String ?? "").contains("package main"))
    }

    /// A file chosen while the terminal is showing still has to open in the
    /// editor. Leaving the pane where it was hid the file behind the console.
    func testChoosingAFileShowsTheCodeEvenFromTheTerminal() {
        launch()

        let terminal = app.buttons["pane.terminal"]
        if terminal.waitForExistence(timeout: 5) {
            XCTAssertTrue(app.selectWorkspacePane("terminal"))
        }

        openNavigator()
        let goMod = app.buttons["file.go.mod"]
        XCTAssertTrue(goMod.waitForExistence(timeout: 5), "go.mod should be listed in the tree")
        goMod.tap()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 5), "choosing a file should show the editor")
        XCTAssertTrue(
            (editor.value as? String ?? "").contains("module "),
            "the editor should hold the file that was chosen"
        )

        let code = app.buttons["pane.code"]
        if code.exists {
            XCTAssertTrue(code.isSelected, "the Code pane should become selected")
        }
    }

    func testFileTreeSwitchesTheOpenFile() {
        launch()

        openNavigator()
        let goMod = app.buttons["file.go.mod"]
        XCTAssertTrue(goMod.waitForExistence(timeout: 5), "go.mod should be listed in the tree")
        goMod.tap()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        let contents = editor.value as? String ?? ""
        XCTAssertTrue(contents.contains("module "), "selecting go.mod should show the module file")
        attachScreenshot(named: "05-gomod")
    }

    /// A narrow window uses a drawer, a book posture shows a visible tree,
    /// and a laptop posture overlays Files on the leading side.
    func testNavigatorOccupiesOnePlaceForTheWindow() {
        launch()

        let editor = app.textViews[AccessibilityIdentifier.editor]
        XCTAssertTrue(editor.waitForExistence(timeout: 10))

        let files = app.buttons[AccessibilityIdentifier.filesToggle]
        let laptopBack = app.buttons[AccessibilityIdentifier.laptopProjectsBack]
        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        let goMod = app.buttons["file.go.mod"]

        if search.waitForExistence(timeout: 3) {
            XCTAssertTrue(files.exists, "a visible tree must offer a way to collapse it")
            XCTAssertTrue(goMod.waitForExistence(timeout: 5))
            attachScreenshot(named: "navigator-wide-persistent")
            goMod.tap()
            XCTAssertTrue(search.exists, "choosing a file should leave the tree in place")
        } else if laptopBack.waitForExistence(timeout: 2) {
            XCTAssertTrue(files.exists, "Files belongs in the leading header")
            XCTAssertEqual(app.buttons.matching(identifier: AccessibilityIdentifier.filesToggle).count, 1)
            XCTAssertFalse(app.buttons["laptop.files"].exists, "there must be no duplicate lower Files pane")
            XCTAssertTrue(files.isHittable)
            XCTAssertGreaterThanOrEqual(files.frame.width, 44)
            XCTAssertGreaterThanOrEqual(files.frame.height, 44)
            files.tap()
            print("DUO_FILES_AFTER_TAP value=\(String(describing: files.value)) frame=\(files.frame)")
            XCTAssertTrue(search.waitForExistence(timeout: 5))
            XCTAssertLessThan(search.frame.minY, app.buttons["pane.more"].frame.minY,
                              "Files belongs beside the upper editor, not below the hinge")
            XCTAssertLessThan(search.frame.minX, app.windows.firstMatch.frame.midX)
            let handle = app.otherElements["workspace.navigatorResize"]
            XCTAssertTrue(handle.waitForExistence(timeout: 5))
            let before = handle.frame.midX
            let resizeStart = handle.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            resizeStart.press(forDuration: 0.25, thenDragTo: resizeStart.withOffset(CGVector(dx: 60, dy: 0)))
            XCTAssertGreaterThan(handle.frame.midX, before + 40, "the leading Duo Files pane must resize")
            attachScreenshot(named: "navigator-duo-leading-drawer")
            XCTAssertTrue(goMod.waitForExistence(timeout: 5))
            goMod.coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.5)).tap()
            XCTAssertTrue(search.waitForNonExistence(timeout: 5))
            XCTAssertTrue((editor.value as? String ?? "").contains("module "))
        } else {
            XCTAssertTrue(files.waitForExistence(timeout: 5))
            XCTAssertFalse(search.exists, "the drawer should start closed")

            let window = app.windows.firstMatch.frame
            let initialEditor = editor.frame
            XCTAssertLessThan(
                initialEditor.minX, window.width * 0.15,
                "a phantom file column must not push the editor sideways"
            )
            XCTAssertGreaterThan(initialEditor.width, window.width * 0.7)
            attachScreenshot(named: "navigator-iphone-code")

            files.tap()
            XCTAssertTrue(search.waitForExistence(timeout: 5), "Files should open the drawer")
            XCTAssertEqual(editor.frame.minX, initialEditor.minX, accuracy: 2)
            XCTAssertEqual(editor.frame.width, initialEditor.width, accuracy: 2)
            attachScreenshot(named: "navigator-iphone-files")

            XCTAssertTrue(goMod.waitForExistence(timeout: 5))
            // iOS 27 reports the whole sidebar cell as the button; its blank
            // trailing area does not activate the plain-style row.
            goMod.coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.5)).tap()
            XCTAssertTrue(search.waitForNonExistence(timeout: 5), "selecting a file should close the drawer")
            XCTAssertEqual(editor.frame.minX, initialEditor.minX, accuracy: 2)
        }
    }

    /// The SQLite template's database is in Files > Databases before the
    /// first run, opens in the browser, fills when the program runs, and
    /// New database puts another one beside it.
    func testSQLiteDatabasesLiveInTheFileNavigator() {
        app.launchArguments = ["-GopherForgeSection", "projects", "-GopherForgeEmptyLibrary"]
        app.launch()
        let newProject = app.buttons[AccessibilityIdentifier.newProject]
        XCTAssertTrue(newProject.waitForExistence(timeout: 30))
        newProject.tap()
        // The list is lazy: the SQLite template, near the end, exists only
        // once it has been scrolled to.
        let template = app.buttons["template.sqlite-app"]
        XCTAssertTrue(app.buttons["template.cli"].waitForExistence(timeout: 10))
        // Above the floating tab bar, which would otherwise take the tap.
        let limit = app.windows.firstMatch.frame.height * 0.7
        for _ in 0..<12 where !(template.exists && template.isHittable && template.frame.maxY < limit) {
            app.collectionViews.firstMatch.swipeUp(velocity: .slow)
        }
        XCTAssertTrue(template.exists, "the SQLite app template should be offered")
        template.tap()
        let create = app.buttons[AccessibilityIdentifier.newProjectCreate]
        if !create.waitForExistence(timeout: 5) {
            // A tap that lands while the list is still settling is dropped.
            template.tap()
        }
        XCTAssertTrue(create.waitForExistence(timeout: 5), "the template should open its name screen")
        create.tap()
        XCTAssertTrue(app.textViews[AccessibilityIdentifier.editor].waitForExistence(timeout: 15))

        openNavigator()
        let tasks = reveal(app.buttons["files.database.tasks.db"])
        XCTAssertTrue(tasks.exists, "the template's database should be in Files before the first run")
        attachScreenshot(named: "sqlite-01-files-databases")
        tasks.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).tap()
        XCTAssertTrue(app.staticTexts["Empty database"].waitForExistence(timeout: 10), "tasks.db should open empty")
        app.buttons["Done"].tap()
        closeNavigatorIfDrawer()

        let run = app.buttons["phase.run"]
        XCTAssertTrue(run.waitForExistence(timeout: 10))
        run.tap()
        let ran = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'run 1 time(s)'")).firstMatch
        XCTAssertTrue(ran.waitForExistence(timeout: 300), "the template should run and write tasks.db")
        attachScreenshot(named: "sqlite-02-run")

        openNavigator()
        reveal(app.buttons["files.database.tasks.db"]).coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).tap()
        XCTAssertTrue(app.descendants(matching: .any)["database.object.tasks"].firstMatch.waitForExistence(timeout: 10),
                      "after Run the browser should list the program's tasks table")
        attachScreenshot(named: "sqlite-03-browser")
        app.buttons["Done"].tap()

        let add = app.buttons["files.add"]
        XCTAssertTrue(add.waitForExistence(timeout: 5))
        add.tap()
        let newDatabase = app.buttons["files.newDatabase"]
        XCTAssertTrue(newDatabase.waitForExistence(timeout: 5), "Add should offer New database")
        newDatabase.tap()
        XCTAssertTrue(app.alerts.textFields["Name"].waitForExistence(timeout: 5))
        app.alerts.buttons["Create"].tap()
        XCTAssertTrue(app.staticTexts["Empty database"].waitForExistence(timeout: 10), "the new database should open")
        app.buttons["Done"].tap()
        XCTAssertTrue(reveal(app.buttons["files.database.app.db"]).exists, "app.db should be listed beside tasks.db")
        attachScreenshot(named: "sqlite-04-new-database")
    }

    @discardableResult
    private func reveal(_ element: XCUIElement) -> XCUIElement {
        _ = element.waitForExistence(timeout: 5)
        for _ in 0..<6 where !(element.exists && element.isHittable) {
            app.collectionViews.firstMatch.swipeUp(velocity: .slow)
        }
        return element
    }

    /// On iPhone the navigator is a drawer over the editor; choosing a file
    /// closes it. A wide window keeps it as a column.
    private func closeNavigatorIfDrawer() {
        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        let files = app.buttons[AccessibilityIdentifier.filesToggle]
        guard search.exists, files.exists else { return }
        for _ in 0..<6 where !app.buttons["file.main.go"].isHittable {
            app.collectionViews.firstMatch.swipeDown(velocity: .slow)
        }
        app.buttons["file.main.go"].coordinate(withNormalizedOffset: CGVector(dx: 0.2, dy: 0.5)).tap()
        _ = search.waitForNonExistence(timeout: 5)
    }

    private func launch() {
        app.launchArguments = ["-GopherForgeSection", "build"]
        app.launch()
    }

    /// The navigator may be a visible column or a drawer in a narrow window.
    private func openNavigator() {
        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        guard !search.waitForExistence(timeout: 6) else { return }

        let files = app.buttons[AccessibilityIdentifier.filesToggle]
        XCTAssertTrue(
            files.waitForExistence(timeout: 5),
            "a layout with no visible navigator must offer a way to open one"
        )
        files.tap()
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

    private func attachScreenshot(named name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
