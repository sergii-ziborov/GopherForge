import SwiftUI

/// The tables and the foreign keys between them, laid out automatically, and
/// the place to change them.
///
/// Parents sit left of their children. Tap a table to light up its links and
/// list them, each one editable; Link mode draws a new one: tap the column
/// that holds the key, then the table it points at. + designs a new table.
/// Pinch or use the buttons to zoom, and share the diagram as an image.
struct SchemaDiagramView: View {
    let model: DatabaseModel
    let open: (String) -> Void
    var openStructure: (String) -> Void = { _ in }
    /// Opens the relationship editor. The browser presents it: menus and
    /// dialogs in a sheet presented from inside the diagram's zoomable
    /// scroll view never opened.
    var editRelationship: (RelationshipRequest) -> Void = { _ in }
    var newTable: () -> Void = {}
    @State private var zoom: CGFloat = 1
    @State private var pinchStart: CGFloat?
    @State private var selected: String?
    @State private var exportImage: Image?
    /// Set once the diagram has been fitted to the screen; after that the
    /// zoom is the reader's.
    @State private var fitted = false
    @State private var viewport: CGFloat = 390
    @State private var connecting = false
    @State private var linkStart: DiagramCanvas.Anchor?

    private var layout: SchemaDiagramLayout { SchemaDiagramLayout.make(model.schema) }

    var body: some View {
        let layout = layout
        Group {
            if layout.nodes.isEmpty {
                ContentUnavailableView {
                    Label("Nothing to draw", systemImage: "point.3.connected.trianglepath.dotted")
                } description: {
                    Text("Tables appear here with lines for their foreign keys.")
                } actions: {
                    Button("New table", action: newTable)
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("database.diagram.newTable")
                }
            } else {
                VStack(spacing: 0) {
                    if connecting { hint }
                    ScrollView([.horizontal, .vertical]) {
                        DiagramCanvas(layout: layout, selected: connecting ? nil : selected, linkStart: linkStart,
                                      connecting: connecting, onTap: tapped, onColumnTap: tapped, onOpen: open)
                            .scaleEffect(zoom, anchor: .topLeading)
                            .frame(width: layout.size.width * zoom, height: layout.size.height * zoom, alignment: .topLeading)
                    }
                    .defaultScrollAnchor(.topLeading)
                    .background(Color(.systemGroupedBackground))
                    .onGeometryChange(for: CGFloat.self, of: { $0.size.width }) { width in
                        viewport = width
                        if !fitted {
                            fitted = true
                            zoom = fit(layout)
                        }
                    }
                    // A new link or table can widen the layout past the
                    // screen; then it is fitted again.
                    .onChange(of: layout.size.width) { _, width in
                        if width * zoom > viewport { zoom = fit(layout) }
                    }
                    .simultaneousGesture(MagnifyGesture()
                        .onChanged { value in
                            let start = pinchStart ?? zoom
                            pinchStart = start
                            zoom = min(max(start * value.magnification, 0.3), 2.5)
                        }
                        .onEnded { _ in pinchStart = nil })
                    .accessibilityIdentifier("database.diagram")
                    if let selected, !connecting, model.schema.table(named: selected) != nil { inspector(selected) }
                    toolbar(layout)
                }
                // Rendered once per schema, not on every zoom step.
                .task(id: model.schema) { exportImage = snapshot(layout) }
            }
        }
    }

    // MARK: Editing

    private var hint: some View {
        HStack(spacing: 8) {
            Image(systemName: "link").foregroundStyle(GopherForgeTheme.accent)
            Text(linkStart.map { "Now tap the table \($0.table).\($0.column) points at." }
                 ?? "Tap the column that holds the key.")
                .font(.callout)
                .accessibilityIdentifier("database.diagram.linkHint")
            Spacer()
            Button("Cancel") { endLinking() }
        }
        .padding(.horizontal)
        .padding(.vertical, 10)
        .background(.thinMaterial)
    }

    private func tapped(_ table: String) {
        guard connecting else {
            selected = selected == table ? nil : table
            return
        }
        if let start = linkStart {
            editRelationship(RelationshipRequest(childTable: start.table, childColumn: start.column, parentTable: table))
            endLinking()
        }
    }

