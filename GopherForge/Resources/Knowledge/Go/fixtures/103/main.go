// go.semantics.103 — index operands on the left are evaluated before any assignment happens.
package main

import "fmt"

func main() {
	i := 0
	s := []int{10, 20, 30}
	i, s[i] = 1, 99
	fmt.Println(i, s)
}
