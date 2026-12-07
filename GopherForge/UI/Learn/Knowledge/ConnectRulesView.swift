import SwiftUI

/// Connect the Rules: the twelve Go boards, plus the matching rounds that
/// already existed, which stay exactly as they were under Review.
struct ConnectRulesHomeView: View {
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var downloads = CourseDownloadsModel.shared
    @State private var explore = false

    var body: some View {
        let _ = downloads.revision
        Group {
            if let bundle = KnowledgeCatalog.go {
                boards(bundle)
            } else {
                KnowledgeMissingCourseView()
            }
        }
        .navigationTitle("Connect the Rules")
        .navigationBarTitleDisplayMode(.inline)
        .task { await knowledge.refresh() }
    }

    private func boards(_ bundle: KnowledgeBundle) -> some View {
        let eligible = knowledge.eligible(completed: progress.completed, cards: bundle.cards)
        let playable = RuleBoardCatalog.playable(bundle, eligibleCards: eligible, explore: explore)
        return List {
            Section {
                Picker("Boards", selection: $explore) {
                    Text("Learned").tag(false)
                    Text("Explore all").tag(true)
                }
                .pickerStyle(.segmented)
                .accessibilityIdentifier("rules.mode")
                Text(explore
                     ? "Every pair on every board. Exploring does not mark lessons done."
                     : "Pairs from lessons you have finished. A board appears once three of its pairs are learned.")
                    .font(.caption).foregroundStyle(.secondary)
            }
            Section("Boards") {
                if playable.isEmpty {
                    Text("Finish a few lessons first, or switch to Explore all.")
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("rules.empty")
                }
                ForEach(playable, id: \.board.id) { item in
                    NavigationLink {
                        RuleBoardView(board: item.board, bundle: bundle, pairIDs: item.pairIDs, explore: explore)
                    } label: {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(item.board.title).font(.callout.weight(.semibold))
                            Text(detail(item.board, pairs: item.pairIDs.count)).font(.caption).foregroundStyle(.secondary)
                        }
                    }
                    .accessibilityIdentifier("rules.board.\(item.board.id)")
                }
            }
            Section("More matching") {
                NavigationLink { ReviewView() } label: {
                    Label("Terms from what you have learned", systemImage: "link")
                }
            }
        }
    }

    private func detail(_ board: RuleBoard, pairs: Int) -> String {
        let best = knowledge.boardResults(board.id).map(\.firstTryCount).max()
        let base = "\(pairs) of \(board.pairs.count) pairs"
        return best.map { "\(base) · best \($0) first try" } ?? base
    }
}

/// One board. Tap a tile on either side, then one on the other.
///
/// A correct pair locks with a numbered connector and a check mark; a wrong
/// one flashes, explains nothing away, and stays playable. The end separates
/// pairs known first try from pairs found by elimination.
struct RuleBoardView: View {
    let board: RuleBoard
    let bundle: KnowledgeBundle
    let explore: Bool
    @State private var session: MatchingDrillSession
    @State private var why: RuleBoard.Pair?
    @State private var recorded = false
    @State private var openedLesson: String?
    @Environment(LearnProgress.self) private var progress
    private let knowledge = KnowledgeProgress.shared

