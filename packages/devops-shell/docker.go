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
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Docker struct {
	Images     []*DImage     `json:"images,omitempty"`
	Containers []*DContainer `json:"containers,omitempty"`
	Volumes    []string      `json:"volumes,omitempty"`
	Networks   []string      `json:"networks,omitempty"`
	Registry   []string      `json:"registry,omitempty"` // refs pushed to the lab registry
	Serial     int           `json:"serial"`
	// Files written into named volumes, per volume, so another container
	// that mounts the volume sees them.
	VolFiles map[string]map[string]string `json:"volFiles,omitempty"`
	Logins   []string                     `json:"logins,omitempty"`
	Cache    int                          `json:"cache,omitempty"` // build cache records
	Wall     int64                        `json:"wall,omitempty"`  // wall clock of the last docker command
	// The lab's files, for bind mounts, while a command runs. Not saved.
	labFiles map[string]string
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
	Health     *DHealth          `json:"health,omitempty"`
	History    []string          `json:"history,omitempty"` // the Dockerfile steps, oldest first
}

// DHealth is a HEALTHCHECK: the test as docker stores it (["CMD", ...],
// ["CMD-SHELL", "..."] or ["NONE"]) and its timing in seconds.
type DHealth struct {
	Test     []string `json:"test"`
	Interval float64  `json:"interval,omitempty"`
	Timeout  float64  `json:"timeout,omitempty"`
	Start    float64  `json:"start,omitempty"`
	Retries  int      `json:"retries,omitempty"`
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
	// Nets are networks joined later with docker network connect.
	Nets []string `json:"nets,omitempty"`
	// Output is what a short command printed when the lab ran it through
	// the container shell; it replaces the image's canned log.
	Output     []string          `json:"output,omitempty"`
	Health     *DHealth          `json:"health,omitempty"`
	Files      map[string]string `json:"files,omitempty"` // written inside, or docker cp'd in
	KV         map[string]string `json:"kv,omitempty"`    // redis-cli keys
	Labels     map[string]string `json:"labels,omitempty"`
	Entrypoint []string          `json:"entrypoint,omitempty"`
	Workdir    string            `json:"workdir,omitempty"`
	User       string            `json:"user,omitempty"`
	Hostname   string            `json:"hostname,omitempty"`
	Paused     bool              `json:"paused,omitempty"`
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
		if img.ID == ref || len(ref) >= 4 && (strings.HasPrefix(img.ID, "sha256:"+ref) || strings.HasPrefix(img.ID, ref)) {
			return img
		}
		for _, r := range img.Refs {
			if r == want || strings.TrimPrefix(r, "docker.io/library/") == want || strings.TrimPrefix(want, "docker.io/library/") == r {
				return img
			}
		}
	}
	return nil
}

