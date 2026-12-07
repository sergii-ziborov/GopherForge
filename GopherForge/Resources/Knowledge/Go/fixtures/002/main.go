// go.semantics.002 — unsigned arithmetic on variables wraps around; it is not overflow-checked.
package main

import "fmt"

func main() {
	var n uint8 = 255
	n++
	fmt.Println(n)
}
