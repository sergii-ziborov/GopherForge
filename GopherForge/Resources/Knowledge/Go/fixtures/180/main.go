// go.semantics.180 — time.After inside a select loop starts a new timer each iteration, so it measures idle time, not total time.
package main

import (
	"fmt"
	"time"
)

// produce sends 5 values, 40 ms apart, and then goes quiet.
func produce(msgs chan<- int) {
	for i := range 5 {
		time.Sleep(40 * time.Millisecond)
		msgs <- i
	}
}

func main() {
	msgs := make(chan int)
	go produce(msgs)
	n := 0
	for {
		select {
		case <-msgs:
			n++
		case <-time.After(100 * time.Millisecond):
			fmt.Println("timeout after", n)
			return
		}
	}
}
