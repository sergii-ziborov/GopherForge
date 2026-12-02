import SwiftUI

/// One row as a form: every column with its type and keys, NULL as a choice
/// rather than an empty string, a picker for foreign keys, and delete.
struct RowEditorView: View {
    struct Target: Identifiable {
        let id = UUID()
        /// nil for a new row, or a row that cannot be addressed (a view).
        let key: SQLiteRowKey?
        /// The row as read, by column name.
        let values: [String: SQLiteValue]
        let isNew: Bool
    }

    enum Field: Equatable {
        case value(String)
        case null
        /// Left out of the INSERT, so DEFAULT or the rowid fills it in.
        case unset
    }

    let model: DatabaseModel
    let table: SQLiteSchema.Table
    let target: Target
    @State private var fields: [String: Field] = [:]
    @State private var problem: String?
    @State private var confirmsDelete = false
    @State private var choices: [String: [SQLiteSchema.Choice]] = [:]
    @Environment(\.dismiss) private var dismiss

    private var readOnly: Bool { !table.isEditable || (!target.isNew && target.key == nil) }

    var body: some View {
        Form {
            if let problem {
                Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
            }
            ForEach(table.columns, id: \.name) { column in
                Section {
                    editor(for: column)
                } header: {
                    header(for: column)
                }
            }
            if !target.isNew, !readOnly {
                Section {
                    Button("Delete row", role: .destructive) { confirmsDelete = true }
                        .accessibilityIdentifier("database.deleteRow")
                }
            }
        }
        .navigationTitle(target.isNew ? "New row in \(table.name)" : table.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button(readOnly ? "Done" : "Cancel") { dismiss() } }
            if !readOnly {
                ToolbarItem(placement: .confirmationAction) {
                    Button(target.isNew ? "Add" : "Save", action: save).accessibilityIdentifier("database.saveRow")
                }
            }
        }
        .confirmationDialog("Delete this row?", isPresented: $confirmsDelete, titleVisibility: .visible) {
            Button("Delete", role: .destructive, action: delete)
        } message: {
            Text(model.enforcesForeignKeys && !table.foreignKeys.isEmpty ? "Foreign keys are enforced: rows that reference it may block the delete or be deleted with it." : "This cannot be undone.")
        }
        .onAppear(perform: prepare)
    }

    private func header(for column: SQLiteSchema.Column) -> some View {
        HStack(spacing: 6) {
            if column.primaryKey > 0 { Image(systemName: "key.fill").foregroundStyle(GopherForgeTheme.warning) }
            Text(column.name).font(.caption.monospaced().weight(.semibold)).textCase(nil)
            Text(column.type.isEmpty ? "any" : column.type).font(.caption2.monospaced()).textCase(nil)
            if column.notNull { Text("NOT NULL").font(.caption2) }
            if let key = table.foreignKey(for: column.name) {
                Label("\(key.table).\(key.to.first ?? "")", systemImage: "link").font(.caption2.monospaced()).textCase(nil)
            }
        }
    }

    @ViewBuilder private func editor(for column: SQLiteSchema.Column) -> some View {
        let field = fields[column.name] ?? .null
        if column.generated {
            Text(target.values[column.name]?.display ?? "computed by SQLite").font(.body.monospaced()).foregroundStyle(.secondary)
        } else if case let .blob(data)? = target.values[column.name] {
            LabeledContent("BLOB", value: ByteCountFormatter.string(fromByteCount: Int64(data.count), countStyle: .file))
            if !readOnly, field != .null {
                Button("Set to NULL") { fields[column.name] = .null }
            }
        } else {
            switch field {
            case let .value(text):
                TextField(column.defaultValue.map { "default \($0)" } ?? "value", text: Binding(
                    get: { text }, set: { fields[column.name] = .value($0) }
                ), axis: .vertical)
                .font(.body.monospaced())
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .keyboardType(column.affinity == .integer || column.affinity == .real ? .numbersAndPunctuation : .default)
                .disabled(readOnly)
                .accessibilityIdentifier("database.field.\(column.name)")
                if !readOnly { choose(column, current: text) }
            case .null:
                Text("NULL").italic().foregroundStyle(.secondary)
            case .unset:
                Text(column.defaultValue.map { "DEFAULT \($0)" } ?? (column.primaryKey > 0 ? "assigned by SQLite" : "NULL"))
                    .italic().foregroundStyle(.secondary)
            }
            let canClear = field == .null || field == .unset || !column.notNull
            let canDefault = target.isNew && field != .unset && (column.defaultValue != nil || column.primaryKey > 0)
            // Only when there is a button for it: an empty row reads as a missing control.
            if !readOnly, canClear || canDefault {
                HStack {
                    if field == .null || field == .unset {
                        Button("Enter a value") { fields[column.name] = .value("") }
                    } else if !column.notNull {
                        Button("Set to NULL") { fields[column.name] = .null }
                    }
                    if target.isNew, field != .unset, column.defaultValue != nil || column.primaryKey > 0 {
                        Spacer()
                        Button("Use default") { fields[column.name] = .unset }
                    }
                }
                .buttonStyle(.borderless)
                .font(.callout)
            }
        }
    }

    /// For a foreign key: the parent's rows to pick from, as a row of its own.
    @ViewBuilder private func choose(_ column: SQLiteSchema.Column, current: String) -> some View {
        if let options = choices[column.name], !options.isEmpty {
            Picker(selection: Binding(
                get: { options.contains { $0.value.editableText == current } ? current : "" },
                set: { if !$0.isEmpty { fields[column.name] = .value($0) } }
            )) {
                Text("Choose…").tag("")
                ForEach(options, id: \.self) { Text($0.label).tag($0.value.editableText) }
            } label: {
                Label("From \(table.foreignKey(for: column.name)?.table ?? "parent")", systemImage: "link")
            }
            .pickerStyle(.menu)
            .accessibilityIdentifier("database.choose.\(column.name)")
        }
    }

    private func prepare() {
        guard fields.isEmpty else { return }
        for column in table.columns {
            if target.isNew {
                let assigned = column.defaultValue != nil || (column.primaryKey > 0 && column.affinity == .integer)
                fields[column.name] = assigned ? .unset : .value("")
            } else {
                let value = target.values[column.name] ?? .null
                fields[column.name] = value.isNull ? .null : .value(value.editableText)
            }
        }
        if let connection = model.connection {
            choices = model.schema.parentChoices(for: table, in: connection)
        }
    }

    private func values(changedOnly: Bool) -> [(String, SQLiteValue)] {
        table.columns.compactMap { column in
            guard !column.generated, let field = fields[column.name] else { return nil }
            if case .blob = target.values[column.name], field != .null { return nil }
            let value: SQLiteValue
            switch field {
            case .unset: return nil
            case .null: value = .null
            case let .value(text): value = .parse(text, affinity: column.affinity)
            }
            if changedOnly, (target.values[column.name] ?? .null) == value { return nil }
            return (column.name, value)
        }
    }

    private func save() {
        do {
            if target.isNew {
                let statement = SQLiteEdit.insert(table, values: values(changedOnly: false))
                try model.run(statement.sql, statement.arguments)
            } else if let key = target.key {
                let changes = values(changedOnly: true)
                if !changes.isEmpty, let statement = SQLiteEdit.update(table, key: key, values: changes) {
                    try model.run(statement.sql, statement.arguments)
                }
            }
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }

    private func delete() {
        guard let key = target.key, let statement = SQLiteEdit.delete(table, key: key) else { return }
        do {
            try model.run(statement.sql, statement.arguments)
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}
