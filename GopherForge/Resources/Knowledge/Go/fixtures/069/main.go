// go.semantics.069 — call the CancelFunc even when the work succeeds.
package main

import (
	"context"
	"fmt"
	"time"
)

func fetch(ctx context.Context) (string, error) {
	return "ok", ctx.Err() // finishes at once
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel() // later calls do nothing, so this is always safe

	result, err := fetch(ctx)
	fmt.Println(result, err)
	// The work is done, but the context still holds a one-hour timer.
	fmt.Println("still live:", ctx.Err() == nil)

	cancel() // release it now
	fmt.Println("after cancel:", ctx.Err())
}