func (d *Docker) container(nameOrID string) *DContainer {
	nameOrID = strings.TrimPrefix(nameOrID, "/")
	for _, c := range d.Containers {
		if c.Name == nameOrID {
			return c
		}
	}
	for _, c := range d.Containers {
		if strings.HasPrefix(c.ID, nameOrID) && len(nameOrID) >= 3 {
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
// the app it was built from; a catalog image behaves as in the cluster. The
// command a container runs replaces the image's CMD, as docker run does.
func (w *World) behaviorOfImage(ref string, cmd []string, env map[string]string) behavior {
	if w.Docker != nil {
		if img := w.Docker.image(ref); img != nil {
			if img.App == "" {
				run := cmd
				if len(run) == 0 {
					run = img.Cmd
				}
				base := lookupImage(img.Base, append(append([]string(nil), img.Entrypoint...), run...), env, 0)
				base.Exists = true
				if len(img.Ports) > 0 && len(base.Ports) == 0 && !base.Completes {
					base.Ports = img.Ports
				}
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
	if c.Stopped > 0 && c.Stopped <= w.Clock+0.01 {
		return "exited", c.ExitCode, c.Stopped
	}
	if c.Stopped > 0 {
		// a short command that is still finishing
		return "running", 0, c.Started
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
	if c.Paused {
		return "paused", 0, c.Started
	}
	return "running", 0, c.Started
}

func (w *World) containerLogs(c *DContainer) []string {
	if c.Output != nil {
		return append(append([]string(nil), c.Output...), c.Log...)
	}
	b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
	logs := append([]string(nil), b.StartLog...)
	if status, _, _ := w.containerState(c); status != "running" && status != "created" && status != "paused" {
		logs = append(logs, b.CrashLog...)
	}
	return append(logs, c.Log...)
}

// catchUp lets wall-clock time pass for containers between prompts, the way
// world() already does when a cluster exists.
func (w *World) dockerCatchUp() {
	d := w.docker()
	wall := now().UnixMilli()
	if w.Cluster == nil && d.Wall > 0 && wall > d.Wall {
		w.Clock += math.Min(float64(wall-d.Wall)/1000, 300)
	}
	d.Wall = wall
}

func dockerDuration(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}

// dockerTime renders virtual time as the engine's RFC 3339 timestamps.
func dockerTime(t float64) string {
	return dockerEpoch.Add(time.Duration(t * float64(time.Second))).Format("2006-01-02T15:04:05.000000000Z")
}

var dockerEpoch = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// ---- the docker command

func (s *Shell) dockerCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("docker: " + err.Error())
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		return outcome{out: dockerHelp}, nil
	}
	// global options before the command
	for len(args) > 1 && (args[0] == "--debug" || args[0] == "-D" || args[0] == "--context" || args[0] == "-c" || args[0] == "--host" || args[0] == "-H" || args[0] == "--log-level" || args[0] == "-l") {
		if args[0] == "--debug" || args[0] == "-D" {
			args = args[1:]
		} else {
			args = args[2:]
		}
	}
	if len(args) == 0 || len(args) == 1 && (args[0] == "--context" || args[0] == "-c" || args[0] == "--host" || args[0] == "-H" || args[0] == "--log-level" || args[0] == "-l") {
		// a global option with nothing after it
		return outcome{out: dockerHelp}, nil
	}
	if args[0] == "-v" || args[0] == "--version" {
		return outcome{out: "Docker version 28.1.1, build 4eba377\n"}, nil
	}
	w.dockerCatchUp()
	d := w.docker()
	d.labFiles = s.state.Files
	// containers run with --rm disappear once they exit
	for _, c := range append([]*DContainer(nil), d.Containers...) {
		if st, _, _ := w.containerState(c); c.AutoRm && st == "exited" {
			d.removeContainer(c)
		}
	}
	sub, rest := args[0], args[1:]
	if cmd == "podman" && sub == "machine" {
		return outcome{out: "NAME                     VM TYPE     CREATED      LAST UP            CPUS        MEMORY      DISK SIZE\npodman-machine-default*  applehv     2 days ago   Currently running  4           4GiB        100GiB\n"}, nil
	}
	switch sub {
	case "version":
		return s.dockerVersion(w, rest)
	case "info":
		return s.dockerInfo(w)
	case "build":
		return s.dockerBuild(w, rest, nil)
	case "buildx":
		return s.dockerBuildx(w, rest)
	case "builder":
		if len(rest) > 0 && rest[0] == "prune" {
			n := d.Cache
			d.Cache = 0
			return outcome{out: fmt.Sprintf("Total:\t%s\n", dockerSize(float64(n)*0.8))}, nil
		}
		return failure("docker builder: prune")
	case "images":
		return s.dockerImages(w, rest)
	case "image":
		if len(rest) == 0 {
			return failure("Usage:  docker image COMMAND\n\nCommands: build history inspect ls prune pull push rm tag")
		}
		switch rest[0] {
		case "ls", "list":
			return s.dockerImages(w, rest[1:])
		case "inspect":
			return s.dockerInspect(w, rest[1:], "image")
		case "rm":
			return s.dockerRmi(w, rest[1:])
		case "tag":
			return s.dockerTag(w, rest[1:])
		case "prune":
			return s.dockerImagePrune(w, rest[1:], in)
		case "history":
			return s.dockerHistory(w, rest[1:])
		case "pull", "push", "build":
			return s.dockerCmd(cmd, rest, in)
		}
		return failure("docker: 'image " + rest[0] + "' is not a docker command.\nSee 'docker image --help'")
	case "history":
		return s.dockerHistory(w, rest)
	case "tag":
		return s.dockerTag(w, rest)
	case "rmi":
		return s.dockerRmi(w, rest)
	case "pull":
		return s.dockerPull(w, rest)
	case "push":
		_, pos := dockerFlags(rest, nil)
		if len(pos) == 0 {
			return failure("\"docker push\" requires exactly 1 argument.\nUsage:  docker push [OPTIONS] NAME[:TAG]")
		}
		return s.dockerPush(w, normalizeRef(pos[0]))
	case "login":
		return s.dockerLogin(w, rest, in)
	case "logout":
		server := "https://index.docker.io/v1/"
		if len(rest) > 0 {
			server = rest[0]
		}
		if !contains(d.Logins, server) {
			return outcome{out: "Not logged in to " + server + "\n"}, nil
		}
		d.Logins = dockerRemove(d.Logins, server)
		return outcome{out: "Removing login credentials for " + server + "\n"}, nil
	case "search":
		return failure("Error response from daemon: Get \"https://index.docker.io/v1/search\": dial tcp: lookup index.docker.io: no such host\n(lab: there is no internet; docker pull works for the images the lab mirrors)")
	case "run":
		return s.dockerRun(w, rest, "", "", in)
	case "create":
		return s.dockerCreate(w, rest)
	case "ps":
		return s.dockerPs(w, rest)
	case "container":
		if len(rest) == 0 {
			return failure("Usage:  docker container COMMAND\n\nCommands: cp create exec inspect kill logs ls pause port prune rename restart rm run start stats stop top unpause wait")
		}
		switch rest[0] {
		case "ls", "list", "ps":
			return s.dockerPs(w, rest[1:])
		case "prune":
			return s.dockerContainerPrune(w, rest[1:], in)
		case "inspect":
			return s.dockerInspect(w, rest[1:], "container")
		}
		return s.dockerCmd(cmd, rest, in)
	case "logs":
		return s.dockerLogs(w, rest)
	case "exec":
		return s.dockerExec(w, rest, in)
	case "stop", "kill", "restart", "start", "pause", "unpause":
		return s.dockerLifecycle(w, sub, rest)
	case "wait":
		var b strings.Builder
		for _, name := range rest {
			c := d.container(name)
			if c == nil {
				return outcome{out: b.String(), err: "Error response from daemon: No such container: " + name + "\n", status: 1}, nil
			}
			status, code, _ := w.containerState(c)
			if status == "running" {
				b2 := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
				switch {
				case c.Stopped > w.Clock:
					w.advance(c.Stopped - w.Clock)
				case b2.Completes:
					w.advance(c.Started + b2.Duration - w.Clock)
				case b2.Crash:
					w.advance(c.Started + b2.CrashAfter - w.Clock)
				default:
					return outcome{out: b.String(), err: "(lab: " + c.Name + " keeps running; docker wait would block until it stops — docker stop it first)\n", status: 1}, nil
				}
				_, code, _ = w.containerState(c)
			}
			fmt.Fprintf(&b, "%d\n", code)
		}
		return outcome{out: b.String()}, nil
	case "rm":
		return s.dockerRm(w, rest)
	case "rename":
		if len(rest) != 2 {
			return failure("\"docker rename\" requires exactly 2 arguments.\nUsage:  docker rename CONTAINER NEW_NAME")
		}
		c := d.container(rest[0])
		if c == nil {
			return failure("Error response from daemon: No such container: " + rest[0])
		}
		if d.container(rest[1]) != nil {
			return failure("Error response from daemon: Conflict. The container name \"/" + rest[1] + "\" is already in use by container \"" + d.container(rest[1]).ID + "\". You have to remove (or rename) that container to be able to reuse that name.")
		}
		c.Name = rest[1]
		return outcome{}, nil
	case "inspect":
		return s.dockerInspect(w, rest, "")
	case "port":
		if len(rest) == 0 {
			return failure("\"docker port\" requires at least 1 argument.\nUsage:  docker port CONTAINER [PRIVATE_PORT[/PROTO]]")
		}
		c := d.container(rest[0])
		if c == nil {
			return failure("Error response from daemon: No such container: " + rest[0])
		}
		var b strings.Builder
		for _, p := range c.Ports {
			if len(rest) > 1 && strings.TrimSuffix(rest[1], "/tcp") != strconv.Itoa(p.Container) {
				continue
			}
			prefix := fmt.Sprintf("%d/tcp -> ", p.Container)
			if len(rest) > 1 {
				prefix = ""
			}
			fmt.Fprintf(&b, "%s%s:%d\n", prefix, firstNonEmpty(p.HostIP, "0.0.0.0"), p.Host)
			if p.HostIP == "" {
				fmt.Fprintf(&b, "%s[::]:%d\n", prefix, p.Host)
			}
		}
		return outcome{out: b.String()}, nil
	case "top":
		return s.dockerTop(w, rest)
	case "stats":
		return s.dockerStats(w, rest)
	case "cp":
		return s.dockerCp(w, rest)
	case "volume":
		return s.dockerVolume(w, rest, in)
	case "network":
		return s.dockerNetwork(w, rest, in)
	case "compose":
		return s.dockerCompose(w, rest)
	case "system":
		if len(rest) > 0 && rest[0] == "df" {
			return s.dockerSystemDf(w)
		}
		if len(rest) > 0 && rest[0] == "prune" {
			return s.dockerSystemPrune(w, rest[1:], in)
		}
		if len(rest) > 0 && rest[0] == "info" {
			return s.dockerInfo(w)
		}
		return failure("Usage:  docker system COMMAND\n\nCommands: df info prune")
	case "save", "load", "export", "import", "commit", "diff", "events", "update", "attach", "swarm", "service", "stack", "secret", "config", "node", "plugin", "trust", "manifest", "scout", "init", "context":
		return failure("docker " + sub + ": not simulated in the lab engine (build, run, ps, logs, exec, inspect, images, network, volume, compose, push and pull are)")
	}
	return failure("docker: unknown command: docker " + sub + "\n\nRun 'docker --help' for more information")
}

const dockerHelp = `docker against the lab's simulated container engine (nothing executes).

  build [-t NAME[:TAG]] [-f Dockerfile] [--build-arg K=V] [--target STAGE] DIR
  images [--format '{{.Repository}}:{{.Tag}}'] · image ls|inspect|history|rm|prune · tag · rmi
  pull · push (to the lab registry) · login/logout (simulated) · history IMAGE
  run [-d] [--name N] [-p HOST:CONTAINER] [-e K=V] [--env-file F] [--rm] [-it] [-v VOL:/path]
      [--network NET] [--restart always] [--health-cmd CMD] [-w DIR] [-u USER] IMAGE [CMD]
  ps [-a] [-q] [--filter name=N] [--format 'table {{.Names}}\t{{.Status}}'] · create · start
  logs [-f] [--tail N] [-t] · exec [-it] [-e K=V] NAME CMD (sh -c '...' runs a script inside)
  inspect [-f '{{...}}'] · stop · restart · kill · pause · unpause · wait · rm [-f] · rename
  port · top · stats --no-stream · cp FILE NAME:/path · container ls|prune
  network ls|create|inspect|connect|disconnect|rm|prune · volume ls|create|inspect|rm|prune
  system df|prune · compose [-p NAME] [-f FILE] up [-d] [--build] | ps | logs [--tail N] |
      exec SVC CMD | restart | stop | start | down [-v] | config | build | pull | ls
  buildx ls | build --platform linux/amd64,linux/arm64 -t NAME [--push] DIR | imagetools inspect NAME

curl http://localhost:HOSTPORT reaches a published port; containers on the same
user network reach each other by name (docker exec web curl -s http://api:8080).
Images pushed to any registry host land in the lab registry, which the simulated
cluster pulls from; kind load docker-image copies a local image onto its nodes.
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

// fullRef is how the engine names an image in pull output:
// docker.io/library/nginx:1.27.
func fullRef(ref string) string {
	ref = normalizeRef(ref)
	first := strings.Split(ref, "/")[0]
	if strings.ContainsAny(first, ".:") && strings.Contains(ref, "/") || first == "localhost" {
		return ref
	}
	if !strings.Contains(ref, "/") {
		return "docker.io/library/" + ref
	}
	return "docker.io/" + ref
}

// pullText is what a pull prints: one line per layer, the digest and status.
func pullText(ref string) string {
	ref = normalizeRef(ref)
	tag := ref[strings.LastIndex(ref, ":")+1:]
	repo := strings.TrimPrefix(strings.TrimSuffix(fullRef(ref), ":"+tag), "docker.io/")
	var b strings.Builder
	fmt.Fprintf(&b, "%s: Pulling from %s\n", tag, repo)
	layers := 1 + int(hashOf("layers", ref)[0])%3
	for i := 0; i < layers; i++ {
		fmt.Fprintf(&b, "%s: Pull complete\n", shortID(hashOf("layer", ref, strconv.Itoa(i))))
	}
	fmt.Fprintf(&b, "Digest: sha256:%s\nStatus: Downloaded newer image for %s\n", hashOf("digest", ref), ref)
	return b.String()
}

func (s *Shell) dockerPull(w *World, args []string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"platform"})
	if len(pos) == 0 {
		return failure("\"docker pull\" requires exactly 1 argument.\nUsage:  docker pull [OPTIONS] NAME[:TAG|@DIGEST]")
	}
	ref := normalizeRef(pos[0])
	quiet := flags["q"] == "true" || flags["quiet"] == "true"
	if w.docker().image(ref) != nil {
		if quiet {
			return outcome{out: fullRef(ref) + "\n"}, nil
		}
		tag := ref[strings.LastIndex(ref, ":")+1:]
		return outcome{out: fmt.Sprintf("%s: Pulling from %s\nDigest: sha256:%s\nStatus: Image is up to date for %s\n%s\n", tag, strings.TrimPrefix(strings.TrimSuffix(fullRef(ref), ":"+tag), "docker.io/"), hashOf("digest", ref), ref, fullRef(ref))}, nil
	}
	if !s.pullable(w, ref) {
		return outcome{err: "Error response from daemon: " + lookupImage(ref, nil, nil, 0).PullError + "\n", status: 1}, nil
	}
	s.pullImage(w, ref)
	if quiet {
		return outcome{out: fullRef(ref) + "\n"}, nil
	}
	return outcome{out: pullText(ref) + fullRef(ref) + "\n"}, nil
}

// pullable: the catalog (the lab's registry mirror) or something pushed.
func (s *Shell) pullable(w *World, ref string) bool {
	if lookupImage(ref, nil, map[string]string{"POSTGRES_PASSWORD": "x", "MYSQL_ROOT_PASSWORD": "x", "DATABASE_URL": "x"}, 0).Exists {
		return true
	}
	return contains(w.docker().Registry, normalizeRef(ref))
}

// dockerImageSizes are the sizes people see for common images (arm64).
var dockerImageSizes = map[string]float64{
	"library/alpine": 8.83, "library/busybox": 4.27, "library/hello-world": 0.0101, "library/nginx": 197, "library/redis": 117,
	"library/postgres": 438, "library/python": 154, "library/node": 160, "library/golang": 852, "library/ubuntu": 101,
	"library/debian": 117, "library/mysql": 797, "library/httpd": 148, "curlimages/curl": 24.5, "library/perl": 889,
	"library/mongo": 836, "library/mariadb": 407, "library/memcached": 87.8, "library/rabbitmq": 251, "library/registry": 25.4,
}

func (s *Shell) pullImage(w *World, ref string) *DImage {
	d := w.docker()
	if img := d.image(ref); img != nil {
		return img
	}
	key := imageKey(parseImage(ref))
	size, ok := dockerImageSizes[key]
	if !ok {
		size = 48 + float64(len(ref)%40)
	}
	if strings.Contains(ref, "alpine") && key != "library/alpine" {
		size = math.Round(size*0.4*10) / 10
	} else if strings.Contains(ref, "slim") {
		size = math.Round(size*0.75*10) / 10
	}
	img := &DImage{Refs: []string{normalizeRef(ref)}, ID: "sha256:" + hashOf("image", ref), Created: w.Clock - 86400*9, SizeMB: size, Base: ref}
	d.Images = append(d.Images, img)
	return img
}

func (s *Shell) dockerLogin(w *World, args []string, in *stream) (outcome, error) {
	d := w.docker()
	flags, pos := dockerFlags(args, []string{"u", "username", "p", "password"})
	server := "https://index.docker.io/v1/"
	if len(pos) > 0 {
		server = pos[0]
	}
	user := firstNonEmpty(flags["u"], flags["username"])
	password := firstNonEmpty(flags["p"], flags["password"])
	var warn string
	if flags["password-stdin"] == "true" {
		password = strings.TrimSpace(in.rest())
		if password == "" {
			return failure("Error: Password Required")
		}
	} else if password != "" {
		warn = "WARNING! Using --password via the CLI is insecure. Use --password-stdin.\n"
	}
	if user == "" || password == "" {
		return failure("Error: Cannot perform an interactive login from a non TTY device\n(lab: give the user and password: docker login " + strings.TrimPrefix(server, "https://index.docker.io/v1/") + " -u USER --password-stdin)")
	}
	if !contains(d.Logins, server) {
		d.Logins = append(d.Logins, server)
	}
	return outcome{out: warn + "Login Succeeded\n"}, nil
}

func (s *Shell) dockerVersion(w *World, args []string) (outcome, error) {
	flags, _ := dockerFlags(args, []string{"f", "format"})
	if format := firstNonEmpty(flags["f"], flags["format"]); format != "" {
		doc := map[string]any{"Client": map[string]any{"Version": "28.1.1", "ApiVersion": "1.49", "GoVersion": "go1.27.3", "Os": "linux", "Arch": "arm64"},
			"Server": map[string]any{"Version": "28.1.1", "ApiVersion": "1.49", "GoVersion": "go1.27.3", "Os": "linux", "Arch": "arm64"}}
		out, err := dockerTemplate(format, doc)
		if err != nil {
			return failure(err.Error())
		}
		return outcome{out: out + "\n"}, nil
	}
	return outcome{out: "Client:\n Version:           28.1.1\n API version:       1.49\n Go version:        go1.27.3\n Git commit:        4eba377\n Built:             Fri Apr 18 09:49:48 2025\n OS/Arch:           linux/arm64\n Context:           default\n\nServer: GopherForge lab engine (simulated)\n Engine:\n  Version:          28.1.1\n  API version:      1.49 (minimum version 1.24)\n  Go version:       go1.27.3\n  OS/Arch:          linux/arm64\n containerd:\n  Version:          1.7.27\n"}, nil
}

func (s *Shell) dockerInfo(w *World) (outcome, error) {
	d := w.docker()
	running, paused, stopped := 0, 0, 0
	for _, c := range d.Containers {
		switch st, _, _ := w.containerState(c); st {
		case "running", "restarting":
			running++
		case "paused":
			paused++
		default:
			stopped++
		}
	}
	return outcome{out: fmt.Sprintf("Client:\n Version:    28.1.1\n Context:    default\n Debug Mode: false\n\nServer:\n Containers: %d\n  Running: %d\n  Paused: %d\n  Stopped: %d\n Images: %d\n Server Version: 28.1.1 (lab simulation)\n Storage Driver: overlayfs\n Logging Driver: json-file\n Cgroup Driver: systemd\n Cgroup Version: 2\n Kernel Version: 6.10.14-linuxkit\n Operating System: GopherForge lab engine\n OSType: linux\n Architecture: aarch64\n CPUs: 4\n Total Memory: 7.65GiB\n Docker Root Dir: /var/lib/docker\n", len(d.Containers), running, paused, stopped, len(d.Images))}, nil
}

// ---- build

type dockerStage struct {
	name, base string
	img        *DImage
	files      map[string]bool
	vars       map[string]string // ARG and ENV values visible in the stage
}

// dockerExpand substitutes Dockerfile variables: $NAME, ${NAME},
// ${NAME:-default}, ${NAME-default} and ${NAME:+alternative}. \$ stays a
// literal dollar sign.
func dockerExpand(text string, vars map[string]string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '\\' && i+1 < len(text) && text[i+1] == '$' {
			b.WriteByte('$')
			i++
			continue
		}
		if ch != '$' || i+1 >= len(text) {
			b.WriteByte(ch)
			continue
		}
		if text[i+1] == '{' {
			end := strings.IndexByte(text[i:], '}')
			if end < 0 {
				b.WriteString(text[i:])
				break
			}
			expr := text[i+2 : i+end]
			i += end
			name, op, word := expr, "", ""
			for _, sep := range []string{":-", ":+", "-", "+"} {
				if k := strings.Index(expr, sep); k > 0 {
					name, op, word = expr[:k], sep, expr[k+len(sep):]
					break
				}
			}
			v, set := vars[name]
			switch op {
			case ":-":
				if v == "" {
					v = dockerExpand(word, vars)
				}
			case "-":
				if !set {
					v = dockerExpand(word, vars)
				}
			case ":+", "+":
				if set && (op == "+" || v != "") {
					v = dockerExpand(word, vars)
				} else {
					v = ""
				}
			}
			b.WriteString(v)
			continue
		}
		j := i + 1
		for j < len(text) && (text[j] == '_' || text[j] >= 'a' && text[j] <= 'z' || text[j] >= 'A' && text[j] <= 'Z' || j > i+1 && text[j] >= '0' && text[j] <= '9') {
			j++
		}
		if j == i+1 {
			b.WriteByte(ch)
			continue
		}
		b.WriteString(vars[text[i+1:j]])
		i = j - 1
	}
	return b.String()
}

// dockerBuildArgs collects every --build-arg, keeping commas inside values.
func dockerBuildArgs(args []string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		v := ""
		switch {
		case args[i] == "--build-arg" && i+1 < len(args):
			v = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--build-arg="):
			v = strings.TrimPrefix(args[i], "--build-arg=")
		default:
			continue
		}
		if k, val, ok := strings.Cut(v, "="); ok {
			out[k] = val
		} else {
			out[v] = ""
		}
	}
	return out
}

// dockerHealthFrom parses a HEALTHCHECK instruction's options and command.
func dockerHealthFrom(rest string) (*DHealth, error) {
	h := &DHealth{}
	fields := strings.Fields(rest)
	for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
		k, v, _ := strings.Cut(strings.TrimPrefix(fields[0], "--"), "=")
		secs, _ := parseDuration(v)
		switch k {
		case "interval":
			h.Interval = secs
		case "timeout":
			h.Timeout = secs
		case "start-period":
			h.Start = secs
		case "retries":
			h.Retries, _ = strconv.Atoi(v)
		case "start-interval":
		default:
			return nil, fmt.Errorf("unknown flag: %s", k)
		}
		rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), fields[0]))
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("HEALTHCHECK requires CMD or NONE")
	}
	switch strings.ToUpper(fields[0]) {
	case "NONE":
		h.Test = []string{"NONE"}
	case "CMD":
		command := strings.TrimSpace(rest[len(fields[0]):])
		var list []string
		if err := json.Unmarshal([]byte(command), &list); err == nil {
			h.Test = append([]string{"CMD"}, list...)
		} else {
			h.Test = []string{"CMD-SHELL", command}
		}
	default:
		return nil, fmt.Errorf("Unknown type %q in HEALTHCHECK (try CMD)", fields[0])
	}
	return h, nil
}

func (s *Shell) dockerBuild(w *World, args []string, platforms []string) (outcome, error) {
	d := w.docker()
	flags, pos := dockerFlags(args, []string{"t", "tag", "f", "file", "build-arg", "platform", "target", "label", "progress", "network", "secret", "ssh", "cache-from", "cache-to", "o", "output", "iidfile", "add-host", "shm-size"})
	if len(pos) == 0 {
		return failure("ERROR: \"docker buildx build\" requires exactly 1 argument.\nSee 'docker buildx build --help'.\n\nUsage:  docker buildx build [OPTIONS] PATH | URL | -")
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
	buildArgs := dockerBuildArgs(args)
	target := flags["target"]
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
	if ignore, ok := s.state.Files[ctxDir+"/.dockerignore"]; ok {
		for _, pat := range strings.Split(ignore, "\n") {
			pat = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(pat), "./"), "/")
			if pat == "" || strings.HasPrefix(pat, "#") || strings.HasPrefix(pat, "!") {
				continue
			}
			for f := range ctxFiles {
				if f == pat || strings.HasPrefix(f, pat+"/") || globMatch(pat, f) || globMatch(pat, path.Base(f)) {
					delete(ctxFiles, f)
				}
			}
		}
	}
	// ARGs before the first FROM are global: only FROM lines see them,
	// unless a stage declares the ARG again.
	global := map[string]string{}
	declared := map[string]bool{}
	targetDone := false
	for n, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") || targetDone {
			continue
		}
		instr, raw, _ := strings.Cut(line, " ")
		instr = strings.ToUpper(instr)
		raw = strings.TrimSpace(raw)
		if cur == nil && instr != "FROM" && instr != "ARG" {
			return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: no build stage in current context", n+1))
		}
		vars := global
		if cur != nil {
			vars = cur.vars
		}
		rest := raw
		if instr != "RUN" && instr != "CMD" && instr != "ENTRYPOINT" && instr != "HEALTHCHECK" {
			rest = dockerExpand(raw, vars)
		}
		switch instr {
		case "ARG":
			for _, decl := range strings.Fields(raw) {
				name, def, hasDef := strings.Cut(decl, "=")
				def = strings.Trim(dockerExpand(def, vars), `"`)
				value, given := buildArgs[name]
				switch {
				case given:
				case cur != nil && !hasDef && declared[name]:
					value = global[name]
				default:
					value = def
				}
				if cur == nil {
					global[name] = value
					declared[name] = true
				} else {
					cur.vars[name] = value
					cur.img.History = append(cur.img.History, "ARG "+decl)
				}
			}
		case "FROM":
			fields := strings.Fields(rest)
			for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
				fields = fields[1:]
			}
			if len(fields) == 0 || len(fields) == 2 || len(fields) > 3 {
				return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: FROM requires either one or three arguments", n+1))
			}
			base := fields[0]
			if strings.HasSuffix(base, ":") || strings.Contains(base, ":-") || strings.HasPrefix(base, ":") || strings.Contains(base, "/:") {
				return failure(fmt.Sprintf("ERROR: failed to solve: failed to parse stage name %q: invalid reference format\n(lab: a variable in FROM was empty — declare it with ARG before the first FROM or pass --build-arg)", base))
			}
			name := "stage-" + strconv.Itoa(len(stages))
			if len(fields) == 3 && strings.EqualFold(fields[1], "AS") {
				name = strings.ToLower(fields[2])
			}
			if cur != nil && target != "" && cur.name == target {
				targetDone = true
				continue
			}
			cur = &dockerStage{name: name, base: base, img: &DImage{Base: base, Env: map[string]string{}}, files: map[string]bool{}, vars: map[string]string{}}
			for _, st := range stages {
				if st.name == strings.ToLower(base) {
					inherited := *st.img
					inherited.Env = copyMap(st.img.Env)
					inherited.History = append([]string(nil), st.img.History...)
					cur.img = &inherited
					for f := range st.files {
						cur.files[f] = true
					}
					for k, v := range st.vars {
						cur.vars[k] = v
					}
				}
			}
			if base != "scratch" && !s.isStage(stages, base) && !s.pullable(w, base) && d.image(base) == nil {
				return failure(fmt.Sprintf("ERROR: failed to solve: %s: failed to resolve source metadata for %s: not found", base, fullRef(base)))
			}
			for k, v := range cur.img.Env {
				cur.vars[k] = v
			}
			stages = append(stages, cur)
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] FROM %s", cur.name, base))
		case "WORKDIR":
			if !strings.HasPrefix(rest, "/") && cur.img.Workdir != "" {
				rest = path.Join(cur.img.Workdir, rest)
			}
			cur.img.Workdir = rest
			cur.img.History = append(cur.img.History, "WORKDIR "+rest)
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] WORKDIR %s", cur.name, rest))
		case "COPY", "ADD":
			fields := strings.Fields(rest)
			from := ""
			for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
				if strings.HasPrefix(fields[0], "--from=") {
					from = strings.ToLower(strings.TrimPrefix(fields[0], "--from="))
				}
				fields = fields[1:]
			}
			if strings.HasPrefix(strings.Join(fields, " "), "[") {
				var list []string
				_ = json.Unmarshal([]byte(strings.Join(fields, " ")), &list)
				fields = list
			}
			if len(fields) < 2 {
				return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: %s requires at least two arguments, but only one was provided. Destination could not be determined", n+1, instr))
			}
			srcs, dst := fields[:len(fields)-1], fields[len(fields)-1]
			if from == "" {
				for _, src := range srcs {
					if src == "." || src == "./" || strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
						continue
					}
					clean := strings.TrimPrefix(path.Clean(src), "./")
					found := ctxFiles[clean]
					for f := range ctxFiles {
						if strings.HasPrefix(f, clean+"/") || globMatch(clean, f) {
							found = true
						}
					}
					if !found {
						return failure(fmt.Sprintf("ERROR: failed to solve: failed to compute cache key: failed to calculate checksum of ref: \"/%s\": not found", clean))
					}
				}
			} else if !s.isStage(stages, from) {
				if !s.pullable(w, from) && d.image(from) == nil {
					return failure("ERROR: failed to solve: " + from + ": failed to resolve source metadata for " + fullRef(from) + ": not found")
				}
			}
			cur.files[dst] = true
			cur.img.History = append(cur.img.History, instr+" "+strings.Join(fields, " ")+" # buildkit")
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] %s %s", cur.name, instr, rest))
		case "RUN":
			expanded := dockerExpand(raw, cur.vars)
			if strings.Contains(expanded, "go build") {
				out := "app"
				if i := strings.Index(expanded, "-o "); i >= 0 {
					out = path.Base(strings.Fields(expanded[i+3:])[0])
				}
				if !ctxFiles["go.mod"] && !anyGo(ctxFiles) {
					return failure(fmt.Sprintf("ERROR: failed to solve: process \"/bin/sh -c %s\" did not complete successfully: exit code: 1\n------\n > [%s] RUN %s:\ngo: go.mod file not found in current directory or any parent directory; see 'go help modules'", raw, cur.name, raw))
				}
				cur.img.App = out
				cur.files["/out/"+out] = true
			}
			if m := strings.Fields(expanded); len(m) >= 2 && (m[0] == "exit" || m[0] == "false") {
				return failure(fmt.Sprintf("ERROR: failed to solve: process \"/bin/sh -c %s\" did not complete successfully: exit code: 1", raw))
			}
			if cur.base == "scratch" || strings.Contains(cur.img.Base, "distroless") {
				return failure(fmt.Sprintf("ERROR: failed to solve: process \"/bin/sh -c %s\" did not complete successfully: exit code: 1\n------\n > [%s] RUN %s:\nrunc run failed: unable to start container process: exec: \"/bin/sh\": stat /bin/sh: no such file or directory\n(lab: a FROM scratch or distroless stage has no shell; RUN belongs in the build stage)", raw, cur.name, raw))
			}
			cur.img.History = append(cur.img.History, "RUN /bin/sh -c "+raw+" # buildkit")
			steps = append(steps, fmt.Sprintf("[%s %%d/%%d] RUN %s", cur.name, truncate(raw, 70)))
		case "ENV":
			for k, v := range dockerKeyValues(rest) {
				cur.img.Env[k] = v
				cur.vars[k] = v
			}
			cur.img.History = append(cur.img.History, "ENV "+rest)
		case "EXPOSE":
			for _, p := range strings.Fields(rest) {
				if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(p, "/tcp"), "/udp")); err == nil && !contains(intsToStrings(cur.img.Ports), strconv.Itoa(n)) {
					cur.img.Ports = append(cur.img.Ports, n)
				}
			}
			var exposed []string
			for _, p := range strings.Fields(rest) {
				if !strings.Contains(p, "/") {
					p += "/tcp"
				}
				exposed = append(exposed, p+":{}")
			}
			cur.img.History = append(cur.img.History, "EXPOSE map["+strings.Join(exposed, " ")+"]")
		case "USER":
			cur.img.User = rest
			cur.img.History = append(cur.img.History, "USER "+rest)
		case "ENTRYPOINT", "CMD":
			var list []string
			if err := json.Unmarshal([]byte(raw), &list); err != nil {
				list = []string{"/bin/sh", "-c", raw}
			}
			if instr == "ENTRYPOINT" {
				cur.img.Entrypoint = list
				cur.img.Cmd = nil
			} else {
				cur.img.Cmd = list
			}
			js, _ := json.Marshal(list)
			cur.img.History = append(cur.img.History, instr+" "+string(js))
		case "HEALTHCHECK":
			h, err := dockerHealthFrom(raw)
			if err != nil {
				return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: %v", n+1, err))
			}
			cur.img.Health = h
			cur.img.History = append(cur.img.History, "HEALTHCHECK &{"+strings.Join(h.Test, " ")+"}")
		case "LABEL":
			if cur.img.Labels == nil {
				cur.img.Labels = map[string]string{}
			}
			for k, v := range dockerKeyValues(rest) {
				cur.img.Labels[k] = v
			}
			cur.img.History = append(cur.img.History, "LABEL "+rest)
		case "STOPSIGNAL", "VOLUME", "SHELL", "ONBUILD", "MAINTAINER":
			cur.img.History = append(cur.img.History, instr+" "+rest)
		default:
			return failure(fmt.Sprintf("ERROR: failed to solve: dockerfile parse error on line %d: unknown instruction: %s", n+1, instr))
		}
	}
	if cur == nil {
		return failure("ERROR: failed to solve: the Dockerfile has no FROM")
	}
	if target != "" && !s.isStage(stages, target) {
		return failure("ERROR: failed to solve: target stage \"" + target + "\" could not be found")
	}
	final := cur.img
	// a scratch or distroless image gets its app from an earlier stage
	if final.App == "" {
		for _, st := range stages {
			if st.img.App != "" && st != cur {
				for f := range cur.files {
					if strings.Contains(f, st.img.App) || strings.HasPrefix(f, "/") {
						final.App = st.img.App
					}
				}
			}
		}
	}
	if final.Base == "scratch" && final.App == "" {
		return failure("ERROR: the image has nothing to run: FROM scratch needs a binary COPY --from an earlier stage")
	}
	if len(platforms) == 0 {
		platforms = []string{"linux/arm64"}
	}
	if len(final.History) > 30 {
		final.History = final.History[len(final.History)-30:]
	}
	final.Platforms = platforms
	final.Created = w.Clock
	final.ID = "sha256:" + hashOf("build", text, strings.Join(sortedKeys(ctxFiles), ","), strings.Join(flagPairs(buildArgs), ","), target)
	final.SizeMB = map[bool]float64{true: 9.8, false: 62}[final.Base == "scratch" || strings.Contains(final.Base, "distroless")]
	if final.App == "" {
		if size, ok := dockerImageSizes[imageKey(parseImage(final.Base))]; ok {
			final.SizeMB = size + 0.2*float64(len(steps))
		}
	}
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
	// a rebuilt tag moves to the new image; the old one becomes dangling
	for _, img := range d.Images {
		if img.ID == final.ID {
			continue
		}
		var kept []string
		for _, r := range img.Refs {
			if !contains(refs, r) || r == "<none>:<none>" {
				kept = append(kept, r)
			}
		}
		if len(kept) == 0 && len(img.Refs) > 0 && img.App != "" {
			kept = []string{"<none>:<none>"}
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
	d.Cache = min(d.Cache+len(steps), 200)
	var b strings.Builder
	total := len(steps) + 2
	fmt.Fprintf(&b, "[+] Building %.1fs (%d/%d) FINISHED\n => [internal] load build definition from %s\n => [internal] load metadata for %s\n => [internal] load .dockerignore\n", 4.2+float64(len(steps))*1.3, total, total, path.Base(dockerfile), fullRef(stages[0].base))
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
		if r != "<none>:<none>" {
			fmt.Fprintf(&b, " => => naming to %s\n", fullRef(r))
		}
	}
	w.advance(4)
	return outcome{out: b.String()}, nil
}

