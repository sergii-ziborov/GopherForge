// go.semantics.085 — if f panics, Once.Do counts it as done: later calls never retry f.
package main

import (
	"fmt"
	"sync"
)

func main() {
	var once sync.Once
	calls := 0
	setup := func() {
		calls++
		panic("setup failed")
	}
	func() {
		defer func() { recover() }()
		once.Do(setup)
	}()
	once.Do(setup) // returns at once: setup is not called again, so no panic
	fmt.Println(calls)
}
