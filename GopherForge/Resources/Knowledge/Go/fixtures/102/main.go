// go.semantics.102 — append in a callee writes the shared array only while capacity lasts.
package main

import "fmt"

func add(s []int) {
	s = append(s, 4)
	s[0] = 9
}

func main() {
	a := []int{1, 2, 3}
	b := make([]int, 3, 4)
	add(a)
	add(b)
	fmt.Println(a, b, len(b))
}
