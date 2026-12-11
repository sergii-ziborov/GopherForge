// go.semantics.117 — losers of a first-result race block forever on an unbuffered channel (3, or 4 while the winner exits).
package main

import (
	"fmt"
	"runtime"
)

func first() int {
	ch := make(chan int)
	for i := range 3 {
		go func() { ch <- i }()
	}
	return <-ch
}

func main() {
	first()
	fmt.Println(runtime.NumGoroutine())
}
