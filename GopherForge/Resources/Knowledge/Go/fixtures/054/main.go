// go.semantics.054 — Go 1.27: a method may declare its own type parameters.
package main

import "fmt"

type Box struct{}

func (Box) Echo[T any](v T) T { return v }

func main() {
	v := Box{}.Echo(7)
	fmt.Printf("%v %T\n", v, v)
}
