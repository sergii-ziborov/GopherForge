// go.semantics.123 — s += p builds a new string every time; a strings.Builder sized with Grow allocates once.
package main

import (
	"fmt"
	"strings"
	"testing"
)

var parts = []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"}

var sink string

func concat() string {
	var s string
	for _, p := range parts {
		s += p // allocates a new string and copies everything so far
	}
	return s
}

func build() string {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	var b strings.Builder
	b.Grow(n) // one allocation of the final size
	for _, p := range parts {
		b.WriteString(p)
	}
	return b.String() // no copy: the String shares the Builder's bytes
}

func main() {
	fmt.Println("+=:", testing.AllocsPerRun(100, func() { sink = concat() }))
	fmt.Println("Builder:", testing.AllocsPerRun(100, func() { sink = build() }))
	fmt.Println(concat() == build())
}
