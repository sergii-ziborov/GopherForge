// Fix for go.semantics.006: an explicit conversion makes the type change visible.
package main

import "fmt"

type ID int

func main() {
	var x int = 7
	var id ID = ID(x)
	fmt.Println(id)
}
