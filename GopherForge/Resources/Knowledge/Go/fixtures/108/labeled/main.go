// go.semantics.108 (contrast) — a labeled break leaves the loop.
package main

import "fmt"

func main() {
	n := 0
loop:
	for i := 0; i < 5; i++ {
		switch {
		case i == 2:
			break loop
		}
		n++
	}
	fmt.Println(n)
}
