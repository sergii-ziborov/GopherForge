"use client";

import { useEffect, useMemo, useRef, useState } from "react";

/** A flight recorded by gopherforge.app/drone (flight.gfflight). */
export type FlightRecording = {
  v: number;
  dt: number;
  duration: number;
  modes: string[];
  fence?: number[][];
  ceiling?: number;
  wind: number[];
  waypoints?: number[][];
  /** x, y, radius, height: vertical cylinders such as buildings and masts. */
  obstacles?: number[][];
  /** x, y of landing pads with a beacon. */
  pads?: number[][];
  /** How far from home the radio link reaches, m. */
  linkRange?: number;
  drones: { name: string; home: number[]; frames: number[][] }[];
  events?: { t: number; drone: number; text: string }[];
};

export function decodeFlight(bytes: Uint8Array): FlightRecording | null {
  try {
    const rec = JSON.parse(new TextDecoder().decode(bytes)) as FlightRecording;
    if (rec.v !== 1 || !Array.isArray(rec.drones) || rec.drones.length === 0) return null;
    if (!rec.drones.every((d) => d.frames.every((f) => f.length >= 7))) return null;
    return rec;
  } catch {
    return null;
  }
}

const COLORS = ["#00ADD8", "#CE3262", "#4E8F3E", "#B07B00", "#6B4FA8"];

function sample(frames: number[][], t: number): number[] {
  if (frames.length === 0) return [0, 0, 0, 0, 0, 0, 0];
  if (t <= frames[0][0]) return frames[0];
  let lo = 0,
    hi = frames.length - 1;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (frames[mid][0] <= t) lo = mid;
    else hi = mid - 1;
  }
  if (lo + 1 >= frames.length) return frames[lo];
  const a = frames[lo],
    b = frames[lo + 1];
  const k = (t - a[0]) / Math.max(b[0] - a[0], 1e-4);
  const out = a.slice();
  for (const i of [1, 2, 3, 5]) out[i] = a[i] + (b[i] - a[i]) * k;
  let dyaw = b[4] - a[4];
  while (dyaw > Math.PI) dyaw -= 2 * Math.PI;
  while (dyaw < -Math.PI) dyaw += 2 * Math.PI;
  out[4] = a[4] + dyaw * k;
  return out;
}

function bounds(rec: FlightRecording) {
  const xs = [0],
    ys = [0];
  for (const d of rec.drones) {
    for (const f of d.frames) {
      xs.push(f[1]);
      ys.push(f[2]);
    }
    xs.push(d.home[0]);
    ys.push(d.home[1]);
  }
  for (const p of rec.fence ?? []) {
    xs.push(p[0]);
    ys.push(p[1]);
  }
  for (const p of rec.waypoints ?? []) {
    xs.push(p[0]);
    ys.push(p[1]);
  }
  for (const o of rec.obstacles ?? []) {
    if (o.length < 3) continue;
    xs.push(o[0] - o[2], o[0] + o[2]);
    ys.push(o[1] - o[2], o[1] + o[2]);
  }
  for (const p of rec.pads ?? []) {
    xs.push(p[0]);
    ys.push(p[1]);
  }
  const minX = Math.min(...xs),
    maxX = Math.max(...xs),
    minY = Math.min(...ys),
    maxY = Math.max(...ys);
  const w = Math.max(maxX - minX, 20),
    h = Math.max(maxY - minY, 20);
  return { x: minX - w * 0.12, y: minY - h * 0.12, w: w * 1.24, h: h * 1.24 };
}

