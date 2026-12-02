import Foundation

/// What a database contains, read through SQLite's own PRAGMA functions: the
/// tables and views, their columns, keys and indexes, and the triggers.
///
/// The browser's structure pages, schema search, completion and relationship
/// diagram are all built from this one snapshot, so they never disagree.
struct SQLiteSchema: Equatable, Sendable {
    /// How SQLite converts a value stored in a column with this declared
    /// type (https://www.sqlite.org/datatype3.html#determination_of_column_affinity).
    enum Affinity: String, Sendable {
        case integer = "INTEGER", text = "TEXT", blob = "BLOB", real = "REAL", numeric = "NUMERIC"

        init(declaredType: String) {
            let type = declaredType.uppercased()
            if type.contains("INT") {
                self = .integer
            } else if type.contains("CHAR") || type.contains("CLOB") || type.contains("TEXT") {
                self = .text
            } else if type.contains("BLOB") || type.isEmpty {
                self = .blob
            } else if type.contains("REAL") || type.contains("FLOA") || type.contains("DOUB") {
                self = .real
            } else {
                self = .numeric
            }
        }
    }

    struct Column: Equatable, Sendable, Hashable {
        let name: String
        let type: String
        let notNull: Bool
        /// The DEFAULT expression as written, nil when there is none.
        let defaultValue: String?
        /// 1-based position in the primary key, 0 when not part of it.
        let primaryKey: Int
        /// A generated column: computed by SQLite, never written.
        let generated: Bool

        var affinity: Affinity { Affinity(declaredType: type) }
    }

    struct ForeignKey: Equatable, Sendable, Hashable {
        let from: [String]
        let table: String
        /// The referenced columns; the parent's primary key when the
        /// constraint names none.
        let to: [String]
        let onUpdate: String
        let onDelete: String
    }

    struct Index: Equatable, Sendable, Hashable {
        let name: String
        let unique: Bool
        /// "c" for CREATE INDEX, "u" for a UNIQUE constraint, "pk" for the key.
        let origin: String
        let partial: Bool
        /// Key columns in order; an expression shows as "<expression>".
        let columns: [String]
        let sql: String

        /// Made by SQLite for a constraint: it goes when the constraint goes.
        var isAutomatic: Bool { origin != "c" }
    }

    struct Table: Equatable, Sendable, Identifiable {
        enum Kind: String, Sendable { case table, view, virtual }

        let name: String
        let kind: Kind
        let sql: String
        let columns: [Column]
        let foreignKeys: [ForeignKey]
        let indexes: [Index]
        let withoutRowID: Bool
        let strict: Bool
        let rowCount: Int64?

        var id: String { name }

        var primaryKey: [String] {
            columns.filter { $0.primaryKey > 0 }.sorted { $0.primaryKey < $1.primaryKey }.map(\.name)
        }

        /// How a row is addressed for editing: rowid under a name no column
        /// hides, or nil (WITHOUT ROWID tables use their primary key; views
        /// cannot be edited at all).
        var rowIDAlias: String? {
            guard kind != .view, !withoutRowID else { return nil }
            let names = Set(columns.map { $0.name.lowercased() })
            return ["rowid", "_rowid_", "oid"].first { !names.contains($0) }
        }

        var isEditable: Bool { kind != .view && (rowIDAlias != nil || !primaryKey.isEmpty) }

        func column(named name: String) -> Column? { columns.first { $0.name == name } }

        func foreignKey(for column: String) -> ForeignKey? { foreignKeys.first { $0.from.contains(column) } }
    }

    struct Trigger: Equatable, Sendable, Hashable {
        let name: String
        let table: String
        let sql: String
    }

    var tables: [Table] = []
    var triggers: [Trigger] = []

    func table(named name: String) -> Table? { tables.first { $0.name == name } }

    /// Every table, view and column name, for completion.
    var identifiers: [String] {
        var seen = Set<String>()
        return (tables.map(\.name) + tables.flatMap { $0.columns.map(\.name) }).filter { seen.insert($0).inserted }
    }
}

