// T01 — append within capacity writes 9 into the array a shares with b.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2]
	b = append(b, 9)
	fmt.Println(a[2], len(b), cap(b))
}
