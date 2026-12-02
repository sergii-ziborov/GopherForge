import Foundation

// The SQL behind designing tables: a CREATE TABLE written from a draft, and
// the edits SQLite's ALTER TABLE cannot make — adding, changing or removing a
// foreign key, or changing a column's type — applied by rebuilding the table
// from its own CREATE TABLE with only that part changed.

// MARK: - Tokens

/// One piece of SQL text: a word, a quoted name, a literal, a symbol or a
/// comment, with where it sits in the text it came from.
struct SQLToken: Equatable {
    enum Kind: Equatable { case word, quoted, string, blob, number, symbol, comment }

    let kind: Kind
    let range: Range<String.Index>
    let text: Substring

    /// The upper-cased text of a bare word, for keyword checks.
    var keyword: String? { kind == .word ? text.uppercased() : nil }

    /// An identifier as SQLite reads it: without its quotes, doubled quotes
    /// undone.
    var name: String {
        switch kind {
        case .quoted:
            let inner = text.dropFirst().dropLast()
            switch text.first {
            case "\"": return inner.replacingOccurrences(of: "\"\"", with: "\"")
            case "`": return inner.replacingOccurrences(of: "``", with: "`")
            default: return String(inner)
            }
        case .string:
            return text.dropFirst().dropLast().replacingOccurrences(of: "''", with: "'")
        default:
            return String(text)
        }
    }

    func isSymbol(_ symbol: Character) -> Bool { kind == .symbol && text.first == symbol }
}

/// Just enough of SQLite's tokenizer to find the parts of a statement
/// without ever looking inside a string, a quoted name or a comment.
enum SQLTokenizer {
    static func tokens(in sql: String, keepingComments: Bool = false) -> [SQLToken] {
        var tokens: [SQLToken] = []
        var i = sql.startIndex
        func after(_ index: String.Index) -> Character? {
            let next = sql.index(after: index)
            return next < sql.endIndex ? sql[next] : nil
        }
        /// The index past a quoted run that starts at `start`; a doubled
        /// quote character is part of the text.
        func closing(_ quote: Character, from start: String.Index) -> String.Index {
            var j = sql.index(after: start)
            while j < sql.endIndex {
                if sql[j] == quote {
                    let next = sql.index(after: j)
                    if next < sql.endIndex, sql[next] == quote { j = sql.index(after: next); continue }
                    return next
                }
                j = sql.index(after: j)
            }
            return sql.endIndex
        }

        while i < sql.endIndex {
            let c = sql[i]
            if c.isWhitespace { i = sql.index(after: i); continue }
            let start = i
            let kind: SQLToken.Kind
            if c == "-", after(i) == "-" {
                kind = .comment
                i = sql[i...].firstIndex(of: "\n") ?? sql.endIndex
            } else if c == "/", after(i) == "*" {
                kind = .comment
                let from = sql.index(i, offsetBy: 2)
                i = sql.range(of: "*/", range: from..<sql.endIndex)?.upperBound ?? sql.endIndex
            } else if c == "'" {
                kind = .string
                i = closing("'", from: i)
            } else if c == "\"" || c == "`" {
                kind = .quoted
                i = closing(c, from: i)
            } else if c == "[" {
                kind = .quoted
                i = sql[i...].firstIndex(of: "]").map { sql.index(after: $0) } ?? sql.endIndex
            } else if c == "x" || c == "X", after(i) == "'" {
                kind = .blob
                i = closing("'", from: sql.index(after: i))
            } else if c.isNumber || (c == "." && after(i)?.isNumber == true) {
                kind = .number
                var previous: Character = c
                i = sql.index(after: i)
                while i < sql.endIndex {
                    let d = sql[i]
                    let exponentSign = (d == "+" || d == "-") && (previous == "e" || previous == "E")
                    guard d.isNumber || d.isLetter || d == "." || d == "_" || exponentSign else { break }
                    previous = d
                    i = sql.index(after: i)
                }
            } else if c.isLetter || c == "_" {
                kind = .word
                i = sql.index(after: i)
                while i < sql.endIndex, sql[i].isLetter || sql[i].isNumber || sql[i] == "_" || sql[i] == "$" {
                    i = sql.index(after: i)
                }
            } else {
                kind = .symbol
                i = sql.index(after: i)
            }
            if kind != .comment || keepingComments {
                tokens.append(SQLToken(kind: kind, range: start..<i, text: sql[start..<i]))
            }
        }
        return tokens
    }

