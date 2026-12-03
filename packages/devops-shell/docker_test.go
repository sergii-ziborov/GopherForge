package main

import (
	"strings"
	"testing"
)

func TestDockerBuildRunPushAndDeploy(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir -p api/cmd/api && printf 'module example.com/api\\n\\ngo 1.27\\n' > api/go.mod && touch api/go.sum && printf 'package main\\n' > api/cmd/api/main.go")
	l.ok(`cat > api/Dockerfile <<'EOF'
# syntax=docker/dockerfile:1
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/api ./cmd/api

FROM scratch
COPY --from=build /out/api /api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/api"]
EOF`)
	l.ok("docker build -t go-api:dev api", "naming to docker.io/library/go-api:dev", "[build 1/6] FROM golang:1.27")
	l.ok("docker image ls go-api", "go-api", "dev")
	l.ok("docker image inspect go-api:dev --format '{{.Config.User}} {{json .Config.Entrypoint}}'", `65532:65532 ["/api"]`)
	l.ok("docker run -d --name go-api-dev -p 8080:8080 go-api:dev")
	l.ok("docker ps --filter name=go-api-dev", "go-api-dev", "0.0.0.0:8080->8080/tcp", "Up")
	l.ok("curl -s http://localhost:8080/", "hello from api")
	l.ok("docker logs --tail 5 go-api-dev", "listening", "GET / HTTP/1.1")
	l.ok("docker inspect --format '{{.State.Status}} {{.State.ExitCode}}' go-api-dev", "running 0")
	l.fails("docker exec go-api-dev sh", "FROM scratch image has no shell")
	l.ok("docker stop go-api-dev && docker rm go-api-dev")
	l.fails("curl -sS http://localhost:8080/", "Failed to connect")
	// a missing COPY source fails the build like BuildKit does
	l.ok("printf 'FROM alpine:3.20\\nCOPY missing.txt /\\n' > Dockerfile.bad")
	l.fails("docker build -f Dockerfile.bad -t bad .", `"/missing.txt": not found`)

	// local images reach the cluster through kind load or a registry
	l.ok("kind create cluster")
	l.ok("kubectl create deployment api --image=go-api:dev --port=8080")
	l.ok("cluster tick 20s")
	l.ok("kubectl get pods -l app=api", "ImagePullBackOff")
	l.ok("kind load docker-image go-api:dev", "loading")
	l.ok("kubectl delete pod -l app=api && kubectl rollout status deploy/api", "successfully rolled out")
	l.ok("docker tag go-api:dev registry.lab/go-api:0.1.0 && docker push registry.lab/go-api:0.1.0", "Pushed")
	l.ok("kubectl set image deploy/api go-api=registry.lab/go-api:0.1.0 && kubectl rollout status deploy/api", "successfully rolled out")
	l.ok("kubectl expose deploy api --port=80 --target-port=8080 && kubectl port-forward svc/api 9090:80")
	l.ok("curl -s http://localhost:9090/healthz", "ok")
}

func TestDockerComposeAndFailures(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir proj && cd proj && printf 'module x\\n' > go.mod && printf 'package main\\n' > main.go && printf 'FROM golang:1.27 AS b\\nCOPY . .\\nRUN go build -o /out/api .\\nFROM gcr.io/distroless/static-debian12\\nCOPY --from=b /out/api /api\\nEXPOSE 8080\\nENTRYPOINT [\"/api\"]\\n' > Dockerfile")
	l.ok(`cat > compose.yaml <<'EOF'
services:
  api:
    build: .
    ports: ["127.0.0.1:8080:8080"]
    environment:
      REDIS_ADDR: redis:6379
    depends_on:
      redis:
        condition: service_healthy
  redis:
    image: redis:8-alpine
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 3s
      retries: 5
EOF`)
	l.ok("docker compose -p go-lab config --quiet")
	r := l.run("docker compose -p go-lab up --build -d")
	if r.Status != 0 {
		t.Fatalf("%+v", r)
	}
	l.ok("docker compose -p go-lab ps", "go-lab-api-1", "go-lab-redis-1")
	l.ok("docker compose -p go-lab exec redis redis-cli PING", "PONG")
	l.ok("curl -s http://localhost:8080/", "hello from api")
	l.ok("docker compose -p go-lab logs --tail 50 api redis", "api", "redis")
	l.ok("docker compose -p go-lab down")
	l.ok("docker ps -a", "CONTAINER ID")
	// a database without its password exits; logs say why
	l.ok("docker run -d --name db postgres:16")
	l.ok("sleep 2; docker ps -a --filter name=db", "Exited (1)")
	l.ok("docker logs db", "superuser password is not specified")
}

