// go.semantics.053 — nil is not a value of every type T; return the zero value instead.
package main

import "fmt"

func Zero[T any]() T {
	return nil
}

func main() {
	fmt.Println(Zero[int]())
}
