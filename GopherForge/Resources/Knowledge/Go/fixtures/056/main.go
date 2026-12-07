// go.semantics.056 — an interface with type terms can only be used as a constraint.
package main

import "fmt"

type Number interface {
	~int | ~float64
}

func main() {
	var n Number
	fmt.Println(n)
}