    /// The index of the token that closes the parenthesis opened at `open`.
    static func matching(_ tokens: [SQLToken], from open: Int) -> Int? {
        var depth = 0
        for index in open..<tokens.count {
            if tokens[index].isSymbol("(") { depth += 1 }
            if tokens[index].isSymbol(")") {
                depth -= 1
                if depth == 0 { return index }
            }
        }
        return nil
    }
}

// MARK: - An existing table's definition

/// A CREATE TABLE statement taken apart into its column definitions and
/// table constraints, so one of them can change and the rest stay exactly
/// as written: CHECK constraints, collations, defaults and generated columns
/// included.
struct TableDefinition: Equatable {
    /// Each column definition and table constraint, as written, without
    /// comments (a trailing `--` comment would swallow the comma after it).
    var elements: [String]
    /// What follows the closing parenthesis: STRICT, WITHOUT ROWID.
    var options: String

    /// Words that start a table constraint rather than a column. SQLite
    /// reserves them, so a column with one of these names is always quoted.
    static let constraintKeywords: Set<String> = ["CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN"]
    /// Words that end a column's type and start its constraints.
    static let columnConstraintKeywords: Set<String> = [
        "CONSTRAINT", "PRIMARY", "NOT", "NULL", "UNIQUE", "CHECK", "DEFAULT", "COLLATE", "REFERENCES", "GENERATED", "AS",
    ]

    /// Nil for anything but `CREATE TABLE name (…)`; `CREATE TABLE … AS
    /// SELECT` has no definition to edit.
    init?(sql: String) {
        let tokens = SQLTokenizer.tokens(in: sql, keepingComments: true)
        let code = tokens.indices.filter { tokens[$0].kind != .comment }
        guard code.count >= 4, tokens[code[0]].keyword == "CREATE",
              let open = code.first(where: { tokens[$0].isSymbol("(") }),
              code.prefix(while: { $0 < open }).contains(where: { tokens[$0].keyword == "TABLE" }),
              !code.prefix(while: { $0 < open }).contains(where: { tokens[$0].keyword == "AS" }) else { return nil }

        var elements: [String] = []
        var depth = 0
        var current: [SQLToken] = []
        var close: Int?
        for index in (open + 1)..<tokens.count {
            let token = tokens[index]
            if token.isSymbol("(") { depth += 1 }
            if token.isSymbol(")") {
                if depth == 0 { close = index; break }
                depth -= 1
            }
            if depth == 0, token.isSymbol(",") {
                elements.append(Self.text(of: current, in: sql))
                current = []
            } else {
                current.append(token)
            }
        }
        guard let close else { return nil }
        elements.append(Self.text(of: current, in: sql))
        guard !elements.contains(where: \.isEmpty) else { return nil }
        self.elements = elements
        options = Self.text(of: Array(tokens[(close + 1)...]), in: sql)
            .trimmingCharacters(in: CharacterSet(charactersIn: "; \n\t"))
    }

    init(elements: [String], options: String = "") {
        self.elements = elements
        self.options = options
    }

