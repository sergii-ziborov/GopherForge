// T05 variant — ranging with = assigns to one v declared outside the loop, so both closures read 2.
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
