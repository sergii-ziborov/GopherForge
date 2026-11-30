import Foundation
import SQLite3

/// One value as SQLite stores it: the five storage classes, nothing more.
enum SQLiteValue: Equatable, Sendable, Hashable {
    case null
    case integer(Int64)
    case real(Double)
    case text(String)
    case blob(Data)

    /// How the browser shows a cell. Blobs are summarised, never dumped.
    var display: String {
        switch self {
        case .null: "NULL"
        case let .integer(value): String(value)
        case let .real(value): String(value)
        case let .text(value): value
        case let .blob(data): "BLOB · \(ByteCountFormatter.string(fromByteCount: Int64(data.count), countStyle: .file))"
        }
    }

    var isNull: Bool { self == .null }
}

/// What one statement produced.
struct SQLiteResult: Equatable, Sendable {
    var columns: [String] = []
    /// Declared column types, empty where an expression has none.
    var declaredTypes: [String] = []
    var rows: [[SQLiteValue]] = []
    var changes: Int = 0
    var lastInsertRowID: Int64 = 0
    /// The row limit cut the result short.
    var truncated = false
}

struct SQLiteError: LocalizedError, Equatable {
    let code: Int32
    let message: String

    var errorDescription: String? { message }
}

/// A connection to a database file through the system SQLite.
///
/// Used by two callers with different trust: the database browser, where the
/// person is the author of every statement, and the bridge a Go program calls,
/// which is confined to its sandbox. Confinement is applied by
/// `confine(to:)`, not assumed.
final class SQLiteConnection {
    private var handle: OpaquePointer?
    let path: String

    /// SQLite's own "the string is transient, copy it" destructor.
    private static let transient = unsafeBitCast(-1, to: sqlite3_destructor_type.self)

    init(path: String, readOnly: Bool = false, create: Bool = true, noFollow: Bool = true) throws {
        self.path = path
        var flags = readOnly ? SQLITE_OPEN_READONLY : SQLITE_OPEN_READWRITE
        if create, !readOnly { flags |= SQLITE_OPEN_CREATE }
        flags |= SQLITE_OPEN_FULLMUTEX
        if noFollow { flags |= SQLITE_OPEN_NOFOLLOW }
        var db: OpaquePointer?
        let status = sqlite3_open_v2(path, &db, flags, nil)
        guard status == SQLITE_OK, let db else {
            let message = db.map { String(cString: sqlite3_errmsg($0)) } ?? "could not open the database"
            if let db { sqlite3_close_v2(db) }
            throw SQLiteError(code: status, message: message)
        }
        handle = db
        sqlite3_busy_timeout(db, 3_000)
        sqlite3_extended_result_codes(db, 1)
    }

    deinit { close() }

    /// The path to hand SQLite for a file in a folder the app owns.
    ///
    /// Connections open with SQLITE_OPEN_NOFOLLOW, which refuses a link in
    /// any component of the path, not only the last. On an iPhone the app's
    /// container is /private/var/mobile/…, Foundation hands it out as
    /// /var/mobile/…, and /var is a link, so every open failed there with
    /// "unable to open database file" (the simulator's paths have no link).
    /// `resolvingSymlinksInPath()` does not help: it strips /private again.
    /// realpath(3) gives the folder's real path; the file name is appended
    /// as is, so a link in its place is still refused.
    static func hostPath(of file: URL) -> String {
        realDirectory(file.deletingLastPathComponent()).appending(path: file.lastPathComponent).path
    }

    /// The real path of an existing folder, or the folder as given when it
    /// cannot be resolved (it does not exist yet).
    static func realDirectory(_ directory: URL) -> URL {
        guard let resolved = realpath(directory.path, nil) else { return directory.standardizedFileURL }
        defer { free(resolved) }
        return URL(fileURLWithPath: String(cString: resolved), isDirectory: true)
    }

    func close() {
        if let handle { sqlite3_close_v2(handle) }
        handle = nil
    }

