// Contrast for go.semantics.079: Add inside the new goroutine is not ordered
// before Wait, so Wait may return early. go vet's waitgroup check reports it.
package main

import (
	"fmt"
	"sync"
)

func main() {
	results := make([]int, 3)
	var wg sync.WaitGroup
	for i := range 3 {
		go func() {
			wg.Add(1)
			defer wg.Done()
			results[i] = i * i
		}()
	}
	wg.Wait() // may see a zero counter and return before any Add
	fmt.Println(results)
}
