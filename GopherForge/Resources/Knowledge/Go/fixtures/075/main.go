// go.semantics.075 — range over a channel ends only after close; an open, empty channel keeps it waiting.
package main

import "fmt"

func main() {
	ch := make(chan int)
	done := make(chan int)
	go func() {
		n := 0
		for range ch {
			n++
		}
		done <- n // reached only after ch is closed and drained
	}()

	ch <- 1
	ch <- 2 // unbuffered: the loop has received both values

	select {
	case <-done:
		fmt.Println("loop finished while ch was open")
	default:
		fmt.Println("open and empty: loop still waiting")
	}

	close(ch)
	fmt.Println("closed: loop finished after", <-done, "values")
}
