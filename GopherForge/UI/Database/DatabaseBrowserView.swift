import SwiftUI

/// One open database, shared by the browser's tabs: the connection, the
/// schema snapshot they all read, and the hand-off from a table to the console.
@MainActor @Observable
final class DatabaseModel {
    let url: URL
    private(set) var connection: SQLiteConnection?
    private(set) var schema = SQLiteSchema()
    var problem: String?
    /// PRAGMA foreign_keys for this connection. On, as it should be in every
    /// program; the browser lets you turn it off to repair data.
    private(set) var enforcesForeignKeys = true
    /// SQL a table asked to open in the console; the console takes it once.
    var consoleRequest: String?

    /// The connection closes itself when the model, and with it the
    /// browser, goes away (SQLiteConnection closes in its deinit).
    init(url: URL) { self.url = url }

    func open() {
        guard connection == nil else { return }
        do {
            let opened = try SQLiteConnection(path: SQLiteConnection.hostPath(of: url), create: false)
            _ = try? opened.execute("PRAGMA foreign_keys = ON")
            connection = opened
            reload()
        } catch {
            problem = error.localizedDescription
        }
    }

    func close() {
        connection?.close()
        connection = nil
    }

    func reload() {
        guard let connection else { return }
        do {
            schema = try SQLiteSchema.load(from: connection)
            problem = nil
        } catch {
            problem = error.localizedDescription
        }
    }

    /// Runs statements and refreshes the schema, which they may have changed.
    @discardableResult
    func run(_ sql: String, _ arguments: [SQLiteConnection.Argument] = []) throws -> SQLiteResult {
        guard let connection else { throw SQLiteError(code: 21, message: "The database is closed.") }
        defer { reload() }
        return try connection.executeScript(sql, arguments: arguments).last ?? SQLiteResult()
    }

    /// Reads without touching the schema snapshot.
    func query(_ sql: String, _ arguments: [SQLiteConnection.Argument] = [], rowLimit: Int = 10_000) throws -> SQLiteResult {
        guard let connection else { throw SQLiteError(code: 21, message: "The database is closed.") }
        return try connection.executeScript(sql, arguments: arguments, rowLimit: rowLimit).last ?? SQLiteResult()
    }

    /// Rebuilds a table from an edited definition (see `SQLiteRebuild`),
    /// then reads the schema again.
    func rebuild(_ table: SQLiteSchema.Table, as definition: TableDefinition) throws {
        guard let connection else { throw SQLiteError(code: 21, message: "The database is closed.") }
        defer {
            reload()
            enforcesForeignKeys = ((try? connection.execute("PRAGMA foreign_keys").rows.first?.first?.integerValue) ?? 0) == 1
        }
        try SQLiteRebuild.rebuild(table, as: definition, in: connection, checkForeignKeys: enforcesForeignKeys)
    }

    func setEnforcesForeignKeys(_ on: Bool) {
        _ = try? connection?.execute("PRAGMA foreign_keys = \(on ? "ON" : "OFF")")
        enforcesForeignKeys = ((try? connection?.execute("PRAGMA foreign_keys").rows.first?.first?.integerValue) ?? 0) == 1
    }
}

/// One database: its tables, a diagram of how they relate, search, and a
/// console to ask it anything.
struct DatabaseBrowserView: View {
    let url: URL
    @State private var model: DatabaseModel
    @State private var mode: Mode = .tables
    @State private var openedTable: TableRoute?
    @State private var createsTable = false
    @State private var relationship: RelationshipRequest?
    @State private var renaming: SQLiteSchema.Table?
    @State private var newName = ""
    @State private var dropping: SQLiteSchema.Table?

    init(url: URL) {
        self.url = url
        _model = State(initialValue: DatabaseModel(url: url))
    }

    enum Mode: String, CaseIterable, Identifiable {
        case tables = "Tables"
        case diagram = "Diagram"
        case search = "Search"
        case sql = "SQL"
        var id: String { rawValue }
    }

    struct TableRoute: Hashable, Identifiable {
        let name: String
        var structure = false
        var id: String { name + (structure ? "#structure" : "") }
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

