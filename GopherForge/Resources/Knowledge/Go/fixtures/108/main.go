// go.semantics.108 — break inside a switch leaves the switch, not the enclosing for loop.
package main

import "fmt"

func main() {
	n := 0
	for i := 0; i < 5; i++ {
		switch {
		case i == 2:
			break
		}
		n++
	}
	fmt.Println(n)
}
