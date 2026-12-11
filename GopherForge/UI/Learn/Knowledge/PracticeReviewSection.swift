import SwiftUI

/// Practice & Review on the Learn screen: what is due today, then the three
/// ways in — cards, boards and traces — with how much each has to offer.
struct PracticeReviewSection: View {
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var downloads = CourseDownloadsModel.shared

    var body: some View {
        let _ = downloads.revision
        let cards = KnowledgeCatalog.cards
        let learned = knowledge.eligible(completed: progress.completed, cards: cards).count
        let due = knowledge.dueCount(completed: progress.completed)
        let fresh = knowledge.newAvailableToday(completed: progress.completed)
        VStack(alignment: .leading, spacing: 10) {
            Text("Practice & Review")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)

            NavigationLink { KnowledgeCardsHomeView() } label: {
                HStack(spacing: 14) {
                    Image(systemName: "calendar.badge.clock")
                        .font(.title2)
                        .foregroundStyle(GopherForgeTheme.accent)
                        .frame(width: 36)
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Review today").font(.headline)
                        Text(todayText(cards: cards.count, learned: learned, due: due, fresh: fresh))
                            .font(.subheadline).foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer()
                    Text(cards.isEmpty ? "Get" : learned == 0 ? "Explore" : due + fresh > 0 ? "Start review" : "Practice learned")
                        .font(.callout.weight(.semibold))
                        .padding(.horizontal, 12).padding(.vertical, 7)
                        .background(GopherForgeTheme.accentSolid, in: Capsule())
                        .foregroundStyle(.white)
                }
                .padding(16)
                .background(GopherForgeTheme.accentWash(0.12), in: RoundedRectangle(cornerRadius: 18))
            }
            .buttonStyle(.plain)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("learn.reviewToday")

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: 10)], spacing: 10) {
                entry("Cards", detail: cards.isEmpty ? "With the Go course" : "\(cards.count) Go cards · \(KnowledgeCatalog.go?.decks.count ?? 0) topics",
                      symbol: "rectangle.on.rectangle.angled.fill", tint: GopherForgeTheme.accent, id: "learn.cards") { KnowledgeCardsHomeView() }
                entry("Connect the Rules", detail: boardsText, symbol: "point.3.filled.connected.trianglepath.dotted",
                      tint: GopherForgeTheme.berry, id: "learn.connectRules") { ConnectRulesHomeView() }
                entry("Trace the Code", detail: tracesText, symbol: "text.line.first.and.arrowtriangle.forward",
                      tint: GopherForgeTheme.aqua, id: "learn.traceCode") { TraceCodeHomeView() }
            }
        }
        .task { await knowledge.refresh() }
    }

    private var boardsText: String {
        let count = KnowledgeCatalog.go?.boards.count ?? 0
        return count == 0 ? "With the Go course" : "\(count) boards · cause and effect"
    }

    private var tracesText: String {
        let count = KnowledgeCatalog.go?.traces.count ?? 0
        return count == 0 ? "With the Go course" : "\(count) programs, step by step"
    }

    private func todayText(cards: Int, learned: Int, due: Int, fresh: Int) -> String {
        if cards == 0 { return "Cards, boards and traces come with the Go course." }
        if learned == 0 { return "Finish a lesson to unlock its cards. Explore all \(cards) any time." }
        if due + fresh == 0 { return "Nothing due. \(learned) learned card\(learned == 1 ? "" : "s") to practise." }
        return "\(due) due · \(fresh) new from \(learned) learned"
    }

    private func entry<Destination: View>(
        _ title: String, detail: String, symbol: String, tint: Color, id: String,
        @ViewBuilder destination: @escaping () -> Destination
    ) -> some View {
        NavigationLink(destination: destination) {
            LearningToolCard(symbol: symbol, title: title, detail: detail, tint: tint)
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(id)
    }
}

/// At the end of a lesson: its cards, and the boards and traces that use it.
struct LessonReviewLinks: View {
    let lessonID: String
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var route: KnowledgeSessionRoute?

    var body: some View {
        let cards = KnowledgeCatalog.cards(forLesson: lessonID)
        let boards = KnowledgeCatalog.boards(forLesson: lessonID)
        let traces = KnowledgeCatalog.traces(forLesson: lessonID)
        if !cards.isEmpty || !traces.isEmpty {
            VStack(alignment: .leading, spacing: 10) {
                Text("Review this lesson").font(.headline)
                if !cards.isEmpty {
                    let done = progress.completed.contains(lessonID)
                    Button {
                        let session = KnowledgeSession.start(
                            mode: done ? .practice : .explore, scope: "This lesson",
                            queue: cards.map(\.id), cards: KnowledgeCatalog.cards, progress: knowledge
                        )
                        session.persist()
                        route = KnowledgeSessionRoute(session: session)
                    } label: {
                        Label("\(cards.count) card\(cards.count == 1 ? "" : "s") on this lesson", systemImage: "square.stack.3d.up")
                    }
                    .accessibilityIdentifier("lesson.reviewCards")
                    Text(done ? "Unlocked: these cards are in your daily review." : "Finish the lesson to add them to your daily review.")
                        .font(.caption).foregroundStyle(.secondary)
                }
                ForEach(boards.prefix(2)) { board in
                    NavigationLink {
                        if let bundle = KnowledgeCatalog.go {
                            RuleBoardView(board: board, bundle: bundle, pairIDs: Set(board.pairs.map(\.id)), explore: true)
                        }
                    } label: {
                        Label("Connect the Rules · \(board.title)", systemImage: "point.3.connected.trianglepath.dotted")
                    }
                }
                ForEach(traces.prefix(2)) { trace in
                    NavigationLink {
                        TraceScenarioView(trace: trace, explore: !progress.completed.contains(lessonID))
                    } label: {
                        Label("Trace the Code · \(trace.title)", systemImage: "list.bullet.indent")
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(16)
            .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 16))
            .navigationDestination(item: $route) { KnowledgeSessionView(session: $0.session) }
            .task { await knowledge.refresh() }
        }
    }
}

/// Knowledge cards for interview practice: the hard-questions deck and
/// every advanced card. They ship with the Go course, so this entry shows on
/// the Interview tab whether or not the interview guides are downloaded.
struct InterviewCardsEntry: View {
    @State private var downloads = CourseDownloadsModel.shared

    var body: some View {
        let _ = downloads.revision
        let count = KnowledgeCatalog.cards.count {
            $0.deckId == KnowledgeCatalog.interviewDeckID || $0.difficulty == .advanced
        }
        NavigationLink { KnowledgeCardsHomeView(filter: .interview) } label: {
            LearningToolCard(
                symbol: "rectangle.on.rectangle.angled.fill",
                title: "Interview cards",
                detail: count == 0 ? "With the Go course" : "\(count) hard Go questions",
                tint: GopherForgeTheme.accent
            )
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("interview.cards")
    }
}
