// go.semantics.012 — assigning a slice copies the descriptor; both slices share one array.
package main

import "fmt"

func main() {
	a := []int{1, 2}
	b := a
	b[0] = 9
	fmt.Println(a)
}
