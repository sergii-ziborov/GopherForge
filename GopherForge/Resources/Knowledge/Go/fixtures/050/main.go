// go.semantics.050 — a switch case ends at the next case; Go never falls through implicitly.
package main

import "fmt"

func main() {
	switch 1 {
	case 1:
		fmt.Println("A")
	case 2:
		fmt.Println("B")
	}
}
