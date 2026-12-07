// T02 variant — without the third index, cap(b) is 3, so append and every later write stay in a's array.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2]
	b[0] = 7
	b = append(b, 9)
	b[1] = 8
	fmt.Println(a, b)
}
