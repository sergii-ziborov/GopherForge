import Foundation

/// Colours SQLite's dialect: keywords, functions, types, strings, quoted
/// identifiers, numbers, parameters and both comment styles.
///
/// A single left-to-right scan rather than regular expressions, so a `--`
/// inside a string stays string and a quote inside a comment opens nothing.
/// It is a lexer, not a parser: it never decides whether the SQL is valid.
struct SQLSyntaxHighlighter: Sendable {
    func tokens(in source: String) -> [GoToken] {
        var tokens: [GoToken] = []
        var index = source.startIndex
        let end = source.endIndex

        func add(_ start: String.Index, _ kind: GoTokenKind) {
            tokens.append(GoToken(range: start..<index, kind: kind))
        }

        while index < end {
            let character = source[index]
            let start = index
            switch character {
            case "-" where source[source.index(after: index)...].first == "-":
                index = source[index...].firstIndex(of: "\n") ?? end
                add(start, .comment)
            case "/" where source[source.index(after: index)...].first == "*":
                let body = source.index(index, offsetBy: 2)
                index = source.range(of: "*/", range: body..<end)?.upperBound ?? end
                add(start, .comment)
            case "'":
                index = Self.closing(source, from: index, quote: "'")
                add(start, .string)
            case "\"", "`":
                index = Self.closing(source, from: index, quote: character)
                add(start, .type)
            case "[":
                index = source[index...].firstIndex(of: "]").map { source.index(after: $0) } ?? end
                add(start, .type)
            case "?", ":", "@", "$":
                index = source.index(after: index)
                while index < end, source[index].isLetter || source[index].isNumber || source[index] == "_" {
                    index = source.index(after: index)
                }
                if index > source.index(after: start) || character == "?" { add(start, .directive) }
            case _ where character.isNumber || (character == "." && Self.digitFollows(source, index)):
                if character == "0", let x = source.index(index, offsetBy: 1, limitedBy: end), x < end,
                   source[x] == "x" || source[x] == "X" {
                    index = source.index(after: x)
                    while index < end, source[index].isHexDigit { index = source.index(after: index) }
                } else {
                    while index < end, source[index].isNumber || source[index] == "." || source[index] == "_" {
                        index = source.index(after: index)
                    }
                    if index < end, source[index] == "e" || source[index] == "E" {
                        var exponent = source.index(after: index)
                        if exponent < end, source[exponent] == "+" || source[exponent] == "-" {
                            exponent = source.index(after: exponent)
                        }
                        if exponent < end, source[exponent].isNumber {
                            index = exponent
                            while index < end, source[index].isNumber { index = source.index(after: index) }
                        }
                    }
                }
                add(start, .number)
            case _ where character.isLetter || character == "_":
                while index < end, source[index].isLetter || source[index].isNumber || source[index] == "_" {
                    index = source.index(after: index)
                }
                let word = source[start..<index].uppercased()
                // x'..' is a blob literal, not a word.
                if word == "X", index < end, source[index] == "'" {
                    index = Self.closing(source, from: index, quote: "'")
                    add(start, .string)
                } else if Self.keywords.contains(word) {
                    add(start, .keyword)
                } else if Self.types.contains(word) {
                    add(start, .type)
                } else if Self.functions.contains(word), Self.callFollows(source, index) {
                    add(start, .function)
                }
            default:
                index = source.index(after: index)
            }
        }
        return tokens
    }

    /// The index just past the quote that closes the one at `from`. SQL
    /// escapes a quote by doubling it, so '' does not end the string.
    private static func closing(_ source: String, from: String.Index, quote: Character) -> String.Index {
        var index = source.index(after: from)
        while index < source.endIndex {
            if source[index] == quote {
                let next = source.index(after: index)
                if next < source.endIndex, source[next] == quote {
                    index = source.index(after: next)
                    continue
                }
                return next
            }
            index = source.index(after: index)
        }
        return source.endIndex
    }

    private static func digitFollows(_ source: String, _ index: String.Index) -> Bool {
        let next = source.index(after: index)
        return next < source.endIndex && source[next].isNumber
    }

    private static func callFollows(_ source: String, _ index: String.Index) -> Bool {
        source[index...].first { !$0.isWhitespace } == "("
    }

