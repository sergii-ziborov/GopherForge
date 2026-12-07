import SwiftUI

/// Trace the Code: ten short programs to step through, predicting what the
/// state does before the model shows it.
struct TraceCodeHomeView: View {
    @Environment(LearnProgress.self) private var progress
    @State private var knowledge = KnowledgeProgress.shared
    @State private var downloads = CourseDownloadsModel.shared
    @State private var explore = false

    var body: some View {
        let _ = downloads.revision
        Group {
            if let bundle = KnowledgeCatalog.go, !bundle.traces.isEmpty {
                list(bundle)
            } else {
                KnowledgeMissingCourseView()
            }
        }
        .navigationTitle("Trace the Code")
        .navigationBarTitleDisplayMode(.inline)
        .task { await knowledge.refresh() }
    }

    private func list(_ bundle: KnowledgeBundle) -> some View {
        let eligible = knowledge.eligible(completed: progress.completed, cards: bundle.cards)
        let shown = bundle.traces.filter { explore || $0.cardIds.contains(where: eligible.contains) }
        return List {
            Section {
                Picker("Scenarios", selection: $explore) {
                    Text("Learned").tag(false)
                    Text("Explore all").tag(true)
                }
                .pickerStyle(.segmented)
                .accessibilityIdentifier("trace.mode")
                Text("Each trace is an authored step-by-step model of a real program, checked against that program. It is not a live debugger.")
                    .font(.caption).foregroundStyle(.secondary)
            }
            Section("Scenarios") {
                if shown.isEmpty {
                    Text("Finish a lesson these traces belong to, or switch to Explore all.")
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("trace.empty")
                }
                ForEach(shown) { trace in
                    NavigationLink {
                        TraceScenarioView(trace: trace, explore: explore || !trace.cardIds.contains(where: eligible.contains))
                    } label: {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(trace.title).font(.callout.weight(.semibold))
                            Text(trace.summary).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                        }
                    }
                    .accessibilityIdentifier("trace.scenario.\(trace.id)")
                }
            }
        }
    }
}

/// One scenario: code with the current line marked, the state beneath it,
/// and checkpoints that hold the next step until they are answered.
struct TraceScenarioView: View {
    let trace: TraceScenario
    let explore: Bool
    @State private var inputIndex = 0
    @State private var step = 0
    @State private var answered: [String: Bool] = [:]
    @State private var firstTry: [String: Bool] = [:]
    @State private var verdict: TraceJudge.Verdict?
    @State private var chosen: Set<String> = []
    @State private var order: [String] = []
    @State private var recorded = false
    @State private var openedLesson: String?
    @Environment(LearnProgress.self) private var progress
    @Environment(WorkspaceModel.self) private var workspace
    @Environment(AppNavigation.self) private var navigation
    private let knowledge = KnowledgeProgress.shared

