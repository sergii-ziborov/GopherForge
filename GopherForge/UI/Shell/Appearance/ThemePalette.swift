import SwiftUI
import UIKit

/// The colour family the app is drawn in, separate from light and dark.
///
/// Go is the default and the brand. The two neon palettes are a genre, not a
/// franchise: high-contrast signage colours on a near-black ground, named and
/// chosen here, with no borrowed logos, typefaces, names or artwork. They are
/// dark-only, because neon on white is just a loud page.
///
/// Stored as a raw string for the same reason as `AppearanceMode`: a palette
/// added later must not reinterpret a saved choice.
enum ThemePalette: String, CaseIterable, Identifiable, Sendable {
    case go
    case neonEmber
    case sodiumHaze

    static let storageKey = "themePalette"

    var id: String { rawValue }

    var title: String {
        switch self {
        case .go: "Go"
        case .neonEmber: "Neon Ember"
        case .sodiumHaze: "Sodium Haze"
        }
    }

    var summary: String {
        switch self {
        case .go: "Go's own blues, light or dark."
        case .neonEmber: "Signal red and cold cyan on black."
        case .sodiumHaze: "Streetlight yellow and magenta on black."
        }
    }

    /// The palettes that only exist in the dark. Light/Auto are overridden
    /// while one of them is chosen, and Settings says so.
    var forcesDark: Bool { self != .go }

    /// The colours shown on the swatch in Settings.
    var swatch: [Color] { [Color(hex: primary.fill), Color(hex: secondary)] }

    // MARK: - Raw values

    struct Ink {
        /// Text and controls on a light ground.
        let onLight: UInt32
        /// Text and controls on a dark ground.
        let onDark: UInt32
        /// A filled surface that carries a glyph.
        let fill: UInt32
    }

    var primary: Ink {
        switch self {
        case .go: Ink(onLight: 0x007D9C, onDark: 0x5DC9E2, fill: 0x00ADD8)
        // About 5.6:1 on black for the text red; the fill is deeper so a white
        // glyph on it still reads.
        case .neonEmber: Ink(onLight: 0xC8102E, onDark: 0xFF3B5C, fill: 0xD9143A)
        // Yellow carries text on black at over 14:1. The fill is amber so a
        // glyph on it is not lost.
        case .sodiumHaze: Ink(onLight: 0x8A6D00, onDark: 0xFFE14D, fill: 0xC79A00)
        }
    }

    /// The second voice: what Go's light blue does on cards and rings.
    var secondary: UInt32 {
        switch self {
        case .go: 0x5DC9E2
        case .neonEmber: 0x2DE2E6
        case .sodiumHaze: 0xFF3D9A
        }
    }

    /// Tolerant of an unknown or missing stored value.
    static func stored(_ raw: String?) -> ThemePalette {
        guard let raw, let palette = ThemePalette(rawValue: raw) else { return .go }
        return palette
    }

    /// What the theme roles read. The shell rebuilds its content when the
    /// palette changes, so a plain read here is always current on screen.
    static var current: ThemePalette {
        stored(UserDefaults.standard.string(forKey: storageKey))
    }

    /// The interface style a window should carry for this palette and mode.
    func interfaceStyle(for mode: AppearanceMode) -> UIUserInterfaceStyle {
        if forcesDark { return .dark }
        switch mode {
        case .system: return .unspecified
        case .light: return .light
        case .dark: return .dark
        }
    }
}

/// Applies the chosen style to the hosting window itself.
///
/// `preferredColorScheme` was the old route. Going from an explicit scheme
/// back to `nil` does not reliably clear the override UIKit already put on the
/// window, so Auto, and sometimes the first change made in Settings, only took
/// effect after a relaunch. `overrideUserInterfaceStyle` on the window is the
/// one switch every presented sheet, alert and keyboard inherits, and setting
/// it to `.unspecified` really does hand control back to the system.
struct WindowInterfaceStyle: UIViewRepresentable {
    let style: UIUserInterfaceStyle

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.style = style
        return view
    }

    func updateUIView(_ view: ProbeView, context: Context) {
        view.style = style
    }

    final class ProbeView: UIView {
        var style: UIUserInterfaceStyle = .unspecified {
            didSet { apply() }
        }

        override init(frame: CGRect) {
            super.init(frame: frame)
            isUserInteractionEnabled = false
            isHidden = true
            // A presentation that set its own scheme (the DevOps terminal's
            // sheets are always dark) can leave the window's override reset
            // when it goes away. Put the chosen style back whenever the
            // window's style drifts from it.
            registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (view: ProbeView, _: UITraitCollection) in
                view.apply()
            }
        }

        @available(*, unavailable)
        required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            apply()
        }

        fileprivate func apply() {
            guard let window, window.overrideUserInterfaceStyle != style else { return }
            window.overrideUserInterfaceStyle = style
        }
    }
}
