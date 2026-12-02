import SwiftUI

/// A table's columns, keys and indexes, and changes to them: indexes and
/// columns, renaming, retyping and deleting columns, and relationships to
/// other tables. What ALTER TABLE cannot do — a new or changed key on an
/// existing column, another type — rebuilds the table (see `SQLiteRebuild`).
struct TableStructureView: View {
    let model: DatabaseModel
    let tableName: String
    @State private var problem: String?
    @State private var dropping: SQLiteSchema.Index?
    @State private var createsIndex = false
    @State private var addsColumn = false
    @State private var violations: [String]?
    @State private var relationship: RelationshipRequest?
    @State private var editingColumn: SQLiteSchema.Column?

    private var table: SQLiteSchema.Table? { model.schema.table(named: tableName) }

    var body: some View {
        List {
            if let problem {
                Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning)
            }
            if let table {
                summary(table)
                columns(table)
                keys(table)
                if table.kind == .table { indexes(table) }
                let triggers = model.schema.triggers.filter { $0.table == table.name }
                if !triggers.isEmpty {
                    Section("Triggers") {
                        ForEach(triggers, id: \.name) { trigger in
                            DisclosureGroup { SQLHighlightedText(sql: trigger.sql) } label: { Text(trigger.name).font(.body.monospaced()) }
                        }
                    }
                }
                Section("Schema") { SQLHighlightedText(sql: table.sql) }
            }
        }
        .navigationTitle(tableName)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let table, table.kind == .table {
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button { createsIndex = true } label: { Label("New index", systemImage: "list.number") }
                        Button { addsColumn = true } label: { Label("Add column", systemImage: "plus.rectangle") }
                        Button { relationship = RelationshipRequest(childTable: table.name) } label: {
                            Label("Add relationship", systemImage: "link.badge.plus")
                        }
                    } label: { Label("Change", systemImage: "plus") }
                        .accessibilityIdentifier("database.structure.add")
                }
            }
        }
        .sheet(isPresented: $createsIndex) {
            if let table { CreateIndexView(model: model, table: table) }
        }
        .sheet(isPresented: $addsColumn) {
            if let table { AddColumnView(model: model, table: table) }
        }
        .sheet(item: $relationship) { RelationshipEditorView(model: model, request: $0) }
        .sheet(item: $editingColumn) { column in
            if let table { EditColumnView(model: model, table: table, column: column) }
        }
        .confirmationDialog("Drop index \(dropping?.name ?? "")?", isPresented: Binding(
            get: { dropping != nil }, set: { if !$0 { dropping = nil } }
        ), titleVisibility: .visible) {
            Button("Drop index", role: .destructive) {
                if let index = dropping { perform(SQLiteEdit.dropIndex(named: index.name)) }
            }
        } message: {
            Text("Queries that used it get slower; the data is untouched.")
        }
    }

    private func summary(_ table: SQLiteSchema.Table) -> some View {
        Section {
            LabeledContent("Kind", value: table.kind == .view ? "view" : table.kind == .virtual ? "virtual table" : "table")
            if let count = table.rowCount { LabeledContent("Rows", value: "\(count)") }
            if table.withoutRowID { LabeledContent("Storage", value: "WITHOUT ROWID") }
            if table.strict { LabeledContent("Types", value: "STRICT") }
        }
    }

    private func columns(_ table: SQLiteSchema.Table) -> some View {
        Section("Columns") {
            ForEach(table.columns, id: \.name) { column in
                Button { if table.kind == .table { editingColumn = column } } label: { columnRow(column, in: table) }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("database.column.\(column.name)")
            }
        }
    }

    private func columnRow(_ column: SQLiteSchema.Column, in table: SQLiteSchema.Table) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    if column.primaryKey > 0 { Image(systemName: "key.fill").foregroundStyle(GopherForgeTheme.warning) }
                    if table.foreignKey(for: column.name) != nil { Image(systemName: "link").foregroundStyle(GopherForgeTheme.accent) }
                    Text(column.name).font(.body.monospaced())
                    Spacer()
                    Text(column.type.isEmpty ? "any" : column.type).font(.caption.monospaced()).foregroundStyle(.secondary)
                }
                let flags = [
                    column.primaryKey > 0 ? "primary key" : nil,
                    column.notNull ? "not null" : nil,
                    column.defaultValue.map { "default \($0)" },
                    column.generated ? "generated" : nil,
                    "\(column.affinity.rawValue.lowercased()) affinity",
                ].compactMap { $0 }
                Text(flags.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
            }
            if table.kind == .table {
                Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
            }
        }
        .contentShape(Rectangle())
    }

    @ViewBuilder private func keys(_ table: SQLiteSchema.Table) -> some View {
        Section {
            LabeledContent("Primary key") {
                Text(table.primaryKey.isEmpty ? (table.rowIDAlias != nil ? "rowid (implicit)" : "none")
                     : table.primaryKey.joined(separator: ", "))
                    .font(.callout.monospaced())
            }
            ForEach(Array(table.foreignKeys.enumerated()), id: \.offset) { _, key in
                Button { relationship = RelationshipRequest(childTable: table.name, existing: key) } label: {
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Label("\(key.from.joined(separator: ", ")) → \(key.table)(\(key.to.joined(separator: ", ")))", systemImage: "link")
                                .font(.callout.monospaced())
                            Text("ON DELETE \(key.onDelete) · ON UPDATE \(key.onUpdate)").font(.caption).foregroundStyle(.secondary)
                            if !table.indexes.contains(where: { $0.columns.first == key.from.first }) {
                                Text("No index starts with \(key.from.first ?? ""): deleting from \(key.table) scans this table.")
                                    .font(.caption).foregroundStyle(GopherForgeTheme.warning)
                            }
                        }
                        Spacer()
                        Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("database.foreignKey.\(key.from.joined(separator: ","))")
            }
            if table.kind == .table {
                Button { relationship = RelationshipRequest(childTable: table.name) } label: {
                    Label("Add relationship", systemImage: "link.badge.plus")
                }
                .accessibilityIdentifier("database.addRelationship")
            }
            ForEach(table.indexes.filter { $0.origin == "u" }, id: \.name) { index in
                LabeledContent("Unique") { Text(index.columns.joined(separator: ", ")).font(.callout.monospaced()) }
            }
            let referencing = model.schema.tables.filter { other in other.foreignKeys.contains { $0.table == table.name } }
            if !referencing.isEmpty {
                LabeledContent("Referenced by") {
                    Text(referencing.map(\.name).joined(separator: ", ")).font(.callout.monospaced())
                }
            }
            Toggle("Enforce foreign keys", isOn: Binding(get: { model.enforcesForeignKeys },
                                                       set: { model.setEnforcesForeignKeys($0) }))
            if !table.foreignKeys.isEmpty {
                Button("Check foreign keys", action: { check(table) })
                if let violations {
                    if violations.isEmpty {
                        Label("Every reference has its parent row.", systemImage: "checkmark.circle").foregroundStyle(.green)
                    } else {
                        ForEach(violations, id: \.self) { Text($0).font(.caption.monospaced()).foregroundStyle(GopherForgeTheme.warning) }
                    }
                }
            }
        } header: {
            Text("Keys")
        } footer: {
            Text("SQLite checks foreign keys only on connections that turn them on. The switch applies to this browser; programs set PRAGMA foreign_keys themselves.")
        }
    }

    private func indexes(_ table: SQLiteSchema.Table) -> some View {
        Section("Indexes") {
            if table.indexes.isEmpty {
                Text("No indexes. Lookups on any column but the key scan every row.").font(.callout).foregroundStyle(.secondary)
            }
            ForEach(table.indexes, id: \.name) { index in
                VStack(alignment: .leading, spacing: 3) {
                    Text(index.name).font(.body.monospaced())
                    let kind = index.origin == "pk" ? "for the PRIMARY KEY" : index.origin == "u" ? "for a UNIQUE constraint" : nil
                    Text(([index.columns.joined(separator: ", "), index.unique ? "unique" : nil, index.partial ? "partial" : nil,
                           kind.map { "automatic, \($0)" }] as [String?]).compactMap { $0 }.joined(separator: " · "))
                        .font(.caption).foregroundStyle(.secondary)
                }
                .swipeActions {
                    if !index.isAutomatic {
                        Button("Drop", role: .destructive) { dropping = index }
                    }
                }
                .contextMenu {
                    if !index.isAutomatic {
                        Button(role: .destructive) { dropping = index } label: { Label("Drop index", systemImage: "trash") }
                    }
                }
            }
            Button { createsIndex = true } label: { Label("New index", systemImage: "plus.circle") }
                .accessibilityIdentifier("database.newIndex")
        }
    }

    private func perform(_ sql: String) {
        do {
            try model.run(sql)
            problem = nil
        } catch {
            problem = error.localizedDescription
        }
        dropping = nil
    }

    private func check(_ table: SQLiteSchema.Table) {
        do {
            let rows = try model.query("SELECT rowid, parent, fkid FROM pragma_foreign_key_check(?)", [.init(value: .text(table.name))]).rows
            violations = rows.map { "row \($0[0].display) points at a missing \($0[1].display) row" }
        } catch {
            problem = error.localizedDescription
        }
    }
}

