// go.semantics.097 — io.LimitReader(r, n) cannot tell an n-byte input from a longer one; read n+1 to detect overflow.
package main

import (
	"fmt"
	"io"
	"strings"
)

const limit = 5

// truncating reads through LimitReader(r, limit): longer input is cut silently.
func truncating(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, limit))
}

// bounded reads one extra byte so that it can tell "exactly limit" from "more".
func bounded(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return data, nil
}

func main() {
	for _, in := range []string{"hello", "hello, world"} {
		data, err := truncating(strings.NewReader(in))
		fmt.Printf("LimitReader(r, n) on %q: %q, %v\n", in, data, err)
	}
	for _, in := range []string{"hello", "hello, world"} {
		data, err := bounded(strings.NewReader(in))
		fmt.Printf("read n+1 on %q: %q, %v\n", in, data, err)
	}
}
