// T05 — Go 1.22+ semantics (this module says go 1.27): a := range loop declares a new v in each iteration.
package main

import "fmt"

func main() {
	var out []func() int
	for _, v := range []int{1, 2} {
		out = append(out, func() int { return v })
	}
	fmt.Println(out[0](), out[1]())
}
