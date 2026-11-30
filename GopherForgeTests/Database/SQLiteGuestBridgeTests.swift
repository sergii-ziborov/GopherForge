import XCTest
@testable import GopherForge

/// The host half of the Go SQLite driver, driven through its JSON protocol.
final class SQLiteGuestBridgeTests: XCTestCase {
    private var root: URL!
    private var bridge: SQLiteGuestBridge!

    override func setUpWithError() throws {
        root = FileManager.default.temporaryDirectory.appending(path: "bridge-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        bridge = SQLiteGuestBridge(root: root)
    }

    override func tearDownWithError() throws {
        bridge.closeAll()
        try? FileManager.default.removeItem(at: root)
    }

    private func send(_ json: [String: Any]) throws -> [String: Any] {
        let data = try JSONSerialization.data(withJSONObject: json)
        let length = bridge.call(data)
        var buffer = [UInt8](repeating: 0, count: Int(length))
        let read = buffer.withUnsafeMutableBytes { bridge.read(into: $0) }
        XCTAssertEqual(read, length)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: Data(buffer)) as? [String: Any])
    }

    private func open(_ name: String) throws -> Int {
        let reply = try send(["op": "open", "name": name])
        return try XCTUnwrap(reply["conn"] as? Int, "\(reply)")
    }

    func testStatementsRoundTripWithExactIntegers() throws {
        let conn = try open("/sandbox/app.db?_pragma=foreign_keys(1)")
        _ = try send(["op": "exec", "conn": conn, "sql": "CREATE TABLE t (id INTEGER PRIMARY KEY, n INTEGER, s TEXT, b BLOB, f REAL)"])
        let insert = try send(["op": "exec", "conn": conn, "sql": "INSERT INTO t (n, s, b, f) VALUES (?, ?, ?, ?)", "args": [
            ["t": "i", "v": "9223372036854775807"], ["t": "s", "v": "héllo"],
            ["t": "b", "v": Data([0, 1, 2]).base64EncodedString()], ["t": "f", "v": 1.5],
        ]])
        XCTAssertEqual(insert["lastID"] as? String, "1")
        XCTAssertEqual(insert["changes"] as? Int, 1)

        let query = try send(["op": "query", "conn": conn, "sql": "SELECT n, s, b, f FROM t"])
        let row = try XCTUnwrap((query["rows"] as? [[[String: Any]]])?.first)
        XCTAssertEqual(row[0]["v"] as? String, "9223372036854775807", "int64 must survive JSON")
        XCTAssertEqual(row[1]["v"] as? String, "héllo")
        XCTAssertEqual(row[2]["t"] as? String, "b")
        XCTAssertEqual(row[3]["v"] as? Double, 1.5)
        XCTAssertEqual(query["types"] as? [String], ["INTEGER", "TEXT", "BLOB", "REAL"])

        let fk = try send(["op": "query", "conn": conn, "sql": "PRAGMA foreign_keys"])
        XCTAssertEqual(((fk["rows"] as? [[[String: Any]]])?.first?.first?["v"]) as? String, "1", "_pragma must apply")
        XCTAssertTrue(FileManager.default.fileExists(atPath: root.appending(path: "app.db").path))
    }

    func testAMultiStatementMigrationRunsInOneCall() throws {
        let conn = try open("app.db")
        let reply = try send(["op": "exec", "conn": conn, "sql": "CREATE TABLE a (x); CREATE TABLE b (y); INSERT INTO a VALUES (?);",
                              "args": [["t": "i", "v": "7"]]])
        XCTAssertNil(reply["error"])
        let count = try send(["op": "query", "conn": conn, "sql": "SELECT count(*) FROM sqlite_schema WHERE type = 'table'"])
        XCTAssertEqual(((count["rows"] as? [[[String: Any]]])?.first?.first?["v"]) as? String, "2")
    }

    func testPathsOutsideTheSandboxAreRefused() throws {
        for name in ["/etc/hosts.db", "/sandbox/../escape.db", "../escape.db", "file:///private/var/x.db", "/sandbox/./a.db"] {
            let reply = try send(["op": "open", "name": name])
            XCTAssertNotNil(reply["error"], "\(name) must be refused")
            XCTAssertNil(reply["conn"])
        }
        XCTAssertNotNil(try send(["op": "open", "name": ":memory:"])["conn"])
    }

    func testAttachAndVacuumIntoCannotWriteElsewhere() throws {
        let conn = try open("app.db")
        let outside = FileManager.default.temporaryDirectory.appending(path: "outside-\(UUID().uuidString).db")
        for sql in ["ATTACH DATABASE '\(outside.path)' AS other", "VACUUM INTO '\(outside.path)'",
                    "PRAGMA temp_store_directory = '/tmp'", "PRAGMA writable_schema = ON"] {
            let reply = try send(["op": "exec", "conn": conn, "sql": sql])
            XCTAssertNotNil(reply["error"], "\(sql) must fail")
        }
        XCTAssertFalse(FileManager.default.fileExists(atPath: outside.path))
    }

    func testASymlinkInTheSandboxStopsDatabaseAccess() throws {
        let conn = try open("app.db")
        try FileManager.default.createSymbolicLink(
            at: root.appending(path: "app.db-journal"),
            withDestinationURL: FileManager.default.temporaryDirectory.appending(path: "victim")
        )
        let reply = try send(["op": "exec", "conn": conn, "sql": "CREATE TABLE t (x)"])
        XCTAssertTrue((reply["error"] as? String)?.contains("Symbolic links") == true, "\(reply)")
    }

    func testWithoutASandboxOpeningExplainsInsteadOfTrapping() throws {
        bridge = SQLiteGuestBridge(root: nil)
        let reply = try send(["op": "open", "name": "app.db"])
        XCTAssertEqual(reply["error"] as? String, "SQLite is available when a project runs, not here.")
    }
}

