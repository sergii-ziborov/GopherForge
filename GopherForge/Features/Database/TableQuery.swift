import Foundation

/// What the data view asks of a table: filters, a quick search across every
/// column, an order, and a page.
///
/// Values always travel as bound parameters, never pasted into the SQL, so a
/// quote in a filter is a quote and not the end of the statement. `display`
/// writes the same query with literals, for someone to copy into the console.
struct TableQuery: Equatable, Sendable {
    enum Operator: String, CaseIterable, Identifiable, Sendable {
        case equals = "="
        case notEquals = "≠"
        case contains = "contains"
        case startsWith = "starts with"
        case endsWith = "ends with"
        case greater = ">"
        case greaterOrEqual = "≥"
        case less = "<"
        case lessOrEqual = "≤"
        case isNull = "is NULL"
        case isNotNull = "is not NULL"

        var id: String { rawValue }
        var takesValue: Bool { self != .isNull && self != .isNotNull }
    }

    struct Filter: Identifiable, Equatable, Sendable {
        var id = UUID()
        var column: String
        var op: Operator = .equals
        var value = ""
    }

    var filters: [Filter] = []
    /// AND when true, OR when false.
    var matchAll = true
    /// Shown rows contain this text in some column.
    var search = ""
    var sortColumn: String?
    var ascending = true

    var isFiltered: Bool { !filters.isEmpty || !search.trimmingCharacters(in: .whitespaces).isEmpty }

    /// The rowid travels as the first column under this name, so a row can be
    /// edited even when the grid does not show the rowid.
    static let rowIDColumn = "__gopherforge_rowid"

    /// `WHERE …` (or "") and its arguments.
    func whereClause(for table: SQLiteSchema.Table) -> (sql: String, arguments: [SQLiteConnection.Argument]) {
        var conditions: [String] = []
        var arguments: [SQLiteConnection.Argument] = []
        for (index, filter) in filters.enumerated() {
            guard let column = table.column(named: filter.column) else { continue }
            let name = SQLiteSchema.quoted(column.name)
            let parameter = "f\(index)"
            switch filter.op {
            case .isNull: conditions.append("\(name) IS NULL"); continue
            case .isNotNull: conditions.append("\(name) IS NOT NULL"); continue
            case .contains, .startsWith, .endsWith:
                let escaped = Self.likeEscaped(filter.value)
                let pattern = filter.op == .contains ? "%\(escaped)%" : filter.op == .startsWith ? "\(escaped)%" : "%\(escaped)"
                conditions.append("\(name) LIKE :\(parameter) ESCAPE '\\'")
                arguments.append(.init(name: parameter, value: .text(pattern)))
            default:
                let comparison = [Operator.equals: "=", .notEquals: "!=", .greater: ">", .greaterOrEqual: ">=",
                                  .less: "<", .lessOrEqual: "<="][filter.op] ?? "="
                conditions.append("\(name) \(comparison) :\(parameter)")
                arguments.append(.init(name: parameter, value: .parse(filter.value, affinity: column.affinity)))
            }
        }
        var clauses = conditions.isEmpty ? [] : ["(" + conditions.joined(separator: matchAll ? " AND " : " OR ") + ")"]
        let text = search.trimmingCharacters(in: .whitespaces)
        if !text.isEmpty, !table.columns.isEmpty {
            clauses.append("(" + table.columns.map { "CAST(\(SQLiteSchema.quoted($0.name)) AS TEXT) LIKE :q ESCAPE '\\'" }
                .joined(separator: " OR ") + ")")
            arguments.append(.init(name: "q", value: .text("%\(Self.likeEscaped(text))%")))
        }
        return (clauses.isEmpty ? "" : " WHERE " + clauses.joined(separator: " AND "), arguments)
    }

