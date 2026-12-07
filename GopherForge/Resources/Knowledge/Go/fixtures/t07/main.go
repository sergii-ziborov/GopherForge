// T07 — close keeps buffered values; receives drain them, then return the zero value and false, and range ends.
package main

import "fmt"

func main() {
	ch := make(chan int, 2)
	ch <- 7
	ch <- 8
	close(ch)
	a, ok1 := <-ch
	for v := range ch {
		fmt.Println("range:", v)
	}
	b, ok2 := <-ch
	fmt.Println(a, ok1, b, ok2)
}