/// CREATE INDEX with columns in order, UNIQUE and a partial WHERE.
struct CreateIndexView: View {
    let model: DatabaseModel
    let table: SQLiteSchema.Table
    @State private var chosen: [(name: String, descending: Bool)] = []
    @State private var unique = false
    @State private var name = ""
    @State private var condition = ""
    @State private var problem: String?
    @Environment(\.dismiss) private var dismiss

    private var sql: String {
        SQLiteEdit.createIndex(named: name.isEmpty ? suggested : name, on: table.name, columns: chosen, unique: unique, where: condition)
    }
    private var suggested: String { SQLiteEdit.suggestedIndexName(table: table.name, columns: chosen.map(\.name), unique: unique) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    ForEach(table.columns.filter { !$0.generated }, id: \.name) { column in
                        let position = chosen.firstIndex { $0.name == column.name }
                        Button {
                            if let position { chosen.remove(at: position) } else { chosen.append((column.name, false)) }
                        } label: {
                            HStack {
                                Image(systemName: position == nil ? "circle" : "\(min(position! + 1, 50)).circle.fill")
                                    .foregroundStyle(GopherForgeTheme.accent)
                                Text(column.name).font(.body.monospaced()).foregroundStyle(.primary)
                                Spacer()
                                if let position {
                                    Button(chosen[position].descending ? "DESC" : "ASC") { chosen[position].descending.toggle() }
                                        .font(.caption.monospaced())
                                        .buttonStyle(.bordered)
                                }
                            }
                        }
                        .accessibilityIdentifier("database.indexColumn.\(column.name)")
                    }
                } header: {
                    Text("Columns, in key order")
                } footer: {
                    Text("An index helps a query when its WHERE or ORDER BY uses the first columns of the key.")
                }
                Section {
                    Toggle("Unique", isOn: $unique)
                    TextField(suggested, text: $name)
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    TextField("Only rows where… (optional)", text: $condition)
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                } footer: {
                    Text("A partial index covers only rows that match its WHERE, for example deleted_at IS NULL.")
                }
                if !chosen.isEmpty {
                    Section("SQL") { SQLHighlightedText(sql: sql + ";") }
                }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle("New index on \(table.name)")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Create") {
                        do { try model.run(sql); dismiss() } catch { problem = error.localizedDescription }
                    }
                    .disabled(chosen.isEmpty)
                    .accessibilityIdentifier("database.createIndex")
                }
            }
        }
    }
}

