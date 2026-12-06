"use client";

import { useMemo, useState } from "react";

type Frame = {
  ms: number;
  button: boolean;
  stable: boolean;
  led: boolean;
  adc: number;
  temp: number;
  humidity: number;
  lux: number;
  bus: string;
};

function framesFromCSV(csv: string | undefined): Frame[] {
  if (!csv) return [];
  const [header, ...rows] = csv.trimEnd().split("\n");
  if (header !== "ms,button,debounced_button,led,adc,temp_c,humidity_pct,lux,bus" || rows.length > 256) return [];
  const frames: Frame[] = [];
  for (const row of rows) {
    const [ms, button, stable, led, adc, temp, humidity, lux, bus, extra] = row.split(",");
    if (extra !== undefined || ![button, stable, led].every((v) => v === "true" || v === "false") ||
        ![ms, adc, temp, humidity, lux].every((v) => v && Number.isFinite(Number(v))) ||
        (bus !== "i2c-ok" && bus !== "i2c-frame-error")) return [];
    frames.push({ ms: Number(ms), button: button === "true", stable: stable === "true", led: led === "true",
      adc: Number(adc), temp: Number(temp), humidity: Number(humidity), lux: Number(lux), bus });
  }
  return frames;
}

export function VirtualDeviceBoard({ csv }: { csv?: string }) {
  const frames = useMemo(() => framesFromCSV(csv), [csv]);
  const [index, setIndex] = useState(0);
  const frame = frames[Math.min(index, frames.length - 1)];
  return (
    <section className="pg-shared-result pg-device-board" aria-labelledby="device-replay-title">
      <h2 id="device-replay-title">Virtual board replay</h2>
      {frame ? (
        <>
          <label>
            Sample {Math.min(index + 1, frames.length)} of {frames.length} · {frame.ms} ms{" "}
            <input type="range" min={0} max={frames.length - 1} value={Math.min(index, frames.length - 1)} onChange={(event) => setIndex(event.target.valueAsNumber)} />
          </label>
          <dl>
            <dt>Button · debounced</dt><dd>{frame.button ? "Pressed" : "Released"} · {frame.stable ? "Pressed" : "Released"}</dd>
            <dt>LED</dt><dd>{frame.led ? "On" : "Off"}</dd>
            <dt>Analog input</dt><dd>{frame.adc} / 1023 ADC counts</dd>
            <dt>Sensor readings</dt><dd>{frame.temp} °C · {frame.humidity}% RH · {frame.lux} lux</dd>
            <dt>I²C bus</dt><dd>{frame.bus === "i2c-ok" ? "Valid frame" : "Frame error · previous values held"}</dd>
          </dl>
        </>
      ) : (
        <p>{csv ? "The output does not match the virtual board CSV format." : "Press Run to see values produced by Go. Edit device-scenario.json to change the button, analog input, or a sensor frame."}</p>
      )}
    </section>
  );
}
