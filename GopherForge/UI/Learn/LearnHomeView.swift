import SwiftUI

/// The course as a path: where you are, what is next, and the practice that
/// hangs off it.
///
/// It used to be a `List` — a section of links above seven grey rows. A list
/// answers "what is in this course". Someone opening the app on a ninth
/// evening is asking "where was I", and that is a question a shape answers
/// faster than a paragraph.
struct LearnHomeView: View {
    /// Shared with every screen below, so a tick made three screens deep is
    /// visible on the way back out. It used to be a value handed down, which
    /// meant a lesson marked complete changed nothing anybody could see until
    /// the app was relaunched.
    @Environment(LearnProgress.self) private var progress
    @AppStorage("gopherforge.holidayOff") private var holidayOff = false
    @AppStorage(AppearanceMode.storageKey) private var appearance = AppearanceMode.system.rawValue
    @AppStorage(ThemePalette.storageKey) private var palette = ThemePalette.go.rawValue

    private var holiday: HolidayAppearance {
        if holidayOff { return .off }
        switch ThemePalette.stored(palette) {
        case .firstSnow: return .snow
        case .newYearNight: return .night
        default: return .calendar
        }
    }

    private var followsSystem: Bool {
        appearance == AppearanceMode.system.rawValue && palette == ThemePalette.go.rawValue
    }

    @AppStorage("learning.lastArea.v1") private var learningTab = 0
    @State private var downloads = CourseDownloadsModel.shared
    @State private var openedScreen: LaunchOptions.Screen?
    /// Held by identifier rather than by value: a `Lesson` carries its starter
    /// source and its hidden test, and a navigation destination wants
    /// something small and hashable to key on.
    @State private var openedLessonID: String?

    private var completed: Set<String> { progress.completed }
    private var stats: LearnerStats { progress.stats }
    private var mastery: [ConceptMastery] { progress.mastery }

    /// The Go path. Dedicated courses (Gin, blockchain, security, game
    /// development) have their own paths below it.
    private var units: [CourseUnit] { GoCourseCatalog.units.filter { CourseMembership.courseID(forUnit: $0.id) == "go" } }

    private var teachingLessons: [Lesson] {
        units.flatMap(\.teachingLessons)
    }

    private var doneCount: Int {
        teachingLessons.count { completed.contains($0.id) }
    }

    /// Return to the last opened lesson, including material outside the first
    /// unfinished unit and in a dedicated course. New learners start at the
    /// first unfinished lesson.
    private var resumeInThisCourse: Lesson? {
        guard let lesson = progress.resumeLesson,
              GoCourseCatalog.units.contains(where: { unit in
                  !CourseMembership.devopsUnits.contains(unit.id) && unit.teachingLessons.contains { $0.id == lesson.id }
              })
        else { return nil }
        return lesson
    }

    private var nextLesson: Lesson? {
        resumeInThisCourse ?? teachingLessons.first { !completed.contains($0.id) } ?? teachingLessons.first
    }

    /// The unit the path marks as "you are here".
    private var nextUnitID: String? {
        units.first { unit in
            unit.teachingLessons.contains { !completed.contains($0.id) }
        }?.id
    }

    var body: some View {
        let _ = downloads.revision
        VStack(spacing: 0) {
            Picker("Learning area", selection: $learningTab) {
                Text("Course").tag(0)
                Text("Interview").tag(1)
                Text("DevOps").tag(2)
            }
            .pickerStyle(.segmented)
            .padding(.horizontal, 18).padding(.vertical, 8)
            .accessibilityIdentifier("learn.area")
            NavigationLink { CourseDownloadsView() } label: {
                Label("Course downloads", systemImage: "arrow.down.circle").font(.callout.weight(.semibold))
            }.padding(.vertical, 6).accessibilityIdentifier("learn.downloads")
            NavigationLink { LearningShareView() } label: {
                Label("Share progress", systemImage: "square.and.arrow.up").font(.caption)
            }.padding(.bottom, 6).accessibilityIdentifier("learn.shareProgress")
            if learningTab == 2 { DevOpsHomeView() }
            else if learningTab == 1 {
                if downloads.library.isInstalled("interview") {
                    InterviewPrepView()
                } else {
                    VStack(spacing: 0) {
                        InterviewCardsEntry()
                            .padding(.horizontal, 18).padding(.top, 8)
                            .frame(maxWidth: 760)
                        CourseDownloadPrompt(courseID: "interview")
                    }
                }
            } else if units.isEmpty { withoutGoCourse } else { course }
        }
        .overlay { HolidaySnowfall(appearance: holiday, baseIsAutomatic: followsSystem) }
        .toolbar(.hidden, for: .navigationBar)
        .onAppear {
            // An explicit lesson/tool deep link takes precedence over the last tab.
            if LaunchOptions.initialLessonID != nil || LaunchOptions.initialScreen != nil {
                learningTab = 0
            }
        }
    }