    private func tapped(_ table: String, column: String) {
        guard connecting else {
            selected = selected == table ? nil : table
            return
        }
        if let start = linkStart {
            editRelationship(RelationshipRequest(childTable: start.table, childColumn: start.column, parentTable: table,
                                                 parentColumn: column))
            endLinking()
        } else if model.schema.table(named: table)?.kind == .table {
            linkStart = .init(table: table, column: column)
        }
    }

    private func endLinking() {
        connecting = false
        linkStart = nil
    }

    /// The selected table's links, each one opening the editor.
    private func inspector(_ name: String) -> some View {
        let table = model.schema.table(named: name)
        let outgoing = table?.foreignKeys ?? []
        let incoming = model.schema.tables.filter { $0.name != name }.flatMap { other in
            other.foreignKeys.filter { $0.table.caseInsensitiveCompare(name) == .orderedSame }.map { (other.name, $0) }
        }
        return VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 12) {
                Text(name).font(.headline.monospaced()).lineLimit(1)
                Spacer()
                Button("Data") { open(name) }
                if table?.kind != .view {
                    Button("Structure") { openStructure(name) }
                }
                Button { selected = nil } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary) }
                    .accessibilityLabel("Close")
            }
            .font(.callout)
            ScrollView {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(outgoing, id: \.self) { key in
                        linkRow("\(key.from.joined(separator: ", ")) → \(key.table).\(key.to.joined(separator: ", "))",
                                rule: key.onDelete, child: name, from: key.from) {
                            editRelationship(RelationshipRequest(childTable: name, existing: key))
                        }
                    }
                    ForEach(Array(incoming.enumerated()), id: \.offset) { _, link in
                        linkRow("\(link.0).\(link.1.from.joined(separator: ", ")) → \(link.1.to.joined(separator: ", "))",
                                rule: link.1.onDelete, child: link.0, from: link.1.from) {
                            editRelationship(RelationshipRequest(childTable: link.0, existing: link.1))
                        }
                    }
                    if outgoing.isEmpty, incoming.isEmpty {
                        Text("No relationships yet.").font(.callout).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .frame(maxHeight: 132)
            .fixedSize(horizontal: false, vertical: true)
            if table?.kind == .table {
                Button {
                    editRelationship(RelationshipRequest(childTable: name))
                } label: {
                    Label("Add relationship", systemImage: "link.badge.plus").font(.callout.weight(.semibold))
                }
                .accessibilityIdentifier("database.diagram.addLink")
            }
        }
        .padding(.horizontal)
        .padding(.vertical, 10)
        .background(.regularMaterial)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("database.diagram.inspector")
    }

    private func linkRow(_ text: String, rule: String, child: String, from: [String], action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 8) {
                Image(systemName: "link").foregroundStyle(GopherForgeTheme.accent)
                VStack(alignment: .leading, spacing: 1) {
                    Text(text).font(.callout.monospaced()).foregroundStyle(.primary).lineLimit(1)
                    Text("ON DELETE \(rule)").font(.caption2).foregroundStyle(.secondary)
                }
                Spacer()
                Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(.tertiary)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("database.diagram.link.\(child).\(from.joined(separator: ","))")
    }

    // MARK: Toolbar

    private func toolbar(_ layout: SchemaDiagramLayout) -> some View {
        HStack(spacing: 14) {
            Button { zoom = max(zoom / 1.25, 0.3) } label: { Image(systemName: "minus.magnifyingglass") }
                .accessibilityLabel("Zoom out")
            Button { zoom = abs(zoom - 1) < 0.01 ? fit(layout) : 1 } label: {
                Text("\(Int((zoom * 100).rounded()))%").font(.caption.monospacedDigit())
            }
            .accessibilityLabel("Fit or actual size")
            Button { zoom = min(zoom * 1.25, 2.5) } label: { Image(systemName: "plus.magnifyingglass") }
                .accessibilityLabel("Zoom in")
            Spacer()
            Text("\(layout.nodes.count) tables · \(layout.edges.count) link\(layout.edges.count == 1 ? "" : "s")")
                .font(.caption).foregroundStyle(.secondary)
                .lineLimit(1).minimumScaleFactor(0.7)
                .accessibilityIdentifier("database.diagram.count")
            Spacer()
            Button(action: newTable) { Image(systemName: "plus.rectangle.on.rectangle") }
                .accessibilityLabel("New table")
                .accessibilityIdentifier("database.diagram.newTable")
            Button {
                if connecting { endLinking() } else { connecting = true; selected = nil }
            } label: {
                Image(systemName: connecting ? "link.circle.fill" : "link")
            }
            .accessibilityLabel(connecting ? "Stop linking" : "Draw a relationship")
            .accessibilityIdentifier("database.diagram.linkMode")
            if let image = exportImage {
                ShareLink(item: image, preview: SharePreview("Database diagram", image: image)) {
                    Image(systemName: "square.and.arrow.up")
                }
                .accessibilityLabel("Share diagram")
            }
        }
        .padding(.horizontal)
        .padding(.vertical, 8)
        .background(.bar)
    }

    /// The zoom that shows the whole width, never above actual size.
    private func fit(_ layout: SchemaDiagramLayout) -> CGFloat {
        guard layout.size.width > 0 else { return 1 }
        return min(max((viewport - 8) / layout.size.width, 0.3), 1)
    }

    @MainActor private func snapshot(_ layout: SchemaDiagramLayout) -> Image? {
        let renderer = ImageRenderer(content: DiagramCanvas(layout: layout, selected: nil)
            .background(Color(.systemBackground)))
        renderer.scale = 2
        return renderer.uiImage.map { Image(uiImage: $0) }
    }
}

