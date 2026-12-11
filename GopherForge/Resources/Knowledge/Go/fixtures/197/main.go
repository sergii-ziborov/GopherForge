// go.semantics.197 — field order changes struct padding: the same fields take 24 or 16 bytes on a 64-bit platform.
package main

import (
	"fmt"
	"unsafe"
)

type Loose struct {
	a bool
	b int64
	c bool
}

type Tight struct {
	b int64
	a bool
	c bool
}

func main() {
	fmt.Println(unsafe.Sizeof(Loose{}), unsafe.Sizeof(Tight{}))
}
