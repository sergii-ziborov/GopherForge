// go.semantics.045 — recover stops a panic only when a deferred function calls it directly, not through a helper.
package main

import "fmt"

func helper() {
	if r := recover(); r != nil {
		fmt.Println("recovered:", r)
	}
}

func run() {
	defer func() { helper() }()
	panic("boom")
}

func main() {
	run()
	fmt.Println("after run")
}
