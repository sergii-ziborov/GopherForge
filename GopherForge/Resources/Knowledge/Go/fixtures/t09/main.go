// T09 — the worker's write happens before main's read: x = 42 precedes the send, and the send is synchronized before the receive completes.
package main

import "fmt"

func main() {
	var x int
	done := make(chan bool)
	go func() {
		x = 42
		done <- true
	}()
	<-done
	fmt.Println(x)
}
