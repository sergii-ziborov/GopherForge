import SwiftUI
import UniformTypeIdentifiers

/// The SQLite files that belong to the open project.
///
/// They come from three places: a Go program that wrote them under
/// `/sandbox`, a file picked in Files, or "New database" here. Each opens in
/// a browser for its tables and a SQL console.
struct ProjectDatabasesView: View {
    let directory: URL
    @Environment(\.dismiss) private var dismiss
    @State private var entries: [ProjectDatabaseStore.Entry] = []
    @State private var isImporting = false
    @State private var isNaming = false
    @State private var newName = "app.db"
    @State private var problem: String?
    @State private var pendingDeletion: ProjectDatabaseStore.Entry?

    static let importTypes: [UTType] = {
        var types: [UTType] = [.data]
        for ext in ["sqlite", "sqlite3", "db", "db3"] {
            if let type = UTType(filenameExtension: ext) { types.insert(type, at: 0) }
        }
        return types
    }()

    var body: some View {
        NavigationStack {
            List {
                if entries.isEmpty {
                    Section {
                        ContentUnavailableView {
                            Label("No databases yet", systemImage: "cylinder.split.1x2")
                        } description: {
                            Text("A Go program that opens a file under /\u{2060}sandbox with gopherforge.app/sqlite "
                                + "keeps it here after each run. You can also import one from Files or start an empty one.")
                        }
                    }
                } else {
                    Section {
                        ForEach(entries) { entry in
                            NavigationLink {
                                DatabaseBrowserView(url: entry.url)
                            } label: {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(entry.name).font(.body.monospaced())
                                    Text("\(ByteCountFormatter.string(fromByteCount: entry.byteCount, countStyle: .file)) · "
                                        + entry.modified.formatted(.relative(presentation: .named)))
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                }
                            }
                            .accessibilityIdentifier("database.\(entry.name)")
                            .contextMenu {
                                ShareLink(item: entry.url) { Label("Export", systemImage: "square.and.arrow.up") }
                                Button(role: .destructive) { pendingDeletion = entry } label: { Label("Delete", systemImage: "trash") }
                            }
                            .swipeActions {
                                Button(role: .destructive) { pendingDeletion = entry } label: { Label("Delete", systemImage: "trash") }
                                ShareLink(item: entry.url) { Label("Export", systemImage: "square.and.arrow.up") }
                            }
                        }
                    } footer: {
                        Text("Each run of the project gets a copy in /sandbox, and what the program leaves there "
                            + "comes back here. Databases are not part of the .tar.gz source export; export them from this list.")
                    }
                }

                if let problem {
                    Section { Label(problem, systemImage: "exclamationmark.triangle").foregroundStyle(GopherForgeTheme.warning) }
                }
            }
            .navigationTitle("Databases")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Done") { dismiss() } }
                ToolbarItem(placement: .primaryAction) {
                    Menu {
                        Button { isNaming = true } label: { Label("New database", systemImage: "plus") }
                        Button { isImporting = true } label: { Label("Import from Files", systemImage: "folder") }
                    } label: {
                        Label("Add", systemImage: "plus")
                    }
                    .accessibilityIdentifier("database.add")
                }
            }
            .fileImporter(isPresented: $isImporting, allowedContentTypes: Self.importTypes) { result in
                switch result {
                case let .success(url):
                    do {
                        _ = try ProjectDatabaseStore.importDatabase(from: url, into: directory)
                        problem = nil
                    } catch { problem = error.localizedDescription }
                    reload()
                case let .failure(error):
                    problem = error.localizedDescription
                }
            }
            .alert("New database", isPresented: $isNaming) {
                TextField("Name", text: $newName)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                Button("Create") {
                    do {
                        _ = try ProjectDatabaseStore.createDatabase(named: newName, in: directory)
                        problem = nil
                    } catch { problem = error.localizedDescription }
                    reload()
                }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Programs open it as /sandbox/\(newName).")
            }
            .confirmationDialog(
                "Delete \(pendingDeletion?.name ?? "")?",
                isPresented: Binding(get: { pendingDeletion != nil }, set: { if !$0 { pendingDeletion = nil } }),
                titleVisibility: .visible
            ) {
                Button("Delete database", role: .destructive) {
                    if let entry = pendingDeletion { try? FileManager.default.removeItem(at: entry.url) }
                    pendingDeletion = nil
                    reload()
                }
            } message: {
                Text("Its tables and rows are removed from this project. The project's source is not touched.")
            }
            .onAppear(perform: reload)
        }
    }

    private func reload() {
        entries = ProjectDatabaseStore.list(in: directory)
    }
}

/// The databases sheet as one modifier, so the workspace's long modifier chain
/// stays within what the type checker resolves quickly.
struct ProjectDatabasesSheet: ViewModifier {
    @Binding var isPresented: Bool
    let projectID: UUID?

    func body(content: Content) -> some View {
        content.sheet(isPresented: $isPresented) {
            if let projectID {
                ProjectDatabasesView(directory: ProjectDatabaseStore.directory(for: projectID))
            }
        }
    }
}
