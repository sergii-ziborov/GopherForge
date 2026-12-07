import XCTest
@testable import GopherForge

/// Every card that offers Try in Playground, run by the app's own compiler.
///
/// `scripts/knowledge.py` proves each fixture on the native toolchain
/// (PASS_NATIVE). That says nothing about the iPhone, which compiles to WASI
/// and runs in an interpreter. This is the PASS_APP_WASI check: the program a
/// learner opens from a card must behave in the app the way the card says.
final class KnowledgeFixtureGateTests: XCTestCase {
    private var compiler: WasmGoCompiler!

    override func setUpWithError() throws {
        try XCTSkipUnless(
            ProcessInfo.processInfo.environment["GOPHERFORGE_RUN_COMPILER_GATE"] == "1",
            "Run the GopherForgeCompilerGate scheme to execute the bundled-toolchain gates."
        )
        compiler = WasmGoCompiler()
    }

    func testEveryPlaygroundCardBehavesInTheAppAsItsCardSays() async throws {
        let bundle = try XCTUnwrap(KnowledgeCatalog.go, "the Go course fixture must carry knowledge content")
        var failures: [String] = []
        var passed: [String] = []
        for card in bundle.cards where card.offersPlayground {
            let snapshot = GoSourceSnapshot(
                files: ["main.go": card.program ?? "", "go.mod": "module knowledge/card\n\ngo \(card.moduleGo)\n"],
                packagePattern: ".", entryFile: "main.go"
            )
            let result = await compiler.run(project: snapshot)
            switch card.executionMode {
            case "run":
                let accepted = card.acceptedOutputs ?? [card.expectedOutput ?? ""]
                if !result.succeeded || !accepted.contains(result.stdout) {
                    failures.append("\(card.id): expected \(accepted.debugDescription), got \(result.succeeded ? "" : "failure ")\(result.stdout.debugDescription) \(result.detail) \(result.stderr.prefix(300))")
                    continue
                }
            case "compile-error":
                if result.succeeded || result.diagnostics.isEmpty {
                    failures.append("\(card.id): expected a compile error, got \(result.detail)")
                    continue
                }
            case "panic":
                if result.succeeded || !(result.stderr.contains("panic:") || result.stderr.contains("fatal error:")) {
                    failures.append("\(card.id): expected a panic, got \(result.detail) \(result.stderr.prefix(300))")
                    continue
                }
            default:
                failures.append("\(card.id): Try in Playground on a \(card.executionMode) card")
                continue
            }
            passed.append(card.id)
        }
        for trace in bundle.traces {
            guard let program = trace.program else { continue }
            let result = await compiler.run(project: GoSourceSnapshot(
                files: ["main.go": program, "go.mod": "module knowledge/trace\n\ngo 1.27\n"],
                packagePattern: ".", entryFile: "main.go"
            ))
            if result.succeeded { passed.append(trace.id) } else { failures.append("\(trace.id): \(result.detail) \(result.stderr.prefix(300))") }
        }
        print("PASS_APP_WASI \(passed.count): \(passed.joined(separator: " "))")
        XCTAssertTrue(failures.isEmpty, failures.joined(separator: "\n"))
    }
}
