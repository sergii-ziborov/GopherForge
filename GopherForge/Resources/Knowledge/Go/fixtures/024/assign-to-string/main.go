// Contrast for go.semantics.024: a string's bytes cannot be assigned at all.
package main

import "fmt"

func main() {
	s := "abc"
	s[0] = 'x'
	fmt.Println(s)
}
