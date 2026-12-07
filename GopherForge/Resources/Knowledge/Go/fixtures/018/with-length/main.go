// Fix for go.semantics.018: give the destination the length to fill.
package main

import "fmt"

func main() {
	dst := make([]int, 3)
	n := copy(dst, []int{1, 2, 3})
	fmt.Println(n, dst)
}
