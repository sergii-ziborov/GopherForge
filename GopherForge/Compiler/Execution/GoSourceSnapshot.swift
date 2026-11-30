import Foundation

/// An immutable picture of a Go project at the moment a phase was requested.
///
/// The compiler never reads the editor's live state: a snapshot is taken on the
/// main actor and handed over, so a keystroke during a build cannot change what
/// was compiled or invalidate the cache key that was already computed.
struct GoSourceSnapshot: Sendable, Equatable {
    /// Project-relative path to contents. Always includes `go.mod` for a
    /// module build; a single-file lesson may omit it.
    let files: [String: String]
    /// The package pattern the phase applies to, for example `./...` for a
    /// whole module or `.` for the main package alone.
    let packagePattern: String
    /// The file the editor considers active, used to attribute diagnostics
    /// that arrive without a usable path.
    let entryFile: String
    /// Stable identity for the on-disk work tree. The same project can skip
    /// rewriting files that have not changed between runs.
    let workspaceReuseKey: String?
    /// Bounded runtime input, kept outside source and build cache identities.
    let runtimeRequest: String?
    let debugControl: GoDebugControl?
    /// The project's database folder: its files are copied into `/sandbox`
    /// before a run and back afterwards. Outside the cache identity.
    let dataDirectory: URL?

    init(
        files: [String: String],
        packagePattern: String = "./...",
        entryFile: String = "main.go",
        workspaceReuseKey: String? = nil,
        runtimeRequest: String? = nil,
        debugControl: GoDebugControl? = nil,
        dataDirectory: URL? = nil
    ) {
        self.files = files
        self.packagePattern = packagePattern
        self.entryFile = entryFile
        self.workspaceReuseKey = workspaceReuseKey
        self.runtimeRequest = runtimeRequest
        self.debugControl = debugControl
        self.dataDirectory = dataDirectory
    }

    /// A single-file program wrapped in the smallest module that builds.
    static func singleFile(_ source: String, moduleName: String = "playground") -> GoSourceSnapshot {
        GoSourceSnapshot(
            files: [
                "go.mod": GoLanguage.module(moduleName),
                "main.go": source,
            ],
            packagePattern: ".",
            entryFile: "main.go"
        )
    }

    /// Source lines by file, so a diagnostic can show the line it points at
    /// without the UI having to re-read the project.
    var sourceLines: [String: [String]] {
        files.reduce(into: [:]) { result, entry in
            result[entry.key] = entry.value.components(separatedBy: "\n")
        }
    }

    var goFileCount: Int {
        files.keys.count { $0.hasSuffix(".go") }
    }

    var hasTests: Bool {
        files.keys.contains { $0.hasSuffix("_test.go") }
    }
}
