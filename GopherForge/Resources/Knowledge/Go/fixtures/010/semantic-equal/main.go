// Fix for go.semantics.010: compare the meaning explicitly.
package main

import (
	"fmt"
	"slices"
)

type S struct {
	Data []int
}

func (s S) Equal(o S) bool { return slices.Equal(s.Data, o.Data) }

func main() {
	a, b := S{}, S{}
	fmt.Println(a.Equal(b))
}
