// Contrast for go.semantics.036: assigning &t works, and calls through the
// interface update t itself.
package main

import "fmt"

type T struct{ n int }

func (t *T) M() { t.n++ }

func main() {
	var t T
	t.M()
	var i interface{ M() } = &t
	i.M()
	fmt.Println(t.n)
}
