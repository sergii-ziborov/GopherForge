// go.semantics.200 (contrast) — any(x) turns the value into an interface, and the type switch compiles.
package main

import "fmt"

func describe[T any](x T) string {
	switch any(x).(type) {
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
