// go.semantics.121 — a pointer escapes when it outlives the call, e.g. stored in a package variable; local use stays on the stack.
package main

import (
	"fmt"
	"testing"
)

type Point struct{ X, Y int }

var keep *Point

// sum uses p only inside the call: escape analysis keeps it on the stack.
func sum() int {
	p := &Point{1, 2}
	return p.X + p.Y
}

// save stores p in a package variable, so it must outlive the call: heap.
func save() {
	p := &Point{1, 2}
	keep = p
}

func main() {
	fmt.Println("sum:", testing.AllocsPerRun(100, func() { _ = sum() }))
	fmt.Println("save:", testing.AllocsPerRun(100, save))
}
