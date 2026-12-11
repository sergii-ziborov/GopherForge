// go.semantics.149 — every package-level variable is initialized before any init runs; init functions run in the order the go command presents files (sorted by name).
package main

import "fmt"

func trace(s string) int {
	fmt.Println(s)
	return 1
}

func main() { fmt.Println("main") }
