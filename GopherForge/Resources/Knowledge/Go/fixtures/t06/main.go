// T06 — comma-ok tells a zero entry from a missing key, a lookup never inserts, and a struct element is updated by read-modify-write.
package main

import "fmt"

func main() {
	type V struct{ N int }
	m := map[string]V{"a": {}}
	v, ok := m["a"]
	w, okB := m["b"]
	v.N++
	m["a"] = v
	fmt.Println(m["a"].N, ok, w.N, okB, len(m))
}
