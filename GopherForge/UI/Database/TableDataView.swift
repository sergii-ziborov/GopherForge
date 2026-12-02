import SwiftUI

/// A table's rows: search across every column, filters, an order, pages of
/// 100, and a tap to edit a row or add one.
struct TableDataView: View {
    let model: DatabaseModel
    let tableName: String
    /// Opens a query in the SQL console.
    let openInConsole: (String) -> Void

    @State private var query = TableQuery()
    @State private var result = SQLiteResult()
    @State private var total: Int64 = 0
    @State private var page = 0
    @State private var problem: String?
    @State private var editing: RowEditorView.Target?
    @State private var showsFilters = false
    @State private var showsStructure = false
    private let pageSize = 100

    private var table: SQLiteSchema.Table? { model.schema.table(named: tableName) }

    var body: some View {
        VStack(spacing: 0) {
            if let table {
                controls(table)
                if let problem {
                    Label(problem, systemImage: "exclamationmark.triangle")
                        .font(.callout)
                        .foregroundStyle(GopherForgeTheme.warning)
                        .padding()
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                DataGrid(result: result, table: table, sortColumn: query.sortColumn, ascending: query.ascending,
                         highlight: query.search) { index in
                    let row = result.rows[index]
                    editing = .init(key: SQLiteRowKey.of(row: row, columns: result.columns, in: table),
                                    values: Dictionary(zip(result.columns, row), uniquingKeysWith: { first, _ in first }),
                                    isNew: false)
                } onSort: { column in
                    if query.sortColumn == column { query.ascending.toggle() } else { query.sortColumn = column; query.ascending = true }
                }
                pager
            } else {
                ContentUnavailableView("No table named \(tableName)", systemImage: "tablecells")
            }
        }
        .navigationTitle(tableName)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItemGroup(placement: .primaryAction) {
                if let table, table.isEditable {
                    Button {
                        editing = .init(key: nil, values: [:], isNew: true)
                    } label: { Label("Add row", systemImage: "plus") }
                        .accessibilityIdentifier("database.addRow")
                }
                Menu {
                    Button { showsStructure = true } label: { Label("Structure, keys and indexes", systemImage: "key") }
                    if let table {
                        Button { openInConsole(query.display(for: table)) } label: {
                            Label("Open this query in SQL", systemImage: "chevron.left.forwardslash.chevron.right")
                        }
                    }
                } label: { Label("More", systemImage: "ellipsis.circle") }
            }
        }
        .navigationDestination(isPresented: $showsStructure) { TableStructureView(model: model, tableName: tableName) }
        .sheet(isPresented: $showsFilters) {
            if let table { TableFilterView(table: table, query: $query) }
        }
        .sheet(item: $editing, onDismiss: load) { target in
            NavigationStack {
                if let table { RowEditorView(model: model, table: table, target: target) }
            }
        }
        .onAppear(perform: load)
        .onChange(of: query) { page = 0; load() }
    }

