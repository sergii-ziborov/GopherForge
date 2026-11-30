package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestTry runs a transcript file through the emulator, prompt by prompt, and
// prints what each prompt shows. Lines starting with "$ " begin a prompt;
// following lines belong to it (heredocs). A prompt ending in " #!fail" is
// expected to fail; any other failing prompt fails the run.
//
//	TRY_FILE=path/to/script.txt go test -run TestTry -count=1 .
func TestTry(t *testing.T) {
	file := os.Getenv("TRY_FILE")
	if file == "" {
		t.Skip("set TRY_FILE")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []string
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if strings.HasPrefix(line, "$ ") {
			prompts = append(prompts, strings.TrimPrefix(line, "$ "))
		} else if len(prompts) > 0 {
			prompts[len(prompts)-1] += "\n" + line
		}
	}
	l := newLab(t)
	failed := 0
	for _, p := range prompts {
		expectFail := strings.HasSuffix(strings.TrimSpace(strings.SplitN(p, "\n", 2)[0]), "#!fail")
		source := strings.Replace(p, " #!fail", "", 1)
		r := l.run(source)
		fmt.Printf("$ %s\n%s%s", source, r.Stdout, r.Stderr)
		if (r.Status != 0) != expectFail {
			failed++
			fmt.Printf("!!! UNEXPECTED STATUS %d (expected failure: %v)\n", r.Status, expectFail)
		}
		fmt.Println()
	}
	if failed > 0 {
		t.Fatalf("%d prompt(s) had an unexpected status", failed)
	}
}
