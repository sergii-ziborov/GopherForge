// go.semantics.099 — a non-zero strings.Builder must not be copied; writing to the copy panics.
package main

import (
	"fmt"
	"strings"
)

func main() {
	var a strings.Builder
	a.WriteString("go")
	b := a // copies a non-zero Builder
	b.WriteString("pher")
	fmt.Println(b.String())
}