extension SQLiteSchema {
    /// Reads the schema of the main database. Internal tables (sqlite_*, and
    /// the shadow tables behind FTS5 and R-Tree) are left out.
    static func load(from connection: SQLiteConnection, countRows: Bool = true) throws -> SQLiteSchema {
        let listed = try connection.execute("SELECT name, type, wr, strict FROM pragma_table_list WHERE schema = 'main'")
        let definitions = try connection.execute("SELECT name, coalesce(sql, '') FROM sqlite_schema")
        var sql: [String: String] = [:]
        for row in definitions.rows { sql[row[0].display] = row[1].display }

        var tables: [Table] = []
        for row in listed.rows {
            let name = row[0].display
            guard !name.lowercased().hasPrefix("sqlite_") else { continue }
            let kind: Table.Kind
            switch row[1].display {
            case "table": kind = .table
            case "view": kind = .view
            case "virtual": kind = .virtual
            default: continue // shadow tables belong to their virtual table
            }
            tables.append(try table(name, kind: kind, sql: sql[name] ?? "", withoutRowID: row[2] == .integer(1),
                                    strict: row[3] == .integer(1), countRows: countRows, in: connection))
        }
        tables.sort { ($0.kind == .view ? 1 : 0, $0.name.lowercased()) < ($1.kind == .view ? 1 : 0, $1.name.lowercased()) }

        // Implicit references point at the parent's primary key.
        tables = tables.map { table in
            Table(name: table.name, kind: table.kind, sql: table.sql, columns: table.columns,
                  foreignKeys: table.foreignKeys.map { key in
                      guard key.to.allSatisfy(\.isEmpty) else { return key }
                      let parentKey = tables.first { $0.name.caseInsensitiveCompare(key.table) == .orderedSame }?.primaryKey ?? []
                      return ForeignKey(from: key.from, table: key.table, to: parentKey.isEmpty ? key.to : parentKey,
                                        onUpdate: key.onUpdate, onDelete: key.onDelete)
                  },
                  indexes: table.indexes, withoutRowID: table.withoutRowID, strict: table.strict, rowCount: table.rowCount)
        }

        let triggers = try connection.execute(
            "SELECT name, tbl_name, coalesce(sql, '') FROM sqlite_schema WHERE type = 'trigger' ORDER BY name"
        ).rows.map { Trigger(name: $0[0].display, table: $0[1].display, sql: $0[2].display) }
        return SQLiteSchema(tables: tables, triggers: triggers)
    }

    private static func table(_ name: String, kind: Table.Kind, sql: String, withoutRowID: Bool, strict: Bool,
                              countRows: Bool, in connection: SQLiteConnection) throws -> Table {
        let argument = [SQLiteValue.text(name)]
        // hidden: 0 ordinary, 1 hidden column of a virtual table, 2 and 3 generated.
        let columns = try connection.execute(
            "SELECT name, type, \"notnull\", dflt_value, pk, hidden FROM pragma_table_xinfo(?) WHERE hidden != 1 ORDER BY cid",
            argument
        ).rows.map { row in
            Column(name: row[0].display, type: row[1].display, notNull: row[2] == .integer(1),
                   defaultValue: row[3].isNull ? nil : row[3].display, primaryKey: Int(row[4].integerValue ?? 0),
                   generated: (row[5].integerValue ?? 0) >= 2)
        }

        var grouped: [Int64: (table: String, from: [String], to: [String], onUpdate: String, onDelete: String)] = [:]
        var order: [Int64] = []
        for row in try connection.execute(
            "SELECT id, \"table\", \"from\", \"to\", on_update, on_delete FROM pragma_foreign_key_list(?) ORDER BY id, seq",
            argument
        ).rows {
            let id = row[0].integerValue ?? 0
            if grouped[id] == nil {
                order.append(id)
                grouped[id] = (row[1].display, [], [], row[4].display, row[5].display)
            }
            grouped[id]?.from.append(row[2].display)
            grouped[id]?.to.append(row[3].isNull ? "" : row[3].display)
        }
        let foreignKeys = order.compactMap { grouped[$0] }.map {
            ForeignKey(from: $0.from, table: $0.table, to: $0.to, onUpdate: $0.onUpdate, onDelete: $0.onDelete)
        }

        var indexes: [Index] = []
        if kind == .table {
            for row in try connection.execute(
                "SELECT il.name, il.\"unique\", il.origin, il.partial, coalesce(s.sql, '') "
                    + "FROM pragma_index_list(?) AS il LEFT JOIN sqlite_schema AS s ON s.name = il.name ORDER BY il.name",
                argument
            ).rows {
                let indexName = row[0].display
                let keyColumns = try connection.execute(
                    "SELECT name, \"desc\" FROM pragma_index_xinfo(?) WHERE key = 1 ORDER BY seqno", [.text(indexName)]
                ).rows.map { column in
                    (column[0].isNull ? "<expression>" : column[0].display) + (column[1] == .integer(1) ? " DESC" : "")
                }
                indexes.append(Index(name: indexName, unique: row[1] == .integer(1), origin: row[2].display,
                                     partial: row[3] == .integer(1), columns: keyColumns, sql: row[4].display))
            }
        }

        var count: Int64?
        if countRows, kind != .view {
            count = try? connection.execute("SELECT count(*) FROM \(quoted(name))").rows.first?.first?.integerValue
        }
        return Table(name: name, kind: kind, sql: sql, columns: columns, foreignKeys: foreignKeys, indexes: indexes,
                     withoutRowID: withoutRowID, strict: strict, rowCount: count)
    }

