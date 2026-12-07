// go.semantics.005 — 1 / 2 divides two untyped integer constants before any float64 context applies.
package main

import "fmt"

func main() {
	const x = 1 / 2
	var y float64 = 1 / 2
	fmt.Println(x, y)
}
