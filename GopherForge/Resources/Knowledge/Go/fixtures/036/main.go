// go.semantics.036 — t.M() is shorthand for (&t).M(), but that does not put M in T's method set.
package main

type T struct{ n int }

func (t *T) M() { t.n++ }

func main() {
	var t T
	t.M()
	var i interface{ M() } = t
	i.M()
}