    init(board: RuleBoard, bundle: KnowledgeBundle, pairIDs: Set<String>, explore: Bool) {
        self.board = board
        self.bundle = bundle
        self.explore = explore
        _session = State(initialValue: MatchingDrillSession(drill: board.drill(in: bundle, keeping: pairIDs)))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                Text(board.summary).font(.subheadline).foregroundStyle(.secondary)
                ProgressView(value: session.progress)
                    .accessibilityLabel("Pairs connected")
                    .accessibilityValue("\(session.matchedPairs.count) of \(session.drill.pairs.count)")
                grid
                if session.isComplete { summary }
            }
            .padding(16)
            .frame(maxWidth: 820)
            .frame(maxWidth: .infinity)
        }
        .navigationTitle(board.title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            Button("Restart", systemImage: "arrow.clockwise") {
                session = MatchingDrillSession(drill: session.drill)
                recorded = false
            }
            .accessibilityIdentifier("rules.restart")
        }
        .sheet(item: $why) { pair in whySheet(pair) }
        .navigationDestination(item: $openedLesson) { id in
            if let lesson = GoCourseCatalog.lesson(id: id) { LessonDetailView(lesson: lesson) }
        }
        .onChange(of: session.isComplete) { _, done in if done { record() } }
        .onChange(of: session.mistakes) { _, _ in
            AccessibilityNotification.Announcement("Not a pair. Try another.").post()
        }
        .onChange(of: session.matchedPairs.count) { _, _ in
            guard let id = session.matchOrder.last, let pair = board.pairs.first(where: { $0.id == id }) else { return }
            AccessibilityNotification.Announcement("Connected: \(pair.left) with \(pair.right)").post()
        }
    }

    // MARK: - Board

    private var grid: some View {
        VStack(spacing: 10) {
            ForEach(0..<max(session.prompts.count, session.answers.count), id: \.self) { index in
                HStack(alignment: .top, spacing: 28) {
                    if index < session.prompts.count { tile(session.prompts[index]) }
                    if index < session.answers.count { tile(session.answers[index]) }
                }
            }
        }
        .overlayPreferenceValue(RuleTileAnchors.self) { anchors in
            GeometryReader { proxy in
                ForEach(Array(session.matchOrder.enumerated()), id: \.element) { _, pairID in
                    if let left = anchors["\(pairID)#prompt"], let right = anchors["\(pairID)#answer"] {
                        let a = proxy[left], b = proxy[right]
                        Path { path in
                            path.move(to: CGPoint(x: a.maxX, y: a.midY))
                            path.addLine(to: CGPoint(x: b.minX, y: b.midY))
                        }
                        .stroke(Color.green.opacity(0.7), style: StrokeStyle(lineWidth: 2, lineCap: .round))
                    }
                }
            }
            .allowsHitTesting(false)
            .accessibilityHidden(true)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("rules.grid")
    }

    private func tile(_ tile: MatchingDrillSession.Tile) -> some View {
        let state = session.state(of: tile)
        let pair = board.pairs.first { $0.id == tile.pairID }
        let number = session.matchOrder.firstIndex(of: tile.pairID).map { $0 + 1 }
        let isCode = tile.side == .prompt && pair?.leftIsCode == true
        return Button {
            if state == .matched, let pair { why = pair } else { session.select(tile) }
        } label: {
            HStack(alignment: .top, spacing: 6) {
                Group {
                    if isCode {
                        Text(AttributedString(SyntaxAttributedStringBuilder(fileKind: .go, fontSize: 13).build(tile.text)))
                    } else {
                        Text(KnowledgeText.inline(tile.text)).font(.subheadline)
                    }
                }
                .lineLimit(5)
                .minimumScaleFactor(0.75)
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
                if let number {
                    VStack(spacing: 4) {
                        Image(systemName: "checkmark.circle.fill").foregroundStyle(.green)
                        Text("\(number)").font(.caption2.weight(.bold).monospacedDigit()).foregroundStyle(.green)
                    }
                }
            }
            .padding(10)
            .frame(maxWidth: .infinity, minHeight: 104, maxHeight: 104, alignment: .topLeading)
            .background(background(state), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(border(state), lineWidth: state == .idle ? 0.5 : 1.5))
        }
        .buttonStyle(.plain)
        .anchorPreference(key: RuleTileAnchors.self, value: .bounds) { [tile.id: $0] }
        .animation(.easeOut(duration: 0.15), value: state)
        .accessibilityLabel((tile.side == .prompt ? "Condition: " : "Consequence: ") + tile.text)
        .accessibilityValue(state == .matched ? "connected, pair \(number ?? 0). Activate for why." :
                                state == .selected ? "selected" : state == .rejected ? "not a pair" : "")
        .accessibilityIdentifier("rules.tile.\(tile.id)")
    }

    private func background(_ state: MatchingDrillSession.TileState) -> Color {
        switch state {
        case .idle: Color(.secondarySystemBackground)
        case .selected: GopherForgeTheme.accentWash(0.22)
        case .matched: Color.green.opacity(0.12)
        case .rejected: GopherForgeTheme.berry.opacity(0.14)
        }
    }

    private func border(_ state: MatchingDrillSession.TileState) -> Color {
        switch state {
        case .idle: Color(.separator)
        case .selected: GopherForgeTheme.accent
        case .matched: .green
        case .rejected: GopherForgeTheme.berry
        }
    }

    // MARK: - Why and the end

    private func whySheet(_ pair: RuleBoard.Pair) -> some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 14) {
                Text(pair.left).font(pair.leftIsCode == true ? .callout.monospaced() : .callout.weight(.semibold))
                Label(pair.right, systemImage: "arrow.right").font(.callout)
                Text(KnowledgeText.inline(pair.why)).font(.body)
                if let card = bundle.card(id: pair.cardId) {
                    Button("Read lesson", systemImage: "book") {
                        why = nil
                        openedLesson = card.primaryLessonId
                    }
                }
                Spacer()
            }
            .padding(20)
            .navigationTitle("Why")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { why = nil } } }
        }
        .presentationDetents([.medium, .large])
    }

    private var missed: [RuleBoard.Pair] {
        let inPlay = Set(session.drill.pairs.map(\.id))
        return board.pairs.filter { session.missedPairs.contains($0.id) && inPlay.contains($0.id) }
    }

    private var summary: some View {
        let firstTry = session.firstTryPairs.count, total = session.drill.pairs.count
        return VStack(alignment: .leading, spacing: 10) {
            Label("\(firstTry) of \(total) first try", systemImage: firstTry == total ? "star.fill" : "checkmark.circle")
                .font(.headline)
                .accessibilityIdentifier("rules.summary")
            Text(firstTry == total
                 ? "Every pair connected without a wrong guess."
                 : "Board complete. Pairs found after a wrong connection are not counted as known.")
                .font(.footnote).foregroundStyle(.secondary)
            ForEach(missed.prefix(2)) { pair in
                if let card = bundle.card(id: pair.cardId) {
                    Button { openedLesson = card.primaryLessonId } label: {
                        Label("Revisit: \(card.title)", systemImage: "book")
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 14))
    }

    private func record() {
        guard !recorded else { return }
        recorded = true
        let eligible = knowledge.eligible(completed: progress.completed, cards: bundle.cards)
        let tags = missed.compactMap { bundle.card(id: $0.cardId) }.filter { eligible.contains($0.id) }.map(\.conceptId)
        let result = RuleBoardResult(
            boardID: board.id, completedAt: Date(), pairIDs: session.drill.pairs.map(\.id),
            firstTry: session.firstTryPairs, missed: Array(session.missedPairs).sorted(), explore: explore
        )
        Task { await knowledge.record(result, conceptTags: tags, progress: progress) }
    }
}

private struct RuleTileAnchors: PreferenceKey {
    static let defaultValue: [String: Anchor<CGRect>] = [:]
    static func reduce(value: inout [String: Anchor<CGRect>], nextValue: () -> [String: Anchor<CGRect>]) {
        value.merge(nextValue()) { $1 }
    }
}
