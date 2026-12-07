// go.semantics.013 — append within capacity writes into the shared array.
package main

import "fmt"

func main() {
	a := []int{1, 2, 3}
	b := a[:2]
	b = append(b, 9)
	fmt.Println(a[2])
}
