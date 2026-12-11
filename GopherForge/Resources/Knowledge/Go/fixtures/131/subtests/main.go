// go.semantics.131 contrast — with t.Run per case, FailNow ends only that subtest; the loop goes on to the next case.
package main

import (
	"flag"
	"fmt"
	"testing"
)

func Double(n int) int {
	if n == 2 {
		return 5
	}
	return n * 2
}

var tests = []struct{ in, want int }{{1, 2}, {2, 4}, {3, 6}}

func main() {
	testing.Init()
	flag.Set("test.benchtime", "1x")

	testing.Benchmark(func(t *testing.B) {
		for _, tc := range tests {
			ok := t.Run(fmt.Sprint(tc.in), func(t *testing.B) {
				fmt.Println("checking", tc.in)
				if got := Double(tc.in); got != tc.want {
					t.FailNow()
				}
			})
			fmt.Println("case", tc.in, "passed:", ok)
		}
	})
}
