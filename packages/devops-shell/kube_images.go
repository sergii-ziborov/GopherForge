package main

// What each image does when the emulator "runs" it. There are no containers:
// an image name maps to a behaviour (ports, start time, crash, completion,
// HTTP answers, CPU per request, logs) chosen so the classic failure modes of
// a real cluster can be produced on purpose and fixed.
import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type behavior struct {
	Exists     bool
	PullError  string
	Ports      []int
	Start      float64 // seconds from container start to serving
	Crash      bool
	CrashAfter float64
	ExitCode   int
	ExitReason string // Error, Completed, OOMKilled
	Completes  bool    // a run-to-completion workload (exit 0 after Duration)
	Duration   float64
	NeverReady bool    // readiness endpoint answers 503
	LiveFail   float64 // liveness starts failing this many seconds after start (0 = never)
	PerReq     float64 // millicores per request per second
	Capacity   float64 // requests per second per core before queueing
	LatencyMs  float64
	ErrorRate  float64
	Memory     int // MiB working set
	Grow       float64
	Body       string
	Paths      []string // paths that answer 200 besides /
	StartLog   []string
	CrashLog   []string
	AccessLog  bool
	Version    string
	LoadTarget string // a pod that generates traffic to this host
	LoadRPS    float64
}

var tagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

type imageRef struct {
	Registry, Repo, Tag string
}

func parseImage(image string) imageRef {
	ref := imageRef{Registry: "docker.io", Tag: "latest"}
	name := image
	if i := strings.Index(name, "@"); i >= 0 {
		name, ref.Tag = name[:i], name[i+1:]
	}
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name, ref.Tag = name[:i], name[i+1:]
	}
	parts := strings.Split(name, "/")
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		ref.Registry, parts = parts[0], parts[1:]
	}
	ref.Repo = strings.Join(parts, "/")
	if ref.Registry == "docker.io" && !strings.Contains(ref.Repo, "/") {
		ref.Repo = "library/" + ref.Repo
	}
	return ref
}

var knownTags = map[string][]string{
	"library/nginx":    {"latest", "1.27", "1.27.3", "1.26", "1.25", "alpine", "1.27-alpine", "stable", "mainline"},
	"library/httpd":    {"latest", "2.4", "2.4.62", "alpine"},
	"library/redis":    {"latest", "7", "7.4", "7.2", "alpine", "7-alpine", "8", "8-alpine"},
	"library/registry": {"2", "latest", "3"},
	"distroless/static-debian12": {"latest", "nonroot"},
	"distroless/base-debian12":   {"latest", "nonroot"},
	"library/postgres": {"latest", "17", "16", "15", "16-alpine", "17-alpine"},
	"library/mysql":    {"latest", "8.4", "8.0", "9"},
	"library/busybox":  {"latest", "1.36", "1.37", "stable"},
	"library/alpine":   {"latest", "3.20", "3.21", "3"},
	"library/ubuntu":   {"latest", "24.04", "22.04", "noble", "jammy"},
	"library/debian":   {"latest", "12", "bookworm", "bookworm-slim"},
	"library/golang":   {"latest", "1.27", "1.26", "1.27-alpine"},
	"library/caddy":    {"latest", "2", "2.9"},
	"curlimages/curl":  {"latest", "8.11.1", "8.10.1"},
	"hashicorp/http-echo":                   {"latest", "1.0", "0.2.3"},
	"traefik/whoami":                        {"latest", "v1.10", "v1.11"},
	"kicbase/echo-server":                   {"latest", "1.0"},
	"google-samples/hello-app":              {"1.0", "2.0"},
	"e2e-test-images/agnhost":               {"2.39", "2.52", "2.53"},
	"hpa-example":                           {"latest"},
	"gopherforge/web":                       {"latest", "v1", "v2", "v2-bug", "v2-broken", "v3-crash", "slow", "leak", "deadlock"},
	"gopherforge/api":                       {"latest", "v1", "v2"},
	"gopherforge/worker":                    {"latest", "v1", "fail"},
	"gopherforge/loadgen":                   {"latest", "v1"},
	"metrics-server/metrics-server":         {"v0.7.2"},
	"coredns/coredns":                       {"v1.12.0", "v1.11.3"},
	"kube-proxy":                            {"*"},
	"kube-apiserver":                        {"*"},
	"kube-scheduler":                        {"*"},
	"kube-controller-manager":               {"*"},
	"etcd":                                  {"*"},
	"ingress-nginx/controller":              {"v1.12.0", "v1.11.3"},
	"kindest/kindnetd":                      {"*"},
	"rancher/local-path-provisioner":        {"v0.0.30"},
}

