// go.semantics.079 — register WaitGroup work before Wait can run: Add before go, or WaitGroup.Go.
package main

import (
	"fmt"
	"sync"
)

func main() {
	results := make([]int, 3)

	var wg sync.WaitGroup
	for i := range 3 {
		wg.Add(1) // counted before the goroutine exists, so Wait cannot miss it
		go func() {
			defer wg.Done()
			results[i] = i * i
		}()
	}
	wg.Wait()
	fmt.Println("Add before go:", results)

	var group sync.WaitGroup
	for i := range 3 {
		group.Go(func() { results[i] = i * 10 }) // Go 1.25+: registers and starts in one call
	}
	group.Wait()
	fmt.Println("WaitGroup.Go:", results)
}
