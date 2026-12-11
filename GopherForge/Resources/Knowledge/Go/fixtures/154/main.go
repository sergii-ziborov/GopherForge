// go.semantics.154 — concurrent map writes are detected by the runtime as a fatal error; a deferred recover does not stop it.
package main

import (
	"fmt"
	"sync"
)

func main() {
	m := map[int]int{}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			defer func() { recover() }() // does not help
			for i := range 1_000_000 {
				m[i] = i
			}
		})
	}
	wg.Wait()
	fmt.Println(len(m))
}
