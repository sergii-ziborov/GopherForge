// Contrast for go.semantics.031: an interface that never received a typed value
// has no dynamic type and no dynamic value, so it is nil.
package main

import "fmt"

func main() {
	var x any
	fmt.Println(x == nil)
}
