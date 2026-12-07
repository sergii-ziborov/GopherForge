// go.semantics.007 — in the same block, := assigns to an existing name when another name is new.
package main

import "fmt"

func main() {
	x := 1
	p := &x
	x, y := 2, 3
	fmt.Println(p == &x, *p, y)
}
