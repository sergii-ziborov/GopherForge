// Fix for go.semantics.028: copy the value out, change it, store it back.
package main

import "fmt"

type V struct{ N int }

func main() {
	m := map[string]V{"a": {}}
	v := m["a"]
	v.N++
	m["a"] = v
	fmt.Println(m["a"].N)
}
