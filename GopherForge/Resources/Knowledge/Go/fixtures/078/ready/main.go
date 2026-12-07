// Contrast for go.semantics.078: when a value is already waiting, the receive
// case is ready and select takes it instead of default.
package main

import "fmt"

func main() {
	ch := make(chan int, 1)
	ch <- 5
	select {
	case v := <-ch:
		fmt.Println("got", v)
	default:
		fmt.Println("default")
	}
}
