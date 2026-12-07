// Contrast for go.semantics.025: storing an entry in a nil map panics.
package main

import "fmt"

func main() {
	var m map[string]int
	fmt.Println(len(m))
	m["x"] = 1
}
