// go.semantics.196 — an interface map key compiles for any type, but hashing a non-comparable dynamic type panics.
package main

import "fmt"

func main() {
	seen := map[any]bool{}
	seen["go"] = true
	seen[42] = true
	fmt.Println(len(seen))
	seen[[]string{"go"}] = true
	fmt.Println(len(seen))
}
