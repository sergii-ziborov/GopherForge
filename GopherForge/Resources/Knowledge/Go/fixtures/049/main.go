// go.semantics.049 — range evaluates the slice once before the loop; appending to s does not add iterations.
package main

import "fmt"

func main() {
	s := []int{1, 2}
	n := 0
	for range s {
		s = append(s, 3)
		n++
	}
	fmt.Println(n, len(s))
}
