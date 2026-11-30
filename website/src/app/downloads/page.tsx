import Link from "next/link";
import courses from "@/content/course-downloads.json";
import current from "@/content/course-downloads-1.3.3.json";
import build58 from "@/content/course-downloads-1.3.4-58.json";
import build59 from "@/content/course-downloads-1.3.5-59.json";
import { pageMetadata } from "@/lib/page-metadata";
import { Breadcrumbs } from "@/components/StructuredData";

export const metadata = pageMetadata(
  "/downloads",
  "Complete Go, Gin, SQLite, Security and DevOps Course Downloads",
  "Download complete GopherForge courses for explicit offline installation: Go, DevOps terminal labs, interview preparation and the dedicated Gin, blockchain, security, game-development and SQLite courses. Versioned files with SHA-256 checksums.",
);

type CourseFile = (typeof courses)[number];

function CourseCards({ items }: { items: CourseFile[] }) {
  return (
    <div className="download-grid">
      {items.map((course) => (
        <section className="download-card" key={course.fileName}>
          <h3>{course.title}</h3>
          <p>{course.summary}</p>
          <p>
            {course.interviewCount > 0
              ? `${course.interviewCount} interview guides and 12 algorithm walkthroughs.`
              : `${course.unitCount} units, ${course.teachingCount} teaching lessons${course.challengeCount ? `, ${course.challengeCount} prediction challenges` : ""}${course.labCount ? ` and ${course.labCount} terminal labs` : ""}.`}
          </p>
          <p>
            {(course.byteCount / 1024 / 1024).toFixed(2)} MiB · revision{" "}
            {course.revision}
          </p>
          <p>
            <a
              className="button primary"
              href={`/downloads/courses/${course.fileName}`}
              download
            >
              Download complete course
            </a>
          </p>
          <p>
            <a href={`/downloads/courses/${course.fileName}.sha256`}>
              SHA-256 checksum
            </a>
          </p>
          <code style={{ overflowWrap: "anywhere" }}>{course.sha256}</code>
        </section>
      ))}
    </div>
  );
}

export default function Downloads() {
  const build58Files = new Set(build58.map((c) => c.fileName));
  // Files only 1.3.3 pins; the files it shares with 1.3.4 are listed once.
  const earlier = current.filter((c) => !build58Files.has(c.fileName));
  // 1.3.5 accepts only the files its own bundled catalog pins.
  const build59Files = new Set(build59.map((c) => c.fileName));
  const later = build59.filter((c) => !build58Files.has(c.fileName));
  const next = courses.filter((c) => !build59Files.has(c.fileName));
  return (
    <div className="page downloads-page">
      <Breadcrumbs
        items={[
          { name: "Home", path: "/" },
          { name: "Course downloads", path: "/downloads" },
        ]}
      />
      <h1>Complete course downloads</h1>
      <p>
        Choose a whole course, download it once and study offline. Lessons do
        not fetch their content as you open them.
      </p>
      <p>
        Complete course downloads are part of the App Store app since 1.3.3. The
        current version, 1.3.4 (58), also installs the dedicated Gin,
        blockchain, security and game-development courses. The Go compiler stays
        part of the app.
      </p>
      <h2>For 1.3.4</h2>
      <p>
        Import these files into 1.3.4; the app accepts only the revisions in its
        own pinned catalog. The <Link href="/courses">dedicated courses</Link>{" "}
        are separate downloads, and the Go course revision no longer carries
        their units.
      </p>
      <CourseCards items={build58} />
      {later.length > 0 && (
        <>
          <h2>With 1.3.5, now in App Review</h2>
          <p>
            The <Link href="/courses/sqlite">SQLite course</Link> installs in
            1.3.5, together with project templates, SQLite projects and a
            database browser per project. 1.3.4 (58) does not list it and
            declines the file on import. Every lesson is already readable on the
            web.
          </p>
          <CourseCards items={later} />
        </>
      )}
      {next.length > 0 && (
        <>
          <h2>With the next app update</h2>
          <p>
            These newer revisions install in the app update after 1.3.5. 1.3.5
            (59) accepts only the files above and declines these on import. The
            updated lessons are already readable on the web.
          </p>
          <CourseCards items={next} />
        </>
      )}
      {earlier.length > 0 && (
        <>
          <h2>For 1.3.3</h2>
          <p>
            If you have not updated from 1.3.3 (56), its pinned Go course
            revision is still published here, with the earlier Gin, blockchain
            and security units inside it. The DevOps and Interview files above
            are the same for 1.3.3.
          </p>
          <CourseCards items={earlier} />
        </>
      )}
      <section className="reading-section download-instructions">
        <h2>Install, export and remove</h2>
        <p>
          In the app, open Learn → Course downloads. Choose Download complete
          course, or import the full JSON file from Files. The app verifies the
          version, size and checksum before installing the whole document.
          Interrupted downloads preserve the previous installed version.
        </p>
        <p>
          Export complete course saves a byte-identical copy for later offline
          import. Personal progress, drafts and lab files are kept separately.
          Remove download frees the study content and keeps that personal work.
          New revisions require another explicit complete download.
        </p>
        <h2>What the DevOps terminal executes</h2>
        <p>
          The native terminal playground and six guided labs execute a bounded
          shell subset over private /lab files in WASI. Practice files, quoted
          arguments, variables, redirects, buffered pipelines, conditions and
          scripts. Independent checks inspect the resulting files and artifact
          hashes.
        </p>
        <p>
          The local lab has no network, host processes, Docker, kubectl, SSH or
          package installer. Real infrastructure exercises need an owned
          disposable native environment. Source, steps, memory, output and
          storage are bounded; Stop and Reset apply to the current lab.
        </p>
        <p>
          <Link href="/learn/units/devops">Study DevOps and reliability</Link> ·{" "}
          <Link href="/guide">Read the app guide</Link>
        </p>
      </section>
    </div>
  );
}
