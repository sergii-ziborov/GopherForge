// go.semantics.152 — goroutine stacks grow on demand, but past the maximum the runtime stops with a fatal "stack overflow" that recover cannot catch.
package main

import (
	"fmt"
	"runtime/debug"
)

func depth(n int) int {
	return depth(n+1) + 1 // no base case
}

func main() {
	// Lowers the limit from the 64-bit default of 1 GB so the failure is quick;
	// the outcome is the same either way.
	debug.SetMaxStack(1 << 20)

	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	fmt.Println(depth(0))
}
