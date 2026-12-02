import Foundation

/// A name in the schema that matched a search.
struct SchemaSearchHit: Identifiable, Hashable, Sendable {
    enum Kind: String, Sendable {
        case table, view, column, index, foreignKey = "foreign key", trigger
    }

    let table: String
    let kind: Kind
    let name: String
    let detail: String

    var id: String { "\(kind.rawValue)|\(table)|\(name)" }
}

/// A row whose value matched a data search.
struct DataSearchHit: Identifiable, Hashable, Sendable {
    let table: String
    let column: String
    let key: SQLiteRowKey?
    /// The matching value, cut around the match.
    let excerpt: String
    let columns: [String]
    let row: [SQLiteValue]

    var id: String { "\(table)|\(column)|\(String(describing: key))|\(excerpt)" }
}

extension SQLiteSchema {
    /// Tables, views, columns (by name or declared type), indexes, foreign
    /// keys and triggers whose names contain the text, case-insensitively.
    func search(_ text: String) -> [SchemaSearchHit] {
        let query = text.trimmingCharacters(in: .whitespaces)
        guard !query.isEmpty else { return [] }
        func matches(_ value: String) -> Bool { value.localizedCaseInsensitiveContains(query) }
        var hits: [SchemaSearchHit] = []
        for table in tables {
            if matches(table.name) {
                let count = table.rowCount.map { " · \($0) rows" } ?? ""
                hits.append(.init(table: table.name, kind: table.kind == .view ? .view : .table, name: table.name,
                                  detail: "\(table.columns.count) columns\(count)"))
            }
            for column in table.columns where matches(column.name) || matches(column.type) {
                var detail = [column.type.isEmpty ? "any type" : column.type]
                if column.primaryKey > 0 { detail.append("primary key") }
                if let key = table.foreignKey(for: column.name) { detail.append("→ \(key.table)") }
                hits.append(.init(table: table.name, kind: .column, name: column.name, detail: detail.joined(separator: " · ")))
            }
            for index in table.indexes where matches(index.name) || index.columns.contains(where: matches) {
                hits.append(.init(table: table.name, kind: .index, name: index.name,
                                  detail: (index.unique ? "unique · " : "") + index.columns.joined(separator: ", ")))
            }
            for key in table.foreignKeys where matches(key.table) || key.from.contains(where: matches) {
                hits.append(.init(table: table.name, kind: .foreignKey, name: key.from.joined(separator: ", "),
                                  detail: "→ \(key.table)(\(key.to.joined(separator: ", ")))"))
            }
        }
        for trigger in triggers where matches(trigger.name) || matches(trigger.sql) {
            hits.append(.init(table: trigger.table, kind: .trigger, name: trigger.name, detail: "on \(trigger.table)"))
        }
        return hits
    }

    /// Rows in every table whose text, integer or real values contain the
    /// text. Blobs are skipped: their bytes are not text a person typed.
    func searchData(_ text: String, in connection: SQLiteConnection, perTable: Int = 25,
                    limit: Int = 200) throws -> [DataSearchHit] {
        let query = text.trimmingCharacters(in: .whitespaces)
        guard !query.isEmpty else { return [] }
        let pattern = SQLiteConnection.Argument(name: "q", value: .text("%\(TableQuery.likeEscaped(query))%"))
        var hits: [DataSearchHit] = []
        for table in tables where !table.columns.isEmpty {
            let conditions = table.columns.map { column in
                let name = SQLiteSchema.quoted(column.name)
                return "(typeof(\(name)) IN ('text', 'integer', 'real') AND CAST(\(name) AS TEXT) LIKE :q ESCAPE '\\')"
            }.joined(separator: " OR ")
            let rowID = table.rowIDAlias.map { "\($0) AS \(TableQuery.rowIDColumn), " } ?? ""
            let result = try connection.executeScript(
                "SELECT \(rowID)* FROM \(SQLiteSchema.quoted(table.name)) WHERE \(conditions) LIMIT \(perTable)",
                arguments: [pattern], rowLimit: perTable
            ).last ?? SQLiteResult()
            for row in result.rows {
                for (index, name) in result.columns.enumerated() where name != TableQuery.rowIDColumn {
                    let value = row[index]
                    if case .blob = value { continue }
                    guard !value.isNull, value.display.localizedCaseInsensitiveContains(query) else { continue }
                    // One hit per row: the first column that matched.
                    hits.append(DataSearchHit(table: table.name, column: name,
                                              key: SQLiteRowKey.of(row: row, columns: result.columns, in: table),
                                              excerpt: Self.excerpt(value.display, around: query),
                                              columns: result.columns, row: row))
                    break
                }
                if hits.count >= limit { return hits }
            }
        }
        return hits
    }

    /// At most 80 characters of the value, the match in the middle.
    static func excerpt(_ value: String, around query: String) -> String {
        let flat = value.replacingOccurrences(of: "\n", with: " ")
        guard flat.count > 80, let match = flat.range(of: query, options: .caseInsensitive) else {
            return flat.count > 80 ? String(flat.prefix(80)) + "…" : flat
        }
        let start = flat.index(match.lowerBound, offsetBy: -30, limitedBy: flat.startIndex) ?? flat.startIndex
        let end = flat.index(start, offsetBy: 80, limitedBy: flat.endIndex) ?? flat.endIndex
        return (start > flat.startIndex ? "…" : "") + flat[start..<end] + (end < flat.endIndex ? "…" : "")
    }
}
