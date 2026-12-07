// go.semantics.030 — deleting an absent key is a no-op; clear (Go 1.21+) empties a map that stays usable.
package main

import "fmt"

func main() {
	m := map[string]int{"a": 1}
	delete(m, "missing")
	fmt.Println(len(m))
	clear(m)
	m["b"] = 2
	fmt.Println(len(m), m == nil)
}
