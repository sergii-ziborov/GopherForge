import XCTest
@testable import GopherForge

/// The labs bundled with the app: tracks, the hints added to course-pack labs,
/// the order Next lab follows, and the record of finished labs.
@MainActor
final class TerminalLabCatalogTests: XCTestCase {
    func testTheBundledCatalogHasTracksHintsAndSolutions() {
        let catalog = TerminalLabCatalog.bundled
        XCTAssertGreaterThanOrEqual(catalog.labs.count, 20)
        let tracks = Set(catalog.tracks.map(\.id))
        for id in ["linux", "git", "docker", "services", "helm", "kubernetes", "delivery"] { XCTAssertTrue(tracks.contains(id), id) }
        for lab in catalog.labs {
            XCTAssertNotNil(lab.track.flatMap { tracks.contains($0) ? $0 : nil }, lab.id)
            XCTAssertFalse(lab.checks.isEmpty, lab.id)
            XCTAssertFalse(lab.hints?.isEmpty ?? true, lab.id)
            XCTAssertFalse(lab.solution?.isEmpty ?? true, lab.id)
        }
    }

    func testCoursePackLabsGetTheirTrackAndHints() {
        let catalog = TerminalLabCatalog.bundled
        let packLab = DevOpsLab(id: "k8s-rollback", title: "Roll back", objective: "o", instructions: "i", initialFiles: [:], starter: "",
                                checks: [.init(path: nil, description: "d", equals: "1", sameAs: nil, sha256Of: nil, command: "echo 1")])
        let enriched = catalog.enriched(packLab)
        XCTAssertEqual(enriched.track, "kubernetes")
        XCTAssertFalse(enriched.hints?.isEmpty ?? true)
        let sections = catalog.sections(packLabs: [packLab])
        XCTAssertEqual(sections.first?.track.id, "linux")
        XCTAssertTrue(sections.contains { $0.track.id == "kubernetes" && $0.labs.map(\.id) == ["k8s-rollback"] })
        // Kubernetes labs are left out until the course is installed.
        XCTAssertFalse(catalog.sections(packLabs: []).contains { $0.track.id == "kubernetes" })
    }

    func testNextLabSkipsFinishedOnes() {
        let catalog = TerminalLabCatalog.bundled
        let ids = catalog.sections(packLabs: []).flatMap(\.labs).map(\.id)
        XCTAssertEqual(catalog.next(after: ids[0], packLabs: [], done: [])?.id, ids[1])
        XCTAssertEqual(catalog.next(after: ids[0], packLabs: [], done: [ids[1]])?.id, ids[2])
        XCTAssertNil(catalog.next(after: ids[0], packLabs: [], done: Set(ids)))
    }

    func testFinishedLabsAreRemembered() {
        let defaults = UserDefaults(suiteName: "TerminalLabCatalogTests")!
        defaults.removePersistentDomain(forName: "TerminalLabCatalogTests")
        let progress = DevOpsLabProgress(defaults: defaults)
        XCTAssertFalse(progress.isDone("git-revert"))
        progress.markDone("git-revert")
        XCTAssertTrue(DevOpsLabProgress(defaults: defaults).isDone("git-revert"))
    }
}
