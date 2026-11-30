package main

// A container engine that exists only as data: images built from the lab's
// Dockerfiles, containers whose behaviour follows their image, port
// publishing that curl can reach, compose projects, and a registry that
// pushes land in and the simulated cluster pulls from. Nothing executes.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

type Docker struct {
	Images     []*DImage     `json:"images,omitempty"`
	Containers []*DContainer `json:"containers,omitempty"`
	Volumes    []string      `json:"volumes,omitempty"`
	Networks   []string      `json:"networks,omitempty"`
	Registry   []string      `json:"registry,omitempty"` // refs pushed to the lab registry
	Serial     int           `json:"serial"`
}

type DImage struct {
	Refs       []string          `json:"refs"`
	ID         string            `json:"id"`
	Created    float64           `json:"created"`
	SizeMB     float64           `json:"size"`
	Base       string            `json:"base"`
	Ports      []int             `json:"ports,omitempty"`
	Entrypoint []string          `json:"entrypoint,omitempty"`
	Cmd        []string          `json:"cmd,omitempty"`
	User       string            `json:"user,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Workdir    string            `json:"workdir,omitempty"`
	App        string            `json:"app,omitempty"` // name the built program answers with
	Platforms  []string          `json:"platforms,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
}

type DPort struct {
	HostIP    string `json:"hostIP,omitempty"`
	Host      int    `json:"host"`
	Container int    `json:"container"`
}

