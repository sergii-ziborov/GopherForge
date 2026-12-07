// Contrast for go.semantics.082: closing a channel after the write, and
// receiving before the read, orders the write before the read.
package main

import "fmt"

func main() {
	var x int
	done := make(chan struct{})
	go func() {
		x = 42
		close(done)
	}()
	<-done
	fmt.Println(x)
}
