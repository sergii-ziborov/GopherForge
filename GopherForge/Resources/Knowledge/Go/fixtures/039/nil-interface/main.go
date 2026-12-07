// Contrast for go.semantics.039: assigning nil to the interface itself removes
// its dynamic type, so the same switch takes case nil again.
package main

import "fmt"

func main() {
	var p *int
	var x any = p
	x = nil
	switch x.(type) {
	case nil:
		fmt.Println("nil")
	case *int:
		fmt.Println("*int")
	}
}
