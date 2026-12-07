// Fixed version of go.semantics.060: the iterator has no results, which is
// the shape func(yield func(int) bool) that range accepts.
package main

import "fmt"

func Numbers(yield func(int) bool) {
	for i := 1; i <= 3; i++ {
		if !yield(i) {
			return
		}
	}
}

func main() {
	for v := range Numbers {
		fmt.Println(v)
	}
}
