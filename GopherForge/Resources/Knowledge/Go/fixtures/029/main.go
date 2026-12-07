// go.semantics.029 — assigning a map value shares one map; it does not copy the entries.
package main

import "fmt"

func main() {
	m := map[string]int{"a": 1}
	n := m
	n["a"] = 2
	fmt.Println(m["a"])
}
