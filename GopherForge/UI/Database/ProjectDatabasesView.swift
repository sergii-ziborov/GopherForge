import Combine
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
                    if let entry = pendingDeletion { ProjectDatabaseStore.delete(entry) }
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

/// Files > Databases: the project's SQLite files listed beside its source, so
/// a database is found where the files are rather than behind the project
/// menu. Tapping one opens the same browser and SQL console.
struct NavigatorDatabasesSection: View {
    let entries: [ProjectDatabaseStore.Entry]
    let canCreate: Bool
    let onNew: () -> Void
    @Binding var opened: ProjectDatabaseStore.Entry?
    @Binding var deleting: ProjectDatabaseStore.Entry?

    var body: some View {
        Section {
            Button(action: onNew) {
                Label("New database", systemImage: "plus")
            }
            .disabled(!canCreate)
            .accessibilityIdentifier(AccessibilityID.newDatabaseRow)

            ForEach(entries) { entry in
                Button { opened = entry } label: { row(entry) }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier(AccessibilityID.database(entry.name))
                    .contextMenu {
                        Button { opened = entry } label: { Label("Open", systemImage: "tablecells") }
                        ShareLink(item: entry.url) { Label("Export", systemImage: "square.and.arrow.up") }
                        Button(role: .destructive) { deleting = entry } label: {
                            Label("Delete database", systemImage: "trash")
                        }
                    }
                    .swipeActions(edge: .trailing) {
                        Button(role: .destructive) { deleting = entry } label: { Label("Delete", systemImage: "trash") }
                    }
            }
        } header: {
            Text("Databases")
        } footer: {
            if entries.isEmpty {
                Text("SQLite files for this project. Go code opens them as /\u{2060}sandbox/\u{2060}name.db "
                    + "with the gopherforge.app/sqlite driver, and a database a program creates there appears here after Run.")
            }
        }
    }

    private func row(_ entry: ProjectDatabaseStore.Entry) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "cylinder.split.1x2")
                .font(.callout)
                .foregroundStyle(GopherForgeTheme.accent)
                .frame(width: 20, alignment: .center)
            VStack(alignment: .leading, spacing: 1) {
                Text(entry.name)
                    .font(.callout)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .foregroundStyle(.primary)
                Text("/sandbox/\(entry.name) · " + ByteCountFormatter.string(fromByteCount: entry.byteCount, countStyle: .file))
                    .font(.caption2)
                    .lineLimit(1)
                    .foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
        }
        .contentShape(Rectangle())
    }
}

/// The browser sheet, the delete confirmation and the list refresh for
/// Files > Databases, as one modifier so the navigator's chain stays short.
struct NavigatorDatabasePresentation: ViewModifier {
    @Binding var opened: ProjectDatabaseStore.Entry?
    @Binding var deleting: ProjectDatabaseStore.Entry?
    let projectID: UUID?
    let reload: () -> Void

    func body(content: Content) -> some View {
        content
            .sheet(item: $opened, onDismiss: reload) { entry in
                NavigationStack {
                    DatabaseBrowserView(url: entry.url)
                        .toolbar {
                            ToolbarItem(placement: .cancellationAction) {
                                Button("Done") { opened = nil }
                            }
                        }
                }
            }
            .confirmationDialog(
                "Delete \(deleting?.name ?? "")?",
                isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }),
                titleVisibility: .visible
            ) {
                Button("Delete database", role: .destructive) {
                    if let entry = deleting { ProjectDatabaseStore.delete(entry) }
                    deleting = nil
                }
            } message: {
                Text("Its tables and rows are removed from this project. The project's source is not touched.")
            }
            .onAppear(perform: reload)
            .onChange(of: projectID) { reload() }
            .onReceive(
                NotificationCenter.default.publisher(for: ProjectDatabaseStore.didChange).receive(on: RunLoop.main)
            ) { _ in reload() }
    }
}