    /// One page of rows, the rowid (when there is one) first.
    func select(from table: SQLiteSchema.Table, limit: Int, offset: Int) -> (sql: String, arguments: [SQLiteConnection.Argument]) {
        let filter = whereClause(for: table)
        let rowID = table.rowIDAlias.map { "\($0) AS \(Self.rowIDColumn), " } ?? ""
        var sql = "SELECT \(rowID)* FROM \(SQLiteSchema.quoted(table.name))" + filter.sql
        if let sortColumn, table.column(named: sortColumn) != nil {
            sql += " ORDER BY \(SQLiteSchema.quoted(sortColumn)) \(ascending ? "ASC" : "DESC")"
        } else if let alias = table.rowIDAlias {
            sql += " ORDER BY \(alias)"
        }
        return (sql + " LIMIT \(limit) OFFSET \(offset)", filter.arguments)
    }

    func count(in table: SQLiteSchema.Table) -> (sql: String, arguments: [SQLiteConnection.Argument]) {
        let filter = whereClause(for: table)
        return ("SELECT count(*) FROM \(SQLiteSchema.quoted(table.name))" + filter.sql, filter.arguments)
    }

    /// The query as someone would type it, values written in.
    func display(for table: SQLiteSchema.Table) -> String {
        let built = select(from: table, limit: 100, offset: 0)
        var sql = built.sql.replacingOccurrences(
            of: "\(table.rowIDAlias.map { "\($0) AS \(Self.rowIDColumn), " } ?? "")", with: ""
        )
        // One pass over the parameters, so a value that itself contains
        // ":q" is never rewritten by a later replacement.
        let values = Dictionary(built.arguments.compactMap { argument in argument.name.map { ($0, argument.value) } },
                                uniquingKeysWith: { first, _ in first })
        var written = ""
        var rest = sql[...]
        while let colon = rest.firstIndex(of: ":") {
            written += rest[..<colon]
            let nameEnd = rest[rest.index(after: colon)...].firstIndex { !($0.isLetter || $0.isNumber) } ?? rest.endIndex
            let name = String(rest[rest.index(after: colon)..<nameEnd])
            written += values[name].map(SQLiteSchema.literal) ?? ":" + name
            rest = rest[nameEnd...]
        }
        sql = written + rest
        return sql + ";"
    }

    /// A LIKE pattern that matches the text literally, with \ as the escape.
    static func likeEscaped(_ text: String) -> String {
        text.replacingOccurrences(of: "\\", with: "\\\\")
            .replacingOccurrences(of: "%", with: "\\%")
            .replacingOccurrences(of: "_", with: "\\_")
    }
}

/// Which row an edit is about.
enum SQLiteRowKey: Hashable, Sendable {
    case rowID(Int64)
    /// Primary key values in key order, for WITHOUT ROWID tables.
    case primaryKey([SQLiteValue])

    /// The key of a row read by `TableQuery.select`.
    static func of(row: [SQLiteValue], columns: [String], in table: SQLiteSchema.Table) -> SQLiteRowKey? {
        if columns.first == TableQuery.rowIDColumn, let id = row.first?.integerValue { return .rowID(id) }
        let key = table.primaryKey
        guard !key.isEmpty else { return nil }
        let values = key.compactMap { name in columns.firstIndex(of: name).map { row[$0] } }
        return values.count == key.count ? .primaryKey(values) : nil
    }
}

/// The statements behind editing rows, indexes and columns.
enum SQLiteEdit {
    typealias Statement = (sql: String, arguments: [SQLiteConnection.Argument])

    static func update(_ table: SQLiteSchema.Table, key: SQLiteRowKey, values: [(String, SQLiteValue)]) -> Statement? {
        let editable = values.filter { name, _ in table.column(named: name).map { !$0.generated } ?? false }
        guard !editable.isEmpty, let condition = match(key, in: table) else { return nil }
        let assignments = editable.map { "\(SQLiteSchema.quoted($0.0)) = ?" }.joined(separator: ", ")
        return ("UPDATE \(SQLiteSchema.quoted(table.name)) SET \(assignments) WHERE \(condition.sql)",
                editable.map { .init(value: $0.1) } + condition.arguments)
    }

