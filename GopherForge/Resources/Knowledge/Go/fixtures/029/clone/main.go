// Fix for go.semantics.029: maps.Clone (Go 1.21+) makes an independent, shallow copy.
package main

import (
	"fmt"
	"maps"
)

func main() {
	m := map[string]int{"a": 1}
	n := maps.Clone(m)
	n["a"] = 2
	fmt.Println(m["a"])
}
