package main

import "testing"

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
	l.ok("docker build -t go-api:dev api", "naming to docker.io/go-api:dev", "[build 1/6] FROM golang:1.27")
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
