import SwiftUI

/// One lesson: where it sits, what it teaches, the task, the verdict from the
/// real toolchain, and the way onward.
///
/// It used to be a single column of equally-weighted paragraphs that ended in a
/// tick and nothing else — no unit, no position, no next lesson, and two
/// different controls for "done" with no explanation of how they differed.
struct LessonDetailView: View {
    let lesson: Lesson

    @State private var model: LessonModel
    @State private var showsFailureHelp = false
    @State private var confirmsDraftReset = false
    @State private var showsPredictionAnswer = false
    @State private var openingProject = false
    @State private var projectOpenFailed = false
    @Environment(\.scenePhase) private var scenePhase
    @Environment(LearnProgress.self) private var progress
    @Environment(WorkspaceModel.self) private var workspace
    @Environment(AppNavigation.self) private var navigation

    init(lesson: Lesson) {
        self.lesson = lesson
        _model = State(initialValue: LessonModel(lesson: lesson))
    }

    private var unit: CourseUnit? { GoCourseCatalog.unit(containing: lesson.id) }

    private var tint: Color {
        CourseUnitStyle.tint(for: unit?.id ?? "")
    }

    private var nextLesson: Lesson? { GoCourseCatalog.lesson(after: lesson.id) }
    private var guide: LessonGuide? { LessonGuideCatalog.guide(for: lesson.id) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                LessonHeaderCard(
                    lesson: lesson,
                    unitTitle: unit?.title ?? "Practice",
                    position: GoCourseCatalog.position(of: lesson.id),
                    tint: tint
                )

                if let guide {
                    LessonInfographicView(guide: guide, tint: tint)
                }

                LessonSection(title: "What is going on", systemImage: "text.alignleft", tint: tint) {
                    LearningProse(text: lesson.explanation)
                }

                if let reading = ReadingLessonCatalog.reading(for: lesson.id) {
                    let source = droneSource(in: reading)
                    ReadingLessonSections(reading: reading, tint: tint, runnableSource: source,
                                          onOpenProject: source.map { code in { openProject(source: code, simulator: true) } })
                }

                if let guide {
                    LessonSection(title: "In practice", systemImage: "lightbulb", tint: tint) {
                        LearningProse(text: guide.practical)
                            .accessibilityIdentifier("lesson.practical")
                    }
                    LessonSection(title: "Watch out", systemImage: "exclamationmark.bubble", tint: tint) {
                        LearningProse(text: guide.watchOut)
                            .accessibilityIdentifier("lesson.watchOut")
                            .padding(12)
                            .background(tint.opacity(0.07), in: RoundedRectangle(cornerRadius: 12))
                    }
                }

                // A reading exercise has no failing Check that could open the
                // help sheet, so its authored hint remains on the page. Code
                // lessons reveal theirs only after an actual failed attempt.
                if !lesson.requiresCompiler, !lesson.isReading {
                    LessonReferenceHintCard(hint: model.hint, tint: tint)
                }

                if lesson.requiresCompiler { draftControls }
                taskSection

                if case .compile = lesson.task, lesson.testExercise == nil {
                    NavigationLink {
                        LessonCheckExperimentView(lesson: lesson, source: model.editorText)
                            .onAppear { model.noteHintRead() }
                    } label: {
                        Label("Inspect and edit verification source", systemImage: "doc.text.magnifyingglass")
                    }.accessibilityIdentifier("lesson.verificationSource")
                }

                if lesson.requiresCompiler, !model.canCheck, !model.isChecking {
                    Label(model.toolchainDetail, systemImage: "exclamationmark.triangle")
                        .font(.caption)
                        .foregroundStyle(GopherForgeTheme.warning)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }

                if let result = model.result {
                    LessonVerdictView(
                        result: result,
                        solution: lesson.idiomaticSolution,
                        onHelp: result.succeeded ? nil : { model.noteHintRead(); showsFailureHelp = true },
                        onSolutionShown: { model.noteSolutionRevealed() }
                    )
                }

                completion

                LessonReviewLinks(lessonID: lesson.id)

                if let guide {
                    Link(destination: guide.reference) {
                        Label("Go reference", systemImage: "book.closed")
                            .font(.caption)
                    }
                }

                // Only for what the course teaches. A challenge belongs to a
                // unit but is reached from Practice, and it has no next lesson
                // — offering one would walk somebody out of the drill they
                // chose into the middle of a unit, and saying "that is the last
                // lesson" would be a plain lie.
                if unit != nil, !lesson.isChallenge {
                    LessonNextStep(next: nextLesson, isFinished: model.isCompleted)
                }
            }
            .padding(16)
            .padding(.bottom, 80)
            .frame(maxWidth: 760)
            .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .transparentBottomScrollEdge()
        .accessibilityIdentifier("lesson.page")
        .navigationTitle(lesson.title)
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $showsFailureHelp) {
            if let result = model.result, !result.succeeded {
                LessonFailureSheet(
                    result: result,
                    hint: model.hint,
                    canRealize: model.canRealize,
                    tint: tint,
                    onRealize: realizeAndCheck
                )
            }
        }
        .alert("Could not open the workspace project", isPresented: $projectOpenFailed) {
            Button("OK", role: .cancel) {}
        }
        .confirmationDialog("Start a new attempt with the current starter?", isPresented: $confirmsDraftReset, titleVisibility: .visible) {
            Button("Reset this draft", role: .destructive) { model.resetDraft(); Task { await model.saveDraft() } }
        } message: {
            Text("Only this lesson’s draft is reset. Completion and test history are kept.")
        }
        .onDisappear { Task { await model.saveDraft() } }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active { Task { await model.saveDraft() } }
        }
        .onChange(of: showsPredictionAnswer) { _, shown in if shown { model.noteSolutionRevealed() } }
        .onAppear { progress.visitLesson(lesson.id) }
        .task {
            await model.loadProgress()
            await model.prewarm()
        }
        .toolbar {
            // Completion remains reachable while reading or editing a long lesson.
            ToolbarItem(placement: .topBarTrailing) {
                completionToggle
            }

            if lesson.requiresCompiler {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        check()
                    } label: {
                        if model.isChecking {
                            ProgressView()
                        } else {
                            Label("Check", systemImage: "checkmark.diamond")
                        }
                    }
                    .disabled(!model.canCheck)
                    .accessibilityIdentifier(AccessibilityID.lessonCheck)
                }
            }
        }
    }

    private var draftControls: some View {
        VStack(alignment: .leading, spacing: 10) {
            if model.draftRestored { Label("Your saved code is restored", systemImage: "arrow.counterclockwise").font(.caption) }
            if model.draftContentChanged {
                Text("This lesson’s starter or tests changed. Your earlier code is kept. Reset the draft only when you want the new starter.")
                    .font(.caption).foregroundStyle(GopherForgeTheme.warning)
            }
            if let error = model.draftSaveError {
                Text(error).font(.caption).foregroundStyle(.red)
                Button("Retry saving draft") { Task { await model.saveDraft() } }
            }
            if model.assistanceLevel == .solutionInserted {
                Text("A provided solution was inserted in this attempt. A passing compiler check still verifies the code, but does not establish an unaided solution.").font(.caption).foregroundStyle(.secondary)
            }
            HStack {
                if model.ownTextBeforeSolution != nil {
                    Button("Restore my code") { model.restoreOwnCode() }
                        .accessibilityIdentifier("lesson.restoreOwnCode")
                }
                Spacer()
                Button("Start again") { confirmsDraftReset = true }
                    .accessibilityIdentifier("lesson.resetDraft")
            }.font(.caption)
        }
        .accessibilityIdentifier("lesson.draftStatus")
    }

    // MARK: - Finishing

    /// Whether this is done, and — only for lessons with nothing to run — the
    /// way to say so. A compile lesson is marked when Check passes. Next skips
    /// without recording a pass.
    @ViewBuilder
    private var completion: some View {
        if model.isCompleted {
            finishedCard
        } else {
            unfinishedCard
        }
    }

    private var finishedCard: some View {
        VStack(alignment: .leading, spacing: 6) {
            Label(
                model.isCompilerVerified ? "The compiler passed this" : "Marked done by you",
                systemImage: model.isCompilerVerified
                    ? "checkmark.seal.fill"
                    : "checkmark.circle.fill"
            )
            .font(.callout.weight(.semibold))
            .foregroundStyle(model.isCompilerVerified ? Color.green : GopherForgeTheme.accent)

            if !model.isCompilerVerified, lesson.isJudgedByCompiler {
                Text("The hidden test has not run. Press Check to have it judged, "
                    + "or use the tick in the toolbar to take this back.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .background(
            (model.isCompilerVerified ? Color.green : GopherForgeTheme.accentSolid).opacity(0.12),
            in: RoundedRectangle(cornerRadius: 14, style: .continuous)
        )
        // One element, so the identifier belongs to the card rather than
        // being inherited by every label inside it — which made a search
        // for it ambiguous, and made the card three things to VoiceOver.
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier(AccessibilityID.lessonCompleted)
    }

    @ViewBuilder
    private var unfinishedCard: some View {
        if lesson.isJudgedByCompiler {
            VStack(alignment: .leading, spacing: 10) {
                Text("Run the hidden tests")
                    .font(.callout.weight(.semibold))
                Text("The first check prepares the compiler and can take up to a minute. "
                    + "It starts on the first tap and marks the lesson complete "
                    + "automatically when every test passes.")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)

                Button(action: check) {
                    HStack(spacing: 8) {
                        if model.isChecking {
                            ProgressView()
                                .controlSize(.small)
                        } else {
                            Image(systemName: "checkmark.diamond")
                        }
                        Text(model.isChecking ? "Checking…" : "Check")
                    }
                    .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .disabled(!model.canCheck)
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(.background.secondary, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        } else {
            // Nothing to run, so the learner's word is the only signal there is
            // and the button carries the page.
            Button(action: markDone) {
                Label("Mark this lesson done", systemImage: "checkmark.circle")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
        }
    }

    /// Done or not, in one tap, from anywhere on the page.
    ///
    /// Labelled rather than a bare circle: an unnamed glyph in a toolbar is a
    /// decoration until you press it and find out.
    @ViewBuilder
    private var completionToggle: some View {
        if model.isCompleted, model.isCompilerVerified {
            Image(systemName: "checkmark.seal.fill")
                .foregroundStyle(.green)
                .accessibilityLabel("Passed the compiler")
                .accessibilityIdentifier(AccessibilityID.lessonVerified)
        } else if model.isCompleted {
            Button {
                Task {
                    await model.clearCompletion()
                    await progress.refresh()
                }
            } label: {
                Label("Done", systemImage: "checkmark.circle.fill")
            }
            .accessibilityLabel("Marked done. Tap to undo.")
            .accessibilityIdentifier(AccessibilityID.lessonUncomplete)
        } else if model.canSelfReport {
            Button(action: markDone) {
                Label("Mark done", systemImage: "circle")
            }
            .accessibilityLabel("Mark as completed")
            .accessibilityIdentifier(AccessibilityID.lessonComplete)
        }
    }

    private func markDone() {
        Task {
            await model.markCompleted()
            await progress.refresh()
        }
    }

    private func check() {
        Task {
            await model.check()
            if model.result?.succeeded == false {
                model.noteHintRead()
                showsFailureHelp = true
            }
            // The course is showing this lesson's state too, and a pass it
            // never hears about is a tick nobody sees.
            await progress.refresh()
        }
    }

    private func realizeAndCheck() {
        showsFailureHelp = false
        Task {
            await model.realizeAndCheck()
            await progress.refresh()
            // Catalogued answers are compiler-gated. If one ever regresses,
            // keep the failure visible with its real diagnostics instead of
            // returning to an unexplained red count.
            if model.result?.succeeded == false {
                model.noteHintRead()
                showsFailureHelp = true
            }
        }
    }

    // MARK: - The task

    @ViewBuilder
    private var taskSection: some View {
        switch lesson.task {
        case .reading:
            EmptyView()
        case let .guidedTyping(target):
            LessonSection(title: "Worked syntax example", systemImage: "keyboard", tint: tint) {
                CodeBlock(title: "", code: target)
            }
        case let .fillGaps(template, blanks):
            LessonSection(title: "Fill the gaps", systemImage: "square.dashed", tint: tint) {
                VStack(alignment: .leading, spacing: 8) {
                    CodeBlock(title: "", code: template)
                    Text("Missing: \(blanks.joined(separator: ", "))")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        case let .predict(source, question, answer):
            LessonSection(title: "Predict the output", systemImage: "questionmark.circle", tint: tint) {
                VStack(alignment: .leading, spacing: 10) {
                    CodeBlock(title: "", code: source)
                    Text(LearningProse.inline(question)).font(.callout.weight(.medium))
                    DisclosureGroup("Show the answer", isExpanded: $showsPredictionAnswer) {
                        LearningProse(text: answer)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.top, 4)
                    }
                    .tint(tint)
                }
            }
        case .compile:
            LessonSection(title: lesson.testExercise == nil ? "Edit until the hidden test passes" : "Write the test", systemImage: "hammer", tint: tint) {
                LessonEditorCard(
                    text: $model.editorText,
                    fileName: lesson.editorFile,
                    canCheck: model.canCheck,
                    isChecking: model.isChecking,
                    onCheck: check
                )
                if let exercise = lesson.testExercise {
                    DisclosureGroup("Read main.go") {
                        CodeBlock(title: "main.go", code: exercise.implementation)
                    }
                }
                if let publicTest = lesson.publicTest {
                    Button("Open lab in workspace", systemImage: "hammer") {
                        openProject(source: model.editorText, simulator: false)
                    }
                    DisclosureGroup("Read practice_test.go") {
                        CodeBlock(title: "practice_test.go", code: publicTest)
                    }
                }
            }
        }
    }

    private func droneSource(in reading: ReadingLesson) -> String? {
        guard lesson.id.hasPrefix("drones.") else { return nil }
        return reading.sections.first { section in
            section.language == "go" && section.code?.hasPrefix("package main\n") == true &&
                section.code?.contains("func main()") == true && section.code?.contains("\"gopherforge.app/drone\"") == true
        }?.code
    }

    private func openProject(source: String, simulator: Bool) {
        guard !openingProject else { return }
        openingProject = true
        var files = ["main.go": source, "go.mod": GoLanguage.module("lesson")]
        if simulator {
            let drone = ProjectTemplate.droneFlight.project(named: lesson.title)
            files.merge(drone.files.filter { $0.key == "go.mod" || $0.key.hasPrefix("vendor/") }) { _, bundled in bundled }
        }
        if let publicTest = lesson.publicTest { files["practice_test.go"] = publicTest }
        let starter = GopherForgeProject(name: lesson.title, files: files, entryFile: "main.go", provenance: .lesson(id: lesson.id))
        Task {
            defer { openingProject = false }
            if await workspace.openLessonProject(starter) { navigation.section = .build }
            else { projectOpenFailed = true }
        }
    }
}

/// What the toolchain said, and only then the idiomatic answer.
struct LessonVerdictView: View {
    let result: CompilationResult
    let solution: String?
    let onHelp: (() -> Void)?
    var onSolutionShown: () -> Void = {}
    @State private var referenceExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 6) {
                Image(systemName: result.succeeded ? "checkmark.seal.fill" : "xmark.octagon.fill")
                    .foregroundStyle(GopherForgeTheme.statusColor(succeeded: result.succeeded))
                Text(result.detail).font(.callout.weight(.medium))
            }

            ForEach(result.diagnostics) { diagnostic in
                Text(diagnostic.rendered)
                    .font(.caption.monospaced())
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            ForEach(result.tests.filter { $0.outcome == .failed }) { test in
                VStack(alignment: .leading, spacing: 4) {
                    Label(test.name, systemImage: "xmark.circle.fill")
                        .font(.caption.monospaced().weight(.semibold))
                        .foregroundStyle(.red)
                    Text(test.output.isEmpty ? "The test failed without an additional message." : test.output)
                        .font(.caption.monospaced())
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
            }

            if !result.succeeded, result.tests.isEmpty, result.diagnostics.isEmpty,
               !result.stderr.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text(result.stderr)
                    .font(.caption.monospaced())
                    .foregroundStyle(.secondary)
                    .textSelection(.enabled)
            }

            if let onHelp {
                Button(action: onHelp) {
                    Label("Hint and solution", systemImage: "lightbulb")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .accessibilityIdentifier(AccessibilityID.lessonFailureHelp)
            }

            if result.succeeded, let solution {
                DisclosureGroup("Compare a reference answer", isExpanded: $referenceExpanded) {
                    CodeBlock(title: "How Go would usually write it", code: solution)
                }
                .onChange(of: referenceExpanded) { _, expanded in if expanded { onSolutionShown() } }
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            GopherForgeTheme.statusColor(succeeded: result.succeeded).opacity(0.10),
            in: RoundedRectangle(cornerRadius: 14, style: .continuous)
        )
    }
}

/// Downloaded educational code remains fully inspectable and editable. A
/// changed test is an experiment, and cannot award an official course pass.
private struct LessonCheckExperimentView: View {
    let lesson: Lesson
    @State private var source: String
    @State private var tests: String
    @State private var selectedFile = 0
    @State private var isRunning = false
    @State private var result: String?
    init(lesson: Lesson, source: String) {
        self.lesson = lesson
        _source = State(initialValue: source)
        if case let .compile(_, hiddenTest) = lesson.task { _tests = State(initialValue: hiddenTest) }
        else { _tests = State(initialValue: "") }
    }
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Inspect the complete lesson check and try an editable copy. Experimental tests do not record course completion.")
                .font(.caption).foregroundStyle(.secondary)
            Picker("Source file", selection: $selectedFile) { Text("main.go").tag(0); Text("lesson_test.go").tag(1) }.pickerStyle(.segmented)
            TextEditor(text: selectedFile == 0 ? $source : $tests)
                .font(.system(.caption, design: .monospaced)).autocorrectionDisabled().textInputAutocapitalization(.never)
                .disabled(isRunning).accessibilityIdentifier("lesson.verificationEditor")
            Button(isRunning ? "Running…" : "Run experimental tests") {
                isRunning = true
                let snapshot = GoSourceSnapshot(files: ["go.mod": GoLanguage.module("lesson"), "main.go": source, "lesson_test.go": tests],
                    packagePattern: ".", entryFile: "main.go", workspaceReuseKey: "lesson.experiment.\(lesson.id)")
                Task {
                    let outcome = await WasmGoCompiler().test(project: snapshot)
                    result = outcome.detail + "\n" + outcome.stdout + "\n" + outcome.stderr
                    isRunning = false
                }
            }.buttonStyle(.bordered).disabled(isRunning)
            if let result { ScrollView { Text(result).font(.system(.caption, design: .monospaced)).textSelection(.enabled) }.frame(maxHeight: 180) }
        }.padding().navigationTitle("Verification source").navigationBarTitleDisplayMode(.inline)
    }
}