            if model.connection != nil {
                switch mode {
                case .tables: tables
                case .diagram:
                    SchemaDiagramView(model: model, open: { openedTable = TableRoute(name: $0) },
                                      openStructure: { openedTable = TableRoute(name: $0, structure: true) },
                                      editRelationship: { relationship = $0 },
                                      newTable: { createsTable = true })
                case .search: DatabaseSearchView(model: model) { openedTable = TableRoute(name: $0) }
                case .sql: SQLConsoleView(model: model)
                }
            } else if let problem = model.problem {
                ContentUnavailableView("Cannot open", systemImage: "exclamationmark.triangle", description: Text(problem))
            } else {
                ProgressView()
            }
        }
        .navigationTitle(url.lastPathComponent)
        .navigationBarTitleDisplayMode(.inline)
        .navigationDestination(item: $openedTable) { route in
            if route.structure {
                TableStructureView(model: model, tableName: route.name)
            } else {
                TableDataView(model: model, tableName: route.name) { sql in
                    model.consoleRequest = sql
                    openedTable = nil
                    mode = .sql
                }
            }
        }
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button { createsTable = true } label: { Label("New table", systemImage: "plus") }
                    .disabled(model.connection == nil)
                    .accessibilityIdentifier("database.newTable")
            }
            ToolbarItem(placement: .primaryAction) {
                ShareLink(item: url) { Label("Export", systemImage: "square.and.arrow.up") }
            }
        }
        .sheet(isPresented: $createsTable) {
            NewTableView(model: model) { name in
                // From the diagram, the new table shows up there.
                if mode != .diagram {
                    mode = .tables
                    openedTable = TableRoute(name: name)
                }
            }
        }
        .sheet(item: $relationship) { RelationshipEditorView(model: model, request: $0) }
        .alert("Rename \(renaming?.name ?? "")", isPresented: Binding(
            get: { renaming != nil }, set: { if !$0 { renaming = nil } }
        )) {
            TextField("new_name", text: $newName)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
            Button("Rename") { rename() }
            Button("Cancel", role: .cancel) { renaming = nil }
        } message: {
            Text("Indexes, triggers, views and keys that name it follow the new name.")
        }
        .confirmationDialog("Delete \(dropping?.name ?? "")?", isPresented: Binding(
            get: { dropping != nil }, set: { if !$0 { dropping = nil } }
        ), titleVisibility: .visible) {
            Button(dropping?.kind == .view ? "Delete view" : "Delete table and its rows", role: .destructive) { drop() }
        } message: {
            Text(dropping?.kind == .view
                 ? "The view goes; the tables it reads stay."
                 : "Its rows, indexes and triggers go too. With foreign keys enforced, rows that point at it follow their ON DELETE rule, or block the delete.")
        }
        // Not closed on disappear: pushing a table hides this view, and the
        // table, its editor and the diagram all need the connection. It
        // closes when the browser goes away and the model with it.
        .onAppear(perform: model.open)
    }

    private var tables: some View {
        List {
            let schema = model.schema
            let groups: [(String, [SQLiteSchema.Table])] = [
                ("Tables", schema.tables.filter { $0.kind != .view }),
                ("Views", schema.tables.filter { $0.kind == .view }),
            ]
            ForEach(groups, id: \.0) { title, items in
                if !items.isEmpty {
                    Section(title) {
                        ForEach(items) { table in
                            Button { openedTable = TableRoute(name: table.name) } label: { row(table) }
                                .buttonStyle(.plain)
                                .swipeActions(edge: .trailing) {
                                    Button { openedTable = TableRoute(name: table.name, structure: true) } label: {
                                        Label("Structure", systemImage: "list.bullet.rectangle")
                                    }
                                    .tint(GopherForgeTheme.deepBlue)
                                    Button(role: .destructive) { dropping = table } label: {
                                        Label("Delete", systemImage: "trash")
                                    }
                                }
                                .contextMenu {
                                    Button { openedTable = TableRoute(name: table.name) } label: {
                                        Label("Data", systemImage: "tablecells")
                                    }
                                    Button { openedTable = TableRoute(name: table.name, structure: true) } label: {
                                        Label("Structure, keys and indexes", systemImage: "key")
                                    }
                                    if table.kind == .table {
                                        Button { newName = table.name; renaming = table } label: {
                                            Label("Rename…", systemImage: "pencil")
                                        }
                                    }
                                    Button(role: .destructive) { dropping = table } label: {
                                        Label(table.kind == .view ? "Delete view" : "Delete table", systemImage: "trash")
                                    }
                                }
                        }
                    }
                }
            }
            let indexes = schema.tables.flatMap { table in table.indexes.map { (table.name, $0) } }
            if !indexes.isEmpty {
                Section("Indexes") {
                    ForEach(indexes, id: \.1.name) { table, index in
                        DisclosureGroup {
                            SQLHighlightedText(sql: index.sql.isEmpty ? "-- created by SQLite for a \(index.origin == "pk" ? "PRIMARY KEY" : "UNIQUE") constraint" : index.sql)
                        } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(index.name).font(.body.monospaced())
                                Text("\(table) (\(index.columns.joined(separator: ", ")))\(index.unique ? " · unique" : "")")
                                    .font(.caption).foregroundStyle(.secondary)
                            }
                        }
                    }
                }
            }
            if !schema.triggers.isEmpty {
                Section("Triggers") {
                    ForEach(schema.triggers, id: \.name) { trigger in
                        DisclosureGroup { SQLHighlightedText(sql: trigger.sql) } label: {
                            Text(trigger.name).font(.body.monospaced())
                        }
                    }
                }
            }
            if schema.tables.isEmpty {
                ContentUnavailableView {
                    Label("Empty database", systemImage: "tablecells")
                } description: {
                    Text("Design a table column by column, write CREATE TABLE in the SQL tab, or run a program that makes one.")
                } actions: {
                    Button("New table") { createsTable = true }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("database.emptyNewTable")
                }
            }
            if let problem = model.problem {
                Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning)
            }
        }
        .refreshable { model.reload() }
    }

    private func row(_ table: SQLiteSchema.Table) -> some View {
        HStack(spacing: 10) {
            Image(systemName: table.kind == .view ? "eye" : table.kind == .virtual ? "magnifyingglass" : "tablecells")
                .foregroundStyle(GopherForgeTheme.accent)
                .frame(width: 22)
            VStack(alignment: .leading, spacing: 2) {
                Text(table.name).font(.body.monospaced())
                let details = [
                    "\(table.columns.count) column\(table.columns.count == 1 ? "" : "s")",
                    table.foreignKeys.isEmpty ? nil : "\(table.foreignKeys.count) FK",
                    table.indexes.isEmpty ? nil : "\(table.indexes.count) index\(table.indexes.count == 1 ? "" : "es")",
                    table.withoutRowID ? "WITHOUT ROWID" : nil,
                    table.strict ? "STRICT" : nil,
                    table.kind == .virtual ? "virtual" : nil,
                ].compactMap { $0 }
                Text(details.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            if let count = table.rowCount {
                Text("\(count) row\(count == 1 ? "" : "s")").font(.caption).foregroundStyle(.secondary)
            }
            Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
        }
        .contentShape(Rectangle())
        .accessibilityIdentifier("database.object.\(table.name)")
    }

    static func quoted(_ identifier: String) -> String { SQLiteSchema.quoted(identifier) }

    private func rename() {
        guard let table = renaming else { return }
        let name = newName.trimmingCharacters(in: .whitespaces)
        renaming = nil
        guard !name.isEmpty, name != table.name else { return }
        do {
            try model.run("ALTER TABLE \(Self.quoted(table.name)) RENAME TO \(Self.quoted(name))")
        } catch {
            model.problem = error.localizedDescription
        }
    }

    private func drop() {
        guard let table = dropping else { return }
        dropping = nil
        do {
            try model.run("DROP \(table.kind == .view ? "VIEW" : "TABLE") \(Self.quoted(table.name))")
        } catch {
            model.problem = error.localizedDescription
        }
    }
}

/// SQL in colour, read-only and selectable.
struct SQLHighlightedText: View {
    let sql: String
    var font: Font = .caption.monospaced()

    var body: some View {
        ScrollView(.horizontal) {
            Text(Self.attributed(sql))
                .font(font)
                .textSelection(.enabled)
                .padding(.vertical, 4)
                .fixedSize(horizontal: true, vertical: false)
        }
    }

    static func attributed(_ sql: String) -> AttributedString {
        var attributed = AttributedString(sql)
        for token in SourceFileKind.sql.tokens(in: sql) {
            guard let lower = AttributedString.Index(token.range.lowerBound, within: attributed),
                  let upper = AttributedString.Index(token.range.upperBound, within: attributed) else { continue }
            attributed[lower..<upper].foregroundColor = token.kind.color(in: .standard)
        }
        return attributed
    }
}
