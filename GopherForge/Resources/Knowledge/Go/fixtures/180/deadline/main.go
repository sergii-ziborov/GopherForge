// go.semantics.180 — one deadline created before the loop bounds the total time.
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
	deadline := time.After(100 * time.Millisecond)
	for {
		select {
		case <-msgs:
			n++
		case <-deadline:
			fmt.Println("timeout after fewer than 5:", n < 5)
			return
		}
	}
}
