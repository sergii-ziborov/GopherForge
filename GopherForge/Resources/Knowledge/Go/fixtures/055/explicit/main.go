// Fixed version of go.semantics.055: an explicit type argument instantiates Zero.
package main

import "fmt"

func Zero[T any]() T {
	var z T
	return z
}

func main() {
	x := Zero[int]()
	fmt.Println(x)
}