    private func controls(_ table: SQLiteSchema.Table) -> some View {
        VStack(spacing: 6) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField("Search every column", text: $query.search)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.search)
                    .accessibilityIdentifier("database.tableSearch")
                if !query.search.isEmpty {
                    Button { query.search = "" } label: { Image(systemName: "xmark.circle.fill") }
                        .foregroundStyle(.secondary)
                        .accessibilityLabel("Clear search")
                }
                Button { showsFilters = true } label: {
                    Label(query.filters.isEmpty ? "Filter" : "Filter (\(query.filters.count))",
                          systemImage: query.filters.isEmpty ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                        .labelStyle(.iconOnly)
                        .font(.title3)
                }
                .accessibilityIdentifier("database.filter")
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 10))

            if !query.filters.isEmpty || query.sortColumn != nil {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(query.filters) { filter in
                            chip("\(filter.column) \(filter.op.rawValue)\(filter.op.takesValue ? " \(filter.value)" : "")") {
                                query.filters.removeAll { $0.id == filter.id }
                            }
                        }
                        if let sort = query.sortColumn {
                            chip("sorted by \(sort) \(query.ascending ? "↑" : "↓")") { query.sortColumn = nil }
                        }
                    }
                }
            }
        }
        .padding(.horizontal)
        .padding(.top, 6)
        .padding(.bottom, 4)
    }

    private func chip(_ text: String, remove: @escaping () -> Void) -> some View {
        Button(action: remove) {
            HStack(spacing: 4) {
                Text(text).lineLimit(1)
                Image(systemName: "xmark").font(.caption2.weight(.bold))
            }
            .font(.caption.monospaced())
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(GopherForgeTheme.accentWash(), in: Capsule())
        }
        .buttonStyle(.plain)
    }

    private var pager: some View {
        HStack {
            Button { page -= 1; load() } label: { Label("Previous", systemImage: "chevron.left") }
                .disabled(page == 0)
            Spacer()
            Text(result.rows.isEmpty ? (query.isFiltered ? "No matching rows" : "No rows")
                 : "\(page * pageSize + 1)–\(page * pageSize + result.rows.count) of \(total)\(query.isFiltered ? " matching" : "")")
                .font(.caption.monospacedDigit())
                .foregroundStyle(.secondary)
            Spacer()
            Button { page += 1; load() } label: { Label("Next", systemImage: "chevron.right") }
                .disabled(Int64((page + 1) * pageSize) >= total)
        }
        .labelStyle(.iconOnly)
        .padding(.horizontal)
        .padding(.vertical, 8)
        .background(.bar)
    }

    private func load() {
        guard let table else { return }
        do {
            let select = query.select(from: table, limit: pageSize, offset: page * pageSize)
            result = try model.query(select.sql, select.arguments, rowLimit: pageSize)
            let counted = query.count(in: table)
            total = try model.query(counted.sql, counted.arguments).rows.first?.first?.integerValue ?? 0
            problem = nil
        } catch {
            problem = error.localizedDescription
            result = SQLiteResult()
        }
    }
}

/// Rows in sized columns; the header sorts, a row opens its editor.
struct DataGrid: View {
    let result: SQLiteResult
    let table: SQLiteSchema.Table
    let sortColumn: String?
    let ascending: Bool
    var highlight = ""
    let onSelect: (Int) -> Void
    let onSort: (String) -> Void

    private var shown: [(offset: Int, name: String)] {
        result.columns.enumerated().filter { $0.element != TableQuery.rowIDColumn }.map { ($0.offset, $0.element) }
    }

    private var widths: [CGFloat] {
        shown.map { column in
            let longest = result.rows.prefix(100).map { min($0[column.offset].display.count, 36) }.max() ?? 0
            return min(max(CGFloat(max(longest, column.name.count + 2)) * 7.4 + 18, 64), 280)
        }
    }

    var body: some View {
        let widths = widths
        ScrollView([.horizontal, .vertical]) {
            LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                Section {
                    ForEach(Array(result.rows.enumerated()), id: \.offset) { index, row in
                        Button { onSelect(index) } label: {
                            HStack(spacing: 0) {
                                ForEach(Array(shown.enumerated()), id: \.offset) { position, column in
                                    cell(row[column.offset]).frame(width: widths[position], alignment: .leading)
                                }
                            }
                            .padding(.vertical, 7)
                            .background(index.isMultiple(of: 2) ? Color.clear : Color(.secondarySystemBackground).opacity(0.5))
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("database.row.\(index)")
                    }
                } header: {
                    HStack(spacing: 0) {
                        ForEach(Array(shown.enumerated()), id: \.offset) { position, column in
                            Button { onSort(column.name) } label: { header(column.name) }
                                .buttonStyle(.plain)
                                .frame(width: widths[position], alignment: .leading)
                        }
                    }
                    .padding(.vertical, 8)
                    .background(.bar)
                }
            }
            .padding(.horizontal, 8)
        }
        .defaultScrollAnchor(.topLeading)
        .accessibilityIdentifier("database.grid")
    }

