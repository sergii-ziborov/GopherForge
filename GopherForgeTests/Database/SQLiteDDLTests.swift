import XCTest
@testable import GopherForge

/// Designing tables: CREATE TABLE from a draft, editing an existing
/// definition, and rebuilding a table so a foreign key or a type can change.
final class SQLiteDDLTests: XCTestCase {
    private var root: URL!
    private var db: SQLiteConnection!

    override func setUpWithError() throws {
        root = FileManager.default.temporaryDirectory.appending(path: "ddl-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        db = try SQLiteConnection(path: SQLiteConnection.hostPath(of: root.appending(path: "library.db")))
        _ = try db.execute("PRAGMA foreign_keys = ON")
        _ = try db.executeScript("""
        CREATE TABLE authors (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
        CREATE TABLE books (
          id INTEGER PRIMARY KEY AUTOINCREMENT, -- the key, with a comma, in a comment
          author_id INTEGER,
          title TEXT NOT NULL DEFAULT 'Untitled, draft' CHECK (length(title) > 0),
          price NUMERIC(10, 2),
          title_upper TEXT GENERATED ALWAYS AS (upper(title)) VIRTUAL
        );
        CREATE INDEX idx_books_title ON books (title);
        CREATE TRIGGER books_touch AFTER UPDATE ON books BEGIN SELECT 1; END;
        CREATE VIEW cheap_books AS SELECT title FROM books WHERE price < 10;
        INSERT INTO authors (name) VALUES ('Ada'), ('Grace'), ('Barbara');
        DELETE FROM authors WHERE name = 'Barbara';
        INSERT INTO books (author_id, title, price) VALUES (1, 'Notes', 5), (2, 'COBOL', 12.5), (NULL, 'Anonymous', 3);
        DELETE FROM books WHERE title = 'Anonymous';
        """)
    }

    override func tearDownWithError() throws {
        db.close()
        try? FileManager.default.removeItem(at: root)
    }

    private func table(_ name: String) throws -> SQLiteSchema.Table {
        try XCTUnwrap(SQLiteSchema.load(from: db).table(named: name))
    }

    func testDefinitionSplitsElementsWithoutBreakingStringsParenthesesOrComments() throws {
        let definition = try XCTUnwrap(TableDefinition(sql: try table("books").sql))
        XCTAssertEqual(definition.elements.count, 5)
        XCTAssertEqual(definition.elements[0], "id INTEGER PRIMARY KEY AUTOINCREMENT", "the comment is dropped")
        XCTAssertEqual(definition.elements[2], "title TEXT NOT NULL DEFAULT 'Untitled, draft' CHECK (length(title) > 0)")
        XCTAssertEqual(definition.type(ofColumn: "price"), "NUMERIC(10, 2)")
        XCTAssertEqual(definition.type(ofColumn: "title_upper"), "TEXT")
        XCTAssertNil(TableDefinition(sql: "CREATE TABLE copy AS SELECT * FROM books"))

        let strict = try XCTUnwrap(TableDefinition(sql: "CREATE TABLE \"odd \"\"name\"\"\" ([a b] INT, \"c\" TEXT) STRICT, WITHOUT ROWID;"))
        XCTAssertEqual(strict.options, "STRICT, WITHOUT ROWID")
        XCTAssertEqual(TableDefinition.columnName(of: strict.elements[0]), "a b")
        XCTAssertEqual(strict.sql(named: "t"), "CREATE TABLE \"t\" (\n  [a b] INT,\n  \"c\" TEXT\n) STRICT, WITHOUT ROWID")
    }

    func testForeignKeysAreRemovedWhereverTheyAreWritten() throws {
        var columnLevel = try XCTUnwrap(TableDefinition(sql: """
        CREATE TABLE t (
          a INTEGER CONSTRAINT fk_a REFERENCES "p" (id) ON DELETE SET NULL ON UPDATE NO ACTION DEFERRABLE INITIALLY DEFERRED NOT NULL,
          b TEXT REFERENCES p MATCH SIMPLE,
          CONSTRAINT pair FOREIGN KEY (b, a) REFERENCES q (x, y) ON DELETE CASCADE
        )
        """))
        XCTAssertTrue(columnLevel.removeForeignKey(from: ["a"], to: "P"))
        XCTAssertEqual(columnLevel.elements[0], "a INTEGER NOT NULL")
        XCTAssertTrue(columnLevel.removeForeignKey(from: ["b"], to: "p"))
        XCTAssertEqual(columnLevel.elements[1], "b TEXT")
        XCTAssertTrue(columnLevel.removeForeignKey(from: ["b", "a"], to: "q"))
        XCTAssertEqual(columnLevel.elements.count, 2)
        XCTAssertFalse(columnLevel.removeForeignKey(from: ["a"], to: "p"), "nothing left to remove")

        var typed = try XCTUnwrap(TableDefinition(sql: "CREATE TABLE t (a, b VARCHAR(20) NOT NULL)"))
        typed.setType("INTEGER", ofColumn: "a")
        typed.setType("TEXT", ofColumn: "B")
        XCTAssertEqual(typed.elements, ["a INTEGER", "b TEXT NOT NULL"])
    }

    func testDraftWritesEachColumnWithItsOwnTypeAndConstraints() {
        var draft = TableDraft()
        draft.name = "loans"
        draft.columns[0].autoIncrement = true
        draft.columns += [
            .init(name: "book_id", type: "INTEGER", notNull: true,
                  reference: .init(table: "books", column: "id", onDelete: .cascade)),
            .init(name: "due", type: "DATE", defaultValue: "CURRENT_DATE"),
            .init(name: "returned", type: "BOOLEAN", notNull: true, defaultValue: "false"),
            .init(name: "fee", type: "REAL", defaultValue: "0.5"),
            .init(name: "note", type: "TEXT", unique: true, defaultValue: "it's new"),
        ]
        XCTAssertEqual(draft.problems, [])
        XCTAssertEqual(draft.sql, """
        CREATE TABLE "loans" (
          "id" INTEGER PRIMARY KEY AUTOINCREMENT,
          "book_id" INTEGER NOT NULL REFERENCES "books" ("id") ON DELETE CASCADE,
          "due" DATE DEFAULT CURRENT_DATE,
          "returned" BOOLEAN NOT NULL DEFAULT FALSE,
          "fee" REAL DEFAULT 0.5,
          "note" TEXT UNIQUE DEFAULT 'it''s new'
        )
        """)
        XCTAssertNoThrow(try db.execute(draft.sql))

        var pair = TableDraft(name: "tags", columns: [
            .init(name: "book", type: "INTEGER", primaryKey: true), .init(name: "tag", type: "TEXT", primaryKey: true),
        ], strict: true, withoutRowID: true)
        XCTAssertEqual(pair.sql, """
        CREATE TABLE "tags" (
          "book" INTEGER,
          "tag" TEXT,
          PRIMARY KEY ("book", "tag")
        ) STRICT, WITHOUT ROWID
        """)
        pair.columns[1].type = "DATE"
        pair.columns[0].autoIncrement = true
        XCTAssertEqual(pair.problems.count, 2, pair.problems.joined(separator: "\n"))
        XCTAssertEqual(TableDraft(name: "", columns: [.init(name: "a"), .init(name: "A")]).problems,
                       ["Name the table.", "Two columns are named A."])
    }

    func testRebuildAddsAForeignKeyAndKeepsRowsIndexesTriggersViewsAndTheCounter() throws {
        let books = try table("books")
        var definition = try XCTUnwrap(TableDefinition(sql: books.sql))
        definition.addForeignKey(columns: ["author_id"], parent: "authors", parentColumns: ["id"], onDelete: .cascade)
        try SQLiteRebuild.rebuild(books, as: definition, in: db, checkForeignKeys: true)

        let rebuilt = try table("books")
        XCTAssertEqual(rebuilt.foreignKeys, [.init(from: ["author_id"], table: "authors", to: ["id"], onUpdate: "NO ACTION", onDelete: "CASCADE")])
        XCTAssertEqual(try db.execute("SELECT id, title, title_upper FROM books ORDER BY id").rows,
                       [[.integer(1), .text("Notes"), .text("NOTES")], [.integer(2), .text("COBOL"), .text("COBOL")]])
        XCTAssertEqual(rebuilt.indexes.map(\.name), ["idx_books_title"])
        XCTAssertEqual(try SQLiteSchema.load(from: db).triggers.map(\.name), ["books_touch"])
        XCTAssertEqual(try db.execute("SELECT count(*) FROM cheap_books").rows, [[.integer(1)]], "the view still reads the table")
        XCTAssertEqual(try db.execute("PRAGMA foreign_keys").rows, [[.integer(1)]], "enforcement is back on")
        XCTAssertEqual(try db.execute("SELECT count(*) FROM sqlite_schema WHERE name LIKE 'gopherforge_rebuild%'").rows, [[.integer(0)]])
        // The deleted third book's id stays used.
        _ = try db.execute("INSERT INTO books (author_id, title) VALUES (1, 'Sketches')")
        XCTAssertEqual(try db.execute("SELECT max(id) FROM books").rows, [[.integer(4)]])
        // The new key works: deleting an author takes their books along.
        _ = try db.execute("DELETE FROM authors WHERE id = 1")
        XCTAssertEqual(try db.execute("SELECT title FROM books").rows, [[.text("COBOL")]])

        var removed = try XCTUnwrap(TableDefinition(sql: try table("books").sql))
        XCTAssertTrue(removed.removeForeignKey(from: ["author_id"], to: "authors"))
        try SQLiteRebuild.rebuild(try table("books"), as: removed, in: db, checkForeignKeys: true)
        XCTAssertEqual(try table("books").foreignKeys, [])
    }

    func testRebuildIsUndoneWhenRowsWouldBreakTheNewKeyOrType() throws {
        _ = try db.execute("UPDATE books SET author_id = 99 WHERE id = 2")
        let books = try table("books")
        var definition = try XCTUnwrap(TableDefinition(sql: books.sql))
        definition.addForeignKey(columns: ["author_id"], parent: "authors", parentColumns: ["id"])
        XCTAssertThrowsError(try SQLiteRebuild.rebuild(books, as: definition, in: db, checkForeignKeys: true)) { error in
            XCTAssertTrue(error.localizedDescription.contains("1 row of books"), error.localizedDescription)
        }
        XCTAssertEqual(try table("books").foreignKeys, [], "nothing changed")
        XCTAssertEqual(try db.execute("SELECT count(*) FROM books").rows, [[.integer(2)]])
        XCTAssertEqual(try db.execute("PRAGMA foreign_keys").rows, [[.integer(1)]])

        // Not enforced: the key is added and the orphan stays for repair.
        try SQLiteRebuild.rebuild(books, as: definition, in: db, checkForeignKeys: false)
        XCTAssertEqual(try table("books").foreignKeys.count, 1)

        // A STRICT column refuses text that is not a number; the rebuild is undone.
        _ = try db.execute("CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT) STRICT")
        _ = try db.execute("INSERT INTO notes (body) VALUES ('hello')")
        var notes = try XCTUnwrap(TableDefinition(sql: try table("notes").sql))
        notes.setType("INTEGER", ofColumn: "body")
        XCTAssertThrowsError(try SQLiteRebuild.rebuild(try table("notes"), as: notes, in: db, checkForeignKeys: true))
        XCTAssertEqual(try table("notes").column(named: "body")?.type, "TEXT")
        notes.setType("ANY", ofColumn: "body")
        try SQLiteRebuild.rebuild(try table("notes"), as: notes, in: db, checkForeignKeys: true)
        XCTAssertEqual(try table("notes").column(named: "body")?.type, "ANY")
    }

    func testRebuildRefusesInsideAnOpenTransaction() throws {
        _ = try db.execute("BEGIN")
        let books = try table("books")
        XCTAssertThrowsError(try SQLiteRebuild.rebuild(books, as: try XCTUnwrap(TableDefinition(sql: books.sql)), in: db,
                                                       checkForeignKeys: true))
        _ = try db.execute("ROLLBACK")
    }

    func testReferenceableColumnsAreKeysAndUniqueColumns() throws {
        XCTAssertEqual(try table("authors").referenceableColumns, ["id", "name"])
        XCTAssertEqual(try table("books").referenceableColumns, ["id"], "a plain index is not enough")
    }
}
