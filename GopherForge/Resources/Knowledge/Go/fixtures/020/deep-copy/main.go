// Fix for go.semantics.020: copy each pointed-to Item when the clone must own its items.
package main

import "fmt"

type Item struct{ N int }

func main() {
	a := []*Item{{N: 1}}
	b := make([]*Item, len(a))
	for i, p := range a {
		c := *p
		b[i] = &c
	}
	b[0].N = 2
	fmt.Println(a[0].N, &a[0] == &b[0], a[0] == b[0])
}
