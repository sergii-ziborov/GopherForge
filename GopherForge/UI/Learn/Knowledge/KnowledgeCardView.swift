import SwiftUI

/// One side of a card: the question, or the answer and why.
///
/// Native text throughout. Code is the editor's own highlighting, selectable,
/// and read by VoiceOver as code; nothing here is an image of text.
struct KnowledgeCardFace: View {
    let card: KnowledgeCard
    let isBack: Bool
    let deckTitle: String
    var onMore: () -> Void = {}
    /// Where the code block sits in the card's coordinate space, so a drag
    /// that starts on code scrolls the code instead of rating the card.
    var onCodeFrame: (CGRect) -> Void = { _ in }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            header
            if isBack { back } else { front }
            Spacer(minLength: 0)
        }
        .padding(20)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private var header: some View {
        HStack(spacing: 8) {
            Label(card.kind.label, systemImage: card.kind.symbol)
                .font(.caption.weight(.semibold))
                .padding(.horizontal, 8).padding(.vertical, 4)
                .background(GopherForgeTheme.accentWash(0.16), in: Capsule())
            Text(deckTitle).font(.caption).foregroundStyle(.secondary).lineLimit(1)
            Spacer()
            Text(isBack ? "Answer" : "Question")
                .font(.caption2.weight(.semibold)).textCase(.uppercase).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }

    private var front: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(card.title).font(.footnote.weight(.semibold)).foregroundStyle(.secondary)
            Text(KnowledgeText.inline(card.front.prompt))
                .font(.title3.weight(.semibold))
                .fixedSize(horizontal: false, vertical: true)
            if let code = card.front.code {
                GoCodeText(code: code, fontSize: 15)
                    .padding(12)
                    .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 12))
                    .accessibilityLabel("Code")
                    .accessibilityValue(code)
                    .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(KnowledgeCardFace.space)) } action: { onCodeFrame($0) }
            }
            if let note = card.versionNote {
                Label(note, systemImage: "number").font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    static let space = "knowledgeCard"

    private var back: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(KnowledgeText.inline(card.back.answer))
                .font(.title2.weight(.bold))
                .foregroundStyle(GopherForgeTheme.accent)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("knowledge.card.answer")
            Text(KnowledgeText.inline(card.back.why))
                .font(.body)
                .fixedSize(horizontal: false, vertical: true)
            if let diagram = card.back.diagram {
                KnowledgeDiagramView(diagram: diagram, compact: true)
                    .padding(10)
                    .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 12))
            }
            if card.back.fix != nil || !card.references.isEmpty {
                Button(action: onMore) {
                    Label(card.back.fix != nil ? "Fix and sources" : "Sources", systemImage: "text.book.closed")
                        .font(.callout.weight(.semibold))
                }
                .buttonStyle(.borderless)
                .accessibilityIdentifier("knowledge.card.more")
            }
        }
    }
}

/// The longer part of an answer, on a sheet that scrolls: the fix, the
/// version it applies to, sources, and the cards it contrasts with.
struct KnowledgeCardDetailSheet: View {
    let card: KnowledgeCard
    let onOpenLesson: (String) -> Void
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    Text(card.title).font(.title3.bold())
                    Text(KnowledgeText.inline(card.back.why)).font(.body)
                    if let fix = card.back.fix {
                        section("Fix") { Text(KnowledgeText.inline(fix)).font(.body) }
                    }
                    if let diagram = card.back.diagram {
                        section("State") { KnowledgeDiagramView(diagram: diagram) }
                    }
                    if let note = card.versionNote {
                        section("Version") { Text(note).font(.callout) }
                    }
                    section("Lessons") {
                        ForEach([card.primaryLessonId] + card.relatedLessonIds, id: \.self) { id in
                            Button {
                                dismiss()
                                onOpenLesson(id)
                            } label: {
                                Label(GoCourseCatalog.lesson(id: id)?.title ?? id, systemImage: "book")
                            }
                        }
                    }
                    section("Official sources") {
                        ForEach(card.references, id: \.self) { reference in
                            if let url = URL(string: reference) {
                                Link(reference.replacingOccurrences(of: "https://", with: ""), destination: url)
                                    .font(.callout)
                            }
                        }
                    }
                    section("How this was checked") {
                        Text(KnowledgeVerificationText.describe(card)).font(.footnote).foregroundStyle(.secondary)
                    }
                }
                .padding(20)
                .frame(maxWidth: 680, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .navigationTitle(card.kind.label)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
        }
    }

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.caption.weight(.semibold)).textCase(.uppercase).foregroundStyle(.secondary)
            content()
        }
    }
}

/// Plain words for what a fixture proved, kept apart from what the app ran.
enum KnowledgeVerificationText {
    static func describe(_ card: KnowledgeCard) -> String {
        let toolchain = "Go \(card.moduleGo) language version"
        switch card.verification {
        case "PASS_NATIVE": return "A complete program with this behavior ran on the native Go toolchain (\(toolchain))."
        case "EXPECTED_COMPILE_FAILURE": return "A complete program was rejected by the compiler for exactly this reason (\(toolchain))."
        case "EXPECTED_RUNTIME_PANIC": return "A complete program panicked as described (\(toolchain))."
        case "EXPECTED_RACE_REPORT": return "The race detector reported this race on a native build. The app cannot run the race detector."
        default: return card.explainReason.map { "Explained rather than run: \($0)" } ?? "Explained rather than run."
        }
    }
}