/** Replays a flight: the map from above, an altitude strip and a HUD. */
export default function FlightReplay({ recording, name }: { recording: FlightRecording; name: string }) {
  const [time, setTime] = useState(0);
  const [playing, setPlaying] = useState(true);
  const [speed, setSpeed] = useState(2);
  const mapRef = useRef<HTMLCanvasElement>(null);
  const altRef = useRef<HTMLCanvasElement>(null);
  const box = useMemo(() => bounds(recording), [recording]);
  const maxAlt = useMemo(
    () => Math.max(10, recording.ceiling ?? 0, ...recording.drones.flatMap((d) => d.frames.map((f) => f[3]))),
    [recording],
  );

  useEffect(() => {
    if (!playing) return;
    let last = performance.now();
    let id = 0;
    const tick = (now: number) => {
      const dt = ((now - last) / 1000) * speed;
      last = now;
      setTime((t) => {
        const next = t + dt;
        if (next >= recording.duration) {
          setPlaying(false);
          return recording.duration;
        }
        return next;
      });
      id = requestAnimationFrame(tick);
    };
    id = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(id);
  }, [playing, speed, recording.duration]);

  useEffect(() => {
    const canvas = mapRef.current;
    if (!canvas) return;
    const dpr = window.devicePixelRatio || 1;
    const width = canvas.clientWidth,
      height = canvas.clientHeight;
    canvas.width = width * dpr;
    canvas.height = height * dpr;
    const g = canvas.getContext("2d")!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, width, height);
    const scale = Math.min(width / box.w, height / box.h);
    const ox = (width - box.w * scale) / 2,
      oy = (height - box.h * scale) / 2;
    const pt = (x: number, y: number): [number, number] => [ox + (x - box.x) * scale, height - (oy + (y - box.y) * scale)];
    // grid
    const step = box.w > 300 ? 50 : 10;
    g.strokeStyle = "rgba(127,127,127,0.18)";
    g.lineWidth = 0.5;
    g.beginPath();
    for (let x = Math.floor(box.x / step) * step; x <= box.x + box.w; x += step) {
      const [a, b] = pt(x, box.y),
        [c, d] = pt(x, box.y + box.h);
      g.moveTo(a, b);
      g.lineTo(c, d);
    }
    for (let y = Math.floor(box.y / step) * step; y <= box.y + box.h; y += step) {
      const [a, b] = pt(box.x, y),
        [c, d] = pt(box.x + box.w, y);
      g.moveTo(a, b);
      g.lineTo(c, d);
    }
    g.stroke();
    g.fillStyle = "rgba(127,127,127,0.9)";
    g.font = "10px system-ui, sans-serif";
    g.fillText(`${step} m grid`, 8, height - 6);
    // fence
    const fence = recording.fence ?? [];
    if (fence.length >= 3) {
      g.beginPath();
      fence.forEach((p, i) => {
        const [x, y] = pt(p[0], p[1]);
        if (i === 0) g.moveTo(x, y);
        else g.lineTo(x, y);
      });
      g.closePath();
      g.fillStyle = "rgba(0,160,0,0.05)";
      g.fill();
      g.setLineDash([6, 4]);
      g.strokeStyle = "rgba(220,0,0,0.7)";
      g.lineWidth = 1.5;
      g.stroke();
      g.setLineDash([]);
    }
    // radio link range around each home
    if (recording.linkRange && recording.linkRange > 0) {
      g.setLineDash([2, 4]);
      g.strokeStyle = "rgba(0,173,216,0.45)";
      g.lineWidth = 1;
      for (const d of recording.drones) {
        const [x, y] = pt(d.home[0], d.home[1]);
        g.beginPath();
        g.arc(x, y, recording.linkRange * scale, 0, 2 * Math.PI);
        g.stroke();
      }
      g.setLineDash([]);
    }
    // obstacles, shaded by height
    for (const o of recording.obstacles ?? []) {
      if (o.length < 4) continue;
      const [x, y] = pt(o[0], o[1]);
      const r = Math.max(o[2] * scale, 2);
      g.beginPath();
      g.arc(x, y, r, 0, 2 * Math.PI);
      g.fillStyle = `rgba(127,127,127,${0.25 + Math.min(o[3] / 120, 0.4)})`;
      g.fill();
      g.strokeStyle = "rgba(127,127,127,0.8)";
      g.lineWidth = 1;
      g.stroke();
      if (r > 9) {
        g.fillStyle = "rgba(90,90,90,0.95)";
        g.font = "8px system-ui, sans-serif";
        g.textAlign = "center";
        g.textBaseline = "middle";
        g.fillText(`${o[3].toFixed(0)} m`, x, y);
        g.textAlign = "left";
        g.textBaseline = "alphabetic";
      }
    }
    // landing pads
    for (const p of recording.pads ?? []) {
      if (p.length < 2) continue;
      const [x, y] = pt(p[0], p[1]);
      g.fillStyle = "rgba(0,162,156,0.2)";
      g.fillRect(x - 7, y - 7, 14, 14);
      g.strokeStyle = "#00A29C";
      g.lineWidth = 1.5;
      g.strokeRect(x - 7, y - 7, 14, 14);
      g.beginPath();
      g.arc(x, y, 3, 0, 2 * Math.PI);
      g.stroke();
    }
    // waypoints
    (recording.waypoints ?? []).forEach((w, i) => {
      const [x, y] = pt(w[0], w[1]);
      g.strokeStyle = "#E58A00";
      g.lineWidth = 1.5;
      g.beginPath();
      g.arc(x, y, 7, 0, 2 * Math.PI);
      g.stroke();
      g.fillStyle = "#E58A00";
      g.font = "bold 9px system-ui, sans-serif";
      g.textAlign = "center";
      g.textBaseline = "middle";
      g.fillText(String(i + 1), x, y);
    });
    g.textAlign = "left";
    g.textBaseline = "alphabetic";
    // wind
    const [wx, wy] = recording.wind;
    const mag = Math.hypot(wx, wy);
    if (mag > 0.1) {
      const sx = width - 44,
        sy = 22;
      g.strokeStyle = g.fillStyle = "rgba(127,127,127,0.9)";
      g.lineWidth = 2;
      g.beginPath();
      g.moveTo(sx, sy);
      g.lineTo(sx + (wx / mag) * 18, sy - (wy / mag) * 18);
      g.stroke();
      g.font = "10px system-ui, sans-serif";
      g.fillText(`wind ${mag.toFixed(0)} m/s`, sx - 24, sy + 18);
    }
    recording.drones.forEach((d, i) => {
      const color = COLORS[i % COLORS.length];
      const [hx, hy] = pt(d.home[0], d.home[1]);
      g.fillStyle = color;
      g.font = "900 11px system-ui, sans-serif";
      g.fillText("H", hx - 4, hy + 4);
      g.strokeStyle = color + "99";
      g.lineWidth = 2;
      g.lineJoin = g.lineCap = "round";
      g.beginPath();
      let started = false;
      for (const f of d.frames) {
        if (f[0] > time) break;
        const [x, y] = pt(f[1], f[2]);
        if (started) g.lineTo(x, y);
        else {
          g.moveTo(x, y);
          started = true;
        }
      }
      const now = sample(d.frames, time);
      const [x, y] = pt(now[1], now[2]);
      if (started) g.lineTo(x, y);
      g.stroke();
      const crashed = recording.modes[now[6]] === "CRASHED";
      // shadow, frame, rotors and nose
      const shadow = 6 + Math.min(now[3], 60) * 0.25;
      g.fillStyle = "rgba(0,0,0,0.12)";
      g.beginPath();
      g.ellipse(x + now[3] * 0.15, y + now[3] * 0.2, shadow / 2, shadow / 4, 0, 0, 2 * Math.PI);
      g.fill();
      g.save();
      g.translate(x, y);
      g.rotate(-now[4]);
      const c = crashed ? "#888" : color;
      g.strokeStyle = c;
      g.lineWidth = 2.5;
      g.beginPath();
      for (const a of [Math.PI / 4, (3 * Math.PI) / 4]) {
        g.moveTo(-Math.cos(a) * 9, -Math.sin(a) * 9);
        g.lineTo(Math.cos(a) * 9, Math.sin(a) * 9);
      }
      g.stroke();
      g.lineWidth = 1.2;
      for (const a of [1, 3, 5, 7].map((k) => (k * Math.PI) / 4)) {
        g.beginPath();
        g.arc(Math.cos(a) * 9, Math.sin(a) * 9, 4, 0, 2 * Math.PI);
        g.stroke();
      }
      g.fillStyle = crashed ? "#888" : "#E58A00";
      g.beginPath();
      g.moveTo(13, 0);
      g.lineTo(7, -3.5);
      g.lineTo(7, 3.5);
      g.closePath();
      g.fill();
      g.restore();
    });
  }, [recording, box, time]);

  useEffect(() => {
    const canvas = altRef.current;
    if (!canvas) return;
    const dpr = window.devicePixelRatio || 1;
    const width = canvas.clientWidth,
      height = canvas.clientHeight;
    canvas.width = width * dpr;
    canvas.height = height * dpr;
    const g = canvas.getContext("2d")!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, width, height);
    const top = maxAlt * 1.1,
      dur = Math.max(recording.duration, 0.1);
    const pt = (t: number, z: number): [number, number] => [(t / dur) * width, height - (z / top) * (height - 4) - 2];
    if (recording.ceiling) {
      g.setLineDash([4, 3]);
      g.strokeStyle = "rgba(220,0,0,0.6)";
      g.beginPath();
      g.moveTo(...pt(0, recording.ceiling));
      g.lineTo(...pt(dur, recording.ceiling));
      g.stroke();
      g.setLineDash([]);
    }
    recording.drones.forEach((d, i) => {
      g.strokeStyle = COLORS[i % COLORS.length] + "B3";
      g.lineWidth = 1.5;
      g.beginPath();
      d.frames.forEach((f, k) => (k === 0 ? g.moveTo(...pt(f[0], f[3])) : g.lineTo(...pt(f[0], f[3]))));
      g.stroke();
    });
    g.strokeStyle = "rgba(127,127,127,0.8)";
    g.beginPath();
    g.moveTo((time / dur) * width, 0);
    g.lineTo((time / dur) * width, height);
    g.stroke();
    g.fillStyle = "rgba(127,127,127,0.9)";
    g.font = "10px system-ui, sans-serif";
    g.fillText(`altitude · max ${maxAlt.toFixed(0)} m`, 6, 12);
  }, [recording, time, maxAlt]);

  const lead = recording.drones[0];
  const now = sample(lead.frames, time);
  const before = sample(lead.frames, Math.max(0, time - 0.5));
  const speedMs = Math.hypot(now[1] - before[1], now[2] - before[2]) / 0.5;
  const mode = recording.modes[now[6]] ?? "?";
  const event = [...(recording.events ?? [])].reverse().find((e) => e.t <= time);
  const stat = (label: string, value: string, warn = false) => (
    <div className="pg-flight-stat">
      <span>{label}</span>
      <b style={warn ? { color: "#CE3262" } : undefined}>{value}</b>
    </div>
  );

  return (
    <section className="pg-flight" aria-label={`Flight replay ${name}`}>
      <header>
        <strong>Flight replay</strong>
        <code>{name}</code>
      </header>
      <div className="pg-flight-view">
        <canvas ref={mapRef} className="pg-flight-map" />
        <canvas ref={altRef} className="pg-flight-alt" />
      </div>
      <div className="pg-flight-side">
        <div className="pg-flight-hud">
          {stat("T", `${time.toFixed(1)} s`)}
          {stat("ALT", `${now[3].toFixed(1)} m`)}
          {stat("SPD", `${speedMs.toFixed(1)} m/s`)}
          {stat("BAT", `${now[5].toFixed(0)}%`, now[5] < 25)}
          {stat("MODE", mode, mode === "CRASHED")}
        </div>
        {event && (
          <p className="pg-flight-event">
            {recording.drones.length > 1 && event.drone >= 0 ? recording.drones[event.drone].name + ": " : ""}
            {event.text}
          </p>
        )}
        <div className="pg-flight-controls">
          <button
            type="button"
            onClick={() => {
              if (time >= recording.duration) setTime(0);
              setPlaying((p) => !p);
            }}
            aria-label={playing ? "Pause" : "Play"}
          >
            {playing ? "❚❚" : "▶"}
          </button>
          <input
            type="range"
            min={0}
            max={Math.max(recording.duration, 0.1)}
            step={0.05}
            value={time}
            onChange={(e) => {
              setTime(Number(e.target.value));
            }}
            aria-label="Flight time"
          />
          <select value={speed} onChange={(e) => setSpeed(Number(e.target.value))} aria-label="Replay speed">
            {[0.5, 1, 2, 4, 8].map((s) => (
              <option key={s} value={s}>
                {s === 0.5 ? "½" : s}×
              </option>
            ))}
          </select>
        </div>
      </div>
    </section>
  );
}
