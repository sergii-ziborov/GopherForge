// Contrast for go.semantics.083: atomic.Int64.Add makes each increment one
// indivisible operation, so the total is always 2000.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	var counter atomic.Int64
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 1000 {
				counter.Add(1)
			}
		})
	}
	wg.Wait()
	fmt.Println(counter.Load())
}
