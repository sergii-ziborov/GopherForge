// go.semantics.159 — goroutines blocked on a send nobody will receive never exit; runtime.NumGoroutine shows the leak.
package main

import (
	"fmt"
	"runtime"
	"time"
)

func fetch(u string) string { return "body of " + u }

func first(urls []string) string {
	ch := make(chan string) // unbuffered: losers block forever
	for _, u := range urls {
		go func() { ch <- fetch(u) }()
	}
	return <-ch
}

func main() {
	first([]string{"a", "b", "c"})
	time.Sleep(20 * time.Millisecond) // let the winner finish exiting
	fmt.Println(runtime.NumGoroutine())
}
