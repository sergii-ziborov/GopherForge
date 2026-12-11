// go.semantics.130 — clear(m) empties a map but keeps its grown storage; refilling it allocates nothing. Maps never shrink.
package main

import (
	"fmt"
	"testing"
)

func fill(m map[int]int, n int) {
	for i := range n {
		m[i] = i
	}
}

func main() {
	m := make(map[int]int)
	fill(m, 1000)
	cleared := testing.AllocsPerRun(20, func() {
		clear(m)
		fill(m, 1000)
	})
	fresh := testing.AllocsPerRun(20, func() {
		fill(make(map[int]int), 1000)
	})
	sized := testing.AllocsPerRun(20, func() {
		fill(make(map[int]int, 1000), 1000)
	})
	fmt.Println("after clear:", cleared, "allocs")
	fmt.Println("fresh map allocates:", fresh > 0)
	fmt.Println("size hint allocates less:", sized < fresh)
}
