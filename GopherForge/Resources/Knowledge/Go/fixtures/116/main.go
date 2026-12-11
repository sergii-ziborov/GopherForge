// go.semantics.116 — the receive-only direction forbids close: closing belongs to the sender.
package main

import "fmt"

func consume(in <-chan int) {
	for v := range in {
		fmt.Println(v)
	}
	close(in)
}

func main() {
	ch := make(chan int, 1)
	ch <- 1
	close(ch)
	consume(ch)
}
