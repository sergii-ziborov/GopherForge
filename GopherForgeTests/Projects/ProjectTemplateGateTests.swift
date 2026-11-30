import XCTest
@testable import GopherForge

/// Every offline template, built, run and tested by the bundled toolchain.
///
/// A template is the first thing someone builds; one that fails to compile on
/// the device is worse than no template. Templates that download modules are
/// checked on a Mac with Go 1.27 for wasip1 instead, because this gate must
/// not depend on the network.
final class ProjectTemplateGateTests: XCTestCase {
    private var compiler: WasmGoCompiler!

    override func setUpWithError() throws {
        try XCTSkipUnless(
            ProcessInfo.processInfo.environment["GOPHERFORGE_RUN_COMPILER_GATE"] == "1",
            "Run the GopherForgeCompilerGate scheme to execute the bundled-toolchain gates."
        )
        compiler = WasmGoCompiler()
        compiler.clearBuildCache()
    }

    /// What each template's run must print, at least.
    private let expected: [String: [String]] = [
        "cli": ["hello, gopher"],
        "report": ["PACKAGE"],
        "worker-pool": ["25"],
        "tested-package": ["rehpog"],
        "generics": ["long words: small language", "distinct words: 5 contains go: true"],
        "gin-api": [
            #"POST   /books   201 {"id":1,"title":"Learning Go","author":"Jon Bodner"}"#,
            #"GET    /books/1 404 {"error":"no such book"}"#,
        ],
        "http-api": ["GET    /notes/2 200", "PUT    /notes   405"],
        "static-site": ["Why &lt;script&gt; tags are escaped"],
        "sqlite-app": ["This program has run 1 time(s)", "[x] 2. Try an UPSERT"],
        "drone-flight": ["waypoint 4 (-20.0, -20.0, 12.0)", "LANDED", "flight recorded:"],
    ]

    func testEveryOfflineTemplateRunsAndPassesItsTests() async {
        var failures: [String] = []
        for template in ProjectTemplate.all {
            if case .modules = template.dependencies { continue }
            let project = template.project(named: "Gate \(template.id)")
            let snapshot = GoSourceSnapshot(files: project.files, packagePattern: ".", entryFile: "main.go")

            let run = await compiler.run(project: snapshot)
            if !run.succeeded {
                failures.append("\(template.id) did not run: \(run.detail)\n\(run.stderr)\n\(run.diagnostics.map(\.message))")
                continue
            }
            for line in expected[template.id] ?? [] where !run.stdout.contains(line) {
                failures.append("\(template.id) did not print \(line.debugDescription):\n\(run.stdout)")
            }
            if expected[template.id] == nil {
                failures.append("\(template.id) has no expected output in this gate")
            }

            if project.files.keys.contains(where: { $0.hasSuffix("_test.go") && !$0.hasPrefix("vendor/") }) {
                let test = await compiler.test(project: snapshot)
                if !test.succeeded {
                    failures.append("\(template.id) tests failed: \(test.detail)\n\(test.stdout)\n\(test.stderr)")
                }
            }
        }
        XCTAssertTrue(failures.isEmpty, failures.joined(separator: "\n\n"))
    }
}

/// The SQLite template through the real bridge: rows written in one run are
/// there in the next, because the database goes back to the project.
final class SQLiteTemplateGateTests: XCTestCase {
    func testDatabaseSurvivesBetweenRuns() async throws {
        try XCTSkipUnless(
            ProcessInfo.processInfo.environment["GOPHERFORGE_RUN_COMPILER_GATE"] == "1",
            "Run the GopherForgeCompilerGate scheme to execute the bundled-toolchain gates."
        )
        let compiler = WasmGoCompiler()
        let data = FileManager.default.temporaryDirectory.appending(path: "sqlite-gate-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: data) }
        let project = ProjectTemplate.sqliteApp.project(named: "Tasks")
        let snapshot = project.snapshot(packagePattern: ".", dataDirectory: data)

        let first = await compiler.run(project: snapshot)
        XCTAssertTrue(first.succeeded, "\(first.detail)\n\(first.stderr)")
        XCTAssertTrue(first.stdout.contains("run 1 time(s)"), first.stdout)
        let second = await compiler.run(project: snapshot)
        XCTAssertTrue(second.stdout.contains("run 2 time(s)"), second.stdout)
        XCTAssertTrue(second.stdout.contains("[x] 3. Open Project > Databases"), second.stdout)
        XCTAssertEqual(ProjectDatabaseStore.list(in: data).map(\.name), ["tasks.db"])

        // A new project from the template now starts with an empty tasks.db,
        // so it is in Files > Databases before the first run.
        let seeded = FileManager.default.temporaryDirectory.appending(path: "sqlite-seeded-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: seeded) }
        for name in ProjectDatabaseStore.databasesNamed(in: project.files) {
            _ = try ProjectDatabaseStore.createDatabase(named: name, in: seeded)
        }
        let fromEmpty = await compiler.run(project: project.snapshot(packagePattern: ".", dataDirectory: seeded))
        XCTAssertTrue(fromEmpty.stdout.contains("run 1 time(s)"), "\(fromEmpty.stdout)\n\(fromEmpty.stderr)")
        XCTAssertEqual(ProjectDatabaseStore.list(in: seeded).map(\.name), ["tasks.db"])

        let escape = GoSourceSnapshot(files: project.files.merging(["main.go": """
        package main

        import (
        \t"database/sql"
        \t"fmt"

        \t_ "gopherforge.app/sqlite"
        )

        func main() {
        \tdb, _ := sql.Open("sqlite", "/etc/passwd.db")
        \tfmt.Println(db.Ping())
        }
        """, "store.go": "package main\n", "store_test.go": "package main\n"]) { _, new in new }, packagePattern: ".")
        let refused = await compiler.run(project: escape)
        XCTAssertTrue(refused.stdout.contains("outside"), refused.stdout + refused.stderr)
    }
}
