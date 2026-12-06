import Foundation

/// One lesson: a thing to understand, a thing to do, and a way to know it worked.
///
/// The verification is a hidden test compiled and run by the same bundled
/// toolchain the Build side uses. A lesson never marks itself complete on a
/// text match; it passes when Go says it passes.
struct Lesson: Codable, Identifiable, Equatable, Sendable {
    /// What the learner is asked to do, and how the app decides they did it.
    enum Task: Codable, Equatable, Sendable {
        /// Worked examples and explanations, completed by the reader.
        case reading
        /// A worked syntax example, read and self-marked. No typing score.
        case guidedTyping(target: String)
        /// Fill the holes in an otherwise complete program.
        case fillGaps(template: String, blanks: [String])
        /// Write or repair code until a hidden test passes.
        case compile(starter: String, hiddenTest: String)
        /// Predict what a program does before running it.
        case predict(source: String, question: String, answer: String)
    }

    let id: String
    let title: String
    /// One sentence: what the learner will be able to do afterwards.
    let objective: String
    /// The explanation, written for someone who already programs and is
    /// carrying habits from another language.
    let explanation: String
    let conceptTags: [String]
    let task: Task
    /// The idiomatic answer, shown after the attempt rather than before it.
    let idiomaticSolution: String?
    /// If present, the editable source is a Go test. It must pass with the
    /// provided implementation and fail with each intentionally faulty one.
    var testExercise: TestExercise? = nil
    var publicTest: String? = nil

    struct TestExercise: Codable, Equatable, Sendable {
        struct Variant: Codable, Equatable, Sendable {
            let description: String
            let source: String
        }
        let implementation: String
        let testName: String
        let variants: [Variant]
    }

    var editorFile: String { testExercise == nil ? "main.go" : "learner_test.go" }

    /// A complete `main.go` that passes this lesson's hidden test.
    ///
    /// Held apart from `idiomaticSolution`, which is a fragment written to be
    /// read. This one is written to be compiled: `LessonSolutionGateTests`
    /// builds it against the hidden test and requires the test to pass, which
    /// is the only way to know a lesson is solvable at all.
    var verifiedSolution: String? { LessonSolutionCatalog.solution(for: id) }

    var requiresCompiler: Bool {
        if case .compile = task { return true }
        return false
    }

    var isReading: Bool { task == .reading }

    /// A predict lesson is a question with an answer rather than something to
    /// build, so it belongs with the drills and quizzes rather than in the
    /// middle of a unit's reading.
    var isChallenge: Bool {
        if case .predict = task { return true }
        return false
    }

    /// Whether the compiler is the one that judges this lesson.
    ///
    /// A compile lesson finishes when the hidden test passes. Ticking it by
    /// hand used to be offered as a shortcut and it made the tick meaningless:
    /// Next already skips, and a pass the compiler never saw is not a pass.
    var isJudgedByCompiler: Bool { requiresCompiler }

    /// Only lessons with nothing to run can be ticked by the learner.
    ///
    /// Compile lessons are marked when Check succeeds. Skip is Next, and it
    /// does not record a pass.
    var canSelfReport: Bool { !requiresCompiler }

    /// The snapshot Check and the prewarm share, so the hidden test and the
    /// standard library are compiled once per lesson rather than on every tap.
    func checkSnapshot(source: String, variant: TestExercise.Variant? = nil) -> GoSourceSnapshot? {
        guard case let .compile(_, hiddenTest) = task else { return nil }
        var files = ["go.mod": GoLanguage.module("lesson"), editorFile: source, "lesson_test.go": hiddenTest]
        if let testExercise { files["main.go"] = variant?.source ?? testExercise.implementation }
        if let publicTest { files["practice_test.go"] = publicTest }
        return GoSourceSnapshot(files: files, packagePattern: ".", entryFile: editorFile, workspaceReuseKey: "lesson.\(id)")
    }
}

/// A group of lessons that belong together.
struct CourseUnit: Codable, Identifiable, Equatable, Sendable {
    let id: String
    let title: String
    let summary: String
    /// Why this unit exists for someone who already knows another language.
    let translationNote: String
    let lessons: [Lesson]

    var conceptTags: Set<String> {
        Set(lessons.flatMap(\.conceptTags))
    }

    /// What the unit teaches: explanation and something to do.
    var teachingLessons: [Lesson] {
        lessons.filter { !$0.isChallenge }
    }

    /// Its question-and-answer challenges, gathered into Practice instead.
    var challenges: [Lesson] {
        lessons.filter(\.isChallenge)
    }
}
