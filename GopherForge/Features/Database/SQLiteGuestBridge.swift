import Foundation

/// The host half of `gopherforge.app/sqlite`, the database/sql driver a Go
/// program uses on this device.
///
/// A WASI guest has files but no SQLite of its own that the phone could
/// compile in reasonable time, so the driver hands each statement to the
/// system SQLite through two imported functions:
///
///     gopherforge_sqlite.call(request *byte, length u32) -> i32
///     gopherforge_sqlite.read(buffer *byte, capacity u32) -> i32
///
/// `call` takes a JSON request and returns the length of the JSON response,
/// which `read` then copies into guest memory. Calls are synchronous on the
/// interpreter's thread, so the guest cannot act between a check made here
/// and the statement it guards.
///
/// The program can only open databases inside its own sandbox directory.
final class SQLiteGuestBridge: @unchecked Sendable {
    /// Where `/sandbox` lives on the host, or nil when this run offers no
    /// database (the request is then answered with an error, not a trap).
    private let root: URL?
    private var connections: [Int: SQLiteConnection] = [:]
    private var nextID = 1
    private var pending = Data()

    static let guestRoot = "/sandbox"
    static let maximumDatabaseBytes: Int64 = 256 * 1_024 * 1_024
    static let maximumResponseBytes = 32 * 1_024 * 1_024
    static let maximumConnections = 16

    init(root: URL?) {
        // The real path, not `resolvingSymlinksInPath()`: on a device that
        // turns /private/var/… back into /var/…, a link SQLite refuses.
        self.root = root.map(SQLiteConnection.realDirectory)
    }

    deinit { closeAll() }

    func closeAll() {
        for connection in connections.values { connection.close() }
        connections.removeAll()
    }

    // MARK: - Wire format

    struct Request: Decodable {
        var op: String
        var conn: Int?
        var name: String?
        var sql: String?
        var args: [WireArgument]?
    }

    struct WireArgument: Codable, Equatable {
        var n: String?
        var t: String
        var v: WireScalar?
    }

    /// A JSON scalar that keeps 64-bit integers exact: integers travel as
    /// strings, because JSON numbers are doubles in too many decoders.
    enum WireScalar: Codable, Equatable {
        case string(String)
        case number(Double)

        init(from decoder: Decoder) throws {
            let container = try decoder.singleValueContainer()
            if let string = try? container.decode(String.self) {
                self = .string(string)
            } else {
                self = .number(try container.decode(Double.self))
            }
        }

        func encode(to encoder: Encoder) throws {
            var container = encoder.singleValueContainer()
            switch self {
            case let .string(string): try container.encode(string)
            case let .number(number): try container.encode(number)
            }
        }
    }

    struct Response: Encodable {
        var error: String?
        var conn: Int?
        var columns: [String]?
        var types: [String]?
        var rows: [[WireArgument]]?
        var changes: Int?
        var lastID: String?
    }

    static func wire(_ value: SQLiteValue) -> WireArgument {
        switch value {
        case .null: WireArgument(t: "n")
        case let .integer(number): WireArgument(t: "i", v: .string(String(number)))
        case let .real(number): WireArgument(t: "f", v: .number(number))
        case let .text(text): WireArgument(t: "s", v: .string(text))
        case let .blob(data): WireArgument(t: "b", v: .string(data.base64EncodedString()))
        }
    }

    static func value(_ argument: WireArgument) throws -> SQLiteValue {
        switch (argument.t, argument.v) {
        case ("n", _): return .null
        case let ("i", .string(text)?):
            guard let number = Int64(text) else { break }
            return .integer(number)
        case let ("f", .number(number)?): return .real(number)
        case let ("s", .string(text)?): return .text(text)
        case let ("b", .string(text)?):
            guard let data = Data(base64Encoded: text) else { break }
            return .blob(data)
        default: break
        }
        throw SQLiteError(code: 1, message: "The driver sent a value this bridge does not understand.")
    }

    // MARK: - Host functions

