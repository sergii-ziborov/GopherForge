// go.semantics.020 — slices.Clone is shallow: copied pointers still refer to the same objects.
package main

import (
	"fmt"
	"slices"
)

type Item struct{ N int }

func main() {
	a := []*Item{{N: 1}}
	b := slices.Clone(a)
	b[0].N = 2
	fmt.Println(a[0].N, &a[0] == &b[0], a[0] == b[0])
}
