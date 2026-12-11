// go.semantics.105 — an omitted constant spec repeats the previous expression; iota keeps counting.
package main

import "fmt"

const (
	A = iota
	B
	C = "x"
	D
	E = iota
)

func main() {
	fmt.Println(A, B, C, D, E)
}
