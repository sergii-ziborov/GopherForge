// Fixed version of go.semantics.052: every type in Addable's type set
// supports +, so the body compiles.
package main

import "fmt"

type Addable interface {
	~int | ~float64 | ~string
}

func Add[T Addable](a, b T) T {
	return a + b
}

func main() {
	fmt.Println(Add(1, 2), Add("go", "pher"))
}