/// On an iPhone the app's container is /private/var/mobile/…, which Foundation
/// hands out as /var/mobile/…, and /var is a link. SQLITE_OPEN_NOFOLLOW refuses
/// a link in any component of the path, so every database open failed there
/// with "unable to open database file" while the simulator, whose files have
/// no link in their path, passed. /tmp → /private/tmp is the same arrangement
/// on the Mac the simulator runs on.
final class SQLiteDevicePathTests: XCTestCase {
    private func send(_ json: [String: Any], to bridge: SQLiteGuestBridge) throws -> [String: Any] {
        let data = try JSONSerialization.data(withJSONObject: json)
        let length = bridge.call(data)
        var buffer = [UInt8](repeating: 0, count: Int(length))
        _ = buffer.withUnsafeMutableBytes { bridge.read(into: $0) }
        return try XCTUnwrap(JSONSerialization.jsonObject(with: Data(buffer)) as? [String: Any])
    }

    func testAProgramOpensItsDatabaseWhenTheSandboxPathCrossesALink() throws {
        // The real path (which resolvingSymlinksInPath turns back into the
        // linked one) and the linked path itself.
        for base in ["/private/tmp", "/tmp"] {
            let root = URL(fileURLWithPath: base).appending(path: "gf-bridge-\(UUID().uuidString)")
            try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
            defer { try? FileManager.default.removeItem(at: root) }
            let bridge = SQLiteGuestBridge(root: root)
            defer { bridge.closeAll() }

            let opened = try send(["op": "open", "name": "/sandbox/tasks.db?_pragma=foreign_keys(1)"], to: bridge)
            let conn = try XCTUnwrap(opened["conn"] as? Int, "\(base): \(opened)")
            let created = try send(["op": "exec", "conn": conn, "sql": "CREATE TABLE runs (id INTEGER PRIMARY KEY)"], to: bridge)
            XCTAssertNil(created["error"], "\(base): \(created)")
            XCTAssertTrue(FileManager.default.fileExists(atPath: root.appending(path: "tasks.db").path), base)
        }
    }

