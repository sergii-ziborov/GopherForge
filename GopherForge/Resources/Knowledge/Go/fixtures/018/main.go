// go.semantics.018 — copy fills the destination's length, not its capacity.
package main

import "fmt"

func main() {
	dst := make([]int, 0, 3)
	n := copy(dst, []int{1, 2, 3})
	fmt.Println(n, dst)
}
