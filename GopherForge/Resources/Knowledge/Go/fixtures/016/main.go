// go.semantics.016 — a nil slice and an empty slice both have length 0; only the first is nil.
package main

import "fmt"

func main() {
	var a []int
	b := []int{}
	fmt.Println(a == nil, b == nil, len(a), len(b))
}
