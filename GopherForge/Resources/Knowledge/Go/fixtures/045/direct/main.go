// Contrast for go.semantics.045: the deferred function calls recover itself,
// so the panic stops and run returns normally.
package main

import "fmt"

func run() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	panic("boom")
}

func main() {
	run()
	fmt.Println("after run")
}
