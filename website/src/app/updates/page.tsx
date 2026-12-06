import { pageMetadata } from "@/lib/page-metadata";
import type { Metadata } from "next";
import Link from "next/link";
import { releases } from "@/lib/releases";
export const metadata: Metadata = pageMetadata(
  "/updates",
  "Version history",
  "GopherForge release history: App Store 1.3.8 designs SQLite tables and edits relationships in a diagram. Internal TestFlight 1.3.9 expands Drones with Go.",
);
export default function Updates() {
  return (
    <article className="page article">
      <p className="eyebrow">BUILT ONE USEFUL CHANGE AT A TIME</p>
      <h1>
        What’s new.
        <br />
        <em>What’s next.</em>
      </h1>
      <section className="release" id="v139">
        <span className="release-badge">
          NATIVE {releases.beta.version} ({releases.beta.build}) ·{" "}
          {releases.beta.status.toUpperCase()}
        </span>
        <h2>Drones with Go reaches 42 lessons, and course shortcuts open directly.</h2>
        <p>
          In Learn, tap a course under Jump to a course to open its units or its
          download screen. Drones with Go adds four offline labs for reading
          sensor traces, recording a flight to CSV, handling a missing
          measurement and comparing replays.
        </p>
        <p>
          The <Link href="/courses/drones">Drones with Go course</Link> gains two
          units. Autonomy covers rangefinders and lidar scans, reactive
          avoidance, potential fields and gap following, orbiting a structure
          at a constant standoff, occupancy grids, planning in configuration
          space, behaviour trees, precision landing on a beacon and flying
          without GPS. Operations covers radio range and link loss, flight logs,
          energy planning, preflight checks as code, Remote ID, strategic
          deconfliction, a fleet backend, property-based flight tests and
          incident analysis.
        </p>
        <p>
          The flight simulator now has obstacles that a rangefinder can measure,
          landing pads with a beacon, a radio link with limited range and a
          link-loss failsafe, and GPS outages that make the drone drift with the
          wind. The replay draws obstacles, pads and the link range. The 19
          earlier lessons fly exactly as before.
        </p>
        <p>
          The DevOps terminal, in the app and on the{" "}
          <Link href="/terminal">web</Link>, now handles much more of what
          tutorials type: kubectl diff, kustomize, explain, exec with pipes,
          static PersistentVolumes and the tutorials&apos; image tags; helm
          --wait and --atomic, dependencies and packages; docker HEALTHCHECK,
          networks, volumes and --format; git rebase, cherry-pick, revert,
          reflog, blame and log --graph; and shell arrays, trap, jq and yq. It
          is still a simulation that runs on the device.
        </p>
      </section>
      <section className="release" id="v138">
        <span className="release-badge">
          APP STORE 1.3.8 (64)
        </span>
        <h2>Design SQLite tables, and edit relationships in the diagram.</h2>
        <p>
          A new table is designed column by column: each column gets its own
          type (INTEGER, TEXT, REAL, NUMERIC, BLOB, BOOLEAN, DATE or DATETIME),
          a primary key, AUTOINCREMENT, NOT NULL, UNIQUE, a default and a link
          to another table, and the table can be STRICT or WITHOUT ROWID. The
          CREATE TABLE it makes is shown as you go.
        </p>
        <p>
          In the relationship diagram, Link mode draws a foreign key: tap the
          column that holds the key, then the table it points at. Tap a table
          to list its links and change their ON DELETE and ON UPDATE rules, or
          delete them. Structure can do the same, and renames, retypes and
          deletes columns.
        </p>
        <p>
          SQLite cannot change a key or a column&apos;s type in place, so those
          changes rebuild the table the way SQLite documents it, in one
          transaction: the rows, indexes, triggers and AUTOINCREMENT counter
          are kept, and if a row does not fit, nothing changes and the message
          says which rows.
        </p>
      </section>
      <section className="release" id="v137">
        <span className="release-badge muted">APP STORE 1.3.7 (63)</span>
        <h2>A Kubernetes course with a simulated cluster, Go for drones, and a full SQLite browser.</h2>
        <p>
          The <Link href="/courses/kubernetes">Kubernetes course</Link> has 30
          lessons in five units, from Pods and Deployments to Services, Ingress,
          NetworkPolicy, ConfigMaps, autoscaling and node maintenance. Every
          lesson ends in the DevOps terminal, which now carries a simulated
          cluster: a scheduler, rolling updates, probes, CrashLoopBackOff,
          endpoints and simulated traffic, plus Docker, Git, Helm and systemd
          commands. Ten graded cluster labs and a free cluster playground go
          with it. It is a teaching
          model, not Kubernetes, and it runs on the device.
        </p>
        <p>
          The <Link href="/courses/drones">Drones with Go course</Link> uses a
          bundled flight simulator, <code>gopherforge.app/drone</code>: thrust,
          drag, wind, a battery, an autopilot and failsafes. Programs record
          their flights, and Output replays them as an animation. A new{" "}
          <Link href="/templates/drone-flight">Drone flight template</Link>{" "}
          flies a survey square in a crosswind.
        </p>
        <p>
          The database browser grows into a full SQLite tool: edit, add and
          delete rows, search, filter and sort, pick foreign keys from the
          parent table, manage keys and indexes, add columns, see how tables
          relate in an automatic diagram, and search across tables, fields and
          data. The SQL console highlights syntax and completes keywords,
          tables and columns. Learn lists every dedicated course at the top,
          with the new ones marked.
        </p>
        <p>
          You do not have to wait: the lessons are on the web, the labs run in
          the <Link href="/terminal">browser terminal</Link>, and the drone
          template flies and replays in the <a href="/playground">Playground</a>.
          Apple released 1.3.7 (63) on 2 December 2026; it replaces 1.3.6 (61)
          on the App Store.
        </p>
      </section>
      <section className="release" id="v136">
        <span className="release-badge muted">APP STORE 1.3.6 (61)</span>
        <h2>SQLite on iPhone and iPad, and databases in Files.</h2>
        <p>
          On devices, every SQLite open in 1.3.5 failed with “unable to open
          database file”, in Go programs, new databases and the database
          browser alike. 1.3.6 fixes it. Files gains a Databases section with
          the project&apos;s SQLite files beside its source: tap one to browse
          its tables or run SQL. Add → New database creates one and adds the
          bundled <code>gopherforge.app/sqlite</code> driver to the project if
          it is missing, and the SQLite app template starts with its tasks.db
          listed.
        </p>
        <p>
          Apple released 1.3.6 (61) on 1 December 2026; it replaces 1.3.5 (59)
          on the App Store.
        </p>
      </section>
      <section className="release" id="v135">
        <span className="release-badge muted">APP STORE 1.3.5 (59)</span>
        <h2>Project templates, SQLite projects and a SQLite course.</h2>
        <p>
          New projects can start from seven more{" "}
          <Link href="/templates">project templates</Link>: a Gin REST API on
          the bundled Gin-compatible subset, a net/http JSON API, a chi router,
          a Cobra CLI, a static website, generic collections and a SQLite app.
          The chi and Cobra templates download their modules on the first build;
          the others work offline.
        </p>
        <p>
          Go programs can use SQLite through the bundled{" "}
          <code>gopherforge.app/sqlite</code> database/sql driver, backed by the
          system SQLite. Databases a program writes under <code>/sandbox</code>{" "}
          are kept with the project. Project → Databases… opens a database
          browser for the project with tables, rows, schema and a SQL console,
          and imports and exports databases through Files. The{" "}
          <Link href="/templates/sqlite-app">SQLite app template</Link> is a
          complete starting point, and the 19-lesson{" "}
          <Link href="/courses/sqlite">SQLite course</Link> becomes its own
          download. Every lesson is already free on the web.
        </p>
        <p>
          Importing from GitHub can search repositories by name and shows stars,
          forks, licence and last update. Auto, Light and Dark appearance now
          applies immediately, without a relaunch, and two dark-only palettes
          join the themes: Neon Ember and Sodium Haze.
        </p>
        <p>
          Apple released 1.3.5 (59) after review on 30 November 2026; it
          replaces 1.3.4 (58) on the App Store.
        </p>
        <Link className="button" href="/templates">
          Browse the project templates →
        </Link>
      </section>
      <section className="release" id="v134">
        <span className="release-badge muted">APP STORE 1.3.4 (58)</span>
        <h2>Four dedicated courses: Gin, blockchain, security and games.</h2>
        <p>
          Gin grows from six lessons to 53 in five units: foundations,
          production middleware, a complete REST API with tests, data access and
          Gin in the wider system. Blockchain infrastructure has 20 lessons,
          Secure Go services 19 and the new Game development in Go course 16.
          Every new lesson has a runnable Go program checked against its exact
          output.
        </p>
        <p>
          Each course is its own download on Learn and has its own path below
          the Go course; a downloaded course opens right away. The Go course
          download no longer carries these units; an older installed copy keeps
          them until you update it, and progress stays with the same lesson IDs.
          All lessons are free on the web.
        </p>
        <p>
          Apple released 1.3.4 (58) after review; it replaces 1.3.3 (56) on the
          App Store.
        </p>
        <Link className="button" href="/courses">
          Open the dedicated courses →
        </Link>
      </section>
      <section className="release" id="web20261105">
        <span className="release-badge muted">5 NOVEMBER 2026 · WEBSITE</span>
        <h2>A full Go workspace in your browser.</h2>
        <p>
          Run, Test, Check, Format and build WASI programs locally. The new IDE
          adds a searchable file tree, resizable output, source debugging with
          breakpoints, steps, stack and locals, and verified public Go
          dependency preparation. Encrypted browser rooms merge simultaneous
          edits with shared cursors and recoverable files. Compatible native/MCP
          rooms remain available. The expanded guide explains both workflows,
          Settings, storage, execution limits and recovery.
        </p>
        <p>
          GopherForge now has its own JavaScript MCP companion. It connects an
          agent to an encrypted room, keeps the AES key on the agent&apos;s
          machine, shows its named cursor and publishes encrypted edits and
          local Run/Test requests. The website offers a verified npm archive and{" "}
          <Link href="/guide/mcp">complete connection instructions</Link>.
        </p>
        <a className="button" href="/playground">
          Try the Go Playground →
        </a>
      </section>
      <section className="release" id="v133">
        <p>
          The 6 November web lesson audit improves self-checks in 48 readings,
          updates the encrypted agent workflow and adds a downloadable,
          independently tested{" "}
          <Link href="/learn/devops.delivery-loop">Go DevOps capstone</Link>.
          These refinements first appeared in native TestFlight build 53 and are
          included in 1.3.3 (56) and later.
        </p>
        <span className="release-badge muted">APP STORE 1.3.3 (56)</span>
        <h2>Complete offline courses. A local DevOps terminal.</h2>
        <p>
          Open Learn → Course downloads to deliberately install the complete Go,
          DevOps or Interview course. Export or import a whole course file;
          removing study content keeps progress, bookmarks, drafts and lab
          files. Lessons never fetch their content automatically. The app
          verifies the complete version, size and checksum before installation.
          <Link href="/downloads"> Course files and instructions →</Link>
        </p>
        <p>
          The separate DevOps area has 34 readings across four units, six local
          terminal labs and a free shell playground. Commands modify private
          files and execute bounded pipelines, conditions and scripts. The
          sandbox has no network or host processes; Docker, kubectl and SSH
          exercises need your own disposable native environment.
        </p>
        <p>
          This version adds encrypted live rooms compatible with the browser,
          nickname prompts, named cursors, recent changes and file recovery.
          Playground gains source Debug, Check, Format and explicit dependency
          preparation with local package storage. Receiving an edit or MCP
          request never starts execution.
        </p>
        <p>
          The DevOps path covers operational Go CLIs, reconciliation, verified
          CI/CD, SLOs, incident response and preserving accepted writes during
          recovery. New lessons explain IAM trust, infrastructure state and
          caller-specific DNS/TLS diagnosis. The course has 229 teaching
          lessons, 182 readings and 22 prediction challenges across 29 units.
          Existing lesson IDs and progress remain valid.
        </p>
        <p>
          Apple released 1.3.3 (56) after review; 1.3.4 (58) has since replaced
          it on the App Store.
        </p>
        <a className="button" href="/learn/units/devops">
          Study Go for DevOps →
        </a>
      </section>
      <section className="release" id="v132">
        <span className="release-badge muted">EARLIER NATIVE RELEASE</span>
        <h2>
          GopherForge 1.3.2 <small>build 51</small>
        </h2>
        <p>
          Version 1.3.2 adds a guest Playground for people and AI, a Streamable
          HTTP MCP server for Claude/Codex, and explicit read-only progress
          links for teachers and assistants. Run/Test is local to the native
          device whose person presses the button; other participants receive
          Output.
        </p>
        <p>
          Explore Gin middleware and request ownership, blockchain package
          choices and reorg-safe indexing, service security,
          transaction/outbox/saga design, gRPC, Kafka and production clean code.
          Architecture &amp; clean code now contains four units and 40 lessons.
          Existing progress IDs and the twelve interactive algorithm labs are
          retained.
        </p>
        <p>
          Room expiry, source revisions, local copies and provider boundaries
          are explained in the MCP guide.
        </p>
        <Link className="button" href="/learn?direction=design">
          Explore the expanded learning map →
        </Link>
      </section>
      <section className="release" id="v131">
        <span className="release-badge muted">EARLIER NATIVE RELEASE</span>
        <h2>
          GopherForge 1.3.1 <small>build 49</small>
        </h2>
        <p>
          Apple released 1.3.1 after review. The course includes 220 teaching
          lessons, 173 readings and 22 prediction challenges across 28 units,
          plus 132 interview guides. Offline React, the source debugger, direct
          web previews, source recovery and saved Continue places are included.
        </p>
        <Link className="button" href="/learn">
          Explore the course →
        </Link>
      </section>
      <section className="release" id="v130">
        <span className="release-badge muted">
          EARLIER TESTFLIGHT · SUPERSEDED BY 1.3.1
        </span>
        <h2>
          GopherForge 1.3.0 <small>build 48</small>
        </h2>
        <p>
          Build a React interface offline and trace your Go program one
          statement at a time. These workbench features first appeared in the
          1.3.0 beta and are included in 1.3.1 (49), which replaces that review
          candidate. The App Store now distributes {releases.public.version}.
        </p>
        <ul>
          <li>
            Build &amp; Preview directly from Output, full-screen and reload
            controls, project archive sharing, and device-only browser/address
            actions for static previews. Isolated React origins remain inside
            GopherForge.
          </li>
          <li>
            Restored lesson drafts and pre-solution source, assistance-aware
            attempts, direct Practice access, and safer Files library
            restoration. Exact GitHub commit snapshots and visible import
            omissions; strict terminal validation preserves what a command
            actually means.
          </li>
          <li>
            Documented npm install/build/preview commands, bundled esbuild WASI
            and a fixed React catalog. No Node server, Bun or registry
            downloads.
          </li>
          <li>
            Optional local Go API paths through the educational Gin-compatible
            adapter. Real handlers execute with bounded request replay; no
            sockets or cloud runtime.
          </li>
          <li>
            Tap a Go line number for a breakpoint. Run executes normally without
            breakpoints and automatically starts the source debugger when they
            exist.
          </li>
          <li>
            Continue, Into/Over/Out, Stop, an own-source call stack and
            current-frame local values. Breakpoints persist per project; saved
            source is unchanged.
          </li>
        </ul>
        <p>
          External React + Gin source was used only for interoperability
          verification and is not bundled as an app example. TestFlight access
          is private; there is no public invitation link.
        </p>
        <Link className="button" href="/guide#offline-react">
          Read the beta walkthrough →
        </Link>
      </section>
      <section className="release" id="v120">
        <span className="release-badge muted">AVAILABLE ON THE APP STORE</span>
        <h2>
          GopherForge 1.2.0 <small>build 45</small>
        </h2>
        <p>
          The expanded library has 186 teaching lessons, 139 worked readings and
          22 prediction challenges in 23 units. Existing lesson identifiers and
          local progress are preserved.
        </p>
        <ul>
          <li>
            Fifteen new readings: JSON v2 contracts and input policy;
            WaitGroup.Go, synctest and errgroup; SQL pool and transaction
            ownership; practical Go coding-agent workflows.
          </li>
          <li>
            Four new interactive labs: topological sorting, union-find, LRU
            eviction and merging intervals. Interview now contains 92 guides and
            12 labs with 36 scenarios.
          </li>
          <li>
            Corrected generic Stack.Pop reference retention, numeric Sum
            constraints and the three range-over-function signatures.
          </li>
          <li>
            A new dark teal gopher icon, refreshed learning screenshots and a
            complete app guide.
          </li>
        </ul>
        <p>
          Status checked {releases.checkedOn}. The App Store currently
          distributes {releases.public.version}. New web lessons explain native
          external tools; they do not add networking, AI services or database
          servers to the app sandbox.
        </p>
        <Link className="button" href="/guide">
          Read the complete app guide →
        </Link>
      </section>
      <section className="release" id="v116">
        <span className="release-badge muted">AVAILABLE ON THE APP STORE</span>
        <h2>
          GopherForge 1.1.6 <small>build 44</small>
        </h2>
        <p>
          Two worked readings cover borrowed bytes.Buffer and Scanner data,
          owned results, sync.Pool lifetimes, oversize retention and parallel
          tests. This release contains 171 teaching lessons, 124 readings and 22
          prediction challenges in 21 units.
        </p>
        <Link
          className="button secondary"
          href="/learn/stdlib.borrowed-buffers"
        >
          Trace buffer ownership →
        </Link>
      </section>
      <section className="release" id="v115">
        <span className="release-badge muted">AVAILABLE ON THE APP STORE</span>
        <h2>
          GopherForge 1.1.5 <small>build 43</small>
        </h2>
        <p>
          Continue returns to your last course lesson or interview guide.
          Learning progress, completion evidence and your selected study area
          persist locally across relaunches. Version 1.1.5 is available on the
          App Store. Status checked 23 October 2026.
        </p>
        <ul>
          <li>Separate saved places for Course and Interview.</li>
          <li>
            Course and Interview share the same study layout. Duplicate
            Projects, Learn and Settings root headings are removed to give
            content more room. Store learning screenshots now reflect this
            layout.
          </li>
          <li>
            Completion and compiler evidence survive practice-history pruning.
          </li>
          <li>
            Eight Go coding-agent guides cover Codex, Claude, Cursor, API
            validation, security and concurrency review.
          </li>
        </ul>
        <p>
          The website already offers Continue from the home page and course
          maps, including the last reading section. Web and app progress remain
          separate; no account is needed.
        </p>
        <Link className="button" href="/interview/ai.workflow">
          Work with Go coding agents →
        </Link>
      </section>
      <section className="release" id="v114">
        <span className="release-badge muted">
          AVAILABLE ON THE APP STORE · WEB AVAILABLE
        </span>
        <h2>
          GopherForge 1.1.4 <small>build 39</small>
        </h2>
        <p>
          The library now has 169 teaching lessons in 21 units, including 122
          readings, plus 22 prediction challenges. New material is available on
          the web and in native 1.1.4, now published on the App Store.
        </p>
        <ul>
          <li>
            A separate Interview area with 88 worked guides across 12 topics and
            four difficulty levels. Eight algorithm labs provide 24 scenarios
            and 111 computed steps, plus Go code, worked exercises and local
            self-assessment.
          </li>
          <li>
            Six MongoDB lessons: shared clients, query indexes, atomic writes,
            transaction retries, cursor ownership and pool saturation.
          </li>
          <li>
            Six Redis lessons: bounded clients, cache-aside, pipelines, leases,
            consumer groups, memory pressure and ambiguous write outcomes.
          </li>
          <li>
            Twelve additional module/tooling readings: version graphs, private
            modules, workspaces, vendor and embed, parallel tests, benchmarks,
            profiles, build capacity, pinned tools, fuzzing and startup
            ownership.
          </li>
          <li>
            Native code and lessons gain scrollable end space and a transparent
            lower edge around the floating navigation controls.
          </li>
        </ul>
        <Link className="button secondary" href="/interview">
          Prepare for an interview →
        </Link>
        <Link className="button" href="/learn?direction=tooling">
          Explore Around Go →
        </Link>
      </section>
      <section className="release" id="next-release">
        <span className="release-badge muted">AVAILABLE ON THE APP STORE</span>
        <h2>
          GopherForge 1.1.3 <small>build 37</small>
        </h2>
        <p>
          This native update includes the expanded course: 145 teaching lessons
          in 20 units, including 98 readings, plus 22 prediction challenges. The
          update has passed App Review and released automatically. Version 1.1.3
          is an earlier public release; later updates are listed above.
        </p>
        <ul>
          <li>
            19 architecture lessons, now expanded with package layout,
            transactions, failure recovery, testing and migration decisions.
          </li>
          <li>
            Eight deeper clean-code lessons on naming, interfaces, errors,
            ownership, configuration, testing, refactoring and SOLID in Go.
          </li>
          <li>
            All 23 classic design patterns and six concurrent Go patterns.
          </li>
          <li>
            53 complete worked programs and 56 design diagrams; architecture
            comparison across three scenarios with editorial fit ratings.
          </li>
        </ul>
        <figure className="native-preview">
          <a href="/images/architecture-comparison.png">
            <img
              src="/images/architecture-comparison.png"
              width="2064"
              height="2752"
              loading="lazy"
              alt="Native iPad development build comparing Go architecture approaches for a small tool or CLI"
            />
          </a>
          <figcaption>
            Native 1.1.3 preview. The web course is available now.
          </figcaption>
        </figure>
        <Link className="button" href="/learn">
          Explore the expanded course →
        </Link>
      </section>
      <section className="release" id="coming-next">
        <span className="release-badge">PREVIOUS RELEASE</span>
        <h2 id="v112">
          GopherForge 1.1.2 <small>build 36</small>
        </h2>
        <p>
          The approved version has released automatically. The course has 92
          teaching lessons across 15 units, alongside 22 prediction challenges.
        </p>
        <ul>
          <li>
            25 practical Around Go lessons: command line (11), containers (6)
            and Kubernetes (8).
          </li>
          <li>
            Actual commands, Bash and YAML highlighting, worked examples and
            pitfalls.
          </li>
          <li>
            Explicit Finish review action, smaller learned-pair boards and
            multi-round sessions.
          </li>
          <li>
            Conventional iPhone landscape controls stay fixed when the keyboard
            opens.
          </li>
        </ul>
      </section>
      <section className="release">
        <span className="eyebrow">RELEASED 18 OCTOBER 2026</span>
        <h2 id="v111">GopherForge 1.1.1</h2>
        <p>
          Dependency preparation uses versions declared in go.mod, with clearer
          download errors and retry handling. Settings can clear downloaded
          package storage while keeping user code. Workspace layout and review
          practice improved.
        </p>
      </section>
      <section className="release">
        <span className="eyebrow">RELEASED 13 OCTOBER 2026</span>
        <h2 id="v11">GopherForge 1.1</h2>
        <p>
          Adaptive Duo layouts, collapsible Files navigation, keyboard helper
          visibility and Terminal-to-Code spacing fixes. All 47 original
          teaching lessons and 22 prediction challenges gained authored visual
          guides. Embedded code scrolls with the lesson; expanded code scrolls
          independently.
        </p>
      </section>
      <section className="release">
        <h2 id="v101">GopherForge 1.0.1</h2>
        <p>
          The App Store preview opens with Go code, and Settings includes app
          rating.
        </p>
      </section>
      <section className="release">
        <span className="eyebrow">RELEASED 6 OCTOBER 2026</span>
        <h2 id="v10">GopherForge 1.0</h2>
        <p>
          The original native Go workspace for iPhone and iPad: local toolchain,
          lessons, tests and Concurrency Lab.
        </p>
      </section>
    </article>
  );
}
