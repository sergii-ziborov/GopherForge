// go.semantics.043 — deferred calls run in reverse order of registration, after the body.
package main

import "fmt"

func f() {
	defer fmt.Print("A")
	defer fmt.Print("B")
	fmt.Print("C")
}

func main() {
	f()
	fmt.Println()
}
