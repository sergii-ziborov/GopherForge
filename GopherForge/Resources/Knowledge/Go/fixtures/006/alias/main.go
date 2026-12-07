// Contrast for go.semantics.006: an alias declaration introduces no new type,
// so ID and int are the same type and the assignment compiles.
package main

import "fmt"

type ID = int

func main() {
	var x int = 7
	var id ID = x
	fmt.Println(id)
}