    /// Tokens back to text with their own spacing, each comment replaced by
    /// a space.
    private static func text(of tokens: [SQLToken], in sql: String) -> String {
        var text = ""
        var previous: String.Index?
        for token in tokens {
            if let previous, previous < token.range.lowerBound { text += sql[previous..<token.range.lowerBound] }
            text += token.kind == .comment ? " " : String(token.text)
            previous = token.range.upperBound
        }
        return text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    func sql(named name: String) -> String {
        "CREATE TABLE \(SQLiteSchema.quoted(name)) (\n  " + elements.joined(separator: ",\n  ") + "\n)"
            + (options.isEmpty ? "" : " " + options)
    }

    static func isConstraint(_ element: String) -> Bool {
        guard let first = SQLTokenizer.tokens(in: element).first?.keyword else { return false }
        return constraintKeywords.contains(first)
    }

    /// The column an element defines, nil for a table constraint.
    static func columnName(of element: String) -> String? {
        guard let first = SQLTokenizer.tokens(in: element).first, !isConstraint(element) else { return nil }
        return first.name
    }

    private func columnIndex(_ name: String) -> Int? {
        elements.firstIndex { Self.columnName(of: $0)?.caseInsensitiveCompare(name) == .orderedSame }
    }

    // MARK: Foreign keys

    mutating func addForeignKey(columns: [String], parent: String, parentColumns: [String],
                                onDelete: SQLiteEdit.ReferentialAction = .noAction,
                                onUpdate: SQLiteEdit.ReferentialAction = .noAction) {
        elements.append("FOREIGN KEY (" + columns.map(SQLiteSchema.quoted).joined(separator: ", ") + ") "
            + SQLiteDDL.references(parent, parentColumns, onDelete: onDelete, onUpdate: onUpdate))
    }

    /// Removes the constraint from `columns` to `parent`, whether it is
    /// written on the column or as a table constraint. False when there is
    /// no such constraint.
    @discardableResult
    mutating func removeForeignKey(from columns: [String], to parent: String) -> Bool {
        let wanted = columns.map { $0.lowercased() }
        for (index, element) in elements.enumerated() where Self.isConstraint(element) {
            let tokens = SQLTokenizer.tokens(in: element)
            guard let foreign = tokens.firstIndex(where: { $0.keyword == "FOREIGN" }),
                  foreign + 2 < tokens.count, tokens[foreign + 1].keyword == "KEY", tokens[foreign + 2].isSymbol("("),
                  let close = SQLTokenizer.matching(tokens, from: foreign + 2),
                  close + 2 < tokens.count, tokens[close + 1].keyword == "REFERENCES" else { continue }
            let named = tokens[(foreign + 3)..<close].filter { !$0.isSymbol(",") }.map { $0.name.lowercased() }
            if named == wanted, tokens[close + 2].name.caseInsensitiveCompare(parent) == .orderedSame {
                elements.remove(at: index)
                return true
            }
        }
        guard columns.count == 1, let index = columnIndex(columns[0]) else { return false }
        let element = elements[index]
        let tokens = SQLTokenizer.tokens(in: element)
        var depth = 0
        for (position, token) in tokens.enumerated() {
            if token.isSymbol("(") { depth += 1 }
            if token.isSymbol(")") { depth -= 1 }
            guard depth == 0, token.keyword == "REFERENCES", position + 1 < tokens.count,
                  tokens[position + 1].name.caseInsensitiveCompare(parent) == .orderedSame else { continue }
            var start = position
            if position >= 2, tokens[position - 2].keyword == "CONSTRAINT" { start = position - 2 }
            let end = Self.endOfReferences(tokens, from: position)
            let before = element[..<tokens[start].range.lowerBound].trimmingCharacters(in: .whitespacesAndNewlines)
            let after = element[tokens[end].range.upperBound...].trimmingCharacters(in: .whitespacesAndNewlines)
            elements[index] = after.isEmpty ? before : before + " " + after
            return true
        }
        return false
    }

    /// The last token of the foreign-key clause that starts at `references`:
    /// the table, its columns, ON DELETE/UPDATE actions, MATCH and
    /// DEFERRABLE.
    private static func endOfReferences(_ tokens: [SQLToken], from references: Int) -> Int {
        var end = references + 1
        var next = end + 1
        func word(_ offset: Int) -> String? { next + offset < tokens.count ? tokens[next + offset].keyword : nil }
        if next < tokens.count, tokens[next].isSymbol("("), let close = SQLTokenizer.matching(tokens, from: next) {
            end = close
            next = close + 1
        }
        while next < tokens.count {
            if word(0) == "ON", ["DELETE", "UPDATE"].contains(word(1) ?? "") {
                let action = word(2) ?? ""
                let length = (action == "SET" || action == "NO") ? 4 : 3
                end = min(next + length - 1, tokens.count - 1)
            } else if word(0) == "MATCH" {
                end = min(next + 1, tokens.count - 1)
            } else if word(0) == "NOT", word(1) == "DEFERRABLE" {
                end = next + 1
                if word(2) == "INITIALLY" { end = min(next + 3, tokens.count - 1) }
            } else if word(0) == "DEFERRABLE" {
                end = next
                if word(1) == "INITIALLY" { end = min(next + 2, tokens.count - 1) }
            } else {
                break
            }
            next = end + 1
        }
        return end
    }

    // MARK: Column types

    /// The declared type of a column, as written.
    func type(ofColumn name: String) -> String? {
        guard let index = columnIndex(name) else { return nil }
        let element = elements[index]
        let tokens = SQLTokenizer.tokens(in: element)
        guard let range = Self.typeRange(tokens) else { return "" }
        return String(element[range])
    }

    /// Gives a column another declared type and leaves its constraints alone.
    @discardableResult
    mutating func setType(_ type: String, ofColumn name: String) -> Bool {
        guard let index = columnIndex(name) else { return false }
        var element = elements[index]
        let tokens = SQLTokenizer.tokens(in: element)
        let declared = type.trimmingCharacters(in: .whitespaces)
        if let range = Self.typeRange(tokens) {
            element.replaceSubrange(range, with: declared)
        } else if let nameToken = tokens.first {
            element.insert(contentsOf: declared.isEmpty ? "" : " " + declared, at: nameToken.range.upperBound)
        }
        elements[index] = element.trimmingCharacters(in: .whitespaces)
        return true
    }

    /// The text of the type: the words after the column's name up to its
    /// first constraint, with a size like (10, 2) included.
    private static func typeRange(_ tokens: [SQLToken]) -> Range<String.Index>? {
        guard tokens.count > 1 else { return nil }
        var last: Int?
        var position = 1
        while position < tokens.count {
            let token = tokens[position]
            if let keyword = token.keyword, columnConstraintKeywords.contains(keyword) { break }
            if token.isSymbol("(") {
                guard let close = SQLTokenizer.matching(tokens, from: position) else { break }
                last = close
                position = close + 1
                continue
            }
            guard token.kind == .word || token.kind == .quoted else { break }
            last = position
            position += 1
        }
        guard let last else { return nil }
        return tokens[1].range.lowerBound..<tokens[last].range.upperBound
    }
}

// MARK: - Writing SQL

enum SQLiteDDL {
    /// `REFERENCES parent (columns)` with the actions that are not the default.
    static func references(_ parent: String, _ columns: [String],
                           onDelete: SQLiteEdit.ReferentialAction = .noAction,
                           onUpdate: SQLiteEdit.ReferentialAction = .noAction) -> String {
        var clause = "REFERENCES \(SQLiteSchema.quoted(parent))"
        let named = columns.filter { !$0.isEmpty }
        if !named.isEmpty { clause += " (" + named.map(SQLiteSchema.quoted).joined(separator: ", ") + ")" }
        if onDelete != .noAction { clause += " ON DELETE \(onDelete.rawValue)" }
        if onUpdate != .noAction { clause += " ON UPDATE \(onUpdate.rawValue)" }
        return clause
    }

