import SwiftUI

/// A new table, designed column by column: each column with its own type,
/// key, NOT NULL, UNIQUE, default and link to another table, and the CREATE
/// TABLE it makes shown as it changes.
struct NewTableView: View {
    let model: DatabaseModel
    /// Called with the new table's name once it exists.
    var onCreated: (String) -> Void = { _ in }
    @State private var draft = TableDraft()
    @State private var editing: TableDraft.Column.ID?
    @State private var problem: String?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("table_name", text: $draft.name)
                        .font(.body.monospaced())
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("database.newTable.name")
                } header: {
                    Text("Name")
                }
                Section {
                    ForEach(draft.columns) { column in
                        Button { editing = column.id } label: { ColumnDraftRow(column: column) }
                            .accessibilityIdentifier("database.newTable.column.\(column.name)")
                    }
                    .onDelete { draft.columns.remove(atOffsets: $0) }
                    .onMove { draft.columns.move(fromOffsets: $0, toOffset: $1) }
                    Button {
                        let column = TableDraft.Column()
                        draft.columns.append(column)
                        editing = column.id
                    } label: {
                        Label("Add column", systemImage: "plus.circle")
                    }
                    .accessibilityIdentifier("database.newTable.addColumn")
                } header: {
                    Text("Columns")
                } footer: {
                    Text("Tap a column to set its type and constraints. Swipe to remove one; touch and hold to reorder.")
                }
                Section {
                    Toggle("STRICT", isOn: $draft.strict)
                    Toggle("WITHOUT ROWID", isOn: $draft.withoutRowID)
                } header: {
                    Text("Options")
                } footer: {
                    Text("STRICT makes SQLite refuse a value of the wrong type instead of storing it anyway. WITHOUT ROWID stores rows by their primary key, which suits small rows with a text or composite key.")
                }
                let problems = draft.problems
                if !problems.isEmpty {
                    Section {
                        ForEach(problems, id: \.self) { Label($0, systemImage: "exclamationmark.circle").font(.callout) }
                    }
                    .foregroundStyle(GopherForgeTheme.warning)
                }
                Section("SQL") { SQLHighlightedText(sql: draft.sql + ";") }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle("New table")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(item: $editing) { id in
                if let index = draft.columns.firstIndex(where: { $0.id == id }) {
                    ColumnDraftView(model: model, draft: $draft, index: index)
                }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Create", action: create)
                        .disabled(!draft.problems.isEmpty)
                        .accessibilityIdentifier("database.createTable")
                }
            }
        }
    }

    private func create() {
        do {
            try model.run(draft.sql)
            let name = draft.name.trimmingCharacters(in: .whitespaces)
            dismiss()
            onCreated(name)
        } catch {
            problem = error.localizedDescription
        }
    }
}

/// A column in the designer's list: its name, type and what is set on it.
private struct ColumnDraftRow: View {
    let column: TableDraft.Column

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: column.primaryKey ? "key.fill" : column.reference != nil ? "link" : "circle.dotted")
                .foregroundStyle(column.primaryKey ? GopherForgeTheme.warning : GopherForgeTheme.accent)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 2) {
                Text(column.name.isEmpty ? "unnamed" : column.name)
                    .font(.body.monospaced())
                    .foregroundStyle(column.name.isEmpty ? .secondary : .primary)
                let flags = [
                    column.primaryKey ? "primary key" : nil,
                    column.autoIncrement ? "autoincrement" : nil,
                    column.notNull ? "not null" : nil,
                    column.unique ? "unique" : nil,
                    SQLiteDDL.defaultExpression(column.defaultValue).map { "default \($0)" },
                    column.reference.map { "→ \($0.table).\($0.column)" },
                ].compactMap { $0 }
                if !flags.isEmpty {
                    Text(flags.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                }
            }
            Spacer()
            Text(column.type.isEmpty ? "none" : column.type).font(.caption.monospaced()).foregroundStyle(.secondary)
            Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
        }
        .contentShape(Rectangle())
    }
}

/// One column of a table being designed.
struct ColumnDraftView: View {
    let model: DatabaseModel
    @Binding var draft: TableDraft
    let index: Int
    @FocusState private var nameFocused: Bool

    private var column: Binding<TableDraft.Column> { $draft.columns[index] }
    /// Tables a column can point at: the existing ones and the one being made.
    private var parents: [String] {
        let existing = model.schema.tables.filter { $0.kind == .table }.map(\.name)
        let own = draft.name.trimmingCharacters(in: .whitespaces)
        return own.isEmpty || existing.contains(own) ? existing : existing + [own]
    }

