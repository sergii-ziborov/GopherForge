// go.semantics.200 — a type switch needs an interface value; a value of type parameter type must be converted to any first.
package main

import "fmt"

func describe[T any](x T) string {
	switch x.(type) {
	case int:
		return "int"
	case string:
		return "string"
	}
	return "other"
}

func main() {
	fmt.Println(describe(7), describe("go"), describe(1.5))
}
