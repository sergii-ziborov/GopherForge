import SwiftUI

/// What the relationship editor opens with: a key to change, or the parts of
/// a new one that are already known (from the diagram, the column tapped and
/// the table tapped after it).
struct RelationshipRequest: Identifiable {
    let id = UUID()
    var childTable: String
    var childColumn: String = ""
    var parentTable: String = ""
    var parentColumn: String = ""
    /// The key being changed, nil for a new one.
    var existing: SQLiteSchema.ForeignKey?
}

/// Adds, changes or removes a foreign key. SQLite has no ALTER TABLE for
/// keys, so a key on an existing column is made by rebuilding the child
/// table from its own CREATE TABLE with only the key changed; a key on a new
/// column is a plain ADD COLUMN.
struct RelationshipEditorView: View {
    let model: DatabaseModel
    let request: RelationshipRequest
    @State private var childTable = ""
    @State private var childColumn = ""
    @State private var newColumnName = ""
    @State private var parentTable = ""
    @State private var parentColumn = ""
    @State private var onDelete: SQLiteEdit.ReferentialAction = .noAction
    @State private var onUpdate: SQLiteEdit.ReferentialAction = .noAction
    @State private var orphans: Int64 = 0
    @State private var problem: String?
    @State private var confirmsDelete = false
    @State private var prepared = false
    @Environment(\.dismiss) private var dismiss

    static let newColumn = "\u{1}new"

    private var child: SQLiteSchema.Table? { model.schema.table(named: childTable) }
    private var parent: SQLiteSchema.Table? { model.schema.table(named: parentTable) }
    private var addsColumn: Bool { childColumn == Self.newColumn }
    private var composite: Bool { (request.existing?.from.count ?? 1) > 1 }
    private var keyName: String { addsColumn ? newColumnName.trimmingCharacters(in: .whitespaces) : childColumn }

    var body: some View {
        NavigationStack {
            Form {
                if composite, let existing = request.existing {
                    Section {
                        Text("\(existing.from.joined(separator: ", ")) → \(existing.table)(\(existing.to.joined(separator: ", ")))")
                            .font(.callout.monospaced())
                    } footer: {
                        Text("A key over several columns can be deleted here; change it in the SQL tab.")
                    }
                } else {
                    fromSection
                    toSection
                    Section {
                        ReferentialActionPickers(onDelete: $onDelete, onUpdate: $onUpdate)
                    } header: {
                        Text("Rules")
                    }
                    checks
                    if let sql {
                        Section {
                            SQLHighlightedText(sql: sql + ";")
                        } header: {
                            Text("SQL")
                        } footer: {
                            if !addsColumn {
                                Text("SQLite cannot add or change a key on an existing column, so \(childTable) is rebuilt: a new table with this definition gets its rows, indexes and triggers, then takes its name. If anything fails, nothing changes.")
                            }
                        }
                    }
                }
                if request.existing != nil {
                    Section {
                        Button("Delete relationship", role: .destructive) { confirmsDelete = true }
                            .accessibilityIdentifier("database.deleteRelationship")
                    } footer: {
                        Text("The column and its values stay; only the rule that ties them to \(request.existing?.table ?? "the parent") goes.")
                    }
                }
                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle(request.existing == nil ? "New relationship" : "Relationship")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                if !composite {
                    ToolbarItem(placement: .confirmationAction) {
                        Button(request.existing == nil ? "Add" : "Save", action: save)
                            .disabled(sql == nil)
                            .accessibilityIdentifier("database.saveRelationship")
                    }
                }
            }
            .confirmationDialog("Delete this relationship?", isPresented: $confirmsDelete, titleVisibility: .visible) {
                Button("Delete relationship", role: .destructive, action: remove)
            } message: {
                Text("\(childTable) is rebuilt without the key. Its rows stay as they are.")
            }
            .onAppear(perform: prepare)
            .task(id: "\(childTable).\(childColumn)->\(parentTable).\(parentColumn)") { countOrphans() }
        }
    }

    // MARK: Sections

    private var fromSection: some View {
        Section {
            Picker("Table", selection: $childTable) {
                ForEach(model.schema.tables.filter { $0.kind == .table }) { Text($0.name).tag($0.name) }
            }
            .disabled(request.existing != nil)
            .accessibilityIdentifier("database.relationship.childTable")
            Picker("Column", selection: $childColumn) {
                ForEach(child?.columns.filter { !$0.generated } ?? [], id: \.name) { column in
                    Text("\(column.name)  \(column.type.lowercased())").tag(column.name)
                }
                if request.existing == nil { Text("New column…").tag(Self.newColumn) }
            }
            .accessibilityIdentifier("database.relationship.childColumn")
            if addsColumn {
                TextField("column_name", text: $newColumnName)
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .accessibilityIdentifier("database.relationship.newColumn")
            }
        } header: {
            Text("From: the column that holds the key")
        }
    }

    private var toSection: some View {
        Section {
            Picker("Table", selection: $parentTable) {
                Text("Choose").tag("")
                ForEach(model.schema.tables.filter { $0.kind == .table }) { Text($0.name).tag($0.name) }
            }
            .accessibilityIdentifier("database.relationship.parentTable")
            if let parent {
                if parent.referenceableColumns.isEmpty {
                    Text("\(parent.name) has no primary key or unique column. Give it one first: SQLite refuses every write to a key that points at anything else.")
                        .font(.callout).foregroundStyle(GopherForgeTheme.warning)
                } else {
                    Picker("Column", selection: $parentColumn) {
                        ForEach(parent.referenceableColumns, id: \.self) { Text($0).tag($0) }
                    }
                    .accessibilityIdentifier("database.relationship.parentColumn")
                }
            }
        } header: {
            Text("To: the row it points at")
        }
    }

