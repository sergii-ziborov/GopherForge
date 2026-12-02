import CoreGraphics
import Foundation

/// Where each table of a relationship diagram goes, and where its links run.
///
/// Tables are placed in columns by their foreign keys: a table that references
/// nothing sits in the first column, and every other table one column right of
/// the furthest table it references, so links read left to right from parent
/// to child. Within a column, tables are ordered by where their neighbours sit
/// (the barycentre heuristic), which keeps most links from crossing. Tables
/// with no links at all are stacked in a last column of their own.
struct SchemaDiagramLayout: Equatable {
    struct Metrics: Equatable {
        var width: CGFloat = 210
        var header: CGFloat = 30
        var row: CGFloat = 20
        var maxRows = 14
        var columnGap: CGFloat = 90
        var rowGap: CGFloat = 28
        var margin: CGFloat = 24
    }

    struct Node: Identifiable, Equatable {
        struct Row: Equatable {
            let name: String
            let type: String
            let isPrimaryKey: Bool
            let isForeignKey: Bool
        }

        let table: String
        let isView: Bool
        let rowCount: Int64?
        let rows: [Row]
        /// Columns that did not fit and are summarised as "+N more".
        let hiddenColumns: Int
        var frame: CGRect
        let layer: Int

        var id: String { table }
    }

    struct Edge: Identifiable, Equatable {
        let child: String
        let childColumn: String
        let parent: String
        let parentColumn: String
        /// On the child's side (the "many" end) and the parent's side.
        let start: CGPoint
        let end: CGPoint
        let isSelfReference: Bool

        var id: String { "\(child).\(childColumn)->\(parent).\(parentColumn)" }
    }

    var nodes: [Node] = []
    var edges: [Edge] = []
    var size: CGSize = .zero

    static func make(_ schema: SQLiteSchema, metrics: Metrics = Metrics()) -> SchemaDiagramLayout {
        let tables = schema.tables
        guard !tables.isEmpty else { return SchemaDiagramLayout() }
        let names = Set(tables.map(\.name))
        func canonical(_ name: String) -> String? {
            names.contains(name) ? name : tables.first { $0.name.caseInsensitiveCompare(name) == .orderedSame }?.name
        }
        var parents: [String: Set<String>] = [:]
        var children: [String: Set<String>] = [:]
        for table in tables {
            for key in table.foreignKeys {
                guard let parent = canonical(key.table), parent != table.name else { continue }
                parents[table.name, default: []].insert(parent)
                children[parent, default: []].insert(table.name)
            }
        }

        // Layer = 1 + the deepest parent's layer. A cycle is cut where it is
        // found, so every table still gets a finite layer.
        var layer: [String: Int] = [:]
        var visiting = Set<String>()
        func depth(_ name: String) -> Int {
            if let known = layer[name] { return known }
            guard visiting.insert(name).inserted else { return 0 }
            let value = (parents[name] ?? []).map { depth($0) + 1 }.max() ?? 0
            visiting.remove(name)
            layer[name] = value
            return value
        }
        let linked = tables.map(\.name).filter { parents[$0] != nil || children[$0] != nil }
        let isolated = tables.map(\.name).filter { parents[$0] == nil && children[$0] == nil }
        linked.forEach { _ = depth($0) }
        let lastLayer = (linked.compactMap { layer[$0] }.max() ?? -1) + 1
        for name in isolated { layer[name] = lastLayer }

        var columns: [[String]] = Array(repeating: [], count: lastLayer + (isolated.isEmpty ? 0 : 1))
        for name in linked { columns[layer[name]!].append(name) }
        columns = columns.map { $0.sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending } }
        if !isolated.isEmpty {
            columns[lastLayer] = isolated.sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
        }

