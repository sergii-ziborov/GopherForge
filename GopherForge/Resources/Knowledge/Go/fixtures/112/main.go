// go.semantics.112 — one goroutine per stage and FIFO channels keep a pipeline in order.
package main

import "fmt"

func gen(nums ...int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for _, n := range nums {
			out <- n
		}
	}()
	return out
}

func sq(in <-chan int) <-chan int {
	out := make(chan int)
	go func() {
		defer close(out)
		for n := range in {
			out <- n * n
		}
	}()
	return out
}

func main() {
	var got []int
	for v := range sq(sq(gen(1, 2, 3))) {
		got = append(got, v)
	}
	fmt.Println(got)
}