    @ViewBuilder private var checks: some View {
        let childType = addsColumn ? nil : child?.column(named: childColumn)?.type
        let parentType = parent?.column(named: parentColumn)?.type
        let mismatch = childType.flatMap { childType in
            parentType.map { SQLiteSchema.Affinity(declaredType: childType) != SQLiteSchema.Affinity(declaredType: $0) }
        } ?? false
        if mismatch || orphans > 0 {
            Section {
                if mismatch {
                    Label("\(childColumn) is \(childType?.lowercased() ?? "untyped") but \(parentColumn) is \(parentType?.lowercased() ?? "untyped"); values that look alike may not match.",
                          systemImage: "exclamationmark.circle")
                }
                if orphans > 0 {
                    Label(model.enforcesForeignKeys
                          ? "\(orphans) row\(orphans == 1 ? "" : "s") of \(childTable) point\(orphans == 1 ? "s" : "") at no \(parentTable) row, so SQLite will refuse the key. Fix them first, or turn off Enforce foreign keys in Structure."
                          : "\(orphans) row\(orphans == 1 ? "" : "s") of \(childTable) point\(orphans == 1 ? "s" : "") at no \(parentTable) row. They stay, and Check foreign keys lists them.",
                          systemImage: "exclamationmark.triangle")
                        .accessibilityIdentifier("database.relationship.orphans")
                }
            }
            .font(.callout)
            .foregroundStyle(GopherForgeTheme.warning)
        }
    }

    // MARK: SQL

    /// The statement that makes the key: ADD COLUMN for a new column, the
    /// rebuilt table's CREATE TABLE otherwise. Nil while something is missing.
    private var sql: String? {
        guard let child, let parent, !parentColumn.isEmpty, !keyName.isEmpty, !composite,
              parent.referenceableColumns.contains(parentColumn) else { return nil }
        if addsColumn {
            let type = parent.column(named: parentColumn)?.type ?? ""
            return SQLiteEdit.addColumn(to: child.name, name: keyName, type: type, references: (parent.name, parentColumn),
                                        onDelete: onDelete, onUpdate: onUpdate)
        }
        return definition()?.sql(named: child.name)
    }

    private func definition() -> TableDefinition? {
        guard let child, var definition = TableDefinition(sql: child.sql) else { return nil }
        if let existing = request.existing {
            guard definition.removeForeignKey(from: existing.from, to: existing.table) else { return nil }
        } else if let current = child.foreignKey(for: childColumn), current.from == [childColumn] {
            // One key per column: a new link from a linked column replaces it.
            definition.removeForeignKey(from: current.from, to: current.table)
        }
        definition.addForeignKey(columns: [childColumn], parent: parentTable, parentColumns: [parentColumn],
                                 onDelete: onDelete, onUpdate: onUpdate)
        return definition
    }

    // MARK: Actions

    private func prepare() {
        guard !prepared else { return }
        prepared = true
        childTable = request.childTable
        if let existing = request.existing {
            childColumn = existing.from.first ?? ""
            parentTable = model.schema.tables.first { $0.name.caseInsensitiveCompare(existing.table) == .orderedSame }?.name ?? existing.table
            parentColumn = existing.to.first ?? ""
            onDelete = SQLiteEdit.ReferentialAction(rawValue: existing.onDelete) ?? .noAction
            onUpdate = SQLiteEdit.ReferentialAction(rawValue: existing.onUpdate) ?? .noAction
        } else {
            parentTable = request.parentTable
            childColumn = request.childColumn.isEmpty ? (child?.columns.first { $0.primaryKey == 0 }?.name ?? Self.newColumn) : request.childColumn
            let keys = parent?.referenceableColumns ?? []
            parentColumn = keys.contains(request.parentColumn) ? request.parentColumn : keys.first ?? ""
            if !parentTable.isEmpty, addsColumn { newColumnName = parentTable.lowercased() + "_id" }
        }
    }

    private func countOrphans() {
        if parentColumn.isEmpty || addsColumn || child?.column(named: childColumn) == nil || parent?.column(named: parentColumn) == nil {
            orphans = 0
            return
        }
        let c = SQLiteSchema.quoted(childColumn), p = SQLiteSchema.quoted(parentColumn)
        let sql = "SELECT count(*) FROM \(SQLiteSchema.quoted(childTable)) WHERE \(c) IS NOT NULL AND \(c) NOT IN (SELECT \(p) FROM \(SQLiteSchema.quoted(parentTable)) WHERE \(p) IS NOT NULL)"
        orphans = (try? model.query(sql).rows.first?.first?.integerValue) ?? 0
    }

    private func save() {
        do {
            if addsColumn {
                guard let sql else { return }
                try model.run(sql)
            } else {
                guard let child, let definition = definition() else {
                    throw SQLiteRebuild.Failure(message: "The table's definition could not be read, so the key was not changed. Change it in the SQL tab.")
                }
                try model.rebuild(child, as: definition)
            }
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }

    private func remove() {
        do {
            guard let existing = request.existing, let child, var definition = TableDefinition(sql: child.sql),
                  definition.removeForeignKey(from: existing.from, to: existing.table) else {
                throw SQLiteRebuild.Failure(message: "The key could not be found in the table's definition. Remove it in the SQL tab.")
            }
            try model.rebuild(child, as: definition)
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}