    private var course: some View {
        ScrollView {
            // Plain, so the unit rail below can be plain too. Laziness here
            // bought nothing — this stack has five children — and it cost the
            // rail its own: a lazy stack inside a lazy stack builds every row
            // to report a size, then pays to negotiate that size again. See
            // `CourseJourneyView`.
            VStack(spacing: 26) {
                HolidayLights(appearance: holiday, baseIsAutomatic: followsSystem)
                CourseHeroCard(
                    doneCount: doneCount,
                    totalCount: teachingLessons.count,
                    unitCount: units.count,
                    verifiedCount: progress.compilerVerified.count,
                    isFinished: doneCount == teachingLessons.count && !teachingLessons.isEmpty,
                    resumeTitle: resumeInThisCourse?.title,
                    onContinue: { openedLessonID = nextLesson?.id }
                )

                LearnToolRow(
                    mistakesCount: progress.pendingMistakeConcepts.count,
                    badgesEarned: AchievementCatalog.earnedLevelCount(by: stats),
                    badgesTotal: AchievementCatalog.totalLevelCount,
                    stats: stats
                )

                NavigationLink { PracticeLibraryView() } label: {
                    Label("Practice · code, predictions and labs", systemImage: "pencil.and.outline")
                        .font(.callout.weight(.semibold))
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(16)
                        .background(.background.secondary, in: RoundedRectangle(cornerRadius: 18))
                }
                .accessibilityIdentifier("learn.practiceLibrary")

                // Practice & Review follows the course shortcuts rather than
                // preceding them: the shortcuts are one row, and the newest
                // courses have to stay on the first screen.
                DedicatedCourseChips()

                PracticeReviewSection()

                unitPath

                DedicatedCoursesList()

                if !weakest.isEmpty {
                    WeakestConceptsCard(concepts: weakest)
                }

                CoursePathLegend()
            }
            .padding(.horizontal, 18)
            .padding(.vertical, 20)
            .frame(maxWidth: 760)
            .frame(maxWidth: .infinity)
        }
        .navigationDestination(item: $openedLessonID) { lessonID in
            if let lesson = GoCourseCatalog.lesson(id: lessonID) {
                LessonDetailView(lesson: lesson)
            }
        }
        .navigationDestination(item: $openedScreen) { screen in
            switch screen {
            case .lab: ConcurrencyLabView()
            case .review: ReviewView()
            case .drills:
                PracticeHomeView()
            case .achievements: AchievementsView(stats: stats)
            case .examples: ExampleLibraryView()
            // Packages live on the Projects side; opening Learn at one would
            // put a screen under a tab it does not belong to.
            case .packages: EmptyView()
            }
        }
        .task {
            await progress.refresh()
            openedScreen = LaunchOptions.initialScreen
            openedLessonID = LaunchOptions.initialLessonID
        }
    }

    // MARK: - The path

