// go.semantics.132 — t.Context() (Go 1.24+) is canceled after the test function returns, just before Cleanup functions run.
// This program drives the testing package through testing.Benchmark; B.Context has the same contract as T.Context.
package main

import (
	"flag"
	"fmt"
	"testing"
)

func main() {
	testing.Init()
	flag.Set("test.benchtime", "1x") // run the function once, like a test

	testing.Benchmark(func(t *testing.B) {
		ctx := t.Context()
		t.Cleanup(func() {
			fmt.Println("cleanup:", ctx.Err())
		})
		defer func() {
			fmt.Println("defer:", ctx.Err())
		}()
	})
}