    /// Declared types to choose from. A STRICT table accepts only its five;
    /// the others are names SQLite maps to an affinity, kept because they
    /// say what the column is for.
    static func types(strict: Bool) -> [String] {
        strict ? ["INTEGER", "TEXT", "REAL", "BLOB", "ANY"]
            : ["INTEGER", "TEXT", "REAL", "NUMERIC", "BLOB", "BOOLEAN", "DATE", "DATETIME"]
    }

    /// What SQLite does with values in a column of this declared type.
    static func describe(type: String) -> String {
        switch type.uppercased() {
        case "INTEGER": "Whole numbers. An INTEGER PRIMARY KEY is the table's rowid."
        case "TEXT": "Text, stored as written."
        case "REAL": "Floating-point numbers."
        case "NUMERIC": "Numbers, kept as integers when they are whole; text that is not a number stays text."
        case "BLOB": "Bytes, stored exactly as given."
        case "BOOLEAN": "SQLite has no boolean type: TRUE and FALSE are stored as 1 and 0 (NUMERIC affinity)."
        case "DATE": "SQLite has no date type: store text like 2026-12-03, which date() and strftime() read (NUMERIC affinity)."
        case "DATETIME": "Store text like 2026-12-03 10:30:00, or Unix seconds; datetime() reads both (NUMERIC affinity)."
        case "ANY": "Any value, kept exactly as given."
        case "": "No type: values are stored as given (BLOB affinity)."
        default: "\(SQLiteSchema.Affinity(declaredType: type).rawValue) affinity."
        }
    }

