// Fixed version of go.semantics.053: a declared variable of type T holds the
// zero value of whatever type T is instantiated with.
package main

import "fmt"

func Zero[T any]() T {
	var z T
	return z
}

func main() {
	fmt.Printf("%v %q %v\n", Zero[int](), Zero[string](), Zero[*int]())
}
