// Fix for go.semantics.015: append grows the length into the existing capacity.
package main

import "fmt"

func main() {
	s := make([]int, 0, 4)
	s = append(s, 1)
	fmt.Println(s, len(s), cap(s))
}