/// ALTER TABLE ADD COLUMN, optionally as a foreign key to another table.
struct AddColumnView: View {
    let model: DatabaseModel
    let table: SQLiteSchema.Table
    @State private var name = ""
    @State private var type = "TEXT"
    @State private var defaultValue = ""
    @State private var references = false
    @State private var parent = ""
    @State private var parentColumn = ""
    @State private var onDelete: SQLiteEdit.ReferentialAction = .noAction
    @State private var problem: String?
    @Environment(\.dismiss) private var dismiss

    private var parentTable: SQLiteSchema.Table? { model.schema.table(named: parent) }
    private var sql: String {
        SQLiteEdit.addColumn(to: table.name, name: name, type: type, defaultValue: defaultValue,
                             references: references && !parent.isEmpty ? (parent, parentColumn) : nil, onDelete: onDelete)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("column_name", text: $name)
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("database.newColumnName")
                    ColumnTypePicker(type: $type, strict: table.strict)
                    if !references {
                        TextField("Default (optional), e.g. 0 or 'new'", text: $defaultValue)
                            .font(.body.monospaced())
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                    }
                }
                Section {
                    Toggle("References another table", isOn: $references)
                    if references {
                        Picker("Table", selection: $parent) {
                            Text("Choose").tag("")
                            ForEach(model.schema.tables.filter { $0.kind == .table }) { Text($0.name).tag($0.name) }
                        }
                        if let parentTable {
                            Picker("Column", selection: $parentColumn) {
                                ForEach(parentTable.columns, id: \.name) { Text($0.name).tag($0.name) }
                            }
                        }
                        Picker("On delete", selection: $onDelete) {
                            ForEach(SQLiteEdit.ReferentialAction.allCases) { Text($0.rawValue).tag($0) }
                        }
                    }
                } footer: {
                    Text(references ? "A new key column starts as NULL in every existing row; SQLite allows no other default here." : "")
                }
                if !name.isEmpty {
                    Section("SQL") { SQLHighlightedText(sql: sql + ";") }
                }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle("Add column to \(table.name)")
            .navigationBarTitleDisplayMode(.inline)
            .onChange(of: parent) {
                parentColumn = parentTable?.primaryKey.first ?? parentTable?.columns.first?.name ?? ""
                if let key = parentTable?.column(named: parentColumn), !key.type.isEmpty { type = key.type.uppercased() }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Add") {
                        do { try model.run(sql); dismiss() } catch { problem = error.localizedDescription }
                    }
                    .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || (references && parentColumn.isEmpty))
                    .accessibilityIdentifier("database.addColumn")
                }
            }
        }
    }
}

