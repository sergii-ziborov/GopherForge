// go.semantics.111 (contrast) — a separate goroutine waits and closes; main drains.
package main

import (
	"fmt"
	"sync"
)

func main() {
	jobs := make(chan int, 3)
	results := make(chan int)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for j := range jobs {
				results <- j * j
			}
		})
	}
	for j := 1; j <= 3; j++ {
		jobs <- j
	}
	close(jobs)
	go func() {
		wg.Wait()
		close(results)
	}()
	sum := 0
	for r := range results {
		sum += r
	}
	fmt.Println(sum)
}
