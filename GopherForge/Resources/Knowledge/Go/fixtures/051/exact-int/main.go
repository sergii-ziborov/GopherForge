// Contrast for go.semantics.051: without the tilde, the constraint int admits
// only int itself, so the defined type ID does not satisfy it.
package main

import "fmt"

type ID int

func F[T int](v T) T { return v + 1 }

func main() {
	next := F(ID(3))
	fmt.Printf("%T %v\n", next, next)
}