const dockerGoApp = "mkdir -p app && cd app && printf 'module example.com/app\\n\\ngo 1.27\\n' > go.mod && printf 'package main\\nfunc main(){}\\n' > main.go"

func TestDockerBuildArgsBeforeFrom(t *testing.T) {
	l := newLab(t)
	l.ok(dockerGoApp)
	l.ok(`cat > Dockerfile <<'EOF'
ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS builder
ARG VERSION=dev
ENV APP_HOME=/src
WORKDIR $APP_HOME
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-X main.version=${VERSION}" -o /out/app .

FROM alpine:3.20
COPY --from=builder /out/app /usr/local/bin/app
USER 65532
EXPOSE 8080
ENTRYPOINT ["app"]
EOF`)
	// a global ARG reaches FROM; --build-arg overrides it
	l.ok("docker build -t app:dev .", "FROM golang:1.27-alpine", "[stage-1 1/2] FROM alpine:3.20", "naming to docker.io/library/app:dev")
	l.ok("docker build --build-arg GO_VERSION=1.26 --build-arg VERSION=1.2.3 -t app:old .", "FROM golang:1.26-alpine")
	l.ok("docker image inspect app:old --format '{{.Config.User}} {{json .Config.Entrypoint}}'", `65532 ["app"]`)
	l.ok("docker history app:dev", "EXPOSE map[8080/tcp:{}]", "buildkit.dockerfile.v0")
	// --target stops at a stage; ENV values expand in later instructions
	out := l.ok("docker build --target builder -t app:build .", "[builder")
	if strings.Contains(out, "stage-1") {
		t.Fatalf("--target builder built the final stage too:\n%s", out)
	}
	l.ok("docker image inspect app:build --format '{{.Config.WorkingDir}}'", "/src")
	l.fails("docker build --target nope .", `target stage "nope" could not be found`)
	// an ARG that is never declared leaves FROM with an empty tag
	l.ok("printf 'FROM golang:${MISSING}\\n' > Dockerfile.bad")
	l.fails("docker build -f Dockerfile.bad .", "invalid reference format")
}

func TestDockerRunForegroundOutput(t *testing.T) {
	l := newLab(t)
	l.ok("docker run --rm alpine:3.20 echo hello", "Unable to find image 'alpine:3.20' locally", "3.20: Pulling from library/alpine", "Status: Downloaded newer image for alpine:3.20", "hello")
	if out := l.ok("docker run --rm alpine:3.20 echo hello"); out != "hello\n" {
		t.Fatalf("a pulled image runs without pull output: %q", out)
	}
	l.ok("docker run --rm -it busybox sh -c 'echo hi; uname -a'", "hi\n", "Linux ")
	l.ok("docker run --rm -e NAME=gopher alpine:3.20 sh -c 'echo \"hi $NAME\" | tr a-z A-Z'", "HI GOPHER")
	l.ok("docker run hello-world", "Hello from Docker!", "docker run -it ubuntu bash")
	l.ok("docker run --rm python:3.12-slim python -c 'print(1+2)'", "3\n")
	if r := l.run("docker run --rm alpine:3.20 sh -c 'exit 3'"); r.Status != 3 {
		t.Fatalf("exit code should pass through: %+v", r)
	}
	l.fails("docker run --rm alpine:3.20 foo", `exec: "foo": executable file not found in $PATH`)
	l.ok("docker pull nginx:1.27", "1.27: Pulling from library/nginx", "docker.io/library/nginx:1.27")
	l.ok("docker pull nginx:1.27", "Image is up to date for nginx:1.27")
	// a detached short command keeps its output for docker logs
	l.ok("docker run -d --name once alpine:3.20 echo from-logs")
	l.ok("docker logs once", "from-logs")
	l.ok("docker run --rm --entrypoint echo alpine:3.20 overridden", "overridden")
	l.ok("printf 'A=1\\n# comment\\nB=\"two\"\\n' > app.env && docker run --rm --env-file app.env alpine:3.20 env", "A=1", "B=two")
	l.ok("docker run -it ubuntu bash", "")
	l.ok("docker run --rm redis:7 redis-cli --version", "redis-cli 7.4.1")
}