    var isOpen: Bool { handle != nil }

    /// Closes the doors a guest program could use to reach past its sandbox:
    /// no ATTACH (which is also how `VACUUM INTO` writes a new file), no
    /// directory pragmas, no hand-edited schema, and a size ceiling.
    func confine(maximumBytes: Int64) {
        guard let handle else { return }
        sqlite3_limit(handle, SQLITE_LIMIT_ATTACHED, 0)
        sqlite3_limit(handle, SQLITE_LIMIT_LENGTH, 64 * 1_024 * 1_024)
        sqlite3_limit(handle, SQLITE_LIMIT_SQL_LENGTH, 8 * 1_024 * 1_024)
        // Extension loading is off unless enabled through the C API, which
        // nothing here calls; `load_extension()` therefore fails in SQL.
        sqlite3_set_authorizer(handle, { _, action, first, _, _, _ in
            switch action {
            case SQLITE_ATTACH, SQLITE_DETACH:
                return SQLITE_DENY
            case SQLITE_PRAGMA:
                // Both name a directory SQLite will write into.
                // writable_schema is the one that edits sqlite_schema by hand.
                let name = first.map { String(cString: $0).lowercased() } ?? ""
                let refused: Set = ["temp_store_directory", "data_store_directory", "writable_schema"]
                return refused.contains(name) ? SQLITE_DENY : SQLITE_OK
            default:
                return SQLITE_OK
            }
        }, nil)
        let pageSize = (try? execute("PRAGMA page_size").rows.first?.first).flatMap { value -> Int64? in
            if case let .integer(size) = value { return size }
            return nil
        } ?? 4_096
        _ = try? execute("PRAGMA max_page_count = \(max(1, maximumBytes / max(pageSize, 512)))")
        _ = try? execute("PRAGMA trusted_schema = OFF")
    }

    // MARK: - Running SQL

    struct Argument: Equatable, Sendable {
        /// `:name`, `@name` or `$name` without the sigil, for a named argument.
        var name: String?
        var value: SQLiteValue
    }

    /// Runs a single statement, or the first of several.
    func execute(_ sql: String, _ arguments: [SQLiteValue] = [], rowLimit: Int = 10_000) throws -> SQLiteResult {
        try executeScript(sql, arguments: arguments.map { Argument(value: $0) }, rowLimit: rowLimit).last ?? SQLiteResult()
    }

    /// Runs every statement in `sql`, in order. Positional arguments are
    /// consumed across statements the way Go's pure-Go SQLite driver does it,
    /// so a migration with several statements and a handful of `?` works the
    /// same here as on a server.
    func executeScript(_ sql: String, arguments: [Argument] = [], rowLimit: Int = 10_000) throws -> [SQLiteResult] {
        guard let handle else { throw SQLiteError(code: SQLITE_MISUSE, message: "The database is closed.") }
        var results: [SQLiteResult] = []
        var positional = arguments.filter { $0.name == nil }.makeIterator()
        let named = Dictionary(arguments.compactMap { argument in argument.name.map { ($0, argument.value) } },
                               uniquingKeysWith: { _, last in last })

        try sql.withCString { start in
            var cursor: UnsafePointer<CChar>? = start
            while let remaining = cursor, remaining.pointee != 0 {
                var statement: OpaquePointer?
                var tail: UnsafePointer<CChar>?
                let status = sqlite3_prepare_v2(handle, remaining, -1, &statement, &tail)
                guard status == SQLITE_OK else { throw error(status) }
                cursor = tail
                guard let statement else { continue } // whitespace or a comment
                defer { sqlite3_finalize(statement) }

                let parameterCount = sqlite3_bind_parameter_count(statement)
                if parameterCount > 0 {
                    for index in 1...parameterCount {
                        let value: SQLiteValue
                        if let rawName = sqlite3_bind_parameter_name(statement, index) {
                            let name = String(String(cString: rawName).dropFirst())
                            if let match = named[name] {
                                value = match
                            } else if Int(name) != nil, let next = positional.next() {
                                value = next.value // ?NNN
                            } else {
                                throw SQLiteError(code: SQLITE_RANGE, message: "No value was given for parameter \(String(cString: rawName)).")
                            }
                        } else if let next = positional.next() {
                            value = next.value
                        } else {
                            throw SQLiteError(code: SQLITE_RANGE, message: "The statement expects \(parameterCount) arguments and fewer were given.")
                        }
                        try bind(value, at: index, in: statement)
                    }
                }
                results.append(try step(statement, handle: handle, rowLimit: rowLimit))
            }
        }
        return results
    }

