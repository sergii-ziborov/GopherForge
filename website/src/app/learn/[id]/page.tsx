import { metadataDate } from "@/lib/seo-dates";
import { lessonUpdatedOn } from "@/lib/curriculum-revision";
import { StructuredData, Breadcrumbs } from "@/components/StructuredData";
import { StudyBookmark } from "@/components/StudyBookmark";
import type { Metadata } from "next";
import Link from "next/link";
import { newsForLesson, newsURL } from "@/lib/news";
import { notFound } from "next/navigation";
import { lessons, lessonByID, lessonURL, minutes } from "@/lib/course";
import { Code } from "@/components/Code";
import { Prose } from "@/components/Prose";
import { Quiz } from "@/components/Quiz";
import { LessonProgress } from "@/components/LessonProgress";
import { LessonVisual } from "@/components/LessonVisual";
import { droneLessonProject, droneLessonURL } from "@/lib/lesson-projects";
import { LessonReview } from "@/components/PracticeStatic";
import { knowledge, reviewForLesson } from "@/lib/knowledge";
import {
  courseForLesson,
  courseImageURL,
  courseURL,
  specializedUnitIDs,
} from "@/lib/specialized-courses";
export function generateStaticParams() {
  return lessons.map((l) => ({ id: l.id }));
}
export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const l = lessonByID.get(id);
  const course = courseForLesson(id);
  return {
    title: l
      ? `${l.title} — ${course ? course.searchLabel : "Go lesson"}`
      : "Lesson not found",
    description: l?.objective,
    keywords: course?.keywords,
    alternates: { canonical: lessonURL(id) },
    openGraph: {
      title: l?.title,
      description: l?.objective,
      url: lessonURL(id),
      images: [
        {
          url: course ? courseImageURL(course.id) : "/opengraph-image",
          width: 1200,
          height: 630,
        },
      ],
      type: "article",
      modifiedTime: metadataDate(lessonUpdatedOn(id)),
    },
  };
}
export default async function LessonPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const l = lessonByID.get(id);
  if (!l) notFound();
  const course = courseForLesson(id);
  const path = course
    ? course.courseUnits.flatMap((unit) => unit.lessons)
    : lessons.filter((lesson) => !specializedUnitIDs.has(lesson.unitID));
  const index = path.findIndex((lesson) => lesson.id === id);
  const prev = path[index - 1], next = path[index + 1];
  const guide = l.reading?.designGuide;
  const project = droneLessonProject(l);
  const relatedArticles = newsForLesson(l.id);
  const review = reviewForLesson(knowledge, l.id);
  const hasReview = review.cards.length + review.boards.length + review.traces.length > 0;
  const unitPath = {
    "@type": "LearningResource",
    learningResourceType: "Learning path",
    name: l.unitTitle,
    url: `https://gopherforge.app/learn/units/${l.unitID}`,
  };
  return (
    <div className="lesson-layout">
      <Breadcrumbs
        items={[
          { name: "Home", path: "/" },
          ...(course
            ? [
                { name: "Dedicated courses", path: "/courses" },
                { name: course.title, path: courseURL(course.id) },
              ]
            : [{ name: "Learn Go", path: "/learn" }]),
          { name: l.unitTitle, path: `/learn/units/${l.unitID}` },
          { name: l.title, path: lessonURL(id) },
        ]}
      />
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@type": "LearningResource",
          name: l.title,
          description: l.objective,
          url: "https://gopherforge.app" + lessonURL(id),
          inLanguage: "en",
          dateModified: metadataDate(lessonUpdatedOn(id)),
          isAccessibleForFree: true,
          learningResourceType:
            l.kind === "predict" ? "Practice problem" : "Lesson",
          educationalUse: "Self-study",
          timeRequired: `PT${minutes(l)}M`,
          isPartOf: course
            ? [
                unitPath,
                {
                  "@type": "Course",
                  name: course.title,
                  url: "https://gopherforge.app" + courseURL(course.id),
                },
              ]
            : unitPath,
          ...(course && { keywords: course.keywords.join(", ") }),
          provider: {
            "@type": "Organization",
            name: "GopherForge",
            url: "https://gopherforge.app",
          },
        }}
      />
      <StudyBookmark area="course" id={id} />
      <aside className="lesson-toc">
        <Link href={`/learn/units/${l.unitID}`} className="back">
          ← {l.unitTitle}
        </Link>
        {course ? (
          <p className="small-note">
            Part of <Link href={courseURL(course.id)}>{course.title}</Link>
          </p>
        ) : null}
        <p className="eyebrow">IN THIS LESSON</p>
        <nav aria-label="Lesson sections">
          <a href="#overview">Overview</a>
          {l.guide ? <a href="#visual">See the idea</a> : null}
          {guide ? <a href="#design">Design & tradeoffs</a> : null}
          {l.reading?.sections.map((s, i) => (
            <a key={i} href={`#section-${i}`}>
              {s.title}
            </a>
          ))}
          {l.reading?.quiz ? <a href="#practice">Check understanding</a> : null}
          {hasReview ? <a href="#review">Review this lesson</a> : null}
          <a href="#finish">Finish & continue</a>
        </nav>
      </aside>
      <article className="lesson-article">
        <header id="overview">
          <p className="eyebrow">
            {l.unitTitle} <span>· {minutes(l)} MIN READ</span>
          </p>
          <h1>{l.title}</h1>
          <p className="lesson-objective">{l.objective}</p>
          <Prose>{l.explanation}</Prose>
        </header>
        {l.guide ? <LessonVisual guide={l.guide} /> : null}
        {guide ? (
          <section className="design-panel" id="design">
            <p className="eyebrow">{guide.family} · A MAP OF THE IDEA</p>
            <ol className="flow">
              {guide.flow.map((f) => (
                <li key={f}>{f}</li>
              ))}
            </ol>
            <div className="tradeoffs">
              <div>
                <h2>Useful when</h2>
                <ul>
                  {guide.strengths.map((s) => (
                    <li key={s}>{s}</li>
                  ))}
                </ul>
              </div>
              <div>
                <h2>Watch out</h2>
                <ul>
                  {guide.cautions.map((s) => (
                    <li key={s}>{s}</li>
                  ))}
                </ul>
              </div>
            </div>
            <p>
              <strong>Implementation & operation cost:</strong> {guide.cost}
            </p>
            {guide.ratings.length ? (
              <>
                <h2>Fit depends on the task</h2>
                <div className="ratings">
                  {guide.ratings.map((r) => (
                    <div key={r.scenario}>
                      <span>{r.scenario}</span>
                      <strong>{r.score}/5</strong>
                      <meter
                        min="1"
                        max="5"
                        value={r.score}
                        aria-label={`${r.scenario}: ${r.score} out of 5`}
                      />
                    </div>
                  ))}
                </div>
                <p className="small-note">
                  Editorial suitability, not benchmarks or a universal ranking.
                  Styles describe different axes and can be combined.
                </p>
              </>
            ) : null}
          </section>
        ) : null}
        {l.reading ? (
          l.reading.sections.map((s, i) => (
            <section className="reading-section" id={`section-${i}`} key={i}>
              <span className="section-number">
                {String(i + 1).padStart(2, "0")}
              </span>
              <h2>{s.title}</h2>
              <Prose>{s.body}</Prose>
              {s.code ? <Code code={s.code} language={s.language} /> : null}
              {project?.index === i ? (
                <p><a className="button" href={droneLessonURL(id)}>Open lesson project in Playground</a></p>
              ) : null}
              {s.walkthrough ? (
                <div className="walkthrough">
                  <strong>Read the code</strong>
                  <Prose>{s.walkthrough}</Prose>
                </div>
              ) : null}
            </section>
          ))
        ) : (
          <section className="reading-section">
            <h2>
              {l.kind === "predict"
                ? "Read and predict"
                : "Work through the exercise"}
            </h2>
            {l.sourceFile ? <h3>{l.sourceFile}</h3> : null}
            {l.source ? <Code code={l.source} /> : null}
            {l.practiceTest && project ? (
              <>
                <p><a className="button" href={droneLessonURL(id)}>Open lab in Playground</a></p>
                <details>
                  <summary>Read practice_test.go</summary>
                  <Code code={l.practiceTest} />
                </details>
              </>
            ) : null}
            {l.referenceSource ? (
              <details>
                <summary>Read main.go</summary>
                <Code code={l.referenceSource} />
              </details>
            ) : null}
            {l.question ? <Prose>{l.question}</Prose> : null}
            <div className="walkthrough">
              <strong>Try it yourself</strong>
              <p>
                {l.sourceFile
                  ? "Open the exercise in GopherForge to check your test against both incorrect implementations. To try the reference locally, save both files in the same Go module and run go test."
                  : l.practiceTest
                    ? "Run Test in Playground for the public fixture. On iPhone and iPad, Check also runs independent fixtures."
                    : "Trace each value and write down your reasoning. Copy the source into GopherForge or your local Go environment to compile and check it."}
              </p>
            </div>
          </section>
        )}
        {l.reading?.takeaway ? (
          <section className="takeaway">
            <p className="eyebrow">TAKE THIS WITH YOU</p>
            <Prose>{l.reading.takeaway}</Prose>
          </section>
        ) : null}
        {l.reading?.quiz ? (
          <div id="practice">
            <Quiz quiz={l.reading.quiz} id={l.id} />
          </div>
        ) : null}
        <LessonReview lessonID={l.id} />
        {l.reading?.references.length ? (
          <section className="references">
            <h2>Go to the source</h2>
            <ul>
              {l.reading.references.map((url) => (
                <li key={url}>
                  <a href={url} rel="noopener noreferrer">
                    {new URL(url).hostname.replace("www.", "")}
                    {new URL(url).pathname}
                  </a>
                </li>
              ))}
            </ul>
          </section>
        ) : null}
        <section id="finish">
          <LessonProgress id={l.id} />
        </section>
        {relatedArticles.length ? (
          <aside className="related">
            <h2>Put the idea to work.</h2>
            {relatedArticles.map((article) => (
              <Link key={article.slug} href={newsURL(article.slug)}>
                {article.title}
                <span>→</span>
              </Link>
            ))}
          </aside>
        ) : null}
        <nav className="lesson-pagination" aria-label="Adjacent lessons">
          {prev ? (
            <Link href={lessonURL(prev.id)}>
              <small>← Previous</small>
              {prev.title}
            </Link>
          ) : (
            <span />
          )}
          {next ? (
            <Link href={lessonURL(next.id)}>
              <small>Next →</small>
              {next.title}
            </Link>
          ) : (
            <Link href={course ? courseURL(course.id) : "/learn"}>Back to the course →</Link>
          )}
        </nav>
      </article>
    </div>
  );
}
