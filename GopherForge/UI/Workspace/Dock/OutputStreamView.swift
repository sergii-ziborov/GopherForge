import SwiftUI
import UniformTypeIdentifiers

/// The program's own stdout and stderr, kept separate.
///
/// Mixing them is how people lose track of which line the program printed and
/// which line the runtime did.
struct OutputStreamView: View {
    let result: CompilationResult?
    var progress: GoBuildProgress?
    var packageProblems: [PackageDownloadProblem] = []
    var onRetryPackages: () -> Void = {}
    var siteURL: URL?
    var siteGeneration: Int = 0
    var offlineFiles: [String: String]?
    var previewProject: GopherForgeProject?
    var frontendBusy = false
    var frontendFailure: String?
    var onBuildPreview: () -> Void = {}
    var onKeepCSV: ((GoProgramArtifacts.CSV) -> Bool)?
    @State private var csvMessage = ""

    var body: some View {
        if let progress {
            progressPanel(progress)
        } else if result != nil || !packageProblems.isEmpty || siteURL != nil {
            resultPanel(result)
        } else if offlineFiles != nil {
            resultPanel(nil)
        } else {
            EmptyDockMessage(
                systemImage: "terminal",
                title: "Nothing has run yet",
                message: "Run the program to see its output here.",
                tint: WorkspacePane.output.tint
            )
        }
    }

    private func progressPanel(_ progress: GoBuildProgress) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                ProgressView().controlSize(.regular)
                Text(progress.summary)
                    .font(.callout.monospaced())
                    .textSelection(.enabled)
            }
            ProgressView(value: progress.fraction)
                .progressViewStyle(.linear)
            Text("Compile steps show up here, not above the editor.")
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .padding(12)
        .accessibilityIdentifier(AccessibilityID.buildProgress)
        .accessibilityLabel("Building: \(progress.summary)")
    }

    private var frontendBuildPanel: some View {
        VStack(alignment: .leading, spacing: 10) {
            Label("Web preview", systemImage: "globe")
                .font(.headline)
            Text("Build the React/TypeScript frontend to see it here. Go Run checks the routes separately. Rebuild after source changes.")
                .font(.callout).foregroundStyle(.secondary)
            Button(action: onBuildPreview) {
                HStack {
                    if frontendBusy { ProgressView() }
                    Label(frontendBusy ? "Building preview…" : "Build & Preview", systemImage: "play.rectangle")
                }
            }
            .buttonStyle(.borderedProminent)
            .disabled(frontendBusy)
            .accessibilityIdentifier("output.buildPreview")
            Text("Uses the bundled offline packages and compiler. No downloads or package scripts.")
                .font(.caption).foregroundStyle(.secondary)
            if let frontendFailure {
                Text(frontendFailure).font(.callout).foregroundStyle(.red)
                    .textSelection(.enabled)
                    .accessibilityIdentifier("output.previewFailure")
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(WorkspacePane.output.tint.opacity(0.08), in: RoundedRectangle(cornerRadius: 12))
    }

    private func resultPanel(_ result: CompilationResult?) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                if !packageProblems.isEmpty {
                    PackageProblemSection(problems: packageProblems, onRetry: onRetryPackages)
                }
                if offlineFiles != nil, siteURL == nil {
                    frontendBuildPanel
                }
                if let result {
                    ResultSummaryRow(result: result)
                    ForEach(result.artifacts.flights) { flight in
                        if let recording = FlightRecording.decode(flight.data) {
                            FlightReplayView(recording: recording, name: flight.name)
                        }
                    }
                    if !result.artifacts.images.isEmpty {
                        DrawnImagesSection(images: result.artifacts.images)
                    }
                    ForEach(result.artifacts.csv) { artifact in
                        VStack(alignment: .leading, spacing: 8) {
                            Label(artifact.name, systemImage: "tablecells")
                            HStack {
                                ShareLink(item: artifact, preview: SharePreview(artifact.name)) {
                                    Label("Export CSV", systemImage: "square.and.arrow.up")
                                }
                                if let onKeepCSV {
                                    Button("Save to project") {
                                        csvMessage = onKeepCSV(artifact)
                                            ? "\(artifact.name) is in Files and available to the next run."
                                            : "This file already exists in the project. Export the CSV to keep a separate copy."
                                    }
                                }
                            }
                        }
                    }
                    if !result.artifacts.csv.isEmpty, !csvMessage.isEmpty {
                        Text(csvMessage).font(.caption).foregroundStyle(.secondary)
                    }
                }
                if let siteURL {
                    SitePreviewSection(url: siteURL, generation: siteGeneration, offlineFiles: offlineFiles, project: previewProject)
                        .id(siteGeneration)
                }
                if let result, !result.stdout.isEmpty {
                    StreamSection(title: "stdout", text: result.stdout, tint: .primary)
                }
                if let result, !result.stderr.isEmpty {
                    StreamSection(title: "stderr", text: result.stderr, tint: .red)
                }
                if let result, result.stdout.isEmpty, result.stderr.isEmpty,
                   result.artifacts.isEmpty, siteURL == nil {
                    Text("The program produced no output.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
        }
    }
}

extension GoProgramArtifacts.CSV: Transferable {
    static var transferRepresentation: some TransferRepresentation {
        DataRepresentation(exportedContentType: .commaSeparatedText) { Data($0.text.utf8) }
            .suggestedFileName { $0.name }
    }
}

private struct PackageProblemSection: View {
    let problems: [PackageDownloadProblem]
    let onRetry: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(problems) { problem in
                Label(problem.outputLine, systemImage: icon(for: problem.reason))
                    .font(.callout)
                    .foregroundStyle(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Button("Retry", action: onRetry)
                .buttonStyle(.bordered)
                .accessibilityIdentifier("output.retryPackages")
        }
    }

    private func icon(for reason: PackageDownloadProblem.Reason) -> String {
        switch reason {
        case .notLoaded: "arrow.down.circle"
        case .noSpace: "externaldrive.badge.exclamationmark"
        case .unsupportedVersion: "exclamationmark.triangle"
        }
    }
}

private struct ResultSummaryRow: View {
    let result: CompilationResult

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: result.succeeded ? "checkmark.circle.fill" : "xmark.circle.fill")
                .foregroundStyle(GopherForgeTheme.statusColor(succeeded: result.succeeded))
            VStack(alignment: .leading, spacing: 2) {
                Text(result.detail).font(.callout)
                Text(subtitle).font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
        }
    }

    private var subtitle: String {
        let phase = GopherForgeTheme.label(for: result.phase)
        let parts = result.duration.components
        let milliseconds = Int(Double(parts.seconds) * 1_000
            + Double(parts.attoseconds) / 1_000_000_000_000_000)
        return "\(phase) · \(milliseconds) ms"
    }
}

