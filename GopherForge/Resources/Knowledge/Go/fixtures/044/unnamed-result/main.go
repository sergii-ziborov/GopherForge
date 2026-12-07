// Contrast for go.semantics.044: with an unnamed result, return copies n into
// the result before the defer runs, so incrementing the local n changes nothing.
package main

import "fmt"

func f() int {
	n := 0
	defer func() { n++ }()
	n = 1
	return n
}

func main() {
	fmt.Println(f())
}
