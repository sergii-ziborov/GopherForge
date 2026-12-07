// Contrast for go.semantics.088: one goroutine reads while another writes the
// same map, with no synchronization. That is a data race.
package main

import (
	"fmt"
	"sync"
)

func main() {
	prices := map[string]int{"tea": 3}
	tea := 0
	var wg sync.WaitGroup
	wg.Go(func() { tea = prices["tea"] })
	wg.Go(func() { prices["cake"] = 5 })
	wg.Wait()
	fmt.Println(tea)
}
