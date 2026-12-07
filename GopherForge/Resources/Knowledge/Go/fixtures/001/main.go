// go.semantics.001 — every variable starts at its type's zero value.
package main

import "fmt"

func main() {
	var n int
	var s string
	var p *int
	fmt.Printf("%d %q %v\n", n, s, p)
}
