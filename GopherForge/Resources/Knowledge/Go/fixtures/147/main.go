// go.semantics.147 — embedding is not inheritance: a promoted method still runs on the embedded value, so it calls Base.Name.
package main

import "fmt"

type Base struct{}

func (Base) Name() string    { return "base" }
func (b Base) Hello() string { return "hello from " + b.Name() }

type Derived struct{ Base }

func (Derived) Name() string { return "derived" }

func main() {
	d := Derived{}
	fmt.Println(d.Name(), "|", d.Hello())
}
