package main

// What each image does when the emulator "runs" it. There are no containers:
// an image name maps to a behaviour (ports, start time, crash, completion,
// HTTP answers, CPU per request, logs) chosen so the classic failure modes of
// a real cluster can be produced on purpose and fixed.
import (
	"fmt"
	"math/big"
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
	Completes  bool   // a run-to-completion workload (exit 0 after Duration)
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
	"library/nginx":                      {"latest", "1.27", "1.27.3", "1.26", "1.25", "alpine", "1.27-alpine", "stable", "mainline"},
	"library/httpd":                      {"latest", "2.4", "2.4.62", "alpine"},
	"library/redis":                      {"latest", "7", "7.4", "7.2", "alpine", "7-alpine", "8", "8-alpine"},
	"library/registry":                   {"2", "latest", "3"},
	"distroless/static-debian12":         {"latest", "nonroot"},
	"distroless/base-debian12":           {"latest", "nonroot"},
	"library/postgres":                   {"latest", "17", "16", "15", "16-alpine", "17-alpine"},
	"library/mysql":                      {"latest", "8.4", "8.0", "9"},
	"library/busybox":                    {"latest", "1.36", "1.37", "stable"},
	"library/alpine":                     {"latest", "3.20", "3.21", "3"},
	"library/ubuntu":                     {"latest", "24.04", "22.04", "noble", "jammy"},
	"library/debian":                     {"latest", "12", "bookworm", "bookworm-slim"},
	"library/golang":                     {"latest", "1.27", "1.26", "1.27-alpine"},
	"library/caddy":                      {"latest", "2", "2.9"},
	"curlimages/curl":                    {"latest", "8.11.1", "8.10.1"},
	"hashicorp/http-echo":                {"latest", "1.0", "0.2.3"},
	"traefik/whoami":                     {"latest", "v1.10", "v1.11"},
	"kicbase/echo-server":                {"latest", "1.0"},
	"google-samples/hello-app":           {"1.0", "2.0"},
	"e2e-test-images/agnhost":            {"2.39", "2.52", "2.53"},
	"hpa-example":                        {"latest"},
	"gopherforge/web":                    {"latest", "v1", "v2", "v2-bug", "v2-broken", "v3-crash", "slow", "leak", "deadlock"},
	"gopherforge/api":                    {"latest", "v1", "v2"},
	"gopherforge/worker":                 {"latest", "v1", "fail"},
	"gopherforge/loadgen":                {"latest", "v1"},
	"metrics-server/metrics-server":      {"v0.7.2"},
	"coredns/coredns":                    {"v1.12.0", "v1.11.3"},
	"kube-proxy":                         {"*"},
	"kube-apiserver":                     {"*"},
	"kube-scheduler":                     {"*"},
	"kube-controller-manager":            {"*"},
	"etcd":                               {"*"},
	"ingress-nginx/controller":           {"v1.12.0", "v1.11.3"},
	"kindest/kindnetd":                   {"*"},
	"rancher/local-path-provisioner":     {"v0.0.30"},
	"library/perl":                       {"latest", "slim"},
	"library/python":                     {"latest", "slim", "alpine"},
	"library/node":                       {"latest", "lts", "lts-alpine", "alpine", "slim"},
	"library/hello-world":                {"latest", "linux"},
	"library/mongo":                      {"latest", "7", "8", "7.0", "8.0"},
	"library/mariadb":                    {"latest", "10", "11", "10.11", "11.4", "lts"},
	"library/memcached":                  {"latest", "1.6", "alpine", "1.6-alpine"},
	"library/rabbitmq":                   {"latest", "3", "4", "management", "3-management", "4-management", "management-alpine"},
	"grafana/grafana":                    {"latest", "11.4.0", "12.0.0", "main"},
	"prom/prometheus":                    {"latest", "v3.0.1", "v2.55.1", "v3.1.0"},
	"nginx-slim":                         {"0.24", "0.26", "0.27"},
	"echoserver":                         {"1.4", "1.10"},
	"google-samples/kubernetes-bootcamp": {"v1", "v2"},
	"docker/welcome-to-docker":           {"latest"},
	"docker/getting-started":             {"latest"},
	"fluentd_elasticsearch/fluentd":      {"v2.5.2", "v3.1.0"},
}

