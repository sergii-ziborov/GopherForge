import { HolidayArt } from "./holiday";
import { AppPrice } from "@/components/AppPrice";
import { releases } from "@/lib/releases";
import { news, newsURL } from "@/lib/news";
import { StudyContinue } from "@/components/StudyContinue";
import { interview } from "@/lib/interview";
import Link from "next/link";
import { appStore, github, lessons, units, readings } from "@/lib/course";
import { posts } from "@/lib/posts";
import { Code } from "@/components/Code";
import { EditorialIllustration } from "@/components/EditorialIllustration";
import { StructuredData } from "@/components/StructuredData";
const heroCode = `package main\n\nimport "fmt"\n\nfunc main() {\n    ideas := []string{"learn", "build", "understand"}\n    for _, idea := range ideas {\n        fmt.Println("Go", idea)\n    }\n}`;
export default function Home() {
  return (
    <>
      <StudyContinue
        course={lessons.map(({ id, title }) => ({ id, title }))}
        interview={interview.questions.map(({ id, title }) => ({ id, title }))}
      />
      <section className="hero page">
        <div className="hero-copy">
          <p className="eyebrow">
            <span className="status-dot" />
            GO BEYOND THE TUTORIAL
          </p>
          <p className="season-kicker">New Year. New Skills.</p>
          <h1>
            Write Go.
            <br />
            Learn Go.
            <br />
            <em>Make it Go.</em>
          </h1>
          <p>
            A Go compiler for iPhone, iPad and your browser, with a practical
            learning library. Write real projects, debug locally and build your
            understanding one lesson at a time.
          </p>
          <div className="hero-actions">
            <Link href="/learn" className="button">
              Explore the free course <span>→</span>
            </Link>
            <a href={appStore} className="button secondary">
              Get the iOS app ↗
            </a>
          </div>
          <p className="small-note season-outside">
            Free web lessons. iOS app: <AppPrice /> · one-time U.S. purchase.
            Regional prices vary.
          </p>
          <p className="season-during"><a href={appStore}>View price on the App Store</a></p>
          <p className="small-note">
            Browser Playground: encrypted collaboration and GopherForge MCP.
            Native encrypted rooms: App Store {releases.public.version}.{" "}
            <Link href="/guide/mcp">Connect your AI agent →</Link>
          </p>
          <p className="small-note">
            Try <a href="/playground/lesson/drones.architecture">a virtual flight</a>,{" "}
            the <a href="/playground/device">Virtual Device Lab</a>, or{" "}
            <a href="/playground/telemetry">Gin + SQLite telemetry</a>.
          </p>
        </div>
        <HolidayArt />
        <div className="hero-workbench season-standard-hero">
          <div className="window-bar">
            <span>
              <i />
              <i />
              <i />
            </span>
            <span>main.go</span>
            <span>Go 1.27.1</span>
          </div>
          <Code code={heroCode} />
          <div className="terminal-output">
            <span>OUTPUT</span>
            <pre>
              Go learn{"\n"}Go build{"\n"}Go understand
            </pre>
            <span className="terminal-status">● Example output</span>
          </div>
          <div className="hero-caption">
            <span>A little curiosity. A real toolchain.</span>
            <span>_</span>
          </div>
        </div>
      </section>
      <section className="stats-band">
        <div>
          <strong>{lessons.length}</strong>
          <span>lessons & challenges</span>
        </div>
        <div>
          <strong>{units.length}</strong>
          <span>focused units</span>
        </div>
        <div>
          <strong>{readings.length}</strong>
          <span>in-depth readings</span>
        </div>
        <div>
          <strong>0</strong>
          <span>accounts required to learn</span>
        </div>
      </section>
      <section className="page section-space">
        <div className="section-heading">
          <div>
            <p className="eyebrow">FOLLOW YOUR CURIOSITY</p>
            <h2>
              Start small.
              <br />
              <em>Go as deep as you like.</em>
            </h2>
          </div>
          <Link href="/learn" className="text-link">
            Browse the whole course ↗
          </Link>
        </div>
        <div className="path-grid">
          {[
            {
              n: "01",
              image: "slices-hero" as const,
              title: "Build your Go foundation",
              body: "Values, control flow, slices, errors and packages. Understand the rules behind the syntax.",
              unit: "core",
              label: "Start with the basics",
            },
            {
              n: "02",
              image: "gopls24-detail" as const,
              title: "Make the design deliberate",
              body: "Compare architectures, read clean Go, and apply patterns with a reason and a tradeoff.",
              unit: "architecture",
              label: "Explore architecture",
            },
            {
              n: "03",
              image: "rebuild-hero" as const,
              title: "Know the environment",
              body: "Bash, Git, Docker, Kubernetes, SQL, MongoDB, Redis and coding agents. Understand the environment around your Go program.",
              unit: "operations",
              label: "Explore the tooling",
            },
          ].map((p) => (
            <Link
              className="path-card"
              href={`/learn?unit=${p.unit}`}
              key={p.n}
            >
              <EditorialIllustration
                id={p.image}
                sizes="(max-width: 760px) calc(100vw - 98px), (max-width: 1240px) 28vw, 312px"
              />
              <span>{p.n} / LEARNING PATH</span>
              <h3>{p.title}</h3>
              <p>{p.body}</p>
              <strong>{p.label} →</strong>
            </Link>
          ))}
        </div>
        <div className="comparison-link">
          <div>
            <h3>Which architecture fits your project?</h3>
            <p>
              Compare 17 approaches across a CLI, a domain-rich app and
              independent services. Read the tradeoffs beside the score.
            </p>
          </div>
          <Link className="button secondary" href="/architectures">
            Compare approaches →
          </Link>
        </div>
      </section>
      <section className="page section-space interview-preview">
        <p className="eyebrow">NEXT LEVEL · INTERVIEW PREPARATION</p>
        <h2>
          From syntax to
          <br />
          <em>engineering judgment.</em>
        </h2>
        <p>
          {interview.questions.length} worked guides across{" "}
          {interview.topics.length} topics, from junior foundations to systems
          tradeoffs. Trace {interview.demonstrations.length} algorithms
          interactively, then practice concurrency, MongoDB, Redis, Docker,
          Kubernetes and Go workflows with Claude Code, Codex and Cursor.
        </p>
        <Link className="button" href="/interview">
          Open interview preparation →
        </Link>
      </section>
      <section className="app-section">
        <div className="page app-grid">
          <div className="app-image">
            <img
              src="/images/workbench.png"
              alt="GopherForge native iPhone workbench showing highlighted Go source code"
              width="1320"
              height="2868"
              loading="lazy"
            />
          </div>
          <div>
            <p className="eyebrow">THE WORKBENCH IN YOUR POCKET</p>
            <h2>
              Real Go.
              <br />
              <em>Wherever you are.</em>
            </h2>
            <p>
              Write, compile, run, test, vet and format with a bundled Go 1.27.1
              toolchain. Keep your projects on iPhone or iPad, import from
              GitHub, and work locally once dependencies are present.
            </p>
            <ul className="feature-list">
              <li>
                <strong>Built for the screen you have.</strong> Native iPhone,
                iPad and adaptive Duo layouts.
              </li>
              <li>
                <strong>More than a code editor.</strong> Project files, tests,
                concurrency timelines and idiom guidance.
              </li>
              <li>
                <strong>Your code, on your device.</strong> Compilation happens
                locally in the app.
              </li>
              <li>
                <strong>Start from a tested template.</strong> Gin, chi,
                net/http, Cobra, generics, SQLite, a static site, a worker pool
                and more, each compiled, run and tested before it shipped.{" "}
                <Link href="/templates">Browse project templates</Link>
              </li>
              <li>
                <strong>SQLite in your projects.</strong> database/sql through
                the bundled <code>gopherforge.app/sqlite</code> driver,
                databases kept with the project and a database browser for each
                project.{" "}
                <Link href="/courses/sqlite">Learn SQLite with Go</Link>
              </li>
            </ul>
            <div className="hero-actions">
              <a href={appStore} className="button">
                View on the App Store ↗
              </a>
              <Link className="text-link" href="/guide">
                Read the complete app guide
              </Link>
            </div>
            <div className="app-price" id="pricing">
              <AppPrice />
              <span>One-time purchase · U.S. App Store</span>
              <p>
                No subscription or in-app purchases. Regional prices and taxes
                vary; the App Store shows your final local price. Web lessons
                and interview preparation are free.
              </p>
            </div>
            <p className="small-note">
              App Store version {releases.public.version} is available now, with
              project templates, SQLite projects, encrypted live rooms, complete
              course downloads and dedicated Gin, SQLite, blockchain, security
              and game-development courses. Its SQLite tools include table
              design and an editable relationships diagram. The{" "}
              <Link href="/courses/kubernetes">Kubernetes</Link> and{" "}
              <Link href="/courses/drones">Drones with Go</Link> courses are
              free on the web and available offline in the app. See{" "}
              <Link href="/updates">version history</Link>.
            </p>
          </div>
        </div>
      </section>
      <section className="page section-space">
        <div className="section-heading">
          <div>
            <p className="eyebrow">NEWS & PRACTICAL ANALYSIS</p>
            <h2>
              What changed.
              <br />
              <em>What to do with it.</em>
            </h2>
          </div>
          <Link href="/news" className="text-link">
            All news →
          </Link>
        </div>
        <div className="home-news-list">
          {news.slice(0, 3).map((n) => (
            <article key={n.slug}>
              <p className="card-meta">{n.category}</p>
              <h3>
                <Link href={newsURL(n.slug)}>{n.title}</Link>
              </h3>
              <p>{n.description}</p>
            </article>
          ))}
        </div>
      </section>
      <section className="page section-space">
        <div className="section-heading">
          <div>
            <p className="eyebrow">FIELD NOTES</p>
            <h2>
              Less theory on a shelf.
              <br />
              <em>More ideas you can use.</em>
            </h2>
          </div>
          <Link href="/blog" className="text-link">
            Read all field notes ↗
          </Link>
        </div>
        <div className="blog-grid">
          {posts.slice(0, 3).map((p) => (
            <Link className="blog-tile" href={`/blog/${p.slug}`} key={p.slug}>
              <p className="card-meta">
                {p.category} · {p.readingMinutes} MIN
              </p>
              <h3>{p.title}</h3>
              <p>{p.description}</p>
              <span>Read the note ↗</span>
            </Link>
          ))}
        </div>
      </section>
      <section className="closing page">
        <p className="eyebrow">ONE GOOD NEXT STEP</p>
        <h2>
          You don’t need to know it all.
          <br />
          <em>Just start with one lesson.</em>
        </h2>
        <Link className="button" href="/learn">
          Find your next idea →
        </Link>
        <a href={github} className="text-link">
          Explore the source ↗
        </a>
      </section>
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@graph": [
            {
              "@type": "WebSite",
              "@id": "https://gopherforge.app/#website",
              url: "https://gopherforge.app/",
              name: "GopherForge",
              alternateName: "Gopher Forge",
              inLanguage: "en",
              publisher: { "@id": "https://gopherforge.app/#organization" },
            },
            {
              "@type": "Organization",
              "@id": "https://gopherforge.app/#organization",
              name: "GopherForge",
              url: "https://gopherforge.app/",
              logo: {
                "@type": "ImageObject",
                url: "https://gopherforge.app/images/app-icon.png",
              },
              sameAs: [github, appStore],
            },
            {
              "@type": "SoftwareApplication",
              "@id": "https://gopherforge.app/#native-app",
              name: "GopherForge: Golang Compiler",
              alternateName: ["GopherForge", "GopherForge: Go Compiler"],
              description:
                "On-device Golang compiler and Go IDE for iPhone and iPad, with tests, vet, formatting, a practical course and interview preparation.",
              image: "https://gopherforge.app/images/app-icon.png",
              screenshot: "https://gopherforge.app/images/workbench.png",
              featureList: [
                "Offline on-device Go compilation",
                "Package tests and vet",
                "Go course and saved learning progress",
                "Interview preparation and interactive algorithms",
              ],
              applicationCategory: "DeveloperApplication",
              operatingSystem: "iOS, iPadOS",
              softwareVersion: releases.public.version,
              publisher: { "@id": "https://gopherforge.app/#organization" },
              offers: {
                "@type": "Offer",
                price: releases.priceUSD,
                priceCurrency: "USD",
                url: appStore,
              },
              url: "https://gopherforge.app",
              downloadUrl: appStore,
            },
          ],
        }}
      />
    </>
  );
}
