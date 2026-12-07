import SwiftUI

/// A card session: tap to flip, swipe left for Again, right for Good, down to
/// open the card's lesson. Every gesture has a visible button.
///
/// Rules the gestures keep:
/// - A rating needs the answer to have been seen. Swiping the question side
///   springs back and says so; nothing is recorded.
/// - A drag commits to one axis after a few points of movement, so a diagonal
///   wobble is neither a rating nor a lesson jump, and nothing flips mid-drag.
/// - Code inside the card scrolls sideways on its own; buttons and links inside
///   the card take their taps before the card's flip does.
struct KnowledgeSessionView: View {
    @State private var session: KnowledgeSession
    @State private var drag: CGSize = .zero
    @State private var axis: Axis?
    @State private var hint: String?
    @State private var openedLesson: String?
    @State private var showsDetail = false
    @State private var feedback = 0
    @State private var codeFrame: CGRect = .zero
    @State private var atTop = true
    @State private var ignoresDrag = false
    /// True while a drag is under way and briefly after it ends. A swipe that
    /// starts on a link inside the card must not also press that link.
    @State private var dragging = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dismiss) private var dismiss
    @Environment(WorkspaceModel.self) private var workspace
    @Environment(AppNavigation.self) private var navigation
    @Environment(LearnProgress.self) private var progress
    private let knowledge = KnowledgeProgress.shared

    init(session: KnowledgeSession) {
        _session = State(initialValue: session)
    }

    private let rateDistance: CGFloat = 110
    private let lessonDistance: CGFloat = 120

    var body: some View {
        VStack(spacing: 14) {
            if let card = session.current {
                topBar
                cardStack(card)
                controls(card)
            } else {
                summary
            }
        }
        .padding(16)
        .frame(maxWidth: 720)
        .frame(maxWidth: .infinity)
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { toolbar }
        .navigationDestination(item: $openedLesson) { id in
            if let lesson = GoCourseCatalog.lesson(id: id) { LessonDetailView(lesson: lesson) }
        }
        .sheet(isPresented: $showsDetail) {
            if let card = session.current {
                KnowledgeCardDetailSheet(card: card) { openedLesson = $0 }
            }
        }
        .sensoryFeedback(.selection, trigger: feedback)
        .onDisappear { session.persist() }
    }

    private var title: String {
        switch session.mode {
        case .review: "Review"
        case .practice: "Practice"
        case .explore: "Explore"
        }
    }

    private var topBar: some View {
        HStack {
            Text("Card \(session.position) of \(session.total)")
                .font(.footnote.weight(.semibold).monospacedDigit())
                .accessibilityIdentifier("knowledge.session.position")
            Spacer()
            if session.mode != .review {
                Text("Free practice · due dates unchanged").font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    // MARK: - Card and gestures

    private func cardStack(_ card: KnowledgeCard) -> some View {
        let deck = KnowledgeCatalog.go?.decks.first { $0.id == card.deckId }?.title ?? ""
        return ZStack {
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .fill(Color(.systemBackground))
                .shadow(color: .black.opacity(0.08), radius: 12, y: 4)
                .overlay(RoundedRectangle(cornerRadius: 22, style: .continuous).strokeBorder(edgeColor, lineWidth: 2))
            ScrollView {
                KnowledgeCardFace(card: card, isBack: session.isFlipped, deckTitle: deck,
                                  onMore: { if !dragging { showsDetail = true } }, onCodeFrame: { codeFrame = $0 })
            }
            .scrollBounceBehavior(.basedOnSize)
            .onScrollGeometryChange(for: Bool.self) { $0.contentOffset.y <= $0.contentInsets.top + 1 } action: { atTop = $1 }
            if let hint {
                Text(hint)
                    .font(.callout.weight(.semibold))
                    .padding(.horizontal, 14).padding(.vertical, 8)
                    .background(.thinMaterial, in: Capsule())
                    .frame(maxHeight: .infinity, alignment: .bottom)
                    .padding(.bottom, 12)
                    .transition(.opacity)
            }
        }
        .offset(x: axis == .horizontal ? drag.width : 0, y: axis == .vertical ? max(0, drag.height) : 0)
        .rotationEffect(.degrees(reduceMotion || axis != .horizontal ? 0 : Double(drag.width / 30)))
        .coordinateSpace(.named(KnowledgeCardFace.space))
        .contentShape(Rectangle())
        .onTapGesture { flip() }
        // Simultaneous, so the card's own vertical scrolling keeps working;
        // the axis lock and the code-frame check decide what a drag means.
        .simultaneousGesture(dragGesture)
        .id(card.id + (session.isFlipped ? "#back" : "#front"))
        .transition(reduceMotion ? .opacity : .asymmetric(insertion: .opacity, removal: .opacity))
        .animation(reduceMotion ? nil : .easeOut(duration: 0.2), value: session.isFlipped)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("knowledge.card")
        .accessibilityAction(named: session.isFlipped ? "Show question" : "Show answer") { flip() }
        .accessibilityAction(named: "Again") { Task { await rate(.again) } }
        .accessibilityAction(named: "Good") { Task { await rate(.good) } }
        .accessibilityAction(named: "Read lesson") { openedLesson = card.primaryLessonId }
    }

    private var edgeColor: Color {
        guard axis == .horizontal, session.isFlipped else { return Color(.separator).opacity(0.5) }
        if drag.width > 30 { return .green.opacity(min(1, Double(drag.width) / Double(rateDistance))) }
        if drag.width < -30 { return GopherForgeTheme.berry.opacity(min(1, Double(-drag.width) / Double(rateDistance))) }
        return Color(.separator).opacity(0.5)
    }

    private var dragGesture: some Gesture {
        DragGesture(minimumDistance: 18, coordinateSpace: .named(KnowledgeCardFace.space))
            .onChanged { value in
                if !dragging, max(abs(value.translation.width), abs(value.translation.height)) > 10 { dragging = true }
                guard !ignoresDrag else { return }
                if axis == nil {
                    let dx = abs(value.translation.width), dy = abs(value.translation.height)
                    guard max(dx, dy) > 14 else { return }
                    axis = dx > dy * 1.2 ? .horizontal : (dy > dx * 1.2 ? .vertical : nil)
                    // Sideways on code scrolls the code; a vertical drag is a
                    // lesson jump only from the top of the card, never while
                    // the learner is scrolling a long answer back up.
                    if axis == .horizontal, codeFrame.contains(value.startLocation) { ignoresDrag = true; axis = nil; return }
                    if axis == .vertical, !atTop || value.translation.height < 0 { ignoresDrag = true; axis = nil; return }
                }
                drag = value.translation
                if axis == .horizontal, !session.isFlipped { hint = "Flip the card first" }
            }
            .onEnded { value in
                defer {
                    withAnimation(reduceMotion ? nil : .spring(duration: 0.3)) { drag = .zero }
                    axis = nil
                    ignoresDrag = false
                    Task { try? await Task.sleep(for: .milliseconds(350)); dragging = false }
                    Task { try? await Task.sleep(for: .seconds(1)); hint = nil }
                }
                guard !ignoresDrag else { return }
                let dx = value.translation.width, predicted = value.predictedEndTranslation.width
                if axis == .horizontal, session.isFlipped {
                    if dx > rateDistance || predicted > rateDistance * 1.8 { Task { await rate(.good) } }
                    else if dx < -rateDistance || predicted < -rateDistance * 1.8 { Task { await rate(.again) } }
                } else if axis == .vertical, atTop, value.translation.height > lessonDistance, let card = session.current {
                    openedLesson = card.primaryLessonId
                }
            }
    }

    private func flip() {
        guard axis == nil, !dragging else { return }
        withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.22)) { session.flip() }
    }

    private func rate(_ rating: KnowledgeReviewEvent.Rating) async {
        guard session.isFlipped else {
            hint = "Flip the card first"
            return
        }
        if await session.rate(rating) {
            feedback += 1
        } else if session.lastSaveFailed {
            hint = "Could not save. Try again."
        }
    }

    // MARK: - Buttons

    private func controls(_ card: KnowledgeCard) -> some View {
        VStack(spacing: 10) {
            HStack(spacing: 10) {
                Button { Task { await rate(.again) } } label: {
                    Label("Again", systemImage: "arrow.uturn.left").frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered).tint(GopherForgeTheme.berry)
                .disabled(!session.isFlipped)
                .keyboardShortcut(.leftArrow, modifiers: [])
                .accessibilityHint("I forgot. The card comes back later in this session.")
                .accessibilityIdentifier("knowledge.again")

                Button(action: flip) {
                    Label("Flip", systemImage: "arrow.left.arrow.right").frame(maxWidth: .infinity)
                }
                .accessibilityLabel(session.isFlipped ? "Show question" : "Show answer")
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.space, modifiers: [])
                .accessibilityIdentifier("knowledge.flip")

                Button { Task { await rate(.good) } } label: {
                    Label("Good", systemImage: "checkmark").frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered).tint(.green)
                .disabled(!session.isFlipped)
                .keyboardShortcut(.rightArrow, modifiers: [])
                .accessibilityHint("I remembered.")
                .accessibilityIdentifier("knowledge.good")
            }
            .controlSize(.large)
            HStack(spacing: 16) {
                Button { openedLesson = card.primaryLessonId } label: {
                    Label("Read lesson", systemImage: "book")
                }
                .keyboardShortcut("l", modifiers: [])
                .accessibilityIdentifier("knowledge.lesson")
                if card.offersPlayground {
                    Button { KnowledgePlayground.open(card: card, workspace: workspace, navigation: navigation) } label: {
                        Label("Try in Playground", systemImage: "play.rectangle")
                    }
                    .accessibilityIdentifier("knowledge.playground")
                } else if card.app == "native-only" {
                    Label("Native Go only", systemImage: "desktopcomputer")
                        .foregroundStyle(.secondary)
                        .accessibilityHint(card.nativeOnlyReason ?? "")
                }
            }
            .font(.callout)
        }
    }

    @ToolbarContentBuilder
    private var toolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .topBarTrailing) {
            Button { Task { await session.undo() } } label: { Label("Undo", systemImage: "arrow.uturn.backward") }
                .disabled(!session.canUndo)
                .keyboardShortcut("z", modifiers: .command)
                .accessibilityIdentifier("knowledge.undo")
            if let card = session.current {
                Menu {
                    let bookmarked = knowledge.bookmarks.contains(card.id)
                    Button(bookmarked ? "Remove bookmark" : "Bookmark", systemImage: bookmarked ? "bookmark.slash" : "bookmark") {
                        Task { await knowledge.setBookmark(card.id, !bookmarked) }
                    }
                    if !progress.completed.contains(card.primaryLessonId) {
                        let added = knowledge.optIns.contains(card.id)
                        Button(added ? "Remove from review" : "Add to review", systemImage: added ? "minus.circle" : "plus.circle") {
                            Task { await knowledge.setOptIn(card.id, !added) }
                        }
                    }
                } label: {
                    Label("Card", systemImage: "ellipsis.circle")
                }
                .accessibilityIdentifier("knowledge.cardMenu")
            }
        }
    }

    // MARK: - End

    private var summary: some View {
        VStack(spacing: 16) {
            Image(systemName: "checkmark.seal.fill").font(.system(size: 44)).foregroundStyle(.green)
            Text("Session complete").font(.title2.bold())
            Text(session.mode == .review
                 ? "\(session.ratedCount) card\(session.ratedCount == 1 ? "" : "s") reviewed. Good means you remembered; it is your own assessment, not a test result."
                 : "\(session.ratedCount) card\(session.ratedCount == 1 ? "" : "s") practised. Practice does not change due dates.")
                .multilineTextAlignment(.center).foregroundStyle(.secondary)
            if !session.forgotten.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Text("Worth rereading").font(.headline)
                    ForEach(session.forgotten.compactMap { session.cards[$0] }) { card in
                        Button { openedLesson = card.primaryLessonId } label: {
                            Label(card.title, systemImage: "book")
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(14)
                .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 14))
            }
            if session.canUndo {
                Button("Undo last rating", systemImage: "arrow.uturn.backward") { Task { await session.undo() } }
            }
            Button("Done") { dismiss() }
                .buttonStyle(.borderedProminent)
                .accessibilityIdentifier("knowledge.session.done")
        }
        .frame(maxHeight: .infinity)
        .accessibilityIdentifier("knowledge.session.summary")
    }
}

/// Opens a card's program as its own project — never in the learner's
/// current one. Reopening the same card returns to that project.
@MainActor
enum KnowledgePlayground {
    static func open(card: KnowledgeCard, workspace: WorkspaceModel, navigation: AppNavigation) {
        guard let program = card.program else { return }
        let project = GopherForgeProject(
            name: card.title,
            files: ["main.go": program, "go.mod": "module knowledge/card\n\ngo \(card.moduleGo)\n"],
            entryFile: "main.go",
            provenance: .example(id: "knowledge.\(card.id)")
        )
        Task {
            if await workspace.openLessonProject(project) { navigation.section = .build }
        }
    }

    static func open(trace: TraceScenario, workspace: WorkspaceModel, navigation: AppNavigation) {
        guard let program = trace.program else { return }
        let project = GopherForgeProject(
            name: trace.title,
            files: ["main.go": program, "go.mod": "module knowledge/trace\n\ngo 1.27\n"],
            entryFile: "main.go",
            provenance: .example(id: "knowledge.\(trace.id)")
        )
        Task {
            if await workspace.openLessonProject(project) { navigation.section = .build }
        }
    }
}
