// Contrast for go.semantics.013: a full slice expression caps b at 2, so the
// append moves b to a new array and a keeps its third element.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2:2]
	b = append(b, 9)
	fmt.Println(a[2])
}
