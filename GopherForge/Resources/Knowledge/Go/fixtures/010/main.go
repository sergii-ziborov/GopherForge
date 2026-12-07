// go.semantics.010 — a struct is comparable only if all its field types are; a slice field is not.
package main

import "fmt"

type S struct {
	Data []int
}

func main() {
	a, b := S{}, S{}
	fmt.Println(a == b)
}
