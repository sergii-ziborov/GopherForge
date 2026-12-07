// go.semantics.040 — a method value evaluates and saves its receiver when it is created.
package main

import "fmt"

type T struct{ N int }

func (t T) Show() { fmt.Println(t.N) }

func main() {
	var t T
	f := t.Show
	t.N = 9
	f()
}
