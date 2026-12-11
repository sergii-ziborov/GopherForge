// go.semantics.129 — string(b) copies b, except where the compiler can prove the string is used only briefly, such as m[string(b)].
package main

import (
	"fmt"
	"testing"
)

var sink string

func main() {
	m := map[string]int{"go": 1}
	b := []byte("go")
	n := 0
	fmt.Println("A m[string(b)]:", testing.AllocsPerRun(100, func() { n += m[string(b)] }))
	fmt.Println("B s := string(b):", testing.AllocsPerRun(100, func() {
		s := string(b)
		sink = s // s outlives the call, so it needs its own copy
	}))
	fmt.Println("compare string(b) == \"go\":", testing.AllocsPerRun(100, func() {
		if string(b) == "go" {
			n++
		}
	}))
}
