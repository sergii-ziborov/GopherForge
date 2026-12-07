// go.semantics.041 — a deferred call's arguments are evaluated when the defer statement executes.
package main

import "fmt"

func main() {
	x := 1
	defer fmt.Println(x)
	x = 2
}