type DContainer struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Started  float64           `json:"started"`
	Stopped  float64           `json:"stopped,omitempty"`
	Created  float64           `json:"created"`
	Ports    []DPort           `json:"ports,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Cmd      []string          `json:"cmd,omitempty"`
	Log      []string          `json:"log,omitempty"`
	Mounts   []string          `json:"mounts,omitempty"`
	Restart  string            `json:"restart,omitempty"`
	AutoRm   bool              `json:"autoRm,omitempty"`
	Project  string            `json:"project,omitempty"`
	Service  string            `json:"service,omitempty"`
	Network  string            `json:"network,omitempty"`
	ExitCode int               `json:"exitCode,omitempty"`
	Killed   bool              `json:"killed,omitempty"`
	Ran      bool              `json:"ran,omitempty"`
}

func (w *World) docker() *Docker {
	if w.Docker == nil {
		w.Docker = &Docker{}
	}
	return w.Docker
}

// hasLocalImage answers kind load docker-image.
func (w *World) hasLocalImage(image string) bool {
	return w.Docker != nil && w.Docker.image(image) != nil
}

func normalizeRef(ref string) string {
	if !strings.Contains(path.Base(ref), ":") && !strings.Contains(ref, "@") {
		return ref + ":latest"
	}
	return ref
}

func (d *Docker) image(ref string) *DImage {
	want := normalizeRef(ref)
	for _, img := range d.Images {
		for _, r := range img.Refs {
			if r == want || strings.TrimPrefix(r, "docker.io/library/") == want || img.ID == ref || strings.HasPrefix(img.ID, "sha256:"+ref) {
				return img
			}
		}
	}
	return nil
}

func (d *Docker) container(nameOrID string) *DContainer {
	for _, c := range d.Containers {
		if c.Name == nameOrID || strings.HasPrefix(c.ID, nameOrID) && len(nameOrID) >= 3 {
			return c
		}
	}
	return nil
}

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func hashOf(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

// behaviorOfImage gives a container its behaviour: a built image answers as
// the app it was built from; a catalog image behaves as in the cluster.
func (w *World) behaviorOfImage(ref string, cmd []string, env map[string]string) behavior {
	if w.Docker != nil {
		if img := w.Docker.image(ref); img != nil {
			if img.App == "" {
				base := lookupImage(img.Base, append(append([]string(nil), img.Entrypoint...), img.Cmd...), env, 0)
				base.Exists = true
				return base
			}
			b := behavior{Exists: true, Ports: img.Ports, Start: 0.5, PerReq: 0.4, Capacity: 1200, LatencyMs: 3, Memory: 9, AccessLog: true, Version: img.Refs[0],
				Body: "hello from " + img.App + " ($HOSTNAME)", Paths: []string{"/healthz", "/readyz", "/version"},
				StartLog: []string{fmt.Sprintf(`{"level":"INFO","msg":"listening","addr":":%d"}`, firstPort(img.Ports))}}
			if len(b.Ports) == 0 {
				b.Completes, b.Duration = true, 0.5
				b.StartLog = []string{img.App + ": done"}
			}
			return b
		}
	}
	return lookupImage(ref, cmd, env, 0)
}

func firstPort(ports []int) int {
	if len(ports) == 0 {
		return 0
	}
	return ports[0]
}

// state works out a container's status from its start time and behaviour.
func (w *World) containerState(c *DContainer) (status string, exit int, since float64) {
	if !c.Ran {
		return "created", 0, c.Created
	}
	if c.Stopped > 0 {
		return "exited", c.ExitCode, c.Stopped
	}
	b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
	up := w.Clock - c.Started
	switch {
	case b.Crash && up >= b.CrashAfter:
		code := b.ExitCode
		if b.ExitReason == "OOMKilled" {
			code = 137
		}
		if c.Restart == "always" || c.Restart == "unless-stopped" || strings.HasPrefix(c.Restart, "on-failure") {
			return "restarting", code, c.Started + b.CrashAfter
		}
		return "exited", code, c.Started + b.CrashAfter
	case b.Completes && up >= b.Duration:
		return "exited", 0, c.Started + b.Duration
	}
	return "running", 0, c.Started
}

func (w *World) containerLogs(c *DContainer) []string {
	b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
	logs := append([]string(nil), b.StartLog...)
	if status, _, _ := w.containerState(c); status != "running" && status != "created" {
		logs = append(logs, b.CrashLog...)
	}
	return append(logs, c.Log...)
}

// ---- the docker command

func (s *Shell) dockerCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("docker: " + err.Error())
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		return outcome{out: dockerHelp}, nil
	}
	d := w.docker()
	sub, rest := args[0], args[1:]
	if cmd == "podman" && sub == "machine" {
		return outcome{out: "NAME                     VM TYPE     CREATED      LAST UP            CPUS        MEMORY      DISK SIZE\npodman-machine-default*  applehv     2 days ago   Currently running  4           4GiB        100GiB\n"}, nil
	}
	switch sub {
	case "version":
		return outcome{out: "Client:\n Version:           28.1.1\n API version:       1.49\n Go version:        go1.27.3\n OS/Arch:           linux/arm64\n\nServer: GopherForge lab engine (simulated)\n Engine:\n  Version:          28.1.1\n"}, nil
	case "info":
		return outcome{out: fmt.Sprintf("Containers: %d\nImages: %d\nServer Version: 28.1.1 (lab simulation)\nStorage Driver: overlayfs\nCgroup Driver: systemd\nArchitecture: aarch64\n", len(d.Containers), len(d.Images))}, nil
	case "build":
		return s.dockerBuild(w, rest, nil)
	case "buildx":
		return s.dockerBuildx(w, rest)
	case "images":
		return s.dockerImages(w, rest)
	case "image":
		if len(rest) == 0 {
			return failure("docker image: ls|inspect|rm|tag|prune")
		}
		switch rest[0] {
		case "ls", "list":
			return s.dockerImages(w, rest[1:])
		case "inspect":
			return s.dockerInspect(w, rest[1:], true)
		case "rm":
			return s.dockerRmi(w, rest[1:])
		case "tag":
			return s.dockerTag(w, rest[1:])
		case "prune":
			return outcome{out: "Total reclaimed space: 0B\n"}, nil
		}
		return failure("docker image: unknown command " + rest[0])
	case "tag":
		return s.dockerTag(w, rest)
	case "rmi":
		return s.dockerRmi(w, rest)
	case "pull":
		if len(rest) == 0 {
			return failure("docker pull: requires 1 argument")
		}
		ref := normalizeRef(rest[len(rest)-1])
		if d.image(ref) != nil {
			return outcome{out: strings.Split(ref, ":")[1] + ": Pulling from " + ref + "\nStatus: Image is up to date for " + ref + "\n"}, nil
		}
		if !s.pullable(w, ref) {
			return outcome{err: "Error response from daemon: " + lookupImage(ref, nil, nil, 0).PullError + "\n", status: 1}, nil
		}
		s.pullImage(w, ref)
		return outcome{out: pullText(ref)}, nil
	case "push":
		if len(rest) == 0 {
			return failure("docker push: requires 1 argument")
		}
		return s.dockerPush(w, normalizeRef(rest[len(rest)-1]))
	case "run":
		return s.dockerRun(w, rest, "", "")
	case "create":
		r, err := s.dockerRun(w, rest, "", "")
		return r, err
	case "ps", "container":
		if sub == "container" {
			if len(rest) == 0 {
				return failure("docker container: ls|inspect|rm|stop|start|logs|prune")
			}
			if rest[0] != "ls" && rest[0] != "list" {
				return s.dockerCmd(cmd, rest, in)
			}
			rest = rest[1:]
		}
		return s.dockerPs(w, rest)
	case "logs":
		flags, pos := splitFlags(rest)
		if len(pos) == 0 {
			return failure("docker logs: requires 1 argument")
		}
		c := d.container(pos[0])
		if c == nil {
			return failure("Error response from daemon: No such container: " + pos[0])
		}
		lines := w.containerLogs(c)
		if t := firstNonEmpty(flags["tail"], flags["n"]); t != "" && t != "all" {
			if n := asInt(t, 0); len(lines) > n {
				lines = lines[len(lines)-n:]
			}
		}
		out := strings.Join(lines, "\n")
		if out != "" {
			out += "\n"
		}
		return outcome{out: out}, nil
	case "exec":
		return s.dockerExec(w, rest)
	case "stop", "kill", "restart", "start":
		_, pos := splitFlags(rest)
		var b strings.Builder
		for _, name := range pos {
			c := d.container(name)
			if c == nil {
				return outcome{out: b.String(), err: "Error response from daemon: No such container: " + name + "\n", status: 1}, nil
			}
			switch sub {
			case "stop", "kill":
				if status, _, _ := w.containerState(c); status == "running" || status == "restarting" {
					c.Stopped = max(w.Clock, c.Started+0.001)
					c.ExitCode = 0
					if sub == "kill" {
						c.ExitCode = 137
					}
					c.Log = append(c.Log, "received signal, shutting down")
				}
				if c.AutoRm {
					d.removeContainer(c)
				}
			case "start", "restart":
				c.Started, c.Stopped, c.Ran = w.Clock, 0, true
			}
			b.WriteString(name + "\n")
		}
		return outcome{out: b.String()}, nil
	case "rm":
		flags, pos := splitFlags(rest)
		var b strings.Builder
		for _, name := range pos {
			c := d.container(name)
			if c == nil {
				return outcome{out: b.String(), err: "Error response from daemon: No such container: " + name + "\n", status: 1}, nil
			}
			if status, _, _ := w.containerState(c); status == "running" && flags["f"] != "true" && flags["force"] != "true" {
				return outcome{out: b.String(), err: "Error response from daemon: cannot remove container \"/" + c.Name + "\": container is running: stop the container before removing or force remove\n", status: 1}, nil
			}
			d.removeContainer(c)
			b.WriteString(name + "\n")
		}
		return outcome{out: b.String()}, nil
	case "inspect":
		return s.dockerInspect(w, rest, false)
	case "port":
		if len(rest) == 0 {
			return failure("docker port: requires 1 argument")
		}
		c := d.container(rest[0])
		if c == nil {
			return failure("Error response from daemon: No such container: " + rest[0])
		}
		var b strings.Builder
		for _, p := range c.Ports {
			fmt.Fprintf(&b, "%d/tcp -> %s:%d\n", p.Container, firstNonEmpty(p.HostIP, "0.0.0.0"), p.Host)
		}
		return outcome{out: b.String()}, nil
	case "stats":
		t := table{header: []string{"CONTAINER ID", "NAME", "CPU %", "MEM USAGE / LIMIT", "MEM %", "NET I/O", "BLOCK I/O", "PIDS"}}
		for _, c := range d.Containers {
			if status, _, _ := w.containerState(c); status != "running" {
				continue
			}
			b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
			t.add(shortID(c.ID), c.Name, fmt.Sprintf("%.2f%%", 0.05+float64(len(c.Log))*0.01), fmt.Sprintf("%.2fMiB / 7.65GiB", float64(b.Memory)), fmt.Sprintf("%.2f%%", float64(b.Memory)/78.3), "1.2kB / 0B", "0B / 0B", "8")
		}
		return outcome{out: t.render(false)}, nil
	case "volume":
		return s.dockerVolume(w, rest)
	case "network":
		if len(rest) > 0 && (rest[0] == "ls" || rest[0] == "list") {
			t := table{header: []string{"NETWORK ID", "NAME", "DRIVER", "SCOPE"}}
			for _, n := range append([]string{"bridge", "host", "none"}, d.Networks...) {
				t.add(shortID(hashOf("net", n)), n, map[bool]string{true: "bridge", false: n}[n != "host" && n != "none"], "local")
			}
			return outcome{out: t.render(false)}, nil
		}
		if len(rest) > 1 && rest[0] == "create" {
			d.Networks = append(d.Networks, rest[len(rest)-1])
			return outcome{out: hashOf("net", rest[len(rest)-1]) + "\n"}, nil
		}
		return failure("docker network: ls|create NAME")
	case "compose":
		return s.dockerCompose(w, rest)
	case "system":
		if len(rest) > 0 && rest[0] == "df" {
			return outcome{out: fmt.Sprintf("TYPE            TOTAL     ACTIVE    SIZE      RECLAIMABLE\nImages          %d         %d         %.0fMB     0B (0%%)\nContainers      %d         %d         0B        0B\n", len(d.Images), len(d.Containers), d.totalSize(), len(d.Containers), len(d.Containers))}, nil
		}
		if len(rest) > 0 && rest[0] == "prune" {
			n := 0
			var kept []*DContainer
			for _, c := range d.Containers {
				if status, _, _ := w.containerState(c); status == "running" {
					kept = append(kept, c)
				} else {
					n++
				}
			}
			d.Containers = kept
			return outcome{out: fmt.Sprintf("Deleted Containers: %d\nTotal reclaimed space: 0B\n", n)}, nil
		}
	}
	return failure("docker: '" + sub + "' is not a docker command.\nSee 'docker --help'")
}

const dockerHelp = `docker against the lab's simulated container engine (nothing executes).

  build -t NAME[:TAG] [-f Dockerfile] DIR   build from a Dockerfile in /lab
  images · image ls|inspect|rm · tag · rmi · pull · push (to the lab registry)
  run [-d] [--name N] [-p HOST:CONTAINER] [-e K=V] [--rm] [-v VOL:/path] IMAGE [CMD]
  ps [-a] [--filter name=N] · logs [--tail N] · exec NAME CMD · inspect [--format '{{...}}']
  stop · start · restart · kill · rm [-f] · port · stats · volume ls|create|rm · network ls
  compose [-p NAME] up [-d] [--build] | ps | logs [--tail N] | exec SVC CMD | down [-v] | config
  buildx ls | build --platform linux/amd64,linux/arm64 -t NAME [--push] DIR | imagetools inspect NAME

