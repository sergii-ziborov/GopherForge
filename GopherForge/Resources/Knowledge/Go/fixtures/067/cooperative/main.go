// Contrast for go.semantics.067: a worker that checks ctx stops at its next
// checkpoint. Cancelling before it starts keeps this output deterministic.
package main

import (
	"context"
	"fmt"
)

func work(ctx context.Context, out chan<- int) {
	defer close(out)
	for i := 1; i <= 3; i++ {
		if ctx.Err() != nil {
			return
		}
		out <- i
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := make(chan int)
	go work(ctx, out)
	n := 0
	for range out {
		n++
	}
	fmt.Println("values after cancel:", n, ctx.Err())
}
