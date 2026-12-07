// Wrong on purpose, for go.semantics.069: cancel runs only on the error path,
// so a successful fetch leaves the context and its timer alive. go vet's
// lostcancel check reports it.
package main

import (
	"context"
	"fmt"
	"time"
)

func fetch(ctx context.Context) (string, error) {
	return "ok", ctx.Err()
}

func load() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	result, err := fetch(ctx)
	if err != nil {
		cancel()
		return "", err
	}
	return result, nil
}

func main() {
	fmt.Println(load())
}
