import Link from "next/link";
import "./terminal.css";
import DevOpsTerminal from "@/components/DevOpsTerminal";
import { Breadcrumbs, StructuredData } from "@/components/StructuredData";
import { pageMetadata } from "@/lib/page-metadata";

export const metadata = pageMetadata(
  "/terminal",
  "Kubernetes simulator: practise kubectl, Docker, Git and Helm online",
  "A free DevOps terminal in your browser with a simulated Kubernetes cluster: deployments, services, ingress, rollouts and CrashLoopBackOff labs, plus Docker, Git and Helm.",
);

export default function TerminalPage() {
  return (
    <section className="page term-page">
      <Breadcrumbs
        items={[
          { name: "Home", path: "/" },
          { name: "DevOps terminal", path: "/terminal" },
        ]}
      />
      <header className="page-intro">
        <p className="eyebrow">KUBERNETES SIMULATOR · DEVOPS TERMINAL</p>
        <h1>
          Practise kubectl <em>without a cluster.</em>
        </h1>
        <p>
          A terminal with a simulated Kubernetes cluster that behaves like the
          real one where it matters for learning: the scheduler places pods,
          rolling updates respect maxSurge and maxUnavailable, readiness gates
          endpoints, a bad image ends in ImagePullBackOff and a crashing app in
          CrashLoopBackOff. Docker, Git, Helm and systemd are simulated too.
          It runs on this device; nothing reaches a real cluster.
        </p>
      </header>
      <DevOpsTerminal />
      <section className="term-about" aria-labelledby="term-about-title">
        <h2 id="term-about-title">What you can do here</h2>
        <div className="term-about-grid">
          <div>
            <h3>A cluster in one command</h3>
            <p>
              <code>cluster create --workers 2</code> starts a control plane
              and two workers (<code>kind create cluster</code> works too).
              Create Deployments, StatefulSets, Jobs and CronJobs, apply YAML
              with <code>kubectl apply -f</code>, scale, roll out and roll
              back, drain a node or make one fail with{" "}
              <code>cluster node fail kind-worker</code>.
            </p>
          </div>
          <div>
            <h3>Traffic you can watch</h3>
            <p>
              Services, Ingress, NetworkPolicy and DNS route simulated
              requests. <code>traffic start svc/web --rps 200</code> sends load,{" "}
              <code>curl</code> and <code>kubectl port-forward</code> reach
              your pods, and the HorizontalPodAutoscaler reacts to the CPU it
              causes. Time passes as you work; <code>cluster tick 2m</code>{" "}
              skips ahead.
            </p>
          </div>
          <div>
            <h3>Graded labs</h3>
            <p>
              Ten Kubernetes labs (a first deployment, a broken image, a crash
              loop, a bad rollout, a Service on the wrong port, an Ingress, a
              NetworkPolicy, an autoscaler, a node drain, ConfigMaps and
              Secrets) and six DevOps labs check your work after every command.
              The cluster playground is free-form.
            </p>
          </div>
          <div>
            <h3>Learn it properly</h3>
            <p>
              The <Link href="/courses/kubernetes">Kubernetes course</Link>{" "}
              explains each object and ends every lesson with commands to try
              here. The same terminal is in GopherForge for iPhone and iPad,
              next to the{" "}
              <Link href="/learn/units/devops">DevOps lessons</Link>.
            </p>
          </div>
        </div>
        <p className="small-note">
          It is a teaching model written in Go, not Kubernetes: no containers
          run and no network is used. The shell is the one the app bundles,
          compiled to WebAssembly (
          <a href="/devops/GO-LICENSE.txt">Go license</a>,{" "}
          <a href="/devops/PARSER-LICENSE.txt">shell parser license</a>). Labs
          are kept in this browser&apos;s storage.
        </p>
      </section>
      <StructuredData
        data={{
          "@context": "https://schema.org",
          "@type": "WebApplication",
          "@id": "https://gopherforge.app/terminal#application",
          name: "GopherForge DevOps terminal",
          url: "https://gopherforge.app/terminal",
          applicationCategory: "EducationalApplication",
          operatingSystem: "Modern web browser with WebAssembly",
          isAccessibleForFree: true,
          description:
            "A browser terminal with a simulated Kubernetes cluster, Docker, Git and Helm, and graded labs.",
          offers: { "@type": "Offer", price: "0", priceCurrency: "USD" },
        }}
      />
    </section>
  );
}
