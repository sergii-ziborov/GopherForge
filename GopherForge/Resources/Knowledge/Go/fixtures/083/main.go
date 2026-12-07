// go.semantics.083 — unsynchronized counter++ in two goroutines is a data race; no total is guaranteed.
package main

import (
	"fmt"
	"sync"
)

func main() {
	var counter int
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 1000 {
				counter++ // read, add, write: neither atomic nor synchronized
			}
		})
	}
	wg.Wait()
	fmt.Println(counter) // may print 2000; that does not make it correct
}