    private var input: TraceScenario.Input { trace.inputs[inputIndex] }
    private var lines: [String] { trace.code(for: input) }
    private var current: TraceScenario.Step { input.steps[step] }
    private var checkpoint: TraceScenario.Checkpoint? {
        input.checkpoints.first { $0.afterStep == step && answered[$0.id] != true }
    }
    private var isFinished: Bool { step == input.steps.count - 1 && checkpoint == nil }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                header
                code
                state
                if let checkpoint { checkpointView(checkpoint) }
                controls
                if isFinished { finish }
            }
            .padding(16)
            .frame(maxWidth: 820)
            .frame(maxWidth: .infinity)
        }
        .navigationTitle(trace.title)
        .navigationBarTitleDisplayMode(.inline)
        .navigationDestination(item: $openedLesson) { id in
            if let lesson = GoCourseCatalog.lesson(id: id) { LessonDetailView(lesson: lesson) }
        }
        .onChange(of: isFinished) { _, done in if done { record() } }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label("Step-by-step model", systemImage: "list.bullet.indent")
                .font(.caption.weight(.semibold)).foregroundStyle(.secondary)
            Text(trace.summary).font(.subheadline)
            if trace.inputs.count > 1 {
                Picker("Input", selection: $inputIndex) {
                    ForEach(Array(trace.inputs.enumerated()), id: \.offset) { index, item in Text(item.label).tag(index) }
                }
                .pickerStyle(.segmented)
                .onChange(of: inputIndex) { _, _ in restart() }
                .accessibilityIdentifier("trace.input")
            }
        }
    }

    private var code: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(Array(lines.enumerated()), id: \.offset) { index, line in
                HStack(spacing: 10) {
                    Text("\(index + 1)").font(.caption.monospacedDigit()).foregroundStyle(.secondary).frame(width: 22, alignment: .trailing)
                    Text(AttributedString(SyntaxAttributedStringBuilder(fileKind: .go, fontSize: 14).build(line.isEmpty ? " " : line)))
                        .fixedSize(horizontal: true, vertical: false)
                    Spacer(minLength: 0)
                }
                .padding(.vertical, 3)
                .background(index + 1 == current.line ? GopherForgeTheme.accentWash(0.25) : Color.clear)
                .accessibilityElement(children: .combine)
                .accessibilityValue(index + 1 == current.line ? "current line" : "")
            }
        }
        .padding(10)
        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 12))
        .accessibilityIdentifier("trace.code")
    }

    private var state: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Step \(step + 1) of \(input.steps.count)").font(.caption.weight(.semibold)).foregroundStyle(.secondary)
                .accessibilityIdentifier("trace.step")
            Text(KnowledgeText.inline(current.note)).font(.callout)
            ForEach(Array(current.state.enumerated()), id: \.offset) { _, panel in
                KnowledgeDiagramView(diagram: panel)
                    .padding(10)
                    .background(Color(.tertiarySystemBackground), in: RoundedRectangle(cornerRadius: 10))
            }
        }
    }

    // MARK: - Checkpoints

    @ViewBuilder
    private func checkpointView(_ checkpoint: TraceScenario.Checkpoint) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Label(checkpoint.prompt, systemImage: "questionmark.circle").font(.headline)
            if checkpoint.kind == "order" { orderView(checkpoint) } else { choiceView(checkpoint) }
            if let verdict {
                switch verdict {
                case .correct:
                    Label("Correct", systemImage: "checkmark.circle.fill").foregroundStyle(.green)
                    Text(KnowledgeText.inline(checkpoint.explanation)).font(.callout)
                    Button("Continue", systemImage: "arrow.right") { resolve(checkpoint) }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("trace.continue")
                case let .wrong(reason):
                    Label("Not quite", systemImage: "xmark.circle.fill").foregroundStyle(GopherForgeTheme.berry)
                    Text(KnowledgeText.inline(reason)).font(.callout)
                    Button("Try again", systemImage: "arrow.counterclockwise") {
                        self.verdict = nil
                        chosen = []
                        order = []
                    }
                    .accessibilityIdentifier("trace.retry")
                }
            }
        }
        .padding(14)
        .background(GopherForgeTheme.accentWash(0.1), in: RoundedRectangle(cornerRadius: 14))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("trace.checkpoint")
    }

    private func choiceView(_ checkpoint: TraceScenario.Checkpoint) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if (checkpoint.correct?.count ?? 0) > 1 {
                Text("More than one answer can be right here.").font(.caption).foregroundStyle(.secondary)
            }
            ForEach(checkpoint.options ?? []) { option in
                Button {
                    guard verdict == nil else { return }
                    chosen = [option.id]
                    judge(TraceJudge.judge(choice: option.id, at: checkpoint), checkpoint)
                } label: {
                    Text(KnowledgeText.inline(option.text))
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(10)
                        .background(chosen.contains(option.id) ? GopherForgeTheme.accentWash(0.25) : Color(.secondarySystemBackground),
                                    in: RoundedRectangle(cornerRadius: 10))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("trace.option.\(option.id)")
            }
        }
    }

    private func orderView(_ checkpoint: TraceScenario.Checkpoint) -> some View {
        let tokens = checkpoint.tokens ?? []
        return VStack(alignment: .leading, spacing: 8) {
            Text("Tap the events in an order that can happen. Any valid order counts.").font(.caption).foregroundStyle(.secondary)
            ForEach(Array(order.enumerated()), id: \.offset) { index, id in
                Text("\(index + 1). \(tokens.first { $0.id == id }?.text ?? id)")
                    .font(.callout.monospaced())
            }
            FlowRow(spacing: 8) {
                ForEach(tokens.filter { !order.contains($0.id) }) { token in
                    Button(token.text) { order.append(token.id) }
                        .buttonStyle(.bordered)
                        .disabled(verdict != nil)
                        .accessibilityIdentifier("trace.token.\(token.id)")
                }
            }
            HStack {
                Button("Clear") { order = [] }.disabled(order.isEmpty || verdict != nil)
                Spacer()
                Button("Check order") { judge(TraceJudge.judge(order: order, at: checkpoint), checkpoint) }
                    .buttonStyle(.borderedProminent)
                    .disabled(order.count != tokens.count || verdict != nil)
                    .accessibilityIdentifier("trace.checkOrder")
            }
        }
    }

    private func judge(_ result: TraceJudge.Verdict, _ checkpoint: TraceScenario.Checkpoint) {
        verdict = result
        if firstTry[checkpoint.id] == nil { firstTry[checkpoint.id] = result == .correct }
        AccessibilityNotification.Announcement(result == .correct ? "Correct" : "Not quite").post()
    }

    private func resolve(_ checkpoint: TraceScenario.Checkpoint) {
        answered[checkpoint.id] = true
        verdict = nil
        chosen = []
        order = []
        // Another question about the same step is asked before moving on.
        let more = input.checkpoints.contains { $0.afterStep == step && answered[$0.id] != true }
        if !more, step < input.steps.count - 1 { step += 1 }
    }

    // MARK: - Stepping

    private var controls: some View {
        HStack {
            Button { step = max(0, step - 1); verdict = nil } label: { Label("Back", systemImage: "chevron.left") }
                .disabled(step == 0)
                .accessibilityIdentifier("trace.back")
            Spacer()
            Button { step += 1 } label: { Label("Next step", systemImage: "chevron.right") }
                .buttonStyle(.borderedProminent)
                .disabled(checkpoint != nil || step >= input.steps.count - 1)
                .accessibilityIdentifier("trace.next")
        }
    }

    private var finish: some View {
        let total = input.checkpoints.count
        let first = input.checkpoints.count { firstTry[$0.id] == true }
        return VStack(alignment: .leading, spacing: 10) {
            Label("\(first) of \(total) checkpoints right first time", systemImage: "flag.checkered")
                .font(.headline)
                .accessibilityIdentifier("trace.summary")
            HStack(spacing: 14) {
                Button("Read lesson", systemImage: "book") { openedLesson = trace.primaryLessonId }
                if trace.program != nil {
                    Button("Run real Go", systemImage: "play.rectangle") {
                        KnowledgePlayground.open(trace: trace, workspace: workspace, navigation: navigation)
                    }
                    .accessibilityIdentifier("trace.run")
                }
            }
            if trace.inputs.count > 1 {
                Button("Try another input", systemImage: "arrow.triangle.branch") {
                    inputIndex = (inputIndex + 1) % trace.inputs.count
                }
                .accessibilityIdentifier("trace.anotherInput")
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 14))
    }

    private func restart() {
        step = 0
        answered = [:]
        firstTry = [:]
        verdict = nil
        chosen = []
        order = []
        recorded = false
    }

    private func record() {
        guard !recorded else { return }
        recorded = true
        let correctFirst = input.checkpoints.filter { firstTry[$0.id] == true }.map(\.id)
        let result = TraceResult(
            scenarioID: trace.id, inputID: input.id, completedAt: Date(),
            checkpointIDs: input.checkpoints.map(\.id), firstTry: correctFirst, explore: explore
        )
        let missedAny = correctFirst.count < input.checkpoints.count
        Task { await knowledge.record(result, conceptTags: missedAny && !explore ? [trace.conceptId] : [], progress: progress) }
    }
}

/// Wraps its children onto as many lines as they need.
struct FlowRow: Layout {
    var spacing: CGFloat = 8

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? .infinity
        var x: CGFloat = 0, y: CGFloat = 0, row: CGFloat = 0, widest: CGFloat = 0
        for view in subviews {
            let size = view.sizeThatFits(.unspecified)
            if x > 0, x + size.width > width { y += row + spacing; x = 0; row = 0 }
            x += size.width + spacing
            row = max(row, size.height)
            widest = max(widest, x)
        }
        return CGSize(width: min(widest, width), height: y + row)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX, y = bounds.minY, row: CGFloat = 0
        for view in subviews {
            let size = view.sizeThatFits(.unspecified)
            if x > bounds.minX, x + size.width > bounds.maxX { y += row + spacing; x = bounds.minX; row = 0 }
            view.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(size))
            x += size.width + spacing
            row = max(row, size.height)
        }
    }
}