func TestDockerInspectAndFormat(t *testing.T) {
	l := newLab(t)
	l.ok("docker network create appnet")
	l.ok("docker run -d --name web --network appnet -p 8080:80 -e MODE=prod nginx:1.27")
	l.ok("docker inspect --format '{{.NetworkSettings.Networks.appnet.IPAddress}}' web", "172.18.0.2")
	l.ok("docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' web", "172.18.0.2")
	l.ok("docker inspect -f '{{json .Config.Env}}' web", `["MODE=prod"]`)
	l.ok(`docker inspect -f '{{index .Config.Labels "maintainer"}}' web`, "NGINX Docker Maintainers")
	l.ok("docker inspect -f '{{(index (index .NetworkSettings.Ports \"80/tcp\") 0).HostPort}}' web", "8080")
	l.fails("docker inspect -f '{{.State.Health.Status}}' web", `map has no entry for key "Health"`, "no healthcheck")
	l.ok("docker inspect web", `"Id": "`, `"Name": "/web"`, `"IPAddress": "172.18.0.2"`)
	l.ok("docker ps --format 'table {{.Names}}\\t{{.Status}}'", "NAMES     STATUS", "web       Up ")
	if out := l.ok("docker ps --format '{{.Names}}'"); out != "web\n" {
		t.Fatalf("plain --format prints one line per container: %q", out)
	}
	l.ok("docker ps", "CONTAINER ID   IMAGE        COMMAND", `"/docker-entrypoint.…"`, "0.0.0.0:8080->80/tcp, [::]:8080->80/tcp")
	if out := l.ok("docker images --format '{{.Repository}}:{{.Tag}}'"); out != "nginx:1.27\n" {
		t.Fatalf("images --format: %q", out)
	}
	l.ok("docker images", "REPOSITORY   TAG       IMAGE ID       CREATED      SIZE", "nginx        1.27")
	if out := l.ok("docker ps -q"); len(strings.TrimSpace(out)) != 12 {
		t.Fatalf("ps -q prints short IDs: %q", out)
	}
	// commands inside the container: scripts, pipes, image tools and files
	l.ok("docker exec -it web sh -c 'echo $MODE'", "prod\n")
	l.ok("docker exec web env | grep -c MODE", "1")
	if r := l.run("docker exec web nginx -v"); r.Status != 0 || !strings.Contains(r.Stderr, "nginx version: nginx/1.27") {
		t.Fatalf("nginx -v: %+v", r)
	}
	l.ok("docker exec web ls /usr/share/nginx/html", "50x.html", "index.html")
	l.ok("docker exec web cat /etc/nginx/conf.d/default.conf", "listen       80;", "root   /usr/share/nginx/html;")
	l.fails("docker exec web wget -qO- http://localhost", `exec: "wget": executable file not found`)
	l.ok("docker top web", "UID", "nginx: master process")
	l.ok("docker system df", "Images", "Containers", "Local Volumes", "Build Cache")
	l.ok("docker stop web && docker ps -a --format '{{.Names}} {{.State}}'", "web exited")
	l.fails("docker version --format '{{.Server.Nope}}'", "map has no entry")
	l.ok("docker version --format '{{.Server.Version}}'", "28.1.1")
}

