// go.semantics.015 — indexing is checked against length, not capacity.
package main

import "fmt"

func main() {
	s := make([]int, 0, 4)
	s[0] = 1
	fmt.Println(s)
}
