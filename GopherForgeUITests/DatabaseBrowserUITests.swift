import XCTest

/// The database browser end to end: a schema with keys made in the SQL
/// console, rows edited in the grid, the relationship diagram, search, and a
/// table's keys and indexes.
final class DatabaseBrowserUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
    }

    override func tearDownWithError() throws {
        app = nil
    }

    func testBrowserEditsSearchesAndDrawsRelationships() {
        openNewDatabase()

        // A schema with a foreign key and an index, typed into the console.
        app.buttons["SQL"].tap()
        let sql = app.textViews["database.sql"]
        XCTAssertTrue(sql.waitForExistence(timeout: 5))
        // Below the last line puts the caret at the end of the sample query.
        sql.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.9)).tap()
        sql.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 60))
        sql.typeText("""
        CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);
        CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER NOT NULL REFERENCES authors(id), title TEXT, year INTEGER);
        CREATE TABLE reviews (id INTEGER PRIMARY KEY, book_id INTEGER REFERENCES books(id), stars INTEGER);
        INSERT INTO authors (name) VALUES ('Ada'), ('Grace');
        INSERT INTO books (author_id, title, year) VALUES (1, 'Notes', 1843), (2, 'COBOL', 1959);
        INSERT INTO reviews (book_id, stars) VALUES (1, 5);
        -- authors and their books
        SELECT a.name, b.title FROM books AS b JOIN authors AS a ON a.id = b.author_id WHERE b.year > 1800;
        """)
        app.buttons["database.run"].tap()
        XCTAssertTrue(app.staticTexts["2 rows"].waitForExistence(timeout: 10), "the join should return both books")
        attach("db-01-sql-highlighted")

        app.buttons["Diagram"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["database.diagram.table.books"].firstMatch.waitForExistence(timeout: 5))
        attach("db-02-diagram")

        app.buttons["Tables"].tap()
        let books = app.descendants(matching: .any)["database.object.books"].firstMatch
        XCTAssertTrue(books.waitForExistence(timeout: 5))
        attach("db-03-tables")
        books.tap()
        let row = app.buttons["database.row.0"]
        XCTAssertTrue(row.waitForExistence(timeout: 5))
        attach("db-04-grid")
        row.tap()
        let title = app.textFields["database.field.title"]
        XCTAssertTrue(title.waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["database.choose.author_id"].waitForExistence(timeout: 5),
                      "a foreign key column offers the parent's rows")
        // A double tap selects the word, and typing replaces it.
        title.doubleTap()
        title.typeText("Notes (2nd ed.)")
        attach("db-05-row-editor")
        app.buttons["database.saveRow"].tap()
        attach("db-05b-saved")
        XCTAssertTrue(app.buttons.containing(NSPredicate(format: "label CONTAINS 'Notes (2nd ed.)'")).firstMatch.waitForExistence(timeout: 5),
                      "the edited title should be in the grid")

        let tableSearch = app.textFields["database.tableSearch"]
        tableSearch.tap()
        tableSearch.typeText("cob")
        XCTAssertTrue(app.staticTexts["1–1 of 1 matching"].waitForExistence(timeout: 5))
        attach("db-06-filtered")

        app.buttons["More"].tap()
        app.buttons["Structure, keys and indexes"].tap()
        XCTAssertTrue(app.staticTexts["Keys"].waitForExistence(timeout: 5))
        attach("db-07-structure")
        app.buttons["database.structure.add"].tap()
        app.buttons["New index"].tap()
        app.buttons["database.indexColumn.year"].tap()
        app.buttons["database.createIndex"].tap()
        // The Indexes section is below Columns and Keys in a lazy list.
        let created = app.staticTexts["idx_books_year"]
        for _ in 0..<4 where !created.exists { app.swipeUp(velocity: .slow) }
        XCTAssertTrue(created.waitForExistence(timeout: 5), "the new index should be listed")
        attach("db-08-index")

        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons["Search"].tap()
        let field = app.textFields["database.search"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("author")
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'author_id'")).firstMatch.waitForExistence(timeout: 5))
        attach("db-09-schema-search")
        app.buttons["Data"].tap()
        field.tap()
        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 6) + "grace")
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'rowid 2'")).firstMatch.waitForExistence(timeout: 5))
        attach("db-10-data-search")
    }

    /// Tables designed column by column, each with its own type, then a
    /// relationship drawn in the diagram, edited, deleted, and a column
    /// given another type: every change after the first rebuilds a table.
    func testDesignTablesAndEditRelationshipsInTheDiagram() {
        openNewDatabase()
        app.buttons["database.emptyNewTable"].tap()
        design("authors", columns: [("name", "TEXT", true)])
        XCTAssertTrue(app.navigationBars["authors"].waitForExistence(timeout: 5), "the new table opens")
        back()

        app.buttons["database.newTable"].tap()
        design("books", columns: [("title", "TEXT", true), ("year", "INTEGER", false), ("author_id", "INTEGER", false)])
        back()

        app.buttons["Diagram"].tap()
        let count = app.staticTexts["database.diagram.count"]
        XCTAssertTrue(count.waitForExistence(timeout: 5))
        XCTAssertTrue(count.label.contains("0 links"), count.label)
        attach("design-01-two-tables")
        app.buttons["database.diagram.linkMode"].tap()
        XCTAssertTrue(app.staticTexts["database.diagram.linkHint"].waitForExistence(timeout: 3))
        app.descendants(matching: .any)["database.diagram.column.books.author_id"].firstMatch.tap()
        attach("design-02-link-from-column")
        app.descendants(matching: .any)["database.diagram.column.authors.id"].firstMatch.tap()
        let save = app.buttons["database.saveRelationship"]
        XCTAssertTrue(save.waitForExistence(timeout: 5), "the editor opens with both ends filled in")
        attach("design-03a-relationship-editor")
        let rule = app.buttons["database.relationship.onDelete"]
        for _ in 0..<4 where !rule.isHittable { app.swipeUp(velocity: .slow) }
        choose("CASCADE", in: rule)
        attach("design-03-relationship-editor")
        save.tap()
        XCTAssertTrue(waitFor(count, toContain: "1 link"), count.label)
        attach("design-04-linked")

        // The link is listed under the table and opens its editor again.
        app.descendants(matching: .any)["database.diagram.column.books.title"].firstMatch.tap()
        let link = app.buttons["database.diagram.link.books.author_id"]
        XCTAssertTrue(link.waitForExistence(timeout: 5))
        XCTAssertTrue(link.label.contains("CASCADE"), link.label)
        attach("design-05-inspector")
        link.tap()
        XCTAssertTrue(app.buttons["database.saveRelationship"].waitForExistence(timeout: 5))
        // At the bottom of a lazy form: it exists once scrolled to.
        let delete = app.buttons["database.deleteRelationship"]
        for _ in 0..<5 where !delete.exists || !delete.isHittable { app.swipeUp(velocity: .slow) }
        XCTAssertTrue(delete.waitForExistence(timeout: 5))
        delete.tap()
        app.buttons["Delete relationship"].firstMatch.tap()
        XCTAssertTrue(waitFor(count, toContain: "0 links"), count.label)

        // A column changes type: books is rebuilt and keeps its definition.
        app.buttons["Structure"].firstMatch.tap()
        let year = app.buttons["database.column.year"]
        XCTAssertTrue(year.waitForExistence(timeout: 5))
        year.tap()
        choose("TEXT", in: app.buttons["database.column.type"])
        attach("design-06-retype")
        app.buttons["database.editColumn.save"].tap()
        XCTAssertTrue(app.buttons.containing(NSPredicate(format: "label CONTAINS 'year' AND label CONTAINS 'TEXT'")).firstMatch
            .waitForExistence(timeout: 5), "year is TEXT now")
        attach("design-07-structure")
    }

    // MARK: - Helpers

    private func openNewDatabase() {
        app.launchArguments = ["-GopherForgeSection", "projects", "-GopherForgeEmptyLibrary"]
        app.launch()
        let newProject = app.buttons[AccessibilityIdentifier.newProject]
        XCTAssertTrue(newProject.waitForExistence(timeout: 30))
        newProject.tap()
        let template = app.buttons["template.cli"]
        XCTAssertTrue(template.waitForExistence(timeout: 10))
        template.tap()
        let create = app.buttons[AccessibilityIdentifier.newProjectCreate]
        if !create.waitForExistence(timeout: 5) { template.tap() }
        XCTAssertTrue(create.waitForExistence(timeout: 5))
        create.tap()
        XCTAssertTrue(app.textViews[AccessibilityIdentifier.editor].waitForExistence(timeout: 15))

        let search = app.textFields[AccessibilityIdentifier.fileSearch]
        if !search.waitForExistence(timeout: 6) {
            app.buttons[AccessibilityIdentifier.filesToggle].tap()
            XCTAssertTrue(search.waitForExistence(timeout: 5))
        }
        app.buttons["files.add"].tap()
        app.buttons["files.newDatabase"].tap()
        XCTAssertTrue(app.alerts.textFields["Name"].waitForExistence(timeout: 5))
        app.alerts.buttons["Create"].tap()
        XCTAssertTrue(app.staticTexts["Empty database"].waitForExistence(timeout: 10))
    }

    /// Fills in the table designer: a name, and columns after the id it
    /// starts with, each with its type and NOT NULL.
    private func design(_ table: String, columns: [(name: String, type: String, notNull: Bool)]) {
        let name = app.textFields["database.newTable.name"]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        name.tap()
        name.typeText(table)
        for column in columns {
            app.buttons["database.newTable.addColumn"].tap()
            let field = app.textFields["database.draftColumn.name"]
            XCTAssertTrue(field.waitForExistence(timeout: 5))
            field.typeText(column.name)
            if column.type != "TEXT" {
                choose(column.type, in: app.buttons["database.column.type"])
            }
            if column.notNull {
                // The switch itself, at the row's trailing edge; the label does not toggle it.
                app.switches["database.draftColumn.notNull"].firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.94, dy: 0.5)).tap()
            }
            if table == "books", column.name == "author_id" { attach("design-00-column-\(column.name)") }
            back()
        }
        attach("design-00-new-\(table)")
        let create = app.buttons["database.createTable"]
        XCTAssertTrue(create.isEnabled)
        create.tap()
        XCTAssertFalse(create.waitForExistence(timeout: 2), "the designer closes once the table exists")
    }

    /// The Back button of the screen on top; several navigation bars are on
    /// screen at once (the project, the browser sheet and its pushes).
    private func back() {
        let button = app.buttons.matching(identifier: "BackButton").firstMatch
        XCTAssertTrue(button.waitForExistence(timeout: 5))
        button.tap()
    }

    /// Picks an option of a menu picker in a form. The menu opens from the
    /// value at the row's trailing edge, not from its label.
    private func choose(_ option: String, in picker: XCUIElement) {
        XCTAssertTrue(picker.waitForExistence(timeout: 5))
        picker.coordinate(withNormalizedOffset: CGVector(dx: 0.92, dy: 0.5)).tap()
        let item = app.buttons[option].firstMatch
        XCTAssertTrue(item.waitForExistence(timeout: 5), "\(option) is offered")
        item.tap()
    }

    private func waitFor(_ element: XCUIElement, toContain text: String, timeout: TimeInterval = 10) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline {
            if element.label.contains(text) { return true }
            RunLoop.current.run(until: Date().addingTimeInterval(0.25))
        }
        return element.label.contains(text)
    }

    private func attach(_ name: String) {
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
