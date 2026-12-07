// go.semantics.087 — sync.Pool.Get may return the item you Put or a fresh one; correct code works with both.
package main

import (
	"bytes"
	"fmt"
	"sync"
)

func main() {
	pool := sync.Pool{New: func() any { return new(bytes.Buffer) }}

	b := pool.Get().(*bytes.Buffer)
	b.WriteString("old data")
	pool.Put(b)

	got := pool.Get().(*bytes.Buffer)
	// Both outcomes are allowed: the same buffer (still holding "old data")
	// or a fresh, empty one from New. Only that much is guaranteed.
	fmt.Println("reused or fresh:", got == b || got.Len() == 0)

	got.Reset() // so this code is correct either way
	got.WriteString("new")
	fmt.Println(got.String())
}
