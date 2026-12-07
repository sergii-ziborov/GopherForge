import Foundation

/// Where a card session stands, saved after every action so a force-quit or a
/// trip to the lesson resumes on the same card, side and queue.
struct KnowledgeSessionCheckpoint: Codable, Equatable, Sendable {
    enum Mode: String, Codable, Sendable {
        /// Learned cards on the schedule. Ratings move due dates.
        case review
        /// Learned cards when nothing is due. Ratings are history only.
        case practice
        /// Any card, learned or not. Ratings are history only.
        case explore
    }

    struct UndoEntry: Codable, Equatable, Sendable {
        let eventID: UUID
        let queue: [String]
        let rated: [String]
        let forgotten: [String]
        let flipped: Bool
    }

    let id: UUID
    let mode: Mode
    /// The catalog filter the session was started from, shown on its title.
    let scope: String
    let startedAt: Date
    var queue: [String]
    var rated: [String] = []
    /// Cards rated Again in this session, for its summary.
    var forgotten: [String] = []
    var flipped = false
    var undo: [UndoEntry] = []

    var current: String? { queue.first }
}

/// Card history, opt-ins, bookmarks and game results.
///
/// A file of its own rather than more fields in `learning-progress.json`: the
/// card log grows with every rating, and keeping it apart means a card bug can
/// never make lesson history unreadable. Nothing here is keyed by package, so
/// removing and reinstalling a course keeps every card's history.
actor KnowledgeReviewStore {
    struct State: Codable, Equatable {
        var events: [KnowledgeReviewEvent] = []
        /// Cards added to Review before their lesson, and when.
        var optIns: [String: Date] = [:]
        var bookmarks: [String] = []
        var checkpoint: KnowledgeSessionCheckpoint?
        var boards: [RuleBoardResult]? = []
        var traces: [TraceResult]? = []
    }

    static let shared = KnowledgeReviewStore()
    static let maximumEvents = 20_000
    static let maximumResults = 1_000

    private let storageURL: URL
    private var cached: State?

    init(storageURL: URL? = nil) {
        self.storageURL = storageURL ?? (FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory)
            .appending(path: "GopherForge", directoryHint: .isDirectory)
            .appending(path: "knowledge-review.json")
    }

    func state() throws -> State {
        if let cached { return cached }
        guard FileManager.default.fileExists(atPath: storageURL.path) else {
            cached = State()
            return State()
        }
        let decoded = try JSONDecoder.gopherForge.decode(State.self, from: Data(contentsOf: storageURL))
        cached = decoded
        return decoded
    }

    /// Records a rating and the session position after it in one write, so the
    /// two can never disagree after a crash. A redelivered event is ignored.
    func record(_ event: KnowledgeReviewEvent, checkpoint: KnowledgeSessionCheckpoint?) throws {
        var current = try state()
        guard !current.events.contains(where: { $0.id == event.id }) else { return }
        current.events.append(event)
        if current.events.count > Self.maximumEvents {
            current.events.removeFirst(current.events.count - Self.maximumEvents)
        }
        current.checkpoint = checkpoint
        try persist(current)
    }

    /// Removes one rating: its due-date change disappears with it.
    func undo(eventID: UUID, checkpoint: KnowledgeSessionCheckpoint?) throws {
        var current = try state()
        current.events.removeAll { $0.id == eventID }
        current.checkpoint = checkpoint
        try persist(current)
    }

    func save(checkpoint: KnowledgeSessionCheckpoint?) throws {
        var current = try state()
        guard current.checkpoint != checkpoint else { return }
        current.checkpoint = checkpoint
        try persist(current)
    }

    func setOptIn(_ cardID: String, _ isOn: Bool, at date: Date = Date()) throws {
        var current = try state()
        current.optIns[cardID] = isOn ? date : nil
        try persist(current)
    }

    func setBookmark(_ cardID: String, _ isOn: Bool) throws {
        var current = try state()
        current.bookmarks.removeAll { $0 == cardID }
        if isOn { current.bookmarks.append(cardID) }
        try persist(current)
    }

    func record(_ result: RuleBoardResult) throws {
        var current = try state()
        current.boards = Array(((current.boards ?? []) + [result]).suffix(Self.maximumResults))
        try persist(current)
    }

    func record(_ result: TraceResult) throws {
        var current = try state()
        current.traces = Array(((current.traces ?? []) + [result]).suffix(Self.maximumResults))
        try persist(current)
    }

    func reset() throws {
        try persist(State())
    }

    private func persist(_ state: State) throws {
        try FileManager.default.createDirectory(at: storageURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        try JSONEncoder.gopherForge.encode(state).write(to: storageURL, options: .atomic)
        cached = state
    }
}