func TestDockerHealthcheck(t *testing.T) {
	l := newLab(t)
	l.ok(dockerGoApp)
	l.ok(`cat > Dockerfile <<'EOF'
FROM golang:1.27 AS build
WORKDIR /src
COPY . .
RUN go build -o /out/app .
FROM alpine:3.20
COPY --from=build /out/app /usr/local/bin/app
EXPOSE 8080
HEALTHCHECK --interval=1s --timeout=3s --retries=2 CMD wget -qO- http://localhost:8080/healthz || exit 1
ENTRYPOINT ["app"]
EOF`)
	l.ok("docker build -t app:hc .")
	l.ok("docker run -d --name app -p 8080:8080 app:hc")
	// nginx (Debian) has curl but no wget: the probe itself fails
	l.ok("docker run -d --name bad --health-cmd 'wget -qO- http://localhost/' --health-interval 1s --health-retries 1 nginx:1.27")
	l.ok("docker run -d --name good --health-cmd 'curl -fs http://localhost/ || exit 1' --health-interval 1s nginx:1.27")
	l.ok("docker ps --format '{{.Names}} {{.Status}}'", "app Up Less than a second (health: starting)")
	l.ok("sleep 2")
	out := l.ok("docker ps --format '{{.Names}} {{.Status}}'")
	for _, want := range []string{"app Up 2 seconds (healthy)", "bad Up 2 seconds (unhealthy)", "good Up 2 seconds (healthy)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in:\n%s", want, out)
		}
	}
	l.ok("docker inspect bad --format '{{.State.Health.Status}} {{.State.Health.FailingStreak}}'", "unhealthy 2")
	l.ok("docker inspect bad --format '{{range .State.Health.Log}}{{.ExitCode}} {{.Output}}{{end}}'", "127 sh: wget: not found")
	l.ok("docker ps --filter health=healthy --format '{{.Names}}'", "app", "good")
	l.ok("docker inspect app --format '{{json .Config.Healthcheck.Test}}'", `["CMD-SHELL","wget -qO- http://localhost:8080/healthz || exit 1"]`)
}

func TestDockerNetworksAndVolumes(t *testing.T) {
	l := newLab(t)
	l.ok("docker network create appnet", "")
	l.fails("docker network create appnet", "network with name appnet already exists")
	l.ok("docker network ls", "NETWORK ID     NAME      DRIVER    SCOPE", "appnet    bridge    local")
	l.ok("docker run -d --name api --network appnet nginx:1.27")
	l.ok("docker run -d --name client --network appnet alpine:3.20 sleep 3600")
	l.ok("docker run -d --name outsider alpine:3.20 sleep 3600")
	// names resolve on a user network, not on the default bridge
	l.ok("docker exec client wget -qO- http://api", "Welcome to nginx!")
	l.ok("docker exec client nslookup api", "Server:\t\t127.0.0.11", "Name:\tapi", "Address: 172.18.0.2")
	l.fails("docker exec outsider wget -qO- http://api", "wget: bad address 'api'")
	l.ok("docker network connect appnet outsider")
	l.ok("docker exec outsider wget -qO- http://api", "Welcome to nginx!")
	l.ok("docker network inspect appnet -f '{{range .Containers}}{{.Name}} {{end}}'", "api", "client", "outsider")
	l.fails("docker network rm appnet", "has active endpoints")
	l.fails("docker network rm bridge", "pre-defined network")
	// docker cp into a container, then serve it
	l.ok("echo '<h1>mine</h1>' > index.html && docker cp index.html api:/usr/share/nginx/html/index.html", "Successfully copied 14B to api:/usr/share/nginx/html/index.html")
	l.ok("docker exec client wget -qO- http://api", "<h1>mine</h1>")
	l.ok("docker cp api:/etc/nginx/conf.d/default.conf ./default.conf && head -2 default.conf", "server {")
	// a broken config: nginx -t says where
	l.ok("sed -i 's/listen       80;/listen       80/' default.conf")
	l.ok("docker run -d --name broken -v $(pwd)/default.conf:/etc/nginx/conf.d/default.conf:ro nginx:1.27")
	l.fails("docker exec broken nginx -t", `directive "listen" is not terminated by ";" in /etc/nginx/conf.d/default.conf:2`, "test failed")
	l.fails("docker exec broken sh -c 'echo x > /etc/nginx/conf.d/default.conf'", "Read-only file system")
	// a named volume outlives its containers and starts with the image's files
	l.ok("docker volume create cache", "cache")
	l.ok("docker run --rm -v cache:/data alpine:3.20 sh -c 'echo saved > /data/f'")
	l.ok("docker run --rm -v cache:/data alpine:3.20 cat /data/f", "saved")
	l.ok("docker run -d --name site -v html:/usr/share/nginx/html nginx:1.27")
	l.ok("docker run --rm -v html:/html alpine:3.20 ls /html", "50x.html", "index.html")
	l.fails("docker volume rm html", "volume is in use")
	l.ok("docker volume inspect cache --format '{{.Mountpoint}}'", "/var/lib/docker/volumes/cache/_data")
	l.ok("docker volume ls", "DRIVER    VOLUME NAME", "local     cache")
	l.ok("docker volume rm cache", "cache")
	l.ok("docker rm -f site && docker volume prune -af", "Deleted Volumes:", "html")
	// prune asks first; -f or a y on stdin answers
	l.ok("docker stop client outsider")
	l.ok("docker container prune", "Are you sure you want to continue? [y/N]")
	l.ok("echo y | docker container prune", "Deleted Containers:")
	l.ok("echo secret | docker login registry.lab -u me --password-stdin", "Login Succeeded")
	l.ok("docker logout registry.lab", "Removing login credentials for registry.lab")
}