curl http://localhost:HOSTPORT reaches a published port. Images pushed to any
registry host land in the lab registry, which the simulated cluster pulls from;
kind load docker-image copies a local image onto the cluster's nodes.
`

func (d *Docker) totalSize() float64 {
	total := 0.0
	for _, i := range d.Images {
		total += i.SizeMB
	}
	return total
}

func (d *Docker) removeContainer(c *DContainer) {
	for i, x := range d.Containers {
		if x == c {
			d.Containers = append(d.Containers[:i], d.Containers[i+1:]...)
			return
		}
	}
}

func pullText(ref string) string {
	tag := ref[strings.LastIndex(ref, ":")+1:]
	return fmt.Sprintf("%s: Pulling from %s\n%s: Pull complete\nDigest: sha256:%s\nStatus: Downloaded newer image for %s\n%s\n", tag, strings.TrimSuffix(ref, ":"+tag), shortID(hashOf("layer", ref)), hashOf("digest", ref), ref, ref)
}

// pullable: the catalog (the lab's registry mirror) or something pushed.
func (s *Shell) pullable(w *World, ref string) bool {
	if lookupImage(ref, nil, map[string]string{"POSTGRES_PASSWORD": "x", "MYSQL_ROOT_PASSWORD": "x", "DATABASE_URL": "x"}, 0).Exists {
		return true
	}
	return contains(w.docker().Registry, normalizeRef(ref))
}

func (s *Shell) pullImage(w *World, ref string) *DImage {
	d := w.docker()
	if img := d.image(ref); img != nil {
		return img
	}
	img := &DImage{Refs: []string{normalizeRef(ref)}, ID: "sha256:" + hashOf("image", ref), Created: w.Clock - 86400*9, SizeMB: 48 + float64(len(ref)%40), Base: ref}
	d.Images = append(d.Images, img)
	return img
}

// ---- build

type dockerStage struct {
	name, base string
	img        *DImage
	files      map[string]bool
}

func (s *Shell) dockerBuild(w *World, args []string, platforms []string) (outcome, error) {
	d := w.docker()
	flags, pos := dockerFlags(args, []string{"t", "tag", "f", "file", "build-arg", "platform", "target", "label", "progress", "network", "secret", "ssh", "cache-from", "cache-to", "o", "output"})
	if len(pos) == 0 {
		return failure("ERROR: \"docker buildx build\" requires exactly 1 argument.\nUsage:  docker build [OPTIONS] PATH | URL | -")
	}
	ctxDir, err := s.resolve(pos[0])
	if err != nil || !s.state.Dirs[ctxDir] {
		return failure("ERROR: unable to prepare context: path \"" + pos[0] + "\" not found")
	}
	dockerfile := ctxDir + "/Dockerfile"
	if f := flags["f"] + flags["file"]; f != "" {
		if dockerfile, err = s.resolve(f); err != nil {
			return failure("ERROR: " + err.Error())
		}
	}
	text, ok := s.state.Files[dockerfile]
	if !ok {
		return failure("ERROR: failed to solve: failed to read dockerfile: open Dockerfile: no such file or directory")
	}
	tags := strings.Split(firstNonEmpty(flags["t"], flags["tag"]), ",")
	var stages []*dockerStage
	var cur *dockerStage
	var steps []string
	var lines []string
	// join continuation lines
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], "\\") {
			lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], "\\") + " " + line
			continue
		}
		lines = append(lines, line)
	}
	ctxFiles := map[string]bool{}
	for f := range s.state.Files {
		if strings.HasPrefix(f, ctxDir+"/") {
			ctxFiles[strings.TrimPrefix(f, ctxDir+"/")] = true
		}
	}
	args0 := map[string]string{}
	for _, kv := range strings.Split(flags["build-arg"], ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			args0[k] = v
		}
	}
	for n, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		instr, rest, _ := strings.Cut(line, " ")
		instr = strings.ToUpper(instr)
		rest = strings.TrimSpace(rest)
		for k, v := range args0 {
			rest = strings.ReplaceAll(rest, "${"+k+"}", v)
			rest = strings.ReplaceAll(rest, "$"+k, v)
		}
		if cur == nil && instr != "FROM" && instr != "ARG" {
			return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: no build stage in current context", n+1))
		}
		switch instr {
		case "FROM":
			fields := strings.Fields(rest)
			var platform string
			for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
				platform = fields[0]
				fields = fields[1:]
			}
			_ = platform
			if len(fields) == 0 {
				return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: FROM requires either one or three arguments", n+1))
			}
			base := fields[0]
			name := strconv.Itoa(len(stages))
			if len(fields) == 3 && strings.EqualFold(fields[1], "AS") {
				name = fields[2]
			}
			cur = &dockerStage{name: name, base: base, img: &DImage{Base: base, Env: map[string]string{}}, files: map[string]bool{}}
			for _, st := range stages {
				if st.name == base {
					cur.img.Base = st.img.Base
					for f := range st.files {
						cur.files[f] = true
					}
				}
			}
			if base != "scratch" && !s.isStage(stages, base) && !s.pullable(w, base) && d.image(base) == nil {
				return failure(fmt.Sprintf("ERROR: failed to solve: %s: failed to resolve source metadata for docker.io/%s: not found", base, base))
			}
			stages = append(stages, cur)
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] FROM %s", cur.name, base))
		case "WORKDIR":
			cur.img.Workdir = rest
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] WORKDIR %s", cur.name, rest))
		case "COPY", "ADD":
			fields := strings.Fields(rest)
			from := ""
			for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
				if strings.HasPrefix(fields[0], "--from=") {
					from = strings.TrimPrefix(fields[0], "--from=")
				}
				fields = fields[1:]
			}
			if strings.HasPrefix(rest, "[") {
				var list []string
				_ = json.Unmarshal([]byte(rest), &list)
				fields = list
			}
			if len(fields) < 2 {
				return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: COPY requires at least two arguments", n+1))
			}
			srcs, dst := fields[:len(fields)-1], fields[len(fields)-1]
			if from == "" {
				for _, src := range srcs {
					if src == "." || src == "./" {
						continue
					}
					clean := strings.TrimPrefix(path.Clean(src), "./")
					found := ctxFiles[clean]
					for f := range ctxFiles {
						if strings.HasPrefix(f, clean+"/") || globMatch(clean, f) {
							found = true
						}
					}
					if !found && !strings.ContainsAny(clean, "*?") {
						return failure(fmt.Sprintf("ERROR: failed to solve: failed to compute cache key: failed to calculate checksum of ref: \"/%s\": not found", clean))
					}
				}
			} else if !s.isStage(stages, from) {
				return failure("ERROR: failed to solve: " + from + ": failed to resolve source metadata: no build stage named " + from)
			}
			cur.files[dst] = true
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] %s %s", cur.name, instr, rest))
		case "RUN":
			if strings.Contains(rest, "go build") {
				out := "app"
				if i := strings.Index(rest, "-o "); i >= 0 {
					out = path.Base(strings.Fields(rest[i+3:])[0])
				}
				if !ctxFiles["go.mod"] && !anyGo(ctxFiles) {
					return failure(fmt.Sprintf("ERROR: failed to solve: process \"/bin/sh -c %s\" did not complete successfully: exit code: 1\n------\n > [%s] RUN %s:\ngo: go.mod file not found in current directory or any parent directory; see 'go help modules'", rest, cur.name, rest))
				}
				cur.img.App = out
				cur.files["/out/"+out] = true
			}
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] RUN %s", cur.name, truncate(rest, 70)))
		case "ENV":
			if k, v, ok := strings.Cut(rest, "="); ok {
				cur.img.Env[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
			} else if k, v, ok := strings.Cut(rest, " "); ok {
				cur.img.Env[k] = strings.TrimSpace(v)
			}
		case "EXPOSE":
			for _, p := range strings.Fields(rest) {
				if n, err := strconv.Atoi(strings.TrimSuffix(p, "/tcp")); err == nil {
					cur.img.Ports = append(cur.img.Ports, n)
				}
			}
		case "USER":
			cur.img.User = rest
		case "ENTRYPOINT", "CMD":
			var list []string
			if err := json.Unmarshal([]byte(rest), &list); err != nil {
				list = []string{"/bin/sh", "-c", rest}
			}
			if instr == "ENTRYPOINT" {
				cur.img.Entrypoint = list
			} else {
				cur.img.Cmd = list
			}
		case "ARG", "LABEL", "HEALTHCHECK", "STOPSIGNAL", "VOLUME", "SHELL", "ONBUILD":
			if instr == "LABEL" && cur != nil {
				if cur.img.Labels == nil {
					cur.img.Labels = map[string]string{}
				}
				if k, v, ok := strings.Cut(rest, "="); ok {
					cur.img.Labels[k] = strings.Trim(v, `"`)
				}
			}
		default:
			return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: unknown instruction: %s", n+1, instr))
		}
	}
	if cur == nil {
		return failure("ERROR: failed to solve: the Dockerfile has no FROM")
	}
	final := cur.img
	// a scratch or distroless image gets its app from an earlier stage
	if final.App == "" {
		for _, st := range stages {
			if st.img.App != "" {
				for f := range cur.files {
					if strings.Contains(f, st.img.App) || strings.HasPrefix(f, "/") {
						final.App = st.img.App
					}
				}
			}
		}
	}
	if final.App != "" && len(final.Ports) == 0 {
		final.Ports = nil
	}
	if final.Base == "scratch" && final.App == "" {
		return failure("ERROR: the image has nothing to run: FROM scratch needs a binary COPY --from an earlier stage")
	}
	if len(platforms) == 0 {
		platforms = []string{"linux/arm64"}
	}
	final.Platforms = platforms
	final.Created = w.Clock
	final.ID = "sha256:" + hashOf("build", text, strings.Join(sortedKeys(ctxFiles), ","))
	final.SizeMB = map[bool]float64{true: 9.8, false: 62}[final.Base == "scratch" || strings.Contains(final.Base, "distroless")]
	var refs []string
	for _, t := range tags {
		if t != "" {
			refs = append(refs, normalizeRef(t))
		}
	}
	if len(refs) == 0 {
		refs = []string{"<none>:<none>"}
	}
	final.Refs = refs
	// a rebuilt tag moves to the new image
	for _, img := range d.Images {
		var kept []string
		for _, r := range img.Refs {
			if !contains(refs, r) {
				kept = append(kept, r)
			}
		}
		img.Refs = kept
	}
	var images []*DImage
	for _, img := range d.Images {
		if len(img.Refs) > 0 && img.ID != final.ID {
			images = append(images, img)
		}
	}
	d.Images = append(images, final)
	var b strings.Builder
	total := len(steps) + 2
	fmt.Fprintf(&b, "[+] Building %.1fs (%d/%d) FINISHED\n => [internal] load build definition from Dockerfile\n => [internal] load metadata for docker.io/%s\n => [internal] load .dockerignore\n", 4.2+float64(len(steps))*1.3, total, total, stages[0].base)
	counts := map[string]int{}
	for _, st := range steps {
		name := st[1:strings.Index(st, " ")]
		counts[name]++
	}
	seen := map[string]int{}
	for _, st := range steps {
		name := st[1:strings.Index(st, " ")]
		seen[name]++
		fmt.Fprintf(&b, " => "+st+"\n", seen[name], counts[name])
	}
	fmt.Fprintf(&b, " => exporting to image\n => => exporting layers\n => => writing image %s\n", final.ID)
	for _, r := range refs {
		fmt.Fprintf(&b, " => => naming to docker.io/%s\n", strings.TrimPrefix(r, "docker.io/"))
	}
	w.Clock += 4
	return outcome{out: b.String()}, nil
}

