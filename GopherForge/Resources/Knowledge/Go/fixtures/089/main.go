// go.semantics.089 — a returned &local stays valid; Go guarantees its lifetime, not whether it lives on the heap.
package main

import "fmt"

type Counter struct{ N int }

func newCounter() *Counter {
	c := Counter{N: 1}
	return &c // valid after return; heap or stack is the compiler's choice
}

func main() {
	a := newCounter()
	b := newCounter()
	a.N += 10
	fmt.Println(a.N, b.N, a != b)
}
