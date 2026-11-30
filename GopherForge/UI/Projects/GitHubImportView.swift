import SwiftUI

/// Paste a repository URL, get the code.
struct GitHubImportView: View {
    @State private var model = GitHubImportModel()
    @Environment(WorkspaceModel.self) private var workspace
    @Environment(\.dismiss) private var dismiss
    /// Called with the imported project, so the caller decides what opening
    /// means — this screen only knows how to fetch one.
    let onImport: (GopherForgeProject) -> Void

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Search Go repositories, or paste a URL", text: $model.rawURL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .font(.callout.monospaced())
                        .accessibilityIdentifier(AccessibilityID.githubURLField)

                    if let reference = model.reference {
                        LabeledContent("Repository", value: reference.displayName)
                            .font(.callout)
                        if let ref = reference.reference {
                            LabeledContent("Branch or commit", value: ref)
                                .font(.callout)
                        }
                    }
                } header: {
                    Text("Repository")
                } footer: {
                    if model.isSearching {
                        Text("Searching public Go repositories on GitHub. Tap one to import it.")
                    } else if let message = model.validationMessage {
                        Text(message).foregroundStyle(GopherForgeTheme.warning)
                    } else {
                        Text("A public repository is downloaded as a snapshot — the code, "
                            + "not its history. The requested branch or tag is resolved to a "
                            + "fixed commit before downloading.")
                    }
                }

                if model.isSearching {
                    searchResults
                }

                if case let .failed(message) = model.phase {
                    Section {
                        Label(message, systemImage: "exclamationmark.triangle")
                            .font(.callout)
                            .foregroundStyle(GopherForgeTheme.warning)
                            .accessibilityIdentifier(AccessibilityID.githubImportFailure)
                    }
                }

                Section {
                    Button {
                        Task { await importRepository() }
                    } label: {
                        if model.isDownloading {
                            HStack(spacing: 8) {
                                ProgressView()
                                Text(model.statusText)
                            }
                        } else {
                            Label("Import repository", systemImage: "arrow.down.circle")
                        }
                    }
                    .disabled(!model.canImport)
                    .accessibilityIdentifier(AccessibilityID.githubImportButton)
                } footer: {
                    Text("The repository snapshot is downloaded, then the modules in "
                        + "go.mod that the program imports are added so it can build offline. "
                        + "UTF-8 testdata, vendor and frontend source are retained within limits. "
                        + "Binary assets and other omissions are listed in Project → Import details; "
                        + "export contains only the imported text snapshot.")
                }
            }
            .task(id: SearchKey(text: model.rawURL, order: model.searchOrder)) {
                await model.searchAfterPause()
            }
            .navigationTitle("Import from GitHub")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
            }
        }
    }

    private struct SearchKey: Equatable {
        let text: String
        let order: GitHubRepositorySearch.Order
    }

    @ViewBuilder private var searchResults: some View {
        Section {
            Picker("Sort", selection: $model.searchOrder) {
                ForEach(GitHubRepositorySearch.Order.allCases) { order in
                    Text(order.title).tag(order)
                }
            }
            .accessibilityIdentifier("github.search.order")

            switch model.searchState {
            case .idle, .searching:
                HStack(spacing: 8) {
                    ProgressView()
                    Text("Searching GitHub…").foregroundStyle(.secondary)
                }
            case let .failed(message):
                Label(message, systemImage: "exclamationmark.triangle")
                    .font(.callout)
                    .foregroundStyle(GopherForgeTheme.warning)
            case let .results(repositories) where repositories.isEmpty:
                Text("No Go repositories match that.").foregroundStyle(.secondary)
            case let .results(repositories):
                ForEach(repositories) { repository in
                    Button {
                        model.choose(repository)
                    } label: {
                        GitHubSearchResultRow(repository: repository)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("github.search.result.\(repository.fullName)")
                }
            }
        } header: {
            Text("Results")
        }
    }

    private func importRepository() async {
        guard let reference = model.reference else { return }
        model.note("Downloading \(reference.displayName)…")
        do {
            let project = try await workspace.importGitHub(reference)
            model.finish()
            onImport(project)
            dismiss()
        } catch {
            model.fail((error as? LocalizedError)?.errorDescription ?? error.localizedDescription)
        }
    }
}

/// One search hit: who, what, and the signals someone uses to pick between
/// forks of the same idea.
private struct GitHubSearchResultRow: View {
    let repository: GitHubRepositorySearch.Repository

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline) {
                Text(repository.fullName)
                    .font(.callout.monospaced().weight(.semibold))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                if repository.archived {
                    Text("Archived")
                        .font(.caption2.weight(.semibold))
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(Capsule().fill(Color.secondary.opacity(0.2)))
                        .foregroundStyle(.secondary)
                }
            }
            if let description = repository.description, !description.isEmpty {
                Text(description)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }
            HStack(spacing: 12) {
                Label(Self.compact(repository.stars), systemImage: "star.fill")
                    .foregroundStyle(GopherForgeTheme.warning)
                Label(Self.compact(repository.forks), systemImage: "tuningfork")
                if let license = repository.licenseName {
                    Label(license, systemImage: "doc.text")
                }
                if let pushed = repository.pushedAt {
                    Label(pushed.formatted(.relative(presentation: .named)), systemImage: "clock")
                }
            }
            .font(.caption2)
            .foregroundStyle(.secondary)
            .labelStyle(.titleAndIcon)
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }

    /// 81234 reads as 81.2k, the way GitHub shows it.
    static func compact(_ value: Int) -> String {
        value >= 1_000
            ? (Double(value) / 1_000).formatted(.number.precision(.fractionLength(0...1))) + "k"
            : String(value)
    }
}
