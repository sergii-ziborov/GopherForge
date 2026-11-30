import data from "@/content/project-templates.json";

export type ProjectTemplate = (typeof data.templates)[number];

export const templatesReviewedOn = data.reviewedOn;
export const templatesAvailability = data.availability;
export const templatesVerification = data.verification;
export const templateSections = data.sections;
export const projectTemplates: ProjectTemplate[] = data.templates;

export const templatesURL = "/templates";
export const templateURL = (id: string) =>
  `${templatesURL}/${encodeURIComponent(id)}`;

export const templateStatus = (t: { available: string }) =>
  t.available === "now" ? "In the app now" : "Next app update";

export const codeLanguage = (file: string) =>
  file.endsWith(".go")
    ? "go"
    : file.endsWith(".js")
      ? "javascript"
      : file.endsWith(".json")
        ? "json"
        : "text";
