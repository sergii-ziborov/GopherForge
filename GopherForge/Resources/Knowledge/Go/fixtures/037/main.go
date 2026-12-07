// go.semantics.037 — a value receiver is a copy, so Inc changes the copy, not the caller's T.
package main

import "fmt"

type T struct{ N int }

func (t T) Inc() { t.N++ }

func main() {
	var t T
	t.Inc()
	fmt.Println(t.N)
}
