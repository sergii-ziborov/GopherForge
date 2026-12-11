// go.semantics.113 — fan-out goroutines may write distinct slice elements; Wait publishes them.
package main

import (
	"fmt"
	"sync"
)

func main() {
	in := []int{1, 2, 3, 4}
	out := make([]int, len(in))
	var wg sync.WaitGroup
	for i, v := range in {
		wg.Go(func() {
			out[i] = v * v
		})
	}
	wg.Wait()
	fmt.Println(out)
}
