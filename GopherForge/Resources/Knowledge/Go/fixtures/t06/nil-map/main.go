// T06 variant — reading a nil map is like reading an empty one; writing to it panics.
package main

import "fmt"

func main() {
	var m map[string]int
	v, ok := m["a"]
	fmt.Println(v, ok, len(m))
	m["a"] = 1
}
