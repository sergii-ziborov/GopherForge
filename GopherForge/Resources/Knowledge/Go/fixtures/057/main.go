// go.semantics.057 — any satisfies comparable, but == on uncomparable dynamic values panics.
package main

import "fmt"

func Same[T comparable](a, b T) bool { return a == b }

func main() {
	fmt.Println(Same[any](1, 1))
	fmt.Println(Same[any]([]int{1}, []int{1}))
}
