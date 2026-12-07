// Contrast for go.semantics.049: the loop's copy of the slice shares the
// backing array, so an element written during iteration 0 is seen in iteration 1.
package main

import "fmt"

func main() {
	s := []int{1, 2}
	for i, v := range s {
		if i == 0 {
			s[1] = 20
		}
		fmt.Println(v)
	}
}