    private var unitPath: some View {
        // Built here rather than inside the path's `GeometryReader`. A
        // `GeometryReader` evaluates its content during layout, outside the
        // scope SwiftUI wraps around `body` to observe what it read — so
        // progress read in there is read without registering a dependency, and
        // the screen keeps the state it was built with.
        let items = units.enumerated().map { _, unit in
            CoursePathItem(
                id: unit.id,
                title: unit.title,
                subtitle: unit.summary,
                badge: badge(for: unit),
                symbol: CourseUnitStyle.symbol(for: unit.id),
                state: state(for: unit),
                tint: CourseUnitStyle.tint(for: unit.id),
                accessibilityIdentifier: AccessibilityID.unit(unit.id),
                accessibilityValue: state(for: unit).spoken
            )
        }

        return VStack(alignment: .leading, spacing: 10) {
            Text("The course")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)

            CourseJourneyView(items: items) { item in
                if let unit = GoCourseCatalog.unit(id: item.id) {
                    UnitDetailView(unit: unit)
                }
            }
        }
    }

    /// The Go course's card, with the dedicated courses still reachable: each
    /// one downloads and opens on its own.
    private var withoutGoCourse: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                DedicatedCourseChips()
                if let go = downloads.library.catalog.first(where: { $0.id == "go" }) {
                    CourseDownloadCard(course: go)
                }
                Text("Download once, then study offline. Lessons never download on their own.")
                    .font(.footnote).foregroundStyle(.secondary)
                DedicatedCoursesList()
            }
            .padding(.horizontal, 18)
            .padding(.vertical, 20)
            .frame(maxWidth: 760)
            .frame(maxWidth: .infinity)
        }
    }

    private func state(for unit: CourseUnit) -> CoursePathState {
        CoursePathState.of(unit, next: nextUnitID, progress: progress)
    }

    private func badge(for unit: CourseUnit) -> String {
        CoursePathState.badge(for: unit, completed: completed)
    }

    // MARK: - Recording

    /// A finished drill is evidence like any other: it feeds the badges, and
    /// its wrong connections feed the same review queue a failed compile does.
    private func record(_ result: MatchingDrillResult) {
        Task { await progress.record(result) }
    }

    /// A quiz is evidence like any other: it feeds the badges, and its wrong
    /// answers feed the same review queue a failed compile does.
    private func record(_ result: QuizResult) {
        Task { await progress.record(result) }
    }

    private var weakest: [ConceptMastery] {
        mastery.sorted { $0.strength < $1.strength }.prefix(5).map { $0 }
    }
}

extension CoursePathState {
    @MainActor
    static func of(_ unit: CourseUnit, next: String?, progress: LearnProgress) -> CoursePathState {
        let lessons = unit.teachingLessons
        guard !lessons.isEmpty else { return .upcoming }
        if lessons.allSatisfy({ progress.completed.contains($0.id) }) {
            return lessons.allSatisfy { progress.isCompilerVerified($0.id) } ? .verified : .done
        }
        return unit.id == next ? .next : .upcoming
    }

    static func badge(for unit: CourseUnit, completed: Set<String>) -> String {
        let lessons = unit.teachingLessons
        return "\(lessons.count { completed.contains($0.id) }) / \(lessons.count) lessons"
    }
}

/// The dedicated courses below the Go path, and in place of it when the Go
/// course is not downloaded.
struct DedicatedCoursesList: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("Dedicated courses")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)
            ForEach(CourseMembership.specialized, id: \.id) { course in
                DedicatedCourseSection(course: course)
            }
        }
    }
}

/// Every dedicated course in one row near the top of Learn, the new ones
/// marked, so a course added in an update is seen without scrolling past
/// the Go path.
struct DedicatedCourseChips: View {
    /// Courses this version adds.
    static let new: Set<String> = ["kubernetes", "drones"]
    @State private var downloads = CourseDownloadsModel.shared

    var body: some View {
        let _ = downloads.revision
        VStack(alignment: .leading, spacing: 8) {
            Text("Jump to a course")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)
            ScrollView(.horizontal) {
                HStack(spacing: 8) {
                    let specialized = CourseMembership.specialized
                    ForEach(specialized.filter { Self.new.contains($0.id) } + specialized.filter { !Self.new.contains($0.id) }, id: \.id) { course in
                        chip(course, title: downloads.library.catalog.first { $0.id == course.id }?.title ?? course.id.capitalized)
                    }
                }
                .padding(.vertical, 2)
            }
            .scrollIndicators(.hidden)
        }
    }

    private func chip(_ course: CourseMembership.Course, title: String) -> some View {
        let id = course.id
        let tint = CourseDownloadCard.tint(id)
        return NavigationLink {
            DeferredCourseDestination { DedicatedCourseDetailView(course: course, title: title) }
        } label: {
            HStack(spacing: 6) {
                Image(systemName: CourseDownloadCard.symbol(id)).foregroundStyle(tint)
                Text(title).font(.subheadline.weight(.semibold)).lineLimit(1)
                if Self.new.contains(id) {
                    Text("New")
                        .font(.caption2.weight(.bold))
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(tint, in: Capsule())
                        .foregroundStyle(.white)
                } else if downloads.library.isInstalled(id) {
                    Image(systemName: "checkmark.circle.fill").font(.caption).foregroundStyle(.secondary)
                }
            }
            .padding(.horizontal, 12).padding(.vertical, 8)
            .background(tint.opacity(0.12), in: Capsule())
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("learn.chip.\(id)")
    }
}

