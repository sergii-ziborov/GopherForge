// Fix for go.semantics.008: = inside the block updates the outer variable.
package main

import "fmt"

func main() {
	x := 1
	if true {
		x = 2
	}
	fmt.Println(x)
}
