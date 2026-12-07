// Contrast for go.semantics.045: defer helper() makes helper the deferred
// function, so its recover is a direct call and stops the panic.
package main

import "fmt"

func helper() {
	if r := recover(); r != nil {
		fmt.Println("recovered:", r)
	}
}

func run() {
	defer helper()
	panic("boom")
}

func main() {
	run()
	fmt.Println("after run")
}
