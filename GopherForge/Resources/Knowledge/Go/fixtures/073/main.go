// go.semantics.073 — a send on a closed channel panics, even when the buffer has room.
package main

import "fmt"

func main() {
	ch := make(chan int, 1)
	close(ch)
	ch <- 1
	fmt.Println("sent")
}
