// go.semantics.107 — defer f(x)() calls f now and defers only the function it returns.
package main

import "fmt"

func trace(name string) func() {
	fmt.Println("enter", name)
	return func() { fmt.Println("exit", name) }
}

func main() {
	defer trace("main")()
	fmt.Println("body")
}
