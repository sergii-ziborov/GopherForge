// go.semantics.024 — strings are immutable; []byte(s) is a separate, mutable copy.
package main

import "fmt"

func main() {
	s := "abc"
	b := []byte(s)
	b[0] = 'x'
	fmt.Println(s, string(b))
}