    /// Handles one request and keeps its response for `read`. Returns the
    /// response length.
    func call(_ requestData: Data) -> Int32 {
        let response: Response
        do {
            let request = try JSONDecoder().decode(Request.self, from: requestData)
            response = try handle(request)
        } catch {
            response = Response(error: (error as? LocalizedError)?.errorDescription ?? "\(error)")
        }
        var encoded = (try? JSONEncoder().encode(response)) ?? Data(#"{"error":"encoding failed"}"#.utf8)
        if encoded.count > Self.maximumResponseBytes {
            encoded = Data(#"{"error":"The result is larger than 32 MB. Add a LIMIT, or select fewer columns."}"#.utf8)
        }
        pending = encoded
        return Int32(encoded.count)
    }

    /// Copies the pending response into `buffer` and clears it.
    func read(into buffer: UnsafeMutableRawBufferPointer) -> Int32 {
        let count = min(buffer.count, pending.count)
        pending.copyBytes(to: buffer.bindMemory(to: UInt8.self), count: count)
        pending = Data()
        return Int32(count)
    }

    private func handle(_ request: Request) throws -> Response {
        switch request.op {
        case "open":
            guard var root else {
                throw SQLiteError(code: 1, message: "SQLite is available when a project runs, not here.")
            }
            // The sandbox may have been created after this bridge was.
            root = SQLiteConnection.realDirectory(root)
            guard connections.count < Self.maximumConnections else {
                throw SQLiteError(code: 1, message: "Too many open SQLite connections; close some (db.SetMaxOpenConns helps).")
            }
            let (target, pragmas, readOnly) = try Self.resolve(request.name ?? "", root: root)
            try Self.refuseSymlinks(in: root)
            let connection = try SQLiteConnection(path: target, readOnly: readOnly)
            connection.confine(maximumBytes: Self.maximumDatabaseBytes)
            for pragma in pragmas {
                _ = try connection.execute("PRAGMA \(pragma)")
            }
            let id = nextID
            nextID += 1
            connections[id] = connection
            return Response(conn: id)

        case "close":
            if let id = request.conn { connections.removeValue(forKey: id)?.close() }
            return Response()

        case "exec", "query":
            guard let id = request.conn, let connection = connections[id] else {
                throw SQLiteError(code: 21, message: "The connection is closed.")
            }
            if let root { try Self.refuseSymlinks(in: root) }
            let arguments = try (request.args ?? []).map { SQLiteConnection.Argument(name: $0.n, value: try Self.value($0)) }
            let results = try connection.executeScript(request.sql ?? "", arguments: arguments, rowLimit: 1_000_000)
            let last = results.last ?? SQLiteResult()
            if request.op == "exec" {
                return Response(changes: last.changes, lastID: String(last.lastInsertRowID))
            }
            // A query answers with the last statement that returned columns.
            let answer = results.last { !$0.columns.isEmpty } ?? last
            return Response(
                columns: answer.columns,
                types: answer.declaredTypes,
                rows: answer.rows.map { $0.map(Self.wire) }
            )

        default:
            throw SQLiteError(code: 1, message: "Unknown request \(request.op).")
        }
    }

    // MARK: - Confinement

    /// Turns a data source name into a host path inside `root`.
    ///
    /// Accepts what Go programs write for the common drivers: `app.db`,
    /// `/sandbox/app.db`, `file:app.db?mode=ro`, `:memory:`, and modernc's
    /// `_pragma=name(value)` parameters, which are applied after opening.
    static func resolve(_ name: String, root: URL) throws -> (path: String, pragmas: [String], readOnly: Bool) {
        var path = name
        var query = ""
        if path.hasPrefix("file:") {
            path.removeFirst("file:".count)
            if path.hasPrefix("//") { path.removeFirst(2) }
        }
        if let mark = path.firstIndex(of: "?") {
            query = String(path[path.index(after: mark)...])
            path = String(path[..<mark])
        }
        var pragmas: [String] = []
        var readOnly = false
        var memory = path == ":memory:" || path.isEmpty
        for pair in query.split(separator: "&") {
            let parts = pair.split(separator: "=", maxSplits: 1).map { String($0).removingPercentEncoding ?? String($0) }
            guard parts.count == 2 else { continue }
            switch parts[0] {
            case "_pragma":
                // name(value) or name=value, letters, digits and underscores only.
                let allowed = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: "_()=-"))
                guard parts[1].unicodeScalars.allSatisfy(allowed.contains) else {
                    throw SQLiteError(code: 1, message: "Unsupported _pragma value \(parts[1]).")
                }
                let pragma = parts[1].replacingOccurrences(of: "(", with: " = ").replacingOccurrences(of: ")", with: "")
                guard !pragma.lowercased().hasPrefix("temp_store_directory"),
                      !pragma.lowercased().hasPrefix("data_store_directory") else {
                    throw SQLiteError(code: 1, message: "That pragma is not available here.")
                }
                pragmas.append(pragma)
            case "mode":
                if parts[1] == "ro" { readOnly = true }
                if parts[1] == "memory" { memory = true }
            default:
                continue // nolock, cache, _txlock and friends need nothing here
            }
        }
        if memory { return (":memory:", pragmas, false) }

        let relative: String
        if path.hasPrefix(guestRoot + "/") {
            relative = String(path.dropFirst(guestRoot.count + 1))
        } else if path.hasPrefix("/") {
            throw SQLiteError(code: 14, message: "Only files under \(guestRoot) can be opened; \(path) is outside it.")
        } else {
            relative = path.hasPrefix("./") ? String(path.dropFirst(2)) : path
        }
        let components = relative.split(separator: "/")
        guard !relative.isEmpty, !components.contains(".."), !components.contains("."), !relative.contains("\0") else {
            throw SQLiteError(code: 14, message: "\(name) is not a database path inside \(guestRoot).")
        }
        // Joined by hand: the components are already checked, and
        // standardizing the URL could rewrite /private/var back to /var.
        let target = root.path + "/" + components.joined(separator: "/")
        guard target.hasPrefix(root.path + "/") else {
            throw SQLiteError(code: 14, message: "\(name) resolves outside \(guestRoot).")
        }
        return (target, pragmas, readOnly)
    }

    /// The guest can create symbolic links through WASI. One named like a
    /// database or its journal would let SQLite write outside the sandbox,
    /// so any link at all in the sandbox stops database access.
    static func refuseSymlinks(in root: URL) throws {
        guard let walker = FileManager.default.enumerator(
            at: root, includingPropertiesForKeys: [.isSymbolicLinkKey], options: []
        ) else { return }
        var seen = 0
        for case let url as URL in walker {
            seen += 1
            if seen > 4_096 { throw SQLiteError(code: 14, message: "The sandbox holds too many files to check.") }
            if (try? url.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink) == true {
                throw SQLiteError(code: 14, message: "Symbolic links in \(guestRoot) are not allowed while SQLite is in use.")
            }
        }
    }
}
