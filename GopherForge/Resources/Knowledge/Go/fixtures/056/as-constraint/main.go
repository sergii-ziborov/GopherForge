// Contrast for go.semantics.056: the same interface is valid in constraint
// position, where it limits what T may be.
package main

import "fmt"

type Number interface {
	~int | ~float64
}

func Double[T Number](v T) T { return v * 2 }

func main() {
	fmt.Println(Double(21), Double(1.5))
}
