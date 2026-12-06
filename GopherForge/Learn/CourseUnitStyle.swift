import SwiftUI

/// A colour and a symbol per unit.
///
/// Not decoration for its own sake: six grey rows of text are hard to tell
/// apart at a glance, and a course someone returns to daily is exactly the
/// place where "which one was that" should be answered by shape and colour
/// before it is answered by reading.
///
/// The seven tints are drawn from Go's own palette rather than from the system
/// rainbow, so the course reads as one product. Two of them are derived: the
/// unit blue is the blue golang.org used for years, and the module amber is
/// Go's yellow darkened until a word can sit on it.
enum CourseUnitStyle {
    static func symbol(for unitID: String) -> String {
        switch unitID {
        case "core": "square.stack.3d.up"
        case "structs": "cube"
        case "generics": "curlybraces"
        case "collections": "square.grid.3x3"
        case "interfaces": "puzzlepiece"
        case "errors": "exclamationmark.triangle"
        case "modules": "shippingbox"
        case "concurrency": "arrow.triangle.branch"
        case "stdlib": "books.vertical"
        case "runtime": "cpu"
        case "services": "network"
        case "architecture", "system-design": "square.stack.3d.up"
        case "clean-code-production": "checkmark.seal"
        case "gin-foundations": "point.3.connected.trianglepath.dotted"
        case "gin": "network"
        case "gin-project": "square.stack.3d.down.right"
        case "gin-data": "cylinder.split.1x2"
        case "gin-edge": "arrow.left.arrow.right.square"
        case "blockchain-foundations": "number.square"
        case "blockchain": "link"
        case "security": "lock.shield"
        case "security-web": "globe"
        case "security-operations": "key"
        case "gamedev-loop": "gamecontroller"
        case "gamedev-systems": "map"
        case "sqlite-foundations": "cylinder"
        case "sqlite-data": "arrow.triangle.swap"
        case "sqlite-project": "note.text"
        case "k8s-foundations": "server.rack"
        case "k8s-workloads": "shippingbox"
        case "k8s-networking": "network"
        case "k8s-config": "slider.horizontal.3"
        case "k8s-operations": "stethoscope"
        case "drones-foundations": "airplane"
        case "drones-control": "dial.medium"
        case "drones-missions": "map"
        case "drones-autonomy": "sensor"
        case "drones-operations", "drones-labs": "antenna.radiowaves.left.and.right"
        case "clean-code": "checkmark.seal"
        case "patterns-creational": "cube.box"
        case "patterns-structural": "square.stack.3d.up"
        case "patterns-behavioral": "arrow.triangle.branch"
        case "patterns-go": "arrow.triangle.2.circlepath"
        case "operations": "terminal"
        case "devops": "wrench.and.screwdriver"
        case "datastores": "externaldrive.connected.to.line.below"
        case "sql": "externaldrive"
        case "ai": "sparkles"
        default: "book"
        }
    }

    /// The tint a unit is recognised by.
    static func tint(for unitID: String) -> Color {
        switch unitID {
        case "core": GopherForgeTheme.gopherBlue
        case "structs": GopherForgeTheme.deepBlue
        case "generics": Color(hex: 0x6B4FA8)
        case "collections": GopherForgeTheme.aqua
        case "interfaces": Color(hex: 0x375EAB)
        case "errors": GopherForgeTheme.berry
        case "modules": Color(hex: 0xB07B00)
        case "concurrency": GopherForgeTheme.sky
        case "stdlib": Color(hex: 0x4E8F3E)
        case "runtime": GopherForgeTheme.deepBlue
        case "services": GopherForgeTheme.aqua
        case "architecture", "system-design": Color(hex: 0x6B4FA8)
        case "clean-code-production": Color(hex: 0x4E8F3E)
        case "gin-foundations": GopherForgeTheme.sky
        case "gin": GopherForgeTheme.aqua
        case "gin-project": GopherForgeTheme.deepBlue
        case "gin-data": GopherForgeTheme.sky
        case "gin-edge": GopherForgeTheme.aqua
        case "blockchain-foundations": Color(hex: 0x8A6100)
        case "blockchain": Color(hex: 0xB07B00)
        case "security", "security-operations": GopherForgeTheme.berry
        case "security-web": Color(hex: 0xA8284F)
        case "gamedev-loop": Color(hex: 0x6B4FA8)
        case "gamedev-systems": GopherForgeTheme.aqua
        case "sqlite-foundations": GopherForgeTheme.deepBlue
        case "sqlite-data": GopherForgeTheme.sky
        case "sqlite-project": Color(hex: 0x4E8F3E)
        case "k8s-foundations": Color(hex: 0x326CE5)
        case "k8s-workloads": GopherForgeTheme.deepBlue
        case "k8s-networking": GopherForgeTheme.aqua
        case "k8s-config": Color(hex: 0x6B4FA8)
        case "k8s-operations": Color(hex: 0x4E8F3E)
        case "drones-foundations": Color(hex: 0xE58A00)
        case "drones-control": GopherForgeTheme.deepBlue
        case "drones-missions": Color(hex: 0x4E8F3E)
        case "drones-autonomy": GopherForgeTheme.aqua
        case "drones-operations", "drones-labs": Color(hex: 0x6B4FA8)
        case "clean-code": Color(hex: 0x4E8F3E)
        case "patterns-creational": GopherForgeTheme.deepBlue
        case "patterns-structural": Color(hex: 0x6B4FA8)
        case "patterns-behavioral": GopherForgeTheme.aqua
        case "patterns-go": GopherForgeTheme.sky
        case "operations": Color(hex: 0x4E8F3E)
        case "datastores": GopherForgeTheme.aqua
        case "sql": GopherForgeTheme.deepBlue
        case "ai": Color(hex: 0x6B4FA8)
        default: GopherForgeTheme.slate
        }
    }

    /// A soft wash rather than a solid block: the card carries text, and text
    /// on a saturated background is harder to read for everyone.
    static func gradient(for unitID: String) -> [Color] {
        let tint = tint(for: unitID)
        return [tint.opacity(0.22), tint.opacity(0.06)]
    }
}
