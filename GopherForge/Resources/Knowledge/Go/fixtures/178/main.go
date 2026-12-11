// go.semantics.178 — since Go 1.23 an unreferenced, unstopped Ticker can be garbage collected.
package main

import (
	"fmt"
	"runtime"
	"time"
)

// start creates a Ticker, waits for one tick and returns without
// calling Stop. The cleanup runs only once t has been collected.
func start(done chan<- string) {
	t := time.NewTicker(time.Millisecond)
	<-t.C
	runtime.AddCleanup(t, func(s string) { done <- s }, "collected")
}

func main() {
	done := make(chan string, 1)
	start(done)
	for range 20 {
		runtime.GC()
		select {
		case s := <-done:
			fmt.Println("unstopped ticker", s)
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	fmt.Println("ticker still alive")
}
