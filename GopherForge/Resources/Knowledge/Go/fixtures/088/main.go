// go.semantics.088 — goroutines may read one map concurrently when nobody writes it after it is shared.
package main

import (
	"fmt"
	"sync"
)

func main() {
	prices := map[string]int{"tea": 3, "cake": 5} // built before any goroutine starts

	totals := make([]int, 4)
	var wg sync.WaitGroup
	for i := range totals {
		wg.Go(func() { // starting the goroutine orders the map writes above before its reads
			totals[i] = prices["tea"] + prices["cake"]
		})
	}
	wg.Wait()
	fmt.Println(totals)
}
