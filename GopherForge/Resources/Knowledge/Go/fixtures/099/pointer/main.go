// Contrast for go.semantics.099: one Builder with one owner, shared through a
// pointer, can be written by helpers safely.
package main

import (
	"fmt"
	"strings"
)

func appendTo(b *strings.Builder, s string) {
	b.WriteString(s)
}

func main() {
	var a strings.Builder
	a.WriteString("go")
	appendTo(&a, "pher")
	fmt.Println(a.String())
}
