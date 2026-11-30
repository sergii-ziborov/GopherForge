import Foundation

/// Turning a pasted GitHub URL into an open project.
///
/// Parsing is separate from downloading so the field can say "that is not a
/// repository URL" while it is being typed, without asking the network
/// anything.
@MainActor
@Observable
final class GitHubImportModel {
    enum Phase: Equatable {
        case idle
        case downloading(String)
        case failed(String)
    }

    var rawURL = ""
    private(set) var phase: Phase = .idle

    // MARK: Search

    enum SearchState: Equatable {
        case idle
        case searching
        case results([GitHubRepositorySearch.Repository])
        case failed(String)
    }

    private(set) var searchState: SearchState = .idle
    var searchOrder: GitHubRepositorySearch.Order = .stars

    private let importer: GitHubRepositoryImporter
    private let searcher: GitHubRepositorySearch

    init(
        importer: GitHubRepositoryImporter = GitHubRepositoryImporter(),
        searcher: GitHubRepositorySearch = GitHubRepositorySearch()
    ) {
        self.importer = importer
        self.searcher = searcher
    }

    /// Plain words in the field: a search, not a URL to validate.
    var isSearching: Bool { GitHubRepositorySearch.isSearchQuery(rawURL) }

    /// Runs the search for what is in the field after typing pauses. Called
    /// from a `task(id:)`, so a newer keystroke cancels the wait and the
    /// request of the one before it.
    func searchAfterPause() async {
        guard isSearching else {
            searchState = .idle
            return
        }
        let query = rawURL
        do {
            try await Task.sleep(for: .milliseconds(600))
        } catch { return }
        searchState = .searching
        do {
            let found = try await searcher.search(query, order: searchOrder)
            guard !Task.isCancelled else { return }
            searchState = .results(found)
        } catch is CancellationError {
            return
        } catch {
            guard !Task.isCancelled else { return }
            searchState = .failed((error as? LocalizedError)?.errorDescription ?? error.localizedDescription)
        }
    }

    /// Puts a found repository in the field, which turns it into an address
    /// the import button accepts.
    func choose(_ repository: GitHubRepositorySearch.Repository) {
        rawURL = "https://github.com/\(repository.fullName)"
        searchState = .idle
    }

    /// What the URL currently in the field points at, or nil while it is not
    /// yet a repository URL.
    var reference: GitHubRepositoryReference? {
        try? GitHubRepositoryReference.parse(rawURL)
    }

    var isDownloading: Bool {
        if case .downloading = phase { return true }
        return false
    }

    var statusText: String {
        if case let .downloading(status) = phase { return status }
        return "Downloading…"
    }

    func note(_ status: String) { phase = .downloading(status) }

    func fail(_ message: String) { phase = .failed(message) }

    func finish() { phase = .idle }

    var canImport: Bool { reference != nil && !isDownloading }

    /// The problem with what has been typed so far, once enough has been typed
    /// to have a problem. An empty field is not an error, it is an empty field.
    var validationMessage: String? {
        let trimmed = rawURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, reference == nil, !isSearching else { return nil }
        do {
            _ = try GitHubRepositoryReference.parse(trimmed)
            return nil
        } catch {
            return (error as? LocalizedError)?.errorDescription ?? "That URL cannot be imported."
        }
    }

    func importRepository() async -> GopherForgeProject? {
        guard let reference else { return nil }
        phase = .downloading("Downloading \(reference.displayName)…")
        do {
            let project = try await importer.importRepository(reference)
            phase = .idle
            return project
        } catch {
            phase = .failed(
                (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
            )
            return nil
        }
    }

    func reset() {
        rawURL = ""
        phase = .idle
    }
}
