// go.semantics.128 — converting a non-pointer value to an interface may allocate; small integers 0–255 come from a static table.
package main

import (
	"fmt"
	"testing"
)

var small, big = 7, 1000

var sink any

func main() {
	fmt.Println("small:", testing.AllocsPerRun(100, func() { sink = small }))
	fmt.Println("big:", testing.AllocsPerRun(100, func() { sink = big }))
	p := &big
	fmt.Println("pointer:", testing.AllocsPerRun(100, func() { sink = p }))
}
