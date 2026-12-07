// go.semantics.048 — a range loop that assigns to an existing variable with = reuses that one variable.
package main

import "fmt"

func main() {
	var out []func() int
	var v int
	for _, v = range []int{1, 2} {
		out = append(out, func() int { return v })
	}
	fmt.Println(out[0](), out[1]())
}
