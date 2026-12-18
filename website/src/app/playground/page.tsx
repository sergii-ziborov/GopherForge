import type { Metadata } from "next";
import "./playground.css";
import { Playground } from "@/components/Playground";
import Link from "next/link";
import { StructuredData } from "@/components/StructuredData";
import { pageMetadata } from "@/lib/page-metadata";
export const metadata: Metadata = pageMetadata(
  "/playground",
  "Online Go Playground & Golang Compiler — Run, Debug & Collaborate",
  "Run, test, debug and format Go (Golang) in your browser. Start from Gin, chi, Cobra, SQLite or drone templates, use Go modules, and code together in encrypted rooms.",
);
export default function PlaygroundPage() {
  return (
    <>
      <Playground />
      <section className="pg-about" aria-labelledby="pg-about-title">
        <p className="eyebrow">GO PLAYGROUND · RUNS ON YOUR DEVICE</p>
        <h2 id="pg-about-title">
          A Go compiler <em>in your browser</em>
        </h2>
        <p className="pg-about-lede">
          Write a real multi-file Go project, run it, test it and step through
          it. The Go 1.27 compiler runs locally in a browser worker, so your
          code is not uploaded until you deliberately share a room. No account
          is needed, and your draft stays in this browser.
        </p>
        <div className="pg-about-grid">
          <div>
            <h3>Files, folders and packages</h3>
            <p>
              Create files, folders and Go packages straight in the file tree.
              New files get the right package clause, test files get a test to
              fill in, and a package is importable as soon as it exists.
            </p>
          </div>
          <div>
            <h3>Templates and SQLite</h3>
            <p>
              Start from the app&apos;s{" "}
              <Link href="/templates">project templates</Link>: a Gin REST API,
              chi, Cobra, net/http and more. Add a SQLite database from the file
              tree, edit its tables and run SQL beside your Go code. Learn it in
              the <Link href="/courses/sqlite">SQLite course</Link>. The Drone
              flight template flies a simulated quadcopter and replays the
              flight under Output.
            </p>
          </div>
          <div>
            <h3>Run, test and debug</h3>
            <p>
              Run with standard input, run go test, check, gofmt and build a
              .wasm file. The debugger pauses at breakpoints and shows the call
              stack and local values.
            </p>
          </div>
          <div>
            <h3>Code together</h3>
            <p>
              Share an end-to-end encrypted one-hour room with named cursors, or
              connect an AI agent through the{" "}
              <Link href="/guide/mcp">GopherForge MCP companion</Link>. Code
              only runs when someone presses Run on their own device.
            </p>
          </div>
        </div>
        <p className="small-note" style={{ marginTop: 28 }}>
          Limits, packages and recovery are in the{" "}
          <Link href="/guide#browser-playground">Playground guide</Link>. New to
          Go? Start with <Link href="/learn/units/core">Go fundamentals</Link>{" "}
          or browse the <Link href="/templates">project templates</Link>.
        </p>
      </section>
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@type": "WebApplication",
          "@id": "https://gopherforge.app/playground#application",
          name: "GopherForge Go Playground",
          url: "https://gopherforge.app/playground",
          applicationCategory: "DeveloperApplication",
          operatingSystem: "Modern web browser with WebAssembly",
          browserRequirements: "JavaScript, WebAssembly and Web Crypto enabled",
          description:
            "Local browser Go compiler, source debugger, tests and encrypted collaboration with a GopherForge MCP agent.",
          isAccessibleForFree: true,
          offers: { "@type": "Offer", price: "0", priceCurrency: "USD" },
          publisher: { "@id": "https://gopherforge.app/#organization" },
        }}
      />
    </>
  );
}