private struct DedicatedCourseDetailView: View {
    let course: CourseMembership.Course
    let title: String

    var body: some View {
        ScrollView {
            DedicatedCourseSection(course: course, showsTitle: false)
                .padding(.horizontal, 18)
                .padding(.vertical, 20)
                .frame(maxWidth: 760)
                .frame(maxWidth: .infinity)
        }
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(.visible, for: .navigationBar)
    }
}

/// One dedicated course: its path once its units are on the device, its
/// download card until then. A unit still carried by an older Go download
/// stays reachable with the card beside it.
///
/// Its own view with its own observation of the downloads model, like the
/// card: decided inside a parent's ForEach, a finished download updated the
/// card to "Offline" while the section kept showing the card instead of the
/// path, and nothing could be opened.
private struct DedicatedCourseSection: View {
    @Environment(LearnProgress.self) private var progress
    @State private var downloads = CourseDownloadsModel.shared
    let course: CourseMembership.Course
    var showsTitle = true

    var body: some View {
        let _ = downloads.revision
        let units = course.units.compactMap { GoCourseCatalog.unit(id: $0) }
        let descriptor = downloads.library.catalog.first { $0.id == course.id }
        let next = units.first { unit in unit.teachingLessons.contains { !progress.completed.contains($0.id) } }?.id
        VStack(alignment: .leading, spacing: 10) {
            if !units.isEmpty {
                if showsTitle {
                    Text(descriptor?.title ?? units[0].title).font(.headline)
                }
                CourseJourneyView(items: units.map { item(for: $0, next: next) }) { item in
                    if let unit = GoCourseCatalog.unit(id: item.id) {
                        UnitDetailView(unit: unit)
                    }
                }
            }
            if let descriptor, !downloads.library.isInstalled(course.id) {
                CourseDownloadCard(course: descriptor)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("learn.dedicated.\(course.id)")
    }

    private func item(for unit: CourseUnit, next: String?) -> CoursePathItem {
        let state = CoursePathState.of(unit, next: next, progress: progress)
        return CoursePathItem(
            id: unit.id,
            title: unit.title,
            subtitle: unit.summary,
            badge: CoursePathState.badge(for: unit, completed: progress.completed),
            symbol: CourseUnitStyle.symbol(for: unit.id),
            state: state,
            tint: CourseUnitStyle.tint(for: unit.id),
            accessibilityIdentifier: AccessibilityID.unit(unit.id),
            accessibilityValue: state.spoken
        )
    }
}

/// The five concepts the learner is weakest at, kept where the course is
/// rather than behind another tap.
private struct WeakestConceptsCard: View {
    let concepts: [ConceptMastery]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Weakest concepts")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
                .textCase(.uppercase)

            ForEach(concepts) { concept in
                HStack(spacing: 12) {
                    Text(concept.conceptTag)
                        .font(.caption.monospaced())
                    Spacer(minLength: 8)
                    ProgressView(value: concept.strength)
                        .tint(GopherForgeTheme.accent)
                        .frame(width: 90)
                }
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.background.secondary, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }
}

/// What the marks on the path mean, said once rather than guessed at.
private struct CoursePathLegend: View {
    var body: some View {
        VStack(spacing: 10) {
            HStack(spacing: 16) {
                LegendMark(color: .green, symbol: "checkmark.seal.fill", text: "Compiler passed")
                LegendMark(color: GopherForgeTheme.gopherBlue, symbol: "checkmark", text: "Marked done")
                LegendMark(color: GopherForgeTheme.slate, symbol: "circle", text: "Not yet")
            }
            Text("Nothing is locked. The trail is where the course would start you, not a gate.")
                .font(.caption2)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
        .padding(14)
        .background(.background.secondary, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
    }
}

private struct LegendMark: View {
    let color: Color
    let symbol: String
    let text: String

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: symbol)
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(.white)
                .frame(width: 20, height: 20)
                .background(color, in: Circle())
            Text(text)
                .font(.caption2)
                .foregroundStyle(.secondary)
        }
    }
}
