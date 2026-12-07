// go.semantics.058 — S ~[]E lets a generic function return the caller's own slice type.
package main

import "fmt"

type IDs []int

func Clone[S ~[]E, E any](s S) S {
	return append(S(nil), s...)
}

func main() {
	fmt.Printf("%T\n", Clone(IDs{1}))
}
