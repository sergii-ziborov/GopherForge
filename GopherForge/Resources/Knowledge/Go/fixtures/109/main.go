// go.semantics.109 — a method value with a value receiver copies *p when it is evaluated, so a nil p panics there.
package main

import "fmt"

type T struct{ n int }

func (t T) Get() int { return t.n }

func main() {
	var p *T
	f := p.Get
	fmt.Println("bound")
	fmt.Println(f())
}
