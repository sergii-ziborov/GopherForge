// go.semantics.008 — := in an inner block declares a new variable that shadows the outer one.
package main

import "fmt"

func main() {
	x := 1
	if true {
		x := 2
		_ = x
	}
	fmt.Println(x)
}
