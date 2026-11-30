import XCTest
@testable import GopherForge

final class GitHubRepositorySearchTests: XCTestCase {
    func testPlainWordsAreASearchAndAddressesAreNot() {
        XCTAssertTrue(GitHubRepositorySearch.isSearchQuery("gin"))
        XCTAssertTrue(GitHubRepositorySearch.isSearchQuery("web framework"))
        XCTAssertFalse(GitHubRepositorySearch.isSearchQuery("g"))
        XCTAssertFalse(GitHubRepositorySearch.isSearchQuery("gin-gonic/gin"))
        XCTAssertFalse(GitHubRepositorySearch.isSearchQuery("https://github.com/gin-gonic/gin"))
        XCTAssertFalse(GitHubRepositorySearch.isSearchQuery("github.com"))
    }

    func testTheRequestIsLimitedToGoAndSortedAsChosen() throws {
        let url = try XCTUnwrap(GitHubRepositorySearch.url(for: " gin ", order: .stars))
        let items = try XCTUnwrap(URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems)
        XCTAssertEqual(url.host, "api.github.com")
        XCTAssertEqual(url.path, "/search/repositories")
        XCTAssertEqual(items.first { $0.name == "q" }?.value, "gin language:Go")
        XCTAssertEqual(items.first { $0.name == "sort" }?.value, "stars")

        let best = try XCTUnwrap(GitHubRepositorySearch.url(for: "gin", order: .bestMatch))
        let bestItems = URLComponents(url: best, resolvingAgainstBaseURL: false)?.queryItems ?? []
        XCTAssertNil(bestItems.first { $0.name == "sort" })
        XCTAssertNil(GitHubRepositorySearch.url(for: "   ", order: .stars))
    }

    func testAResultDecodesIntoAnImportableReference() throws {
        let json = """
        {"total_count": 1, "items": [{
          "id": 1, "name": "gin", "full_name": "gin-gonic/gin",
          "owner": {"login": "gin-gonic"}, "description": "HTTP web framework",
          "stargazers_count": 81234, "forks_count": 8000, "open_issues_count": 700,
          "pushed_at": "2026-11-20T10:00:00Z", "archived": false,
          "license": {"spdx_id": "MIT"}, "topics": ["web"]
        }]}
        """
        let found = try GitHubRepositorySearch.decode(Data(json.utf8))
        XCTAssertEqual(found.count, 1)
        XCTAssertEqual(found[0].stars, 81234)
        XCTAssertEqual(found[0].licenseName, "MIT")
        XCTAssertNotNil(found[0].pushedAt)
        XCTAssertEqual(found[0].reference.displayName, "gin-gonic/gin")
    }

    func testRateLimitIsReportedNotShownAsNoResults() async {
        struct Limited: GoHTTPTransport {
            func get(_ url: URL, limit: Int) async throws -> (Data, Int) { (Data(), 403) }
        }
        do {
            _ = try await GitHubRepositorySearch(transport: Limited()).search("gin", order: .stars)
            XCTFail("a 403 must not read as an empty result")
        } catch {
            XCTAssertEqual(error as? GitHubRepositorySearch.SearchError, .rateLimited)
        }
    }
}