func anyGo(files map[string]bool) bool {
	for f := range files {
		if strings.HasSuffix(f, ".go") {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}

func (s *Shell) isStage(stages []*dockerStage, name string) bool {
	for _, st := range stages {
		if st.name == name {
			return true
		}
	}
	return false
}

func (s *Shell) dockerBuildx(w *World, args []string) (outcome, error) {
	if len(args) == 0 || args[0] == "ls" {
		return outcome{out: "NAME/NODE           DRIVER/ENDPOINT     STATUS    BUILDKIT   PLATFORMS\ndefault*            docker\n \\_ default          \\_ default         running   v0.21.0    linux/arm64, linux/amd64, linux/amd64/v2\n"}, nil
	}
	switch args[0] {
	case "build":
		flags, _ := dockerFlags(args[1:], []string{"t", "tag", "f", "file", "build-arg", "platform", "target"})
		platforms := strings.Split(firstNonEmpty(flags["platform"], "linux/arm64"), ",")
		r, err := s.dockerBuild(w, args[1:], platforms)
		if r.status == 0 && flags["push"] == "true" {
			for _, t := range strings.Split(firstNonEmpty(flags["t"], flags["tag"]), ",") {
				if t == "" {
					continue
				}
				p, _ := s.dockerPush(w, normalizeRef(t))
				r.out += p.out
				r.err += p.err
				r.status = max(r.status, p.status)
			}
		}
		return r, err
	case "imagetools":
		if len(args) < 3 || args[1] != "inspect" {
			return failure("docker buildx imagetools inspect NAME")
		}
		ref := normalizeRef(args[2])
		img := w.docker().image(ref)
		if img == nil || !contains(w.docker().Registry, ref) {
			return failure("ERROR: " + ref + ": not found")
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Name:      %s\nMediaType: application/vnd.oci.image.index.v1+json\nDigest:    sha256:%s\n\nManifests:\n", ref, hashOf("index", ref))
		for _, p := range img.Platforms {
			fmt.Fprintf(&b, "  Name:        %s@sha256:%s\n  MediaType:   application/vnd.oci.image.manifest.v1+json\n  Platform:    %s\n\n", ref, hashOf("manifest", ref, p), p)
		}
		return outcome{out: b.String()}, nil
	}
	return failure("docker buildx: ls | build | imagetools inspect")
}

func (s *Shell) dockerPush(w *World, ref string) (outcome, error) {
	d := w.docker()
	img := d.image(ref)
	if img == nil {
		return outcome{err: "An image does not exist locally with the tag: " + strings.TrimSuffix(ref, ":latest") + "\n", status: 1}, nil
	}
	repo := ref[:strings.LastIndex(ref, ":")]
	if !strings.Contains(strings.Split(repo, "/")[0], ".") && !strings.Contains(strings.Split(repo, "/")[0], ":") && strings.Count(repo, "/") < 1 {
		return outcome{err: "denied: requested access to the resource is denied\n(lab: tag the image for a registry first, for example docker tag " + ref + " registry.lab/" + ref + ")\n", status: 1}, nil
	}
	if !contains(d.Registry, ref) {
		d.Registry = append(d.Registry, ref)
	}
	digest := hashOf("digest", img.ID)
	return outcome{out: fmt.Sprintf("The push refers to repository [%s]\n%s: Pushed\n%s: digest: sha256:%s size: 1159\n", repo, shortID(hashOf("layer", img.ID)), ref[strings.LastIndex(ref, ":")+1:], digest)}, nil
}

func (s *Shell) dockerTag(w *World, args []string) (outcome, error) {
	if len(args) != 2 {
		return failure("\"docker tag\" requires exactly 2 arguments.\nUsage:  docker tag SOURCE_IMAGE[:TAG] TARGET_IMAGE[:TAG]")
	}
	img := w.docker().image(args[0])
	if img == nil {
		return failure("Error response from daemon: No such image: " + args[0])
	}
	ref := normalizeRef(args[1])
	if !contains(img.Refs, ref) {
		img.Refs = append(img.Refs, ref)
	}
	return outcome{}, nil
}

func (s *Shell) dockerRmi(w *World, args []string) (outcome, error) {
	d := w.docker()
	_, pos := splitFlags(args)
	var b strings.Builder
	for _, ref := range pos {
		img := d.image(ref)
		if img == nil {
			return outcome{out: b.String(), err: "Error response from daemon: No such image: " + ref + "\n", status: 1}, nil
		}
		for _, c := range d.Containers {
			if d.image(c.Image) == img {
				return outcome{out: b.String(), err: fmt.Sprintf("Error response from daemon: conflict: unable to delete %s (must be forced) - image is being used by stopped container %s\n", ref, shortID(c.ID)), status: 1}, nil
			}
		}
		var kept []string
		for _, r := range img.Refs {
			if r != normalizeRef(ref) {
				kept = append(kept, r)
			}
		}
		fmt.Fprintf(&b, "Untagged: %s\n", normalizeRef(ref))
		img.Refs = kept
		if len(kept) == 0 {
			for i, x := range d.Images {
				if x == img {
					d.Images = append(d.Images[:i], d.Images[i+1:]...)
					break
				}
			}
			fmt.Fprintf(&b, "Deleted: %s\n", img.ID)
		}
	}
	return outcome{out: b.String()}, nil
}

func (s *Shell) dockerImages(w *World, args []string) (outcome, error) {
	flags, pos := splitFlags(args)
	t := table{header: []string{"REPOSITORY", "TAG", "IMAGE ID", "CREATED", "SIZE"}}
	type row struct{ repo, tag string; img *DImage }
	var rows []row
	for _, img := range w.docker().Images {
		for _, r := range img.Refs {
			i := strings.LastIndex(r, ":")
			repo, tag := r[:i], r[i+1:]
			if len(pos) > 0 && repo != pos[0] && strings.TrimPrefix(repo, "docker.io/library/") != pos[0] {
				continue
			}
			rows = append(rows, row{repo, tag, img})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].img.Created > rows[j].img.Created })
	if flags["q"] == "true" {
		var b strings.Builder
		for _, r := range rows {
			b.WriteString(shortID(r.img.ID) + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	for _, r := range rows {
		t.add(r.repo, r.tag, shortID(r.img.ID), ageWords(w.Clock-r.img.Created), fmt.Sprintf("%.1fMB", r.img.SizeMB))
	}
	return outcome{out: t.render(false)}, nil
}

func ageWords(seconds float64) string {
	switch s := int(seconds); {
	case s < 60:
		return "Less than a minute ago"
	case s < 3600:
		return fmt.Sprintf("%d minutes ago", s/60)
	case s < 86400:
		return fmt.Sprintf("%d hours ago", s/3600)
	default:
		return fmt.Sprintf("%d days ago", s/86400)
	}
}

// ---- run, ps, exec, inspect

func (s *Shell) dockerRun(w *World, args []string, project, service string) (outcome, error) {
	d := w.docker()
	var image string
	var cmd []string
	opts := map[string][]string{}
	bools := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			image = a
			cmd = args[i+1:]
			break
		}
		name := strings.TrimLeft(a, "-")
		if k, v, ok := strings.Cut(name, "="); ok {
			opts[k] = append(opts[k], v)
			continue
		}
		switch name {
		case "d", "detach", "rm", "it", "i", "t", "ti", "privileged", "init", "read-only":
			bools[name] = true
		default:
			if i+1 < len(args) {
				opts[name] = append(opts[name], args[i+1])
				i++
			}
		}
	}
	if image == "" {
		return failure("\"docker run\" requires at least 1 argument.\nUsage:  docker run [OPTIONS] IMAGE [COMMAND] [ARG...]")
	}
	ref := normalizeRef(image)
	var pulled string
	if d.image(ref) == nil {
		if !s.pullable(w, ref) {
			return outcome{err: "Unable to find image '" + ref + "' locally\ndocker: Error response from daemon: " + lookupImage(ref, nil, nil, 0).PullError + "\n", status: 125}, nil
		}
		s.pullImage(w, ref)
		pulled = "Unable to find image '" + ref + "' locally\n" + pullText(ref)
	}
	name := firstNonEmpty(last(opts["name"]), dockerName(w))
	if d.container(name) != nil {
		return outcome{err: fmt.Sprintf("docker: Error response from daemon: Conflict. The container name \"/%s\" is already in use by container \"%s\". You have to remove (or rename) that container to be able to reuse that name.\n", name, d.container(name).ID), status: 125}, nil
	}
	c := &DContainer{ID: hashOf("container", name, strconv.Itoa(d.Serial)), Name: name, Image: ref, Created: w.Clock, Started: w.Clock, Env: map[string]string{}, Cmd: cmd, AutoRm: bools["rm"], Project: project, Service: service, Restart: last(opts["restart"]), Ran: true}
	d.Serial++
	if img := d.image(ref); img != nil {
		for k, v := range img.Env {
			c.Env[k] = v
		}
	}
	for _, e := range append(opts["e"], opts["env"]...) {
		k, v, _ := strings.Cut(e, "=")
		c.Env[k] = v
	}
	for _, p := range append(opts["p"], opts["publish"]...) {
		parts := strings.Split(p, ":")
		var dp DPort
		switch len(parts) {
		case 1:
			dp.Container = asInt(strings.TrimSuffix(parts[0], "/tcp"), 0)
			dp.Host = 32768 + d.Serial
		case 2:
			dp.Host, dp.Container = asInt(parts[0], 0), asInt(strings.TrimSuffix(parts[1], "/tcp"), 0)
		default:
			dp.HostIP, dp.Host, dp.Container = parts[0], asInt(parts[1], 0), asInt(strings.TrimSuffix(parts[2], "/tcp"), 0)
		}
		for _, other := range d.Containers {
			if st, _, _ := w.containerState(other); st == "running" {
				for _, op := range other.Ports {
					if op.Host == dp.Host {
						return outcome{err: fmt.Sprintf("docker: Error response from daemon: driver failed programming external connectivity on endpoint %s: Bind for 0.0.0.0:%d failed: port is already allocated.\n", name, dp.Host), status: 125}, nil
					}
				}
			}
		}
		c.Ports = append(c.Ports, dp)
	}
	for _, v := range append(opts["v"], opts["volume"]...) {
		c.Mounts = append(c.Mounts, v)
		if vol, _, ok := strings.Cut(v, ":"); ok && !strings.HasPrefix(vol, "/") && !strings.HasPrefix(vol, ".") && !contains(d.Volumes, vol) {
			d.Volumes = append(d.Volumes, vol)
		}
	}
	c.Network = last(opts["network"])
	d.Containers = append(d.Containers, c)
	b := w.behaviorOfImage(ref, cmd, c.Env)
	if !bools["d"] && !bools["detach"] {
		// foreground: wait for it to finish (or show its start for servers)
		if b.Completes || b.Crash {
			w.Clock += maxf(b.Duration, b.CrashAfter)
			logs := strings.Join(w.containerLogs(c), "\n")
			_, code, _ := w.containerState(c)
			if c.AutoRm {
				d.removeContainer(c)
			}
			if logs != "" {
				logs += "\n"
			}
			return outcome{out: pulled + logs, status: code}, nil
		}
		return outcome{out: pulled + strings.Join(b.StartLog, "\n") + "\n", err: "(lab: a server in the foreground would hold the terminal; it keeps running in the background here. Stop it with docker stop " + name + ")\n"}, nil
	}
	return outcome{out: pulled + c.ID + "\n"}, nil
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func last(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[len(xs)-1]
}

var adjectives = []string{"brave", "calm", "eager", "fervent", "gifted", "happy", "jolly", "keen", "lucid", "nifty"}
var scientists = []string{"turing", "hopper", "lovelace", "pike", "thompson", "ritchie", "knuth", "liskov", "hamilton", "dijkstra"}

func dockerName(w *World) string {
	n := w.docker().Serial
	return adjectives[n%len(adjectives)] + "_" + scientists[(n/len(adjectives)+n)%len(scientists)]
}

func (s *Shell) dockerPs(w *World, args []string) (outcome, error) {
	flags, _ := splitFlags(args)
	all := flags["a"] == "true" || flags["all"] == "true"
	filter := flags["filter"] + flags["f"]
	t := table{header: []string{"CONTAINER ID", "IMAGE", "COMMAND", "CREATED", "STATUS", "PORTS", "NAMES"}}
	var b strings.Builder
	for _, c := range w.docker().Containers {
		status, code, since := w.containerState(c)
		if !all && status != "running" && status != "restarting" {
			continue
		}
		if k, v, ok := strings.Cut(filter, "="); ok {
			if k == "name" && !strings.Contains(c.Name, v) || k == "status" && status != v || k == "ancestor" && c.Image != normalizeRef(v) {
				continue
			}
		}
		if flags["q"] == "true" {
			b.WriteString(shortID(c.ID) + "\n")
			continue
		}
		text := "Up " + humanSince(w.Clock-since)
		switch status {
		case "exited":
			text = fmt.Sprintf("Exited (%d) %s ago", code, humanSince(w.Clock-since))
		case "created":
			text = "Created"
		case "restarting":
			text = fmt.Sprintf("Restarting (%d) %s ago", code, humanSince(w.Clock-since))
		}
		var ports []string
		for _, p := range c.Ports {
			ports = append(ports, fmt.Sprintf("%s:%d->%d/tcp", firstNonEmpty(p.HostIP, "0.0.0.0"), p.Host, p.Container))
		}
		command := strings.Join(c.Cmd, " ")
		if command == "" {
			if img := w.docker().image(c.Image); img != nil {
				command = strings.Join(append(append([]string(nil), img.Entrypoint...), img.Cmd...), " ")
			}
		}
		t.add(shortID(c.ID), strings.TrimSuffix(c.Image, ":latest"), strconv.Quote(truncate(firstNonEmpty(command, "/docker-entrypoint.sh"), 20)), humanSince(w.Clock-c.Created)+" ago", text, strings.Join(ports, ", "), c.Name)
	}
	if flags["q"] == "true" {
		return outcome{out: b.String()}, nil
	}
	return outcome{out: t.render(false)}, nil
}

func humanSince(seconds float64) string {
	switch s := int(seconds); {
	case s < 1:
		return "Less than a second"
	case s < 60:
		return fmt.Sprintf("%d seconds", s)
	case s < 3600:
		if s/60 == 1 {
			return "About a minute"
		}
		return fmt.Sprintf("%d minutes", s/60)
	default:
		return fmt.Sprintf("%d hours", s/3600)
	}
}

func (s *Shell) dockerExec(w *World, args []string) (outcome, error) {
	var pos []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") && len(pos) == 0 {
			if args[i] == "-e" || args[i] == "-u" || args[i] == "-w" {
				i++
			}
			continue
		}
		pos = append(pos, args[i])
	}
	if len(pos) < 2 {
		return failure("\"docker exec\" requires at least 2 arguments.\nUsage:  docker exec [OPTIONS] CONTAINER COMMAND [ARG...]")
	}
	c := w.docker().container(pos[0])
	if c == nil {
		return failure("Error response from daemon: No such container: " + pos[0])
	}
	if status, _, _ := w.containerState(c); status != "running" {
		return failure("Error response from daemon: container " + shortID(c.ID) + " is not running")
	}
	cmd := pos[1:]
	switch cmd[0] {
	case "env", "printenv":
		var b strings.Builder
		env := map[string]string{"HOSTNAME": shortID(c.ID), "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
		for k, v := range c.Env {
			env[k] = v
		}
		for _, k := range sortedKeys(env) {
			b.WriteString(k + "=" + env[k] + "\n")
		}
		return outcome{out: b.String()}, nil
	case "redis-cli":
		switch strings.ToUpper(strings.Join(cmd[1:], " ")) {
		case "", "PING":
			return outcome{out: "PONG\n"}, nil
		}
		if len(cmd) > 1 && strings.EqualFold(cmd[1], "SET") {
			return outcome{out: "OK\n"}, nil
		}
		if len(cmd) > 1 && strings.EqualFold(cmd[1], "GET") {
			return outcome{out: "hello\n"}, nil
		}
		return outcome{out: "OK\n"}, nil
	case "hostname":
		return outcome{out: shortID(c.ID) + "\n"}, nil
	case "cat", "ls", "sh", "/bin/sh", "bash":
		if img := w.docker().image(c.Image); img != nil && img.Base == "scratch" {
			return outcome{err: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: %q: executable file not found in $PATH: unknown\n(lab: a FROM scratch image has no shell or tools — only your binary)\n", cmd[0]), status: 127}, nil
		}
		return outcome{out: "(lab: inside the container — env, hostname and redis-cli are simulated)\n"}, nil
	case "wget", "curl":
		return outcome{out: "(lab: from inside a container, use the published port from your terminal: curl http://localhost:PORT)\n"}, nil
	}
	return outcome{err: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: %q: executable file not found in $PATH: unknown\n", cmd[0]), status: 127}, nil
}

func (s *Shell) dockerInspect(w *World, args []string, imagesOnly bool) (outcome, error) {
	flags, pos := splitFlags(args)
	format := firstNonEmpty(flags["format"], flags["f"])
	var docs []any
	for _, name := range pos {
		var doc map[string]any
		if c := w.docker().container(name); c != nil && !imagesOnly {
			status, code, _ := w.containerState(c)
			var mounts []any
			for _, m := range c.Mounts {
				src, dst, _ := strings.Cut(m, ":")
				typ := "volume"
				if strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") {
					typ = "bind"
				}
				mounts = append(mounts, map[string]any{"Type": typ, "Name": src, "Source": "/var/lib/docker/volumes/" + src + "/_data", "Destination": dst, "RW": true})
			}
			if mounts == nil {
				mounts = []any{}
			}
			var env []any
			for _, k := range sortedKeys(c.Env) {
				env = append(env, k+"="+c.Env[k])
			}
			doc = map[string]any{"Id": c.ID, "Name": "/" + c.Name, "Image": c.Image,
				"State":  map[string]any{"Status": status, "Running": status == "running", "ExitCode": code, "OOMKilled": code == 137, "Restarting": status == "restarting"},
				"Config": map[string]any{"Image": c.Image, "Env": env, "Cmd": c.Cmd, "Hostname": shortID(c.ID)},
				"Mounts": mounts, "HostConfig": map[string]any{"RestartPolicy": map[string]any{"Name": firstNonEmpty(c.Restart, "no")}},
				"NetworkSettings": map[string]any{"IPAddress": "172.17.0." + strconv.Itoa(2+len(c.Name)%200)}}
		} else if img := w.docker().image(name); img != nil {
			var digests []any
			for _, r := range img.Refs {
				if contains(w.docker().Registry, r) {
					digests = append(digests, r[:strings.LastIndex(r, ":")]+"@sha256:"+hashOf("digest", img.ID))
				}
			}
			if digests == nil {
				digests = []any{}
			}
			var ports = map[string]any{}
			for _, p := range img.Ports {
				ports[strconv.Itoa(p)+"/tcp"] = map[string]any{}
			}
			ep := []any{}
			for _, e := range img.Entrypoint {
				ep = append(ep, e)
			}
			var cmdList any = nil
			if len(img.Cmd) > 0 {
				cl := []any{}
				for _, e := range img.Cmd {
					cl = append(cl, e)
				}
				cmdList = cl
			}
			var epAny any = nil
			if len(ep) > 0 {
				epAny = ep
			}
			doc = map[string]any{"Id": img.ID, "RepoTags": img.Refs, "RepoDigests": digests, "Architecture": strings.TrimPrefix(img.Platforms0(), "linux/"), "Os": "linux", "Size": int(img.SizeMB * 1e6),
				"Config": map[string]any{"User": img.User, "Entrypoint": epAny, "Cmd": cmdList, "ExposedPorts": ports, "WorkingDir": img.Workdir, "Labels": img.Labels}}
		} else {
			kind := "object"
			if imagesOnly {
				kind = "image"
			}
			return outcome{out: "[]\n", err: "Error response from daemon: No such " + kind + ": " + name + "\n", status: 1}, nil
		}
		docs = append(docs, doc)
	}
	if format == "" {
		data, _ := json.MarshalIndent(docs, "", "    ")
		return outcome{out: string(data) + "\n"}, nil
	}
	tpl, err := template.New("f").Funcs(template.FuncMap{"json": func(v any) string { b, _ := json.Marshal(v); return string(b) }, "upper": strings.ToUpper, "lower": strings.ToLower, "join": func(v []any, sep string) string {
		var parts []string
		for _, x := range v {
			parts = append(parts, fmt.Sprint(x))
		}
		return strings.Join(parts, sep)
	}}).Option("missingkey=zero").Parse(format)
	if err != nil {
		return failure("template parsing error: " + err.Error())
	}
	var b strings.Builder
	for _, doc := range docs {
		if err := tpl.Execute(&b, doc); err != nil {
			return failure("template: " + err.Error())
		}
		b.WriteString("\n")
	}
	return outcome{out: strings.ReplaceAll(b.String(), "<no value>", "")}, nil
}

func (img *DImage) Platforms0() string {
	if len(img.Platforms) == 0 {
		return "linux/arm64"
	}
	return img.Platforms[0]
}

func (s *Shell) dockerVolume(w *World, args []string) (outcome, error) {
	d := w.docker()
	if len(args) == 0 || args[0] == "ls" {
		t := table{header: []string{"DRIVER", "VOLUME NAME"}}
		for _, v := range d.Volumes {
			t.add("local", v)
		}
		return outcome{out: t.render(false)}, nil
	}
	switch args[0] {
	case "create":
		name := hashOf("vol", strconv.Itoa(len(d.Volumes)))[:32]
		if len(args) > 1 {
			name = args[len(args)-1]
		}
		if !contains(d.Volumes, name) {
			d.Volumes = append(d.Volumes, name)
		}
		return outcome{out: name + "\n"}, nil
	case "rm":
		var kept []string
		for _, v := range d.Volumes {
			if !contains(args[1:], v) {
				kept = append(kept, v)
			}
		}
		d.Volumes = kept
		return outcome{out: strings.Join(args[1:], "\n") + "\n"}, nil
	case "inspect":
		var docs []any
		for _, v := range args[1:] {
			docs = append(docs, map[string]any{"Driver": "local", "Mountpoint": "/var/lib/docker/volumes/" + v + "/_data", "Name": v, "Scope": "local"})
		}
		data, _ := json.MarshalIndent(docs, "", "    ")
		return outcome{out: string(data) + "\n"}, nil
	}
	return failure("docker volume: ls|create|rm|inspect")
}

// dockerRequest answers curl http://localhost:PORT from a published port.
func (w *World) dockerRequest(port int, path, host string) (response, bool) {
	if w.Docker == nil {
		return response{}, false
	}
	for _, c := range w.Docker.Containers {
		for _, p := range c.Ports {
			if p.Host != port {
				continue
			}
			status, _, _ := w.containerState(c)
			if status != "running" {
				return response{Err: fmt.Sprintf("Failed to connect to localhost port %d after 0 ms: Couldn't connect to server\n(lab: container %s is %s; docker logs %s)", port, c.Name, status, c.Name), Exit: 7}, true
			}
			b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
			if !contains(intsToStrings(b.Ports), strconv.Itoa(p.Container)) {
				return response{Err: fmt.Sprintf("Recv failure: Connection reset by peer\n(lab: nothing in %s listens on port %d)", c.Name, p.Container), Exit: 56}, true
			}
			if !b.serves(p.Container, strings.SplitN(path, "?", 2)[0]) {
				return response{Code: 404, Body: "404 page not found", Latency: 2}, true
			}
			body := strings.NewReplacer("$HOSTNAME", shortID(c.ID), "$POD_IP", "172.17.0.2", "$HOST", firstNonEmpty(host, "localhost"), "$TIME", "2026-11-30 12:00:00").Replace(b.Body)
			if path == "/healthz" || path == "/readyz" {
				body = "ok"
			}
			if b.AccessLog {
				c.Log = append(c.Log, fmt.Sprintf(`172.17.0.1 - - [30/Nov/2026:12:%02d:%02d +0000] "GET %s HTTP/1.1" 200 %d "-" "curl/8.11.1"`, int(w.Clock/60)%60, int(w.Clock)%60, path, len(body)))
				if len(c.Log) > 40 {
					c.Log = c.Log[len(c.Log)-40:]
				}
			}
			return response{Code: 200, Body: body, Latency: 1.5}, true
		}
	}
	return response{}, false
}

// dockerFlags splits docker's flags: the named ones take a value, the rest
// are switches. Repeated values are joined with commas.
func dockerFlags(args []string, valued []string) (map[string]string, []string) {
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		value, hasValue := "", false
		if k, v, ok := strings.Cut(name, "="); ok {
			name, value, hasValue = k, v, true
		} else if contains(valued, name) && i+1 < len(args) {
			value, hasValue = args[i+1], true
			i++
		}
		if !hasValue {
			value = "true"
		}
		if old, ok := flags[name]; ok && hasValue {
			value = old + "," + value
		}
		flags[name] = value
	}
	return flags, pos
}