// dockerKeyValues reads ENV and LABEL arguments: KEY=VALUE pairs (quotes
// allowed) or the legacy "KEY VALUE" form.
func dockerKeyValues(rest string) map[string]string {
	out := map[string]string{}
	if !strings.Contains(strings.Fields(rest + " x")[0], "=") {
		if k, v, ok := strings.Cut(rest, " "); ok {
			out[k] = strings.TrimSpace(v)
		}
		return out
	}
	f, err := syntaxFields(rest)
	if err != nil {
		f = strings.Fields(rest)
	}
	for _, kv := range f {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// syntaxFields splits words the way a shell does, honouring quotes.
func syntaxFields(text string) ([]string, error) {
	var out []string
	var cur strings.Builder
	quote := byte(0)
	inWord := false
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			} else if ch == '\\' && quote == '"' && i+1 < len(text) {
				i++
				cur.WriteByte(text[i])
			} else {
				cur.WriteByte(ch)
			}
		case ch == '"' || ch == '\'':
			quote, inWord = ch, true
		case ch == '\\' && i+1 < len(text):
			i++
			cur.WriteByte(text[i])
			inWord = true
		case ch == ' ' || ch == '\t':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(ch)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote")
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, nil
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
		if st.name == strings.ToLower(name) {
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
	return outcome{out: fmt.Sprintf("The push refers to repository [%s]\n%s: Pushed\n%s: digest: sha256:%s size: 1159\n", strings.TrimPrefix(fullRef(repo), ""), shortID(hashOf("layer", img.ID)), ref[strings.LastIndex(ref, ":")+1:], digest)}, nil
}

func (s *Shell) dockerTag(w *World, args []string) (outcome, error) {
	if len(args) != 2 {
		return failure("\"docker tag\" requires exactly 2 arguments.\nUsage:  docker tag SOURCE_IMAGE[:TAG] TARGET_IMAGE[:TAG]")
	}
	img := w.docker().image(args[0])
	if img == nil {
		return failure("Error response from daemon: No such image: " + normalizeRef(args[0]))
	}
	ref := normalizeRef(args[1])
	for _, other := range w.docker().Images {
		if other != img && contains(other.Refs, ref) {
			other.Refs = dockerRemove(other.Refs, ref)
			if len(other.Refs) == 0 {
				other.Refs = []string{"<none>:<none>"}
			}
		}
	}
	img.Refs = dockerRemove(img.Refs, "<none>:<none>")
	if !contains(img.Refs, ref) {
		img.Refs = append(img.Refs, ref)
	}
	return outcome{}, nil
}

func (s *Shell) dockerRmi(w *World, args []string) (outcome, error) {
	d := w.docker()
	flags, pos := dockerFlags(args, nil)
	force := flags["f"] == "true" || flags["force"] == "true"
	if len(pos) == 0 {
		return failure("\"docker rmi\" requires at least 1 argument.\nUsage:  docker rmi [OPTIONS] IMAGE [IMAGE...]")
	}
	var b strings.Builder
	for _, ref := range pos {
		img := d.image(ref)
		if img == nil {
			return outcome{out: b.String(), err: "Error response from daemon: No such image: " + normalizeRef(ref) + "\n", status: 1}, nil
		}
		if !force {
			for _, c := range d.Containers {
				if d.image(c.Image) == img {
					state := "stopped"
					if st, _, _ := w.containerState(c); st == "running" {
						state = "running"
					}
					return outcome{out: b.String(), err: fmt.Sprintf("Error response from daemon: conflict: unable to delete %s (must be forced) - image is being used by %s container %s\n", strings.TrimSuffix(normalizeRef(ref), ":latest"), state, shortID(c.ID)), status: 1}, nil
				}
			}
		}
		byID := strings.HasPrefix(img.ID, "sha256:"+ref) || img.ID == ref
		var kept []string
		for _, r := range img.Refs {
			if byID || r == normalizeRef(ref) {
				if r != "<none>:<none>" {
					fmt.Fprintf(&b, "Untagged: %s\n", r)
				}
				continue
			}
			kept = append(kept, r)
		}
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

func ageWords(seconds float64) string {
	return humanSince(seconds) + " ago"
}

// ---- run, create, start, stop

// dockerRunOptions is a docker run command line, parsed.
type dockerRunOptions struct {
	image    string
	cmd      []string
	values   map[string][]string
	switches map[string]bool
}

var dockerRunValued = []string{"name", "e", "env", "env-file", "p", "publish", "v", "volume", "mount", "network", "net", "network-alias", "restart", "w", "workdir", "u", "user", "entrypoint", "h", "hostname", "l", "label", "m", "memory", "cpus", "health-cmd", "health-interval", "health-timeout", "health-retries", "health-start-period", "platform", "pull", "add-host", "dns", "expose", "link", "log-driver", "log-opt", "ulimit", "cap-add", "cap-drop", "device", "gpus", "shm-size", "stop-signal", "stop-timeout", "tmpfs", "cidfile", "ip", "mac-address", "runtime", "security-opt", "label-file", "cpu-shares", "c", "memory-swap", "pid", "ipc", "uts", "userns", "group-add", "a", "attach"}

// dockerShortValued are the one-letter options that take a value, so a
// cluster such as -dp 8080:80 or -it reads like the real CLI.
const dockerShortValued = "pevwuhlmca"

func dockerParseRun(args []string) dockerRunOptions {
	o := dockerRunOptions{values: map[string][]string{}, switches: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			continue
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			o.image = a
			o.cmd = args[i+1:]
			break
		}
		if strings.HasPrefix(a, "--") {
			name := a[2:]
			if k, v, ok := strings.Cut(name, "="); ok {
				o.values[k] = append(o.values[k], v)
				continue
			}
			if contains(dockerRunValued, name) && i+1 < len(args) {
				o.values[name] = append(o.values[name], args[i+1])
				i++
				continue
			}
			o.switches[name] = true
			continue
		}
		letters := a[1:]
		for j := 0; j < len(letters); j++ {
			l := letters[j]
			if strings.IndexByte(dockerShortValued, l) >= 0 {
				v := letters[j+1:]
				if v == "" && i+1 < len(args) {
					i++
					v = args[i]
				}
				o.values[string(l)] = append(o.values[string(l)], strings.TrimPrefix(v, "="))
				break
			}
			o.switches[string(l)] = true
		}
	}
	return o
}

func (o dockerRunOptions) get(names ...string) []string {
	var out []string
	for _, n := range names {
		out = append(out, o.values[n]...)
	}
	return out
}

func (o dockerRunOptions) on(names ...string) bool {
	for _, n := range names {
		if o.switches[n] {
			return true
		}
	}
	return false
}

func (s *Shell) dockerCreate(w *World, args []string) (outcome, error) {
	o := dockerParseRun(args)
	c, pulled, fail := s.dockerNewContainer(w, o, "", "")
	if c == nil {
		return fail, nil
	}
	c.Ran, c.Started = false, 0
	return outcome{out: pulled + c.ID + "\n"}, nil
}

// dockerNewContainer creates a container from parsed run options, pulling
// its image first. On failure it returns nil and what to print.
func (s *Shell) dockerNewContainer(w *World, o dockerRunOptions, project, service string) (*DContainer, string, outcome) {
	d := w.docker()
	if o.image == "" {
		return nil, "", outcome{err: "docker: 'docker run' requires at least 1 argument\n\nUsage:  docker run [OPTIONS] IMAGE [COMMAND] [ARG...]\n\nSee 'docker run --help' for more information\n", status: 125}
	}
	ref := normalizeRef(o.image)
	var pulled string
	if d.image(ref) == nil {
		if !s.pullable(w, ref) {
			return nil, "", outcome{err: "Unable to find image '" + ref + "' locally\ndocker: Error response from daemon: " + lookupImage(ref, nil, nil, 0).PullError + "\n\nRun 'docker run --help' for more information\n", status: 125}
		}
		s.pullImage(w, ref)
		pulled = "Unable to find image '" + ref + "' locally\n" + pullText(ref)
	}
	name := last(o.get("name"))
	if name == "" {
		name = dockerName(w)
	}
	if strings.ContainsAny(name, " /:") {
		return nil, pulled, outcome{err: "docker: Error response from daemon: Invalid container name (" + name + "), only [a-zA-Z0-9][a-zA-Z0-9_.-] are allowed\n", status: 125}
	}
	if other := d.container(name); other != nil && other.Name == name {
		return nil, pulled, outcome{err: fmt.Sprintf("docker: Error response from daemon: Conflict. The container name \"/%s\" is already in use by container \"%s\". You have to remove (or rename) that container to be able to reuse that name.\n\nRun 'docker run --help' for more information\n", name, other.ID), status: 125}
	}
	network := last(o.get("network", "net"))
	if network != "" && network != "bridge" && network != "host" && network != "none" && !contains(d.Networks, network) {
		return nil, pulled, outcome{err: "docker: Error response from daemon: network " + network + " not found\n\nRun 'docker run --help' for more information\n", status: 125}
	}
	c := &DContainer{ID: hashOf("container", name, strconv.Itoa(d.Serial)), Name: name, Image: ref, Created: w.Clock, Started: w.Clock, Env: map[string]string{}, Cmd: o.cmd, AutoRm: o.on("rm"), Project: project, Service: service, Restart: last(o.get("restart")), Ran: true,
		Workdir: last(o.get("w", "workdir")), User: last(o.get("u", "user")), Hostname: last(o.get("h", "hostname")), Network: network}
	if ep := last(o.get("entrypoint")); ep != "" {
		c.Entrypoint = strings.Fields(ep)
	}
	img := d.image(ref)
	if img != nil {
		for k, v := range img.Env {
			c.Env[k] = v
		}
	}
	for _, f := range o.get("env-file") {
		p, err := s.resolve(f)
		data, ok := s.state.Files[p]
		if err != nil || !ok {
			return nil, pulled, outcome{err: "docker: open " + f + ": no such file or directory\n\nRun 'docker run --help' for more information\n", status: 125}
		}
		for k, v := range dockerEnvFile(data) {
			c.Env[k] = v
		}
	}
	for _, e := range o.get("e", "env") {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			// -e NAME passes the variable from the calling shell
			var set bool
			if v, set = s.state.Vars[k]; !set {
				continue
			}
		}
		c.Env[k] = v
	}
	for _, l := range o.get("l", "label") {
		if c.Labels == nil {
			c.Labels = map[string]string{}
		}
		k, v, _ := strings.Cut(l, "=")
		c.Labels[k] = v
	}
	d.Serial++
	ports := o.get("p", "publish")
	if o.on("P", "publish-all") && img != nil {
		for _, p := range img.Ports {
			ports = append(ports, strconv.Itoa(p))
		}
	}
	for _, p := range ports {
		parts := strings.Split(strings.TrimSuffix(strings.TrimSuffix(p, "/tcp"), "/udp"), ":")
		var dp DPort
		switch len(parts) {
		case 1:
			dp.Container = asInt(parts[0], 0)
			dp.Host = 32768 + d.Serial
		case 2:
			dp.Host, dp.Container = asInt(parts[0], 0), asInt(parts[1], 0)
		default:
			dp.HostIP, dp.Host, dp.Container = parts[0], asInt(parts[1], 0), asInt(parts[2], 0)
			if parts[1] == "" {
				dp.Host = 32768 + d.Serial
			}
		}
		if dp.Container == 0 {
			return nil, pulled, outcome{err: "docker: invalid containerPort: " + p + "\n\nRun 'docker run --help' for more information\n", status: 125}
		}
		for _, other := range d.Containers {
			if st, _, _ := w.containerState(other); st == "running" {
				for _, op := range other.Ports {
					if op.Host == dp.Host {
						return nil, pulled, outcome{err: fmt.Sprintf("docker: Error response from daemon: failed to set up container networking: driver failed programming external connectivity on endpoint %s (%s): Bind for 0.0.0.0:%d failed: port is already allocated\n\nRun 'docker run --help' for more information\n", name, shortID(hashOf("endpoint", name)), dp.Host), status: 125}
					}
				}
			}
		}
		c.Ports = append(c.Ports, dp)
	}
	mounts := o.get("v", "volume")
	for _, m := range o.get("mount") {
		spec := map[string]string{}
		for _, kv := range strings.Split(m, ",") {
			k, v, _ := strings.Cut(kv, "=")
			spec[k] = v
		}
		src := firstNonEmpty(spec["source"], spec["src"])
		dst := firstNonEmpty(spec["target"], spec["destination"], spec["dst"])
		if spec["type"] == "bind" && !strings.HasPrefix(src, "/") {
			src = "./" + strings.TrimPrefix(src, "./")
		}
		ro := ""
		if _, ok := spec["readonly"]; ok {
			ro = ":ro"
		}
		mounts = append(mounts, src+":"+dst+ro)
	}
	for _, v := range mounts {
		src, dst, ok := strings.Cut(v, ":")
		if !ok {
			// an anonymous volume
			src, dst = hashOf("anon", name, v), v
			v = src + ":" + dst
		}
		if strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~") {
			p, err := s.resolve(strings.Replace(src, "~", "/lab", 1))
			if err != nil {
				return nil, pulled, outcome{err: "docker: Error response from daemon: invalid mount config for type \"bind\": bind source path does not exist: " + src + "\n(lab: bind mounts come from /lab)\n", status: 125}
			}
			if _, isFile := s.state.Files[p]; !isFile && !s.state.Dirs[p] {
				if err := s.mkdirAll(p); err != nil {
					return nil, pulled, outcome{err: "docker: Error response from daemon: invalid mount config for type \"bind\": bind source path does not exist: " + p + "\n", status: 125}
				}
			}
			v = p + ":" + dst
		} else {
			if !contains(d.Volumes, src) {
				d.Volumes = append(d.Volumes, src)
			}
			if len(d.VolFiles[src]) > 0 {
				c.Mounts = append(c.Mounts, v)
				continue
			}
			// an empty named volume starts with what the image has at the
			// mount point, as docker copies it up
			box := &containerBox{image: dockerFamilyImage(w, ref)}
			for p, data := range containerImageFiles(box.image) {
				if strings.HasPrefix(p, strings.TrimSuffix(dst, "/")+"/") {
					d.volumeWrite(src, strings.TrimPrefix(p, strings.TrimSuffix(dst, "/")+"/"), data)
				}
			}
		}
		c.Mounts = append(c.Mounts, v)
	}
	if h, err := dockerHealthFlags(o); err != nil {
		return nil, pulled, outcome{err: "docker: " + err.Error() + "\n", status: 125}
	} else if h != nil {
		c.Health = h
	}
	d.Containers = append(d.Containers, c)
	return c, pulled, outcome{}
}

// dockerHealthFlags reads --health-cmd and friends, or --no-healthcheck.
func dockerHealthFlags(o dockerRunOptions) (*DHealth, error) {
	if o.on("no-healthcheck") {
		return &DHealth{Test: []string{"NONE"}}, nil
	}
	cmd := last(o.get("health-cmd"))
	if cmd == "" {
		return nil, nil
	}
	h := &DHealth{Test: []string{"CMD-SHELL", cmd}}
	h.Interval, _ = parseDuration(last(o.get("health-interval")))
	h.Timeout, _ = parseDuration(last(o.get("health-timeout")))
	h.Start, _ = parseDuration(last(o.get("health-start-period")))
	h.Retries = asInt(last(o.get("health-retries")), 0)
	return h, nil
}

// dockerEnvFile reads an env file: KEY=VALUE lines, comments and blanks
// skipped, optional quotes removed.
func dockerEnvFile(data string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, _ := strings.Cut(line, "=")
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[strings.TrimSpace(k)] = v
	}
	return out
}

