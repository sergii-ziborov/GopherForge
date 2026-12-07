// go.semantics.081 — a send is synchronized before the matching receive completes, so the earlier write is visible.
package main

import "fmt"

func main() {
	var x int
	done := make(chan bool)
	go func() {
		x = 42 // sequenced before the send
		done <- true
	}()
	<-done // the send is synchronized before this receive completes
	fmt.Println(x)
}
