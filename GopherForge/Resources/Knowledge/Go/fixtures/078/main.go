// go.semantics.078 — with no ready case, select runs default at once instead of blocking.
package main

import "fmt"

func main() {
	ch := make(chan int) // open, unbuffered, no sender
	select {
	case v := <-ch:
		fmt.Println("got", v)
	default:
		fmt.Println("default")
	}
}
