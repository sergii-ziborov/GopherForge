// go.semantics.120 — closing a channel releases every receiver; one send releases one.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	start := make(chan struct{})
	var passed atomic.Int32
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			<-start
			passed.Add(1)
		})
	}
	close(start)
	wg.Wait()
	fmt.Println(passed.Load())
}
