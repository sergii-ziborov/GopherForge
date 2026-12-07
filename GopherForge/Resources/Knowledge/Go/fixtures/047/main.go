// go.semantics.047 — since Go 1.22, a variable declared by the loop with := is new in every iteration.
package main

import "fmt"

func main() {
	var out []func() int
	for _, v := range []int{1, 2} {
		out = append(out, func() int { return v })
	}
	fmt.Println(out[0](), out[1]())
}
