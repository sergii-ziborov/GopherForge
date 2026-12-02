import SwiftUI

/// Type SQL, run it, see what came back.
///
/// Every statement in the box runs in order, like a script; the grid shows the
/// last one that returned rows. Results are capped so a careless `SELECT *`
/// on a big table cannot freeze the phone. The editor colours SQL and
/// completes keywords, functions and this database's tables and columns.
struct SQLConsoleView: View {
    let model: DatabaseModel

    @State private var sql = "SELECT name, type FROM sqlite_schema;"
    @State private var result: SQLiteResult?
    @State private var summary: String?
    @State private var problem: String?
    @State private var history: [String] = []
    private let rowLimit = 1_000

    private var snippets: [(title: String, sql: String)] {
        let first = model.schema.tables.first { $0.kind == .table }
        let name = first.map { SQLiteSchema.quoted($0.name) } ?? "items"
        let linked = model.schema.tables.first { !$0.foreignKeys.isEmpty }
        var list: [(String, String)] = [
            ("Tables and views", "SELECT name, type FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name;"),
            ("Create a table with keys", """
            CREATE TABLE authors (
              id   INTEGER PRIMARY KEY,
              name TEXT NOT NULL UNIQUE
            ) STRICT;

            CREATE TABLE books (
              id        INTEGER PRIMARY KEY,
              author_id INTEGER NOT NULL REFERENCES authors(id) ON DELETE CASCADE,
              title     TEXT NOT NULL
            ) STRICT;

            CREATE INDEX idx_books_author_id ON books (author_id);
            """),
            ("Create an index", "CREATE INDEX idx_name ON \(name) (column);"),
            ("Query plan", "EXPLAIN QUERY PLAN SELECT * FROM \(name) WHERE rowid = 1;"),
            ("Foreign keys of a table", "SELECT * FROM pragma_foreign_key_list('\(first?.name ?? "items")');"),
            ("Indexes of a table", "SELECT * FROM pragma_index_list('\(first?.name ?? "items")');"),
            ("Schema version", "PRAGMA user_version;"),
            ("Integrity check", "PRAGMA integrity_check;"),
            ("Foreign key check", "PRAGMA foreign_key_check;"),
            ("SQLite version", "SELECT sqlite_version();"),
            ("Compact (VACUUM)", "VACUUM;"),
        ]
        if let linked, let key = linked.foreignKeys.first, let from = key.from.first, let to = key.to.first {
            list.insert(("Join \(linked.name) to \(key.table)", """
            SELECT c.*, p.*
            FROM \(SQLiteSchema.quoted(linked.name)) AS c
            JOIN \(SQLiteSchema.quoted(key.table)) AS p ON p.\(SQLiteSchema.quoted(to)) = c.\(SQLiteSchema.quoted(from))
            LIMIT 100;
            """), at: 1)
        }
        return list
    }

    var body: some View {
        VStack(spacing: 0) {
            SyntaxCodeEditor(
                text: $sql,
                fileKind: .sql,
                fontSize: 14,
                completionIdentifiers: model.schema.identifiers,
                completionTables: Set(model.schema.tables.map(\.name)),
                textViewIdentifier: "database.sql"
            )
            .frame(minHeight: 130, maxHeight: 200)
            .background(Color(.secondarySystemBackground))

            HStack {
                Menu {
                    ForEach(snippets, id: \.title) { snippet in
                        Button(snippet.title) { sql = snippet.sql }
                    }
                    if !history.isEmpty {
                        Divider()
                        ForEach(history.prefix(10), id: \.self) { past in
                            Button(past.count > 60 ? String(past.prefix(60)) + "…" : past) { sql = past }
                        }
                    }
                } label: {
                    Label("Snippets", systemImage: "text.badge.plus")
                }
                Spacer()
                Button(action: run) {
                    Label("Run", systemImage: "play.fill")
                }
                .buttonStyle(.borderedProminent)
                .disabled(sql.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                .accessibilityIdentifier("database.run")
            }
            .padding(.horizontal)
            .padding(.vertical, 8)

            List {
                if let problem {
                    Label(problem, systemImage: "exclamationmark.triangle")
                        .foregroundStyle(GopherForgeTheme.warning)
                        .textSelection(.enabled)
                }
                if let summary {
                    Text(summary).font(.caption).foregroundStyle(.secondary)
                }
                if let result, !result.columns.isEmpty {
                    SQLResultGrid(result: result)
                }
            }
            .listStyle(.plain)
        }
        .onAppear(perform: takeRequest)
        .onChange(of: model.consoleRequest) { takeRequest() }
    }

    private func takeRequest() {
        guard let request = model.consoleRequest else { return }
        sql = request
        model.consoleRequest = nil
        run()
    }

    private func run() {
        let script = sql
        do {
            let results = try model.connection.map { try $0.executeScript(script, rowLimit: rowLimit) } ?? []
            let answer = results.last { !$0.columns.isEmpty } ?? results.last
            result = answer
            problem = nil
            if let answer {
                if !answer.columns.isEmpty {
                    summary = "\(answer.rows.count) row\(answer.rows.count == 1 ? "" : "s")"
                        + (answer.truncated ? ", first \(rowLimit) shown" : "")
                } else {
                    summary = "Done. \(answer.changes) row\(answer.changes == 1 ? "" : "s") changed."
                }
            } else {
                summary = "Nothing to run."
            }
            history.removeAll { $0 == script }
            history.insert(script, at: 0)
        } catch {
            problem = error.localizedDescription
            summary = nil
        }
        // The statement may have changed the schema.
        model.reload()
    }
}

/// Rows in columns, scrollable sideways, NULL shown as NULL rather than blank.
struct SQLResultGrid: View {
    let result: SQLiteResult
    private let cellWidth: CGFloat = 140

    var body: some View {
        ScrollView(.horizontal) {
            Grid(alignment: .leading, horizontalSpacing: 12, verticalSpacing: 6) {
                GridRow {
                    ForEach(Array(result.columns.enumerated()), id: \.offset) { _, name in
                        Text(name).font(.caption.monospaced().weight(.semibold))
                            .frame(width: cellWidth, alignment: .leading)
                    }
                }
                Divider()
                ForEach(Array(result.rows.enumerated()), id: \.offset) { _, row in
                    GridRow {
                        ForEach(Array(row.enumerated()), id: \.offset) { _, value in
                            Text(value.display)
                                .font(.caption.monospaced())
                                .foregroundStyle(value.isNull ? .secondary : .primary)
                                .italic(value.isNull)
                                .lineLimit(3)
                                .frame(width: cellWidth, alignment: .leading)
                                .textSelection(.enabled)
                        }
                    }
                }
            }
            .padding(.vertical, 4)
        }
        .accessibilityIdentifier("database.grid")
    }
}
