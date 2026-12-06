import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Playground } from "@/components/Playground";
import { lessonByID, lessonURL } from "@/lib/course";
import { droneLessonIDs, droneLessonProject } from "@/lib/lesson-projects";
import "../../playground.css";

export const metadata: Metadata = { title: "Drone lesson workspace", robots: { index: false } };
export const dynamicParams = false;

export function generateStaticParams() {
  return droneLessonIDs.map((id) => ({ id }));
}

export default async function DroneLessonWorkspace({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const lesson = lessonByID.get(id);
  const project = lesson && droneLessonProject(lesson);
  if (!lesson || !project) notFound();
  return (
    <>
      <div className="page">
        <p><Link href={lessonURL(id)}>← Read the lesson</Link></p>
        <p>Run the model on this device. This lesson keeps its own draft in this browser.</p>
      </div>
      <Playground project={project} />
    </>
  );
}
