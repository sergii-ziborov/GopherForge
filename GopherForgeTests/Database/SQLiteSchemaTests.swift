import XCTest
@testable import GopherForge

/// The browser's model of a database: schema, filters, edits, keys, indexes and search.
final class SQLiteSchemaTests: XCTestCase {
    private var root: URL!
    private var db: SQLiteConnection!

    override func setUpWithError() throws {
        root = FileManager.default.temporaryDirectory.appending(path: "schema-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        db = try SQLiteConnection(path: SQLiteConnection.hostPath(of: root.appending(path: "shop.db")))
        _ = try db.execute("PRAGMA foreign_keys = ON")
        _ = try db.executeScript("""
        CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, email TEXT, created TEXT DEFAULT (datetime('now')));
        CREATE TABLE orders (
          id INTEGER PRIMARY KEY,
          customer_id INTEGER NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
          total REAL NOT NULL,
          note TEXT,
          total_cents INTEGER GENERATED ALWAYS AS (CAST(total * 100 AS INTEGER)) VIRTUAL
        ) STRICT;
        CREATE INDEX idx_orders_customer ON orders (customer_id, total DESC);
        CREATE TABLE tags (code TEXT PRIMARY KEY, label TEXT) WITHOUT ROWID;
        CREATE TABLE employees (id INTEGER PRIMARY KEY, manager_id INTEGER REFERENCES employees);
        CREATE TABLE settings (key TEXT, value BLOB);
        CREATE VIRTUAL TABLE notes USING fts5(body);
        CREATE VIEW big_orders AS SELECT * FROM orders WHERE total > 100;
        CREATE TRIGGER orders_note AFTER INSERT ON orders BEGIN SELECT 1; END;
        INSERT INTO customers (name, email) VALUES ('Ada', 'ada@example.com'), ('Grace', 'grace@example.com'), ('50% off_shop', NULL);
        INSERT INTO orders (customer_id, total, note) VALUES (1, 12.5, 'first'), (1, 150, 'big one'), (2, 99.99, NULL);
        INSERT INTO tags VALUES ('go', 'Gopher'), ('db', 'Database');
        INSERT INTO settings VALUES ('logo', x'89504e47'), ('mode', 'dark');
        INSERT INTO notes (body) VALUES ('ada wrote the first program');
        """)
    }

    override func tearDownWithError() throws {
        db.close()
        try? FileManager.default.removeItem(at: root)
    }

    func testSchemaReadsColumnsKeysIndexesAndHidesInternalTables() throws {
        let schema = try SQLiteSchema.load(from: db)
        XCTAssertEqual(schema.tables.map(\.name), ["customers", "employees", "notes", "orders", "settings", "tags", "big_orders"])
        let orders = try XCTUnwrap(schema.table(named: "orders"))
        XCTAssertTrue(orders.strict)
        XCTAssertEqual(orders.rowCount, 3)
        XCTAssertEqual(orders.primaryKey, ["id"])
        XCTAssertEqual(orders.foreignKeys, [.init(from: ["customer_id"], table: "customers", to: ["id"], onUpdate: "NO ACTION", onDelete: "CASCADE")])
        XCTAssertEqual(orders.indexes.map(\.name), ["idx_orders_customer"])
        XCTAssertEqual(orders.indexes.first?.columns, ["customer_id", "total DESC"])
        XCTAssertTrue(try XCTUnwrap(orders.column(named: "total_cents")).generated)
        XCTAssertEqual(orders.column(named: "total")?.affinity, .real)

        let customers = try XCTUnwrap(schema.table(named: "customers"))
        XCTAssertEqual(customers.indexes.map(\.origin), ["u"], "UNIQUE(name) is an automatic index")
        XCTAssertNotNil(customers.column(named: "created")?.defaultValue)
        // An implicit reference resolves to the parent's primary key.
        XCTAssertEqual(schema.table(named: "employees")?.foreignKeys.first?.to, ["id"])

        let tags = try XCTUnwrap(schema.table(named: "tags"))
        XCTAssertTrue(tags.withoutRowID)
        XCTAssertNil(tags.rowIDAlias)
        XCTAssertTrue(tags.isEditable, "WITHOUT ROWID rows are addressed by their primary key")
        XCTAssertEqual(schema.table(named: "notes")?.kind, .virtual)
        XCTAssertFalse(schema.tables.contains { $0.name.hasPrefix("notes_") }, "FTS5 shadow tables are internal")
        XCTAssertEqual(schema.table(named: "big_orders")?.kind, .view)
        XCTAssertFalse(try XCTUnwrap(schema.table(named: "big_orders")).isEditable)
        XCTAssertEqual(schema.triggers.map(\.name), ["orders_note"])
        XCTAssertEqual(SQLiteSchema.Affinity(declaredType: "VARCHAR(20)"), .text)
        XCTAssertEqual(SQLiteSchema.Affinity(declaredType: "DECIMAL(10,2)"), .numeric)
        XCTAssertEqual(SQLiteSchema.Affinity(declaredType: ""), .blob)
    }

    func testFiltersSearchAndSortRunAsBoundParameters() throws {
        let schema = try SQLiteSchema.load(from: db)
        let customers = try XCTUnwrap(schema.table(named: "customers"))
        func names(_ query: TableQuery) throws -> [String] {
            let select = query.select(from: customers, limit: 100, offset: 0)
            let result = try db.executeScript(select.sql, arguments: select.arguments).last!
            XCTAssertEqual(result.columns.first, TableQuery.rowIDColumn)
            let name = try XCTUnwrap(result.columns.firstIndex(of: "name"))
            return result.rows.map { $0[name].display }
        }
        var query = TableQuery()
        query.filters = [.init(column: "name", op: .contains, value: "%")]
        XCTAssertEqual(try names(query), ["50% off_shop"], "% in a filter is a literal percent sign")
        query.filters = [.init(column: "email", op: .isNull)]
        XCTAssertEqual(try names(query), ["50% off_shop"])
        query.filters = [.init(column: "id", op: .greaterOrEqual, value: "2"), .init(column: "name", op: .startsWith, value: "a")]
        XCTAssertEqual(try names(query), [])
        query.matchAll = false
        XCTAssertEqual(try names(query), ["Ada", "Grace", "50% off_shop"])
        query = TableQuery(search: "EXAMPLE.com", sortColumn: "name", ascending: false)
        XCTAssertEqual(try names(query), ["Grace", "Ada"], "search is case-insensitive and spans columns")
        let counted = query.count(in: customers)
        XCTAssertEqual(try db.executeScript(counted.sql, arguments: counted.arguments).last?.rows.first?.first, .integer(2))

        query = TableQuery(filters: [.init(column: "name", op: .equals, value: "O'Brien")])
        XCTAssertEqual(query.display(for: customers), "SELECT * FROM \"customers\" WHERE (\"name\" = 'O''Brien') ORDER BY rowid LIMIT 100 OFFSET 0;")
        query = TableQuery(filters: [.init(column: "name", op: .equals, value: ":q")], search: "x")
        XCTAssertTrue(query.display(for: customers).contains("\"name\" = ':q'"), "a value that looks like a parameter stays a value")
    }

    func testRowsAreInsertedUpdatedAndDeletedByRowIDOrPrimaryKey() throws {
        var schema = try SQLiteSchema.load(from: db)
        let customers = try XCTUnwrap(schema.table(named: "customers"))
        let insert = SQLiteEdit.insert(customers, values: [("name", .text("Linus")), ("email", .null)])
        let inserted = try db.executeScript(insert.sql, arguments: insert.arguments).last!
        let id = inserted.lastInsertRowID
        let update = try XCTUnwrap(SQLiteEdit.update(customers, key: .rowID(id), values: [("email", .text("linus@example.com"))]))
        _ = try db.executeScript(update.sql, arguments: update.arguments)
        XCTAssertEqual(try db.execute("SELECT email FROM customers WHERE id = ?", [.integer(id)]).rows.first?.first,
                       .text("linus@example.com"))

        let tags = try XCTUnwrap(schema.table(named: "tags"))
        let rename = try XCTUnwrap(SQLiteEdit.update(tags, key: .primaryKey([.text("go")]), values: [("label", .text("Go"))]))
        _ = try db.executeScript(rename.sql, arguments: rename.arguments)
        XCTAssertEqual(try db.execute("SELECT label FROM tags WHERE code = 'go'").rows.first?.first, .text("Go"))
        let remove = try XCTUnwrap(SQLiteEdit.delete(tags, key: .primaryKey([.text("db")])))
        _ = try db.executeScript(remove.sql, arguments: remove.arguments)
        XCTAssertEqual(try db.execute("SELECT count(*) FROM tags").rows.first?.first, .integer(1))

        // A generated column is never written; a default fills what was left out.
        schema = try SQLiteSchema.load(from: db)
        let orders = try XCTUnwrap(schema.table(named: "orders"))
        let order = SQLiteEdit.insert(orders, values: [("customer_id", .integer(2)), ("total", .parse("3.5", affinity: .real)),
                                                      ("total_cents", .integer(1))])
        XCTAssertFalse(order.sql.contains("total_cents"))
        _ = try db.executeScript(order.sql, arguments: order.arguments)
        XCTAssertEqual(try db.execute("SELECT total_cents FROM orders ORDER BY id DESC LIMIT 1").rows.first?.first, .integer(350))
        XCTAssertEqual(SQLiteEdit.insert(customers, values: []).sql, "INSERT INTO \"customers\" DEFAULT VALUES")

        // Foreign keys are enforced on this connection: an order for nobody fails, and deleting a customer cascades.
        let orphan = SQLiteEdit.insert(orders, values: [("customer_id", .integer(999)), ("total", .real(1))])
        XCTAssertThrowsError(try db.executeScript(orphan.sql, arguments: orphan.arguments))
        let ada = try XCTUnwrap(SQLiteEdit.delete(customers, key: .rowID(1)))
        _ = try db.executeScript(ada.sql, arguments: ada.arguments)
        XCTAssertEqual(try db.execute("SELECT count(*) FROM orders WHERE customer_id = 1").rows.first?.first, .integer(0))

        // The key of a row read through TableQuery addresses the same row.
        let select = TableQuery().select(from: customers, limit: 10, offset: 0)
        let page = try db.executeScript(select.sql, arguments: select.arguments).last!
        XCTAssertEqual(SQLiteRowKey.of(row: page.rows[0], columns: page.columns, in: customers), .rowID(2))
    }

    func testForeignKeyColumnsOfferTheParentsRows() throws {
        _ = try db.executeScript("""
        CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE);
        CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER NOT NULL REFERENCES authors(id), title TEXT);
        INSERT INTO authors (name) VALUES ('Ada'), ('Grace');
        """)
        let schema = try SQLiteSchema.load(from: db)
        let books = try XCTUnwrap(schema.table(named: "books"))
        XCTAssertEqual(schema.parentChoices(for: books, in: db)["author_id"],
                       [.init(value: .integer(1), label: "1 · Ada"), .init(value: .integer(2), label: "2 · Grace")])
        let orders = try XCTUnwrap(schema.table(named: "orders"))
        XCTAssertEqual(schema.parentChoices(for: orders, in: db)["customer_id"]?.count, 3)
    }

    func testValuesAreParsedByColumnAffinity() {
        XCTAssertEqual(SQLiteValue.parse("42", affinity: .integer), .integer(42))
        XCTAssertEqual(SQLiteValue.parse("4.5", affinity: .integer), .real(4.5))
        XCTAssertEqual(SQLiteValue.parse("abc", affinity: .integer), .text("abc"))
        XCTAssertEqual(SQLiteValue.parse("007", affinity: .text), .text("007"))
        XCTAssertEqual(SQLiteValue.parse("1e3", affinity: .real), .real(1000))
        XCTAssertEqual(SQLiteValue.parse(" 12 ", affinity: .numeric), .integer(12))
    }

    func testIndexesAndForeignKeyColumnsAreCreatedAndDropped() throws {
        let create = SQLiteEdit.createIndex(named: "ux_orders_note", on: "orders", columns: [("note", false)], unique: true,
                                            where: "note IS NOT NULL")
        XCTAssertEqual(create, "CREATE UNIQUE INDEX \"ux_orders_note\" ON \"orders\" (\"note\") WHERE note IS NOT NULL")
        _ = try db.execute(create)
        var orders = try XCTUnwrap(try SQLiteSchema.load(from: db).table(named: "orders"))
        let index = try XCTUnwrap(orders.indexes.first { $0.name == "ux_orders_note" })
        XCTAssertTrue(index.unique && index.partial && !index.isAutomatic)
        _ = try db.execute(SQLiteEdit.dropIndex(named: "ux_orders_note"))
        orders = try XCTUnwrap(try SQLiteSchema.load(from: db).table(named: "orders"))
        XCTAssertNil(orders.indexes.first { $0.name == "ux_orders_note" })
        XCTAssertEqual(SQLiteEdit.suggestedIndexName(table: "Order Items", columns: ["order_id"], unique: false), "idx_order_items_order_id")

        let add = SQLiteEdit.addColumn(to: "orders", name: "tag", type: "TEXT", references: ("tags", "code"), onDelete: .setNull)
        XCTAssertEqual(add, "ALTER TABLE \"orders\" ADD COLUMN \"tag\" TEXT REFERENCES \"tags\"(\"code\") ON DELETE SET NULL")
        _ = try db.execute(add)
        _ = try db.execute(SQLiteEdit.addColumn(to: "customers", name: "level", type: "INTEGER", defaultValue: "1"))
        let schema = try SQLiteSchema.load(from: db)
        XCTAssertTrue(schema.table(named: "orders")?.foreignKeys.contains { $0.table == "tags" && $0.onDelete == "SET NULL" } == true)
        XCTAssertEqual(schema.table(named: "customers")?.column(named: "level")?.defaultValue, "1")
    }

    func testSchemaAndDataSearch() throws {
        let schema = try SQLiteSchema.load(from: db)
        let hits = schema.search("customer")
        XCTAssertTrue(hits.contains { $0.kind == .table && $0.name == "customers" })
        XCTAssertTrue(hits.contains { $0.kind == .column && $0.table == "orders" && $0.name == "customer_id" })
        XCTAssertTrue(hits.contains { $0.kind == .index && $0.name == "idx_orders_customer" })
        XCTAssertTrue(hits.contains { $0.kind == .foreignKey && $0.table == "orders" })
        XCTAssertTrue(schema.search("strict").isEmpty)
        XCTAssertTrue(schema.search("REAL").contains { $0.name == "total" }, "columns are found by type too")

        let data = try schema.searchData("ADA", in: db)
        XCTAssertEqual(Set(data.map(\.table)), ["customers", "notes"])
        let ada = try XCTUnwrap(data.first { $0.table == "customers" })
        XCTAssertEqual(ada.column, "name", "one hit per row: the first matching column")
        XCTAssertEqual(ada.key, .rowID(1))
        XCTAssertEqual(try schema.searchData("99.99", in: db).first?.column, "total")
        XCTAssertEqual(try schema.searchData("_", in: db).map(\.table), ["customers"], "_ is not a wildcard")
        XCTAssertTrue(try schema.searchData("PNG", in: db).isEmpty, "blob bytes are not searched")
        XCTAssertEqual(try schema.searchData("dark", in: db).first?.table, "settings")
        XCTAssertEqual(SQLiteSchema.excerpt(String(repeating: "a", count: 100) + "needle" + String(repeating: "b", count: 100),
                                            around: "needle").count, 82)
    }

    func testDiagramPlacesParentsLeftOfChildrenWithoutOverlaps() throws {
        _ = try db.executeScript("""
        CREATE TABLE order_items (id INTEGER PRIMARY KEY, order_id INTEGER REFERENCES orders(id), sku TEXT REFERENCES products(sku));
        CREATE TABLE products (sku TEXT PRIMARY KEY, name TEXT);
        CREATE TABLE a (id INTEGER PRIMARY KEY, b_id INTEGER REFERENCES b(id));
        CREATE TABLE b (id INTEGER PRIMARY KEY, a_id INTEGER REFERENCES a(id));
        """)
        let schema = try SQLiteSchema.load(from: db)
        let layout = SchemaDiagramLayout.make(schema)
        XCTAssertEqual(layout.nodes.count, schema.tables.count)
        func node(_ name: String) throws -> SchemaDiagramLayout.Node { try XCTUnwrap(layout.node(name), name) }
        XCTAssertLessThan(try node("customers").frame.minX, try node("orders").frame.minX)
        XCTAssertLessThan(try node("orders").frame.minX, try node("order_items").frame.minX)
        XCTAssertLessThan(try node("products").frame.minX, try node("order_items").frame.minX)
        // Unlinked tables share the last column; a cycle (a ↔ b) still lays out.
        XCTAssertEqual(try node("settings").layer, try node("tags").layer)
        XCTAssertEqual(try node("settings").layer, layout.nodes.map(\.layer).max())
        XCTAssertNotNil(layout.node("a"))
        for first in layout.nodes {
            for second in layout.nodes where first.table < second.table {
                XCTAssertFalse(first.frame.intersects(second.frame), "\(first.table) overlaps \(second.table)")
            }
            XCTAssertTrue(CGRect(origin: .zero, size: layout.size).contains(first.frame))
        }
        let edge = try XCTUnwrap(layout.edges.first { $0.child == "orders" && $0.parent == "customers" })
        XCTAssertEqual(edge.end.x, try node("customers").frame.maxX, "the link arrives on the side facing the child")
        XCTAssertEqual(edge.start.y, layout.rowCentre(of: try node("orders"), column: "customer_id"))
        XCTAssertTrue(layout.edges.contains { $0.isSelfReference && $0.child == "employees" })
        XCTAssertEqual(layout.edges.count, schema.tables.reduce(0) { $0 + $1.foreignKeys.count })
    }

    func testSQLHighlightingAndCompletion() {
        let sql = "SELECT name, count(*) AS n -- not 'a string'\nFROM \"order items\" WHERE note = 'it''s -- fine' AND id > 0x1F AND x = :name /* done */"
        let tokens = SourceFileKind.sql.tokens(in: sql)
        func kind(of text: String) -> GoTokenKind? {
            tokens.first { String(sql[$0.range]) == text }?.kind
        }
        XCTAssertEqual(kind(of: "SELECT"), .keyword)
        XCTAssertEqual(kind(of: "count"), .function)
        XCTAssertEqual(kind(of: "-- not 'a string'"), .comment)
        XCTAssertEqual(kind(of: "\"order items\""), .type)
        XCTAssertEqual(kind(of: "'it''s -- fine'"), .string, "a doubled quote stays inside the string")
        XCTAssertEqual(kind(of: "0x1F"), .number)
        XCTAssertEqual(kind(of: ":name"), .directive)
        XCTAssertEqual(kind(of: "/* done */"), .comment)
        XCTAssertNil(kind(of: "name"), "a column name is plain")
        XCTAssertEqual(SourceFileKind.of(path: "schema.sql"), .sql)

        let completion = SQLCompletion(identifiers: ["customers", "orders", "customer_id", "select"], tables: ["customers", "orders"])
        let finish = completion.suggestions(beforeCaret: "sel")
        XCTAssertEqual(finish.first?.insertion, "ect", "lower case typed, lower case finished")
        XCTAssertTrue(completion.suggestions(beforeCaret: "SELECT * FROM cust").map(\.title) == ["customers"],
                      "after FROM only tables are offered")
        XCTAssertEqual(completion.suggestions(beforeCaret: "SELECT * FROM ").map(\.title), ["customers", "orders"])
        XCTAssertTrue(completion.suggestions(beforeCaret: "SELECT cust").map(\.title).contains("customer_id"))
        XCTAssertEqual(completion.suggestions(beforeCaret: "SELECT coale").first?.insertion, "sce(")
        XCTAssertTrue(completion.suggestions(beforeCaret: "SELECT 1 ").isEmpty)
    }
}
