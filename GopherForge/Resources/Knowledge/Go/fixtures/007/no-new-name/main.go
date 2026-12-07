// Contrast for go.semantics.007: with no new name on the left, := is rejected.
package main

import "fmt"

func main() {
	x := 1
	x := 2
	fmt.Println(x)
}
