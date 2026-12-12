package main

import (
	"strings"
	"testing"
)

var distrolessUnsuffixed = []string{"gcr.io/distroless/static", "gcr.io/distroless/base", "gcr.io/distroless/static:nonroot", "gcr.io/distroless/base:latest"}

func TestDistrolessUnsuffixedDocker(t *testing.T) {
	for _, base := range distrolessUnsuffixed {
		t.Run(base, func(t *testing.T) {
			l := newLab(t)
			l.ok("mkdir proj && cd proj && printf 'module x\\n' > go.mod && printf 'package main\\n' > main.go && printf 'FROM golang:1.27 AS b\\nCOPY . .\\nRUN go build -o /out/api .\\nFROM " + base + "\\nCOPY --from=b /out/api /api\\nENTRYPOINT [\"/api\"]\\n' > Dockerfile")
			l.ok("docker build -t app:1 .", "naming to docker.io/library/app:1")
			l.ok("docker pull " + base)
			l.ok("docker run --rm " + base)
		})
	}
	newLab(t).fails("docker pull gcr.io/distroless/nonexistent")
}

func TestDistrolessUnsuffixedKubectl(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	for i, base := range distrolessUnsuffixed {
		l.ok("kubectl run d"+string(rune('a'+i))+" --image="+base+" --restart=Never", "created")
	}
	l.ok("sleep 5")
	if out := l.ok("kubectl get pods"); strings.Contains(out, "Err") || strings.Contains(out, "BackOff") {
		t.Fatalf("a distroless pod did not pull:\n%s", out)
	}
}
