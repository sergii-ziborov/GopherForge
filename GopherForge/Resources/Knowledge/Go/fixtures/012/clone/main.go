// Fix for go.semantics.012: slices.Clone copies the elements into a new array.
package main

import (
	"fmt"
	"slices"
)

func main() {
	a := []int{1, 2}
	b := slices.Clone(a)
	b[0] = 9
	fmt.Println(a)
}
