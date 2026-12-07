// Contrast for go.semantics.033: when the dynamic types differ, or one side is
// a nil interface, the comparison is simply false and nothing panics.
package main

import "fmt"

func main() {
	var x any = []int{1}
	var y any = "a"
	fmt.Println(x == y, x == nil)
}
