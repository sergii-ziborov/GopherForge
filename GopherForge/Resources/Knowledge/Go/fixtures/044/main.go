// go.semantics.044 — return sets the named result first; a deferred closure can still change it.
package main

import "fmt"

func f() (n int) {
	defer func() { n++ }()
	return 1
}

func main() {
	fmt.Println(f())
}
