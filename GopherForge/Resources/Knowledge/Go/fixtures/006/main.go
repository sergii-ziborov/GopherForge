// go.semantics.006 — a defined type is distinct from its underlying type, so int is not assignable to ID.
package main

import "fmt"

type ID int

func main() {
	var x int = 7
	var id ID = x
	fmt.Println(id)
}
