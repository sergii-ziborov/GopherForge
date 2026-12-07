// go.semantics.009 — since Go 1.27 a struct literal key may name a promoted field.
package main

import "fmt"

type A struct{ X int }
type B struct{ A }

func main() {
	b := B{X: 7}
	fmt.Println(b.A.X)
}
