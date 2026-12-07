// Contrast for go.semantics.005: one floating-point operand makes the
// constant division exact, so both results are 0.5.
package main

import "fmt"

func main() {
	const x = 1.0 / 2
	var y float64 = 1.0 / 2
	fmt.Println(x, y)
}
