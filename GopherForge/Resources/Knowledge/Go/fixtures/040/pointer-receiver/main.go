// Contrast for go.semantics.040: with a pointer receiver, t.Show means
// (&t).Show, so f saves &t and sees the later change.
package main

import "fmt"

type T struct{ N int }

func (t *T) Show() { fmt.Println(t.N) }

func main() {
	var t T
	f := t.Show
	t.N = 9
	f()
}