    /// SQLite's keywords (https://www.sqlite.org/lang_keywords.html) that a
    /// reader expects coloured; obscure ones such as REINDEX are included so a
    /// statement never shows half its words plain.
    static let keywords: Set<String> = [
        "ABORT", "ACTION", "ADD", "AFTER", "ALL", "ALTER", "ALWAYS", "ANALYZE", "AND", "AS", "ASC", "ATTACH",
        "AUTOINCREMENT", "BEFORE", "BEGIN", "BETWEEN", "BY", "CASCADE", "CASE", "CAST", "CHECK", "COLLATE",
        "COLUMN", "COMMIT", "CONFLICT", "CONSTRAINT", "CREATE", "CROSS", "CURRENT", "CURRENT_DATE",
        "CURRENT_TIME", "CURRENT_TIMESTAMP", "DATABASE", "DEFAULT", "DEFERRABLE", "DEFERRED", "DELETE", "DESC",
        "DETACH", "DISTINCT", "DO", "DROP", "EACH", "ELSE", "END", "ESCAPE", "EXCEPT", "EXCLUDE", "EXCLUSIVE",
        "EXISTS", "EXPLAIN", "FAIL", "FALSE", "FILTER", "FIRST", "FOLLOWING", "FOR", "FOREIGN", "FROM", "FULL",
        "GENERATED", "GLOB", "GROUP", "GROUPS", "HAVING", "IF", "IGNORE", "IMMEDIATE", "IN", "INDEX", "INDEXED",
        "INITIALLY", "INNER", "INSERT", "INSTEAD", "INTERSECT", "INTO", "IS", "ISNULL", "JOIN", "KEY", "LAST",
        "LEFT", "LIKE", "LIMIT", "MATCH", "MATERIALIZED", "NATURAL", "NO", "NOT", "NOTHING", "NOTNULL", "NULL",
        "NULLS", "OF", "OFFSET", "ON", "OR", "ORDER", "OTHERS", "OUTER", "OVER", "PARTITION", "PLAN", "PRAGMA",
        "PRECEDING", "PRIMARY", "QUERY", "RAISE", "RANGE", "RECURSIVE", "REFERENCES", "REGEXP", "REINDEX",
        "RELEASE", "RENAME", "REPLACE", "RESTRICT", "RETURNING", "RIGHT", "ROLLBACK", "ROW", "ROWID", "ROWS",
        "SAVEPOINT", "SELECT", "SET", "STORED", "STRICT", "TABLE", "TEMP", "TEMPORARY", "THEN", "TIES", "TO",
        "TRANSACTION", "TRIGGER", "TRUE", "UNBOUNDED", "UNION", "UNIQUE", "UPDATE", "USING", "VACUUM", "VALUES",
        "VIEW", "VIRTUAL", "WHEN", "WHERE", "WINDOW", "WITH", "WITHOUT",
    ]

    /// Declared types people write, including the ones affinity maps.
    static let types: Set<String> = [
        "INTEGER", "INT", "TINYINT", "SMALLINT", "MEDIUMINT", "BIGINT", "REAL", "DOUBLE", "FLOAT", "NUMERIC",
        "DECIMAL", "BOOLEAN", "TEXT", "VARCHAR", "CHAR", "CLOB", "BLOB", "DATE", "DATETIME", "ANY",
    ]

    /// Built-in scalar, aggregate, window, date and JSON functions.
    static let functions: Set<String> = [
        "ABS", "AVG", "CHANGES", "CHAR", "COALESCE", "COUNT", "CUME_DIST", "DATE", "DATETIME", "DENSE_RANK",
        "FIRST_VALUE", "FORMAT", "GLOB", "GROUP_CONCAT", "HEX", "IFNULL", "IIF", "INSTR", "JSON", "JSON_ARRAY",
        "JSON_EACH", "JSON_EXTRACT", "JSON_GROUP_ARRAY", "JSON_GROUP_OBJECT", "JSON_INSERT", "JSON_OBJECT",
        "JSON_REMOVE", "JSON_REPLACE", "JSON_SET", "JSON_TREE", "JSON_TYPE", "JSON_VALID", "JULIANDAY", "LAG",
        "LAST_INSERT_ROWID", "LAST_VALUE", "LEAD", "LENGTH", "LIKE", "LOWER", "LTRIM", "MAX", "MIN", "NTH_VALUE",
        "NTILE", "NULLIF", "PERCENT_RANK", "PRINTF", "QUOTE", "RANDOM", "RANDOMBLOB", "RANK", "REPLACE", "ROUND",
        "ROW_NUMBER", "RTRIM", "SIGN", "SQLITE_VERSION", "STRFTIME", "SUBSTR", "SUBSTRING", "SUM", "TIME",
        "TOTAL", "TOTAL_CHANGES", "TRIM", "TYPEOF", "UNICODE", "UNIXEPOCH", "UPPER", "ZEROBLOB", "BM25",
        "HIGHLIGHT", "SNIPPET",
    ]
}
