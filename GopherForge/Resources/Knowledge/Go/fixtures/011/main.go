// go.semantics.011 — assigning an array copies its elements.
package main

import "fmt"

func main() {
	a := [2]int{1, 2}
	b := a
	b[0] = 9
	fmt.Println(a, b)
}
