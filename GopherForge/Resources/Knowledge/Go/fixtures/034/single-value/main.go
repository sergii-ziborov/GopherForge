// Contrast for go.semantics.034: the single-value form of the same assertion
// panics when the dynamic type is not string.
package main

import "fmt"

func main() {
	var x any = 7
	s := x.(string)
	fmt.Printf("%q\n", s)
}
