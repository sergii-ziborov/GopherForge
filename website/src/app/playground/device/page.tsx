import type { Metadata } from "next";
import deviceFiles from "@/content/virtual-device.json";
import { Playground } from "@/components/Playground";
import "../playground.css";

export const metadata: Metadata = {
  title: "Virtual Device Lab",
  description: "Run a Go program against a simulated button, LED, ADC and I²C sensor bus.",
};

export default function VirtualDevicePage() {
  return (
    <Playground project={{
      id: "iot.virtual-device",
      title: "Virtual Device Lab",
      href: "/playground/device",
      files: deviceFiles,
      virtualDevice: true,
    }} />
  );
}