func imageKey(ref imageRef) string {
	repo := ref.Repo
	switch {
	case strings.HasPrefix(repo, "google-samples/"), strings.HasSuffix(repo, "/hpa-example"), repo == "hpa-example":
		if strings.HasSuffix(repo, "hpa-example") {
			return "hpa-example"
		}
		return repo
	}
	if ref.Registry == "registry.k8s.io" || ref.Registry == "k8s.gcr.io" {
		if strings.HasPrefix(repo, "e2e-test-images/") || strings.HasPrefix(repo, "ingress-nginx/") || strings.HasPrefix(repo, "metrics-server/") || strings.HasPrefix(repo, "coredns/") {
			return repo
		}
		return strings.TrimPrefix(repo, "library/")
	}
	if ref.Registry == "ghcr.io" || ref.Registry == "gcr.io" || ref.Registry == "us-docker.pkg.dev" || ref.Registry == "docker.io" || ref.Registry == "quay.io" {
		return strings.TrimPrefix(strings.TrimPrefix(repo, "google-containers/"), "kubernetes-e2e-test-images/")
	}
	return ""
}

// lookupImage decides whether an image can be pulled and how it behaves
// given the container's command, args and environment.
func lookupImage(image string, command []string, env map[string]string, limitMem int) behavior {
	ref := parseImage(image)
	key := imageKey(ref)
	tags, ok := knownTags[key]
	if image == "" {
		return behavior{PullError: "InvalidImageName: image is empty"}
	}
	if !ok || key == "" {
		host := ref.Registry
		if host == "docker.io" {
			return behavior{PullError: fmt.Sprintf("failed to pull and unpack image %q: pull access denied, repository does not exist or may require authorization", image)}
		}
		return behavior{PullError: fmt.Sprintf("failed to resolve reference %q: dial tcp: lookup %s: no such host (the lab registry has no such image)", image, host)}
	}
	if !contains(tags, "*") && !contains(tags, ref.Tag) && !strings.HasPrefix(ref.Tag, "sha256:") {
		return behavior{PullError: fmt.Sprintf("failed to resolve reference %q: %s:%s: not found", image, strings.TrimPrefix(ref.Registry+"/"+ref.Repo, "docker.io/library/"), ref.Tag)}
	}
	if !tagPattern.MatchString(ref.Tag) && !strings.HasPrefix(ref.Tag, "sha256:") {
		return behavior{PullError: "InvalidImageName"}
	}
	b := behavior{Exists: true, Start: 1, PerReq: 0.3, Capacity: 1500, LatencyMs: 3, Memory: 12, Version: ref.Tag}
	cmd := strings.Join(command, " ")
	switch key {
	case "library/nginx":
		b.Ports, b.Body, b.AccessLog, b.Memory = []int{80}, "<!DOCTYPE html>\n<html><head><title>Welcome to nginx!</title></head>\n<body><h1>Welcome to nginx!</h1></body></html>", true, 8
		b.StartLog = []string{"/docker-entrypoint.sh: Configuration complete; ready for start up", "nginx/1.27.3", "start worker processes"}
		b.PerReq, b.Capacity, b.LatencyMs = 0.12, 4000, 1.5
	case "library/httpd":
		b.Ports, b.Body, b.AccessLog = []int{80}, "<html><body><h1>It works!</h1></body></html>", true
		b.StartLog = []string{"AH00558: httpd: Could not reliably determine the server's fully qualified domain name", "Apache/2.4.62 (Unix) configured -- resuming normal operations"}
	case "library/caddy":
		b.Ports, b.Body = []int{80, 443}, "Caddy works!"
	case "library/redis":
		b.Ports, b.Memory, b.Body = []int{6379}, 6, "-ERR wrong protocol: this is Redis, not HTTP"
		b.StartLog = []string{"1:C Redis version=7.4.1, bits=64, pid=1, just started", "1:M Ready to accept connections tcp"}
	case "library/postgres":
		b.Ports, b.Memory, b.Start = []int{5432}, 60, 4
		if env["POSTGRES_PASSWORD"] == "" && env["POSTGRES_HOST_AUTH_METHOD"] != "trust" {
			b.Crash, b.CrashAfter, b.ExitCode = true, 1, 1
			b.CrashLog = []string{"Error: Database is uninitialized and superuser password is not specified.", "       You must specify POSTGRES_PASSWORD to a non-empty value for the", "       superuser. For example, \"-e POSTGRES_PASSWORD=password\" on \"docker run\"."}
		} else {
			b.StartLog = []string{"PostgreSQL init process complete; ready for start up.", "LOG:  database system is ready to accept connections"}
		}
	case "library/mysql":
		b.Ports, b.Memory, b.Start = []int{3306}, 380, 8
		if env["MYSQL_ROOT_PASSWORD"] == "" && env["MYSQL_ALLOW_EMPTY_PASSWORD"] == "" && env["MYSQL_RANDOM_ROOT_PASSWORD"] == "" {
			b.Crash, b.CrashAfter, b.ExitCode = true, 1, 1
			b.CrashLog = []string{"[ERROR] [Entrypoint]: Database is uninitialized and password option is not specified", "    You need to specify one of the following as an environment variable:", "    - MYSQL_ROOT_PASSWORD", "    - MYSQL_ALLOW_EMPTY_PASSWORD", "    - MYSQL_RANDOM_ROOT_PASSWORD"}
		} else {
			b.StartLog = []string{"[System] [MY-010931] [Server] /usr/sbin/mysqld: ready for connections. Version: '8.4.3'  port: 3306"}
		}
	case "library/busybox", "library/alpine", "library/ubuntu", "library/debian", "curlimages/curl", "library/golang":
		b.Memory = 1
		shellBehavior(&b, cmd, key)
	case "hashicorp/http-echo":
		b.Ports, b.Memory = []int{5678}, 4
		b.Body = "hello-world"
		for _, a := range command {
			if strings.HasPrefix(a, "-text=") {
				b.Body = strings.TrimPrefix(a, "-text=")
			}
			if strings.HasPrefix(a, "-listen=:") {
				if p, err := strconv.Atoi(strings.TrimPrefix(a, "-listen=:")); err == nil {
					b.Ports = []int{p}
				}
			}
		}
		b.StartLog = []string{fmt.Sprintf("[INFO] server is listening on :%d", b.Ports[0])}
	case "traefik/whoami", "kicbase/echo-server":
		b.Ports, b.Memory, b.Body = []int{80}, 4, "Hostname: $HOSTNAME\nIP: $POD_IP\nGET / HTTP/1.1\nHost: $HOST"
		if key == "kicbase/echo-server" {
			b.Ports = []int{8080}
			b.Body = "Request served by $HOSTNAME\n\nHTTP/1.1 GET /\n\nHost: $HOST"
		}
	case "google-samples/hello-app":
		b.Ports, b.Memory = []int{8080}, 6
		b.Body = "Hello, world!\nVersion: " + map[string]string{"1.0": "1.0.0", "2.0": "2.0.0"}[ref.Tag] + "\nHostname: $HOSTNAME"
		b.StartLog = []string{"2026/11/30 12:00:00 Server listening on port 8080"}
		b.AccessLog = true
	case "e2e-test-images/agnhost":
		b.Ports, b.Body = []int{8080}, "NOW: $TIME"
		if len(command) > 0 && command[0] == "netexec" || strings.Contains(cmd, "netexec") {
			b.Body = "NOW: $TIME"
		} else if cmd == "" {
			b.Crash, b.CrashAfter, b.ExitCode = true, 0.5, 1
			b.CrashLog = []string{"agnhost needs a subcommand, for example: args: [\"netexec\", \"--http-port=8080\"]"}
		}
	case "hpa-example":
		b.Ports, b.Body, b.Memory = []int{80}, "OK!", 10
		b.PerReq, b.Capacity, b.LatencyMs = 3.5, 280, 40
		b.AccessLog = true
	case "gopherforge/web":
		b.Ports, b.Memory, b.AccessLog = []int{8080}, 18, true
		b.Paths = []string{"/healthz", "/readyz", "/version"}
		version := ref.Tag
		if version == "latest" {
			version = "v2"
		}
		b.Body = "gopherforge web " + version + " served by $HOSTNAME"
		b.StartLog = []string{"level=INFO msg=\"listening\" addr=:8080 version=" + version}
		b.PerReq, b.Capacity, b.LatencyMs = 0.6, 900, 6
		switch ref.Tag {
		case "v2-bug":
			b.ErrorRate = 0.25
			b.Body = "gopherforge web v2-bug served by $HOSTNAME"
		case "v2-broken":
			b.NeverReady = true
			b.StartLog = append(b.StartLog, "level=ERROR msg=\"readiness: cannot reach dependency cache:6379\"")
		case "v3-crash":
			b.Crash, b.CrashAfter, b.ExitCode = true, 2, 2
			b.CrashLog = []string{"level=INFO msg=\"starting\" version=v3-crash", "panic: runtime error: invalid memory address or nil pointer dereference", "[signal SIGSEGV: segmentation violation code=0x1 addr=0x18 pc=0x6a1b3c]", "", "goroutine 1 [running]:", "main.loadConfig(...)", "\t/src/config.go:42 +0x1c", "main.main()", "\t/src/main.go:17 +0x5a"}
		case "slow":
			b.Start = 25
			b.StartLog = append(b.StartLog, "level=INFO msg=\"warming cache\" seconds=25")
		case "leak":
			b.Grow = 6
		case "deadlock":
			b.LiveFail = 30
		}
	case "gopherforge/api":
		b.Ports, b.Memory, b.AccessLog = []int{8080}, 22, true
		b.Paths = []string{"/healthz", "/readyz", "/api/items"}
		b.Body = `{"service":"api","version":"` + ref.Tag + `","pod":"$HOSTNAME"}`
		if env["DATABASE_URL"] == "" {
			b.Crash, b.CrashAfter, b.ExitCode = true, 0.5, 1
			b.CrashLog = []string{"level=ERROR msg=\"config\" err=\"DATABASE_URL is required (set it from a ConfigMap or Secret)\""}
		} else {
			b.StartLog = []string{"level=INFO msg=\"connected\" database=" + redact(env["DATABASE_URL"]), "level=INFO msg=\"listening\" addr=:8080"}
		}
	case "gopherforge/worker":
		b.Completes, b.Duration, b.Memory = true, 5, 14
		b.StartLog = []string{"level=INFO msg=\"processing batch\" items=100"}
		b.CrashLog = []string{"level=INFO msg=\"processing batch\" items=100", "level=INFO msg=\"batch complete\" processed=100 failed=0"}
		if ref.Tag == "fail" || env["FAIL"] == "1" {
			b.Completes, b.Crash, b.CrashAfter, b.ExitCode = false, true, 3, 1
			b.CrashLog = []string{"level=INFO msg=\"processing batch\" items=100", "level=ERROR msg=\"upstream returned 500\" item=42", "level=ERROR msg=\"batch failed\""}
		}
	case "gopherforge/loadgen":
		b.Memory = 6
		b.LoadTarget, b.LoadRPS = env["TARGET"], 50
		if r, err := strconv.ParseFloat(env["RPS"], 64); err == nil && r > 0 {
			b.LoadRPS = min(r, 5000)
		}
		b.StartLog = []string{"loadgen: sending " + strconv.Itoa(int(b.LoadRPS)) + " rps to " + b.LoadTarget}
	case "library/registry":
		b.Ports, b.Memory, b.Body = []int{5000}, 12, "{}"
		b.StartLog = []string{"level=info msg=\"listening on [::]:5000\""}
	case "distroless/static-debian12", "distroless/base-debian12":
		b.Completes, b.Duration = true, 0.1
	case "metrics-server/metrics-server":
		b.Ports, b.Memory = []int{10250}, 20
		b.StartLog = []string{"I1130 Serving securely on [::]:10250"}
	case "coredns/coredns":
		b.Ports, b.Memory = []int{53, 9153}, 16
		b.StartLog = []string{".:53", "CoreDNS-1.12.0", "linux/arm64, go1.23.3"}
	case "ingress-nginx/controller":
		b.Ports, b.Memory = []int{80, 443}, 90
		b.StartLog = []string{"NGINX Ingress controller", "  Release:       v1.12.0", "Starting NGINX Ingress controller"}
	default:
		b.Memory = 30 // control-plane and networking components
	}
	if b.Grow == 0 && limitMem > 0 && b.Memory > limitMem && !b.Crash {
		b.Crash, b.CrashAfter, b.ExitCode, b.ExitReason = true, 2, 137, "OOMKilled"
	}
	return b
}

