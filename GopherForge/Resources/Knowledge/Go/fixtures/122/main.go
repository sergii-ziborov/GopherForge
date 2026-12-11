// go.semantics.122 — make([]T, n) already has n zero elements; append adds after them. Preallocate with make([]T, 0, n).
package main

import (
	"fmt"
	"testing"
)

var names = []string{"a", "b", "c"}

func main() {
	ids := make([]int, len(names)) // length 3: three zeros already
	for i := range names {
		ids = append(ids, i+1)
	}
	fmt.Println(len(ids), ids)

	// The fix: length 0, capacity n. Appends fill it with no regrowth.
	var fixed []int
	allocs := testing.AllocsPerRun(100, func() {
		fixed = make([]int, 0, len(names))
		for i := range names {
			fixed = append(fixed, i+1)
		}
	})
	fmt.Println(len(fixed), fixed, "allocs:", allocs)
}