func (s *Shell) mkdirAll(p string) error {
	var missing []string
	for d := p; d != "/lab" && !s.state.Dirs[d]; d = path.Dir(d) {
		if _, isFile := s.state.Files[d]; isFile {
			return fmt.Errorf("%s is a file", d)
		}
		missing = append(missing, d)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		s.state.Dirs[missing[i]] = true
	}
	if err := validateState(s.state); err != nil {
		for _, m := range missing {
			delete(s.state.Dirs, m)
		}
		return err
	}
	return nil
}

func (s *Shell) dockerRun(w *World, args []string, project, service string, in *stream) (outcome, error) {
	d := w.docker()
	o := dockerParseRun(args)
	c, pulled, fail := s.dockerNewContainer(w, o, project, service)
	if c == nil {
		fail.out = pulled + fail.out
		return fail, nil
	}
	name := c.Name
	b := w.behaviorOfImage(c.Image, c.Cmd, c.Env)
	detached := o.on("d", "detach")
	interactive := o.on("i", "interactive", "it", "ti") || o.on("t", "tty")
	box := s.dockerBox(w, c)
	argv := append(append([]string(nil), c.Entrypoint...), c.Cmd...)
	if len(argv) == 0 {
		if img := d.image(c.Image); img != nil {
			argv = append(append([]string(nil), img.Entrypoint...), img.Cmd...)
		}
	}
	shellImage := contains([]string{"alpine", "busybox", "debian", "ubuntu"}, containerFamily(box.image)) && imageKey(parseImage(box.image)) != "" && dockerPlainOS(box.image)
	// An interactive shell cannot be held open; say how to pass commands.
	if len(argv) == 0 && shellImage || len(argv) == 1 && containerShellName(argv[0]) {
		c.Stopped, c.ExitCode = w.Clock+0.1, 0
		c.Output = []string{}
		note := "(lab: an interactive shell is not available here; pass the commands instead: docker run --rm " + strings.TrimSuffix(c.Image, ":latest") + " sh -c 'echo hi; uname -a')\n"
		if !interactive && !detached {
			note = ""
		}
		if detached {
			return outcome{out: pulled + c.ID + "\n"}, nil
		}
		w.advance(0.1)
		if c.AutoRm {
			d.removeContainer(c)
		}
		return outcome{out: pulled, err: note}, nil
	}
	// A short command (echo, sh -c '...', python -c ...) runs through the
	// container shell, so its real output and exit code are what you see.
	// A server image given a tool to run (redis redis-cli --version) runs
	// that tool instead of its server.
	explicit := len(c.Cmd) > 0 || len(c.Entrypoint) > 0
	toolRun := explicit && !dockerPlainOS(box.image) && len(argv) > 0 && !dockerServerCommand(argv)
	if len(argv) > 0 && (b.Completes || b.Crash || toolRun) && !box.noShell {
		r := box.exec(argv, "")
		known := !(r.status == 127 && strings.Contains(r.err, "executable file not found"))
		if known || shellImage {
			text := r.out + r.err
			if !known {
				text = fmt.Sprintf("docker: Error response from daemon: failed to create task for container: failed to create shim task: OCI runtime create failed: runc create failed: unable to start container process: error during container init: exec: %q: executable file not found in $PATH: unknown\n", argv[0])
				r.status = 127
			}
			c.Output = splitLines(strings.TrimSuffix(text, "\n"))
			if text == "" {
				c.Output = []string{}
			}
			if len(c.Output) > 40 {
				c.Output = c.Output[len(c.Output)-40:]
			}
			duration := 0.2
			if b.Completes && b.Duration > duration {
				duration = b.Duration
			}
			c.Stopped, c.ExitCode = w.Clock+duration, r.status
			if detached {
				return outcome{out: pulled + c.ID + "\n"}, nil
			}
			w.advance(duration)
			if c.AutoRm {
				d.removeContainer(c)
			}
			if !known {
				return outcome{out: pulled, err: text, status: 127}, nil
			}
			return outcome{out: pulled + r.out, err: r.err, status: r.status}, nil
		}
	}
	if !detached {
		// foreground: wait for it to finish (or show its start for servers)
		if b.Completes || b.Crash {
			w.advance(maxf(b.Duration, b.CrashAfter))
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
		logs := strings.Join(b.StartLog, "\n")
		if logs != "" {
			logs += "\n"
		}
		return outcome{out: pulled + logs, err: "(lab: a server in the foreground would hold the terminal; it keeps running in the background here. Stop it with docker stop " + name + ")\n"}, nil
	}
	return outcome{out: pulled + c.ID + "\n"}, nil
}

// dockerServerCommand reports whether argv starts an image's server rather
// than a one-off tool.
func dockerServerCommand(argv []string) bool {
	name := path.Base(argv[0])
	switch name {
	case "redis-server", "postgres", "mysqld", "mariadbd", "mongod", "httpd", "httpd-foreground", "rabbitmq-server", "caddy", "docker-entrypoint.sh", "uvicorn", "gunicorn", "flask", "npm":
		return true
	case "nginx":
		return len(argv) < 2 || argv[1] != "-v" && argv[1] != "-V" && argv[1] != "-t" && argv[1] != "-T"
	case "python", "python3", "node":
		joined := strings.Join(argv, " ")
		return !strings.Contains(joined, " -c ") && !strings.Contains(joined, " -e ") && !strings.Contains(joined, "--version") && !strings.HasSuffix(joined, " -V") && !strings.HasSuffix(joined, " -v")
	}
	return false
}

// dockerPlainOS reports whether an image is a bare userland (alpine,
// busybox, debian, ubuntu, curl) whose tools the lab knows completely.
func dockerPlainOS(image string) bool {
	switch imageKey(parseImage(image)) {
	case "library/alpine", "library/busybox", "library/debian", "library/ubuntu", "curlimages/curl":
		return true
	}
	return false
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

func humanSince(seconds float64) string {
	switch s := int(seconds); {
	case s < 1:
		return "Less than a second"
	case s == 1:
		return "1 second"
	case s < 60:
		return fmt.Sprintf("%d seconds", s)
	case s < 120:
		return "About a minute"
	case s < 3600:
		return fmt.Sprintf("%d minutes", s/60)
	case s < 5400:
		return "About an hour"
	case s < 48*3600:
		return fmt.Sprintf("%d hours", int(math.Round(float64(s)/3600)))
	default:
		return fmt.Sprintf("%d days", s/86400)
	}
}

func (s *Shell) dockerLifecycle(w *World, sub string, args []string) (outcome, error) {
	d := w.docker()
	_, pos := dockerFlags(args, []string{"t", "time", "s", "signal"})
	if len(pos) == 0 {
		return failure(fmt.Sprintf("\"docker %s\" requires at least 1 argument.\nUsage:  docker %s [OPTIONS] CONTAINER [CONTAINER...]", sub, sub))
	}
	var b strings.Builder
	for _, name := range pos {
		c := d.container(name)
		if c == nil {
			return outcome{out: b.String(), err: "Error response from daemon: No such container: " + name + "\n", status: 1}, nil
		}
		status, _, _ := w.containerState(c)
		switch sub {
		case "stop", "kill":
			if status == "running" || status == "restarting" || status == "paused" {
				c.Stopped = max(w.Clock, 0.001)
				c.ExitCode = 0
				if sub == "kill" || c.Paused {
					c.ExitCode = 137
				}
				c.Paused = false
				if c.Output == nil {
					c.Log = append(c.Log, "received signal, shutting down")
				}
			} else if sub == "kill" {
				return outcome{out: b.String(), err: "Error response from daemon: cannot kill container: " + name + ": container " + c.ID + " is not running\n", status: 1}, nil
			}
			if c.AutoRm {
				d.removeContainer(c)
			}
		case "start", "restart":
			if status == "running" && sub == "start" {
				break
			}
			c.Started, c.Stopped, c.Ran, c.Paused = w.Clock, 0, true, false
			if c.Output != nil {
				// a short command runs again
				r := s.dockerBox(w, c).exec(append(append([]string(nil), c.Entrypoint...), c.Cmd...), "")
				c.Output = append(c.Output, splitLines(strings.TrimSuffix(r.out+r.err, "\n"))...)
				if len(c.Output) > 40 {
					c.Output = c.Output[len(c.Output)-40:]
				}
				c.Stopped, c.ExitCode = w.Clock+0.2, r.status
			}
		case "pause", "unpause":
			if status != "running" && status != "paused" {
				return outcome{out: b.String(), err: "Error response from daemon: container " + c.ID + " is not running\n", status: 1}, nil
			}
			if sub == "pause" && c.Paused {
				return outcome{out: b.String(), err: "Error response from daemon: cannot pause container " + c.ID + ": container is already paused\n", status: 1}, nil
			}
			if sub == "unpause" && !c.Paused {
				return outcome{out: b.String(), err: "Error response from daemon: container " + c.ID + " is not paused\n", status: 1}, nil
			}
			c.Paused = sub == "pause"
		}
		b.WriteString(name + "\n")
	}
	return outcome{out: b.String()}, nil
}

func (s *Shell) dockerRm(w *World, args []string) (outcome, error) {
	d := w.docker()
	flags, pos := dockerFlags(args, nil)
	if len(pos) == 0 {
		return failure("\"docker rm\" requires at least 1 argument.\nUsage:  docker rm [OPTIONS] CONTAINER [CONTAINER...]")
	}
	var b strings.Builder
	for _, name := range pos {
		c := d.container(name)
		if c == nil {
			return outcome{out: b.String(), err: "Error response from daemon: No such container: " + name + "\n", status: 1}, nil
		}
		if status, _, _ := w.containerState(c); (status == "running" || status == "paused" || status == "restarting") && flags["f"] != "true" && flags["force"] != "true" {
			return outcome{out: b.String(), err: "Error response from daemon: cannot remove container \"/" + c.Name + "\": container is running: stop the container before removing or force remove\n", status: 1}, nil
		}
		d.removeContainer(c)
		if flags["v"] == "true" || flags["volumes"] == "true" {
			for _, m := range c.Mounts {
				src, _, _ := strings.Cut(m, ":")
				if len(src) == 64 {
					d.Volumes = dockerRemove(d.Volumes, src)
					delete(d.VolFiles, src)
				}
			}
		}
		b.WriteString(name + "\n")
	}
	return outcome{out: b.String()}, nil
}

func (s *Shell) dockerLogs(w *World, args []string) (outcome, error) {
	flags, pos := dockerFlags(args, []string{"tail", "n", "since", "until"})
	if len(pos) == 0 {
		return failure("\"docker logs\" requires exactly 1 argument.\nUsage:  docker logs [OPTIONS] CONTAINER")
	}
	c := w.docker().container(pos[0])
	if c == nil {
		return failure("Error response from daemon: No such container: " + pos[0])
	}
	lines := w.containerLogs(c)
	if t := firstNonEmpty(flags["tail"], flags["n"]); t != "" && t != "all" {
		if n := asInt(t, 0); len(lines) > n {
			lines = lines[len(lines)-n:]
		}
	}
	if flags["t"] == "true" || flags["timestamps"] == "true" {
		for i, l := range lines {
			lines[i] = dockerTime(c.Started+float64(i)*0.001) + " " + l
		}
	}
	out := strings.Join(lines, "\n")
	if len(lines) > 0 {
		out += "\n"
	}
	var note string
	if flags["f"] == "true" || flags["follow"] == "true" {
		if st, _, _ := w.containerState(c); st == "running" {
			note = "(lab: --follow prints what is logged so far and returns; run it again for more)\n"
		}
	}
	return outcome{out: out, err: note}, nil
}

func (s *Shell) dockerExec(w *World, args []string, in *stream) (outcome, error) {
	var pos []string
	env := map[string]string{}
	user, workdir := "", ""
	interactive := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(pos) > 0 || !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		next := func() string {
			if k, v, ok := strings.Cut(a, "="); ok && strings.HasPrefix(k, "--") {
				return v
			}
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "="); name {
		case "e", "env":
			k, v, _ := strings.Cut(next(), "=")
			env[k] = v
		case "u", "user":
			user = next()
		case "w", "workdir":
			workdir = next()
		case "env-file", "detach-keys":
			next()
		default:
			if strings.Contains(name, "i") {
				interactive = true
			}
		}
	}
	if len(pos) < 2 {
		return failure("docker: 'docker exec' requires at least 2 arguments\n\nUsage:  docker exec [OPTIONS] CONTAINER COMMAND [ARG...]\n\nSee 'docker exec --help' for more information")
	}
	c := w.docker().container(pos[0])
	if c == nil {
		return failure("Error response from daemon: No such container: " + pos[0])
	}
	switch status, _, _ := w.containerState(c); status {
	case "running":
	case "paused":
		return failure("Error response from daemon: container " + c.ID + " is paused, unpause the container before exec")
	default:
		return failure("Error response from daemon: container " + c.ID + " is not running")
	}
	box := s.dockerBox(w, c)
	for k, v := range env {
		box.env[k] = v
	}
	if user != "" {
		box.user = user
	}
	if workdir != "" {
		box.workdir = workdir
	}
	stdin := ""
	if interactive {
		stdin = in.rest()
	}
	r := box.exec(pos[1:], stdin)
	if len(c.KV) == 0 {
		c.KV = nil
	}
	return r, nil
}

// dockerRemove drops every v from list.
func dockerRemove(list []string, v string) []string {
	var out []string
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

// sortContainers keeps listings newest first, as docker ps does.
func sortContainers(cs []*DContainer) []*DContainer {
	out := make([]*DContainer, len(cs))
	for i, c := range cs {
		out[len(cs)-1-i] = c
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// dockerFlags splits docker's flags: the named ones take a value, the rest
// are switches. Repeated values are joined with commas.
func dockerFlags(args []string, valued []string) (map[string]string, []string) {
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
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
		} else if !strings.HasPrefix(a, "--") && len(name) > 1 && contains(valued, name[:1]) {
			// -n5, -fjson
			name, value, hasValue = name[:1], name[1:], true
		} else if !strings.HasPrefix(a, "--") && len(name) > 1 {
			// a cluster of switches such as -aq
			for _, l := range name {
				flags[string(l)] = "true"
			}
			continue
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