    /// A row of a parent table a foreign key may point at.
    struct Choice: Hashable, Sendable {
        let value: SQLiteValue
        let label: String
    }

    /// For each foreign key column of the table, up to `limit` keys of the
    /// parent, labelled with the parent's first other text column so a
    /// choice means something ("2 · Grace" rather than "2").
    func parentChoices(for table: Table, in connection: SQLiteConnection, limit: Int = 50) -> [String: [Choice]] {
        var choices: [String: [Choice]] = [:]
        for key in table.foreignKeys {
            guard let column = key.from.first, let parentKey = key.to.first, !parentKey.isEmpty,
                  let parent = self.table(named: key.table)
                    ?? tables.first(where: { $0.name.caseInsensitiveCompare(key.table) == .orderedSame }) else { continue }
            let label = parent.columns.first { $0.name != parentKey && $0.affinity == .text }?.name
            let select = "SELECT \(Self.quoted(parentKey))\(label.map { ", \(Self.quoted($0))" } ?? "") FROM "
                + "\(Self.quoted(parent.name)) ORDER BY 1 LIMIT \(limit)"
            guard let rows = try? connection.execute(select, rowLimit: limit).rows else { continue }
            choices[column] = rows.map { row in
                Choice(value: row[0], label: row.count > 1 && !row[1].isNull ? "\(row[0].display) · \(row[1].display)" : row[0].display)
            }
        }
        return choices
    }

    /// An identifier SQLite will read back exactly, whatever it contains.
    static func quoted(_ identifier: String) -> String {
        "\"" + identifier.replacingOccurrences(of: "\"", with: "\"\"") + "\""
    }

    /// A value as a SQL literal, for showing a query someone can copy.
    static func literal(_ value: SQLiteValue) -> String {
        switch value {
        case .null: "NULL"
        case let .integer(number): String(number)
        case let .real(number): String(number)
        case let .text(text): "'" + text.replacingOccurrences(of: "'", with: "''") + "'"
        case let .blob(data): "x'" + data.map { String(format: "%02x", $0) }.joined() + "'"
        }
    }
}

extension SQLiteValue {
    var integerValue: Int64? {
        if case let .integer(number) = self { return number }
        return nil
    }

    /// What someone typed for a column, stored the way the column's affinity
    /// would store it, so 42 typed into an INTEGER column is an integer and
    /// 007 typed into a TEXT column stays text.
    static func parse(_ text: String, affinity: SQLiteSchema.Affinity) -> SQLiteValue {
        let trimmed = text.trimmingCharacters(in: .whitespaces)
        switch affinity {
        case .text, .blob:
            return .text(text)
        case .integer, .numeric:
            if let number = Int64(trimmed) { return .integer(number) }
            if let number = Double(trimmed), trimmed.contains(where: { $0 == "." || $0 == "e" || $0 == "E" }) {
                return .real(number)
            }
            return .text(text)
        case .real:
            if let number = Double(trimmed), !trimmed.isEmpty { return .real(number) }
            return .text(text)
        }
    }

    /// The text an editor field starts with.
    var editableText: String {
        switch self {
        case .null: ""
        case let .text(text): text
        default: display
        }
    }
}
