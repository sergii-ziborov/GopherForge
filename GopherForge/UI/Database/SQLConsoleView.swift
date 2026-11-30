import SwiftUI

/// Type SQL, run it, see what came back.
///
/// Every statement in the box runs in order, like a script; the grid shows the
/// last one that returned rows. Results are capped so a careless `SELECT *`
/// on a big table cannot freeze the phone.
struct SQLConsoleView: View {
    let connection: SQLiteConnection
    /// Called after a run, because the statement may have changed the schema.
    let didRun: () -> Void

    @State private var sql = "SELECT name, type FROM sqlite_schema;"
    @State private var result: SQLiteResult?
    @State private var summary: String?
    @State private var problem: String?
    @State private var history: [String] = []
    private let rowLimit = 1_000

    private static let snippets: [(title: String, sql: String)] = [
        ("Tables and views", "SELECT name, type FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name;"),
        ("Schema version", "PRAGMA user_version;"),
        ("Integrity check", "PRAGMA integrity_check;"),
        ("Foreign key check", "PRAGMA foreign_key_check;"),
        ("Query plan", "EXPLAIN QUERY PLAN SELECT * FROM sqlite_schema;"),
        ("SQLite version", "SELECT sqlite_version();"),
        ("Compact (VACUUM)", "VACUUM;"),
    ]

    var body: some View {
        VStack(spacing: 0) {
            TextEditor(text: $sql)
                .font(.callout.monospaced())
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .frame(minHeight: 110, maxHeight: 180)
                .padding(.horizontal, 8)
                .background(Color(.secondarySystemBackground))
                .accessibilityIdentifier("database.sql")

            HStack {
                Menu {
                    ForEach(Self.snippets, id: \.title) { snippet in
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
    }

    private func run() {
        let script = sql
        do {
            let results = try connection.executeScript(script, rowLimit: rowLimit)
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
        didRun()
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
