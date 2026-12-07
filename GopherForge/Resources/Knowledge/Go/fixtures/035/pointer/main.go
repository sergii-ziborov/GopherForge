// Contrast for go.semantics.035: *T's method set contains M, so &T{} implements I.
package main

import "fmt"

type T struct{}

func (*T) M() {}

type I interface{ M() }

func main() {
	var i I = &T{}
	i.M()
	fmt.Println("ok")
}
