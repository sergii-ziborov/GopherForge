// go.semantics.059 — after yield returns false, a range-over-func iterator must return.
package main

import (
	"fmt"
	"iter"
)

func Count(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := 1; i <= n; i++ {
			if !yield(i) {
				fmt.Println("iterator stops at", i)
				return
			}
		}
	}
}

func main() {
	for v := range Count(5) {
		fmt.Println("got", v)
		if v == 2 {
			break
		}
	}
	fmt.Println("after loop")
}
