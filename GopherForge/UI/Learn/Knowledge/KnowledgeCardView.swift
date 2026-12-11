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

    /// Header at the top, the question or answer in the middle, a quiet hint
    /// at the bottom. The session gives the face at least the card's height,
    /// so a short question sits centred instead of leaving a hole under it.
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            Spacer(minLength: 18)
            Group { if isBack { back } else { front } }
            Spacer(minLength: 18)
            footer
        }
        .padding(20)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Label(card.kind.label, systemImage: card.kind.symbol)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(GopherForgeTheme.accent)
                    .padding(.horizontal, 10).padding(.vertical, 5)
                    .background(GopherForgeTheme.accentWash(0.14), in: Capsule())
                Spacer(minLength: 8)
                Text(isBack ? "Answer" : "Question")
                    .font(.caption2.weight(.bold)).textCase(.uppercase).tracking(0.6)
                    .foregroundStyle(isBack ? Color.green : Color.secondary)
            }
            Text(deckTitle)
                .font(.caption).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }

    private var front: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(card.title).font(.subheadline.weight(.semibold)).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            Text(KnowledgeText.inline(card.front.prompt))
                .font(.title3.weight(.semibold))
                .fixedSize(horizontal: false, vertical: true)
            if let code = card.front.code {
                FittedCode(code: code)
                    .padding(.horizontal, 12).padding(.vertical, 12)
                    .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .accessibilityLabel("Code")
                    .accessibilityValue(code)
                    .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(KnowledgeCardFace.space)) } action: { onCodeFrame($0) }
            }
            if let note = card.versionNote {
                Label(note, systemImage: "number").font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    @ViewBuilder private var footer: some View {
        if !isBack {
            Label("Tap the card to see the answer", systemImage: "hand.tap")
                .font(.caption).foregroundStyle(.tertiary)
                .frame(maxWidth: .infinity)
                .accessibilityHidden(true)
        } else {
            Label("Swipe left for Again, right for Good", systemImage: "hand.draw")
                .font(.caption).foregroundStyle(.tertiary)
                .frame(maxWidth: .infinity)
                .accessibilityHidden(true)
        }
    }

    static let space = "knowledgeCard"

    private var back: some View {
        VStack(alignment: .leading, spacing: 14) {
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
                        .padding(.horizontal, 12).padding(.vertical, 7)
                        .background(GopherForgeTheme.accentWash(0.12), in: Capsule())
                }
                .buttonStyle(.borderless)
                .accessibilityIdentifier("knowledge.card.more")
            }
        }
    }
}

/// Card code at the largest size, between 15 and 12 points, at which its
/// longest line fits the card. Only lines too long even at 12 points scroll
/// sideways, so a short snippet is never cut off at the edge.
struct FittedCode: View {
    let code: String
    @State private var width: CGFloat = 0

    var body: some View {
        GoCodeText(code: code, fontSize: fontSize)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
    }

    private var fontSize: CGFloat {
        guard width > 0 else { return 14 }
        let columns = code.split(separator: "\n", omittingEmptySubsequences: false)
            .map { $0.replacingOccurrences(of: "\t", with: "    ").count }.max() ?? 1
        // The width of one monospaced column, per point of font size.
        let advance = ("0" as NSString).size(withAttributes: [.font: UIFont.monospacedSystemFont(ofSize: 100, weight: .regular)]).width / 100
        let fitting = (width - 10) / (CGFloat(max(columns, 1)) * advance)
        return min(15, max(12, fitting.rounded(.down)))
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
