// T02 — a[:2:2] still shares a's array until append needs a third slot and moves b to a new array.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2:2]
	b[0] = 7
	b = append(b, 9)
	b[1] = 8
	fmt.Println(a, b)
}
