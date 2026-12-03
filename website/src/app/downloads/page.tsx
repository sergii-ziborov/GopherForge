import Link from "next/link";
import courses from "@/content/course-downloads.json";
import current from "@/content/course-downloads-1.3.3.json";
import build58 from "@/content/course-downloads-1.3.4-58.json";
import build59 from "@/content/course-downloads-1.3.5-59.json";
import build61 from "@/content/course-downloads-1.3.6-61.json";
import build63 from "@/content/course-downloads-1.3.7-63.json";
import { pageMetadata } from "@/lib/page-metadata";
import { Breadcrumbs } from "@/components/StructuredData";

export const metadata = pageMetadata(
  "/downloads",
  "Complete Go, Gin, SQLite, Kubernetes and Drone Course Downloads",
  "Download complete GopherForge courses for offline use: Go, DevOps, interview prep, Gin, SQLite, Kubernetes, drones, blockchain, security and games, with SHA-256 checksums.",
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
  // Each build accepts only the files its own bundled catalog pins.
  const build59Files = new Set(build59.map((c) => c.fileName));
  const older = build58.filter((c) => !build59Files.has(c.fileName));
  const build61Files = new Set(build61.map((c) => c.fileName));
  const previous = build59.filter((c) => !build61Files.has(c.fileName));
  const build63Files = new Set(build63.map((c) => c.fileName));
  const before = build61.filter((c) => !build63Files.has(c.fileName));
  // 1.3.8 (64), in App Review, bundles the same catalog as 1.3.7 (63).
  const next = courses.filter((c) => !build63Files.has(c.fileName));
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
        current version, 1.3.7 (63), installs the Go, DevOps and Interview
        courses and the dedicated Gin, SQLite,{" "}
        <Link href="/courses/kubernetes">Kubernetes</Link>,{" "}
        <Link href="/courses/drones">Drones with Go</Link>, blockchain, security
        and game-development courses. The Go compiler stays part of the app.
      </p>
      <h2>For 1.3.7 and 1.3.8</h2>
      <p>
        Import these files into 1.3.7; the app accepts only the revisions in its
        own pinned catalog. 1.3.8, now in App Review, pins the same files. The{" "}
        <Link href="/courses">dedicated courses</Link> are separate downloads,
        and the Go course revision does not carry their units.
      </p>
      <CourseCards items={build63} />
      {next.length > 0 && (
        <>
          <h2>For 1.3.9</h2>
          <p>
            1.3.9 (65), now in TestFlight, pins these revisions: Drones with Go
            grows to 38 lessons with the Autonomy and Operations units. Its
            other files are the same as for 1.3.7 and 1.3.8; earlier versions
            decline these on import.
          </p>
          <CourseCards items={next} />
        </>
      )}
      {before.length > 0 && (
        <>
          <h2>For 1.3.6</h2>
          <p>
            If you have not updated from 1.3.6 (61), it pins these revisions;
            its other files are the same as for 1.3.7. It does not list the
            Kubernetes and Drones with Go courses.
          </p>
          <CourseCards items={before} />
        </>
      )}
      {previous.length > 0 && (
        <>
          <h2>For 1.3.5</h2>
          <p>
            If you have not updated from 1.3.5 (59), it pins these revisions;
            its other files are the same as for 1.3.6.
          </p>
          <CourseCards items={previous} />
        </>
      )}
      {older.length > 0 && (
        <>
          <h2>For 1.3.4</h2>
          <p>
            If you have not updated from 1.3.4 (58), it pins these revisions;
            its other files are the same as for 1.3.5.
          </p>
          <CourseCards items={older} />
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
