// Wrong on purpose, for go.semantics.059: this iterator ignores yield's result
// and keeps calling it after the loop body broke out, so the runtime panics.
package main

import (
	"fmt"
	"iter"
)

func Count(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := 1; i <= n; i++ {
			yield(i)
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
