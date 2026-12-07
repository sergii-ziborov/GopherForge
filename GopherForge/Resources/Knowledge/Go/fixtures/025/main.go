// go.semantics.025 — reading a nil map returns the zero value; only writing needs a made map.
package main

import "fmt"

func main() {
	var m map[string]int
	v, ok := m["x"]
	fmt.Println(v, ok, len(m))
}