func TestDockerComposeEnvAndHealth(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir proj && cd proj && printf 'POSTGRES_PASSWORD=s3cret\\nAPI_PORT=8080\\n' > .env && printf 'LOG_LEVEL=debug\\n' > api.env")
	l.ok(`cat > compose.yaml <<'EOF'
services:
  web:
    image: nginx:1.27
    ports:
      - "127.0.0.1:${API_PORT:-9000}:80"
    env_file: api.env
    environment:
      DATABASE_URL: postgres://app:${POSTGRES_PASSWORD}@db:5432/app
    depends_on:
      db:
        condition: service_healthy
      cache:
        condition: service_started
  db:
    image: postgres:16
    environment:
      - POSTGRES_PASSWORD=${POSTGRES_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres"]
      interval: 5s
      retries: 5
  cache:
    image: redis:7-alpine
volumes:
  pgdata:
EOF`)
	l.ok("docker compose config", "name: proj", "DATABASE_URL: postgres://app:s3cret@db:5432/app", "LOG_LEVEL: debug", "published: \"8080\"", "condition: service_healthy", "name: proj_pgdata")
	if out := l.ok("docker compose config --services"); out != "cache\ndb\nweb\n" && out != "db\ncache\nweb\n" {
		t.Fatalf("dependencies come first: %q", out)
	}
	r := l.run("docker compose up -d")
	if r.Status != 0 || !strings.Contains(r.Stderr, "Container proj-db-1     Healthy") || !strings.Contains(r.Stderr, "Network proj_default") {
		t.Fatalf("up waits for the healthy database: %+v", r)
	}
	l.ok("docker compose ps", "proj-db-1", "(healthy)", "127.0.0.1:8080->80/tcp", "SERVICE")
	l.ok("docker compose logs db", "db-1     | PostgreSQL init process complete")
	l.ok("docker compose exec cache redis-cli SET greeting hello", "OK")
	l.ok("docker compose exec cache redis-cli GET greeting", "hello")
	l.ok("docker compose exec web sh -c 'echo $DATABASE_URL $LOG_LEVEL'", "postgres://app:s3cret@db:5432/app debug")
	l.ok("docker compose exec web curl -s http://cache:6379 || true")
	l.ok("docker compose run --rm cache echo one-off", "one-off")
	l.ok("curl -s http://localhost:8080/", "Welcome to nginx!")
	l.ok("docker compose ls", "proj", "running(3)")
	// an unchanged service keeps running; a changed one is recreated
	if r := l.run("sed -i 's/redis:7-alpine/redis:8-alpine/' compose.yaml && docker compose up -d"); !strings.Contains(r.Stderr, "proj-cache-1  Recreated") || !strings.Contains(r.Stderr, "proj-db-1     Running") {
		t.Fatalf("%+v", r)
	}
	if r := l.run("docker compose down -v"); !strings.Contains(r.Stderr, "✔ Volume proj_pgdata ") {
		t.Fatalf("%+v", r)
	}
	l.ok("docker ps -a -q | wc -l", "0")
	// the mistakes compose reports
	l.ok("printf 'services:\\n  web:\\n    image: nginx\\n    depends_on:\\n      cache:\\n        condition: service_healthy\\n  cache:\\n    image: redis\\n' > nohc.yaml")
	l.fails("docker compose -f nohc.yaml up -d", "dependency failed to start: container proj-cache-1 has no healthcheck configured")
	l.ok("printf 'services:\\n  a:\\n    image: nginx\\n    depends_on: [b]\\n  b:\\n    image: redis\\n    depends_on: [a]\\n' > cycle.yaml")
	l.fails("docker compose -f cycle.yaml config", "dependency cycle detected")
	l.ok("printf 'services:\\n  web:\\n    image: nginx:${TAG:?set TAG}\\n' > req.yaml")
	l.fails("docker compose -f req.yaml config", "required variable TAG is missing a value: set TAG")
	l.ok("TAG=1.27 docker compose -f req.yaml config", "image: nginx:1.27")
}