private struct StreamSection: View {
    let title: String
    let text: String
    let tint: Color

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title.uppercased())
                .font(.caption2.weight(.semibold))
                .foregroundStyle(.secondary)
            Text(text)
                .font(.caption.monospaced())
                .foregroundStyle(tint)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

/// What the program drew.
///
/// A Go program that writes a PNG has produced a result as real as one that
/// printed a line, and until now the app threw it away with the sandbox.
private struct DrawnImagesSection: View {
    let images: [GoProgramArtifacts.Image]

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Label(
                images.count == 1 ? "Drawn" : "Drawn (\(images.count))",
                systemImage: "photo"
            )
            .font(.caption.weight(.semibold))
            .foregroundStyle(.secondary)

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 12) {
                    ForEach(images) { image in
                        VStack(alignment: .leading, spacing: 4) {
                            if let rendered = UIImage(data: image.data) {
                                Image(uiImage: rendered)
                                    .resizable()
                                    .aspectRatio(contentMode: .fit)
                                    // A checkerboard behind it, because a PNG
                                    // with transparency on a dark background
                                    // otherwise looks like a missing image.
                                    .background(TransparencyChecker())
                                    .frame(maxWidth: 240, maxHeight: 240)
                                    .clipShape(RoundedRectangle(cornerRadius: 8))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 8)
                                            .strokeBorder(Color(.separator), lineWidth: 0.5)
                                    )
                            } else {
                                Label("Not an image this device can decode", systemImage: "questionmark.square")
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                            }
                            Text("\(image.name) · \(ByteCountFormatter.string(fromByteCount: Int64(image.data.count), countStyle: .file))")
                                .font(.caption2.monospaced())
                                .foregroundStyle(.secondary)
                        }
                        .accessibilityIdentifier("output.image.\(image.name)")
                    }
                }
            }
        }
        .accessibilityIdentifier(AccessibilityID.outputImages)
    }
}

/// The usual grey squares, so transparency reads as transparency.
private struct TransparencyChecker: View {
    var body: some View {
        Canvas { context, size in
            let square: CGFloat = 8
            for row in 0..<Int(size.height / square + 1) {
                for column in 0..<Int(size.width / square + 1) {
                    guard (row + column).isMultiple(of: 2) else { continue }
                    context.fill(
                        Path(CGRect(
                            x: CGFloat(column) * square,
                            y: CGFloat(row) * square,
                            width: square,
                            height: square
                        )),
                        with: .color(Color(.systemGray4))
                    )
                }
            }
        }
        .background(Color(.systemGray5))
    }
}
