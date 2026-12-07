// go.semantics.017 — copy is defined for overlapping slices and copies min(len(dst), len(src)) elements.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3, 4}
	n := copy(a[1:], a[:3])
	fmt.Println(n, a)
}
