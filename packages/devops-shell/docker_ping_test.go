package main

import (
	"strings"
	"testing"
)

func TestDockerPingCount(t *testing.T) {
	l := newLab(t)
	l.ok("docker network create appnet && docker run -d --name cache --network appnet redis:7")
	for source, want := range map[string]int{
		"docker run --rm --network appnet busybox ping -c1 cache":         1,
		"docker run --rm --network appnet busybox ping -c 2 cache":        2,
		"docker run --rm --network appnet busybox ping -W 1 -c 3 cache":   3,
		"docker run --rm --network appnet busybox sh -c 'ping -c1 cache'": 1,
		"docker run --rm --network appnet busybox ping cache":             4,
	} {
		out := l.ok(source, "PING cache (")
		if got := strings.Count(out, "64 bytes from"); got != want {
			t.Fatalf("%s: %d packets, want %d\n%s", source, got, want, out)
		}
		if !strings.Contains(out, "transmitted, ") {
			t.Fatalf("%s: no statistics\n%s", source, out)
		}
	}
}