    private func header(_ name: String) -> some View {
        let column = table.column(named: name)
        return HStack(spacing: 3) {
            if let column, column.primaryKey > 0 {
                Image(systemName: "key.fill").font(.caption2).foregroundStyle(GopherForgeTheme.warning)
            } else if table.foreignKey(for: name) != nil {
                Image(systemName: "link").font(.caption2).foregroundStyle(GopherForgeTheme.accent)
            }
            Text(name).font(.caption.monospaced().weight(.semibold)).lineLimit(1)
            if sortColumn == name {
                Image(systemName: ascending ? "arrow.up" : "arrow.down").font(.caption2.weight(.bold))
            }
        }
        .padding(.horizontal, 6)
    }

    private func cell(_ value: SQLiteValue) -> some View {
        Text(DataGrid.highlighted(value.display, query: value.isNull ? "" : highlight))
            .font(.caption.monospaced())
            .foregroundStyle(value.isNull ? .secondary : .primary)
            .italic(value.isNull)
            .lineLimit(2)
            .padding(.horizontal, 6)
    }

    /// The value with each occurrence of the search text marked.
    static func highlighted(_ text: String, query: String) -> AttributedString {
        var attributed = AttributedString(text)
        guard !query.isEmpty else { return attributed }
        var searchStart = attributed.startIndex
        while searchStart < attributed.endIndex,
              let range = attributed[searchStart...].range(of: query, options: .caseInsensitive) {
            attributed[range].backgroundColor = GopherForgeTheme.sun.opacity(0.45)
            searchStart = range.upperBound
        }
        return attributed
    }
}

/// Filters on columns, combined with AND or OR.
struct TableFilterView: View {
    let table: SQLiteSchema.Table
    @Binding var query: TableQuery
    @State private var draft = TableQuery()
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Rows must match", selection: $draft.matchAll) {
                        Text("all filters").tag(true)
                        Text("any filter").tag(false)
                    }
                }
                ForEach($draft.filters) { $filter in
                    Section {
                        Picker("Column", selection: $filter.column) {
                            ForEach(table.columns, id: \.name) { Text($0.name).tag($0.name) }
                        }
                        Picker("Condition", selection: $filter.op) {
                            ForEach(TableQuery.Operator.allCases) { Text($0.rawValue).tag($0) }
                        }
                        if filter.op.takesValue {
                            TextField("Value", text: $filter.value)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .font(.body.monospaced())
                        }
                        Button("Remove filter", role: .destructive) {
                            draft.filters.removeAll { $0.id == filter.id }
                        }
                    }
                }
                Section {
                    Button { draft.filters.append(.init(column: table.columns.first?.name ?? "")) } label: {
                        Label("Add filter", systemImage: "plus.circle")
                    }
                    .disabled(table.columns.isEmpty)
                    .accessibilityIdentifier("database.addFilter")
                    Picker("Sort by", selection: $draft.sortColumn) {
                        Text("Insertion order").tag(String?.none)
                        ForEach(table.columns, id: \.name) { Text($0.name).tag(Optional($0.name)) }
                    }
                    if draft.sortColumn != nil {
                        Toggle("Ascending", isOn: $draft.ascending)
                    }
                }
                if !draft.filters.isEmpty {
                    Section("As SQL") { SQLHighlightedText(sql: draft.display(for: table)) }
                }
            }
            .navigationTitle("Filter \(table.name)")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Apply") { query = draft; dismiss() }
                        .accessibilityIdentifier("database.applyFilter")
                }
                ToolbarItem(placement: .bottomBar) {
                    Button("Clear all", role: .destructive) { draft.filters = []; draft.sortColumn = nil }
                        .disabled(draft.filters.isEmpty && draft.sortColumn == nil)
                }
            }
            .onAppear { draft = query }
        }
    }
}
