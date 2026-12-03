import SwiftUI

/// A flight recorded by the gopherforge.app/drone simulator.
struct FlightRecording: Decodable, Equatable {
    struct Drone: Decodable, Equatable {
        let name: String
        let home: [Double]
        /// t, x, y, z, yaw, battery, mode
        let frames: [[Double]]
    }
    struct Event: Decodable, Equatable {
        let t: Double
        let drone: Int
        let text: String
    }
    let v: Int
    let dt: Double
    let duration: Double
    let modes: [String]
    let fence: [[Double]]?
    let ceiling: Double?
    let wind: [Double]
    let waypoints: [[Double]]?
    /// x, y, radius, height: vertical cylinders such as buildings and masts.
    let obstacles: [[Double]]?
    /// x, y of landing pads with a beacon.
    let pads: [[Double]]?
    /// How far from home the radio link reaches, m.
    let linkRange: Double?
    let drones: [Drone]
    let events: [Event]?

    static func decode(_ data: Data) -> FlightRecording? {
        guard let rec = try? JSONDecoder().decode(FlightRecording.self, from: data), rec.v == 1,
              !rec.drones.isEmpty, rec.drones.allSatisfy({ $0.frames.allSatisfy { $0.count >= 7 } }) else { return nil }
        return rec
    }

    /// The frame of a drone at a time, interpolated between recorded frames.
    func sample(_ drone: Drone, at time: Double) -> [Double] {
        let frames = drone.frames
        guard let first = frames.first else { return [0, 0, 0, 0, 0, 0, 0] }
        guard time > first[0] else { return first }
        var lo = 0, hi = frames.count - 1
        while lo < hi {
            let mid = (lo + hi + 1) / 2
            if frames[mid][0] <= time { lo = mid } else { hi = mid - 1 }
        }
        guard lo + 1 < frames.count else { return frames[lo] }
        let a = frames[lo], b = frames[lo + 1]
        let k = (time - a[0]) / max(b[0] - a[0], 0.0001)
        var out = a
        for i in 1...3 { out[i] = a[i] + (b[i] - a[i]) * k }
        var dyaw = b[4] - a[4]
        while dyaw > .pi { dyaw -= 2 * .pi }
        while dyaw < -.pi { dyaw += 2 * .pi }
        out[4] = a[4] + dyaw * k
        out[5] = a[5] + (b[5] - a[5]) * k
        return out
    }

    /// The map's extent: every frame, the fence, waypoints and homes.
    var bounds: CGRect {
        var xs: [Double] = [0], ys: [Double] = [0]
        for d in drones {
            for f in d.frames { xs.append(f[1]); ys.append(f[2]) }
            xs.append(d.home[0]); ys.append(d.home[1])
        }
        for p in fence ?? [] { xs.append(p[0]); ys.append(p[1]) }
        for p in waypoints ?? [] { xs.append(p[0]); ys.append(p[1]) }
        for o in obstacles ?? [] where o.count >= 3 { xs += [o[0] - o[2], o[0] + o[2]]; ys += [o[1] - o[2], o[1] + o[2]] }
        for p in pads ?? [] where p.count >= 2 { xs.append(p[0]); ys.append(p[1]) }
        let minX = xs.min()!, maxX = xs.max()!, minY = ys.min()!, maxY = ys.max()!
        let w = max(maxX - minX, 20), h = max(maxY - minY, 20)
        return CGRect(x: minX - w * 0.12, y: minY - h * 0.12, width: w * 1.24, height: h * 1.24)
    }

    var maxAltitude: Double {
        max(drones.flatMap { $0.frames.map { $0[3] } }.max() ?? 10, ceiling ?? 0, 10)
    }
}

/// Replays a recorded flight: the map from above with the fence, obstacles,
/// landing pads, link range, waypoints and trail, each drone with its heading, an altitude strip, and a HUD.
struct FlightReplayView: View {
    let recording: FlightRecording
    let name: String
    @State private var time: Double = 0
    @State private var playing = true
    @State private var speed: Double = 2
    @State private var lastTick: Date?