    /// A DEFAULT as typed, made into SQL: numbers, NULL, TRUE/FALSE, the
    /// CURRENT_ keywords, quoted text and parenthesised expressions stay as
    /// they are; anything else becomes a text literal.
    static func defaultExpression(_ text: String) -> String? {
        let value = text.trimmingCharacters(in: .whitespaces)
        guard !value.isEmpty else { return nil }
        let upper = value.uppercased()
        if ["NULL", "TRUE", "FALSE", "CURRENT_TIME", "CURRENT_DATE", "CURRENT_TIMESTAMP"].contains(upper) { return upper }
        if value.count >= 2, value.hasPrefix("'"), value.hasSuffix("'") { return value }
        if value.hasPrefix("("), value.hasSuffix(")") { return value }
        if Int64(value) != nil || (Double(value) != nil && !value.lowercased().contains("n")) { return value }
        return SQLiteSchema.literal(.text(value))
    }
}

/// A table being designed, before it exists: its name, columns with their
/// own types and constraints, and options. `sql` is the CREATE TABLE it
/// makes, `problems` what stops it.
struct TableDraft: Equatable {
    struct Reference: Equatable {
        var table = ""
        var column = ""
        var onDelete: SQLiteEdit.ReferentialAction = .noAction
        var onUpdate: SQLiteEdit.ReferentialAction = .noAction
    }

    struct Column: Identifiable, Equatable {
        let id = UUID()
        var name = ""
        var type = "TEXT"
        var primaryKey = false
        var autoIncrement = false
        var notNull = false
        var unique = false
        var defaultValue = ""
        var reference: Reference?
    }

    var name = ""
    var columns: [Column] = [Column(name: "id", type: "INTEGER", primaryKey: true)]
    var strict = false
    var withoutRowID = false

    private var keys: [Column] { columns.filter(\.primaryKey) }

    var problems: [String] {
        var problems: [String] = []
        let table = name.trimmingCharacters(in: .whitespaces)
        if table.isEmpty { problems.append("Name the table.") }
        if table.lowercased().hasPrefix("sqlite_") { problems.append("Names that start with sqlite_ are reserved for SQLite.") }
        if columns.isEmpty { problems.append("Add at least one column.") }
        if columns.contains(where: { $0.name.trimmingCharacters(in: .whitespaces).isEmpty }) {
            problems.append("Every column needs a name.")
        }
        var seen = Set<String>()
        for column in columns {
            let name = column.name.trimmingCharacters(in: .whitespaces).lowercased()
            if !name.isEmpty, !seen.insert(name).inserted { problems.append("Two columns are named \(column.name).") }
        }
        if withoutRowID, keys.isEmpty { problems.append("A WITHOUT ROWID table needs a primary key.") }
        for column in columns where column.autoIncrement {
            if keys.count != 1 || !column.primaryKey || column.type.uppercased() != "INTEGER" {
                problems.append("AUTOINCREMENT works only on a single INTEGER PRIMARY KEY (\(column.name)).")
            } else if withoutRowID {
                problems.append("AUTOINCREMENT needs a rowid table; turn off WITHOUT ROWID.")
            }
        }
        if strict {
            let allowed = Set(SQLiteDDL.types(strict: true) + ["INT"])
            for column in columns where !allowed.contains(column.type.uppercased()) {
                problems.append("A STRICT table takes only INTEGER, TEXT, REAL, BLOB or ANY: change \(column.name.isEmpty ? "a column" : column.name).")
            }
        }
        for column in columns {
            if let reference = column.reference, reference.table.isEmpty || reference.column.isEmpty {
                problems.append("Choose what \(column.name.isEmpty ? "the column" : column.name) points at.")
            }
        }
        return problems
    }

