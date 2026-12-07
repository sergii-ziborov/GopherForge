// T08 variant — b is full, so only <-a can proceed; next() is still evaluated when select starts.
package main

import "fmt"

func main() {
	a := make(chan int, 1)
	b := make(chan int, 1)
	a <- 1
	b <- 0
	calls := 0
	next := func() int { calls++; return 2 }
	select {
	case v := <-a:
		fmt.Println("received", v)
	case b <- next():
		fmt.Println("sent", <-b)
	}
	fmt.Println("calls:", calls)
}
