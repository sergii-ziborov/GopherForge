import SwiftUI

/// Knowledge Cards: today's review, the catalog's filters, and Explore.
///
/// Review shows only what the learner has learned. Explore shows all cards,
/// learned or not, and never changes a schedule or completes a lesson.
struct KnowledgeCardsHomeView: View {
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var downloads = CourseDownloadsModel.shared
    @State private var filter: KnowledgeCatalog.Filter = .learned
    @State private var openedSession: KnowledgeSessionRoute?
    @State private var confirmsDiscard = false

    private var cards: [KnowledgeCard] { KnowledgeCatalog.cards }
    private var context: KnowledgeCatalog.Context {
        knowledge.context(completed: progress.completed, pendingConcepts: progress.pendingMistakeConcepts)
    }
    private var shown: [KnowledgeCard] { KnowledgeCatalog.cards(cards, matching: filter, in: context) }

    var body: some View {
        let _ = downloads.revision
        Group {
            if cards.isEmpty {
                KnowledgeMissingCourseView()
            } else {
                list
            }
        }
        .navigationTitle("Knowledge Cards")
        .navigationBarTitleDisplayMode(.inline)
        .navigationDestination(item: $openedSession) { route in
            KnowledgeSessionView(session: route.session)
        }
        .task {
            await progress.refresh()
            await knowledge.refresh()
        }
    }

    private var list: some View {
        List {
            Section { today }
            if let checkpoint = knowledge.stored.checkpoint, !checkpoint.queue.isEmpty {
                Section { resume(checkpoint) }
            }
            Section {
                filterPicker
                if shown.isEmpty {
                    Text(emptyText).font(.callout).foregroundStyle(.secondary)
                        .accessibilityIdentifier("knowledge.filter.empty")
                } else {
                    Button {
                        start(mode: filter == .learned || filter == .due ? .practice : .explore, scope: filter.title,
                              queue: KnowledgeQueue.practice(cards: shown, states: knowledge.states, size: shown.count))
                    } label: {
                        Label("Go through these \(shown.count)", systemImage: "play.fill")
                    }
                    .accessibilityIdentifier("knowledge.filter.start")
                    ForEach(shown) { card in row(card) }
                }
            } header: {
                Text("Catalog · \(filter.title)")
            }
            Section("Topics") {
                ForEach(KnowledgeCatalog.go?.decks ?? []) { deck in
                    Button { filter = .deck(deck.id) } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 3) {
                                Text("\(deck.number). \(deck.title)").font(.callout.weight(.semibold))
                                Text(deck.summary).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                            }
                            Spacer()
                            let learned = cards.filter { $0.deckId == deck.id }.count { context.eligible.contains($0.id) }
                            Text("\(learned)/\(cards.count { $0.deckId == deck.id })")
                                .font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                        }
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("knowledge.deck.\(deck.number)")
                }
            }
            Section("Session") {
                Picker("Cards per session", selection: $knowledge.settings.sessionSize) {
                    ForEach(KnowledgeQueue.Settings.sessionSizes, id: \.self) { Text("\($0)").tag($0) }
                }
                Picker("New cards per day", selection: $knowledge.settings.newPerDay) {
                    ForEach(KnowledgeQueue.Settings.newPerDayOptions, id: \.self) { Text("\($0)").tag($0) }
                }
                Text("Again brings a card back after a few others. Good schedules it 1, 3, 7, 14, 30, then 60 days out. Good is your own judgement, not a test result.")
                    .font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    private var today: some View {
        let due = knowledge.dueCount(completed: progress.completed)
        let fresh = knowledge.newAvailableToday(completed: progress.completed)
        let learned = context.eligible.count
        return VStack(alignment: .leading, spacing: 10) {
            Text("Review today").font(.headline)
            if learned == 0 {
                Text("Finish a lesson to unlock its cards. Until then, explore any card — exploring never marks a lesson done.")
                    .font(.callout).foregroundStyle(.secondary)
                Button("Explore all \(cards.count) cards", systemImage: "square.stack.3d.up") {
                    start(mode: .explore, scope: "All Go cards", queue: KnowledgeQueue.practice(cards: cards, states: knowledge.states, size: knowledge.settings.sessionSize))
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("knowledge.explore")
            } else if due + fresh > 0 {
                Text("\(due) due · \(fresh) new").font(.callout).foregroundStyle(.secondary)
                    .accessibilityIdentifier("knowledge.today.counts")
                Button("Start review", systemImage: "play.fill") {
                    start(mode: .review, scope: "Review", queue: knowledge.reviewQueue(completed: progress.completed, pendingConcepts: progress.pendingMistakeConcepts))
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("knowledge.startReview")
            } else {
                Text("Nothing due. Practise what you have learned; it will not change due dates.")
                    .font(.callout).foregroundStyle(.secondary)
                Button("Practice learned", systemImage: "arrow.triangle.2.circlepath") {
                    let learnedCards = cards.filter { context.eligible.contains($0.id) }
                    start(mode: .practice, scope: "Learned", queue: KnowledgeQueue.practice(cards: learnedCards, states: knowledge.states, size: knowledge.settings.sessionSize))
                }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("knowledge.practice")
            }
        }
        .padding(.vertical, 4)
    }

    private func resume(_ checkpoint: KnowledgeSessionCheckpoint) -> some View {
        HStack {
            Button {
                openedSession = KnowledgeSessionRoute(session: KnowledgeSession(checkpoint: checkpoint, cards: cards, progress: knowledge))
            } label: {
                Label("Resume \(checkpoint.scope) · \(checkpoint.queue.count) left", systemImage: "play.circle")
            }
            .accessibilityIdentifier("knowledge.resume")
            Spacer()
            Button("Discard", role: .destructive) { confirmsDiscard = true }
                .buttonStyle(.borderless)
                .confirmationDialog("Discard the unfinished session? Ratings already given stay.", isPresented: $confirmsDiscard) {
                    Button("Discard session", role: .destructive) { Task { await knowledge.save(checkpoint: nil) } }
                }
        }
    }

    private var filterPicker: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach([KnowledgeCatalog.Filter.learned, .due, .new, .mistakes, .bookmarked, .all, .course("go")], id: \.self) { option in
                    Button(option.title) { filter = option }
                        .buttonStyle(.bordered)
                        .tint(filter == option ? GopherForgeTheme.accent : .secondary)
                        .accessibilityAddTraits(filter == option ? .isSelected : [])
                        .accessibilityIdentifier("knowledge.filter.\(option.title)")
                }
            }
        }
    }

