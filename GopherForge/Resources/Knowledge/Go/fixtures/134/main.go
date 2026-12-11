// go.semantics.134 — parallel subtests resume only after the loop that started them has finished.
// Since Go 1.22 each iteration has its own tc, so each subtest still sees its own case; with go 1.21 they all saw the last one.
// Goroutines released after the loop stand in for t.Parallel subtests, which wait for the parent test to return.
package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

func main() {
	tests := []struct{ name string }{{"a"}, {"b"}, {"c"}}
	release := make(chan struct{})
	var mu sync.Mutex
	var wg sync.WaitGroup
	var seen []string
	for _, tc := range tests {
		wg.Add(1)
		go func() { // t.Run(tc.name, func(t *testing.T) { t.Parallel(); ... })
			defer wg.Done()
			<-release // t.Parallel: wait until the parent's loop is done
			mu.Lock()
			seen = append(seen, tc.name)
			mu.Unlock()
		}()
	}
	fmt.Println("loop done")
	close(release)
	wg.Wait()
	sort.Strings(seen)
	fmt.Println(strings.Join(seen, " "))
}