// Official images publish many version tags; a tutorial may pin any of them
// (nginx:1.14.2, busybox:1.28, python:3.12-slim). A tag is real when it is
// listed above or matches its repository's version pattern here. Patterns stop
// at versions that do not exist, so a typo such as nginx:1.161 or a made-up
// nginx:1.99 still fails to pull the way the real registry refuses it.
var tagPatterns = map[string]*regexp.Regexp{
	"library/nginx":     regexp.MustCompile(`^(?:(?:1\.(?:[5-9]|1\d|2\d)(?:\.\d{1,2})?|stable|mainline)(?:-(?:alpine|alpine-slim|alpine-perl|perl|bookworm|otel))?|alpine-slim|perl|bookworm)$`),
	"library/busybox":   regexp.MustCompile(`^(?:1\.(?:2\d|3[0-7])(?:\.\d)?(?:-(?:musl|glibc|uclibc))?|musl|glibc|uclibc)$`),
	"library/alpine":    regexp.MustCompile(`^(?:3\.(?:\d|1\d|2[0-2])(?:\.\d{1,2})?|edge)$`),
	"library/ubuntu":    regexp.MustCompile(`^(?:1[468]\.04|2[0-4]\.(?:04|10)|xenial|bionic|focal|jammy|noble|rolling|devel)$`),
	"library/debian":    regexp.MustCompile(`^(?:9|10|11|12|13|stretch|buster|bullseye|bookworm|trixie|stable)(?:-slim)?$`),
	"library/redis":     regexp.MustCompile(`^[5-8](?:\.\d(?:\.\d{1,2})?)?(?:-(?:alpine|bookworm|alpine3\.\d+))?$`),
	"library/postgres":  regexp.MustCompile(`^(?:(?:9\.6|1[0-8])(?:\.\d{1,2})?(?:-(?:alpine|bookworm|bullseye|alpine3\.\d+))?|alpine)$`),
	"library/mysql":     regexp.MustCompile(`^(?:(?:5\.[67]|8\.[0-4]|9\.[0-4])(?:\.\d{1,2})?(?:-(?:oracle|debian))?|lts|innovation|oracle|debian)$`),
	"library/golang":    regexp.MustCompile(`^(?:1\.(?:1\d|2[0-7])(?:\.\d{1,2})?(?:-(?:alpine|bookworm|bullseye|alpine3\.\d+))?|alpine|bookworm)$`),
	"library/httpd":     regexp.MustCompile(`^(?:2\.4(?:\.\d{1,2})?(?:-alpine)?|alpine)$`),
	"library/caddy":     regexp.MustCompile(`^(?:2(?:\.\d{1,2}(?:\.\d)?)?(?:-alpine)?|alpine)$`),
	"library/python":    regexp.MustCompile(`^(?:2\.7|3(?:\.(?:[6-9]|1[0-4]))?)(?:\.\d{1,2})?(?:-(?:slim|alpine|bookworm|bullseye|slim-bookworm|slim-bullseye|alpine3\.\d+))?$`),
	"library/node":      regexp.MustCompile(`^(?:1\d|2[0-4]|lts|current)(?:\.\d{1,2}(?:\.\d{1,2})?)?(?:-(?:alpine|slim|bookworm|bookworm-slim|bullseye|alpine3\.\d+))?$`),
	"library/perl":      regexp.MustCompile(`^5(?:\.\d{1,2}(?:\.\d{1,2})?)?(?:-slim)?$`),
	"library/mongo":     regexp.MustCompile(`^(?:[4-8](?:\.0(?:\.\d{1,2})?)?)$`),
	"library/memcached": regexp.MustCompile(`^1\.6(?:\.\d{1,2})?(?:-alpine)?$`),
	"library/mariadb":   regexp.MustCompile(`^(?:10|11)(?:\.\d{1,2}(?:\.\d{1,2})?)?$`),
}

