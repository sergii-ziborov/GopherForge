import XCTest
@testable import GopherForge

final class DevOpsShellTests: XCTestCase {
    /// The simulated cluster through the real bundled shell under WasmKit,
    /// timed: every prompt reloads the world from JSON, so slow commands
    /// show up here before they show up on a phone.
    func testSimulatedClusterRunsInTheBundledShellQuickly() async throws {
        let lab = DevOpsLab(id: "k8s-sim", title: "Cluster", objective: "", instructions: "", initialFiles: [:], starter: "", checks: [])
        var state = DevOpsLabState.initial(lab)
        let clock = ContinuousClock()
        var report: [String] = []
        let commands = [
            "kind create cluster --name lab",
            "kubectl create deployment web --image=gopherforge/web:v1 --replicas=3 --port=8080",
            "kubectl rollout status deploy/web",
            "kubectl expose deploy web --port=80 --target-port=8080",
            "kubectl get pods -o wide",
            "kubectl set image deploy/web web=gopherforge/web:v2 && kubectl rollout status deploy/web",
            "traffic run svc/web --rps 200 --duration 30s",
            "kubectl get deploy web -o yaml",
        ]
        var slowest = Duration.zero
        for command in commands {
            let start = clock.now
            let result = try await DevOpsShellRunner.shared.run(source: command, state: state, probes: ["kubectl get deploy web -o jsonpath='{.status.readyReplicas}'"], cancellation: WasiCancellation())
            let took = clock.now - start
            slowest = max(slowest, took)
            report.append("\(took) \(command)")
            XCTAssertEqual(result.status, 0, "\(command)\n\(result.stdout)\n\(result.stderr)")
            state = result.state
            if command.hasPrefix("traffic") {
                XCTAssertTrue(result.stdout.contains("100.0% ok"), result.stdout)
                XCTAssertEqual(result.probes, ["3"])
            }
        }
        print("DevOps cluster timings:\n" + report.joined(separator: "\n"))
        XCTAssertNotNil(state.sim)
        XCTAssertLessThan(slowest, .seconds(20), report.joined(separator: "\n"))
    }

    @MainActor func testClusterLabSetupAndCommandChecks() async throws {
        let lab = DevOpsLab(id: "k8s-fix", title: "Fix the rollout", objective: "", instructions: "", initialFiles: [:], starter: "",
                            checks: [.init(path: nil, description: "web has 2 ready replicas", equals: "2", sameAs: nil, sha256Of: nil,
                                           command: "kubectl get deploy web -o jsonpath='{.status.readyReplicas}'")],
                            setup: "kind create cluster >/dev/null && kubectl create deployment web --image=nginx:1.99 --replicas=2 >/dev/null")
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let session = DevOpsLabSession(lab: lab, storage: root.appending(path: "state.json"))
        // Reported from TestFlight 1.3.10 (72): building a session must not
        // run anything. SwiftUI builds one per lab row on every render, and
        // their setup runs queued ahead of the learner's commands.
        try await Task.sleep(for: .milliseconds(800))
        XCTAssertNil(session.state.sim, "a session does nothing until its screen starts it")
        XCTAssertFalse(session.isRunning)
        session.start()
        for _ in 0..<600 where session.state.sim == nil || session.isRunning {
            try await Task.sleep(for: .milliseconds(100))
        }
        XCTAssertNotNil(session.state.sim, "setup should create the cluster")
        XCTAssertFalse(session.checks.allSatisfy(\.passed))
        session.input = "kubectl set image deploy/web nginx=nginx:1.27 && kubectl rollout status deploy/web"
        await session.submit()
        XCTAssertTrue(session.checks.allSatisfy(\.passed), session.transcript)
    }

