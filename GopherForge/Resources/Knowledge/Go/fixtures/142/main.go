// go.semantics.142 — an internal package is importable only from the tree rooted at the parent of internal/.
package main

import (
	"fmt"

	"knowledge.example/c142/store/internal/codec" // not allowed from the module root
)

func main() {
	fmt.Println(codec.Encode("x"))
}
