// go.semantics.051 — ~int admits every type whose underlying type is int.
package main

import "fmt"

type ID int

func F[T ~int](v T) T { return v + 1 }

func main() {
	next := F(ID(3))
	fmt.Printf("%T %v\n", next, next)
}
