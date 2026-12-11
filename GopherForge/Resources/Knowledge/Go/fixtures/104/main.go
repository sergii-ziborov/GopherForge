// go.semantics.104 — range over an array ranges over a copy of it.
package main

import "fmt"

func main() {
	a := [3]int{1, 2, 3}
	for i, v := range a {
		if i == 0 {
			a[1], a[2] = 20, 30
		}
		fmt.Print(v, " ")
	}
	fmt.Println(a)
}
