// go.semantics.077 — select evaluates send values on entry, before choosing a case, even when default runs.
package main

import "fmt"

func f() int {
	fmt.Println("f called")
	return 1
}

func main() {
	ch := make(chan int) // unbuffered, and nobody receives
	select {
	case ch <- f():
		fmt.Println("sent")
	default:
		fmt.Println("default")
	}
}
