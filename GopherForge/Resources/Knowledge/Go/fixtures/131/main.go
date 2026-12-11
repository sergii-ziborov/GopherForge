// go.semantics.131 — t.Fatalf is Errorf plus FailNow, and FailNow ends the whole test function: later table cases never run.
// A plain program cannot get a *testing.T, so this one drives the testing package through testing.Benchmark:
// *testing.B shares Fail, FailNow, Run and Cleanup with *testing.T. FailNow is the part of Fatalf that stops the test.
package main

import (
	"flag"
	"fmt"
	"testing"
)

func Double(n int) int {
	if n == 2 {
		return 5 // the bug the table should catch
	}
	return n * 2
}

var tests = []struct{ in, want int }{{1, 2}, {2, 4}, {3, 6}}

func main() {
	testing.Init()
	flag.Set("test.benchtime", "1x") // run each function once, like a test

	testing.Benchmark(func(t *testing.B) {
		for _, tc := range tests {
			fmt.Println("checking", tc.in)
			if got := Double(tc.in); got != tc.want {
				t.FailNow() // what t.Fatalf does after logging
			}
		}
	})
}
