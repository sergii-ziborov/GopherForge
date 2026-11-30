import Link from "next/link";
import { pageMetadata } from "@/lib/page-metadata";
import { Breadcrumbs, StructuredData } from "@/components/StructuredData";
import {
  projectTemplates,
  templateSections,
  templateStatus,
  templateURL,
  templatesAvailability,
  templatesURL,
  templatesVerification,
} from "@/lib/project-templates";

export const metadata = pageMetadata(
  templatesURL,
  "Go project templates for iPhone and iPad: Gin, chi, Cobra and more",
  "Tested Go starter projects in GopherForge for iPhone and iPad: a Gin REST API, a net/http JSON API, chi, Cobra, generics, a static site and SQLite. Read the code.",
);

export default function Templates() {
  return (
    <section className="page learn-map-page">
      <Breadcrumbs
        items={[
          { name: "Home", path: "/" },
          { name: "Project templates", path: templatesURL },
        ]}
      />
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@type": "ItemList",
          name: "GopherForge Go project templates",
          itemListElement: projectTemplates.map((t, index) => ({
            "@type": "ListItem",
            position: index + 1,
            url: "https://gopherforge.app" + templateURL(t.id),
            name: t.title,
          })),
        }}
      />
      <header className="page-intro">
        <p className="eyebrow">PROJECT TEMPLATES</p>
        <h1>
          Start from code that runs. <em>Then make it yours.</em>
        </h1>
        <p>
          New projects in GopherForge can start from a template: a small,
          complete Go program with its files, module and tests in place. Each
          one is written to be read and run on iPhone or iPad, and its page
          shows how to run it on a server. Every template also opens in the{" "}
          <a href="/playground">browser Playground</a>, compiled and run on your
          own computer. {templatesVerification}
        </p>
        <p className="availability">{templatesAvailability}</p>
      </header>
      {templateSections.map((section) => {
        const items = projectTemplates.filter((t) => t.section === section.id);
        return (
          <section key={section.id} id={section.id}>
            <h2>{section.title}</h2>
            <p>{section.summary}</p>
            <div className="download-grid">
              {items.map((t) => (
                <section className="download-card" key={t.id}>
                  <p className="eyebrow">{templateStatus(t)}</p>
                  <h3>
                    <Link href={templateURL(t.id)}>{t.title}</Link>
                  </h3>
                  <p>{t.summary}</p>
                  <p className="small-note">{t.dependencyNote}</p>
                  <p className="template-card-actions">
                    <Link className="button primary" href={templateURL(t.id)}>
                      Read the code →
                    </Link>
                    <a
                      className="button secondary"
                      href={`/playground?template=${encodeURIComponent(t.id)}`}
                    >
                      Run in browser
                    </a>
                  </p>
                </section>
              ))}
            </div>
          </section>
        );
      })}
      <p>
        Templates are starting points, not a course. To learn the ideas behind
        them, follow the <Link href="/learn">Go learning map</Link> or a{" "}
        <Link href="/courses">dedicated course</Link> such as{" "}
        <Link href="/courses/gin">Gin</Link>.
      </p>
    </section>
  );
}
