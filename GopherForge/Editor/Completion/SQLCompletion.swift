import Foundation

/// Completions for the SQL console: the open database's tables and columns,
/// then SQLite's keywords and functions.
///
/// It finishes the word being typed (the suggestion inserts only the missing
/// letters, in the case the person started with) and, right after FROM, JOIN,
/// INTO, UPDATE or TABLE, offers the table names.
struct SQLCompletion: Sendable {
    /// Table and column names of the open database, tables first.
    let identifiers: [String]
    let tables: Set<String>

    init(identifiers: [String] = [], tables: Set<String> = []) {
        self.identifiers = identifiers
        self.tables = tables
    }

    private static let tableContext: Set<String> = ["FROM", "JOIN", "INTO", "UPDATE", "TABLE", "ON"]

    func suggestions(beforeCaret text: String, limit: Int = 12) -> [GoCompletionSuggestion] {
        let prefix = String(text.reversed().prefix { $0.isLetter || $0.isNumber || $0 == "_" }.reversed())
        let before = text.dropLast(prefix.count)
        let previousWord = before.split(whereSeparator: { !($0.isLetter || $0.isNumber || $0 == "_") }).last.map {
            String($0).uppercased()
        } ?? ""

        if prefix.isEmpty {
            guard Self.tableContext.contains(previousWord), before.last?.isWhitespace == true else { return [] }
            return identifiers.filter { tables.contains($0) && Self.isPlain($0) }.prefix(limit).map {
                GoCompletionSuggestion(title: $0, detail: "table", insertion: $0, origin: .bundled, conceptTag: nil)
            }
        }

        let upper = prefix.uppercased()
        let lowercase = prefix == prefix.lowercased()
        var seen = Set<String>()
        var result: [GoCompletionSuggestion] = []
        func offer(_ word: String, detail: String, suffix: String = "") {
            guard word.uppercased().hasPrefix(upper), word.count > prefix.count,
                  seen.insert(word.uppercased()).inserted, result.count < limit else { return }
            let rest = String(word.dropFirst(prefix.count))
            result.append(GoCompletionSuggestion(title: word + suffix, detail: detail, insertion: rest + suffix,
                                                 origin: .bundled, conceptTag: nil))
        }
        let preferTables = Self.tableContext.contains(previousWord)
        for name in identifiers where Self.isPlain(name) && (!preferTables || tables.contains(name)) {
            offer(name, detail: tables.contains(name) ? "table" : "column")
        }
        for keyword in SQLSyntaxHighlighter.keywords.sorted() {
            offer(lowercase ? keyword.lowercased() : keyword, detail: "keyword")
        }
        for function in SQLSyntaxHighlighter.functions.sorted() {
            offer(lowercase ? function.lowercased() : function, detail: "function", suffix: "(")
        }
        return result
    }

    /// A name that needs no quotes, so finishing it by appending letters works.
    static func isPlain(_ name: String) -> Bool {
        guard let first = name.first, first.isLetter || first == "_" else { return false }
        return name.allSatisfy { $0.isLetter || $0.isNumber || $0 == "_" }
            && !SQLSyntaxHighlighter.keywords.contains(name.uppercased())
    }
}