    private static let colors: [Color] = [GopherForgeTheme.gopherBlue, GopherForgeTheme.berry, Color(hex: 0x4E8F3E), Color(hex: 0xB07B00), Color(hex: 0x6B4FA8)]

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Label("Flight replay", systemImage: "airplane")
                    .font(.subheadline.weight(.semibold))
                Spacer()
                Text(name).font(.caption.monospaced()).foregroundStyle(.secondary)
            }
            TimelineView(.animation(minimumInterval: 1 / 30, paused: !playing)) { context in
                let now = advance(to: context.date)
                VStack(spacing: 6) {
                    map(at: now)
                        .frame(height: 260)
                        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 10))
                    altitudeStrip(at: now)
                        .frame(height: 54)
                    hud(at: now)
                }
            }
            controls
        }
        .padding(10)
        .background(Color(.systemBackground), in: RoundedRectangle(cornerRadius: 12))
        .overlay(RoundedRectangle(cornerRadius: 12).stroke(Color.secondary.opacity(0.2)))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("output.flight.\(name)")
    }

    private func advance(to date: Date) -> Double {
        if playing, let last = lastTick {
            let next = time + date.timeIntervalSince(last) * speed
            DispatchQueue.main.async {
                if next >= recording.duration {
                    time = recording.duration
                    playing = false
                } else {
                    time = next
                }
                lastTick = playing ? date : nil
            }
            return min(next, recording.duration)
        }
        if playing { DispatchQueue.main.async { lastTick = date } }
        return time
    }

    private var controls: some View {
        HStack(spacing: 12) {
            Button {
                if time >= recording.duration { time = 0 }
                playing.toggle()
                lastTick = nil
            } label: {
                Image(systemName: playing ? "pause.fill" : "play.fill")
            }
            .accessibilityLabel(playing ? "Pause" : "Play")
            .accessibilityIdentifier("flight.play")
            Slider(value: Binding(get: { time }, set: { time = $0; lastTick = nil }), in: 0...max(recording.duration, 0.1))
                .accessibilityLabel("Flight time")
            Menu {
                ForEach([0.5, 1, 2, 4, 8], id: \.self) { s in
                    Button("\(s == 0.5 ? "½" : String(Int(s)))×") { speed = s }
                }
            } label: {
                Text("\(speed == 0.5 ? "½" : String(Int(speed)))×").font(.caption.monospacedDigit().weight(.semibold))
            }
        }
        .buttonStyle(.borderless)
    }

    private func map(at t: Double) -> some View {
        Canvas { context, size in
            let b = recording.bounds
            let scale = min(size.width / b.width, size.height / b.height)
            let ox = (size.width - b.width * scale) / 2, oy = (size.height - b.height * scale) / 2
            func point(_ x: Double, _ y: Double) -> CGPoint {
                CGPoint(x: ox + (x - b.minX) * scale, y: size.height - (oy + (y - b.minY) * scale))
            }
            // grid every 10 m
            var grid = Path()
            let step = b.width > 300 ? 50.0 : 10.0
            var gx = (b.minX / step).rounded(.down) * step
            while gx <= b.maxX { grid.move(to: point(gx, b.minY)); grid.addLine(to: point(gx, b.maxY)); gx += step }
            var gy = (b.minY / step).rounded(.down) * step
            while gy <= b.maxY { grid.move(to: point(b.minX, gy)); grid.addLine(to: point(b.maxX, gy)); gy += step }
            context.stroke(grid, with: .color(.secondary.opacity(0.15)), lineWidth: 0.5)
            context.draw(Text("\(Int(step)) m grid").font(.system(size: 9)).foregroundStyle(.secondary), at: CGPoint(x: 34, y: size.height - 8))
            // fence
            if let fence = recording.fence, fence.count >= 3 {
                var path = Path()
                path.move(to: point(fence[0][0], fence[0][1]))
                for p in fence.dropFirst() { path.addLine(to: point(p[0], p[1])) }
                path.closeSubpath()
                context.fill(path, with: .color(.green.opacity(0.05)))
                context.stroke(path, with: .color(.red.opacity(0.7)), style: StrokeStyle(lineWidth: 1.5, dash: [6, 4]))
            }
            // radio link range around each home
            if let range = recording.linkRange, range > 0 {
                for drone in recording.drones {
                    let c = point(drone.home[0], drone.home[1]), r = range * scale
                    context.stroke(Path(ellipseIn: CGRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r)),
                                   with: .color(GopherForgeTheme.gopherBlue.opacity(0.45)), style: StrokeStyle(lineWidth: 1, dash: [2, 4]))
                }
            }
            // obstacles, shaded by height
            for o in recording.obstacles ?? [] where o.count >= 4 {
                let c = point(o[0], o[1]), r = max(o[2] * scale, 2)
                let disc = Path(ellipseIn: CGRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r))
                context.fill(disc, with: .color(.gray.opacity(0.25 + min(o[3] / 120, 0.4))))
                context.stroke(disc, with: .color(.gray.opacity(0.8)), lineWidth: 1)
                if r > 9 {
                    context.draw(Text(String(format: "%.0f m", o[3])).font(.system(size: 8)).foregroundStyle(.secondary), at: c)
                }
            }
            // landing pads
            for p in recording.pads ?? [] where p.count >= 2 {
                let c = point(p[0], p[1])
                let square = Path(roundedRect: CGRect(x: c.x - 7, y: c.y - 7, width: 14, height: 14), cornerRadius: 2)
                context.fill(square, with: .color(Color(hex: 0x00A29C).opacity(0.2)))
                context.stroke(square, with: .color(Color(hex: 0x00A29C)), lineWidth: 1.5)
                context.stroke(Path(ellipseIn: CGRect(x: c.x - 3, y: c.y - 3, width: 6, height: 6)), with: .color(Color(hex: 0x00A29C)), lineWidth: 1)
            }
            // waypoints
            for (i, w) in (recording.waypoints ?? []).enumerated() {
                let p = point(w[0], w[1])
                context.stroke(Path(ellipseIn: CGRect(x: p.x - 7, y: p.y - 7, width: 14, height: 14)), with: .color(.orange), lineWidth: 1.5)
                context.draw(Text("\(i + 1)").font(.system(size: 9, weight: .bold)).foregroundStyle(.orange), at: p)
            }
            // wind arrow
            if recording.wind.count == 2, hypot(recording.wind[0], recording.wind[1]) > 0.1 {
                let w = recording.wind, len = 18.0, mag = hypot(w[0], w[1])
                let start = CGPoint(x: size.width - 40, y: 24)
                let end = CGPoint(x: start.x + w[0] / mag * len, y: start.y - w[1] / mag * len)
                var arrow = Path(); arrow.move(to: start); arrow.addLine(to: end)
                context.stroke(arrow, with: .color(.secondary), lineWidth: 2)
                context.fill(Path(ellipseIn: CGRect(x: end.x - 2.5, y: end.y - 2.5, width: 5, height: 5)), with: .color(.secondary))
                context.draw(Text(String(format: "wind %.0f m/s", mag)).font(.system(size: 9)).foregroundStyle(.secondary), at: CGPoint(x: start.x, y: start.y + 16))
            }
            for (index, drone) in recording.drones.enumerated() {
                let color = Self.colors[index % Self.colors.count]
                // home
                let home = point(drone.home[0], drone.home[1])
                context.draw(Text("H").font(.system(size: 10, weight: .heavy)).foregroundStyle(color), at: home)
                // trail up to now
                var trail = Path()
                var started = false
                for f in drone.frames where f[0] <= t {
                    let p = point(f[1], f[2])
                    if started { trail.addLine(to: p) } else { trail.move(to: p); started = true }
                }
                let now = recording.sample(drone, at: t)
                if started { trail.addLine(to: point(now[1], now[2])) }
                context.stroke(trail, with: .color(color.opacity(0.55)), style: StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round))
                drawQuad(context: context, at: point(now[1], now[2]), yaw: now[4], altitude: now[3], color: color, crashed: mode(now) == "CRASHED")
            }
        }
    }

    private func drawQuad(context: GraphicsContext, at p: CGPoint, yaw: Double, altitude: Double, color: Color, crashed: Bool) {
        // shadow grows with altitude
        let shadow = 6 + min(altitude, 60) * 0.25
        context.fill(Path(ellipseIn: CGRect(x: p.x - shadow / 2 + altitude * 0.15, y: p.y - shadow / 4 + altitude * 0.2, width: shadow, height: shadow / 2)), with: .color(.black.opacity(0.12)))
        var ctx = context
        ctx.translateBy(x: p.x, y: p.y)
        ctx.rotate(by: .radians(-yaw))
        let arm = 9.0
        var frame = Path()
        for angle in [Double.pi / 4, 3 * .pi / 4] {
            frame.move(to: CGPoint(x: -cos(angle) * arm, y: -sin(angle) * arm))
            frame.addLine(to: CGPoint(x: cos(angle) * arm, y: sin(angle) * arm))
        }
        ctx.stroke(frame, with: .color(crashed ? .gray : color), lineWidth: 2.5)
        for angle in [Double.pi / 4, 3 * .pi / 4, 5 * .pi / 4, 7 * .pi / 4] {
            let c = CGPoint(x: cos(angle) * arm, y: sin(angle) * arm)
            ctx.stroke(Path(ellipseIn: CGRect(x: c.x - 4, y: c.y - 4, width: 8, height: 8)), with: .color((crashed ? Color.gray : color).opacity(0.8)), lineWidth: 1.2)
        }
        var nose = Path()
        nose.move(to: CGPoint(x: 13, y: 0)); nose.addLine(to: CGPoint(x: 7, y: -3.5)); nose.addLine(to: CGPoint(x: 7, y: 3.5)); nose.closeSubpath()
        ctx.fill(nose, with: .color(crashed ? .gray : .orange))
    }

    private func altitudeStrip(at t: Double) -> some View {
        Canvas { context, size in
            let top = recording.maxAltitude * 1.1
            let duration = max(recording.duration, 0.1)
            func point(_ time: Double, _ z: Double) -> CGPoint {
                CGPoint(x: time / duration * size.width, y: size.height - z / top * (size.height - 4) - 2)
            }
            if let ceiling = recording.ceiling, ceiling > 0 {
                var line = Path(); line.move(to: point(0, ceiling)); line.addLine(to: point(duration, ceiling))
                context.stroke(line, with: .color(.red.opacity(0.6)), style: StrokeStyle(lineWidth: 1, dash: [4, 3]))
            }
            for (index, drone) in recording.drones.enumerated() {
                var path = Path()
                for (i, f) in drone.frames.enumerated() {
                    let p = point(f[0], f[3])
                    if i == 0 { path.move(to: p) } else { path.addLine(to: p) }
                }
                context.stroke(path, with: .color(Self.colors[index % Self.colors.count].opacity(0.7)), lineWidth: 1.5)
            }
            var head = Path(); head.move(to: CGPoint(x: t / duration * size.width, y: 0)); head.addLine(to: CGPoint(x: t / duration * size.width, y: size.height))
            context.stroke(head, with: .color(.primary.opacity(0.5)), lineWidth: 1)
            context.draw(Text(String(format: "altitude · max %.0f m", recording.maxAltitude)).font(.system(size: 9)).foregroundStyle(.secondary), at: CGPoint(x: 60, y: 8))
        }
        .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 8))
    }

    private func mode(_ frame: [Double]) -> String {
        let i = Int(frame[6])
        return recording.modes.indices.contains(i) ? recording.modes[i] : "?"
    }

    private func hud(at t: Double) -> some View {
        let drone = recording.drones[0]
        let now = recording.sample(drone, at: t)
        let before = recording.sample(drone, at: max(0, t - 0.5))
        let speed = hypot(now[1] - before[1], now[2] - before[2]) / 0.5
        let lastEvent = (recording.events ?? []).last { $0.t <= t }
        return VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 10) {
                stat("T", String(format: "%.1f s", t))
                stat("ALT", String(format: "%.1f m", now[3]))
                stat("SPD", String(format: "%.1f m/s", speed))
                stat("BAT", String(format: "%.0f%%", now[5]), tint: now[5] < 25 ? .red : nil)
                stat("MODE", mode(now), tint: mode(now) == "CRASHED" ? .red : nil)
            }
            if let lastEvent {
                Text((recording.drones.count > 1 && lastEvent.drone >= 0 ? recording.drones[lastEvent.drone].name + ": " : "") + lastEvent.text)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func stat(_ label: String, _ value: String, tint: Color? = nil) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(label).font(.system(size: 9, weight: .semibold)).foregroundStyle(.secondary)
            Text(value).font(.caption.monospacedDigit().weight(.semibold)).foregroundStyle(tint ?? .primary)
        }
    }
}