/// The drawing itself: links in a Canvas underneath, tables as views on top
/// so each one can be tapped.
struct DiagramCanvas: View {
    /// A column picked as one end of a link being drawn.
    struct Anchor: Equatable {
        let table: String
        let column: String
    }

    let layout: SchemaDiagramLayout
    let selected: String?
    var linkStart: Anchor?
    /// In Link mode each column row is a target of its own.
    var connecting = false
    var onTap: (String) -> Void = { _ in }
    var onColumnTap: (String, String) -> Void = { _, _ in }
    var onOpen: (String) -> Void = { _ in }

    var body: some View {
        ZStack(alignment: .topLeading) {
            Canvas { context, _ in
                for edge in layout.edges {
                    let lit = selected == nil || edge.child == selected || edge.parent == selected
                    let colour = lit ? GopherForgeTheme.accent : Color.secondary.opacity(0.35)
                    context.stroke(path(for: edge), with: .color(colour), lineWidth: lit && selected != nil ? 2.2 : 1.4)
                    drawEnds(of: edge, in: &context, colour: colour)
                }
            }
            .frame(width: layout.size.width, height: layout.size.height)

            ForEach(layout.nodes) { node in
                TableBox(node: node, isSelected: node.table == selected, isDimmed: dimmed(node),
                         pickedColumn: linkStart?.table == node.table ? linkStart?.column : nil,
                         connecting: connecting,
                         onColumnTap: { onColumnTap(node.table, $0) },
                         onOpen: { onOpen(node.table) })
                    .frame(width: node.frame.width, height: node.frame.height)
                    .offset(x: node.frame.minX, y: node.frame.minY)
                    .onTapGesture { onTap(node.table) }
            }
        }
        .frame(width: layout.size.width, height: layout.size.height, alignment: .topLeading)
    }

    private func dimmed(_ node: SchemaDiagramLayout.Node) -> Bool {
        guard let selected, selected != node.table else { return false }
        return !layout.edges.contains { ($0.child == selected && $0.parent == node.table) || ($0.parent == selected && $0.child == node.table) }
    }

    private func path(for edge: SchemaDiagramLayout.Edge) -> Path {
        var path = Path()
        path.move(to: edge.start)
        if edge.isSelfReference {
            let reach = edge.start.x + 46
            path.addCurve(to: edge.end, control1: CGPoint(x: reach, y: edge.start.y), control2: CGPoint(x: reach, y: edge.end.y))
        } else {
            let direction: CGFloat = edge.end.x > edge.start.x ? 1 : -1
            let bend = max(abs(edge.end.x - edge.start.x) / 2, 40)
            path.addCurve(to: edge.end,
                          control1: CGPoint(x: edge.start.x + direction * bend, y: edge.start.y),
                          control2: CGPoint(x: edge.end.x - direction * bend, y: edge.end.y))
        }
        return path
    }

