// go.semantics.124 — range over an array value ranges over a copy; range over &a or a[:] reads the live array.
package main

import "fmt"

func main() {
	var grid [4]int
	for i, v := range grid { // the whole array is copied once, before the loop
		grid[3] = 9
		if i == 3 {
			fmt.Println(v)
		}
	}

	var live [4]int
	for i, v := range &live { // a pointer to the array: no copy
		live[3] = 9
		if i == 3 {
			fmt.Println(v)
		}
	}
}
