// Contrast for go.semantics.037: with a pointer receiver, t.Inc() means
// (&t).Inc() and the caller's N changes.
package main

import "fmt"

type T struct{ N int }

func (t *T) Inc() { t.N++ }

func main() {
	var t T
	t.Inc()
	fmt.Println(t.N)
}