/// One column of an existing table: rename it (ALTER TABLE RENAME COLUMN),
/// give it another type (a rebuild), or delete it (ALTER TABLE DROP COLUMN).
struct EditColumnView: View {
    let model: DatabaseModel
    let table: SQLiteSchema.Table
    let column: SQLiteSchema.Column
    @State private var name = ""
    @State private var type = ""
    @State private var problem: String?
    @State private var confirmsDelete = false
    @State private var prepared = false
    @Environment(\.dismiss) private var dismiss

    private var renamed: Bool { !trimmedName.isEmpty && trimmedName != column.name }
    private var retyped: Bool { type != column.type }
    private var trimmedName: String { name.trimmingCharacters(in: .whitespaces) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("column_name", text: $name)
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("database.editColumn.name")
                    if column.generated {
                        LabeledContent("Type", value: column.type.isEmpty ? "none" : column.type)
                    } else {
                        ColumnTypePicker(type: $type, strict: table.strict)
                    }
                } footer: {
                    Text(column.generated ? "A generated column's type is part of its expression; change it in the SQL tab."
                         : SQLiteDDL.describe(type: type))
                }
                if retyped {
                    Section {
                        Text("SQLite cannot change a column's type in place, so \(table.name) is rebuilt with the new type and its rows copied across. \(table.strict ? "In a STRICT table a value that does not fit the new type stops the change, and nothing is lost." : "Values keep what they are; the new type decides how values written from now on are stored.")")
                            .font(.callout).foregroundStyle(.secondary)
                    }
                }
                if renamed || retyped {
                    Section("SQL") { SQLHighlightedText(sql: statements.joined(separator: ";\n") + ";") }
                }
                Section {
                    Button("Delete column", role: .destructive) { confirmsDelete = true }
                        .accessibilityIdentifier("database.editColumn.delete")
                } footer: {
                    Text("SQLite cannot delete a column that is part of the primary key, is UNIQUE, is indexed, or is used by a foreign key, a view, a trigger or a CHECK; it says which.")
                }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle(column.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save", action: save)
                        .disabled(!(renamed || retyped) || trimmedName.isEmpty)
                        .accessibilityIdentifier("database.editColumn.save")
                }
            }
            .confirmationDialog("Delete \(column.name) and its values?", isPresented: $confirmsDelete, titleVisibility: .visible) {
                Button("Delete column", role: .destructive, action: delete)
            }
            .onAppear {
                guard !prepared else { return }
                prepared = true
                name = column.name
                type = column.type
            }
        }
    }

    private var statements: [String] {
        var list: [String] = []
        if renamed {
            list.append("ALTER TABLE \(SQLiteSchema.quoted(table.name)) RENAME COLUMN \(SQLiteSchema.quoted(column.name)) TO \(SQLiteSchema.quoted(trimmedName))")
        }
        if retyped, var definition = TableDefinition(sql: table.sql) {
            definition.setType(type, ofColumn: column.name)
            if renamed {
                list.append("-- then \(table.name) is rebuilt with \(trimmedName) as \(type.isEmpty ? "untyped" : type)")
            } else {
                list.append(definition.sql(named: table.name))
            }
        }
        return list
    }

    private func save() {
        do {
            var current = table
            if renamed {
                try model.run(statements[0])
                guard let fresh = model.schema.table(named: table.name) else { throw SQLiteRebuild.Failure(message: "The table is gone.") }
                current = fresh
            }
            if retyped {
                guard var definition = TableDefinition(sql: current.sql),
                      definition.setType(type, ofColumn: renamed ? trimmedName : column.name) else {
                    throw SQLiteRebuild.Failure(message: "The table's definition could not be read, so the type was not changed. Change it in the SQL tab.")
                }
                try model.rebuild(current, as: definition)
            }
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }

    private func delete() {
        do {
            try model.run("ALTER TABLE \(SQLiteSchema.quoted(table.name)) DROP COLUMN \(SQLiteSchema.quoted(column.name))")
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}
