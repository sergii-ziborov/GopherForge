// go.semantics.153 — sync.Mutex is not reentrant: locking it twice in one goroutine blocks forever, and a deadlock is a fatal error, not a panic.
package main

import (
	"fmt"
	"sync"
)

func main() {
	var mu sync.Mutex
	defer func() {
		fmt.Println("recovered:", recover())
	}()

	mu.Lock()
	mu.Lock() // waits for itself
	fmt.Println("unreachable")
}