    func testActualBundledWasiShellChangesFilesAndReportsIndependentChecks() async throws {
        let lab = try XCTUnwrap(CourseLibrary.shared.packages.flatMap(\.labs).first { $0.id == "logs-pipeline" })
        let result = try await DevOpsShellRunner.shared.run(source: lab.starter, state: .initial(lab), cancellation: WasiCancellation())
        XCTAssertEqual(result.status, 0)
        XCTAssertEqual(result.stdout, "ERROR bad-token\nERROR timeout\n")
        XCTAssertEqual(result.state.files["/lab/errors.txt"], "ERROR bad-token\nERROR timeout\n")
    }
    func testWasiGuestCannotAccessItsControlFilesOrHostPaths() async throws {
        let lab = try XCTUnwrap(CourseLibrary.shared.packages.flatMap(\.labs).first)
        for source in ["cat /control/request.json", "echo wrong > /control/response.json", "cat /etc/passwd"] {
            let result = try await DevOpsShellRunner.shared.run(source: source, state: .initial(lab), cancellation: WasiCancellation())
            XCTAssertNotEqual(result.status, 0)
            XCTAssertTrue(result.stdout.isEmpty)
        }
    }
    func testWasiLoopBudgetAndStopToken() async throws {
        let lab = try XCTUnwrap(CourseLibrary.shared.packages.flatMap(\.labs).first)
        let result = try await DevOpsShellRunner.shared.run(source: "while true; do :; done", state: .initial(lab), cancellation: WasiCancellation())
        XCTAssertEqual(result.status, 2)
        XCTAssertTrue(result.stderr.contains("5000-step"))
        let token = WasiCancellation(); token.cancel()
        let stopped = try await DevOpsShellRunner.shared.run(source: "echo should-not-run > forbidden", state: .initial(lab), cancellation: token)
        XCTAssertTrue(stopped.stderr.contains("stopped by user"))
        XCTAssertNil(stopped.state.files["/lab/forbidden"])
    }
    @MainActor func testLabPersistenceResetAndActualResultChecks() async throws {
        let lab = try XCTUnwrap(CourseLibrary.shared.packages.flatMap(\.labs).first { $0.id == "readiness-gate" })
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let url = root.appending(path: "state.json")
        let session = DevOpsLabSession(lab: lab, storage: url)
        await session.run()
        XCTAssertEqual(session.state.files["/lab/rollout.txt"], "blocked\n")
        XCTAssertFalse(session.checks.allSatisfy(\.passed))
        session.source = "touch health/ready.flag\n" + lab.starter
        await session.run()
        XCTAssertTrue(session.checks.allSatisfy(\.passed))
        let reopened = DevOpsLabSession(lab: lab, storage: url)
        XCTAssertTrue(reopened.checks.allSatisfy(\.passed))
        XCTAssertEqual(reopened.source, session.source)
        reopened.source = "echo an-unexecuted-draft"
        reopened.saveDraft()
        XCTAssertEqual(DevOpsLabSession(lab: lab, storage: url).source, "echo an-unexecuted-draft")
        reopened.reset()
        XCTAssertNil(reopened.state.files["/lab/rollout.txt"])
        XCTAssertFalse(reopened.checks.allSatisfy(\.passed))
    }
    @MainActor func testStaleWindowCannotOverwriteANewerSavedDraft() throws {
        let lab = try XCTUnwrap(CourseLibrary.shared.packages.flatMap(\.labs).first)
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let url = root.appending(path: "state.json")
        let first = DevOpsLabSession(lab: lab, storage: url)
        let stale = DevOpsLabSession(lab: lab, storage: url)
        first.source = "echo first accepted draft"; first.saveDraft()
        stale.source = "echo stale draft"; stale.saveDraft()
        XCTAssertTrue(stale.status?.contains("Another window") == true)
        XCTAssertEqual(DevOpsLabSession(lab: lab, storage: url).source, first.source)
    }
    @MainActor func testScratchpadHasValidInitialPathsAndRunsRealFileCommands() async throws {
        let lab = DevOpsHomeView.scratchpad
        let initial = DevOpsLabState.initial(lab)
        try initial.validate()
        XCTAssertNotNil(initial.files["/lab/README.txt"])
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let session = DevOpsLabSession(lab: lab, storage: root.appending(path: "scratch.json"))
        session.source = "mkdir notes; echo hello > notes/hello.txt; cat notes/hello.txt"
        await session.run()
        XCTAssertEqual(session.state.files["/lab/notes/hello.txt"], "hello\n")
        XCTAssertEqual(session.entries.last?.text, "hello")
        XCTAssertFalse(session.lastCommandFailed)
        let restored = DevOpsLabSession(lab: lab, storage: root.appending(path: "scratch.json"))
        XCTAssertEqual(restored.state.files["/lab/notes/hello.txt"], "hello\n")
    }

    @MainActor func testPromptCarriesStateHistoryContinuationAndEditing() async throws {
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let url = root.appending(path: "prompt.json")
        let session = DevOpsLabSession(lab: DevOpsHomeView.scratchpad, storage: url)
        func type(_ line: String) async { session.input = line; await session.submit() }

        await type("mkdir -p app && cd app")
        XCTAssertEqual(session.promptDirectory, "~/app")
        await type("if true; then")
        XCTAssertNotNil(session.continuation)
        await type("echo inside")
        await type("fi")
        XCTAssertNil(session.continuation)
        XCTAssertEqual(session.entries.last?.text, "inside")
        XCTAssertEqual(session.history.last, "if true; then\necho inside\nfi")
        session.historyUp()
        XCTAssertEqual(session.input, "if true; then\necho inside\nfi")

        session.input = "ls ../scr"
        session.complete()
        XCTAssertEqual(session.input, "ls ../scripts/")

        await type("false")
        XCTAssertTrue(session.lastCommandFailed)
        XCTAssertEqual(session.entries.last(where: { $0.kind == .command })?.status, 1)

        await type("nano notes.txt")
        XCTAssertEqual(session.editor?.path, "/lab/app/notes.txt")
        try session.save("hello\n", to: "/lab/app/notes.txt")
        await type("cat notes.txt | tr a-z A-Z")
        XCTAssertEqual(session.entries.last?.text, "HELLO")

        await type("clear")
        XCTAssertTrue(session.entries.isEmpty)

        let reopened = DevOpsLabSession(lab: DevOpsHomeView.scratchpad, storage: url)
        XCTAssertEqual(reopened.promptDirectory, "~/app")
        XCTAssertEqual(reopened.history.last, "clear")
        XCTAssertEqual(reopened.state.files["/lab/app/notes.txt"], "hello\n")
    }

    @MainActor func testEditorRefusesPathsOutsideTheLab() throws {
        let root = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: root) }
        let session = DevOpsLabSession(lab: DevOpsHomeView.scratchpad, storage: root.appending(path: "editor.json"))
        XCTAssertNil(session.editorRequest(for: "../../etc/passwd"))
        XCTAssertNil(session.editorRequest(for: "missing/dir/file.txt"))
        XCTAssertNil(session.editorRequest(for: "scripts"))
        XCTAssertEqual(session.editorRequest(for: "~/scripts/report.sh")?.isNew, false)
        XCTAssertThrowsError(try session.save(String(repeating: "x", count: 70_000), to: "/lab/big.txt"))
    }

}
