import Foundation

/// Files a program left behind in its one writable directory.
///
/// Interactive Go graphics cannot run in this app and never will: Ebiten and
/// Fyne need a window and a GPU, and WASI has neither. What does run — and runs
/// perfectly — is a program that draws into a buffer and encodes a PNG. So the
/// app looks in the sandbox afterwards and shows what was drawn, which turns
/// "no graphics" into "graphics you can actually reason about".
struct GoProgramArtifacts: Sendable, Equatable {
    struct Image: Sendable, Equatable, Identifiable {
        let name: String
        let data: Data
        var id: String { name }
    }
    struct CSV: Sendable, Equatable, Identifiable {
        let name: String
        let text: String
        var id: String { name }
    }

    let images: [Image]
    /// Flight recordings from the gopherforge.app/drone simulator
    /// (`*.gfflight`), replayed as animations under Output.
    var flights: [Image] = []
    var csv: [CSV] = []

    static let empty = GoProgramArtifacts(images: [])

    var isEmpty: Bool { images.isEmpty && flights.isEmpty && csv.isEmpty }
    static let maximumFlightBytes = 2 * 1024 * 1024

    /// Big enough for anything worth looking at on a phone, small enough that a
    /// runaway program cannot fill memory by writing one enormous file.
    static let maximumImageBytes = 8 * 1024 * 1024
    static let maximumImages = 6
    private static let maximumCSVBytes = 64 * 1024
    private static let maximumCSVFiles = 3

    private static func csvName(_ name: String) -> Bool {
        name.range(of: #"\A[A-Za-z0-9][A-Za-z0-9_.-]{0,95}\.csv\z"#, options: .regularExpression) != nil
    }

    static func seedCSV(_ files: [String: String], in sandbox: URL) throws -> [String: String] {
        var seeded: [String: String] = [:]
        for name in files.keys.sorted() where csvName(name) {
            guard let text = files[name], text.utf8.count <= maximumCSVBytes, !text.contains("\0") else { continue }
            try Data(text.utf8).write(to: sandbox.appendingPathComponent(name), options: .atomic)
            seeded[name] = text
            if seeded.count == maximumCSVFiles { break }
        }
        return seeded
    }

    /// Collects images the program wrote, newest last, before the sandbox is
    /// removed. Extensions only — the bytes are handed to the image decoder,
    /// which is the thing that actually decides whether they are an image.
    static func collect(from sandbox: URL, fileManager: FileManager = .default, seededCSV: [String: String] = [:]) -> GoProgramArtifacts {
        let recognised = ["png", "jpg", "jpeg", "gif"]
        guard let names = try? fileManager.contentsOfDirectory(atPath: sandbox.path) else {
            return .empty
        }

        var images: [Image] = []
        var flights: [Image] = []
        for name in names.sorted() where (name as NSString).pathExtension.lowercased() == "gfflight" && flights.count < 3 {
            let url = sandbox.appendingPathComponent(name)
            if let size = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize, size <= maximumFlightBytes,
               let data = try? Data(contentsOf: url) {
                flights.append(Image(name: name, data: data))
            }
        }
        for name in names.sorted() where recognised.contains((name as NSString).pathExtension.lowercased()) {
            guard images.count < maximumImages else { break }
            let url = sandbox.appendingPathComponent(name)
            guard let size = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize,
                  size <= maximumImageBytes,
                  let data = try? Data(contentsOf: url)
            else {
                continue
            }
            images.append(Image(name: name, data: data))
        }
        var csv: [CSV] = []
        for name in names.sorted() where csvName(name) {
            let url = sandbox.appendingPathComponent(name)
            guard let attributes = try? url.resourceValues(forKeys: [.fileSizeKey, .isRegularFileKey, .isSymbolicLinkKey]),
                  attributes.isRegularFile == true, attributes.isSymbolicLink == false,
                  let size = attributes.fileSize, size <= maximumCSVBytes,
                  let data = try? Data(contentsOf: url), let text = String(data: data, encoding: .utf8),
                  !text.contains("\0"), text != seededCSV[name] else { continue }
            csv.append(CSV(name: name, text: text))
            if csv.count == maximumCSVFiles { break }
        }
        return GoProgramArtifacts(images: images, flights: flights, csv: csv)
    }
}
