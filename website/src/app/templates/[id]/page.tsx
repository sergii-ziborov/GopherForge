import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { appStore } from "@/lib/course";
import { pageMetadata } from "@/lib/page-metadata";
import { metadataDate } from "@/lib/seo-dates";
import { Code } from "@/components/Code";
import { fileTree } from "@/lib/file-tree";
import { Breadcrumbs, StructuredData } from "@/components/StructuredData";
import {
  codeLanguage,
  projectTemplates,
  templateSections,
  templateStatus,
  templateURL,
  templatesAvailability,
  templatesReviewedOn,
  templatesURL,
  templatesVerification,
} from "@/lib/project-templates";

export const dynamicParams = false;
export function generateStaticParams() {
  return projectTemplates.map((t) => ({ id: t.id }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const t = projectTemplates.find((t) => t.id === id);
  if (!t) return { title: "Template not found" };
  return {
    ...pageMetadata(templateURL(id), t.seoTitle, t.description),
    keywords: t.keywords,
  };
}

export default async function Template({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const t = projectTemplates.find((t) => t.id === id);
  if (!t) notFound();
  const section = templateSections.find((s) => s.id === t.section)!;
  const url = "https://gopherforge.app" + templateURL(id);
  return (
    <article className="page article">
      <Breadcrumbs
        items={[
          { name: "Home", path: "/" },
          { name: "Project templates", path: templatesURL },
          { name: t.title, path: templateURL(id) },
        ]}
      />
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@type": "SoftwareSourceCode",
          name: t.title,
          description: t.description,
          url,
          programmingLanguage: { "@type": "ComputerLanguage", name: "Go" },
          runtimePlatform: "Go 1.27 (GOOS=wasip1 GOARCH=wasm)",
          codeSampleType: "template",
          keywords: t.keywords.join(", "),
          inLanguage: "en",
          isAccessibleForFree: true,
          dateModified: metadataDate(templatesReviewedOn),
          publisher: {
            "@type": "Organization",
            name: "GopherForge",
            url: "https://gopherforge.app",
          },
          isPartOf: {
            "@type": "CollectionPage",
            name: "GopherForge Go project templates",
            url: "https://gopherforge.app" + templatesURL,
          },
          text: t.code.map((c) => c.code).join("\n\n"),
        }}
      />
      <Link href={templatesURL} className="back">
        ← Project templates
      </Link>
      <header>
        <p className="eyebrow">
          {section.title.toUpperCase()} · {templateStatus(t).toUpperCase()}
        </p>
        <h1>{t.title}</h1>
        <p className="article-lede">{t.lede}</p>
        <p className="small-note">{t.dependencyNote}</p>
        <p className="template-card-actions">
          <a
            className="button primary"
            href={`/playground?template=${encodeURIComponent(t.id)}`}
          >
            Open it in the browser Playground →
          </a>
        </p>
      </header>
      <section className="reading-section">
        <h2>What it is</h2>
        {t.about.map((p) => (
          <p key={p}>{p}</p>
        ))}
        <p className="small-note">{templatesVerification}</p>
      </section>
      <section className="reading-section">
        <h2>Files</h2>
        <Code code={fileTree(t.id, t.files)} language="text" actions={false} />
      </section>
      <section className="reading-section">
        <h2>The code</h2>
        {t.code.map((c, i) => (
          <div key={i}>
            <h3>{c.file}</h3>
            <Code code={c.code} language={codeLanguage(c.file)} />
          </div>
        ))}
      </section>
      <section className="reading-section">
        <h2>What you learn</h2>
        <ul>
          {t.learn.map((l) => (
            <li key={l}>{l}</li>
          ))}
        </ul>
      </section>
      <section className="reading-section">
        <h2>Run it on a server</h2>
        <p>{t.server.intro}</p>
        {t.server.main && <Code code={t.server.main} />}
        <Code code={t.server.commands} language="bash" />
      </section>
      <aside className="news-callout">
        <div>
          <h2>Start it on iPhone and iPad.</h2>
          <p>
            In GopherForge, create a new project and choose “{t.title}”.{" "}
            {templatesAvailability} In the{" "}
            <a href={`/playground?template=${encodeURIComponent(t.id)}`}>
              browser Playground
            </a>
            , More → New project offers the same template today.
          </p>
        </div>
        <a href={appStore} className="button">
          GopherForge on the App Store →
        </a>
      </aside>
      <p>
        Related:{" "}
        {t.related.map((r, i) => (
          <span key={r.href}>
            {i > 0 && " · "}
            <Link href={r.href}>{r.label}</Link>
          </span>
        ))}
      </p>
    </article>
  );
}
