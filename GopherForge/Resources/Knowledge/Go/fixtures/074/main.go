// go.semantics.074 — receiving from a closed channel is allowed; closing it again panics.
package main

import "fmt"

func main() {
	ch := make(chan int)
	close(ch)
	v, ok := <-ch
	fmt.Println(v, ok)
	close(ch)
}
