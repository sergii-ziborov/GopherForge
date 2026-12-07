// go.semantics.034 — a comma-ok type assertion reports a mismatch with ok == false instead of panicking.
package main

import "fmt"

func main() {
	var x any = 7
	s, ok := x.(string)
	fmt.Printf("%q %v\n", s, ok)
}
