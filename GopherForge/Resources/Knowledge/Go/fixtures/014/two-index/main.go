// Contrast for go.semantics.014: without the third index b keeps capacity 3,
// so the append also writes into a.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2]
	b[0] = 7
	b = append(b, 9)
	fmt.Println(a, b)
}