// tagExists reports whether a repository publishes a tag.
func tagExists(key, tag string) bool {
	tags := knownTags[key]
	if contains(tags, "*") || contains(tags, tag) || strings.HasPrefix(tag, "sha256:") {
		return true
	}
	re := tagPatterns[key]
	return re != nil && re.MatchString(tag)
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
	switch repo {
	case "distroless/static", "distroless/base":
		if ref.Registry == "gcr.io" {
			return repo + "-debian12" // the unsuffixed names track the current Debian
		}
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
	_, ok := knownTags[key]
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
	if !tagExists(key, ref.Tag) {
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
	case "nginx-slim":
		b.Ports, b.Body, b.AccessLog, b.Memory = []int{80}, "<!DOCTYPE html>\n<html><head><title>Welcome to nginx!</title></head>\n<body><h1>Welcome to nginx!</h1></body></html>", true, 6
		b.StartLog = []string{"nginx/1.25.3", "start worker processes"}
	case "echoserver":
		b.Ports, b.Memory, b.AccessLog = []int{8080}, 8, true
		b.Body = "CLIENT VALUES:\nclient_address=$CLIENT\ncommand=GET\nreal path=/\n\nSERVER VALUES:\nserver_version=nginx: 1.10.0 - lua: 10001\n\nHEADERS RECEIVED:\nhost=$HOST\nuser-agent=curl/8.11.1\nBODY:\n-no body in request-"
	case "google-samples/kubernetes-bootcamp":
		b.Ports, b.Memory, b.AccessLog = []int{8080}, 10, true
		b.Body = "Hello Kubernetes bootcamp! | Running on: $HOSTNAME | v=" + strings.TrimPrefix(ref.Tag, "v") + "\n"
		b.StartLog = []string{"Kubernetes Bootcamp App Started At: 2026-11-30T12:00:00.000Z | Running On:  $HOSTNAME"}
	case "docker/welcome-to-docker", "docker/getting-started":
		b.Ports, b.Memory, b.AccessLog = []int{80}, 6, true
		b.Body = "<!DOCTYPE html>\n<html><head><title>Welcome to Docker</title></head>\n<body><h1>Congratulations!!!</h1><p>You ran your first container.</p></body></html>"
	case "fluentd_elasticsearch/fluentd":
		b.Ports, b.Memory = []int{24224}, 60
		b.StartLog = []string{"[info]: starting fluentd-1.16.2", "[info]: #0 fluentd worker is now running worker=0"}
	case "library/hello-world":
		b.Completes, b.Duration, b.Memory = true, 0.1, 1
		b.StartLog = strings.Split(helloWorld, "\n")
	case "library/perl":
		b.Memory = 8
		shellBehavior(&b, cmd, key)
		if m := regexp.MustCompile(`bpi\((\d+)\)`).FindStringSubmatch(cmd); m != nil {
			n, _ := strconv.Atoi(m[1])
			b.StartLog = []string{piDigits(n)}
		}
	case "library/python", "library/node":
		b.Memory = 20
		shellBehavior(&b, cmd, key)
		runtimeBehavior(&b, command, key)
	case "library/mongo":
		b.Ports, b.Memory, b.Start = []int{27017}, 90, 3
		b.Body = "It looks like you are trying to access MongoDB over HTTP on the native driver port."
		b.StartLog = []string{`{"t":{"$date":"2026-11-30T12:00:00.000+00:00"},"s":"I","c":"NETWORK","msg":"Waiting for connections","attr":{"port":27017}}`}
	case "library/mariadb":
		b.Ports, b.Memory, b.Start = []int{3306}, 120, 5
		if env["MARIADB_ROOT_PASSWORD"] == "" && env["MYSQL_ROOT_PASSWORD"] == "" && env["MARIADB_ALLOW_EMPTY_ROOT_PASSWORD"] == "" && env["MARIADB_RANDOM_ROOT_PASSWORD"] == "" {
			b.Crash, b.CrashAfter, b.ExitCode = true, 1, 1
			b.CrashLog = []string{"[ERROR] [Entrypoint]: Database is uninitialized and password option is not specified", "\tYou need to specify one of MARIADB_ROOT_PASSWORD, MARIADB_ROOT_PASSWORD_HASH, MARIADB_ALLOW_EMPTY_ROOT_PASSWORD and MARIADB_RANDOM_ROOT_PASSWORD"}
		} else {
			b.StartLog = []string{"[Note] mariadbd: ready for connections.", "Version: '11.4.4-MariaDB-ubu2404'  socket: '/run/mysqld/mysqld.sock'  port: 3306  mariadb.org binary distribution"}
		}
	case "library/memcached":
		b.Ports, b.Memory = []int{11211}, 4
	case "library/rabbitmq":
		b.Ports, b.Memory, b.Start = []int{5672, 15672}, 110, 6
		b.Body = "<!DOCTYPE html><html><head><title>RabbitMQ Management</title></head></html>"
		b.StartLog = []string{"Starting RabbitMQ 4.0.5 on Erlang 27.2", "Server startup complete; 0 plugins started."}
	case "grafana/grafana":
		b.Ports, b.Memory, b.Start, b.AccessLog = []int{3000}, 80, 4, true
		b.Paths = []string{"/login", "/api/health"}
		b.Body = "<!DOCTYPE html><html><head><title>Grafana</title></head></html>"
		b.StartLog = []string{`logger=http.server msg="HTTP Server Listen" address=[::]:3000 protocol=http`}
	case "prom/prometheus":
		b.Ports, b.Memory, b.Start = []int{9090}, 60, 2
		b.Paths = []string{"/-/healthy", "/-/ready", "/graph", "/metrics"}
		b.Body = "Prometheus Server is Healthy."
		b.StartLog = []string{`msg="Server is ready to receive web requests."`}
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

// runtimeBehavior adds what python and node commands do: a built-in web
// server keeps running on its port, and a one-line print is the container's
// whole log.
func runtimeBehavior(b *behavior, command []string, key string) {
	cmd := strings.Join(command, " ")
	switch {
	case strings.Contains(cmd, "http.server"):
		port := 8000
		if m := regexp.MustCompile(`http\.server\s+(\d+)`).FindStringSubmatch(cmd); m != nil {
			port, _ = strconv.Atoi(m[1])
		}
		b.Completes, b.Crash, b.Ports, b.AccessLog = false, false, []int{port}, true
		b.Body = "<!DOCTYPE HTML>\n<html lang=\"en\">\n<head><title>Directory listing for /</title></head>\n<body><h1>Directory listing for /</h1></body></html>"
		b.StartLog = []string{fmt.Sprintf("Serving HTTP on 0.0.0.0 port %d (http://0.0.0.0:%d/) ...", port, port)}
	case strings.Contains(cmd, "flask run") || strings.Contains(cmd, "uvicorn") || strings.Contains(cmd, "gunicorn") || strings.Contains(cmd, "npm start") || strings.Contains(cmd, "server.js") || strings.Contains(cmd, "app.py") || strings.Contains(cmd, "main.py") || strings.Contains(cmd, "index.js"):
		// An application the lab cannot see: treat it as a web service on
		// the framework's usual port.
		port := map[bool]int{true: 3000, false: 5000}[key == "library/node"]
		if strings.Contains(cmd, "uvicorn") || strings.Contains(cmd, "gunicorn") {
			port = 8000
		}
		if m := regexp.MustCompile(`(?:--port[= ]|-p\s|--bind[= ]\S*:)(\d+)`).FindStringSubmatch(cmd); m != nil {
			port, _ = strconv.Atoi(m[1])
		}
		b.Completes, b.Crash, b.Ports, b.AccessLog = false, false, []int{port}, true
		b.Body = "Hello from " + strings.TrimPrefix(key, "library/") + "!"
		b.StartLog = []string{fmt.Sprintf("Listening on http://0.0.0.0:%d", port)}
	default:
		if m := regexp.MustCompile(`(?:print|console\.log)\(\s*(?:"([^"]*)"|'([^']*)'|([0-9.+*/ -]+))\s*\)`).FindStringSubmatch(cmd); m != nil {
			b.StartLog = []string{firstNonEmpty(m[1], m[2], strings.TrimSpace(m[3]))}
		}
		if len(command) > 0 && (command[len(command)-1] == "--version" || command[len(command)-1] == "-V" || command[len(command)-1] == "-v") {
			b.StartLog = []string{map[string]string{"library/python": "Python 3.13.1", "library/node": "v22.12.0"}[key]}
		}
	}
}

// piDigits prints pi to n significant digits, rounded, the way perl's
// bignum bpi(n) does in the Kubernetes Job example.
func piDigits(n int) string {
	n = max(1, min(n, 4000))
	// Machin: pi = 16 atan(1/5) - 4 atan(1/239), in fixed point with guard digits.
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n+10)), nil)
	atanInv := func(x int64) *big.Int {
		sum := new(big.Int)
		xx := big.NewInt(x * x)
		term := new(big.Int).Div(unit, big.NewInt(x))
		for k := int64(0); term.Sign() != 0; k++ {
			t := new(big.Int).Div(term, big.NewInt(2*k+1))
			if k%2 == 0 {
				sum.Add(sum, t)
			} else {
				sum.Sub(sum, t)
			}
			term.Div(term, xx)
		}
		return sum
	}
	pi := new(big.Int).Mul(atanInv(5), big.NewInt(16))
	pi.Sub(pi, new(big.Int).Mul(atanInv(239), big.NewInt(4)))
	// keep n significant digits (one before the point), rounding half up
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(11), nil)
	pi.Add(pi, new(big.Int).Div(scale, big.NewInt(2)))
	pi.Div(pi, scale)
	digits := pi.String()
	if n == 1 {
		return digits[:1]
	}
	return digits[:1] + "." + digits[1:]
}

const helloWorld = `
Hello from Docker!
This message shows that your installation appears to be working correctly.

To generate this message, Docker took the following steps:
 1. The Docker client contacted the Docker daemon.
 2. The Docker daemon pulled the "hello-world" image from the Docker Hub.
    (arm64v8)
 3. The Docker daemon created a new container from that image which runs the
    executable that produces the output you are currently reading.
 4. The Docker daemon streamed that output to the Docker client, which sent it
    to your terminal.

To try something more ambitious, you can run an Ubuntu container with:
 $ docker run -it ubuntu bash

Share images, automate workflows, and more with a free Docker ID:
 https://hub.docker.com/

For more examples and ideas, visit:
 https://docs.docker.com/get-started/
`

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
