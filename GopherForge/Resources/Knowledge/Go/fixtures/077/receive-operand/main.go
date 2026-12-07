// Contrast for go.semantics.077: a receive case's channel expression is also
// evaluated on entry, in source order with the send value, before default runs.
package main

import "fmt"

func value() int {
	fmt.Println("value() evaluated")
	return 1
}

func source() chan int {
	fmt.Println("source() evaluated")
	return nil
}

func main() {
	out := make(chan int) // unbuffered, and nobody receives
	select {
	case out <- value():
		fmt.Println("sent")
	case v := <-source():
		fmt.Println("received", v)
	default:
		fmt.Println("default chosen")
	}
}
