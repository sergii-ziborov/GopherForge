import SwiftUI

/// One database: what is in it, and a console to ask it anything.
struct DatabaseBrowserView: View {
    let url: URL
    @State private var connection: SQLiteConnection?
    @State private var objects: [SchemaObject] = []
    @State private var mode: Mode = .tables
    @State private var problem: String?

    enum Mode: String, CaseIterable, Identifiable {
        case tables = "Tables"
        case sql = "SQL"
        var id: String { rawValue }
    }

    struct SchemaObject: Identifiable, Hashable {
        let name: String
        let type: String
        let sql: String
        let rowCount: Int64?
        var id: String { type + "." + name }
    }

    var body: some View {
        VStack(spacing: 0) {
            Picker("View", selection: $mode) {
                ForEach(Mode.allCases) { Text($0.rawValue).tag($0) }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal)
            .padding(.vertical, 8)
            .accessibilityIdentifier("database.mode")

            if let connection {
                switch mode {
                case .tables: tables(connection)
                case .sql: SQLConsoleView(connection: connection) { loadSchema() }
                }
            } else if let problem {
                ContentUnavailableView("Cannot open", systemImage: "exclamationmark.triangle", description: Text(problem))
            } else {
                ProgressView()
            }
        }
        .navigationTitle(url.lastPathComponent)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                ShareLink(item: url) { Label("Export", systemImage: "square.and.arrow.up") }
            }
        }
        .onAppear(perform: open)
        .onDisappear { connection?.close(); connection = nil }
    }

    @ViewBuilder private func tables(_ connection: SQLiteConnection) -> some View {
        List {
            let groups = Dictionary(grouping: objects, by: \.type)
            ForEach(["table", "view", "index", "trigger"], id: \.self) { type in
                if let items = groups[type], !items.isEmpty {
                    Section(type.capitalized + "s") {
                        ForEach(items) { object in
                            if type == "table" || type == "view" {
                                NavigationLink {
                                    TableRowsView(connection: connection, object: object)
                                } label: { row(object) }
                            } else {
                                DisclosureGroup { schemaText(object.sql) } label: { row(object) }
                            }
                        }
                    }
                }
            }
            if objects.isEmpty {
                ContentUnavailableView("Empty database", systemImage: "tablecells",
                                       description: Text("Create a table from the SQL tab, or run a program that does."))
            }
            if let problem {
                Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning)
            }
        }
        .refreshable { loadSchema() }
    }

    private func row(_ object: SchemaObject) -> some View {
        HStack {
            Text(object.name).font(.body.monospaced())
            Spacer()
            if let count = object.rowCount {
                Text("\(count) row\(count == 1 ? "" : "s")").font(.caption).foregroundStyle(.secondary)
            }
        }
        .accessibilityIdentifier("database.object.\(object.name)")
    }

    private func open() {
        guard connection == nil else { return }
        do {
            connection = try SQLiteConnection(path: SQLiteConnection.hostPath(of: url), create: false)
            loadSchema()
        } catch {
            problem = error.localizedDescription
        }
    }

    private func loadSchema() {
        guard let connection else { return }
        do {
            let result = try connection.execute(
                "SELECT name, type, coalesce(sql, '') FROM sqlite_schema "
                    + "WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name"
            )
            objects = result.rows.map { row in
                let name = row[0].display, type = row[1].display
                var count: Int64?
                if type == "table",
                   case let .integer(rows)? = try? connection.execute("SELECT count(*) FROM \(Self.quoted(name))").rows.first?.first {
                    count = rows
                }
                return SchemaObject(name: name, type: type, sql: row[2].display, rowCount: count)
            }
            problem = nil
        } catch {
            problem = error.localizedDescription
        }
    }

    static func quoted(_ identifier: String) -> String {
        "\"" + identifier.replacingOccurrences(of: "\"", with: "\"\"") + "\""
    }
}

func schemaText(_ sql: String) -> some View {
    ScrollView(.horizontal) {
        Text(sql.isEmpty ? "(created automatically)" : sql)
            .font(.caption.monospaced())
            .textSelection(.enabled)
            .padding(.vertical, 4)
    }
}

/// A table's rows, a page at a time, and its columns and schema.
struct TableRowsView: View {
    let connection: SQLiteConnection
    let object: DatabaseBrowserView.SchemaObject
    @State private var result = SQLiteResult()
    @State private var columns: [(name: String, type: String, flags: String)] = []
    @State private var page = 0
    @State private var problem: String?
    private let pageSize = 100

    var body: some View {
        List {
            Section("Rows") {
                if let problem {
                    Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning)
                } else {
                    SQLResultGrid(result: result)
                }
                HStack {
                    Button { page -= 1; load() } label: { Label("Previous", systemImage: "chevron.left") }
                        .disabled(page == 0)
                    Spacer()
                    Text("Rows \(page * pageSize + 1)–\(page * pageSize + result.rows.count)")
                        .font(.caption).foregroundStyle(.secondary)
                    Spacer()
                    Button { page += 1; load() } label: { Label("Next", systemImage: "chevron.right") }
                        .disabled(result.rows.count < pageSize)
                }
                .buttonStyle(.borderless)
                .labelStyle(.iconOnly)
            }
            if !columns.isEmpty {
                Section("Columns") {
                    ForEach(columns, id: \.name) { column in
                        LabeledContent {
                            Text([column.type, column.flags].filter { !$0.isEmpty }.joined(separator: " · "))
                                .font(.caption.monospaced())
                        } label: {
                            Text(column.name).font(.body.monospaced())
                        }
                    }
                }
            }
            Section("Schema") { schemaText(object.sql) }
        }
        .navigationTitle(object.name)
        .navigationBarTitleDisplayMode(.inline)
        .onAppear { loadColumns(); load() }
    }

    private func load() {
        do {
            result = try connection.execute(
                "SELECT * FROM \(DatabaseBrowserView.quoted(object.name)) LIMIT \(pageSize) OFFSET \(page * pageSize)",
                rowLimit: pageSize
            )
            problem = nil
        } catch { problem = error.localizedDescription }
    }

    private func loadColumns() {
        guard let info = try? connection.execute("PRAGMA table_info(\(DatabaseBrowserView.quoted(object.name)))") else { return }
        columns = info.rows.map { row in
            var flags: [String] = []
            if case let .integer(pk) = row[5], pk > 0 { flags.append("primary key") }
            if case let .integer(notNull) = row[3], notNull == 1 { flags.append("not null") }
            if !row[4].isNull { flags.append("default \(row[4].display)") }
            return (row[1].display, row[2].display, flags.joined(separator: ", "))
        }
    }
}
