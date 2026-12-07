// Contrast for go.semantics.071: a closed channel, unlike a nil one, is always
// ready to receive and yields the zero value at once.
package main

import "fmt"

func main() {
	ch := make(chan int)
	close(ch)
	select {
	case v, ok := <-ch:
		fmt.Println("received", v, ok)
	default:
		fmt.Println("default: not ready")
	}
}
