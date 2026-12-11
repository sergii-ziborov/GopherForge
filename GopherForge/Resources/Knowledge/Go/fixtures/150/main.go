// go.semantics.150 — an import path names a directory; the identifier you use is the package clause inside it.
package main

import (
	"fmt"

	"knowledge.example/c150/strutil" // declares package textutil
)

func main() {
	fmt.Println(textutil.Shout("hi"))
}
