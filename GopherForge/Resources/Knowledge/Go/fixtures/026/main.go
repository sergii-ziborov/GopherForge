// go.semantics.026 — comma-ok distinguishes a stored zero value from an absent key.
package main

import "fmt"

func main() {
	m := map[string]int{"a": 0}
	va, okA := m["a"]
	vb, okB := m["b"]
	fmt.Println(va, okA, vb, okB)
}