        // Two barycentre sweeps: right using parents, then left using children.
        // Positions are read from a snapshot, never from the column being sorted.
        for sweep in 0..<2 {
            let order = sweep == 0 ? Array(1..<max(lastLayer, 1)) : Array((0..<max(lastLayer - 1, 0)).reversed())
            let neighbours = sweep == 0 ? parents : children
            for index in order where index < lastLayer {
                var position: [String: Double] = [:]
                for column in columns {
                    for (offset, name) in column.enumerated() { position[name] = Double(offset) }
                }
                func centre(_ name: String) -> Double {
                    let around = (neighbours[name] ?? []).compactMap { position[$0] }
                    return around.isEmpty ? position[name] ?? 0 : around.reduce(0, +) / Double(around.count)
                }
                let centres = Dictionary(uniqueKeysWithValues: columns[index].map { ($0, centre($0)) })
                columns[index].sort { left, right in
                    let (a, b) = (centres[left] ?? 0, centres[right] ?? 0)
                    return a == b ? left.localizedCaseInsensitiveCompare(right) == .orderedAscending : a < b
                }
            }
        }

        var layout = SchemaDiagramLayout()
        var height: CGFloat = 0
        for (index, column) in columns.enumerated() {
            var y = metrics.margin
            for name in column {
                guard let table = schema.table(named: name) else { continue }
                let shown = table.columns.prefix(metrics.maxRows)
                let hidden = table.columns.count - shown.count
                let keyed = Set(table.foreignKeys.flatMap(\.from))
                let rows = shown.map {
                    Node.Row(name: $0.name, type: $0.type, isPrimaryKey: $0.primaryKey > 0, isForeignKey: keyed.contains($0.name))
                }
                let nodeHeight = metrics.header + CGFloat(rows.count + (hidden > 0 ? 1 : 0)) * metrics.row + 8
                let x = metrics.margin + CGFloat(index) * (metrics.width + metrics.columnGap)
                layout.nodes.append(Node(table: name, isView: table.kind == .view, rowCount: table.rowCount, rows: rows,
                                         hiddenColumns: hidden, frame: CGRect(x: x, y: y, width: metrics.width, height: nodeHeight),
                                         layer: index))
                y += nodeHeight + metrics.rowGap
            }
            height = max(height, y - metrics.rowGap + metrics.margin)
        }
        let width = metrics.margin * 2 + CGFloat(columns.count) * metrics.width + CGFloat(max(columns.count - 1, 0)) * metrics.columnGap
        layout.size = CGSize(width: width, height: height)

        // Links leave the child at its key column and arrive at the parent's
        // referenced column, on the facing sides of the two boxes.
        for table in tables {
            guard let child = layout.node(table.name) else { continue }
            for key in table.foreignKeys {
                guard let parentName = canonical(key.table), let parent = layout.node(parentName) else { continue }
                let from = key.from.first ?? ""
                let to = key.to.first ?? ""
                let childY = layout.rowCentre(of: child, column: from, metrics: metrics)
                let parentY = layout.rowCentre(of: parent, column: to, metrics: metrics)
                let isSelf = parentName == table.name
                let childOnRight = parent.frame.midX > child.frame.midX
                let start = CGPoint(x: isSelf || childOnRight ? child.frame.maxX : child.frame.minX, y: childY)
                let end = CGPoint(x: isSelf ? parent.frame.maxX : (childOnRight ? parent.frame.minX : parent.frame.maxX), y: parentY)
                layout.edges.append(Edge(child: table.name, childColumn: from, parent: parentName, parentColumn: to,
                                         start: start, end: end, isSelfReference: isSelf))
            }
        }
        return layout
    }

    func node(_ table: String) -> Node? { nodes.first { $0.table == table } }

    /// The vertical centre of a column's row, or of the header when the
    /// column is not shown.
    func rowCentre(of node: Node, column: String, metrics: Metrics = Metrics()) -> CGFloat {
        guard let index = node.rows.firstIndex(where: { $0.name == column }) else {
            return node.frame.minY + metrics.header / 2
        }
        return node.frame.minY + metrics.header + 4 + CGFloat(index) * metrics.row + metrics.row / 2
    }
}
