import Foundation
import Observation

/// A group of labs about one tool, shown as one section of the DevOps screen.
struct TerminalLabTrack: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let title: String
    let symbol: String
    let summary: String
}

/// The labs that ship inside the app (Linux, Git, Docker, services, Helm),
/// plus the track, level, hints and solution of the labs that come with the
/// DevOps and Kubernetes course packs, whose files predate those fields.
/// Written by scripts/terminal_labs.py; every lab is checked by
/// packages/devops-shell/labs_terminal_test.go.
struct TerminalLabCatalog: Decodable, Sendable {
    struct Extra: Decodable, Sendable {
        let track: String
        let level: String?
        let minutes: Int?
        let hints: [String]?
        let solution: String?
    }

    let tracks: [TerminalLabTrack]
    let labs: [DevOpsLab]
    let extras: [String: Extra]

    static let bundled: TerminalLabCatalog = {
        guard let url = Bundle.main.url(forResource: "TerminalLabs", withExtension: "json"),
              let data = try? Data(contentsOf: url),
              let catalog = try? JSONDecoder().decode(TerminalLabCatalog.self, from: data) else {
            return TerminalLabCatalog(tracks: [], labs: [], extras: [:])
        }
        return catalog
    }()

    /// The lab with whatever its own file leaves out filled in.
    func enriched(_ lab: DevOpsLab) -> DevOpsLab {
        guard let extra = extras[lab.id] else { return lab }
        var lab = lab
        lab.track = lab.track ?? extra.track
        lab.level = lab.level ?? extra.level
        lab.minutes = lab.minutes ?? extra.minutes
        lab.hints = lab.hints ?? extra.hints
        lab.solution = lab.solution ?? extra.solution
        return lab
    }

    /// Every lab with checks, the bundled ones and those of installed course
    /// packs, grouped by track in the catalog's order. A track whose labs
    /// are all still in a course download is left out.
    func sections(packLabs: [DevOpsLab]) -> [(track: TerminalLabTrack, labs: [DevOpsLab])] {
        let all = (labs + packLabs.map(enriched)).filter { !$0.checks.isEmpty }
        var seen = Set<String>()
        let unique = all.filter { seen.insert($0.id).inserted }
        return tracks.compactMap { track in
            let members = unique.filter { ($0.track ?? "delivery") == track.id }
            return members.isEmpty ? nil : (track, members)
        }
    }

    /// The lab after this one in its track, or the first unfinished lab of the
    /// next track.
    func next(after id: String, packLabs: [DevOpsLab], done: Set<String>) -> DevOpsLab? {
        let ordered = sections(packLabs: packLabs).flatMap(\.labs)
        guard let index = ordered.firstIndex(where: { $0.id == id }) else { return nil }
        let rest = ordered[(index + 1)...] + ordered[..<index]
        return rest.first { !done.contains($0.id) }
    }
}

/// Which labs the learner has finished: every check passed at least once.
@MainActor @Observable
final class DevOpsLabProgress {
    static let shared = DevOpsLabProgress()
    private static let key = "devops.labs.completed.v1"
    private let defaults: UserDefaults
    private(set) var completed: Set<String>

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        completed = Set(defaults.stringArray(forKey: Self.key) ?? [])
    }

    func isDone(_ id: String) -> Bool { completed.contains(id) }

    func markDone(_ id: String) {
        guard completed.insert(id).inserted else { return }
        defaults.set(completed.sorted(), forKey: Self.key)
    }
}
