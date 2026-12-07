// Contrast for go.semantics.073: the sender closes only after its last send,
// and the receiver still drains the buffered value.
package main

import "fmt"

func main() {
	ch := make(chan int, 1)
	ch <- 1
	close(ch)
	for v := range ch {
		fmt.Println(v)
	}
}
