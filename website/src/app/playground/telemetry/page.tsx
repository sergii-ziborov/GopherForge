import type { Metadata } from "next";
import source from "@/content/telemetry-demo.json";
import { Playground } from "@/components/Playground";
import { sqliteDriver, templateByID } from "@/lib/playground-templates";
import "../playground.css";

export const metadata: Metadata = {
  title: "Gin + SQLite telemetry demo",
  description: "Query a real local SQLite database through a Gin-compatible API in Playground.",
};

export default function TelemetryDemoPage() {
  const gin = templateByID.get("gin-api")!;
  const vendor = Object.fromEntries(Object.entries(gin.files).filter(([file]) => file.startsWith("vendor/")));
  const ginRequirement = gin.files["go.mod"].split("\n").find((line) => line.startsWith("require "))!.slice(8);
  const files = {
    ...vendor,
    ...sqliteDriver.files,
    "go.mod": `module telemetry-demo\n\ngo 1.27\n\nrequire (\n\t${ginRequirement}\n\t${sqliteDriver.module} ${sqliteDriver.version}\n)\n`,
    "vendor/modules.txt": gin.files["vendor/modules.txt"] + sqliteDriver.modulesStanza,
    "main.go": source.main,
  };
  return (
    <>
      <p className="page">Run this project to query a local SQLite database through the Gin-compatible teaching adapter. The requests use an in-process recorder. Open Files to inspect telemetry-demo.db.</p>
      <Playground project={{ id: "gin.sqlite-telemetry", title: "Gin + SQLite telemetry", href: "/playground/telemetry", files }} />
    </>
  );
}
