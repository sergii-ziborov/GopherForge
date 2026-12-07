import Foundation

/// A Trace the Code round: a short real program, the state it moves through,
/// and checkpoints where the learner predicts what happens next.
///
/// This is an authored step-by-step model, labelled as one, not a debugger.
/// Every state shown comes from the scenario document, and the fixture beside
/// it proves the program really ends where the model says it does.
struct TraceScenario: Codable, Equatable, Identifiable, Sendable {
    struct Step: Codable, Equatable, Sendable {
        /// 1-based line in the input's code.
        let line: Int
        let note: String
        let state: [KnowledgeDiagram]
    }

    struct Option: Codable, Equatable, Identifiable, Sendable {
        let id: String
        let text: String
        /// Why this option is wrong, shown when it is chosen.
        let whyNot: String?
    }

    struct Token: Codable, Equatable, Identifiable, Sendable {
        let id: String
        let text: String
    }

    /// `before` must come before `after` in any valid ordering.
    struct Constraint: Codable, Equatable, Sendable {
        let before: String
        let after: String
        let reason: String
    }

    struct Checkpoint: Codable, Equatable, Identifiable, Sendable {
        let id: String
        /// Asked once the trace has shown this step (0-based).
        let afterStep: Int
        let prompt: String
        /// choice or order.
        let kind: String
        let options: [Option]?
        /// Every option that is a correct answer. Two ready select cases are
        /// both correct, and the model says so instead of picking one.
        let correct: [String]?
        let tokens: [Token]?
        let constraints: [Constraint]?
        let explanation: String
    }

    struct Input: Codable, Equatable, Identifiable, Sendable {
        let id: String
        let label: String
        /// Replaces the scenario's code for this input, when it differs.
        let code: [String]?
        let steps: [Step]
        let checkpoints: [Checkpoint]
    }

    let id: String
    let title: String
    let summary: String
    let cardIds: [String]
    let conceptId: String
    let primaryLessonId: String
    let relatedLessonIds: [String]?
    let code: [String]
    let inputs: [Input]
    /// A complete program for Run real Go, when it can run in the app.
    let program: String?

    func code(for input: Input) -> [String] { input.code ?? code }
}

/// Judges a checkpoint answer. Pure, so every rule has a test.
enum TraceJudge {
    enum Verdict: Equatable, Sendable {
        case correct
        case wrong(reason: String)
    }

    static func judge(choice optionID: String, at checkpoint: TraceScenario.Checkpoint) -> Verdict {
        if checkpoint.correct?.contains(optionID) == true { return .correct }
        let reason = checkpoint.options?.first { $0.id == optionID }?.whyNot
        return .wrong(reason: reason ?? "That is not what happens at this point.")
    }

    /// Any ordering that respects every constraint is correct. The author's
    /// own ordering has no special standing: a partial order has many valid
    /// linearizations, and rejecting one of them would teach a false rule.
    static func judge(order tokenIDs: [String], at checkpoint: TraceScenario.Checkpoint) -> Verdict {
        let expected = Set(checkpoint.tokens?.map(\.id) ?? [])
        guard Set(tokenIDs) == expected, tokenIDs.count == expected.count else {
            return .wrong(reason: "Place every event exactly once.")
        }
        let position = Dictionary(uniqueKeysWithValues: tokenIDs.enumerated().map { ($1, $0) })
        for rule in checkpoint.constraints ?? [] {
            guard let before = position[rule.before], let after = position[rule.after] else { continue }
            if before > after { return .wrong(reason: rule.reason) }
        }
        return .correct
    }
}

/// One finished trace, for the learner's history. Correctness is per
/// checkpoint and first attempt, so retries never inflate a score.
struct TraceResult: Codable, Equatable, Sendable {
    let scenarioID: String
    let inputID: String
    let completedAt: Date
    let checkpointIDs: [String]
    let firstTry: [String]
    let explore: Bool
}