    var body: some View {
        Form {
            Section {
                TextField("column_name", text: column.name)
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .focused($nameFocused)
                    .accessibilityIdentifier("database.draftColumn.name")
                ColumnTypePicker(type: column.type, strict: draft.strict)
            } footer: {
                Text(SQLiteDDL.describe(type: column.wrappedValue.type))
            }
            Section {
                Toggle("Primary key", isOn: column.primaryKey)
                    .accessibilityIdentifier("database.draftColumn.primaryKey")
                if column.wrappedValue.primaryKey, column.wrappedValue.type.uppercased() == "INTEGER" {
                    Toggle("AUTOINCREMENT", isOn: column.autoIncrement)
                }
                Toggle("Not null", isOn: column.notNull)
                    .accessibilityIdentifier("database.draftColumn.notNull")
                if !column.wrappedValue.primaryKey {
                    Toggle("Unique", isOn: column.unique)
                }
                TextField("Default (optional): 0, 'text', CURRENT_TIMESTAMP", text: column.defaultValue)
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .accessibilityIdentifier("database.draftColumn.default")
            } header: {
                Text("Constraints")
            } footer: {
                Text(column.wrappedValue.autoIncrement
                     ? "AUTOINCREMENT never reuses the id of a deleted row; without it SQLite may hand out the largest id again."
                     : "Text in Default is quoted for you unless it is a number, NULL, TRUE/FALSE, a CURRENT_ keyword or an expression in parentheses.")
            }
            Section {
                Toggle("Points at another table", isOn: Binding(
                    get: { column.wrappedValue.reference != nil },
                    set: { column.wrappedValue.reference = $0 ? TableDraft.Reference() : nil }
                ))
                .accessibilityIdentifier("database.draftColumn.references")
                if column.wrappedValue.reference != nil {
                    Picker("Table", selection: Binding(
                        get: { column.wrappedValue.reference?.table ?? "" },
                        set: { pick(parent: $0) }
                    )) {
                        Text("Choose").tag("")
                        ForEach(parents, id: \.self) { Text($0).tag($0) }
                    }
                    .accessibilityIdentifier("database.draftColumn.parentTable")
                    let keys = keyColumns(of: column.wrappedValue.reference?.table ?? "")
                    if !(column.wrappedValue.reference?.table ?? "").isEmpty {
                        if keys.isEmpty {
                            Text("That table has no primary key or unique column to point at.")
                                .font(.callout).foregroundStyle(GopherForgeTheme.warning)
                        } else {
                            Picker("Column", selection: Binding(
                                get: { column.wrappedValue.reference?.column ?? "" },
                                set: { column.wrappedValue.reference?.column = $0 }
                            )) {
                                ForEach(keys, id: \.self) { Text($0).tag($0) }
                            }
                        }
                    }
                    ReferentialActionPickers(
                        onDelete: Binding(get: { column.wrappedValue.reference?.onDelete ?? .noAction },
                                          set: { column.wrappedValue.reference?.onDelete = $0 }),
                        onUpdate: Binding(get: { column.wrappedValue.reference?.onUpdate ?? .noAction },
                                          set: { column.wrappedValue.reference?.onUpdate = $0 }))
                }
            } header: {
                Text("Relationship")
            } footer: {
                Text("A foreign key: each value must be a row of the other table. It shows as a line in the Diagram.")
            }
        }
        .navigationTitle(column.wrappedValue.name.isEmpty ? "New column" : column.wrappedValue.name)
        .navigationBarTitleDisplayMode(.inline)
        .onAppear { if column.wrappedValue.name.isEmpty { nameFocused = true } }
    }

    /// Columns of `table` a key may point at; for the table being designed,
    /// its own primary key or unique columns.
    private func keyColumns(of table: String) -> [String] {
        if let existing = model.schema.table(named: table) { return existing.referenceableColumns }
        guard table == draft.name.trimmingCharacters(in: .whitespaces) else { return [] }
        let keys = draft.columns.filter(\.primaryKey)
        return (keys.count == 1 ? keys : []).map(\.name) + draft.columns.filter { $0.unique && !$0.primaryKey }.map(\.name)
    }

    private func pick(parent: String) {
        let key = keyColumns(of: parent).first ?? ""
        column.wrappedValue.reference?.table = parent
        column.wrappedValue.reference?.column = key
        // A key column usually has its parent key's type.
        if let type = model.schema.table(named: parent)?.column(named: key)?.type, !type.isEmpty {
            let allowed = SQLiteDDL.types(strict: draft.strict)
            if allowed.contains(type.uppercased()) { column.wrappedValue.type = type.uppercased() }
        } else if parent == draft.name.trimmingCharacters(in: .whitespaces),
                  let type = draft.columns.first(where: { $0.name == key })?.type {
            column.wrappedValue.type = type
        }
    }
}

/// The declared types a column can have, with the column's current type kept
/// when it is not one of them.
struct ColumnTypePicker: View {
    @Binding var type: String
    let strict: Bool

    var body: some View {
        let choices = SQLiteDDL.types(strict: strict)
        Picker("Type", selection: $type) {
            ForEach(choices, id: \.self) { Text($0).tag($0) }
            if !strict { Text("none").tag("") }
            if !type.isEmpty, !choices.contains(type) { Text(type).tag(type) }
        }
        .accessibilityIdentifier("database.column.type")
    }
}

/// ON DELETE and ON UPDATE, explained.
struct ReferentialActionPickers: View {
    @Binding var onDelete: SQLiteEdit.ReferentialAction
    @Binding var onUpdate: SQLiteEdit.ReferentialAction

    var body: some View {
        Picker("When the parent is deleted", selection: $onDelete) {
            ForEach(SQLiteEdit.ReferentialAction.allCases) { Text($0.rawValue).tag($0) }
        }
        .accessibilityIdentifier("database.relationship.onDelete")
        Picker("When its key changes", selection: $onUpdate) {
            ForEach(SQLiteEdit.ReferentialAction.allCases) { Text($0.rawValue).tag($0) }
        }
        Text(Self.explain(onDelete)).font(.caption).foregroundStyle(.secondary)
    }

    static func explain(_ action: SQLiteEdit.ReferentialAction) -> String {
        switch action {
        case .noAction: "NO ACTION: deleting a parent that still has rows here fails (checked at the end of the statement)."
        case .restrict: "RESTRICT: deleting a parent that still has rows here fails at once."
        case .cascade: "CASCADE: deleting a parent deletes its rows here too."
        case .setNull: "SET NULL: deleting a parent leaves its rows here with NULL in this column."
        case .setDefault: "SET DEFAULT: deleting a parent puts this column's default into its rows here."
        }
    }
}
