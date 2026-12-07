// Contrast for go.semantics.050: an explicit fallthrough runs the next case's
// body without testing its value.
package main

import "fmt"

func main() {
	switch 1 {
	case 1:
		fmt.Println("A")
		fallthrough
	case 2:
		fmt.Println("B")
	}
}
