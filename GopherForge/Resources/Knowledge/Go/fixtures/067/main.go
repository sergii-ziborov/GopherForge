// go.semantics.067 — cancel() only signals; a goroutine that never checks ctx keeps going.
package main

import (
	"context"
	"fmt"
)

func work(ctx context.Context, out chan<- int) {
	for i := 1; i <= 3; i++ {
		out <- i
	}
	close(out)
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan int)
	go work(ctx, out)
	cancel()
	for v := range out {
		fmt.Print(v)
	}
	fmt.Println()
}
