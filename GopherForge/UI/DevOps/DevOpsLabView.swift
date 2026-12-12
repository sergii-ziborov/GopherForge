import SwiftUI

/// A lab, or the free playground: a terminal first, with the lab's files and,
/// for guided labs, the task and its checks beside it on iPad or a tap away
/// on iPhone.
struct DevOpsLabView: View {
    @State private var session: DevOpsLabSession
    @State private var resetting = false
    @State private var showingFiles = false
    @State private var showingGuide = false
    @State private var sidebarPanel = SidebarPanel.guide
    @State private var editingScript = false
    @State private var hintsShown = 0
    @State private var showingSolution = false
    @State private var nextLab: DevOpsLab?
    @State private var progress = DevOpsLabProgress.shared
    @State private var downloads = CourseDownloadsModel.shared
    @AppStorage("devops.terminal.fontSize") private var fontSize = DevOpsTerminalStyle.defaultFontSize
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.dismiss) private var dismiss
    @Environment(AppNavigation.self) private var navigation

    private enum SidebarPanel: String, CaseIterable { case guide = "Lab", files = "Files" }


    init(lab: DevOpsLab) { _session = State(initialValue: DevOpsLabSession(lab: TerminalLabCatalog.bundled.enriched(lab))) }

    /// The lab to offer once this one is done.
    private var upNext: DevOpsLab? {
        TerminalLabCatalog.bundled.next(after: session.lab.id,
                                        packLabs: downloads.library.packages.flatMap(\.labs),
                                        done: progress.completed)
    }

    /// A lab with checks to pass.
    private var guided: Bool { !session.lab.checks.isEmpty }
    /// Any lab but the free playground has a task to show, checks or not:
    /// the cluster labs teach through their instructions alone.
    private var hasGuide: Bool { guided || session.lab.id != DevOpsHomeView.scratchpad.id }

    var body: some View {
        Group {
            if sizeClass == .regular {
                HStack(spacing: 0) {
                    sidebar.frame(width: 340)
                    Divider()
                    terminal
                }
            } else {
                VStack(spacing: 0) {
                    if hasGuide { taskBar }
                    terminal
                }
            }
        }
        .navigationDestination(isPresented: Binding(get: { nextLab != nil }, set: { if !$0 { nextLab = nil } })) {
            if let nextLab { DevOpsLabView(lab: nextLab) }
        }
        .navigationTitle(hasGuide ? session.lab.title : "Terminal")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(.hidden, for: .tabBar)
        .toolbarBackground(DevOpsTerminalStyle.background, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .toolbarColorScheme(.dark, for: .navigationBar)
        .toolbar { toolbar }
        .sheet(isPresented: $showingFiles) {
            NavigationStack {
                DevOpsFilesView(session: session, pushesEditor: true) { showingFiles = false }
                    .navigationTitle("Files")
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { showingFiles = false } } }
            }
            .presentationDetents([.medium, .large])
            .preferredColorScheme(.dark)
        }
        .sheet(isPresented: $showingGuide) {
            NavigationStack {
                guide { showingGuide = false }
                    .navigationTitle(session.lab.title)
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Done") { showingGuide = false } } }
            }
            .presentationDetents([.medium, .large])
            .preferredColorScheme(.dark)
        }
        // The terminal and everything it opens stay dark, as one workspace.
        .sheet(item: $session.editor) { request in
            NavigationStack { DevOpsFileEditor(session: session, request: request) }
                .preferredColorScheme(.dark)
        }
        .sheet(isPresented: $editingScript) {
            NavigationStack { DevOpsScriptEditor(session: session) }
                .preferredColorScheme(.dark)
        }
        .confirmationDialog(hasGuide ? "Reset this lab?" : "Reset the playground?", isPresented: $resetting, titleVisibility: .visible) {
            Button(hasGuide ? "Reset lab files" : "Reset playground files", role: .destructive) { session.reset() }
        } message: {
            Text(hasGuide
                ? "Only files in this lab return to their starting state. Your projects, other labs and course progress are kept."
                : "Every file, variable and function in the playground is removed. Your labs, projects and course progress are kept.")
        }
        .onChange(of: session.exitRequested) { _, exit in if exit { dismiss() } }
        .onAppear {
            navigation.tabBarHiders += 1
            session.start()
        }
        .onDisappear { navigation.tabBarHiders = max(0, navigation.tabBarHiders - 1); session.stop(); session.saveDraft() }
        .onChange(of: scenePhase) { _, phase in if phase != .active { session.stop(); session.saveDraft() } }
    }

    private var terminal: some View {
        VStack(spacing: 0) {
            if session.completedNow { completionBanner }
            if let message = session.status {
                Label(message, systemImage: "exclamationmark.triangle.fill")
                    .font(.footnote).foregroundStyle(.white)
                    .padding(10).frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.red.opacity(0.75))
            }
            DevOpsTerminalView(session: session)
        }
        .background(DevOpsTerminalStyle.background)
    }

    @ToolbarContentBuilder private var toolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .topBarTrailing) {
            if sizeClass != .regular {
                Button { showingFiles = true } label: { Label("Files", systemImage: "folder") }
                    .accessibilityIdentifier("devops.files")
            }
            Menu {
                Button("Clear screen", systemImage: "eraser") { session.clear() }
                Button("Commands", systemImage: "questionmark.circle") { Task { await session.perform("help") } }
                Section("Text size") {
                    Button("Larger", systemImage: "textformat.size.larger") { fontSize = min(fontSize + 1, 22) }
                    Button("Smaller", systemImage: "textformat.size.smaller") { fontSize = max(fontSize - 1, 10) }
                }
                Button(hasGuide ? "Reset lab…" : "Reset playground…", systemImage: "arrow.counterclockwise", role: .destructive) { resetting = true }
                    .disabled(session.isRunning)
            } label: { Label("More", systemImage: "ellipsis.circle") }
            .accessibilityIdentifier("devops.menu")
        }
    }

    /// Shown once every check passes: what is next.
    private var completionBanner: some View {
        HStack(spacing: 12) {
            Image(systemName: "checkmark.seal.fill").font(.title2).foregroundStyle(.green)
            VStack(alignment: .leading, spacing: 2) {
                Text("Lab complete").font(.subheadline.weight(.semibold)).foregroundStyle(DevOpsTerminalStyle.text)
                Text(upNext.map { "Next: " + $0.title } ?? "Every lab is done. The playground stays open for practice.")
                    .font(.caption).foregroundStyle(DevOpsTerminalStyle.dim).lineLimit(2)
            }
            Spacer(minLength: 0)
            if let next = upNext {
                Button("Next lab") { nextLab = next }
                    .buttonStyle(.borderedProminent).tint(.green)
                    .accessibilityIdentifier("devops.nextLab")
            }
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .background(Color.green.opacity(0.14))
        .environment(\.colorScheme, .dark)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("devops.complete")
    }

    /// The lab's goal and progress above the terminal on iPhone.
    private var taskBar: some View {
        let checks = session.checks
        let passed = checks.filter(\.passed).count
        let done = !checks.isEmpty && passed == checks.count
        return HStack(spacing: 12) {
            Button { showingGuide = true } label: {
                HStack(spacing: 10) {
                    Image(systemName: done ? "checkmark.seal.fill" : "list.bullet.clipboard")
                        .font(.title3)
                        .foregroundStyle(done ? .green : DevOpsTerminalStyle.path)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(session.lab.objective).font(.subheadline.weight(.semibold)).lineLimit(2)
                            .foregroundStyle(DevOpsTerminalStyle.text)
                        Text(checks.isEmpty ? "Tap for the steps · Lab guide" : "\(passed) of \(checks.count) check\(checks.count == 1 ? "" : "s") passed · Lab guide")
                            .font(.caption).foregroundStyle(DevOpsTerminalStyle.dim)
                            .accessibilityIdentifier("devops.checks")
                    }
                    .multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                }
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("devops.guide")
            Button { Task { await session.run() } } label: { Label("Run script", systemImage: "play.fill") }
                .labelStyle(.iconOnly)
                .buttonStyle(.borderedProminent)
                .disabled(session.isRunning || session.needsReset)
                .accessibilityIdentifier("devops.run")
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .background(DevOpsTerminalStyle.surface)
        .environment(\.colorScheme, .dark)
    }

    private var sidebar: some View {
        VStack(spacing: 0) {
            if hasGuide {
                Picker("Panel", selection: $sidebarPanel) {
                    ForEach(SidebarPanel.allCases, id: \.self) { Text($0.rawValue) }
                }
                .pickerStyle(.segmented)
                .padding(12)
            }
            if hasGuide && sidebarPanel == .guide {
                guide {}
            } else {
                DevOpsFilesView(session: session)
            }
        }
        .background(Color(.systemGroupedBackground))
        .environment(\.colorScheme, .dark)
    }

    /// The lab's task, its script and its checks.
    private func guide(onRun: @escaping () -> Void) -> some View {
        let checks = session.checks
        return List {
            Section("Goal") {
                Text(session.lab.objective).font(.headline)
                if session.lab.level != nil || session.lab.minutes != nil || progress.isDone(session.lab.id) {
                    LabMeta(lab: session.lab, done: progress.isDone(session.lab.id))
                }
                Text(session.lab.instructions).textSelection(.enabled)
            }
            if !session.suggestions.isEmpty {
                Section {
                    ForEach(session.suggestions, id: \.self) { command in
                        Button {
                            onRun()
                            session.suggest(command)
                        } label: {
                            Label(command, systemImage: "chevron.right.circle")
                                .font(.system(.callout, design: .monospaced))
                        }
                        .disabled(session.isRunning || session.needsReset)
                    }
                } header: { Text("Try first") } footer: {
                    Text("Tap a command to run it in the terminal, or type it yourself.")
                }
            }
            if let hints = session.lab.hints, !hints.isEmpty {
                Section {
                    ForEach(Array(hints.prefix(hintsShown).enumerated()), id: \.offset) { index, hint in
                        Label(hint, systemImage: "\(index + 1).circle")
                            .textSelection(.enabled)
                    }
                    if hintsShown < hints.count {
                        Button(hintsShown == 0 ? "Show a hint" : "Show another hint", systemImage: "lightbulb") {
                            withAnimation { hintsShown += 1 }
                        }
                        .accessibilityIdentifier("devops.hint")
                    }
                } header: { Text("Hints · \(hintsShown) of \(hints.count)") }
            }
            if let solution = session.lab.solution, !solution.isEmpty {
                Section {
                    if showingSolution {
                        Text(solution)
                            .font(.system(.footnote, design: .monospaced))
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .accessibilityIdentifier("devops.solution")
                        Button("Run the solution", systemImage: "play.fill") {
                            onRun()
                            Task { await session.run(script: solution) }
                        }
                        .disabled(session.isRunning || session.needsReset)
                    } else {
                        Button("Show the solution", systemImage: "eye") { withAnimation { showingSolution = true } }
                            .accessibilityIdentifier("devops.showSolution")
                    }
                } header: { Text("Solution") } footer: {
                    Text(showingSolution ? "Reading it is fine; typing it yourself is what makes it stick." : "Try the hints first. The solution is here when you are stuck.")
                }
            }
            if !session.source.isEmpty {
            Section {
                Text(session.source.isEmpty ? "# empty" : session.source)
                    .font(.system(.footnote, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("devops.source")
                Button("Run script", systemImage: "play.fill") { onRun(); Task { await session.run() } }
                    .disabled(session.isRunning || session.needsReset)
                    .accessibilityIdentifier(sizeClass == .regular ? "devops.run" : "devops.guide.run")
                // A sheet cannot present another, so on iPhone the editor is pushed.
                if sizeClass == .regular {
                    Button("Edit script", systemImage: "pencil") { editingScript = true }
                } else {
                    NavigationLink { DevOpsScriptEditor(session: session, pushed: true, onRun: onRun) } label: {
                        Label("Edit script", systemImage: "pencil")
                    }
                }
            } header: { Text("Script") } footer: {
                Text("Run sends the whole script to the terminal. You can also type each command yourself.")
            }
            }
            if !checks.isEmpty {
            Section {
                ForEach(Array(checks.enumerated()), id: \.offset) { _, check in
                    Label(check.description, systemImage: check.passed ? "checkmark.circle.fill" : "circle")
                        .foregroundStyle(check.passed ? .green : .secondary)
                }
            } header: {
                Text("Checks · \(checks.filter(\.passed).count) of \(checks.count) passed")
                    .accessibilityIdentifier(sizeClass == .regular ? "devops.checks" : "devops.guide.checks")
            } footer: {
                Text("Checks read the actual files in this lab after every command.")
            }
            }
            Section {
                Button("Reset lab…", systemImage: "arrow.counterclockwise", role: .destructive) { resetting = true }
                    .disabled(session.isRunning)
            }
        }
        .listStyle(.insetGrouped)
    }
}

/// Edits the guided lab's script, which Run executes as a whole.
private struct DevOpsScriptEditor: View {
    @Bindable var session: DevOpsLabSession
    var pushed = false
    /// Called before Save and run starts the script.
    var onRun: () -> Void = {}
    @Environment(\.dismiss) private var dismiss
    @State private var text = ""

    var body: some View {
        DevOpsTextEditor(text: $text)
            .navigationTitle("Lab script")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if !pushed {
                    ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") { session.source = text; dismiss() }
                }
                ToolbarItem(placement: .bottomBar) {
                    Button("Save and run", systemImage: "play.fill") {
                        session.source = text
                        dismiss()
                        onRun()
                        Task { await session.run() }
                    }
                }
            }
            .onAppear { text = session.source }
    }
}

/// Level, duration and done state of a lab, as small chips.
struct LabMeta: View {
    let lab: DevOpsLab
    var done = false

    var body: some View {
        HStack(spacing: 6) {
            if done { chip("Done", "checkmark", .green) }
            if let level = lab.level { chip(level, "chart.bar.fill", Self.tint(level)) }
            if let minutes = lab.minutes { chip("\(minutes) min", "clock", .secondary) }
        }
        .accessibilityElement(children: .combine)
    }

    static func tint(_ level: String) -> Color {
        switch level { case "Beginner": .teal; case "Advanced": .orange; default: .indigo }
    }

    private func chip(_ text: String, _ symbol: String, _ tint: Color) -> some View {
        Label(text, systemImage: symbol)
            .font(.caption2.weight(.semibold))
            .labelStyle(.titleAndIcon)
            .padding(.horizontal, 7).padding(.vertical, 3)
            .foregroundStyle(tint)
            .background(tint.opacity(0.14), in: Capsule())
    }
}
