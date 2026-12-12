import SwiftUI

struct DevOpsHomeView: View {
    @Environment(LearnProgress.self) private var progress
    @State private var downloads = CourseDownloadsModel.shared
    @State private var labProgress = DevOpsLabProgress.shared
    static let scratchpad = DevOpsLab(
        id: "scratchpad", title: "Terminal playground",
        objective: "Run shell commands and scripts in your private /lab.",
        instructions: "Type commands at the prompt. Files, variables, functions and your working directory persist; Reset clears this playground only. Bash syntax runs locally, with no Linux processes or remote connections.",
        initialFiles: [
            "README.txt": """
                Welcome to the GopherForge terminal.

                Everything here runs on your device, in a private /lab folder.
                Try these, one at a time:

                  ls -la
                  mkdir -p notes && cd notes
                  echo "hello" > hello.txt && cat hello.txt
                  nano todo.txt
                  sh ~/scripts/report.sh
                  cat ~/logs/app.log | grep ERROR | wc -l

                A simulated Kubernetes cluster answers kubectl:

                  kind create cluster
                  kubectl create deployment web --image=nginx --replicas=3
                  kubectl get pods

                docker, git, helm and systemctl are simulated too.

                Tab completes names, the arrow keys bring back earlier
                commands, and help lists everything the shell understands.

                """,
            "logs/app.log": """
                2026-11-10T09:12:01Z INFO  api    started on :8080
                2026-11-10T09:12:07Z INFO  api    GET /health 200 2ms
                2026-11-10T09:13:44Z WARN  db     slow query 840ms
                2026-11-10T09:14:02Z ERROR api    POST /login 500 timeout
                2026-11-10T09:14:05Z INFO  api    GET /health 200 3ms
                2026-11-10T09:15:31Z ERROR worker job 42 failed: disk full
                2026-11-10T09:16:00Z INFO  api    GET /orders 200 18ms

                """,
            "scripts/report.sh": """
                #!/bin/sh
                # Summarise the log by level, the way an on-call check might.
                log=~/logs/app.log
                echo "Log report for $log"
                for level in INFO WARN ERROR; do
                  count=$(grep -c " $level " "$log")
                  printf '%-6s %s\\n' "$level" "$count"
                done
                errors=$(grep -c ' ERROR ' "$log")
                if [ "$errors" -gt 0 ]; then
                  echo "Needs attention:"
                  grep ' ERROR ' "$log" | awk '{ print "  " $3 ": " substr($0, index($0, $4)) }'
                fi

                """,
        ],
        starter: "help\npwd\nls\n", checks: [])
    var body: some View {
        let _ = downloads.revision
        let installed = downloads.library.isInstalled("devops")
        let packLabs = downloads.library.packages.flatMap(\.labs)
        let sections = TerminalLabCatalog.bundled.sections(packLabs: packLabs)
        let allLabs = sections.flatMap(\.labs)
        let done = allLabs.filter { labProgress.isDone($0.id) }.count
        // The shell ships inside the app, so the terminal and the cluster
        // open with or without the DevOps course; the course adds its
        // lessons and labs.
        List {
            Section {
                VStack(alignment: .leading, spacing: 10) {
                    Text("Hands-on labs in a simulated server: Linux, Git, Docker, systemd, Kubernetes and Helm. Each lab checks your work as you type, with hints and a solution when you are stuck. Everything runs offline on this device.")
                    if !allLabs.isEmpty {
                        HStack {
                            Text("\(done) of \(allLabs.count) labs done").font(.subheadline.weight(.semibold))
                            Spacer()
                            if let next = allLabs.first(where: { !labProgress.isDone($0.id) }) {
                                NavigationLink { DevOpsLabView(lab: next) } label: {
                                    Text(done == 0 ? "Start" : "Continue").font(.subheadline.weight(.semibold))
                                }
                                .fixedSize()
                                .accessibilityIdentifier("devops.continue")
                            }
                        }
                        ProgressView(value: Double(done), total: Double(max(allLabs.count, 1)))
                            .tint(.green)
                            .accessibilityIdentifier("devops.progress")
                    }
                }
                .padding(.vertical, 4)
            }
            if installed, let lesson = progress.resumeLesson, ["operations", "containers", "kubernetes", "devops"].contains(GoCourseCatalog.unit(containing: lesson.id)?.id ?? "") {
                NavigationLink("Continue: " + lesson.title) { LessonDetailView(lesson: lesson) }
            }
            Section("Terminal playground") {
                NavigationLink { DevOpsLabView(lab: Self.scratchpad) } label: {
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Open terminal")
                            Text("A Bash-style shell with its own files, plus kubectl with a simulated cluster, docker, git and helm.")
                                .font(.caption).foregroundStyle(.secondary)
                        }
                    } icon: { Image(systemName: "terminal.fill") }
                }.accessibilityIdentifier("devops.playground")
                kubernetes
            }
            if !installed, let course = downloads.library.catalog.first(where: { $0.id == "devops" }) {
                Section("DevOps course") {
                    CourseDownloadCard(course: course)
                        .listRowInsets(EdgeInsets())
                        .listRowBackground(Color.clear)
                }
            }
            ForEach(sections, id: \.track.id) { section in
                let finished = section.labs.filter { labProgress.isDone($0.id) }.count
                Section {
                    ForEach(section.labs) { lab in
                        NavigationLink { DevOpsLabView(lab: lab) } label: { labRow(lab) }
                            .accessibilityIdentifier("devops.lab.\(lab.id)")
                    }
                } header: {
                    HStack {
                        Label(section.track.title, systemImage: section.track.symbol)
                        Spacer()
                        Text("\(finished)/\(section.labs.count)").monospacedDigit()
                    }
                    .accessibilityIdentifier("devops.track.\(section.track.id)")
                } footer: {
                    Text(section.track.summary)
                }
            }
            if installed {
                Section("Course units") {
                    ForEach(GoCourseCatalog.units.filter { ["operations", "containers", "kubernetes", "devops"].contains($0.id) }) { unit in
                        NavigationLink { UnitDetailView(unit: unit) } label: {
                            VStack(alignment: .leading) { Text(unit.title); Text(unit.summary).font(.caption).foregroundStyle(.secondary) }
                        }
                    }
                }
            }
        }
        .accessibilityIdentifier("devops.home")
    }

    private func labRow(_ lab: DevOpsLab) -> some View {
        let done = labProgress.isDone(lab.id)
        return HStack(alignment: .top, spacing: 12) {
            Image(systemName: done ? "checkmark.circle.fill" : "circle")
                .font(.title3)
                .foregroundStyle(done ? Color.green : Color.secondary.opacity(0.5))
                .padding(.top, 1)
            VStack(alignment: .leading, spacing: 4) {
                Text(lab.title).font(.body.weight(.medium))
                Text(lab.objective).font(.caption).foregroundStyle(.secondary).lineLimit(2)
                LabMeta(lab: lab)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
        .accessibilityValue(done ? "Done" : "")
    }

    /// The cluster labs come with the Kubernetes course; until it is on the
    /// device, the row says so and leads to its download.
    @ViewBuilder private var kubernetes: some View {
        let labs = downloads.library.packages.first { $0.id == "kubernetes" }?.labs ?? []
        NavigationLink {
            if let lab = labs.first(where: { $0.id == "k8s-playground" }) ?? labs.first {
                DevOpsLabView(lab: lab)
            } else {
                CourseDownloadPrompt(courseID: "kubernetes")
            }
        } label: {
            Label {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text("Kubernetes cluster")
                        Text("New")
                            .font(.caption2.weight(.bold))
                            .padding(.horizontal, 6).padding(.vertical, 1)
                            .background(Color(hex: 0x326CE5), in: Capsule())
                            .foregroundStyle(.white)
                    }
                    Text(labs.isEmpty
                         ? "Download the Kubernetes course for a simulated cluster and its labs: rollouts, CrashLoopBackOff, Services, Ingress."
                         : "A simulated cluster: deploy, break and repair it with kubectl. \(labs.count) labs below.")
                        .font(.caption).foregroundStyle(.secondary)
                }
            } icon: { Image(systemName: "server.rack") }
        }
        .accessibilityIdentifier("devops.kubernetes")
    }
}
