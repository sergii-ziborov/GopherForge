// go.semantics.060 — a range-over-func iterator returns nothing; only yield returns bool.
package main

import "fmt"

func Numbers(yield func(int) bool) bool {
	for i := 1; i <= 3; i++ {
		if !yield(i) {
			return false
		}
	}
	return true
}

func main() {
	for v := range Numbers {
		fmt.Println(v)
	}
}