// shellBehavior reads a command line for the base images: a long sleep or
// loop keeps running, exit N fails, a short command completes, and a loop
// that calls wget or curl against a host generates traffic.
func shellBehavior(b *behavior, cmd, key string) {
	b.Completes, b.Duration = true, 0.5
	if cmd == "" {
		if key == "curlimages/curl" {
			b.Completes, b.Crash, b.CrashAfter, b.ExitCode = false, true, 0.3, 2
			b.CrashLog = []string{"curl: try 'curl --help' or 'curl --manual' for more information"}
		}
		return
	}
	lower := strings.ToLower(cmd)
	if m := regexp.MustCompile(`(?:wget|curl)\s[^;|&]*?https?://([A-Za-z0-9.-]+(?::\d+)?)`).FindStringSubmatch(cmd); m != nil && (strings.Contains(lower, "while") || strings.Contains(lower, "for ")) {
		b.Completes = false
		b.LoadTarget, b.LoadRPS = m[1], 40
		b.StartLog = []string{"(load generator: requesting http://" + m[1] + " in a loop)"}
		return
	}
	if m := regexp.MustCompile(`exit\s+(\d+)`).FindStringSubmatch(cmd); m != nil {
		code, _ := strconv.Atoi(m[1])
		if code != 0 {
			b.Completes, b.Crash, b.CrashAfter, b.ExitCode = false, true, 0.5, code
		}
	}
	if strings.Contains(lower, "sleep infinity") || strings.Contains(lower, "tail -f") || (strings.Contains(lower, "while true") && !strings.Contains(lower, "break")) {
		b.Completes, b.Crash = false, false
	} else if m := regexp.MustCompile(`sleep\s+(\d+)`).FindStringSubmatch(cmd); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		if n >= 3600 {
			b.Completes = false
		} else if !b.Crash {
			b.Duration = n
		} else {
			b.CrashAfter = n
		}
	}
	for _, m := range regexp.MustCompile(`echo\s+("[^"]*"|'[^']*'|[^;&|]+)`).FindAllStringSubmatch(cmd, -1) {
		b.StartLog = append(b.StartLog, strings.Trim(strings.TrimSpace(m[1]), `"'`))
	}
	if strings.Contains(lower, "date") && len(b.StartLog) == 0 {
		b.StartLog = append(b.StartLog, "Sun Nov 30 12:00:00 UTC 2026")
	}
	if b.Crash {
		b.CrashLog = b.StartLog
	}
}

func redact(url string) string {
	if i := strings.Index(url, "://"); i >= 0 {
		rest := url[i+3:]
		if j := strings.Index(rest, "@"); j >= 0 {
			if k := strings.Index(rest[:j], ":"); k >= 0 {
				return url[:i+3] + rest[:k] + ":***" + rest[j:]
			}
		}
	}
	return url
}

// serves reports whether an image answers HTTP on a path at a port.
func (b behavior) serves(port int, path string) bool {
	if !contains(intsToStrings(b.Ports), strconv.Itoa(port)) {
		return false
	}
	if path == "" || path == "/" || strings.HasPrefix(path, "/?") {
		return true
	}
	if len(b.Paths) == 0 {
		return true // static servers answer any path
	}
	for _, p := range b.Paths {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(path, p+"?") {
			return true
		}
	}
	return false
}

func intsToStrings(xs []int) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = strconv.Itoa(x)
	}
	return out
}
