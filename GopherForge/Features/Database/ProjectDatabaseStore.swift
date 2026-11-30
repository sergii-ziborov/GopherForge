import Foundation

/// The SQLite files that belong to a project, kept beside it on this device.
///
/// Project source is text and lives in the library; a database is binary and
/// changes on every run, so it lives here instead, one folder per project.
/// A run gets copies in `/sandbox`; what the program leaves there comes back.
/// Exports of the project's source do not include these files: the browser
/// exports a database on its own.
enum ProjectDatabaseStore {
    static let extensions: Set = ["db", "sqlite", "sqlite3", "db3"]
    static let maximumFileBytes: Int64 = SQLiteGuestBridge.maximumDatabaseBytes

    /// Posted after a database is created, imported, deleted or brought back
    /// from a run, so Files > Databases can list it without a reload. May be
    /// posted from a background thread.
    static let didChange = Notification.Name("ProjectDatabaseStore.didChange")

    private static func announceChange() {
        NotificationCenter.default.post(name: didChange, object: nil)
    }

    static var root: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        return base.appending(path: "ProjectDatabases", directoryHint: .isDirectory)
    }

    static func directory(for projectID: UUID) -> URL {
        root.appending(path: projectID.uuidString.lowercased(), directoryHint: .isDirectory)
    }

    static func isDatabaseName(_ name: String) -> Bool {
        let ext = (name as NSString).pathExtension.lowercased()
        return extensions.contains(ext) && !name.hasPrefix(".") && !name.contains("/")
    }

    struct Entry: Identifiable, Hashable, Sendable {
        let url: URL
        let byteCount: Int64
        let modified: Date

        var id: String { url.lastPathComponent }
        var name: String { url.lastPathComponent }
    }

    static func list(in directory: URL) -> [Entry] {
        let keys: [URLResourceKey] = [.fileSizeKey, .contentModificationDateKey, .isRegularFileKey]
        let urls = (try? FileManager.default.contentsOfDirectory(at: directory, includingPropertiesForKeys: keys)) ?? []
        return urls.compactMap { url in
            guard isDatabaseName(url.lastPathComponent),
                  let values = try? url.resourceValues(forKeys: Set(keys)), values.isRegularFile == true
            else { return nil }
            return Entry(url: url, byteCount: Int64(values.fileSize ?? 0), modified: values.contentModificationDate ?? .distantPast)
        }
        .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }

    // MARK: - Around a run

    /// Copies the project's databases into a fresh sandbox. Returns the names
    /// copied, so `persist` can tell a deleted database from one never seeded.
    @discardableResult
    static func seed(sandbox: URL, from directory: URL) -> Set<String> {
        var seeded: Set<String> = []
        for entry in list(in: directory) {
            let target = sandbox.appending(path: entry.name)
            do {
                try? FileManager.default.removeItem(at: target)
                try FileManager.default.copyItem(at: entry.url, to: target)
                seeded.insert(entry.name)
            } catch {
                continue
            }
        }
        return seeded
    }

    /// Brings the run's databases back: new and changed files are kept, a
    /// seeded database the program deleted is deleted. Links, oversized files
    /// and files that are not SQLite are ignored.
    static func persist(sandbox: URL, to directory: URL, seeded: Set<String>) {
        let manager = FileManager.default
        let keys: Set<URLResourceKey> = [.isRegularFileKey, .isSymbolicLinkKey, .fileSizeKey]
        let produced = ((try? manager.contentsOfDirectory(at: sandbox, includingPropertiesForKeys: Array(keys))) ?? [])
            .filter { url in
                guard isDatabaseName(url.lastPathComponent),
                      let values = try? url.resourceValues(forKeys: keys),
                      values.isRegularFile == true, values.isSymbolicLink != true,
                      Int64(values.fileSize ?? 0) <= maximumFileBytes
                else { return false }
                return SQLiteConnection.looksLikeDatabase(at: url)
            }
        let producedNames = Set(produced.map(\.lastPathComponent))
        guard !produced.isEmpty || !seeded.isEmpty else { return }
        try? manager.createDirectory(at: directory, withIntermediateDirectories: true)
        for url in produced {
            let target = directory.appending(path: url.lastPathComponent)
            let staging = directory.appending(path: ".incoming-\(UUID().uuidString)")
            do {
                try manager.copyItem(at: url, to: staging)
                if manager.fileExists(atPath: target.path) {
                    _ = try manager.replaceItemAt(target, withItemAt: staging)
                } else {
                    try manager.moveItem(at: staging, to: target)
                }
            } catch {
                try? manager.removeItem(at: staging)
            }
        }
        for name in seeded.subtracting(producedNames) {
            try? manager.removeItem(at: directory.appending(path: name))
        }
        announceChange()
    }

    // MARK: - From the browser

    enum StoreError: LocalizedError {
        case notADatabase(String)
        case tooLarge(String)
        case badName

        var errorDescription: String? {
            switch self {
            case let .notADatabase(name): "\(name) is not a SQLite database."
            case let .tooLarge(name): "\(name) is larger than 256 MB."
            case .badName: "A database name ends in .db, .sqlite, .sqlite3 or .db3 and has no slashes."
            }
        }
    }

    /// Copies a database picked in Files into the project.
    static func importDatabase(from source: URL, into directory: URL) throws -> URL {
        let accessing = source.startAccessingSecurityScopedResource()
        defer { if accessing { source.stopAccessingSecurityScopedResource() } }
        var name = source.lastPathComponent
        if !isDatabaseName(name) { name += ".sqlite" }
        let size = Int64((try? source.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0)
        guard size <= maximumFileBytes else { throw StoreError.tooLarge(name) }
        guard SQLiteConnection.looksLikeDatabase(at: source) else { throw StoreError.notADatabase(source.lastPathComponent) }
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let target = uniqueURL(for: name, in: directory)
        try FileManager.default.copyItem(at: source, to: target)
        announceChange()
        return target
    }

    /// An empty database, ready for a schema.
    static func createDatabase(named rawName: String, in directory: URL) throws -> URL {
        var name = rawName.trimmingCharacters(in: .whitespacesAndNewlines)
        if (name as NSString).pathExtension.isEmpty { name += ".db" }
        guard isDatabaseName(name) else { throw StoreError.badName }
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let target = uniqueURL(for: name, in: directory)
        let connection = try SQLiteConnection(path: SQLiteConnection.hostPath(of: target))
        _ = try connection.execute("PRAGMA user_version = 0")
        connection.close()
        announceChange()
        return target
    }

    static func delete(_ entry: Entry) {
        try? FileManager.default.removeItem(at: entry.url)
        announceChange()
    }

    /// The database files a project's Go sources open under /sandbox by a
    /// literal name, such as `/sandbox/tasks.db` in the SQLite template.
    /// Created empty with a new project, so they are in Files > Databases
    /// before the first run; the program's `CREATE TABLE IF NOT EXISTS`
    /// works the same on an empty file as on a missing one.
    static func databasesNamed(in files: [String: String]) -> [String] {
        var names: Set<String> = []
        for (path, source) in files where path.hasSuffix(".go") && !path.hasPrefix("vendor/") {
            var rest = source[...]
            while let start = rest.range(of: "\"/sandbox/") {
                let tail = rest[start.upperBound...]
                let name = String(tail.prefix { $0.isLetter || $0.isNumber || "._-".contains($0) })
                if isDatabaseName(name) { names.insert(name) }
                rest = tail
            }
        }
        return names.sorted()
    }

    private static func uniqueURL(for name: String, in directory: URL) -> URL {
        let base = (name as NSString).deletingPathExtension
        let ext = (name as NSString).pathExtension
        var candidate = directory.appending(path: name)
        var counter = 2
        while FileManager.default.fileExists(atPath: candidate.path) {
            candidate = directory.appending(path: "\(base)-\(counter).\(ext)")
            counter += 1
        }
        return candidate
    }
}
