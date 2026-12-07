// go.semantics.072 — close keeps buffered values; once drained, receives yield zero and false.
package main

import "fmt"

func main() {
	ch := make(chan int, 1)
	ch <- 7
	close(ch)
	a, ok1 := <-ch
	b, ok2 := <-ch
	fmt.Println(a, ok1, b, ok2)
}
