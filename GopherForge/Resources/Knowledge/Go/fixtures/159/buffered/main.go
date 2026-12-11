// go.semantics.159 contrast — one buffer slot per sender lets every goroutine finish its send and exit.
package main

import (
	"fmt"
	"runtime"
	"time"
)

func fetch(u string) string { return "body of " + u }

func first(urls []string) string {
	ch := make(chan string, len(urls))
	for _, u := range urls {
		go func() { ch <- fetch(u) }()
	}
	return <-ch
}

func main() {
	first([]string{"a", "b", "c"})
	time.Sleep(20 * time.Millisecond)
	fmt.Println(runtime.NumGoroutine())
}
