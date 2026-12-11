import SwiftUI

/// Knowledge Cards: today's review, the catalog's filters, and Explore.
///
/// Review shows only what the learner has learned. Explore shows all cards,
/// learned or not, and never changes a schedule or completes a lesson.
struct KnowledgeCardsHomeView: View {
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var downloads = CourseDownloadsModel.shared
    @State private var filter: KnowledgeCatalog.Filter

    init(filter: KnowledgeCatalog.Filter = .learned) {
        _filter = State(initialValue: filter)
    }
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
                        HStack(spacing: 12) {
                            Image(systemName: "play.fill")
                                .font(.footnote.weight(.bold))
                                .foregroundStyle(.white)
                                .frame(width: 32, height: 32)
                                .background(GopherForgeTheme.accentSolid, in: Circle())
                            VStack(alignment: .leading, spacing: 1) {
                                Text("Go through these \(shown.count)").font(.callout.weight(.semibold))
                                Text(filter == .learned || filter == .due ? "Practice · due dates unchanged" : "Explore · nothing is recorded")
                                    .font(.caption).foregroundStyle(.secondary)
                            }
                            Spacer(minLength: 0)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("knowledge.filter.start")
                    ForEach(shown) { card in row(card) }
                }
            } header: {
                Text("Catalog")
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
        return VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline) {
                Text("Review today").font(.title3.bold())
                Spacer()
                Text("\(learned) of \(cards.count) learned")
                    .font(.caption.weight(.medium).monospacedDigit()).foregroundStyle(.secondary)
            }
            if learned == 0 {
                Text("Finish a lesson to unlock its cards. Until then, explore any card — exploring never marks a lesson done.")
                    .font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                heroButton("Explore all \(cards.count) cards", symbol: "square.stack.3d.up", id: "knowledge.explore") {
                    start(mode: .explore, scope: "All Go cards", queue: KnowledgeQueue.practice(cards: cards, states: knowledge.states, size: knowledge.settings.sessionSize))
                }
            } else {
                HStack(spacing: 10) {
                    stat(due, "Due", tint: due > 0 ? GopherForgeTheme.warning : .secondary)
                    stat(fresh, "New", tint: fresh > 0 ? GopherForgeTheme.accent : .secondary)
                    stat(learned, "Learned", tint: .green)
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("knowledge.today.counts")
                let queue = knowledge.reviewQueue(completed: progress.completed, pendingConcepts: progress.pendingMistakeConcepts)
                if due + fresh > 0, !queue.isEmpty {
                    heroButton("Start review · \(queue.count) card\(queue.count == 1 ? "" : "s")", symbol: "play.fill", id: "knowledge.startReview") {
                        start(mode: .review, scope: "Review", queue: queue)
                    }
                } else {
                    Text("Nothing due. Practise what you have learned; it will not change due dates.")
                        .font(.callout).foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                    heroButton("Practice learned", symbol: "arrow.triangle.2.circlepath", id: "knowledge.practice") {
                        let learnedCards = cards.filter { context.eligible.contains($0.id) }
                        start(mode: .practice, scope: "Learned", queue: KnowledgeQueue.practice(cards: learnedCards, states: knowledge.states, size: knowledge.settings.sessionSize))
                    }
                }
            }
        }
        .padding(.vertical, 6)
    }

    private func stat(_ value: Int, _ title: String, tint: Color) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text("\(value)").font(.title2.bold().monospacedDigit()).foregroundStyle(tint)
            Text(title).font(.caption.weight(.medium)).foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12).padding(.vertical, 10)
        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    /// A full-width filled button. The system bordered-prominent style inside
    /// a List paints the label's icon in the accent, on an accent background,
    /// so the icon vanished and the title sat off-centre.
    private func heroButton(_ title: String, symbol: String, id: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(title, systemImage: symbol)
                .font(.headline)
                .lineLimit(1).minimumScaleFactor(0.85)
                .frame(maxWidth: .infinity, minHeight: 50)
        }
        .buttonStyle(RateButtonStyle(tint: GopherForgeTheme.accentSolid, filled: true))
        .accessibilityIdentifier(id)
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

    private static let filters: [KnowledgeCatalog.Filter] = [.learned, .due, .new, .mistakes, .bookmarked, .interview, .all]

    /// Chips with counts, so an empty filter is visible before it is tapped.
    /// A topic picked below shows as one more, selected chip.
    private var filterPicker: some View {
        let options = Self.filters.contains(filter) ? Self.filters : Self.filters + [filter]
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(options, id: \.self) { option in
                    let selected = filter == option
                    let count = KnowledgeCatalog.cards(cards, matching: option, in: context).count
                    Button { withAnimation(.easeOut(duration: 0.15)) { filter = option } } label: {
                        HStack(spacing: 5) {
                            Text(option.title).lineLimit(1)
                            Text("\(count)").monospacedDigit().opacity(0.7)
                        }
                        .font(.subheadline.weight(.semibold))
                        .padding(.horizontal, 12).padding(.vertical, 7)
                        .foregroundStyle(selected ? Color.white : Color.primary)
                        .background(selected ? AnyShapeStyle(GopherForgeTheme.accentSolid) : AnyShapeStyle(Color(.tertiarySystemFill)), in: Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(selected ? .isSelected : [])
                    .accessibilityIdentifier("knowledge.filter.\(option.title)")
                }
            }
            .padding(.vertical, 2)
        }
        .scrollClipDisabled()
        .listRowSeparator(.hidden)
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
        let badge = status(card)
        return Button {
            start(mode: context.eligible.contains(card.id) ? .practice : .explore, scope: card.title, queue: [card.id])
        } label: {
            HStack(alignment: .center, spacing: 12) {
                Image(systemName: card.kind.symbol)
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(GopherForgeTheme.accent)
                    .frame(width: 32, height: 32)
                    .background(GopherForgeTheme.accentWash(0.12), in: RoundedRectangle(cornerRadius: 9, style: .continuous))
                VStack(alignment: .leading, spacing: 3) {
                    Text(card.title).font(.callout.weight(.medium)).foregroundStyle(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                    Text(String(format: "%03d", card.number) + " · " + card.kind.label + (badge.detail.map { " · " + $0 } ?? ""))
                        .font(.caption.monospacedDigit()).foregroundStyle(.secondary).lineLimit(1)
                }
                Spacer(minLength: 6)
                Text(badge.title)
                    .font(.caption2.weight(.bold))
                    .foregroundStyle(badge.tint)
                    .padding(.horizontal, 8).padding(.vertical, 3)
                    .background(badge.tint.opacity(0.13), in: Capsule())
                    .fixedSize()
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("knowledge.card.\(card.number)")
    }

    private struct Badge {
        var title: String
        var tint: Color
        var detail: String?
    }

    private func status(_ card: KnowledgeCard) -> Badge {
        let state = knowledge.states[card.id]
        if !context.eligible.contains(card.id) {
            return Badge(title: "Not learned", tint: .secondary, detail: GoCourseCatalog.lesson(id: card.primaryLessonId)?.title)
        }
        guard let due = state?.dueAt else { return Badge(title: "New", tint: GopherForgeTheme.accent) }
        if due <= context.now { return Badge(title: "Due", tint: GopherForgeTheme.warning) }
        return Badge(title: due.formatted(.dateTime.day().month(.abbreviated)), tint: .green, detail: "next review")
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
                     ? "Update the Go course in Course downloads to get the Go cards, Connect the Rules and Trace the Code. Your progress stays."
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
