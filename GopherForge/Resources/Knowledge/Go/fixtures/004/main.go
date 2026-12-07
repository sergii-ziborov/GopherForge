// go.semantics.004 — integer division truncates toward zero; the remainder takes the dividend's sign.
package main

import "fmt"

func main() {
	x, y := -7, 3
	fmt.Println(x/y, x%y)
}
