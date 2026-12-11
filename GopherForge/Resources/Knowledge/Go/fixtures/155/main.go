// go.semantics.155 — runtime.Goexit ends only the calling goroutine, runs its deferred calls, and is not a panic: recover returns nil.
package main

import (
	"fmt"
	"runtime"
	"sync"
)

func main() {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() { fmt.Println("recover:", recover()) }()
		runtime.Goexit()
		fmt.Println("after Goexit")
	}()
	wg.Wait()
	fmt.Println("main continues")
}
