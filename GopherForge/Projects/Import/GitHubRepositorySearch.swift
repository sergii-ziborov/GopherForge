import Foundation

/// Finding a Go repository by name instead of pasting its URL.
///
/// GitHub's repository search, restricted to Go, sorted by what the person
/// picks. Unauthenticated, so it is limited to a handful of searches a minute;
/// the screen waits for typing to pause before it asks, and says plainly when
/// the limit is hit rather than showing an empty list.
struct GitHubRepositorySearch: Sendable {
    enum Order: String, CaseIterable, Identifiable, Sendable {
        case stars
        case updated
        case bestMatch

        var id: String { rawValue }

        var title: String {
            switch self {
            case .stars: "Most stars"
            case .updated: "Recently updated"
            case .bestMatch: "Best match"
            }
        }

        /// GitHub's `sort` value; best match is the absence of one.
        var sortParameter: String? {
            switch self {
            case .stars: "stars"
            case .updated: "updated"
            case .bestMatch: nil
            }
        }
    }

    struct Repository: Identifiable, Equatable, Sendable, Decodable {
        struct Owner: Equatable, Sendable, Decodable { let login: String }
        struct License: Equatable, Sendable, Decodable { let spdxID: String?

            enum CodingKeys: String, CodingKey { case spdxID = "spdx_id" }
        }

        let id: Int
        let name: String
        let fullName: String
        let owner: Owner
        let description: String?
        let stars: Int
        let forks: Int
        let openIssues: Int
        let pushedAt: Date?
        let archived: Bool
        let license: License?
        let topics: [String]?

        enum CodingKeys: String, CodingKey {
            case id, name, owner, description, archived, license, topics
            case fullName = "full_name"
            case stars = "stargazers_count"
            case forks = "forks_count"
            case openIssues = "open_issues_count"
            case pushedAt = "pushed_at"
        }

        var reference: GitHubRepositoryReference {
            GitHubRepositoryReference(owner: owner.login, repository: name, reference: nil)
        }

        /// The SPDX identifier, when GitHub recognised one. "NOASSERTION"
        /// means it found a licence file it could not classify.
        var licenseName: String? {
            guard let id = license?.spdxID, id != "NOASSERTION" else { return nil }
            return id
        }
    }

    enum SearchError: LocalizedError, Equatable {
        case rateLimited
        case unreachable

        var errorDescription: String? {
            switch self {
            case .rateLimited:
                "GitHub allows only a few searches a minute without signing in. Try again shortly, or paste the repository URL."
            case .unreachable:
                "GitHub search could not be reached."
            }
        }
    }

    private let transport: any GoHTTPTransport

    init(transport: any GoHTTPTransport = GitHubAPITransport()) {
        self.transport = transport
    }

    /// The request for a query, kept separate so it can be checked without
    /// the network.
    static func url(for query: String, order: Order, perPage: Int = 25) -> URL? {
        let terms = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !terms.isEmpty else { return nil }
        var components = URLComponents()
        components.scheme = "https"
        components.host = "api.github.com"
        components.path = "/search/repositories"
        var items = [
            URLQueryItem(name: "q", value: "\(terms) language:Go"),
            URLQueryItem(name: "per_page", value: String(perPage)),
        ]
        if let sort = order.sortParameter {
            items.append(URLQueryItem(name: "sort", value: sort))
            items.append(URLQueryItem(name: "order", value: "desc"))
        }
        components.queryItems = items
        return components.url
    }

    func search(_ query: String, order: Order) async throws -> [Repository] {
        guard let url = Self.url(for: query, order: order) else { return [] }
        let (data, status) = try await transport.get(url, limit: 2 * 1_024 * 1_024)
        switch status {
        case 200: return try Self.decode(data)
        case 403, 429: throw SearchError.rateLimited
        default: throw SearchError.unreachable
        }
    }

    static func decode(_ data: Data) throws -> [Repository] {
        struct Page: Decodable { let items: [Repository] }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode(Page.self, from: data).items
    }

    /// Whether what has been typed is a search rather than an address. A URL,
    /// a host or an `owner/repo` path is an address; plain words are a search.
    static func isSearchQuery(_ text: String) -> Bool {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.count >= 2 else { return false }
        return !trimmed.contains("/") && !trimmed.contains(":") && !trimmed.lowercased().contains("github.com")
    }
}

/// GitHub's API wants a JSON accept header and a user agent, which the
/// module-proxy transport does not send.
struct GitHubAPITransport: GoHTTPTransport {
    private let session: URLSession

    init(session: URLSession = .shared) { self.session = session }

    func get(_ url: URL, limit: Int) async throws -> (Data, Int) {
        var request = URLRequest(url: url)
        request.timeoutInterval = 20
        request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        request.setValue("2026-03-10", forHTTPHeaderField: "X-GitHub-Api-Version")
        request.setValue("GopherForge", forHTTPHeaderField: "User-Agent")
        let (data, response) = try await BoundedDownload.load(request, limit: limit, session: session)
        return (data, (response as? HTTPURLResponse)?.statusCode ?? 0)
    }
}