    private var emptyText: String {
        switch filter {
        case .learned: "No learned cards yet. Finish a lesson, or open All Go cards to explore."
        case .due: "Nothing is due."
        case .new: "No new learned cards."
        case .mistakes: "No mistakes to revisit."
        case .bookmarked: "Bookmark a card from its menu to find it here."
        default: "No cards."
        }
    }

    private func row(_ card: KnowledgeCard) -> some View {
        Button {
            start(mode: context.eligible.contains(card.id) ? .practice : .explore, scope: card.title, queue: [card.id])
        } label: {
            HStack(alignment: .top, spacing: 10) {
                Text(String(format: "%03d", card.number))
                    .font(.caption.monospacedDigit()).foregroundStyle(.secondary).frame(width: 30, alignment: .leading)
                VStack(alignment: .leading, spacing: 3) {
                    Text(card.title).font(.callout.weight(.medium))
                    Text(status(card)).font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                Image(systemName: card.kind.symbol).foregroundStyle(.secondary)
            }
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("knowledge.card.\(card.number)")
    }

    private func status(_ card: KnowledgeCard) -> String {
        let state = knowledge.states[card.id]
        if !context.eligible.contains(card.id) {
            return "\(card.kind.label) · not learned yet · \(GoCourseCatalog.lesson(id: card.primaryLessonId)?.title ?? "")"
        }
        guard let due = state?.dueAt else { return "\(card.kind.label) · new" }
        if due <= context.now { return "\(card.kind.label) · due" }
        return "\(card.kind.label) · next \(due.formatted(date: .abbreviated, time: .omitted))"
    }

    private func start(mode: KnowledgeSessionCheckpoint.Mode, scope: String, queue: [String]) {
        guard !queue.isEmpty else { return }
        let session = KnowledgeSession.start(mode: mode, scope: scope, queue: queue, cards: cards, progress: knowledge)
        session.persist()
        openedSession = KnowledgeSessionRoute(session: session)
    }
}

/// Hashable wrapper so a session can be a navigation destination.
struct KnowledgeSessionRoute: Hashable, Identifiable {
    let id = UUID()
    let session: KnowledgeSession
    static func == (lhs: Self, rhs: Self) -> Bool { lhs.id == rhs.id }
    func hash(into hasher: inout Hasher) { hasher.combine(id) }
}

/// Shown when the Go course, which carries the cards, is not installed or is
/// an older revision without them.
struct KnowledgeMissingCourseView: View {
    @State private var downloads = CourseDownloadsModel.shared

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Label("Cards come with the Go course", systemImage: "square.stack.3d.up")
                    .font(.title3.bold())
                Text(downloads.library.isInstalled("go")
                     ? "Update the Go course in Course downloads to get the 100 Go cards, Connect the Rules and Trace the Code. Your progress stays."
                     : "Download the Go course once to study its cards, boards and traces offline.")
                    .foregroundStyle(.secondary)
                if let go = downloads.library.catalog.first(where: { $0.id == "go" }) {
                    CourseDownloadCard(course: go)
                }
            }
            .padding(18)
            .frame(maxWidth: 760)
            .frame(maxWidth: .infinity)
        }
        .accessibilityIdentifier("knowledge.missingCourse")
    }
}