    static func insert(_ table: SQLiteSchema.Table, values: [(String, SQLiteValue)]) -> Statement {
        let given = values.filter { name, _ in table.column(named: name).map { !$0.generated } ?? false }
        guard !given.isEmpty else { return ("INSERT INTO \(SQLiteSchema.quoted(table.name)) DEFAULT VALUES", []) }
        let names = given.map { SQLiteSchema.quoted($0.0) }.joined(separator: ", ")
        let marks = Array(repeating: "?", count: given.count).joined(separator: ", ")
        return ("INSERT INTO \(SQLiteSchema.quoted(table.name)) (\(names)) VALUES (\(marks))", given.map { .init(value: $0.1) })
    }

    static func delete(_ table: SQLiteSchema.Table, key: SQLiteRowKey) -> Statement? {
        guard let condition = match(key, in: table) else { return nil }
        return ("DELETE FROM \(SQLiteSchema.quoted(table.name)) WHERE \(condition.sql)", condition.arguments)
    }

    private static func match(_ key: SQLiteRowKey, in table: SQLiteSchema.Table) -> Statement? {
        switch key {
        case let .rowID(id):
            guard let alias = table.rowIDAlias else { return nil }
            return ("\(alias) = ?", [.init(value: .integer(id))])
        case let .primaryKey(values):
            let names = table.primaryKey
            guard names.count == values.count, !names.isEmpty else { return nil }
            return (names.map { "\(SQLiteSchema.quoted($0)) IS ?" }.joined(separator: " AND "), values.map { .init(value: $0) })
        }
    }

    /// `CREATE [UNIQUE] INDEX` for columns in order, optionally partial.
    static func createIndex(named name: String, on table: String, columns: [(name: String, descending: Bool)],
                            unique: Bool, where condition: String = "") -> String {
        let keys = columns.map { SQLiteSchema.quoted($0.name) + ($0.descending ? " DESC" : "") }.joined(separator: ", ")
        let partial = condition.trimmingCharacters(in: .whitespacesAndNewlines)
        return "CREATE \(unique ? "UNIQUE " : "")INDEX \(SQLiteSchema.quoted(name)) ON \(SQLiteSchema.quoted(table)) (\(keys))"
            + (partial.isEmpty ? "" : " WHERE \(partial)")
    }

    static func dropIndex(named name: String) -> String { "DROP INDEX \(SQLiteSchema.quoted(name))" }

    /// A name in the usual idx_table_columns style.
    static func suggestedIndexName(table: String, columns: [String], unique: Bool) -> String {
        let parts = ([table] + columns).map { $0.lowercased().map { $0.isLetter || $0.isNumber ? $0 : "_" } }.map { String($0) }
        return (unique ? "ux_" : "idx_") + parts.joined(separator: "_")
    }

    enum ReferentialAction: String, CaseIterable, Identifiable, Sendable {
        case noAction = "NO ACTION", cascade = "CASCADE", setNull = "SET NULL", restrict = "RESTRICT", setDefault = "SET DEFAULT"
        var id: String { rawValue }
    }

    /// `ALTER TABLE … ADD COLUMN`, with a foreign key when `references` is set.
    /// SQLite adds a column with a REFERENCES clause only if its default is
    /// NULL, which is why this never writes one for a key column.
    static func addColumn(to table: String, name: String, type: String, defaultValue: String = "",
                          references: (table: String, column: String)? = nil,
                          onDelete: ReferentialAction = .noAction, onUpdate: ReferentialAction = .noAction) -> String {
        var sql = "ALTER TABLE \(SQLiteSchema.quoted(table)) ADD COLUMN \(SQLiteSchema.quoted(name))"
        let declared = type.trimmingCharacters(in: .whitespaces)
        if !declared.isEmpty { sql += " \(declared)" }
        if let references {
            sql += " REFERENCES \(SQLiteSchema.quoted(references.table))(\(SQLiteSchema.quoted(references.column)))"
            if onDelete != .noAction { sql += " ON DELETE \(onDelete.rawValue)" }
            if onUpdate != .noAction { sql += " ON UPDATE \(onUpdate.rawValue)" }
        } else if !defaultValue.trimmingCharacters(in: .whitespaces).isEmpty {
            sql += " DEFAULT \(defaultValue.trimmingCharacters(in: .whitespaces))"
        }
        return sql
    }
}