func TestContainerScriptPipes(t *testing.T) {
	box := &containerBox{image: "alpine:3.20", hostname: "abc123", env: map[string]string{"MODE": "prod"}, files: map[string]string{}}
	box.write = func(p, data string) error { box.files[p] = data; return nil }
	for _, c := range []struct{ script, want string }{
		{`echo "$MODE on $(hostname)"`, "prod on abc123\n"},
		{`env | grep -c MODE`, "1\n"},
		{`printf 'b\na\nb\n' | sort | uniq -c | head -1`, "      1 a\n"},
		{`for i in 1 2 3; do echo $i; done | wc -l`, "3\n"},
		{`X=5; echo ${X:-none} ${Y:-none}`, "5 none\n"},
		{`false || echo recovered && echo chained`, "recovered\nchained\n"},
		{`echo saved > /tmp/f; cat /tmp/f`, "saved\n"},
		{`if [ -f /etc/alpine-release ]; then echo alpine; else echo other; fi`, "alpine\n"},
		{`cat /etc/os-release | grep ^ID=`, "ID=alpine\n"},
		{`echo hidden > /dev/null; echo shown 2>&1`, "shown\n"},
		{`grep PRETTY /etc/os-release`, "PRETTY_NAME=\"Alpine Linux v3.20\"\n"},
	} {
		if r := box.script(c.script, ""); r.out != c.want {
			t.Fatalf("%s\nwant %q\ngot %q (err %q, status %d)", c.script, c.want, r.out, r.err, r.status)
		}
	}
	if r := box.script("echo before; exit 4; echo after", ""); r.status != 4 || r.out != "before\n" {
		t.Fatalf("exit stops the script: %+v", r)
	}
	if r := box.script("nosuch", ""); r.status != 127 || !strings.Contains(r.err, "nosuch: not found") {
		t.Fatalf("unknown command: %+v", r)
	}
	// the free-standing helpers the cluster's kubectl exec can share
	ran := []string{}
	r := containerScript("A=1; echo $A | tr 1 2; ls /x && echo no", map[string]string{}, func(argv []string, stdin string) outcome {
		ran = append(ran, argv[0])
		if o, ok := containerFilter(argv, stdin); ok {
			return o
		}
		return outcome{err: argv[0] + ": failed\n", status: 1}
	})
	if r.out != "2\n" || r.status != 1 || strings.Join(ran, ",") != "tr,ls" {
		t.Fatalf("%+v %v", r, ran)
	}
	if o, ok := imageCommand("redis:7", []string{"redis-cli", "PING"}); !ok || o.out != "PONG\n" {
		t.Fatalf("%+v", o)
	}
	if o, ok := imageCommand("postgres:16", []string{"psql", "--version"}); !ok || o.out != "psql (PostgreSQL) 16.6\n" {
		t.Fatalf("%+v", o)
	}
	if _, ok := imageCommand("alpine:3.20", []string{"nginx", "-v"}); ok {
		t.Fatal("alpine has no nginx")
	}
}