    var sql: String {
        let composite = keys.count > 1
        var lines = columns.map { column in
            var parts = [SQLiteSchema.quoted(column.name.trimmingCharacters(in: .whitespaces))]
            let type = column.type.trimmingCharacters(in: .whitespaces)
            if !type.isEmpty { parts.append(type) }
            if column.primaryKey, !composite {
                parts.append("PRIMARY KEY")
                if column.autoIncrement { parts.append("AUTOINCREMENT") }
            }
            if column.notNull { parts.append("NOT NULL") }
            if column.unique, !(column.primaryKey && !composite) { parts.append("UNIQUE") }
            if let value = SQLiteDDL.defaultExpression(column.defaultValue) { parts.append("DEFAULT \(value)") }
            if let reference = column.reference {
                parts.append(SQLiteDDL.references(reference.table, [reference.column],
                                                  onDelete: reference.onDelete, onUpdate: reference.onUpdate))
            }
            return parts.joined(separator: " ")
        }
        if composite {
            lines.append("PRIMARY KEY (" + keys.map { SQLiteSchema.quoted($0.name.trimmingCharacters(in: .whitespaces)) }
                .joined(separator: ", ") + ")")
        }
        let options = [strict ? "STRICT" : nil, withoutRowID ? "WITHOUT ROWID" : nil].compactMap { $0 }.joined(separator: ", ")
        return TableDefinition(elements: lines, options: options).sql(named: name.trimmingCharacters(in: .whitespaces))
    }
}

extension SQLiteSchema.Table {
    /// Columns a foreign key may point at. SQLite requires the parent key to
    /// be the primary key or to have a UNIQUE index; otherwise every write
    /// to the child fails with "foreign key mismatch".
    var referenceableColumns: [String] {
        var names = primaryKey.count == 1 ? primaryKey : []
        for index in indexes where index.unique && !index.partial && index.columns.count == 1 {
            let column = index.columns[0].replacingOccurrences(of: " DESC", with: "")
            if column != "<expression>", !names.contains(column) { names.append(column) }
        }
        return names
    }
}

// MARK: - Rebuilding a table

/// Replaces a table with one made from an edited definition, the way
/// https://www.sqlite.org/lang_altertable.html#otheralter describes: inside
/// one transaction, a new table is created, the rows are copied across, the
/// old table is dropped and the new one takes its name; its indexes,
/// triggers and AUTOINCREMENT counter are put back. Anything that fails —
/// a value a STRICT type refuses, a row whose parent is missing — undoes
/// the whole change.
enum SQLiteRebuild {
    struct Failure: LocalizedError {
        let message: String
        var errorDescription: String? { message }
    }