    private func bind(_ value: SQLiteValue, at index: Int32, in statement: OpaquePointer) throws {
        let status: Int32
        switch value {
        case .null: status = sqlite3_bind_null(statement, index)
        case let .integer(number): status = sqlite3_bind_int64(statement, index, number)
        case let .real(number): status = sqlite3_bind_double(statement, index, number)
        case let .text(text): status = sqlite3_bind_text(statement, index, text, -1, Self.transient)
        case let .blob(data):
            status = data.withUnsafeBytes { bytes in
                sqlite3_bind_blob64(statement, index, bytes.baseAddress, sqlite3_uint64(data.count), Self.transient)
            }
        }
        guard status == SQLITE_OK else { throw error(status) }
    }

    private func step(_ statement: OpaquePointer, handle: OpaquePointer, rowLimit: Int) throws -> SQLiteResult {
        var result = SQLiteResult()
        let columnCount = sqlite3_column_count(statement)
        for column in 0..<columnCount {
            result.columns.append(String(cString: sqlite3_column_name(statement, column)))
            result.declaredTypes.append(sqlite3_column_decltype(statement, column).map { String(cString: $0) } ?? "")
        }
        while true {
            let status = sqlite3_step(statement)
            if status == SQLITE_DONE { break }
            guard status == SQLITE_ROW else { throw error(status) }
            guard result.rows.count < rowLimit else {
                result.truncated = true
                break
            }
            var row: [SQLiteValue] = []
            row.reserveCapacity(Int(columnCount))
            for column in 0..<columnCount {
                row.append(value(of: statement, column: column))
            }
            result.rows.append(row)
        }
        result.changes = Int(sqlite3_changes(handle))
        result.lastInsertRowID = sqlite3_last_insert_rowid(handle)
        return result
    }

    private func value(of statement: OpaquePointer, column: Int32) -> SQLiteValue {
        switch sqlite3_column_type(statement, column) {
        case SQLITE_INTEGER: return .integer(sqlite3_column_int64(statement, column))
        case SQLITE_FLOAT: return .real(sqlite3_column_double(statement, column))
        case SQLITE_TEXT:
            guard let text = sqlite3_column_text(statement, column) else { return .text("") }
            return .text(String(cString: text))
        case SQLITE_BLOB:
            let count = Int(sqlite3_column_bytes(statement, column))
            guard count > 0, let bytes = sqlite3_column_blob(statement, column) else { return .blob(Data()) }
            return .blob(Data(bytes: bytes, count: count))
        default:
            return .null
        }
    }

    private func error(_ status: Int32) -> SQLiteError {
        let message = handle.map { String(cString: sqlite3_errmsg($0)) } ?? String(cString: sqlite3_errstr(status))
        return SQLiteError(code: status, message: message)
    }

    /// `true` when the first 16 bytes are SQLite's file header. An empty file
    /// is also a valid, empty database.
    static func looksLikeDatabase(at url: URL) -> Bool {
        guard let handle = try? FileHandle(forReadingFrom: url) else { return false }
        defer { try? handle.close() }
        let header = (try? handle.read(upToCount: 16)) ?? Data()
        return header.isEmpty || header == Data("SQLite format 3\u{0}".utf8)
    }
}