    func testTheProjectStoreAndBrowserOpenDatabasesWhosePathCrossesALink() throws {
        let store = URL(fileURLWithPath: "/tmp").appending(path: "gf-store-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: store) }

        let created = try ProjectDatabaseStore.createDatabase(named: "app", in: store)
        XCTAssertEqual(ProjectDatabaseStore.list(in: store).map(\.name), ["app.db"])
        let entry = try XCTUnwrap(ProjectDatabaseStore.list(in: store).first)
        let browser = try SQLiteConnection(path: SQLiteConnection.hostPath(of: entry.url), create: false)
        _ = try browser.execute("CREATE TABLE t (x)")
        browser.close()
        let check = try SQLiteConnection(path: SQLiteConnection.hostPath(of: created), readOnly: true)
        XCTAssertEqual(try check.execute("SELECT count(*) FROM sqlite_schema").rows.first?.first, .integer(1))
    }

    func testALinkAsTheDatabaseFileItselfIsStillRefused() throws {
        let base = URL(fileURLWithPath: "/tmp").appending(path: "gf-link-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: base, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: base) }
        let real = try ProjectDatabaseStore.createDatabase(named: "real", in: base)
        let link = base.appending(path: "link.db")
        try FileManager.default.createSymbolicLink(at: link, withDestinationURL: real)
        XCTAssertThrowsError(try SQLiteConnection(path: SQLiteConnection.hostPath(of: link), create: false))
    }
}

/// Copying databases into a run and back.
final class ProjectDatabaseStoreTests: XCTestCase {
    func testPersistKeepsNewChangedAndDropsDeletedDatabases() throws {
        let base = FileManager.default.temporaryDirectory.appending(path: "store-\(UUID().uuidString)")
        let store = base.appending(path: "store"), sandbox = base.appending(path: "sandbox")
        try FileManager.default.createDirectory(at: sandbox, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: base) }

        let kept = try ProjectDatabaseStore.createDatabase(named: "kept", in: store)
        _ = try ProjectDatabaseStore.createDatabase(named: "gone.sqlite", in: store)
        XCTAssertEqual(ProjectDatabaseStore.list(in: store).map(\.name), ["gone.sqlite", "kept.db"])

        let seeded = ProjectDatabaseStore.seed(sandbox: sandbox, from: store)
        XCTAssertEqual(seeded, ["kept.db", "gone.sqlite"])
        try FileManager.default.removeItem(at: sandbox.appending(path: "gone.sqlite"))
        let connection = try SQLiteConnection(path: sandbox.appending(path: "kept.db").path)
        _ = try connection.execute("CREATE TABLE t (x)")
        connection.close()
        _ = try SQLiteConnection(path: sandbox.appending(path: "new.db3").path)
        try Data("not sqlite".utf8).write(to: sandbox.appending(path: "fake.db"))

        ProjectDatabaseStore.persist(sandbox: sandbox, to: store, seeded: seeded)
        XCTAssertEqual(ProjectDatabaseStore.list(in: store).map(\.name), ["kept.db", "new.db3"])
        let check = try SQLiteConnection(path: kept.path, readOnly: true)
        XCTAssertEqual(try check.execute("SELECT count(*) FROM sqlite_schema").rows.first?.first, .integer(1))
    }

    func testImportRefusesFilesThatAreNotSQLite() throws {
        let base = FileManager.default.temporaryDirectory.appending(path: "import-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: base, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: base) }
        let text = base.appending(path: "notes.db")
        try Data("hello".utf8).write(to: text)
        XCTAssertThrowsError(try ProjectDatabaseStore.importDatabase(from: text, into: base.appending(path: "store")))
    }
}

/// Files > Databases > New database in a project that has no driver yet.
final class SQLiteDriverVendoringTests: XCTestCase {
    func testANewDatabaseVendorsTheDriverOnceLikeAnInstalledPackage() throws {
        let files = ProjectTemplate.all.first { $0.id == "generics" }!.project(named: "Plain").files
        XCTAssertFalse(files.keys.contains { $0.hasPrefix("vendor/") })

        let added = try XCTUnwrap(GoSQLiteVendor.adding(to: files))
        for (path, source) in GoSQLiteVendor.vendorFiles {
            XCTAssertEqual(added[path], source, path)
        }
        let module = try XCTUnwrap(GoModParser.parse(added["go.mod"] ?? ""))
        XCTAssertEqual(module.requirements.map(\.path), [GoSQLiteVendor.modulePath])
        XCTAssertEqual(module.requirements.first?.version, GoSQLiteVendor.version)
        XCTAssertTrue(added["vendor/modules.txt"]?.contains("# \(GoSQLiteVendor.modulePath) \(GoSQLiteVendor.version)\n## explicit\n\(GoSQLiteVendor.modulePath)\n") == true,
                      added["vendor/modules.txt"] ?? "")
        XCTAssertNil(added["go.sum"], "a local driver has no checksum to record")
        XCTAssertEqual(added["main.go"], files["main.go"])

        XCTAssertNil(GoSQLiteVendor.adding(to: added), "a second database must not vendor it again")
        XCTAssertNil(GoSQLiteVendor.adding(to: ProjectTemplate.sqliteApp.project(named: "Tasks").files))
    }

    func testTheSQLiteTemplateStartsWithItsDatabaseAndOthersWithNone() {
        XCTAssertEqual(ProjectDatabaseStore.databasesNamed(in: ProjectTemplate.sqliteApp.project(named: "Tasks").files), ["tasks.db"])
        for template in ProjectTemplate.all where template.id != ProjectTemplate.sqliteApp.id {
            XCTAssertEqual(ProjectDatabaseStore.databasesNamed(in: template.project(named: "T").files), [], template.id)
        }
        XCTAssertEqual(ProjectDatabaseStore.databasesNamed(in: [
            "main.go": #"db, _ := sql.Open("sqlite", "/sandbox/a.sqlite?mode=ro"); x := "/sandbox/notes.txt""#,
            "vendor/x/y.go": #""/sandbox/vendored.db""#,
        ]), ["a.sqlite"])
    }
}
