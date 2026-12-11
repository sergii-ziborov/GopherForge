// go.semantics.133 — deferred calls run when the test function returns; Cleanup functions run after that, last registered first.
// A subtest's cleanups run when that subtest finishes, inside t.Run.
// This program drives the testing package through testing.Benchmark; B and T share the same Cleanup and Run code.
package main

import (
	"flag"
	"fmt"
	"testing"
)

func main() {
	testing.Init()
	flag.Set("test.benchtime", "1x") // run each function once, like a test

	testing.Benchmark(func(t *testing.B) {
		t.Cleanup(func() { fmt.Println("cleanup 1") })
		t.Cleanup(func() { fmt.Println("cleanup 2") })
		defer fmt.Println("defer")
		t.Run("sub", func(t *testing.B) {
			t.Cleanup(func() { fmt.Println("sub cleanup") })
		})
		fmt.Println("body")
	})
}
