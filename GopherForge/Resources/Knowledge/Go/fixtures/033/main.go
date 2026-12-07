// go.semantics.033 — comparing interfaces whose identical dynamic type is not comparable panics.
package main

import "fmt"

func main() {
	var x any = []int{1}
	y := x
	fmt.Println(x == y)
}
