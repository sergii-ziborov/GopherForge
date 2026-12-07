// T07 variant — receiving after close is fine; sending on a closed channel panics even with a free buffer slot.
package main

import "fmt"

func main() {
	ch := make(chan int, 1)
	ch <- 5
	close(ch)
	v, ok := <-ch
	fmt.Println(v, ok)
	ch <- 6
}
