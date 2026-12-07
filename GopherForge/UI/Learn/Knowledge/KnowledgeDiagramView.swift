import SwiftUI

/// Draws a `KnowledgeDiagram` with native shapes and text.
///
/// VoiceOver reads the diagram's `summary` as one element: a cell-by-cell
/// reading of a slice is noise, while "a and b share one array" is the point.
struct KnowledgeDiagramView: View {
    let diagram: KnowledgeDiagram
    var compact = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let caption = diagram.caption, !compact {
                Text(caption).font(.caption.weight(.semibold)).foregroundStyle(.secondary)
            }
            content
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(diagram.caption ?? "Diagram")
        .accessibilityValue(diagram.summary)
    }

    @ViewBuilder
    private var content: some View {
        switch diagram.kind {
        case "cells": cells
        case "table": table
        case "stack": list(numbered: false)
        case "sequence": list(numbered: true)
        case "queue": queue
        default: Text(diagram.summary).font(.footnote).foregroundStyle(.secondary)
        }
    }

    // MARK: - Cells and spans

    private let cellWidth: CGFloat = 44

    private var cells: some View {
        let items = diagram.cells ?? []
        return ScrollView(.horizontal, showsIndicators: false) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 0) {
                    ForEach(Array(items.enumerated()), id: \.offset) { _, cell in
                        VStack(spacing: 2) {
                            if let was = cell.was {
                                Text(was).font(.caption2.monospaced()).strikethrough().foregroundStyle(.secondary)
                            } else {
                                Text(" ").font(.caption2)
                            }
                            Text(cell.value)
                                .font(.callout.monospaced().weight(cell.highlight == true ? .bold : .regular))
                                .frame(width: cellWidth, height: 34)
                                .background(cell.highlight == true ? GopherForgeTheme.accentWash(0.28) : Color(.tertiarySystemBackground))
                                .overlay(Rectangle().strokeBorder(Color(.separator), lineWidth: 1))
                            if let label = cell.label {
                                Text(label).font(.caption2).foregroundStyle(.secondary)
                            }
                        }
                    }
                }
                ForEach(Array((diagram.spans ?? []).enumerated()), id: \.offset) { index, span in
                    spanBar(span, index: index, count: items.count)
                }
            }
            .padding(.vertical, 2)
        }
    }

    private func spanBar(_ span: KnowledgeDiagram.Span, index: Int, count: Int) -> some View {
        let tint = [GopherForgeTheme.accent, GopherForgeTheme.berry, GopherForgeTheme.aqua][index % 3]
        let length = max(0, span.to - span.from)
        let capacity = max(length, span.cap ?? length)
        return HStack(spacing: 0) {
            Color.clear.frame(width: CGFloat(span.from) * cellWidth, height: 1)
            ZStack(alignment: .leading) {
                Capsule().strokeBorder(tint.opacity(0.5), style: StrokeStyle(lineWidth: 1, dash: [3, 3]))
                    .frame(width: CGFloat(min(capacity, count - span.from)) * cellWidth, height: 8)
                Capsule().fill(tint)
                    .frame(width: max(8, CGFloat(length) * cellWidth), height: 8)
            }
            Text(span.cap.map { "\(span.label)  len \(length) · cap \($0)" } ?? span.label)
                .font(.caption2.weight(.semibold))
                .foregroundStyle(tint)
                .padding(.leading, 6)
                .fixedSize()
        }
    }

    // MARK: - Table

    private var table: some View {
        let columns = diagram.columns ?? []
        return Grid(alignment: .leading, horizontalSpacing: 14, verticalSpacing: 6) {
            GridRow {
                ForEach(Array(columns.enumerated()), id: \.offset) { _, title in
                    Text(title).font(.caption.weight(.semibold)).foregroundStyle(.secondary)
                }
            }
            ForEach(Array((diagram.rows ?? []).enumerated()), id: \.offset) { _, row in
                GridRow {
                    Text(row.label).font(.callout.monospaced().weight(.semibold))
                    ForEach(Array(row.values.enumerated()), id: \.offset) { _, value in
                        Text(value).font(.callout.monospaced())
                    }
                }
                .padding(.vertical, 3)
                .background(row.highlight == true ? GopherForgeTheme.accentWash(0.18) : Color.clear)
            }
        }
    }

    // MARK: - Stack, sequence, queue

    private func list(numbered: Bool) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(Array((diagram.items ?? []).enumerated()), id: \.offset) { index, item in
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(numbered ? "\(index + 1)" : (index == 0 ? "top" : ""))
                        .font(.caption2.monospacedDigit().weight(.semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 26, alignment: .trailing)
                    Text(item.text)
                        .font(.callout.monospaced().weight(item.highlight == true ? .bold : .regular))
                        .padding(.horizontal, 8).padding(.vertical, 4)
                        .background(item.highlight == true ? GopherForgeTheme.accentWash(0.28) : Color(.tertiarySystemBackground),
                                    in: RoundedRectangle(cornerRadius: 6))
                    if let note = item.note {
                        Text(note).font(.caption).foregroundStyle(.secondary)
                    }
                }
                .padding(.leading, CGFloat(item.level ?? 0) * 16)
            }
        }
    }

    private var queue: some View {
        let items = diagram.items ?? []
        let capacity = max(items.count, diagram.capacity ?? items.count)
        return HStack(spacing: 6) {
            Text("buffer").font(.caption2).foregroundStyle(.secondary)
            HStack(spacing: 0) {
                ForEach(0..<max(capacity, 1), id: \.self) { index in
                    Text(index < items.count ? items[index].text : "·")
                        .font(.callout.monospaced())
                        .frame(width: cellWidth, height: 32)
                        .overlay(Rectangle().strokeBorder(Color(.separator), lineWidth: 1))
                }
            }
            if diagram.closed == true {
                Label("closed", systemImage: "lock.fill").font(.caption.weight(.semibold)).foregroundStyle(GopherForgeTheme.berry)
            } else {
                Text("open").font(.caption).foregroundStyle(.secondary)
            }
        }
    }
}

/// Card, board and trace text: backtick spans become highlighted Go, and
/// nothing else is interpreted. Full Markdown would read `*T` as emphasis and
/// `Zero[int]()` as a link, and Go is full of both shapes.
enum KnowledgeText {
    static func inline(_ text: String) -> AttributedString {
        var result = AttributedString()
        for (index, piece) in text.components(separatedBy: "`").enumerated() {
            if index.isMultiple(of: 2) {
                result += AttributedString(piece)
            } else {
                result += AttributedString(SyntaxAttributedStringBuilder(fileKind: .go, fontSize: 15).build(piece))
            }
        }
        return result
    }
}
