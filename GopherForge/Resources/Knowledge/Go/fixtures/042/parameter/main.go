// Contrast for go.semantics.042: passing x as an argument snapshots its value
// when the defer statement executes.
package main

import "fmt"

func main() {
	x := 1
	defer func(v int) { fmt.Println(v) }(x)
	x = 2
}
