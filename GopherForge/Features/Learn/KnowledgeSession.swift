import Foundation

/// One run through a queue of cards.
///
/// Every action writes the checkpoint, so leaving for a lesson, rotating the
/// device or force-quitting comes back to the same card, side and queue. A
/// rating counts from either side: a learner who knows the answer can swipe
/// the question away without flipping first.
@MainActor
@Observable
final class KnowledgeSession {
    private(set) var checkpoint: KnowledgeSessionCheckpoint
    private(set) var lastSaveFailed = false
    /// Saves run one after another, in the order the actions happened, so a
    /// flip saved in the background can never overwrite a later rating.
    private var pendingSave: Task<Void, Never>?
    let cards: [String: KnowledgeCard]
    private let progress: KnowledgeProgress

    init(checkpoint: KnowledgeSessionCheckpoint, cards: [KnowledgeCard], progress: KnowledgeProgress) {
        self.checkpoint = checkpoint
        self.cards = Dictionary(uniqueKeysWithValues: cards.map { ($0.id, $0) })
        self.progress = progress
        // A card removed by a package update is skipped rather than shown blank.
        self.checkpoint.queue.removeAll { self.cards[$0] == nil }
    }

    static func start(
        mode: KnowledgeSessionCheckpoint.Mode, scope: String, queue: [String],
        cards: [KnowledgeCard], progress: KnowledgeProgress
    ) -> KnowledgeSession {
        let checkpoint = KnowledgeSessionCheckpoint(
            id: UUID(), mode: mode, scope: scope, startedAt: progress.clock(), queue: queue
        )
        return KnowledgeSession(checkpoint: checkpoint, cards: cards, progress: progress)
    }

    var current: KnowledgeCard? { checkpoint.current.flatMap { cards[$0] } }
    var isFlipped: Bool { checkpoint.flipped }
    var isFinished: Bool { checkpoint.queue.isEmpty }
    var canUndo: Bool { !checkpoint.undo.isEmpty }
    var position: Int { checkpoint.rated.count + 1 }
    var total: Int { checkpoint.rated.count + checkpoint.queue.count }
    var ratedCount: Int { checkpoint.rated.count }
    var mode: KnowledgeSessionCheckpoint.Mode { checkpoint.mode }

    /// Cards rated Again at least once in this session.
    var forgotten: [String] { checkpoint.forgotten }

    func flip() {
        guard current != nil else { return }
        checkpoint.flipped.toggle()
        persist()
    }

    /// Again or Good, from either side. Returns false only if the save failed.
    @discardableResult
    func rate(_ rating: KnowledgeReviewEvent.Rating) async -> Bool {
        guard let card = current else { return false }
        await pendingSave?.value
        let eventID = UUID()
        let before = KnowledgeSessionCheckpoint.UndoEntry(
            eventID: eventID, queue: checkpoint.queue, rated: checkpoint.rated,
            forgotten: checkpoint.forgotten, flipped: checkpoint.flipped
        )
        var next = checkpoint
        next.queue.removeFirst()
        if rating == .again {
            next.queue.insert(card.id, at: min(KnowledgeQueue.againGap, next.queue.count))
            if !next.forgotten.contains(card.id) { next.forgotten.append(card.id) }
        } else {
            next.rated.append(card.id)
        }
        next.flipped = false
        next.undo = Array((next.undo + [before]).suffix(20))
        let saved = await progress.rate(
            card.id, revision: card.revision, rating: rating,
            scheduled: checkpoint.mode == .review, checkpoint: next.queue.isEmpty ? nil : next, eventID: eventID
        )
        lastSaveFailed = !saved
        guard saved else { return false }
        checkpoint = next
        return true
    }

    /// Takes back the last rating: the event, its due-date change and the
    /// queue position all return to how they were.
    func undo() async {
        guard let entry = checkpoint.undo.last else { return }
        await pendingSave?.value
        var previous = checkpoint
        previous.undo.removeLast()
        previous.queue = entry.queue
        previous.rated = entry.rated
        previous.forgotten = entry.forgotten
        previous.flipped = entry.flipped
        await progress.undo(eventID: entry.eventID, checkpoint: previous)
        checkpoint = previous
    }

    /// Leaves without finishing: the checkpoint stays for Resume.
    func persist() {
        let snapshot = isFinished ? nil : checkpoint
        let previous = pendingSave
        let progress = progress
        pendingSave = Task {
            await previous?.value
            await progress.save(checkpoint: snapshot)
        }
    }

    func discard() async {
        await pendingSave?.value
        await progress.save(checkpoint: nil)
    }
}