    static func rebuild(_ table: SQLiteSchema.Table, as definition: TableDefinition, in connection: SQLiteConnection,
                        checkForeignKeys: Bool) throws {
        func integer(_ sql: String, _ arguments: [SQLiteValue] = []) throws -> Int64? {
            try connection.execute(sql, arguments).rows.first?.first?.integerValue
        }
        let enforced = try integer("PRAGMA foreign_keys") == 1
        // Off before the transaction: SQLite ignores the pragma inside one,
        // and with it on, dropping the old table would delete or block rows
        // in every table that references it.
        _ = try connection.execute("PRAGMA foreign_keys = OFF")
        guard try integer("PRAGMA foreign_keys") == 0 else {
            throw Failure(message: "A transaction is still open. Run COMMIT or ROLLBACK in the SQL tab first.")
        }
        // Keeps the rename from rewriting or checking views and triggers that
        // name the table while it is briefly missing.
        _ = try connection.execute("PRAGMA legacy_alter_table = ON")
        defer {
            _ = try? connection.execute("PRAGMA legacy_alter_table = OFF")
            _ = try? connection.execute("PRAGMA foreign_keys = \(enforced ? "ON" : "OFF")")
        }

        _ = try connection.execute("BEGIN IMMEDIATE")
        do {
            let name = table.name
            let saved = try connection.execute(
                "SELECT sql FROM sqlite_schema WHERE tbl_name = ? AND type IN ('index', 'trigger') AND sql IS NOT NULL "
                    + "ORDER BY type = 'trigger', name",
                [.text(name)]
            ).rows.map { $0[0].display }
            let hasSequence = try integer("SELECT count(*) FROM sqlite_schema WHERE name = 'sqlite_sequence'") == 1
            let sequence = hasSequence ? try integer("SELECT seq FROM sqlite_sequence WHERE name = ?", [.text(name)]) : nil

            var temporary = "gopherforge_rebuild_" + name
            var attempt = 1
            while try integer("SELECT count(*) FROM sqlite_schema WHERE lower(name) = lower(?)", [.text(temporary)]) ?? 0 > 0 {
                attempt += 1
                temporary = "gopherforge_rebuild_\(attempt)_" + name
            }
            _ = try connection.execute(definition.sql(named: temporary))

            let created = Set(try connection.execute("SELECT lower(name) FROM pragma_table_xinfo(?) WHERE hidden = 0",
                                                     [.text(temporary)]).rows.map { $0[0].display })
            let copied = table.columns.filter { !$0.generated && created.contains($0.name.lowercased()) }
                .map { SQLiteSchema.quoted($0.name) }.joined(separator: ", ")
            if !copied.isEmpty {
                _ = try connection.execute("INSERT INTO \(SQLiteSchema.quoted(temporary)) (\(copied)) SELECT \(copied) FROM \(SQLiteSchema.quoted(name))")
            }
            _ = try connection.execute("DROP TABLE \(SQLiteSchema.quoted(name))")
            _ = try connection.execute("ALTER TABLE \(SQLiteSchema.quoted(temporary)) RENAME TO \(SQLiteSchema.quoted(name))")
            for statement in saved { _ = try connection.execute(statement) }
            if let sequence {
                // The copy sets the counter to the largest id still there;
                // deleted ids stay used, as AUTOINCREMENT promises.
                let updated = try connection.execute("UPDATE sqlite_sequence SET seq = max(seq, ?) WHERE name = ?",
                                                     [.integer(sequence), .text(name)])
                if updated.changes == 0,
                   try integer("SELECT count(*) FROM sqlite_schema WHERE name = 'sqlite_sequence'") == 1 {
                    _ = try connection.execute("INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)", [.text(name), .integer(sequence)])
                }
            }
            if checkForeignKeys {
                let broken = try integer("SELECT count(*) FROM pragma_foreign_key_check(?)", [.text(name)]) ?? 0
                if broken > 0 {
                    throw Failure(message: "\(broken) row\(broken == 1 ? "" : "s") of \(name) point\(broken == 1 ? "s" : "") at a parent row that does not exist, so nothing was changed. Fix those rows, or turn off Enforce foreign keys in Structure.")
                }
            }
            _ = try connection.execute("COMMIT")
        } catch {
            _ = try? connection.execute("ROLLBACK")
            throw error
        }
    }
}

extension SQLiteSchema.Column: Identifiable {
    var id: String { name }
}
