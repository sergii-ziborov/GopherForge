// go.semantics.031 — an interface holding a nil *int has a dynamic type, so it is not nil.
package main

import "fmt"

func main() {
	var p *int
	var x any = p
	fmt.Println(x == nil)
}
