// go.semantics.028 — a map element is not addressable, so its fields cannot be assigned in place.
package main

import "fmt"

type V struct{ N int }

func main() {
	m := map[string]V{"a": {}}
	m["a"].N++
	fmt.Println(m["a"].N)
}
