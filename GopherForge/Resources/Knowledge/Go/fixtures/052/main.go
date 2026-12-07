// go.semantics.052 — an operator on T must be valid for every type in T's type set.
package main

import "fmt"

func Add[T any](a, b T) T {
	return a + b
}

func main() {
	fmt.Println(Add(1, 2))
}
