// Contrast for go.semantics.058: a []E parameter and result convert IDs to
// []int, so the caller's defined type is lost.
package main

import "fmt"

type IDs []int

func Clone[E any](s []E) []E {
	return append([]E(nil), s...)
}

func main() {
	fmt.Printf("%T\n", Clone(IDs{1}))
}
