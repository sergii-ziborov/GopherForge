// go.semantics.035 — a pointer-receiver method is in the method set of *T, not T, so T{} does not implement I.
package main

type T struct{}

func (*T) M() {}

type I interface{ M() }

func main() {
	var _ I = T{}
}
