import SwiftUI

/// A card session: tap to flip, swipe left for Again, right for Good, down to
/// open the card's lesson. Every gesture has a visible button.
///
/// Rules the gestures keep:
/// - A swipe rates from either side and from anywhere on the card, code
///   included: card code is sized to fit and never scrolls sideways.
/// - A drag commits to one axis after a few points of movement, so a diagonal
///   wobble is neither a rating nor a lesson jump, and nothing flips mid-drag.
/// - The card turns over in 3D, and a rated card flies off the way it was
///   swiped (a fade with Reduce Motion).
struct KnowledgeSessionView: View {
    @State private var session: KnowledgeSession
    @State private var drag: CGSize = .zero
    @State private var axis: Axis?
    @State private var hint: String?
    @State private var openedLesson: String?
    @State private var showsDetail = false
    @State private var feedback = 0
    @State private var atTop = true
    @State private var viewport: CGFloat = 0
    /// Keeps the answer side built while it turns away, so the back of the
    /// card is not blank mid-turn. The answer is not built before the flip,
    /// so neither VoiceOver nor a quick glance can reach it early.
    @State private var backMounted = false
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
        VStack(spacing: 12) {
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
        .animation(reduceMotion ? nil : .easeOut(duration: 0.18), value: session.isFlipped)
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

    /// A progress bar with the position under it. The label keeps the
    /// "Card N of M" wording: VoiceOver reads it, and UI tests wait on it.
    private var topBar: some View {
        VStack(alignment: .leading, spacing: 6) {
            GeometryReader { proxy in
                ZStack(alignment: .leading) {
                    Capsule().fill(Color(.tertiarySystemFill))
                    Capsule().fill(GopherForgeTheme.accentSolid)
                        .frame(width: max(8, proxy.size.width * progressFraction))
                }
            }
            .frame(height: 6)
            .animation(reduceMotion ? nil : .easeOut(duration: 0.25), value: progressFraction)
            .accessibilityHidden(true)
            HStack(spacing: 8) {
                Text("Card \(session.position) of \(session.total)")
                    .font(.caption.weight(.semibold).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("knowledge.session.position")
                Spacer(minLength: 8)
                if session.mode != .review {
                    Label("Due dates unchanged", systemImage: "calendar.badge.checkmark")
                        .font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
            }
        }
    }

    private var progressFraction: CGFloat {
        guard session.total > 0 else { return 0 }
        return CGFloat(session.ratedCount) / CGFloat(session.total)
    }

    // MARK: - Card and gestures

    private func cardStack(_ card: KnowledgeCard) -> some View {
        let deck = KnowledgeCatalog.go?.decks.first { $0.id == card.deckId }?.title ?? ""
        let angle = session.isFlipped ? 180.0 : 0
        return ZStack {
            ZStack {
                side(card, deck: deck, isBack: false)
                    .modifier(FlipFace(angle: angle, isBack: false))
                if session.isFlipped || backMounted {
                    side(card, deck: deck, isBack: true)
                        .modifier(FlipFace(angle: angle, isBack: true))
                }
            }
            .animation(reduceMotion ? .easeInOut(duration: 0.15) : .spring(duration: 0.45, bounce: 0.15), value: session.isFlipped)
            .offset(drag)
            .rotationEffect(.degrees(reduceMotion ? 0 : Double(drag.width / 25)), anchor: .bottom)
            .contentShape(Rectangle())
            .onTapGesture { flip() }
            .simultaneousGesture(dragGesture)
            .id(card.id)
            .transition(reduceMotion ? .opacity : .asymmetric(insertion: .scale(scale: 0.92).combined(with: .opacity), removal: .opacity))
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("knowledge.card")
            .accessibilityAction(named: session.isFlipped ? "Show question" : "Show answer") { flip() }
            .accessibilityAction(named: "Again") { Task { await rate(.again) } }
            .accessibilityAction(named: "Good") { Task { await rate(.good) } }
            .accessibilityAction(named: "Read lesson") { openedLesson = card.primaryLessonId }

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
        .animation(reduceMotion ? nil : .spring(duration: 0.35, bounce: 0.2), value: card.id)
        .onChange(of: session.isFlipped) { _, flipped in
            if flipped { backMounted = true; return }
            Task {
                try? await Task.sleep(for: .milliseconds(500))
                if !session.isFlipped { backMounted = false }
            }
        }
        .onChange(of: card.id) { backMounted = false }
    }

    /// One face of the card with its own paper, so the whole card turns.
    /// Short content sits in the card without a scroll view, so nothing
    /// competes with the swipe; only a long answer scrolls.
    private func side(_ card: KnowledgeCard, deck: String, isBack: Bool) -> some View {
        let face = KnowledgeCardFace(card: card, isBack: isBack, deckTitle: deck,
                                     onMore: { if !dragging { showsDetail = true } })
        return ZStack {
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .fill(Color(.systemBackground))
                .shadow(color: .black.opacity(0.08), radius: 12, y: 4)
                .overlay(RoundedRectangle(cornerRadius: 22, style: .continuous).strokeBorder(edgeColor, lineWidth: 2))
            ViewThatFits(in: .vertical) {
                face
                ScrollView {
                    face.frame(minHeight: viewport)
                }
                .scrollBounceBehavior(.basedOnSize)
                .onScrollGeometryChange(for: Bool.self) { $0.contentOffset.y <= $0.contentInsets.top + 1 } action: { atTop = $1 }
            }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { viewport = $0 }
    }

    private var edgeColor: Color {
        if drag.width > 30 { return .green.opacity(min(1, Double(drag.width) / Double(rateDistance))) }
        if drag.width < -30 { return GopherForgeTheme.berry.opacity(min(1, Double(-drag.width) / Double(rateDistance))) }
        return Color(.separator).opacity(0.5)
    }

    private var dragGesture: some Gesture {
        DragGesture(minimumDistance: 14)
            .onChanged { value in
                if !dragging, max(abs(value.translation.width), abs(value.translation.height)) > 10 { dragging = true }
                guard !ignoresDrag else { return }
                if axis == nil {
                    let dx = abs(value.translation.width), dy = abs(value.translation.height)
                    guard max(dx, dy) > 12 else { return }
                    axis = dx > dy ? .horizontal : .vertical
                    // A vertical drag is a lesson jump only downwards from the
                    // top of the card, never while scrolling a long answer.
                    if axis == .vertical, !atTop || value.translation.height < 0 { ignoresDrag = true; axis = nil; return }
                }
                // Only the committed axis moves the card.
                drag = axis == .horizontal
                    ? CGSize(width: value.translation.width, height: 0)
                    : CGSize(width: 0, height: max(0, value.translation.height))
            }
            .onEnded { value in
                let committedAxis = axis
                axis = nil
                defer {
                    ignoresDrag = false
                    Task { try? await Task.sleep(for: .milliseconds(350)); dragging = false }
                }
                guard !ignoresDrag else { return }
                let dx = value.translation.width, predicted = value.predictedEndTranslation.width
                if committedAxis == .horizontal {
                    if dx > rateDistance || predicted > rateDistance * 1.8 { Task { await rate(.good) }; return }
                    if dx < -rateDistance || predicted < -rateDistance * 1.8 { Task { await rate(.again) }; return }
                } else if committedAxis == .vertical, atTop, value.translation.height > lessonDistance, let card = session.current {
                    openedLesson = card.primaryLessonId
                }
                withAnimation(reduceMotion ? nil : .spring(duration: 0.3)) { drag = .zero }
            }
    }

    private func flip() {
        guard axis == nil, !dragging else { return }
        session.flip()
    }

    /// The card flies off the way it was rated, then the next one comes in.
    private func rate(_ rating: KnowledgeReviewEvent.Rating) async {
        let direction: CGFloat = rating == .good ? 1 : -1
        if !reduceMotion {
            await withCheckedContinuation { done in
                withAnimation(.easeIn(duration: 0.2)) {
                    drag = CGSize(width: direction * 700, height: 0)
                } completion: { done.resume() }
            }
        }
        let saved = await session.rate(rating)
        var plain = Transaction()
        plain.disablesAnimations = true
        withTransaction(plain) { drag = .zero }
        if saved {
            feedback += 1
        } else if session.lastSaveFailed {
            hint = "Could not save. Try again."
            Task { try? await Task.sleep(for: .seconds(1.5)); hint = nil }
        }
    }

    // MARK: - Buttons

    /// Before the flip there is one thing to do, so one wide button. After
    /// it, two wide rating buttons that say what each choice does, with a
    /// small button between them to look at the question again.
    private func controls(_ card: KnowledgeCard) -> some View {
        VStack(spacing: 12) {
            Group {
                if session.isFlipped {
                    HStack(spacing: 10) {
                        Button { Task { await rate(.again) } } label: {
                            RateLabel(title: "Again", detail: "Later this session", symbol: "arrow.uturn.left")
                        }
                        .buttonStyle(RateButtonStyle(tint: GopherForgeTheme.berry))
                        .keyboardShortcut(.leftArrow, modifiers: [])
                        .accessibilityHint("I forgot. The card comes back later in this session.")
                        .accessibilityIdentifier("knowledge.again")

                        Button(action: flip) {
                            Image(systemName: "arrow.left.arrow.right")
                                .font(.body.weight(.semibold))
                                .frame(width: 48, height: 60)
                        }
                        .buttonStyle(RateButtonStyle(tint: .secondary))
                        .keyboardShortcut(.space, modifiers: [])
                        .accessibilityLabel("Show question")
                        .accessibilityIdentifier("knowledge.flip")

                        Button { Task { await rate(.good) } } label: {
                            RateLabel(title: "Good", detail: goodDetail(card), symbol: "checkmark")
                        }
                        .buttonStyle(RateButtonStyle(tint: .green))
                        .keyboardShortcut(.rightArrow, modifiers: [])
                        .accessibilityHint("I remembered.")
                        .accessibilityIdentifier("knowledge.good")
                    }
                } else {
                    Button(action: flip) {
                        Label("Show answer", systemImage: "arrow.left.arrow.right")
                            .font(.headline)
                            .frame(maxWidth: .infinity, minHeight: 60)
                    }
                    .buttonStyle(RateButtonStyle(tint: GopherForgeTheme.accentSolid, filled: true))
                    .keyboardShortcut(.space, modifiers: [])
                    .accessibilityIdentifier("knowledge.flip")
                }
            }
            .transition(.opacity)

            HStack(spacing: 20) {
                Button { openedLesson = card.primaryLessonId } label: {
                    Label("Read lesson", systemImage: "book")
                }
                .keyboardShortcut("l", modifiers: [])
                .accessibilityIdentifier("knowledge.lesson")
                if card.offersPlayground {
                    Button { KnowledgePlayground.open(card: card, workspace: workspace, navigation: navigation) } label: {
                        Label("Playground", systemImage: "play.rectangle")
                    }
                    .accessibilityLabel("Try in Playground")
                    .accessibilityIdentifier("knowledge.playground")
                } else if card.app == "native-only" {
                    Label("Native Go only", systemImage: "desktopcomputer")
                        .foregroundStyle(.secondary)
                        .accessibilityHint(card.nativeOnlyReason ?? "")
                }
            }
            .font(.subheadline.weight(.medium))
            .lineLimit(1)
            .minimumScaleFactor(0.85)
        }
    }

    /// What Good does to this card, in days, so the choice is not abstract.
    private func goodDetail(_ card: KnowledgeCard) -> String {
        guard session.mode == .review else { return "Due date unchanged" }
        let level = knowledge.states[card.id]?.level ?? -1
        let days = KnowledgeScheduler.ladderDays[min(level + 1, KnowledgeScheduler.ladderDays.count - 1)]
        return days == 1 ? "Next tomorrow" : "Next in \(days) days"
    }

    @ToolbarContentBuilder
    private var toolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .topBarTrailing) {
            if session.canUndo {
                Button { Task { await session.undo() } } label: { Label("Undo", systemImage: "arrow.uturn.backward") }
                    .keyboardShortcut("z", modifiers: .command)
                    .accessibilityIdentifier("knowledge.undo")
            }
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

/// One face of a turning card. The face shows only while it is turned
/// towards the reader: the swap happens at 90 degrees, mid-turn, so neither
/// side is ever seen mirrored. The hidden face is out of reach of taps and
/// VoiceOver.
private struct FlipFace: @MainActor ViewModifier, @MainActor Animatable {
    var angle: Double
    let isBack: Bool

    var animatableData: Double {
        get { angle }
        set { angle = newValue }
    }

    private var visible: Bool { isBack ? angle >= 90 : angle < 90 }

    func body(content: Content) -> some View {
        content
            .rotation3DEffect(.degrees(isBack ? angle - 180 : angle), axis: (x: 0, y: 1, z: 0), perspective: 0.45)
            .opacity(visible ? 1 : 0)
            .allowsHitTesting(visible)
            .accessibilityHidden(!visible)
    }
}

/// Title over a short consequence, for the rating buttons.
private struct RateLabel: View {
    let title: String
    let detail: String
    let symbol: String

    var body: some View {
        VStack(spacing: 2) {
            Label(title, systemImage: symbol).font(.headline)
            Text(detail).font(.caption2.weight(.medium)).opacity(0.8)
        }
        .lineLimit(1)
        .minimumScaleFactor(0.8)
        .frame(maxWidth: .infinity, minHeight: 60)
        .accessibilityElement(children: .combine)
    }
}

/// A tinted rounded button that never wraps its label and gives under the
/// finger. Filled for the one primary action, a wash of the tint otherwise.
struct RateButtonStyle: ButtonStyle {
    var tint: Color
    var filled = false
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .foregroundStyle(filled ? Color.white : tint)
            .background(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .fill(filled ? AnyShapeStyle(tint) : AnyShapeStyle(tint.opacity(0.14)))
            )
            .contentShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .scaleEffect(configuration.isPressed ? 0.97 : 1)
            .opacity(isEnabled ? (configuration.isPressed ? 0.85 : 1) : 0.4)
            .animation(.easeOut(duration: 0.12), value: configuration.isPressed)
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
