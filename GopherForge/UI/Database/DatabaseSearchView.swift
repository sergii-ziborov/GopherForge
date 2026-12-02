import SwiftUI

/// Search the whole database: names in the schema, or values in every table.
struct DatabaseSearchView: View {
    let model: DatabaseModel
    let open: (String) -> Void

    enum Scope: String, CaseIterable, Identifiable {
        case schema = "Tables and fields"
        case data = "Data"
        var id: String { rawValue }
    }

    @State private var text = ""
    @State private var scope: Scope = .schema
    @State private var dataHits: [DataSearchHit] = []
    @State private var searching = false
    @State private var problem: String?
    @State private var editing: (hit: DataSearchHit, target: RowEditorView.Target)?

    var body: some View {
        VStack(spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField(scope == .schema ? "Table, column, type or index" : "Any value in any table", text: $text)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.search)
                    .accessibilityIdentifier("database.search")
                if !text.isEmpty {
                    Button { text = "" } label: { Image(systemName: "xmark.circle.fill") }
                        .foregroundStyle(.secondary)
                        .accessibilityLabel("Clear search")
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 10))
            .padding(.horizontal)

            Picker("Search in", selection: $scope) {
                ForEach(Scope.allCases) { Text($0.rawValue).tag($0) }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal)
            .accessibilityIdentifier("database.searchScope")

            List {
                if let problem {
                    Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning)
                }
                switch scope {
                case .schema: schemaResults
                case .data: dataResults
                }
            }
            .listStyle(.plain)
        }
        .padding(.top, 4)
        .task(id: "\(scope.rawValue)|\(text)") { await searchData() }
        .sheet(isPresented: Binding(get: { editing != nil }, set: { if !$0 { editing = nil } }), onDismiss: {
            Task { await searchData(immediately: true) }
        }) {
            if let editing, let table = model.schema.table(named: editing.hit.table) {
                NavigationStack { RowEditorView(model: model, table: table, target: editing.target) }
            }
        }
    }

    @ViewBuilder private var schemaResults: some View {
        let hits = model.schema.search(text)
        if text.trimmingCharacters(in: .whitespaces).isEmpty {
            prompt("Find a table, column, type, index, key or trigger by name.")
        } else if hits.isEmpty {
            prompt("Nothing in the schema matches “\(text)”.")
        } else {
            ForEach(hits) { hit in
                Button { open(hit.table) } label: {
                    HStack(spacing: 10) {
                        Image(systemName: icon(for: hit.kind)).foregroundStyle(GopherForgeTheme.accent).frame(width: 22)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(DataGrid.highlighted(hit.name, query: text)).font(.body.monospaced())
                            Text("\(hit.kind.rawValue) · \(hit.kind == .table || hit.kind == .view ? "" : "\(hit.table) · ")\(hit.detail)")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
    }

    @ViewBuilder private var dataResults: some View {
        if text.trimmingCharacters(in: .whitespaces).isEmpty {
            prompt("Search every text and number in every table. Blobs are skipped.")
        } else if searching && dataHits.isEmpty {
            HStack { ProgressView(); Text("Searching…").foregroundStyle(.secondary) }
        } else if dataHits.isEmpty {
            prompt("No value contains “\(text)”.")
        } else {
            let tables = dataHits.map(\.table).reduce(into: [String]()) { if !$0.contains($1) { $0.append($1) } }
            ForEach(tables, id: \.self) { table in
                Section {
                    ForEach(dataHits.filter { $0.table == table }) { hit in
                        Button { edit(hit) } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(DataGrid.highlighted(hit.excerpt, query: text)).font(.callout.monospaced()).lineLimit(2)
                                Text(hit.column + rowLabel(hit)).font(.caption).foregroundStyle(.secondary)
                            }
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                } header: {
                    Button { open(table) } label: {
                        Label(table, systemImage: "tablecells").font(.caption.monospaced().weight(.semibold))
                    }
                }
            }
            if dataHits.count >= 200 {
                prompt("Showing the first 200 matches; search for something more specific.")
            }
        }
    }

    private func prompt(_ text: String) -> some View {
        Text(text).font(.callout).foregroundStyle(.secondary).listRowSeparator(.hidden)
    }

    private func rowLabel(_ hit: DataSearchHit) -> String {
        switch hit.key {
        case let .rowID(id)?: " · rowid \(id)"
        case let .primaryKey(values)?: " · key " + values.map(\.display).joined(separator: ", ")
        case nil: ""
        }
    }

    private func icon(for kind: SchemaSearchHit.Kind) -> String {
        switch kind {
        case .table: "tablecells"
        case .view: "eye"
        case .column: "character.cursor.ibeam"
        case .index: "list.number"
        case .foreignKey: "link"
        case .trigger: "bolt"
        }
    }

    private func edit(_ hit: DataSearchHit) {
        editing = (hit, .init(key: hit.key, values: Dictionary(zip(hit.columns, hit.row), uniquingKeysWith: { first, _ in first }),
                              isNew: false))
    }

    /// Waits for typing to pause, then searches every table.
    private func searchData(immediately: Bool = false) async {
        guard scope == .data else { return }
        let query = text
        guard !query.trimmingCharacters(in: .whitespaces).isEmpty, let connection = model.connection else {
            dataHits = []
            return
        }
        if !immediately {
            try? await Task.sleep(for: .milliseconds(300))
            guard !Task.isCancelled else { return }
        }
        searching = true
        defer { searching = false }
        do {
            dataHits = try model.schema.searchData(query, in: connection)
            problem = nil
        } catch {
            problem = error.localizedDescription
        }
    }
}
