// go.semantics.055 — with no arguments to infer from, a call must name T explicitly.
package main

import "fmt"

func Zero[T any]() T {
	var z T
	return z
}

func main() {
	x := Zero()
	fmt.Println(x)
}