    /// A crow's foot where many child rows meet the line, a bar where the one
    /// parent row does.
    private func drawEnds(of edge: SchemaDiagramLayout.Edge, in context: inout GraphicsContext, colour: Color) {
        let childOut: CGFloat = edge.isSelfReference || edge.end.x > edge.start.x ? 1 : -1
        let parentOut: CGFloat = edge.isSelfReference ? 1 : (edge.end.x > edge.start.x ? -1 : 1)
        var foot = Path()
        let tip = CGPoint(x: edge.start.x + childOut * 12, y: edge.start.y)
        for spread in [-6.0, 0, 6] {
            foot.move(to: tip)
            foot.addLine(to: CGPoint(x: edge.start.x, y: edge.start.y + spread))
        }
        var bar = Path()
        bar.move(to: CGPoint(x: edge.end.x + parentOut * 8, y: edge.end.y - 6))
        bar.addLine(to: CGPoint(x: edge.end.x + parentOut * 8, y: edge.end.y + 6))
        context.stroke(foot, with: .color(colour), lineWidth: 1.4)
        context.stroke(bar, with: .color(colour), lineWidth: 1.8)
    }
}

/// One table: its name, row count and columns, keys marked.
struct TableBox: View {
    let node: SchemaDiagramLayout.Node
    let isSelected: Bool
    let isDimmed: Bool
    var pickedColumn: String?
    var connecting = false
    var onColumnTap: (String) -> Void = { _ in }
    let onOpen: () -> Void
    private let metrics = SchemaDiagramLayout.Metrics()

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                Image(systemName: node.isView ? "eye" : "tablecells").font(.caption)
                Text(node.table).font(.caption.monospaced().weight(.bold)).lineLimit(1)
                Spacer(minLength: 4)
                if isSelected {
                    Button("Open", action: onOpen).font(.caption2.weight(.semibold)).buttonStyle(.borderless)
                        .accessibilityIdentifier("database.diagram.open.\(node.table)")
                } else if let count = node.rowCount {
                    Text("\(count)").font(.caption2.monospacedDigit()).opacity(0.85)
                }
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 8)
            .frame(height: metrics.header)
            .background(node.isView ? GopherForgeTheme.slate : GopherForgeTheme.deepBlue)

            VStack(alignment: .leading, spacing: 0) {
                ForEach(node.rows, id: \.name) { row in
                    HStack(spacing: 4) {
                        Group {
                            if row.isPrimaryKey {
                                Image(systemName: "key.fill").foregroundStyle(GopherForgeTheme.warning)
                            } else if row.isForeignKey {
                                Image(systemName: "link").foregroundStyle(GopherForgeTheme.accent)
                            } else {
                                Color.clear
                            }
                        }
                        .font(.system(size: 9))
                        .frame(width: 12)
                        Text(row.name).font(.caption2.monospaced()).lineLimit(1)
                        Spacer(minLength: 4)
                        Text(row.type.lowercased()).font(.system(size: 9).monospaced()).foregroundStyle(.secondary).lineLimit(1)
                    }
                    .frame(height: metrics.row)
                    .padding(.horizontal, 4)
                    .background(pickedColumn == row.name ? GopherForgeTheme.accent.opacity(0.25) : .clear,
                                in: RoundedRectangle(cornerRadius: 4))
                    .padding(.horizontal, -4)
                    .contentShape(Rectangle())
                    .onTapGesture { onColumnTap(row.name) }
                    .accessibilityElement(children: .combine)
                    .accessibilityAddTraits(connecting ? .isButton : [])
                    .accessibilityIdentifier("database.diagram.column.\(node.table).\(row.name)")
                }
                if node.hiddenColumns > 0 {
                    Text("+\(node.hiddenColumns) more").font(.caption2).foregroundStyle(.secondary).frame(height: metrics.row)
                }
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            Spacer(minLength: 0)
        }
        .background(Color(.secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(isSelected ? GopherForgeTheme.accent : Color.secondary.opacity(0.3),
                                                          lineWidth: isSelected ? 2 : 1))
        .shadow(color: .black.opacity(0.08), radius: 3, y: 1)
        .opacity(isDimmed ? 0.4 : 1)
        .contentShape(Rectangle())
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("database.diagram.table.\(node.table)")
    }
}
