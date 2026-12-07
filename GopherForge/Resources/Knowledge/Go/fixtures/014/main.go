// go.semantics.014 — a full slice expression caps capacity: writes are still shared, append moves.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2:2]
	b[0] = 7
	b = append(b, 9)
	fmt.Println(a, b)
}
