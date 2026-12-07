// Contrast for go.semantics.009: the path to a promoted key must not pass
// through an embedded pointer, even with Go 1.27.
package main

import "fmt"

type A struct{ X int }
type B struct{ *A }

func main() {
	b := B{X: 7}
	fmt.Println(b.X)
}
