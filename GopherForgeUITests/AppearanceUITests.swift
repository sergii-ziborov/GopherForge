import XCTest

/// The theme switch must repaint the running app at once, every time.
///
/// It used not to: the first change made in Settings, and any return to
/// Auto, only showed after a relaunch. These read the screen's pixels, because
/// a picker that says Light over a dark screen is exactly the bug.
final class AppearanceUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments = ["-GopherForgeSection", "settings"]
        app.launch()
    }

    func testEachModeRepaintsImmediatelyAndAutoFollowsTheSystemAgain() throws {
        let picker = app.segmentedControls["settings.appearance"]
        XCTAssertTrue(picker.waitForExistence(timeout: 10))
        // Start from a known Go palette: an earlier run may have left a neon one.
        tapPalette("go")

        picker.buttons["Auto"].tap()
        let system = backgroundLuminance()

        picker.buttons["Light"].tap()
        XCTAssertGreaterThan(backgroundLuminance(), 0.75, "Light must show at once, not after a relaunch")

        picker.buttons["Dark"].tap()
        XCTAssertLessThan(backgroundLuminance(), 0.25, "Dark must show at once")

        picker.buttons["Light"].tap()
        XCTAssertGreaterThan(backgroundLuminance(), 0.75, "switching back to Light must repaint")

        picker.buttons["Auto"].tap()
        XCTAssertEqual(backgroundLuminance(), system, accuracy: 0.08, "Auto must hand control back to the system")
    }

    func testNeonPalettesAreDarkAndGoRestoresTheChosenMode() throws {
        let picker = app.segmentedControls["settings.appearance"]
        XCTAssertTrue(picker.waitForExistence(timeout: 10))
        tapPalette("go")
        picker.buttons["Light"].tap()
        XCTAssertGreaterThan(backgroundLuminance(), 0.75)

        tapPalette("neonEmber")
        XCTAssertLessThan(backgroundLuminance(), 0.25, "a neon palette is dark-only")
        XCTAssertFalse(app.segmentedControls["settings.appearance"].isEnabled, "the mode picker is disabled under a neon palette")
        add(screenshotAttachment(named: "neon-ember"))

        tapPalette("sodiumHaze")
        XCTAssertLessThan(backgroundLuminance(), 0.25)
        add(screenshotAttachment(named: "sodium-haze"))

        tapPalette("go")
        XCTAssertGreaterThan(backgroundLuminance(), 0.75, "returning to Go restores Light")
        app.segmentedControls["settings.appearance"].buttons["Auto"].tap()
    }

    private func tapPalette(_ id: String) {
        let button = app.buttons["settings.palette.\(id)"]
        XCTAssertTrue(button.waitForExistence(timeout: 10), "palette \(id) should be listed")
        button.tap()
        // The tabs rebuild when the palette changes; wait for Settings again.
        XCTAssertTrue(app.segmentedControls["settings.appearance"].waitForExistence(timeout: 10))
    }

    /// Mean luminance of a strip of the grouped background at the left edge,
    /// read after the transition has settled.
    private func backgroundLuminance() -> Double {
        Thread.sleep(forTimeInterval: 0.8)
        let image = XCUIScreen.main.screenshot().image
        guard let cgImage = image.cgImage,
              let data = cgImage.dataProvider?.data,
              let bytes = CFDataGetBytePtr(data) else { return -1 }
        let scale = image.scale
        let bytesPerPixel = cgImage.bitsPerPixel / 8
        var total = 0.0, samples = 0.0
        for yPoint in stride(from: 220.0, through: 420.0, by: 20.0) {
            let x = Int(4 * scale), y = Int(yPoint * scale)
            let offset = y * cgImage.bytesPerRow + x * bytesPerPixel
            let r = Double(bytes[offset]) / 255, g = Double(bytes[offset + 1]) / 255, b = Double(bytes[offset + 2]) / 255
            total += 0.2126 * r + 0.7152 * g + 0.0722 * b
            samples += 1
        }
        return total / samples
    }

    private func screenshotAttachment(named name: String) -> XCTAttachment {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        return attachment
    }
}
