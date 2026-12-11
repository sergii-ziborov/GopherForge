// go.semantics.135 — t.Error is Log plus Fail and the test goes on; t.Fatal is Log plus FailNow, which calls runtime.Goexit:
// the rest of the function is skipped, but its deferred calls (and Cleanup functions) still run.
// This program drives the testing package through testing.Benchmark, using the Fail and FailNow halves of Error and Fatal.
package main

import (
	"fmt"
	"testing"
)

func main() {
	testing.Benchmark(func(t *testing.B) {
		defer fmt.Println("deferred")
		t.Fail() // t.Error("first") without the log line
		fmt.Println("after Error")
		t.FailNow() // t.Fatal("second") without the log line
		fmt.Println("after Fatal")
	})
}
