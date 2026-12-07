// T09 variant — two workers use atomic Add, and Wait orders both before the read: every run prints 2.
// The Load-then-Store lost update is described in the trace model only; no fixture forces it.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	var n atomic.Int64
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			n.Add(1)
		})
	}
	wg.Wait()
	fmt.Println(n.Load())
}
