import { lessons, type Lesson } from "@/lib/course";
import { templateByID } from "@/lib/playground-templates";

function droneProgram(lesson: Lesson) {
  if (!lesson.id.startsWith("drones.")) return;
  return lesson.reading?.sections.findIndex(({ code, language }) =>
    language === "go" && code?.startsWith("package main\n") &&
    code.includes("func main()") && code.includes('"gopherforge.app/drone"'),
  );
}

const isDroneLab = (lesson: Lesson) => lesson.id.startsWith("drones.lab-") && !!lesson.practiceTest && !!lesson.source;
export const droneLessonIDs = lessons.filter((lesson) => isDroneLab(lesson) || (droneProgram(lesson) ?? -1) >= 0).map(({ id }) => id);

export function droneLessonProject(lesson: Lesson) {
  if (isDroneLab(lesson)) {
    const files = { "go.mod": "module flightlab\n\ngo 1.27\n", "main.go": lesson.source!, "practice_test.go": lesson.practiceTest! };
    return { id: lesson.id, title: lesson.title, href: droneLessonURL(lesson.id), index: -1, files };
  }
  const index = droneProgram(lesson) ?? -1;
  if (index < 0) return;
  const files = Object.fromEntries(Object.entries(templateByID.get("drone-flight")!.files)
    .filter(([path]) => path === "go.mod" || path.startsWith("vendor/")));
  files["main.go"] = lesson.reading!.sections[index].code!;
  return { id: lesson.id, title: lesson.title, href: droneLessonURL(lesson.id), index, files };
}

export const droneLessonURL = (id: string) => `/playground/lesson/${encodeURIComponent(id)}`;
