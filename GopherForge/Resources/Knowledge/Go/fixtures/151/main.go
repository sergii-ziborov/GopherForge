// go.semantics.151 — since Go 1.14 the scheduler preempts a goroutine asynchronously, so a tight loop cannot starve main even with GOMAXPROCS(1).
package main

import (
	"fmt"
	"runtime"
	"time"
)

func main() {
	runtime.GOMAXPROCS(1) // one P: only one goroutine executes Go code at a time

	go func() {
		for {
			// no function calls, no channel operations: nothing yields voluntarily
		}
	}()

	time.Sleep(10 * time.Millisecond)
	fmt.Println("main woke up")
}
